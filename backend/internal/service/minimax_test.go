package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMiniMaxGatewayForwardMatrix(t *testing.T) {
	const chatBody = `{"model":"MiniMax-M3","messages":[{"role":"user","content":"hi"}],"stream":false}`
	const messagesBody = `{"model":"MiniMax-M3","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`
	const responsesBody = `{"model":"MiniMax-M3","input":"hi"}`
	const chatReply = `{"id":"chat_1","object":"chat.completion","model":"MiniMax-M3","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Hello"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`
	const messagesReply = `{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"Hello"}],"usage":{"input_tokens":1,"output_tokens":1}}`
	const responsesReply = `{"id":"resp_1","object":"response","model":"MiniMax-M3","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`
	for _, mode := range []string{AccountModePayG, AccountModeCoding} {
		for _, cs := range []struct{ name, protocol, path, target, body, reply, field string }{
			{"chat", APIProtocolAdaptive, "/v1/chat/completions", "/chat/v1/chat/completions", chatBody, chatReply, "messages"},
			{"messages", APIProtocolAdaptive, "/v1/messages", "/anthropic/v1/messages", messagesBody, messagesReply, "max_tokens"},
			{"responses", APIProtocolAdaptive, "/v1/responses", "/resp/v1/responses", responsesBody, responsesReply, "input"},
			{"legacy-chat", "", "/v1/chat/completions", "/legacy/v1/chat/completions", chatBody, chatReply, "messages"},
			{"legacy-messages", "", "/v1/messages", "/legacy/v1/chat/completions", messagesBody, chatReply, "messages"},
			{"fixed-responses", APIProtocolResponses, "/v1/responses", "/legacy/v1/responses", responsesBody, responsesReply, "input"},
			{"fixed-messages", APIProtocolAnthropic, "/v1/messages", "/legacy/v1/messages", messagesBody, messagesReply, "max_tokens"},
		} {
			t.Run(mode+"/"+cs.name, func(t *testing.T) {
				u := &httpUpstreamRecorder{resp: cnResponse(200, cs.reply)}
				u.resp.Header.Set("Content-Type", "application/json")
				svc := newCNNativeGatewayTestService(u)
				a := cnProviderAccount(PlatformMiniMax, mode, cs.protocol, "https://127.0.0.1/legacy/v1")
				a.Credentials["api_base_urls"] = map[string]any{APIProtocolChatCompletions: "https://127.0.0.1/chat/v1", APIProtocolAnthropic: "https://127.0.0.1/anthropic", APIProtocolResponses: "https://127.0.0.1/resp/v1"}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, cs.path, nil)
				var err error
				switch cs.path {
				case "/v1/chat/completions":
					_, err = svc.ForwardAsChatCompletions(context.Background(), c, a, []byte(cs.body), "", "")
				case "/v1/messages":
					_, err = svc.ForwardAsAnthropic(context.Background(), c, a, []byte(cs.body), "", "")
				case "/v1/responses":
					_, err = svc.Forward(context.Background(), c, a, []byte(cs.body))
				}
				require.NoError(t, err)
				require.Equal(t, cs.target, u.lastReq.URL.Path)
				require.True(t, gjson.GetBytes(u.lastBody, cs.field).Exists(), string(u.lastBody))
				require.Equal(t, "MiniMax-M3", gjson.GetBytes(u.lastBody, "model").String())
				require.NotContains(t, string(u.lastBody), "image_generation")
				if cs.name == "legacy-messages" {
					require.Equal(t, "message", gjson.Get(rec.Body.String(), "type").String())
				}
			})
		}
	}
}
func TestMiniMaxCodingSnapshotAndEligibility(t *testing.T) {
	a := cnProviderAccount(PlatformMiniMax, AccountModeCoding, APIProtocolAdaptive, "https://api.minimax.io/v1")
	repo := &cnProviderRepoStub{accounts: map[int64]*Account{1: a}}
	u := &httpUpstreamRecorder{}
	svc := NewCNProviderQuotaService(repo, nil, u, nil)
	const full = `{"current_subscribe_title":"Token Plan","base_resp":{"status_code":0},"model_remains":[{"model_name":"video","current_interval_remaining_percent":0},{"model_name":"general","current_interval_remaining_percent":60,"end_time":1760000000000,"current_weekly_status":1,"current_weekly_remaining_percent":80,"weekly_end_time":1760000000}]}`
	u.resp = cnResponse(200, full)
	r, err := svc.QueryUsage(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, r.Persisted)
	require.Equal(t, "Token Plan", r.PlanLevel)
	require.Equal(t, "Bearer sk-test", u.lastReq.Header.Get("Authorization"))
	require.Equal(t, "GET", u.lastReq.Method)
	require.Equal(t, "https://api.minimax.io/v1/api/openplatform/coding_plan/remains", u.lastReq.URL.String())
	require.Len(t, r.Tiers, 2)
	require.Equal(t, 40., r.Tiers[0].UsedPercent)
	require.Equal(t, 20., r.Tiers[1].UsedPercent)
	require.NotEmpty(t, r.Tiers[0].ResetAt)
	require.Equal(t, r.Tiers[0].ResetAt, r.Tiers[1].ResetAt)
	u.resp = cnResponse(200, `{"model_remains":[{"model_name":"general","current_interval_remaining_percent":70,"current_weekly_status":0,"current_weekly_remaining_percent":20}]}`)
	r, err = svc.QueryUsage(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, r.Persisted)
	require.Len(t, r.Tiers, 1)
	require.Contains(t, repo.updates[1], "minimax_weekly_used_percent")
	require.Nil(t, repo.updates[1]["minimax_weekly_used_percent"])
	require.Nil(t, repo.updates[1]["minimax_weekly_reset_at"])
	for _, bad := range []string{`{"base_resp":{"status_code":1004,"status_msg":"invalid"}}`, `{"model_remains":[]}`, `broken`} {
		u.resp = cnResponse(200, bad)
		r, err = svc.QueryUsage(context.Background(), 1)
		require.NoError(t, err)
		require.False(t, r.Success)
		require.Len(t, repo.updates, 2)
	}
	for _, base := range []string{"https://relay.example/minimax.io", "https://api.minimax.io.example", "https://user@api.minimax.io", "https://api.minimax.io:444"} {
		a.Credentials["base_url"] = base
		before := len(u.requests)
		_, err = svc.QueryUsage(context.Background(), 1)
		require.Error(t, err)
		require.Error(t, monitorAccountQuotaCapability(a))
		require.Len(t, u.requests, before)
	}
	a.Credentials["base_url"] = ""
	require.NoError(t, monitorAccountQuotaCapability(a))
	a.Credentials["api_base_urls"] = map[string]any{"anthropic": "https://relay.example"}
	require.Error(t, monitorAccountQuotaCapability(a))
	delete(a.Credentials, "api_base_urls")
	a.Credentials["account_mode"] = AccountModePayG
	require.Error(t, monitorAccountQuotaCapability(a))
	require.Empty(t, miniMaxQuotaURL(a))
}
func TestMiniMaxCompositeCatalogChecksGroupMembership(t *testing.T) {
	mapped := cnAccount(1, PlatformMiniMax, AccountModePayG, "")
	mapped.Credentials["model_mapping"] = map[string]any{"public-alias": "MiniMax-M3"}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{1: {*mapped}, 2: {*cnAccount(2, PlatformOpenAI, AccountModePayG, "")}, 3: {*cnAccount(3, PlatformMiniMax, AccountModeCoding, "")}}}
	gateway := &GatewayService{accountRepo: repo}
	first, second, third := int64(1), int64(2), int64(3)
	require.Equal(t, []string{"public-alias"}, gateway.GetAvailableModels(context.Background(), &first, PlatformComposite))
	require.Empty(t, gateway.GetAvailableModels(context.Background(), &second, PlatformComposite))
	require.ElementsMatch(t, MiniMaxDefaultModels(), gateway.GetAvailableModels(context.Background(), &third, PlatformComposite))
}

func TestMiniMaxMixedCompositeCatalogRoutesAlias(t *testing.T) {
	ctx := context.Background()
	g := &Group{ID: 8, Platform: PlatformComposite}
	key := &APIKey{Group: g, GroupID: &g.ID}
	a := cnAccount(5, PlatformMiniMax, AccountModeCoding, "https://127.0.0.1/anthropic")
	a.Credentials["api_protocol"] = APIProtocolAnthropic
	a.Credentials["model_mapping"] = map[string]any{"public-alias": "MiniMax-M3", "shared-alias": "MiniMax-M3"}
	other := cnAccount(6, PlatformAnthropic, "", "")
	other.Credentials["model_mapping"] = map[string]any{"shared-alias": "claude-sonnet"}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{8: {*other, *a}, 9: {*other}}}
	router := &APIKeyService{compositeAccounts: repo}
	catalog := (&GatewayService{accountRepo: repo}).GetAvailableModels(ctx, &g.ID, PlatformComposite)
	require.Contains(t, catalog, "public-alias")
	for _, model := range defaultCatalogModelIDs(PlatformComposite) {
		require.Contains(t, catalog, model)
		require.Same(t, key, router.ResolveMiniMaxCompositeRequest(ctx, key, "/v1/messages", "", model, false))
	}
	require.Same(t, key, router.ResolveMiniMaxCompositeRequest(ctx, key, "/v1/messages", "", "shared-alias", false))
	unrelated := &APIKey{Group: &Group{ID: 9, Platform: PlatformComposite}}
	require.Same(t, unrelated, router.ResolveMiniMaxCompositeRequest(ctx, unrelated, "/v1/messages", "", "public-alias", false))
	require.NotContains(t, (&GatewayService{accountRepo: repo}).GetAvailableModels(ctx, &unrelated.Group.ID, PlatformComposite), "public-alias")
	route := router.ResolveMiniMaxCompositeRequest(ctx, key, "/v1/messages", "", "public-alias", false)
	require.Equal(t, PlatformMiniMax, route.Group.Platform)
	require.Same(t, key.GroupID, route.GroupID)
	u := &httpUpstreamRecorder{resp: cnResponse(200, `{"type":"message","role":"assistant","content":[],"usage":{"input_tokens":1,"output_tokens":0}}`)}
	svc := newCNNativeGatewayTestService(u)
	selected, _ := svc.selectBestAccount(ctx, route.GroupID, route.Group.Platform, repo.byGroup[8], "public-alias", nil, false, OpenAIEndpointCapabilityChatCompletions, AccountCapabilityChat)
	require.NotNil(t, selected)
	require.Equal(t, a.ID, selected.ID)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	_, err := svc.ForwardAsAnthropic(ctx, c, selected, []byte(`{"model":"public-alias","messages":[{"role":"user","content":"hi"}],"max_tokens":32}`), "", "")
	require.NoError(t, err)
	require.Equal(t, "/anthropic/v1/messages", u.lastReq.URL.Path)
	require.Equal(t, "MiniMax-M3", gjson.GetBytes(u.lastBody, "model").String())
}

func TestMiniMaxCompositeIsolationAndProtocolDefaults(t *testing.T) {
	g := &Group{ID: 8, Platform: PlatformComposite}
	key := &APIKey{Group: g, GroupID: &g.ID}
	resolver := &APIKeyService{compositeAccounts: &modelsListAccountRepoStub{byGroup: map[int64][]Account{8: {*cnAccount(1, PlatformMiniMax, AccountModeCoding, "")}}}}
	for _, model := range []string{"minimax/custom", "MiniMax-M3", "abab5", "abab6.5", "abab7"} {
		k := resolver.ResolveMiniMaxCompositeRequest(context.Background(), key, "/v1/messages", "", model, false)
		require.Equal(t, PlatformMiniMax, k.Group.Platform)
		require.Equal(t, int64(8), k.Group.ID)
		require.Equal(t, PlatformComposite, key.Group.Platform)
	}
	require.Same(t, key, resolver.ResolveMiniMaxCompositeRequest(context.Background(), key, "/v1/images/generations", "", "MiniMax-H3-image", true))
	require.Same(t, key, resolver.ResolveMiniMaxCompositeRequest(context.Background(), key, "/v1/messages", "", "ababble", false))
	a := cnProviderAccount(PlatformMiniMax, AccountModeCoding, APIProtocolAdaptive, "https://api.minimax.io/v1")
	require.Equal(t, "https://api.minimax.io/v1", a.GetOpenAIBaseURL())
	require.Equal(t, DefaultMiniMaxAnthropicBaseURL, a.GetAnthropicProtocolBaseURL())
	require.Equal(t, DefaultMiniMaxBaseURL, a.responsesBaseURL())
	require.True(t, supportsOpenAIEndpointCapabilityForRequest(a, OpenAIEndpointCapabilityResponses))
	delete(a.Credentials, "api_protocol")
	require.False(t, supportsOpenAIEndpointCapabilityForRequest(a, OpenAIEndpointCapabilityResponses))
}
