package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT63ManifestDescriptor(t *testing.T) {
	for _, slug := range []string{"gpt-6.3-astra", "gpt-6.3-astra-2026-12-11", "openai/gpt_6.3_astra-high"} {
		t.Run(slug, func(t *testing.T) {
			list := []byte(`{"data":[{"id":"` + slug + `"}]}`)
			body, err := adjustAPIKeyCodexModelsManifest(convertOpenAIModelListToCodexManifest(list))
			require.NoError(t, err)
			models := gjson.GetBytes(body, "models").Array()
			require.Len(t, models, 1)
			m := models[0]
			require.Equal(t, slug, m.Get("slug").String())
			require.EqualValues(t, 1, m.Get("priority").Int())
			require.EqualValues(t, 272000, m.Get("context_window").Int())
			require.EqualValues(t, 872000, m.Get("max_context_window").Int())
			require.Equal(t, "low", m.Get("default_reasoning_level").String())
			require.JSONEq(t, `["low","medium","high","xhigh","max","ultra","persistent"]`, m.Get("supported_reasoning_levels.#.effort").Raw)
			require.JSONEq(t, `["priority"]`, m.Get("service_tiers.#.id").Raw)
			require.JSONEq(t, `["fast"]`, m.Get("additional_speed_tiers").Raw)
			require.Equal(t, "false", m.Get("use_responses_lite").Raw)
			require.JSONEq(t, `["text","image"]`, m.Get("input_modalities").Raw)
			require.Equal(t, "code_mode_only", m.Get("tool_mode").String())
			require.True(t, m.Get("model_messages.instructions_template").String() == openai.CodexBaseInstructionsForModel("gpt-6.3-astra"))
		})
	}
}

func TestGPT63ManifestRelayOverrides(t *testing.T) {
	legacy := openai.CodexBaseInstructionsForModel("gpt-5.5")
	for _, template := range []string{"", legacy, legacy + " custom"} {
		input, err := json.Marshal(map[string]any{"models": []any{map[string]any{
			"slug": "gpt-6.3-astra", "use_responses_lite": nil, "context_window": 12345, "max_context_window": nil,
			"input_modalities": []string{"text", "image", "audio"}, "multi_agent_reasoning_effort": nil,
			"model_messages": map[string]any{"instructions_template": template, "custom": true},
		}}})
		require.NoError(t, err)
		body, err := adjustAPIKeyCodexModelsManifest(input)
		require.NoError(t, err)
		m := gjson.GetBytes(body, "models.0")
		want := openai.CodexBaseInstructionsForModel("gpt-6.3-astra")
		if template == legacy+" custom" {
			want = template
		}
		require.True(t, want == m.Get("model_messages.instructions_template").String())
		require.True(t, m.Get("model_messages.custom").Bool())
		require.EqualValues(t, 12345, m.Get("context_window").Int())
		require.EqualValues(t, 872000, m.Get("max_context_window").Int())
		require.Equal(t, "null", m.Get("multi_agent_reasoning_effort").Raw)
		require.Equal(t, "false", m.Get("use_responses_lite").Raw)
		require.JSONEq(t, `["text","image","audio"]`, m.Get("input_modalities").Raw)
	}
}

func TestGPT63ManifestMappedTarget(t *testing.T) {
	const original = `{"models":[{"slug":"public","model_messages":{"custom":true},"use_responses_lite":true},{"slug":"gpt-6.3-astra","use_responses_lite":true},{"slug":"gpt-6.3-astra-unknown","use_responses_lite":true}]}`
	upstream := &codexManifestHTTPStub{body: original, etag: `"original"`}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &Account{ID: 63, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"api_key": "sk-test", "base_url": "https://relay.example/v1",
		"model_mapping": map[string]any{"public": "gpt-6.3-astra-2026-12-11", "gpt-6.3-astra": "gpt-5.5"},
	}}
	first, err := svc.FetchCodexModelsManifest(context.Background(), account, "", "")
	require.NoError(t, err)
	require.Equal(t, codexCLIVersion, upstream.lastReq.URL.Query().Get("client_version"))
	require.Equal(t, codexCLIVersion, upstream.lastReq.Header.Get("Version"))
	require.Equal(t, codexModelsManifestBodyETag(first.Body), first.ETag)
	models := gjson.GetBytes(first.Body, "models").Array()
	require.Len(t, models, 3)
	require.Equal(t, "public", models[0].Get("slug").String())
	require.True(t, models[0].Get("model_messages.custom").Bool())
	require.True(t, models[0].Get("supports_reasoning_effort_updates").Bool())
	require.Equal(t, "low", models[0].Get("default_reasoning_level").String())
	require.Equal(t, "Keep working on long-running tasks", models[0].Get(`supported_reasoning_levels.#(effort=="persistent").description`).String())
	budget := models[0].Get("model_messages.persistent_turn_budget")
	require.EqualValues(t, 86400, budget.Get("budget_seconds").Int())
	require.EqualValues(t, 43200, budget.Get("refresh_interval_seconds").Int())
	require.True(t, models[0].Get("model_messages.instructions_template").String() == openai.CodexBaseInstructionsForModel("gpt-6.3-astra"))
	require.Equal(t, "false", models[0].Get("use_responses_lite").Raw)
	require.JSONEq(t, `["text","image"]`, models[0].Get("input_modalities").Raw)
	for _, model := range models[1:] {
		require.False(t, model.Get("model_messages").Exists())
		require.True(t, model.Get("use_responses_lite").Bool())
	}
	account.Credentials["model_mapping"] = map[string]any{"public": "gpt-5.5", "gpt-6.3-astra": "gpt-5.5"}
	changed, err := svc.FetchCodexModelsManifest(context.Background(), account, "", first.ETag)
	require.NoError(t, err)
	require.False(t, changed.NotModified)
	require.Equal(t, original, string(changed.Body))
	require.Equal(t, upstream.etag, changed.ETag)
}

func TestGPT63ManifestOfficialAPIKey(t *testing.T) {
	defaultAccount := rawChatCompletionsTestAccount()
	delete(defaultAccount.Credentials, "base_url")
	defaultManifest, err := (&OpenAIGatewayService{}).FetchCodexModelsManifest(context.Background(), defaultAccount, "", "")
	require.NoError(t, err)
	astra := gjson.GetBytes(defaultManifest.Body, `models.#(slug=="gpt-6.3-astra")`)
	require.JSONEq(t, `["text","image","audio"]`, astra.Get("input_modalities").Raw)
	require.Equal(t, "false", astra.Get("use_responses_lite").Raw)
	for _, tc := range []struct {
		name       string
		extra      map[string]any
		modalities string
	}{
		{"responses", nil, `["text","image","audio"]`},
		{"chat", map[string]any{"openai_responses_mode": "force_chat_completions"}, `["text","image"]`},
		{"fallback", map[string]any{"openai_responses_supported": false}, `["text","image"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := rawChatCompletionsTestAccount()
			account.Credentials["base_url"] = "https://api.openai.com/v1"
			account.Credentials["model_mapping"] = map[string]any{"public": "gpt-6.3-astra-2026-12-11"}
			account.Extra = tc.extra
			svc := &OpenAIGatewayService{}
			manifest, err := svc.FetchCodexModelsManifest(context.Background(), account, "", "")
			require.NoError(t, err)
			models := gjson.GetBytes(manifest.Body, "models").Array()
			require.Len(t, models, 1)
			require.Equal(t, "public", models[0].Get("slug").String())
			require.Equal(t, "false", models[0].Get("use_responses_lite").Raw)
			require.JSONEq(t, tc.modalities, models[0].Get("input_modalities").Raw)
			cached, err := svc.FetchCodexModelsManifest(context.Background(), account, "", manifest.ETag)
			require.NoError(t, err)
			require.True(t, cached.NotModified)
		})
	}
}

func TestGPT63ManifestOAuthVerbatim(t *testing.T) {
	const body = `{"models":[{"slug":"gpt-6.3-astra","use_responses_lite":true}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"oauth"`)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	original := chatgptCodexModelsURL
	chatgptCodexModelsURL = server.URL
	defer func() { chatgptCodexModelsURL = original }()
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "test"}}
	manifest, err := (&OpenAIGatewayService{}).FetchCodexModelsManifest(context.Background(), account, "", "")
	require.NoError(t, err)
	require.Equal(t, body, string(manifest.Body))
	require.Equal(t, `"oauth"`, manifest.ETag)
}
