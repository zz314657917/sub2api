//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGPT63AliasesAndSubscription(t *testing.T) {
	const base = "gpt-6.3-astra"
	const dated = base + "-2026-12-11"
	for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
		alias := "openai/GPT_6.3_ASTRA-" + effort
		req := &apicompat.AnthropicRequest{Model: alias}
		applyOpenAICompatModelNormalization(req)
		require.Equal(t, base, req.Model)
		require.Equal(t, effort, req.OutputConfig.Effort)
		require.Equal(t, effort, normalizeOpenAIReasoningEffortForModel(effort, alias))
		require.True(t, shouldAutoInjectPromptCacheKeyForCompat(alias))
		require.False(t, isOpenAIGPT6AstraPricingModel(alias))
		require.False(t, openAIModelSupportsUltrafast(alias))
	}
	for _, id := range []string{dated, "openai/" + dated} {
		require.Equal(t, dated, normalizeCodexModel(id))
		require.Equal(t, dated, NormalizeOpenAICompatRequestedModel(id))
		require.Equal(t, base, normalizeKnownOpenAICodexModel(id))
	}
	for _, typ := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
		account := &Account{Platform: PlatformOpenAI, Type: typ}
		require.Equal(t, dated, normalizeOpenAIModelForUpstream(account, dated))
		require.Equal(t, typ == AccountTypeOAuth, openAISubscriptionLongContextExempt(account, &OpenAIForwardResult{Model: "public", UpstreamModel: dated}))
	}
	require.Empty(t, normalizeKnownOpenAICodexModel(base+"-codex"))
	require.NoError(t, validateGPT63CompatRequest([]byte(`{"model":"public-none"}`), base))
	require.Error(t, validateGPT63CompatRequest([]byte(`{"model":"gpt-6.3-astra-minimal"}`), base))
}

func TestGPT63MappedHTTP(t *testing.T) {
	const dated = "gpt-6.3-astra-2026-12-11"
	for _, route := range []string{"native", "passthrough", "chat", "raw", "fallback", "messages", "responses-shape"} {
		for _, effort := range []string{"none", "minimal", "max"} {
			t.Run(route+"/"+effort, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				model := "public"
				if route == "passthrough" {
					model = dated
					account.Extra = map[string]any{"openai_passthrough": true}
				} else {
					account.Credentials["model_mapping"] = map[string]any{model: dated}
				}
				fields := fmt.Sprintf(`"input":"hi","reasoning":{"effort":%q}`, effort)
				switch route {
				case "chat", "raw":
					fields = fmt.Sprintf(`"messages":[{"role":"user","content":"hi"}],"reasoning_effort":%q`, effort)
				case "messages":
					fields = fmt.Sprintf(`"messages":[{"role":"user","content":"hi"}],"max_tokens":100,"output_config":{"effort":%q}`, effort)
				}
				body := fmt.Sprintf(`{"model":%q,%s,"temperature":0.4,"top_p":0.8,"logprobs":true,"top_logprobs":2,"include":["message.output_text.logprobs","reasoning.encrypted_content"]}`, model, fields)
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
				capture := &httpUpstreamRecorder{err: errors.New("capture outbound")}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
				var err error
				switch route {
				case "chat", "responses-shape":
					_, err = svc.forwardAsChatCompletions(context.Background(), c, account, []byte(body), "", "", false)
				case "raw":
					_, err = svc.forwardAsRawChatCompletions(context.Background(), c, account, []byte(body), "")
				case "fallback":
					_, err = svc.forwardResponsesViaRawChatCompletions(context.Background(), c, account, []byte(body))
				case "messages":
					_, err = svc.ForwardAsAnthropic(context.Background(), c, account, []byte(body), "", "")
				default:
					_, err = svc.Forward(context.Background(), c, account, []byte(body))
				}
				if effort != "max" {
					label := map[string]string{"none": "无", "minimal": "最低"}[effort]
					want := "GPT-6.3 Astra 不支持推理等级「" + label + "」。请将推理等级改为「低」或更高，然后重新发送。"
					require.ErrorContains(t, err, want)
					require.Contains(t, recorder.Body.String(), want)
					require.Equal(t, http.StatusBadRequest, recorder.Code)
					require.Empty(t, capture.requests)
					return
				}
				require.NotNil(t, capture.lastReq, "%v", err)
				var sent map[string]any
				require.NoError(t, json.Unmarshal(capture.lastBody, &sent))
				require.Equal(t, dated, sent["model"])
				for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
					require.NotContains(t, sent, key)
				}
				if route == "raw" || route == "fallback" {
					require.Equal(t, effort, sent["reasoning_effort"])
				} else {
					require.Equal(t, effort, sent["reasoning"].(map[string]any)["effort"])
					require.Equal(t, []any{"reasoning.encrypted_content"}, sent["include"])
				}
			})
		}
	}
}

func TestGPT63WebSocketAndChatOnlyTools(t *testing.T) {
	const model = "gpt-6.3-astra"
	svc := &OpenAIGatewayService{}
	for _, field := range []string{"tools", "functions"} {
		require.ErrorContains(t, rejectTerraChatOnlyTools([]byte(fmt.Sprintf(`{%q:[{}]}`, field)), model), "requires Responses")
	}
	frame := []byte(`{"type":"response.create","reasoning":{"effort":"disabled"},"temperature":1,"include":["message.output_text.logprobs","reasoning.encrypted_content","message.output_text.logprobs"]}`)
	out, blocked, err := svc.applyOpenAIFastPolicyToWSResponseCreate(context.Background(), rawChatCompletionsTestAccount(), model, frame)
	require.NoError(t, err)
	require.Nil(t, blocked)
	require.JSONEq(t, `{"type":"response.create","reasoning":{"effort":"disabled"},"include":["reasoning.encrypted_content"]}`, string(out))
	_, blocked, err = svc.applyOpenAIFastPolicyToWSResponseCreate(context.Background(), rawChatCompletionsTestAccount(), model, []byte(`{"type":"response.create","reasoning":{"effort":"none"}}`))
	require.NoError(t, err)
	require.NotNil(t, blocked)
	out, _, err = svc.applyOpenAIFastPolicyToWSResponseCreate(context.Background(), rawChatCompletionsTestAccount(), "gpt-4o", frame)
	require.NoError(t, err)
	require.Equal(t, frame, out)
}
