package service

import (
	"context"
	"fmt"
	"github.com/tidwall/gjson"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func apimartGatewayTestAccount(base string) *Account {
	return &Account{ID: 7, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": base, "api_key": "local-test-only"}}
}

func TestAPIMartGatewayChatCapturesOnlyUpstreamReceipt(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	body := []byte(`{"model":"chat-model","messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
	c.Request.Header.Set("X-Oneapi-Request-Id", "caller-id")
	upstream := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(http.StatusOK, `{"id":"chatcmpl_example","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)}
	upstream.resp.Header.Set("X-Oneapi-Request-Id", "upstream-id")
	upstream.resp.Header.Set("X-Request-Id", "trace-id")
	svc := &OpenAIGatewayService{httpUpstream: upstream, cfg: &config.Config{}}
	account := apimartGatewayTestAccount("https://api.apimart.ai")
	r, err := svc.forwardAsRawChatCompletions(context.Background(), c, account, body, "")
	require.NoError(t, err)
	require.Equal(t, "trace-id", r.RequestID)
	require.Equal(t, "upstream-id", r.APIMartRequestID)
	in := &OpenAIRecordUsageInput{Account: account, Result: r}
	i := svc.apimartUsageIntent(context.Background(), in, nil, &CostBreakdown{}, 1.75)
	require.NotNil(t, i)
	require.Equal(t, "upstream-id", i.RequestID)
	require.Equal(t, 1.75, i.Multiplier)
	r.APIMartRequestID = ""
	i = svc.apimartUsageIntent(context.Background(), in, nil, &CostBreakdown{}, 1)
	require.Empty(t, i.RequestID)
	r.APIMartRequestID = "invalid/receipt"
	require.Empty(t, svc.apimartUsageIntent(context.Background(), in, nil, &CostBreakdown{}, 1).RequestID)
	require.Nil(t, svc.apimartUsageIntent(context.WithValue(context.Background(), ctxkey.StudioBridgeGateway, true), in, nil, &CostBreakdown{}, 1))
}

func TestAPIMartGatewayLegacyMeasuredImageWithoutProvenance(t *testing.T) {
	ctx := context.Background()
	svc := &OpenAIGatewayService{}
	a := apimartGatewayTestAccount("https://api.apimart.ai")
	delete(a.Credentials, "api_key")
	r := &OpenAIForwardResult{ImageCount: 1, Model: "midjourney", CostOverride: &CostBreakdown{TotalCost: .15}}
	in := &OpenAIRecordUsageInput{Account: a, Result: r}
	intent := func() *APIMartSettlementIntent {
		return svc.apimartUsageIntent(ctx, in, nil, &CostBreakdown{ActualCost: 1.26}, 8.4)
	}
	require.Nil(t, intent())
	r.APIMartTaskIDs = []string{"submitted-task"}
	require.NotNil(t, intent(), "a real task must not bypass durable settlement")
	r.APIMartTaskIDs = nil
	a.Credentials["api_key"] = "local-test-key"
	require.NotNil(t, intent(), "a new authenticated call with no receipt stays reconcilable")
}

func TestAPIMartGatewayImageOfficialAndPlainAliases(t *testing.T) {
	svc := &OpenAIGatewayService{}
	in := &OpenAIRecordUsageInput{Account: apimartGatewayTestAccount("https://api.apimart.ai"), Result: &OpenAIForwardResult{ImageCount: 2, Model: "alias", UpstreamModel: "gpt-image-2-official", APIMartTaskIDs: []string{"task-1"}, APIMartRequestID: "unused", CostOverride: &CostBreakdown{TotalCost: .125}}}
	i := svc.apimartUsageIntent(context.Background(), in, nil, &CostBreakdown{ActualCost: 1.05}, 8.4)
	require.NotNil(t, i)
	require.True(t, i.Valid())
	require.Equal(t, .125, *i.ActualUSD)
	require.Empty(t, i.RequestID)
	for _, entry := range []string{"chat", "image", "video"} {
		t.Run(entry, func(t *testing.T) {
			require.Nil(t, newAPIMartGatewayIntent(context.Background(), in.Account, entry, "gpt-image-2", ChannelUsageFields{OriginalModel: "alias"}))
			require.Nil(t, newAPIMartGatewayIntent(context.Background(), in.Account, entry, "alias", ChannelUsageFields{ModelMappingChain: "public→gpt-image-2→alias"}))
		})
	}
}

func TestAPIMartGatewayBridgeImageReceiptRetainsTaskAndActualAccount(t *testing.T) {
	for _, fixture := range []struct {
		name, terminal, log string
		wantCredits         bool
	}{{"measured", `,"credits_cost":1.25`, "", true}, {"late", "", `{"success":true,"data":[{"id":"task1","type":"consume","model":"gpt-image-2-official","cost_usd":0.125}]}`, true}, {"pending", "", `{"success":true,"data":[]}`, false}} {
		t.Run(fixture.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := []byte(`{"model":"gpt-image-2-official","prompt":"draw"}`)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(string(body)))
			c.Request.Header.Set("Content-Type", "application/json")
			up := &httpUpstreamRecorder{responses: []*http.Response{newOpenAIImagesJSONResponse(200, `{"data":[{"task_id":"task1"}]}`), newOpenAIImagesJSONResponse(200, `{"data":{"id":"task1","status":"completed"`+fixture.terminal+`,"images":["https://cdn.example/out.png"]}}`)}}
			if fixture.log != "" {
				up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, fixture.log))
			}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
			p, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			ctx := context.WithValue(context.Background(), ctxkey.StudioBridgeGateway, true)
			r, err := svc.ForwardImages(ctx, c, apimartGatewayTestAccount("https://api.apimart.ai"), body, p, "")
			require.NoError(t, err)
			require.Equal(t, 1, r.ImageCount)
			require.Contains(t, rec.Body.String(), `"account_id":7`)
			require.Contains(t, rec.Body.String(), `"task_id":"task1"`)
			require.Contains(t, rec.Body.String(), `"studio_receipt":"apimart.image.v1"`)
			if fixture.wantCredits {
				require.Contains(t, rec.Body.String(), `"credits_cost":1.25`)
			} else {
				require.NotContains(t, rec.Body.String(), "credits_cost")
			}
		})
	}
}

type studioReceiptAccountRepo struct {
	AccountRepository
	a *Account
}

func (r studioReceiptAccountRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	if id != r.a.ID {
		return nil, fmt.Errorf("wrong account")
	}
	return r.a, nil
}

func TestAPIMartGatewayMultiTaskSameSubmit(t *testing.T) {
	for _, bridge := range []bool{false, true} {
		for _, second := range []string{"missing", "failed_measured", "failed_pending", "measured"} {
			t.Run(fmt.Sprintf("bridge_%t/%s", bridge, second), func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				body := []byte(`{"model":"gpt-image-2-official","prompt":"draw","n":2}`)
				c.Request = httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(string(body)))
				c.Request.Header.Set("Content-Type", "application/json")
				c.Request.Header.Set("X-Sub2API-Studio-User-ID", "5")
				c.Request.Header.Set("X-Sub2API-Group-ID", "6")
				responses := []string{`{"data":[{"task_id":"task1"},{"task_id":"task2"}]}`, `{"data":{"id":"task1","status":"completed","credits_cost":1.25,"images":["https://cdn.example/a.png"]}}`}
				switch second {
				case "failed_measured":
					responses = append(responses, `{"data":{"id":"task2","status":"failed","credits_cost":0}}`)
				case "failed_pending":
					responses = append(responses, `{"data":{"id":"task2","status":"failed"}}`)
				case "missing":
					responses = append(responses, `{"data":{"id":"task2","status":"completed","images":["https://cdn.example/b.png"]}}`)
				case "measured":
					responses = append(responses, `{"data":{"id":"task2","status":"completed","credits_cost":3,"images":["https://cdn.example/b.png"]}}`)
				}
				pending := second == "missing" || second == "failed_pending"
				if pending && bridge {
					responses = append(responses, `{"success":true,"data":[]}`)
				}
				up := &httpUpstreamRecorder{}
				for _, raw := range responses {
					up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, raw))
				}
				a := apimartGatewayTestAccount("https://api.apimart.ai")
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up, accountRepo: studioReceiptAccountRepo{a: a}}
				p, err := svc.ParseOpenAIImagesRequest(c, body)
				require.NoError(t, err)
				ctx := context.WithValue(context.Background(), ctxkey.StudioBridgeGateway, bridge)
				r, err := svc.ForwardImages(ctx, c, a, body, p, "")
				require.NoError(t, err)
				require.Equal(t, []string{"task1", "task2"}, r.APIMartTaskIDs)
				require.Equal(t, "POST", up.requests[0].Method)
				require.Contains(t, up.requests[1].URL.Path, "/task1")
				require.Contains(t, up.requests[2].URL.Path, "/task2")
				require.Equal(t, .125, r.APIMartTaskActualUSD["task1"])
				require.Equal(t, pending, r.CostOverride == nil)
				if !pending {
					want := .125
					if second == "measured" {
						want += .3
					}
					require.InDelta(t, want, r.CostOverride.TotalCost, 1e-12)
				}
				i := svc.apimartUsageIntent(ctx, &OpenAIRecordUsageInput{Account: a, Result: r}, nil, &CostBreakdown{}, 1)
				if !bridge {
					require.NotNil(t, i)
					require.True(t, i.Valid())
					require.Equal(t, r.APIMartTaskActualUSD, i.TaskActualUSD)
					require.NotContains(t, rec.Body.String(), "studio_tasks")
					return
				}
				require.Nil(t, i)
				parts := gjson.Get(rec.Body.String(), "studio_tasks").Array()
				require.Len(t, parts, 2)
				require.Equal(t, 1.25, parts[0].Get("credits_cost").Float())
				require.Equal(t, "task2", parts[1].Get("task_id").String())
				if !pending {
					return
				}
				require.False(t, parts[1].Get("credits_cost").Exists())
				token := parts[1].Get("studio_receipt_token").String()
				require.NotEmpty(t, token)
				before := len(up.requests)
				for _, v := range [][]string{{"other", "6", "task2", token}, {"5", "other", "task2", token}, {"5", "6", "other", token}, {"5", "6", "task2", token + "!"}} {
					_, err = svc.LookupStudioImageCost(ctx, v[0], v[1], v[2], v[3])
					require.Error(t, err)
				}
				require.Len(t, up.requests, before)
				up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, `{"data":[{"type":"consume","id":"task2","model":"gpt-image-2-official","cost_usd":0.3}]}`))
				result, err := svc.LookupStudioImageCost(ctx, "5", "6", "task2", token)
				require.NoError(t, err)
				require.Equal(t, 3.0, result["credits_cost"])
				require.Equal(t, "/v1/logs/requests/task2", up.lastReq.URL.Path)
				a.Credentials["api_key"] = "rotated"
				_, err = svc.LookupStudioImageCost(ctx, "5", "6", "task2", token)
				require.Error(t, err)
				require.Len(t, up.requests, before+1)
			})
		}
	}
}

func TestAPIMartGatewayStreamingChatReceipt(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"chat-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(body)))
	c.Request.Header.Set("X-Oneapi-Request-Id", "caller-id")
	resp := newOpenAIImagesJSONResponse(200, "data: {\"id\":\"stream-id\",\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\ndata: [DONE]\n\n")
	resp.Header.Set("Content-Type", "text/event-stream")
	resp.Header.Set("X-Oneapi-Request-Id", "stream-receipt")
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: &httpUpstreamRecorder{resp: resp}}
	a := apimartGatewayTestAccount("https://api.apimart.ai")
	r, err := svc.forwardAsRawChatCompletions(context.Background(), c, a, body, "")
	require.NoError(t, err)
	require.True(t, r.Stream)
	require.Contains(t, rec.Body.String(), "[DONE]")
	require.Equal(t, "stream-receipt", svc.apimartUsageIntent(context.Background(), &OpenAIRecordUsageInput{Account: a, Result: r}, nil, &CostBreakdown{}, 1).RequestID)
}

func TestAPIMartVideoAdmissionQuoteFreezesOnlyExplicitRate(t *testing.T) {
	ctx := context.Background()
	a := apimartGatewayTestAccount("https://api.apimart.ai")
	const model = "kling-v3-omni"
	const setting = "apimart_video_cost_multiplier"
	a.Credentials[setting] = 1.5
	body := []byte(`{"model":"kling-v3-omni","seconds":"6","n":2,"resolution":"720p"}`)
	repo := newOpenAIVideoTaskMemoryRepo()
	up := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(200, `{"success":true,"data":{"model":"kling-v3-omni","unit":"per_second","unit_price_usd":0.2,"total_usd":1.2}}`)}
	svc := &OpenAIGatewayService{billingService: &BillingService{}, openaiVideoTaskRepo: repo, httpUpstream: up}
	user := &User{ID: 5}
	key := &APIKey{ID: 8, GroupID: videoPtrInt64(9), Group: &Group{ID: 9, RateMultiplier: 12}, User: user}
	input := &OpenAIVideoTaskReserveInput{PlaceholderTaskID: "placeholder", APIKey: key, User: user, Account: a, RequestBody: body}
	task, cost, err := svc.ReserveOpenAIVideoTaskBalance(ctx, input)
	require.NoError(t, err)
	require.Len(t, up.requests, 1)
	require.Equal(t, "GET", up.lastReq.Method)
	require.Equal(t, "/v1/pricing/model", up.lastReq.URL.Path)
	for k, v := range map[string]string{"n": "2", "duration": "6", "resolution": "720p", "model": model} {
		require.Equal(t, v, up.lastReq.URL.Query().Get(k))
	}
	require.InDelta(t, 1.8, task.ReservedCost, 1e-10)
	a.Credentials[setting] = 9.0
	r := &OpenAIForwardResult{Model: model, UpstreamModel: model, VideoTaskID: "task1"}
	sub := &UserSubscription{ID: 73, UserID: 5, GroupID: 9}
	record := &OpenAIVideoTaskRecordInput{APIKey: key, User: user, Account: a, Result: r, EstimatedCost: cost, ReservedCost: task.ReservedCost, Subscription: sub}
	_, err = svc.BindReservedOpenAIVideoTask(ctx, "placeholder", record)
	require.NoError(t, err)
	i := apimartVideoIntent(ctx, record, task.ReservedCost)
	require.True(t, i.Valid())
	require.Nil(t, i.VideoSubscriptionID)
	require.Nil(t, i.ActualUSD)
	require.Equal(t, 1.5, *i.ExplicitVideoMultiplier)
	require.Len(t, up.requests, 1)
	record.ReservedCost = 0
	require.NoError(t, svc.RecordOpenAIVideoTaskSubmitted(ctx, record))
	require.Equal(t, int64(73), *repo.lastSubmitIntent.VideoSubscriptionID)
	require.Equal(t, 1.5, repo.lastSubmitIntent.Multiplier)
	require.Len(t, up.requests, 1)
	// A failed or mismatched quote cannot reserve or become settlement evidence.
	up.resp = newOpenAIImagesJSONResponse(200, `{"data":{"model":"foreign","unit":"per_second","unit_price_usd":1,"total_usd":20}}`)
	input.PlaceholderTaskID = "not-reserved"
	_, _, err = svc.ReserveOpenAIVideoTaskBalance(ctx, input)
	require.ErrorIs(t, err, ErrOpenAIVideoPricingUnavailable)
	require.Nil(t, repo.tasks[input.PlaceholderTaskID])
	before := len(up.requests)
	for _, v := range []any{nil, true, "2.5", 0.0, -1.0, 1e12} {
		a.Credentials[setting] = v
		_, ok := apimartAdminVideoCostMultiplier(a)
		require.False(t, ok)
		_, _, _ = svc.EstimateOpenAIVideoCost(ctx, key, user, a, body, ChannelUsageFields{})
		require.Len(t, up.requests, before)
	}
	a.Credentials[setting] = 2.0
	a.OwnerUserID = videoPtrInt64(5)
	_, ok := apimartAdminVideoCostMultiplier(a)
	require.False(t, ok)
	a.OwnerUserID = nil
	a.Extra = map[string]any{GlobalAIOPCV2EnabledExtraKey: true}
	require.True(t, a.IsGlobalAIOPCV2())
	_, ok = apimartAdminVideoCostMultiplier(a)
	require.False(t, ok)
	require.Nil(t, apimartVideoIntent(ctx, record, 1))
	_, _, _ = svc.EstimateOpenAIVideoCost(ctx, key, user, a, body, ChannelUsageFields{})
	require.Len(t, up.requests, before)
}

func TestAPIMartVideoSubscriptionTerminalRequiresOriginalPayer(t *testing.T) {
	ctx := context.Background()
	repo := newOpenAIVideoTaskMemoryRepo()
	logs := &openAIRecordUsageLogRepoStub{inserted: true}
	billing := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, billing, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.openaiVideoTaskRepo = repo
	a := apimartGatewayTestAccount("https://api.apimart.ai")
	u := &User{ID: 5}
	key := &APIKey{ID: 6, UserID: 5, User: u, GroupID: videoPtrInt64(9), Group: &Group{ID: 9, Platform: PlatformOpenAI, RateMultiplier: 12, SubscriptionType: SubscriptionTypeSubscription}}
	sub := &UserSubscription{ID: 73, UserID: 5, GroupID: 9}
	rate := 1.5
	const taskID = "original-sub-task"
	r := &OpenAIForwardResult{Model: "kling-v3-omni", UpstreamModel: "kling-v3-omni", VideoTaskID: taskID}
	err := svc.RecordOpenAIVideoTaskSubmitted(ctx, &OpenAIVideoTaskRecordInput{APIKey: key, User: u, Account: a, Result: r, EstimatedCost: &CostBreakdown{ActualCost: 1.8, apimartVideoAdmissionRate: &rate}, Subscription: sub})
	require.NoError(t, err)
	repo.tasks[taskID].APIMartSettlement = repo.lastSubmitIntent
	in := &OpenAIVideoTaskSettleInput{TaskID: taskID, StatusBody: []byte(`{"status":"completed","credits_cost":50000}`), APIKey: key, User: u, Account: a}
	for _, wrong := range []*UserSubscription{nil, {ID: 88, UserID: 5, GroupID: 9}} {
		in.Subscription = wrong
		require.Error(t, svc.SettleOpenAIVideoTaskIfTerminal(ctx, in))
		require.Zero(t, billing.calls)
	}
	in.Subscription = sub
	for n := 0; n < 2; n++ {
		require.NoError(t, svc.SettleOpenAIVideoTaskIfTerminal(ctx, in))
	}
	require.Equal(t, 1, billing.calls)
	require.Equal(t, 1.8, billing.lastCmd.SubscriptionCost)
	require.Zero(t, billing.lastCmd.BalanceCost)
	require.Equal(t, "video_task:"+taskID, billing.lastCmd.RequestID)
	require.Nil(t, billing.lastCmd.APIMartSettlement)
}

func TestAPIMartVideoSameModelOtherUpstreamKeepsOriginalBilling(t *testing.T) {
	const model = "kling-v3-omni"
	for _, supplier := range []string{"https://api.apimart.ai", "https://other.example"} {
		t.Run(supplier, func(t *testing.T) {
			repo := newOpenAIVideoTaskMemoryRepo()
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			billing := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
			svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, billing, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.openaiVideoTaskRepo = repo
			u := &User{ID: 5}
			key := &APIKey{ID: 6, User: u, UserID: u.ID, GroupID: videoPtrInt64(9), Group: &Group{ID: 9, Platform: PlatformOpenAI, RateMultiplier: 2}}
			a := apimartGatewayTestAccount(supplier)
			for _, status := range []string{"completed", "failed"} {
				taskID := "task_" + status
				r := &OpenAIForwardResult{Model: model, UpstreamModel: model, VideoTaskID: taskID, ResponseBody: []byte(`{"task_id":"` + taskID + `","status":"submitted"}`)}
				err := svc.RecordOpenAIVideoTaskSubmitted(context.Background(), &OpenAIVideoTaskRecordInput{Result: r, APIKey: key, User: u, Account: a, EstimatedCost: &CostBreakdown{ActualCost: 0.56}, ReservedCost: 0.56})
				require.NoError(t, err)
				if supplier == "https://api.apimart.ai" {
					require.NotNil(t, repo.lastSubmitIntent)
					require.Equal(t, []string{taskID}, repo.lastSubmitIntent.TaskIDs)
				} else {
					require.Nil(t, repo.lastSubmitIntent)
				}
				repo.tasks[taskID].BillingStatus = OpenAIVideoTaskBillingReserved
				in := &OpenAIVideoTaskSettleInput{TaskID: taskID, StatusBody: []byte(`{"status":"` + status + `","credits_cost":200}`), APIKey: key, User: u, Account: a}
				for n := 0; n < 2; n++ {
					require.NoError(t, svc.SettleOpenAIVideoTaskIfTerminal(context.Background(), in))
				}
				if status == "failed" {
					require.Equal(t, .56, repo.tasks[taskID].RefundedCost)
				}
			}
			require.Equal(t, 1, billing.calls)
			require.Nil(t, billing.lastCmd.APIMartSettlement)
			require.Equal(t, .56, logs.lastLog.ActualCost)
			require.Equal(t, .56, billing.lastCmd.PrepaidBalanceCost)
			require.Zero(t, billing.lastCmd.BalanceCost)
		})
	}
}
