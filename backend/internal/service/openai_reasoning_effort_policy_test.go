package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func groupEffortContext(ctx context.Context, platform, limit, action string) context.Context {
	return context.WithValue(ctx, ctxkey.Group, &Group{ID: 63, Hydrated: true, Status: StatusActive, Platform: platform, MaxReasoningEffort: limit, MaxReasoningEffortOverLimit: action})
}

func TestGPT63GroupEffortCommittedSSE(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", nil)
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	_, err := c.Writer.WriteString(": keepalive\n\n")
	require.NoError(t, err)
	writeOpenAIReasoningEffortPolicyDeniedResponse(c, &ReasoningEffortOverLimitError{Requested: "persistent", Max: "max"})
	require.True(t, IsResponseCommitted(c))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, 1, strings.Count(recorder.Body.String(), "event: response.failed"))
	require.Contains(t, recorder.Body.String(), `"code":"permission_error"`)
}

func TestGPT63ActiveConfigurationUpdate(t *testing.T) {
	const model = "gpt-6.3-astra"
	const prefix = `{"type":"configuration_update","reasoning":{"effort":"disabled"}}`
	for _, value := range []string{"low", "none", "max", "DISABLED"} {
		body := []byte(fmt.Sprintf(`{"input":[%s,{"type":"configuration\u005fupdate","reasoning":{"effort":%q}},{"type":"configuration_update","reasoning":{"effort":"future"}},{"type":"configuration_update","reasoning":{"effort":""}}]}`, prefix, value))
		out, changed, err := applyReasoningEffortPolicy(body, model, "medium", "deny")
		exceeds := value == "max" || value == "DISABLED"
		require.Equal(t, exceeds, IsReasoningEffortPolicyDenied(err))
		require.False(t, changed)
		require.Equal(t, body, out)
		out, changed, err = applyReasoningEffortPolicy(body, model, "medium", "downgrade")
		require.NoError(t, err)
		require.Equal(t, exceeds, changed)
		require.Equal(t, prefix, gjson.GetBytes(out, "input.0").Raw)
		if exceeds {
			require.Equal(t, "medium", gjson.GetBytes(out, "input.1.reasoning.effort").String())
		}
		again, changed, err := applyReasoningEffortPolicy(out, model, "medium", "deny")
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, out, again)
	}
}

func TestOpenAIReasoningEffortUpdateUsage(t *testing.T) {
	for _, tc := range []struct{ model, update, want string }{
		{"gpt-6.3-astra", "max", "max"},
		{"gpt-6.3-astra", "disabled", ""},
		{"gpt-5.6-sol", "disabled", "medium"},
		{"gpt-5.6-sol", "none", ""},
		{"gpt-5.6-sol", "minimal", ""},
		{"gpt-6.1-terra", "none", "none"},
		{"gpt-5.5", "max", "xhigh"},
		{"gpt-5.5", "future", "medium"},
	} {
		t.Run(tc.model+"/"+tc.update, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"reasoning":{"effort":"low"},"input":[{"type":"configuration\u005fupdate","reasoning":{"effort":"medium"}},{"type":"configuration\u005fupdate","reasoning":{"effort":%q}},{"type":"configuration\u005fupdate","reasoning":{"effort":"future"}},{"type":"message","reasoning":{"effort":"high"}}]}`, tc.update))
			parsed, err := getOpenAIRequestBodyMap(nil, body)
			require.NoError(t, err)
			got := extractOpenAIReasoningEffortFromBody(body, tc.model, "gpt-5-high")
			require.Equal(t, got, extractOpenAIReasoningEffort(parsed, tc.model, "gpt-5-high"))
			if tc.want == "" {
				require.Nil(t, got)
			} else {
				require.NotNil(t, got)
				require.Equal(t, tc.want, *got)
			}
		})
	}
	for _, raw := range []string{`{"reasoning":{"effort":null},"reasoning_effort":"low"}`, `{"reasoning_effort":""}`} {
		parsed, err := getOpenAIRequestBodyMap(nil, []byte(raw))
		require.NoError(t, err)
		require.Nil(t, extractOpenAIReasoningEffort(parsed, "gpt-5-high"))
		require.Nil(t, extractOpenAIReasoningEffortFromBody([]byte(raw), "gpt-5-high"))
	}
}

func TestGPT63ConfigurationUpdateHTTPUsage(t *testing.T) {
	for _, route := range []string{"native", "passthrough", "responses-shape"} {
		for _, limit := range []string{"", "high"} {
			t.Run(route+"/"+limit, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				if route == "passthrough" {
					account.Extra = map[string]any{"openai_passthrough": true}
					account.Credentials["model_mapping"] = map[string]any{"gpt-6.3-astra": "gpt-5.5"}
				}
				body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"max"}},{"type":"configuration_update","reasoning":{"effort":"max"}},{"type":"configuration_update","reasoning":{"effort":"future"}},{"role":"user","content":"hi"}]}`)
				ctx := groupEffortContext(context.Background(), PlatformOpenAI, limit, "downgrade")
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", nil)
				contentType, response := "application/json", `{"id":"resp_effort","output":[],"usage":{"input_tokens":1,"output_tokens":2}}`
				if route == "responses-shape" {
					contentType = "text/event-stream"
					response = `data: {"type":"response.completed","response":` + response + "}\n\n"
				}
				upstream := &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{contentType}},
					Body: io.NopCloser(strings.NewReader(response)),
				}}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
				var result *OpenAIForwardResult
				var err error
				if route == "responses-shape" {
					result, err = svc.forwardAsChatCompletions(ctx, c, account, body, "", "", false)
				} else {
					result, err = svc.Forward(ctx, c, account, body)
				}
				require.NoError(t, err)
				want := firstNonEmpty(limit, "max")
				require.Equal(t, "low", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
				require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, "input.0.reasoning.effort").String())
				require.Equal(t, want, gjson.GetBytes(upstream.lastBody, "input.1.reasoning.effort").String())
				require.NotNil(t, result.ReasoningEffort)
				require.Equal(t, want, *result.ReasoningEffort)
			})
		}
	}
}

func TestGPT63GroupEffortHTTP(t *testing.T) {
	const astra = "gpt-6.3-astra-2026-12-11"
	for _, route := range []string{"native", "passthrough", "chat", "raw", "fallback", "messages", "responses-shape"} {
		for _, action := range []string{"deny", "downgrade"} {
			t.Run(route+"/"+action, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				model := "public"
				account.Credentials["model_mapping"] = map[string]any{model: astra}
				fields := `"input":"hi","reasoning":{"summary":"auto","experimental":{"persistent":{},"other":1}}`
				switch route {
				case "passthrough":
					model = astra
					account.Extra = map[string]any{"openai_passthrough": true}
					account.Credentials["model_mapping"] = map[string]any{model: "gpt-5.5"}
				case "chat", "raw":
					fields = `"messages":[{"role":"user","content":"hi"}],"reasoning_effort":"disabled"`
				case "messages":
					fields = `"messages":[{"role":"user","content":"hi"}],"max_tokens":100,"output_config":{"effort":"max"}`
				}
				body := []byte(fmt.Sprintf(`{"model":%q,%s}`, model, fields))
				ctx := groupEffortContext(context.Background(), PlatformComposite, "high", action)
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", strings.NewReader(string(body)))
				capture := &httpUpstreamRecorder{err: errors.New("capture outbound")}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
				var err error
				switch route {
				case "chat", "responses-shape":
					_, err = svc.forwardAsChatCompletions(ctx, c, account, body, "", "", false)
				case "raw":
					_, err = svc.forwardAsRawChatCompletions(ctx, c, account, body, "")
				case "fallback":
					_, err = svc.forwardResponsesViaRawChatCompletions(ctx, c, account, body)
				case "messages":
					_, err = svc.ForwardAsAnthropic(ctx, c, account, body, "", "")
				default:
					_, err = svc.Forward(ctx, c, account, body)
				}
				if action == "deny" {
					require.True(t, IsReasoningEffortPolicyDenied(err), "%v", err)
					require.Equal(t, http.StatusForbidden, recorder.Code)
					require.Empty(t, capture.requests)
					return
				}
				require.NotNil(t, capture.lastReq, "%v", err)
				sent := gjson.ParseBytes(capture.lastBody)
				path := "reasoning.effort"
				if route == "raw" || route == "fallback" {
					path = "reasoning_effort"
				}
				require.Equal(t, "high", sent.Get(path).String())
				require.False(t, sent.Get("reasoning.experimental.persistent").Exists())
				if route == "native" || route == "passthrough" {
					require.Equal(t, "auto", sent.Get("reasoning.summary").String())
					require.EqualValues(t, 1, sent.Get("reasoning.experimental.other").Int())
				}
			})
		}
	}
}

func TestGPT63CompositeBridgeCeiling(t *testing.T) {
	account := rawChatCompletionsTestAccount()
	account.Credentials["model_mapping"] = map[string]any{"public": "gpt-6.3-astra"}
	ctx := groupEffortContext(context.Background(), PlatformComposite, "high", "deny")
	for _, route := range []string{"responses", "chat", "messages", "native-responses", "native-chat", "native-messages"} {
		t.Run(route, func(t *testing.T) {
			body := []byte(`{"model":"public","reasoning":{"experimental":{"persistent":{}}}}`)
			if strings.Contains(route, "chat") {
				body = []byte(`{"model":"public","reasoning_effort":"disabled"}`)
			} else if strings.Contains(route, "messages") {
				body = []byte(`{"model":"public","output_config":{"effort":"max"}}`)
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", nil)
			var gateway GatewayService
			var native OpenAIGatewayService
			var err error
			switch route {
			case "responses":
				_, err = gateway.ForwardAsResponses(ctx, c, account, body, nil)
			case "chat":
				_, err = gateway.ForwardAsChatCompletions(ctx, c, account, body, nil)
			case "messages":
				_, err = gateway.Forward(ctx, c, account, &ParsedRequest{Body: body, Model: "public"})
			case "native-responses":
				_, err = native.forwardResponsesViaNativeAnthropic(ctx, c, account, body, "")
			case "native-chat":
				_, err = native.forwardChatCompletionsViaNativeAnthropic(ctx, c, account, body, "")
			case "native-messages":
				_, err = native.forwardAnthropicViaNativeAnthropicEndpoint(ctx, c, account, body, "")
			}
			require.True(t, IsReasoningEffortPolicyDenied(err), "%v", err)
			require.Equal(t, http.StatusForbidden, rec.Code)
			require.True(t, IsResponseCommitted(c))
		})
	}
}

func TestGPT63GroupEffortWS(t *testing.T) {
	const astra = "gpt-6.3-astra"
	svc := &OpenAIGatewayService{}
	account := rawChatCompletionsTestAccount()
	for _, fields := range []string{`"reasoning":{"effort":"disabled"}`, `"reasoning":{"experimental":{"persistent":{}}}`, `"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`} {
		frame := []byte(`{"type":"response.create",` + fields + `}`)
		for _, tc := range []struct {
			model, limit, action string
			blocked, changed     bool
		}{
			{astra, "max", "deny", true, false}, {astra, "max", "downgrade", false, true}, {astra, "", "deny", false, false}, {"gpt-5.5", "max", "deny", false, false},
		} {
			ctx := groupEffortContext(context.Background(), PlatformOpenAI, tc.limit, tc.action)
			out, blocked, err := svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, tc.model, frame)
			require.NoError(t, err)
			require.Equal(t, tc.blocked, blocked != nil)
			if tc.changed {
				require.Contains(t, string(out), `"effort":"max"`)
				require.NotContains(t, string(out), "experimental")
			} else {
				require.Equal(t, frame, out)
			}
		}
	}
}

func TestReasoningEffortMaxLegacyOnly(t *testing.T) {
	for _, model := range []string{"gpt-5", "gpt-5-mini", "gpt-5.1-codex", "gpt-5.2-pro", "gpt-5.3-codex-spark", "openai/gpt_5.4-mini", "gpt-5.5-pro-2026-07-01-high", "gpt-5.5-openai-compact"} {
		require.Equal(t, "xhigh", normalizeOpenAIReasoningEffortForModel("MAX", model), model)
	}
	for _, model := range []string{"", "custom", "gpt-5.50", "gpt-5.5-preview", "gpt-5.6", "gpt-6.3-astra", "vendor/my-model"} {
		require.Equal(t, "max", normalizeOpenAIReasoningEffortForModel("MAX", model), model)
	}
}

func TestOpenAIForwardedModelCooldownCompact(t *testing.T) {
	const requested, target = "gpt-5.4", "gpt-6.3-astra"
	account := modelUnavailableAccount(1)
	account.Credentials["compact_model_mapping"] = map[string]any{requested: target}
	account.Extra[modelRateLimitsKey] = map[string]any{target: map[string]any{"rate_limit_reset_at": time.Now().Add(time.Hour).Format(time.RFC3339)}}
	repo := &schedulerTestOpenAIAccountRepo{accounts: []Account{account, modelUnavailableAccount(2)}}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), accountRepo: repo}
	for _, compact := range []bool{true, false} {
		selected, err := svc.selectAccountForModelWithExclusions(context.Background(), nil, PlatformOpenAI, "", requested, nil, compact, 0, "", AccountCapabilityChat)
		require.NoError(t, err)
		if compact {
			require.EqualValues(t, 2, selected.ID)
		} else {
			require.EqualValues(t, 1, selected.ID)
		}
	}
}

func TestOpenAIForwardedModelCooldown(t *testing.T) {
	const actual = "gpt-6.3-astra"
	for _, passthrough := range []bool{false, true} {
		account := modelUnavailableAccount(1)
		requested, mapped := "public", "openai/"+actual
		account.Type = AccountTypeOAuth
		if passthrough {
			requested, mapped = actual, "different"
			account.Type = AccountTypeAPIKey
		}
		account.Credentials["model_mapping"] = map[string]any{requested: mapped, "gpt-5.5": "gpt-5.5"}
		for _, key := range []string{actual, mapped} {
			account.Extra = map[string]any{"openai_passthrough": passthrough, modelRateLimitsKey: map[string]any{key: map[string]any{"rate_limit_reset_at": time.Now().Add(time.Hour).Format(time.RFC3339)}}}
			require.Equal(t, actual, canonicalOpenAIAccountSchedulingModel(&account, requested))
			require.Positive(t, account.GetModelRateLimitRemainingTime(requested), key)
			require.Zero(t, account.GetModelRateLimitRemainingTime("gpt-5.5"))
			repo := &schedulerTestOpenAIAccountRepo{accounts: []Account{account, modelUnavailableAccount(2)}}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), accountRepo: repo}
			selected, err := svc.selectAccountForModelWithExclusions(context.Background(), nil, PlatformOpenAI, "", requested, nil, false, 0, "", AccountCapabilityChat)
			require.NoError(t, err)
			require.EqualValues(t, 2, selected.ID)
		}
	}
}
