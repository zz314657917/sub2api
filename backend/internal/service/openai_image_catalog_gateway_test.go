package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Exercise the real parser, account mapping, forwarder, terminal receipt and
// settlement-intent builder with a local in-memory transport, never a paid POST.
func TestImageCatalogGatewayRoundTrip(t *testing.T) {
	for name, spec := range apimartImageSpecs {
		t.Run(name, func(t *testing.T) {
			fields := map[string]any{"model": name, "prompt": "pear"}
			if name == "kling-v4-long-image" {
				fields["skill"] = "webpage"
			}
			body, err := json.Marshal(fields)
			require.NoError(t, err)
			up := &httpUpstreamRecorder{}
			for _, wire := range []string{`{"data":[{"task_id":"provider-private-1"}]}`, `{"data":{"id":"provider-private-1","status":"completed","credits_cost":1.25,"result":{"images":[{"url":["https://assets.example/image.png"]}]}}}`} {
				up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, wire))
			}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("POST", "/v1/images/generations", bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			a := apimartGatewayTestAccount(apimartBillingOrigin)
			a.Credentials["model_mapping"] = map[string]any{spec.UpstreamModel: spec.UpstreamModel}
			require.True(t, a.IsModelSupported(name))
			r, err := svc.ForwardImages(context.Background(), c, a, body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, spec.UpstreamModel, r.UpstreamModel)
			require.Len(t, up.requests, 2)
			require.Equal(t, "POST", up.requests[0].Method)
			require.Equal(t, "GET", up.requests[1].Method)
			require.Equal(t, "/v1/tasks/provider-private-1", up.requests[1].URL.Path)
			require.Equal(t, spec.UpstreamModel, gjson.GetBytes(up.bodies[0], "model").String())
			require.Equal(t, "https://assets.example/image.png", gjson.Get(rec.Body.String(), "data.0.url").String())
			for _, private := range []string{"credits_cost", "provider-private", "account_id", "studio_receipt", "apimart"} {
				require.NotContains(t, rec.Body.String(), private)
			}
			i := svc.apimartUsageIntent(context.Background(), &OpenAIRecordUsageInput{Account: a, Result: r}, nil, &CostBreakdown{}, 1.9)
			if spec.UpstreamModel == "gpt-image-2" {
				require.Nil(t, i)
				return
			}
			require.NotNil(t, i)
			require.True(t, i.Valid())
			require.Equal(t, .125, *i.ActualUSD)
			require.Equal(t, 1.9, i.Multiplier)
		})
	}
}
func TestImageCatalogReceiptAndLayers(t *testing.T) {
	a := apimartGatewayTestAccount(apimartBillingOrigin)
	up := &httpUpstreamRecorder{}
	for _, wire := range []string{`{"data":[{"task_id":"a"},{"task_id":"a"},{"task_id":"b"}]}`, `{"data":{"id":"a","status":"completed","credits_cost":2,"result":{"images":[{"url":["https://assets.example/base","https://assets.example/title"],"sizes":["1024x1024","512x256"],"layers":[{"z_index":0},{"z_index":1,"text_recognition":{"text":"sale","internal":"do-not-return"}}]}]}}}`, `{"data":{"id":"b","status":"completed","result":{"images":[{"url":"https://assets.example/last","credits_cost":999}]}}}`} {
		up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, wire))
	}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
	body := []byte(`{"model":"seedream-5-5","image_urls":["https://assets.example/in.png"],"layer_decomposition":true}`)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/images/generations", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	p, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)
	r, err := svc.ForwardImages(context.Background(), c, a, body, p, "")
	require.NoError(t, err)
	require.Equal(t, 3, r.ImageCount)
	require.Len(t, up.requests, 3)
	require.Equal(t, []string{"a", "b"}, r.APIMartTaskIDs)
	require.Equal(t, map[string]float64{"a": .2}, r.APIMartTaskActualUSD)
	require.Nil(t, r.CostOverride)
	i := svc.apimartUsageIntent(context.Background(), &OpenAIRecordUsageInput{Account: a, Result: r}, nil, &CostBreakdown{}, 2)
	require.True(t, i.Valid())
	require.Nil(t, i.ActualUSD)
	require.Equal(t, "sale", gjson.Get(rec.Body.String(), "data.1.layer.text_recognition.text").String())
	require.NotContains(t, rec.Body.String(), "do-not-return")
	require.NotContains(t, rec.Body.String(), "credits_cost")
}
func catalogTestRequest(body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/v1/images/generations", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, rec
}

func TestImageCatalogGrokReferenceEdit(t *testing.T) {
	body := []byte(`{"model":"grok-imagine-2.0-ext","prompt":"make the pear green","image_urls":["https://assets.example/in.png"],"n":1}`)
	c, rec := catalogTestRequest(body)
	up := &httpUpstreamRecorder{}
	for _, wire := range []string{`{"data":[{"task_id":"private-edit"}]}`, `{"data":{"id":"private-edit","status":"completed","credits_cost":2,"result":{"images":[{"url":["https://assets.example/green.png"],"image_ids":["private-asset"]}]}}}`} {
		up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, wire))
	}
	s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
	p, err := s.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)
	require.Equal(t, openAIImagesCapabilityCatalog, p.RequiredCapability)
	r, err := s.ForwardImages(context.Background(), c, apimartGatewayTestAccount(apimartBillingOrigin), body, p, "")
	require.NoError(t, err)
	require.Equal(t, 1, r.ImageCount)
	require.Len(t, up.requests, 2)
	require.Equal(t, "https://assets.example/in.png", gjson.GetBytes(up.bodies[0], "image_urls.0").String())
	require.Equal(t, "https://assets.example/green.png", gjson.Get(rec.Body.String(), "data.0.url").String())
	require.NotContains(t, rec.Body.String(), "private-")
	for _, fields := range []string{`"operation":"segment"`, `"source_task_id":"private"`, `"image_id":"private"`, `"n":2,"image_urls":["https://assets.example/in.png"]`, `"resolution":"2K","image_urls":["https://assets.example/in.png"]`} {
		b := []byte(`{"model":"grok-imagine-2.0-ext","prompt":"green",` + fields + `}`)
		c, _ := catalogTestRequest(b)
		_, err := s.ParseOpenAIImagesRequest(c, b)
		require.Error(t, err, string(b))
	}
}

func TestImageCatalogFailedProcurementOnly(t *testing.T) {
	for _, tc := range []struct {
		name, terminal string
		immediate      bool
	}{
		{"measured", `"status":"failed","credits_cost":1.5`, true},
		{"delayed", `"status":"failed","result":{"images":[{"credits_cost":999}]}`, false},
		{"undeliverable", `"status":"completed","credits_cost":1.5,"result":{"images":[]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"seedream-5-5","prompt":"pear"}`)
			c, rec := catalogTestRequest(body)
			up := &httpUpstreamRecorder{}
			for _, wire := range []string{`{"data":[{"task_id":"private-task"},{"task_id":"private-task"}]}`, `{"data":{"id":"private-task","message":"private-provider-diagnostic",` + tc.terminal + `}}`} {
				up.responses = append(up.responses, newOpenAIImagesJSONResponse(200, wire))
			}
			a := apimartGatewayTestAccount(apimartBillingOrigin)
			s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
			p, err := s.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			r, err := s.ForwardImages(context.Background(), c, a, body, p, "")
			require.Error(t, err)
			require.NotNil(t, r)
			require.True(t, r.ImageProcurementOnly)
			require.Zero(t, r.ImageCount)
			require.Empty(t, rec.Body.String())
			require.Len(t, up.requests, 2)
			require.Equal(t, "GET", up.requests[1].Method)
			require.Equal(t, []string{"private-task"}, r.APIMartTaskIDs)
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			bills := &openAIRecordUsageDedupeBillingRepoStub{}
			billing := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			group := &Group{ID: 42, RateMultiplier: 2}
			in := &OpenAIRecordUsageInput{Result: r, Account: a, User: &User{ID: 43}, APIKey: &APIKey{ID: 44, Group: group, GroupID: &group.ID}, InboundEndpoint: "/v1/images/generations", RequestIDOverride: "local-receipt", RequireBalanceCheck: true, CostOverride: &CostBreakdown{TotalCost: 9, ActualCost: 18, BillingMode: "image"}}
			for j := 0; j < 2; j++ {
				require.NoError(t, billing.RecordUsage(context.Background(), in))
			}
			require.Equal(t, 1, bills.appliedCalls)
			require.Zero(t, bills.appliedBalanceCost)
			require.Zero(t, bills.appliedSubCost)
			require.NotNil(t, logs.lastLog)
			require.Zero(t, logs.lastLog.ActualCost)
			intent := bills.commands[0].APIMartSettlement
			require.True(t, intent.Valid())
			require.Equal(t, "fixed", intent.Policy)
			require.Zero(t, intent.FixedAmount)
			require.Zero(t, intent.Multiplier)
			require.Equal(t, []string{"private-task"}, intent.TaskIDs)
			if tc.immediate {
				require.NotNil(t, intent.ActualUSD)
				require.InDelta(t, .15, *intent.ActualUSD, 1e-9)
			} else {
				require.Nil(t, intent.ActualUSD)
				require.Empty(t, intent.TaskActualUSD)
			}
		})
	}
}

func TestImageCatalogGrokActionProjection(t *testing.T) {
	for _, tc := range []struct {
		name, operation, result, asset, path, want string
		invalid                                    bool
	}{
		{"hit", "segment", `{"source_task_id":"private-task","image_id":"private-asset","image_url":"https://assets.example/source","cache_status":"hit","objects":[{"index":7,"name":"pear","mask_rle":{"size":[2,3],"counts":"24","secret":"private-detail"},"account":"private-account"}]}`, "private-asset", "result.objects.0.index", "7", false},
		{"miss", "segment", `{"cache_status":"miss","cached":true}`, "", "result.cache_status", "miss", false},
		{"miss-via-bool", "segment", `{"from_cache":false}`, "", "result.from_cache", "false", false},
		{"current", "region_edit", `{"images":[{"items":[{"image_id":"private-new","source_image_id":"private-old","url":"https://assets.example/current"}],"url":["https://assets.example/old"]}]}`, "private-new", "data.0.url", "https://assets.example/current", false},
		{"legacy", "region_edit", `{"images":[{"url":["https://assets.example/new"],"image_ids":["private-new"]}]}`, "private-new", "data.0.url", "https://assets.example/new", false},
		{"unpaired", "region_edit", `{"images":[{"url":["https://assets.example/a","https://assets.example/b"],"image_ids":["private-new"]}]}`, "", "", "", true},
		{"duplicate-index", "segment", `{"image_id":"private-asset","objects":[{"index":0},{"index":0}]}`, "", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			up := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(200, `{"data":{"id":"private-task","status":"completed","credits_cost":0.16,"result":`+tc.result+`}}`)}
			s := &OpenAIGatewayService{httpUpstream: up}
			a := apimartGatewayTestAccount(apimartBillingOrigin)
			r, err := s.pollGrokAction(context.Background(), a, "test-key", "", apimartBillingOrigin, "private-task", tc.operation)
			require.Len(t, up.requests, 1)
			require.Equal(t, "GET", up.requests[0].Method)
			require.Equal(t, "/v1/tasks/private-task", up.requests[0].URL.Path)
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.asset, r.AssetID)
			require.Equal(t, .16, *r.Credits)
			pub, err := json.Marshal(r.Public)
			require.NoError(t, err)
			require.Equal(t, tc.want, gjson.GetBytes(pub, tc.path).String())
			require.NotContains(t, string(pub), "private-")
			require.NotContains(t, string(pub), "credits_cost")
			if tc.name == "hit" {
				require.Equal(t, []int{7}, r.ObjectIndices)
				require.Equal(t, "24", gjson.GetBytes(pub, "result.objects.0.mask_rle.counts").String())
			}
		})
	}
	for _, id := range []string{"", "different-id"} {
		up := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(200, `{"data":{"id":"`+id+`","status":"failed","credits_cost":1}}`)}
		s := &OpenAIGatewayService{httpUpstream: up}
		_, err := s.pollGrokAction(context.Background(), apimartGatewayTestAccount(apimartBillingOrigin), "test-key", "", apimartBillingOrigin, "private-task", "segment")
		require.EqualError(t, err, "image task identity mismatch")
	}
}

func TestImageCatalogAccountBoundary(t *testing.T) {
	for _, name := range []string{"nano-banana", "gpt-image-2.6-ext", "seedream-5-5"} {
		require.True(t, catalogOnlyImageModel(name))
	}
	a := apimartGatewayTestAccount(apimartBillingOrigin)
	require.True(t, a.SupportsOpenAIImageCapability(openAIImagesCapabilityCatalog))
	a.Credentials["base_url"] = "https://api.example/"
	require.False(t, a.SupportsOpenAIImageCapability(openAIImagesCapabilityCatalog))
	a.Type = AccountTypeOAuth
	require.False(t, a.SupportsOpenAIImageCapability(openAIImagesCapabilityCatalog))
	require.False(t, catalogOnlyImageModel("gpt-image-2.6-sunburst"))
}
