package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Join request parsing, the actual forwarded JSON, the stored quote and the
// settlement command. The transport and ledger are local test doubles only.
func TestSeedanceNativeQuoteToDebit(t *testing.T) {
	const refItem = `,{"type":"video_url","role":"reference_video","video_url":{"url":"asset://acceptance-reference"}}`
	const image = `{"type":"image_url","role":"reference_image","image_url":{"url":"https://fixture.invalid/still"}}`
	for _, tc := range []struct {
		name, resolution, extra, wantResolution, suffix string
		pricePerMillion, rate, wantDebit                float64
	}{
		{"4K only image", `,"resolution":"4K"`, "", "4k", "no-refvideo", 22.1, 1, 2.21},
		{"4k asset reference", `,"resolution":"4k"`, refItem, "4k", "refvideo", 13.6, 1, 1.36},
		{"4k asset multiplied once", `,"resolution":"4k"`, refItem, "4k", "refvideo", 13.6, 1.5, 2.04},
		{"omitted resolution", "", "", "720p", "no-refvideo", 39.1, 1, 3.91},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			creator, store, in := seedanceLedgerSetup()
			store.task = OpenAIVideoTask{} // fresh ledger, no seed row or precomputed quote
			group := in.APIKey.Group
			group.Status, group.Platform, group.RateMultiplier = StatusActive, PlatformOpenAI, tc.rate
			in.APIKey.User = in.User
			sku := "ark-seedance-2.0-standard-" + tc.wantResolution + "-" + tc.suffix
			price := tc.pricePerMillion / 1e6
			group.ModelPricing = []ChannelModelPricing{{Models: []string{sku}, BillingMode: BillingModeToken, OutputPrice: &price}}
			body := []byte(fmt.Sprintf(`{"model":"video","content":[%s%s]%s}`, image, tc.extra, tc.resolution))
			info, err := ParseSeedanceRequest(body)
			require.NoError(t, err)
			create, err := creator.PrepareSeedanceCreate(ctx, in.Account, in.APIKey, body, info, ChannelMappingResult{}, time.Now())
			require.NoError(t, err)
			response := func(code int, body string) *http.Response {
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
			}
			const created = `{"id":"task-1"}`
			const success = `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":100000},"content":{"video_url":"https://fixture.invalid/result"}}`
			wire := &queuedHTTPUpstreamStub{responses: []*http.Response{response(201, created), response(200, success), response(200, success)}}
			creator.httpUpstream = wire
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			_, err = creator.ForwardSeedance(ctx, c, in.Account, SeedanceEndpointCreate, "", create, func(r *OpenAIForwardResult) error {
				q := create.Quote()
				return creator.RecordSeedanceTask(ctx, &OpenAIVideoTaskRecordInput{Result: r, APIKey: in.APIKey, User: in.User, Account: in.Account, Quote: &q, RequestPayloadHash: HashUsageRequestPayload(body)})
			})
			require.NoError(t, err)
			require.JSONEq(t, created, w.Body.String())
			require.Equal(t, "ep-seedance", gjson.GetBytes(wire.requestBodies[0], "model").String())
			require.Equal(t, tc.wantResolution, gjson.GetBytes(wire.requestBodies[0], "resolution").String())
			require.JSONEq(t, gjson.GetBytes(body, "content").Raw, gjson.GetBytes(wire.requestBodies[0], "content").Raw)
			require.Equal(t, sku, store.task.BillingModel)
			require.NotContains(t, string(store.task.SubmitResponse), "fixture.invalid")
			require.NotContains(t, string(store.task.SubmitResponse), "asset://")
			require.Empty(t, store.commands)

			price, group.RateMultiplier = 1, 99 // a current-price lookup would visibly overcharge
			for i := 0; i < 2; i++ {
				poller := seedanceLedgerInstance(store)
				poller.httpUpstream = wire
				w = httptest.NewRecorder()
				c, _ = gin.CreateTestContext(w)
				_, err = poller.ForwardSeedance(ctx, c, in.Account, SeedanceEndpointStatus, in.TaskID, nil, func(r *OpenAIForwardResult) error {
					in.StatusBody = r.ResponseBody
					return poller.SettleSeedanceTask(ctx, in)
				})
				require.NoError(t, err)
				require.JSONEq(t, success, w.Body.String())
			}
			require.Len(t, store.logs, 1)
			require.Len(t, store.commands, 1)
			require.Equal(t, sku, *store.logs[0].BillingTier)
			require.Equal(t, tc.rate, store.logs[0].RateMultiplier)
			require.Equal(t, 100000, store.commands[0].OutputTokens)
			require.Equal(t, tc.wantDebit, store.logs[0].ActualCost)
			require.Equal(t, tc.wantDebit, store.commands[0].BalanceCost)
		})
	}
}
