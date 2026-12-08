//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/model"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestBuildGrokResponsesRequestUsesOfficialCLIUserAgent(t *testing.T) {
	account := &Account{Platform: PlatformGrok, Type: AccountTypeOAuth}

	req, err := buildGrokResponsesRequest(context.Background(), nil, account, []byte(`{"model":"grok-4.3"}`), "access-token")

	require.NoError(t, err)
	require.Equal(t, grokOfficialOAuthUserAgent, req.Header.Get("User-Agent"))
}

func TestPatchGrokResponsesBodySetsMappedModelAndDropsUnsupportedFields(t *testing.T) {
	t.Parallel()

	body := []byte(`{
		"model": "grok",
		"input": "hello",
		"prompt_cache_retention": "24h",
		"safety_identifier": "user-1",
		"reasoning": {"effort": "high"}
	}`)

	patched, err := patchGrokResponsesBody(body, "grok-4.3")
	require.NoError(t, err)
	require.True(t, json.Valid(patched))
	require.Equal(t, "grok-4.3", gjson.GetBytes(patched, "model").String())
	require.False(t, gjson.GetBytes(patched, "prompt_cache_retention").Exists())
	require.False(t, gjson.GetBytes(patched, "safety_identifier").Exists())
	require.Equal(t, "high", gjson.GetBytes(patched, "reasoning.effort").String())
}

func TestPatchGrokResponsesBodyDropsOrphanedToolChoice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		body           string
		wantToolChoice bool
	}{
		{
			name: "missing tools",
			body: `{"input":"hello","tool_choice":"auto"}`,
		},
		{
			name: "null tools",
			body: `{"input":"hello","tools":null,"tool_choice":"auto"}`,
		},
		{
			name: "empty tools",
			body: `{"input":"hello","tools":[],"tool_choice":"auto"}`,
		},
		{
			name:           "tools present",
			body:           `{"input":"hello","tools":[{"type":"function","name":"lookup"}],"tool_choice":"auto"}`,
			wantToolChoice: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			patched, err := patchGrokResponsesBody([]byte(tt.body), "grok-4.3")
			require.NoError(t, err)
			require.True(t, json.Valid(patched))
			require.Equal(t, tt.wantToolChoice, gjson.GetBytes(patched, "tool_choice").Exists())
		})
	}
}

func TestExtractGrokResponsesReasoningEffortSupportsOpenAICompatibleField(t *testing.T) {
	t.Parallel()

	effort := extractOpenAIReasoningEffortFromBody(
		[]byte(`{"model":"grok-4.3","reasoning_effort":"high"}`),
		"grok-4.3",
	)
	require.NotNil(t, effort)
	require.Equal(t, "high", *effort)
}

func TestBuildGrokResponsesRequestUsesAccountBaseURLAndBearerToken(t *testing.T) {
	t.Setenv(xai.EnvAllowUnsafeURLOverrides, "true")

	account := &Account{
		Platform: PlatformGrok,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"base_url": "https://xai.test/v1/",
		},
	}

	req, err := buildGrokResponsesRequest(context.Background(), nil, account, []byte(`{"model":"grok-4.3"}`), "access-token")
	require.NoError(t, err)
	require.Equal(t, http.MethodPost, req.Method)
	require.Equal(t, "https://xai.test/v1/responses", req.URL.String())
	require.Equal(t, "Bearer access-token", req.Header.Get("Authorization"))
	require.Equal(t, "application/json", req.Header.Get("Content-Type"))
	require.Contains(t, req.Header.Get("Accept"), "text/event-stream")

	data, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.Equal(t, `{"model":"grok-4.3"}`, strings.TrimSpace(string(data)))
}

func TestBuildGrokResponsesRequestRejectsUnsafeAccountBaseURL(t *testing.T) {
	t.Parallel()

	account := &Account{
		Platform: PlatformGrok,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"base_url": "https://xai.test/v1?token=secret",
		},
	}

	_, err := buildGrokResponsesRequest(context.Background(), nil, account, []byte(`{"model":"grok-4.3"}`), "access-token")
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid base url")
}

func TestForwardAsChatCompletionsForGrokUsesXAIChatCompletionsAndSnapshots(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body := []byte(`{"model":"grok","messages":[{"role":"user","content":"hi"}],"stream":false}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	account := &Account{
		ID:          51,
		Name:        "grok",
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token": "access-token",
			"expires_at":   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"base_url":     xai.DefaultCLIBaseURL,
		},
	}
	repo := &grokQuotaAccountRepo{
		mockAccountRepoForPlatform: &mockAccountRepoForPlatform{
			accountsByID: map[int64]*Account{51: account},
		},
	}
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":                   []string{"application/json"},
			"Xai-Request-Id":                 []string{"xai-req"},
			"X-Ratelimit-Limit-Requests":     []string{"10"},
			"X-Ratelimit-Remaining-Requests": []string{"9"},
			"X-Ratelimit-Limit-Tokens":       []string{"1000"},
			"X-Ratelimit-Remaining-Tokens":   []string{"990"},
		},
		Body: io.NopCloser(strings.NewReader(`{"id":"chatcmpl","object":"chat.completion","model":"grok-4.3","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":2}}`)),
	}}
	svc := &OpenAIGatewayService{
		httpUpstream:      upstream,
		grokTokenProvider: NewGrokTokenProvider(repo, nil),
		accountRepo:       repo,
	}

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
	require.NoError(t, err)
	require.Equal(t, xai.DefaultCLIBaseURL+"/chat/completions", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer access-token", upstream.lastReq.Header.Get("Authorization"))
	require.Equal(t, "grok-4.3", gjson.GetBytes(upstream.lastBody, "model").String())
	require.Equal(t, "grok", result.Model)
	require.Equal(t, "grok-4.3", result.UpstreamModel)
	require.Equal(t, 1, result.Usage.InputTokens)
	require.Equal(t, 2, result.Usage.OutputTokens)
	require.NotNil(t, repo.updates[51][grokQuotaSnapshotExtraKey])
	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestForwardGrokAPIKeyResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv(xai.EnvAllowUnsafeURLOverrides, "false")
	body := []byte(`{"model":"grok-4.3","input":"hi"}`)
	for _, tc := range []struct {
		name, key, baseURL, wantError string
	}{
		{"success", "  xai-fixture  ", "https://api.x.ai", ""},
		{"blank key", "  ", xai.DefaultBaseURL, "api_key not found in credentials"},
		{"invalid URL", "xai-fixture", "https://example.invalid/v1?token=secret", "invalid base url"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{
				Platform:    PlatformGrok,
				Type:        AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": tc.key, "base_url": tc.baseURL},
			}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":"resp_grok_apikey","object":"response","model":"grok-4.3","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":5,"output_tokens":3}}`)),
			}}
			svc := &OpenAIGatewayService{httpUpstream: upstream}

			result, err := svc.Forward(c.Request.Context(), c, account, body)
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				require.Nil(t, upstream.lastReq)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, upstream.lastReq)
			require.Equal(t, "https://api.x.ai/v1/responses", upstream.lastReq.URL.String())
			require.Equal(t, "Bearer xai-fixture", upstream.lastReq.Header.Get("Authorization"))
			require.Empty(t, upstream.lastReq.UserAgent())
			require.Equal(t, http.StatusOK, recorder.Code)
			require.Equal(t, "ok", gjson.Get(recorder.Body.String(), "output.0.content.0.text").String())
			require.Equal(t, "resp_grok_apikey", result.ResponseID)
			require.Equal(t, 5, result.Usage.InputTokens)
			require.Equal(t, 3, result.Usage.OutputTokens)
		})
	}
}

func TestForwardGrokResponsesContextLengthExceeded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		flatBody = `{"code":"invalid-argument","error":"Failed to start sampling: [input_too_large] The prompt is too long for this model’s context window (612345 tokens > 500000 tokens)"}`
		noCounts = `{"code":"invalid-argument","error":"[input_too_large] The prompt is too long"}`
		message  = "The prompt is too long for this model's context window"
	)
	for _, tc := range []struct {
		name, body, windowHeader, wantWindow, wantErrorType, wantCode, wantMessage string
		upstreamStatus, wantStatus                                                 int
		stream, adminRule, customCodeExcluded, failover, keepalive, committed      bool
	}{
		{name: "positive header wins", body: flatBody, windowHeader: " 2000000 ", wantWindow: "2000000", wantCode: "context_length_exceeded", wantMessage: message + " (612345 tokens > 500000 tokens)"},
		{name: "fallback window for streaming request", body: flatBody, stream: true, wantWindow: "500000", wantCode: "context_length_exceeded", wantMessage: message + " (612345 tokens > 500000 tokens)"},
		{name: "invalid header falls back to body", body: `{"error":{"message":"[INPUT_TOO_LARGE] (12 tokens > 10 tokens)"}}`, windowHeader: "0", wantWindow: "10", wantCode: "context_length_exceeded", wantMessage: message + " (12 tokens > 10 tokens)"},
		{name: "no counts", body: noCounts, wantCode: "context_length_exceeded", wantMessage: message},
		{name: "overflow counts and negative header", body: `{"error":"[input_too_large] (612345 tokens > 9223372036854775808 tokens)"}`, windowHeader: "-5", wantCode: "context_length_exceeded", wantMessage: message},
		{name: "inconsistent comparison", body: `{"error":"[input_too_large] (8 tokens > 10 tokens)"}`, wantCode: "context_length_exceeded", wantMessage: message},
		{name: "no marker", body: `{"code":"invalid-argument","error":"The prompt is too long for this model’s context window"}`, windowHeader: "500000", wantStatus: http.StatusBadGateway, wantErrorType: "upstream_error"},
		{name: "marker only in unrelated field", body: `{"error":"invalid tool schema","request":"[input_too_large]"}`, windowHeader: "500000", wantStatus: http.StatusBadGateway, wantErrorType: "upstream_error"},
		{name: "non-400 remains failover", body: flatBody, upstreamStatus: http.StatusServiceUnavailable, failover: true},
		{name: "administrator rule retains precedence", body: flatBody, windowHeader: "500000", adminRule: true, wantStatus: http.StatusTeapot, wantErrorType: "upstream_error", wantMessage: "administrator error message"},
		{name: "custom account codes retain precedence", body: flatBody, windowHeader: "500000", customCodeExcluded: true, wantStatus: http.StatusInternalServerError, wantErrorType: "upstream_error", wantMessage: "Upstream gateway error"},
		{name: "compact keepalive emits one terminal frame", body: noCounts, keepalive: true, wantCode: "context_length_exceeded", wantMessage: message},
		{name: "already terminal does not append another error", body: noCounts, committed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			body := []byte(`{"model":"grok-4.3","input":"fixture"}`)
			if tc.stream {
				body = []byte(`{"model":"grok-4.3","input":"fixture","stream":true}`)
			}
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
			account := &Account{ID: 54, Platform: PlatformGrok, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"api_key":                    "xai-fixture",
				"temp_unschedulable_enabled": true,
				"temp_unschedulable_rules": []any{map[string]any{
					"error_code":       float64(http.StatusBadRequest),
					"keywords":         []any{"failed to start sampling: [input_too_large]"},
					"duration_minutes": float64(10),
				}},
			}}
			if tc.customCodeExcluded {
				account.Credentials["custom_error_codes_enabled"] = true
				account.Credentials["custom_error_codes"] = []any{float64(http.StatusTooManyRequests)}
			}
			if tc.adminRule {
				ruleSvc := &ErrorPassthroughService{}
				rule := newNonFailoverPassthroughRule(http.StatusBadRequest, "[input_too_large]", http.StatusTeapot, tc.wantMessage)
				rule.Platforms = []string{PlatformOpenAI}
				rule.SkipMonitoring = true
				ruleSvc.setLocalCache([]*model.ErrorPassthroughRule{rule})
				BindErrorPassthroughService(c, ruleSvc)
			}
			if tc.keepalive {
				// Start the real compact writer and emit its first comment synchronously.
				c.Request.URL.Path = "/v1/responses/compact"
				MarkOpenAICompactClientStream(c)
				stop := StartOpenAICompactSSEKeepalive(c, time.Hour)
				defer stop()
				value, exists := c.Get(openAICompactSSEKeepaliveKey)
				require.True(t, exists)
				require.True(t, value.(*openAICompactSSEKeepalive).beat())
			}
			if tc.committed {
				MarkResponseCommitted(c)
				c.String(http.StatusBadRequest, "already terminal")
			}
			status := tc.upstreamStatus
			if status == 0 {
				status = http.StatusBadRequest
			}
			headers := make(http.Header)
			headers.Set("Content-Type", "application/json")
			headers.Set("X-Ratelimit-Limit-Requests", "10")
			if tc.windowHeader != "" {
				headers.Set("X-Grok-Context-Window", tc.windowHeader)
			}
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: status,
				Header:     headers,
				Body:       io.NopCloser(strings.NewReader(tc.body)),
			}}
			repo := &grokQuotaAccountRepo{}
			cfg := &config.Config{}
			svc := &OpenAIGatewayService{
				httpUpstream:     upstream,
				accountRepo:      repo,
				rateLimitService: NewRateLimitService(repo, nil, cfg, nil, nil),
			}

			result, err := svc.Forward(c.Request.Context(), c, account, body)
			require.Error(t, err)
			require.Nil(t, result)
			require.Len(t, upstream.requests, 1)
			require.NotNil(t, repo.updates[account.ID][grokQuotaSnapshotExtraKey])
			require.Equal(t, tc.wantWindow, recorder.Result().Header.Get("X-Grok-Context-Window"))
			if tc.failover {
				require.ErrorAs(t, err, new(*UpstreamFailoverError))
				require.Equal(t, 1, repo.tempUnschedCalls)
				require.Empty(t, recorder.Body.String())
				return
			}
			require.NotErrorAs(t, err, new(*UpstreamFailoverError))
			require.Zero(t, repo.tempUnschedCalls)
			require.Nil(t, account.TempUnschedulableUntil)
			if tc.committed {
				require.Equal(t, "already terminal", recorder.Body.String())
				return
			}
			if tc.keepalive {
				require.True(t, IsResponseCommitted(c))
				require.Equal(t, http.StatusOK, recorder.Code)
				require.Equal(t, 1, strings.Count(recorder.Body.String(), "event: response.failed\n"))
				require.Contains(t, recorder.Body.String(), `"code":"`+tc.wantCode+`"`)
				return
			}
			wantStatus, wantType := tc.wantStatus, tc.wantErrorType
			if wantStatus == 0 {
				wantStatus, wantType = http.StatusBadRequest, "invalid_request_error"
			}
			require.Equal(t, wantStatus, recorder.Code)
			require.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
			require.True(t, json.Valid(recorder.Body.Bytes()), "expected exactly one JSON response")
			require.Equal(t, wantType, gjson.GetBytes(recorder.Body.Bytes(), "error.type").String())
			require.Equal(t, tc.wantCode, gjson.GetBytes(recorder.Body.Bytes(), "error.code").String())
			if tc.wantMessage != "" {
				require.Equal(t, tc.wantMessage, gjson.GetBytes(recorder.Body.Bytes(), "error.message").String())
			}
			if tc.wantCode != "" || tc.adminRule || tc.customCodeExcluded {
				require.True(t, IsResponseCommitted(c))
			}
			if tc.adminRule {
				require.True(t, c.GetBool(OpsSkipPassthroughKey))
			}
		})
	}
}

func TestForwardGrokResponsesStreamingUsesXAIResponsesAndSnapshots(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body := []byte(`{"model":"grok","input":"hi","stream":true,"reasoning_effort":"high"}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("OpenAI-Beta", "responses=experimental")

	account := &Account{
		ID:          52,
		Name:        "grok",
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token": "access-token",
			"expires_at":   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"base_url":     xai.DefaultCLIBaseURL,
		},
	}
	repo := &grokQuotaAccountRepo{
		mockAccountRepoForPlatform: &mockAccountRepoForPlatform{
			accountsByID: map[int64]*Account{52: account},
		},
	}
	upstreamBody := strings.Join([]string{
		`data: {"type":"response.output_text.delta","sequence_number":0,"delta":"ok"}`,
		"",
		"event: ping",
		`data: {"type":"ping","cost":"0.25"}`,
		"",
		`data: {"type":"response.completed","sequence_number":1,"response":{"id":"resp_grok","model":"grok-4.3","usage":{"input_tokens":5,"output_tokens":3,"input_tokens_details":{"cached_tokens":2}}}}`,
		"",
	}, "\n")
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":                   []string{"text/event-stream"},
			"Xai-Request-Id":                 []string{"xai-stream-req"},
			"X-Ratelimit-Limit-Requests":     []string{"10"},
			"X-Ratelimit-Remaining-Requests": []string{"8"},
			"X-Ratelimit-Limit-Tokens":       []string{"1000"},
			"X-Ratelimit-Remaining-Tokens":   []string{"990"},
		},
		Body: io.NopCloser(strings.NewReader(upstreamBody)),
	}}
	svc := &OpenAIGatewayService{
		httpUpstream:      upstream,
		grokTokenProvider: NewGrokTokenProvider(repo, nil),
		accountRepo:       repo,
	}

	result, err := svc.forwardGrokResponses(context.Background(), c, account, body, "grok", true, time.Now())
	require.NoError(t, err)
	require.Equal(t, xai.DefaultCLIBaseURL+"/responses", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer access-token", upstream.lastReq.Header.Get("Authorization"))
	require.Equal(t, "responses=experimental", upstream.lastReq.Header.Get("OpenAI-Beta"))
	require.Equal(t, "grok-4.3", gjson.GetBytes(upstream.lastBody, "model").String())
	require.Equal(t, "high", gjson.GetBytes(upstream.lastBody, "reasoning_effort").String())
	require.True(t, gjson.GetBytes(upstream.lastBody, "stream").Bool())
	require.True(t, result.Stream)
	require.Equal(t, "resp_grok", result.ResponseID)
	require.Equal(t, "xai-stream-req", result.RequestID)
	require.Equal(t, 5, result.Usage.InputTokens)
	require.Equal(t, 3, result.Usage.OutputTokens)
	require.Equal(t, 2, result.Usage.CacheReadInputTokens)
	require.NotNil(t, result.ReasoningEffort)
	require.Equal(t, "high", *result.ReasoningEffort)
	require.Contains(t, recorder.Header().Get("Content-Type"), "text/event-stream")
	require.Contains(t, recorder.Body.String(), "response.output_text.delta")
	require.NotContains(t, recorder.Body.String(), "event: ping")
	require.NotContains(t, recorder.Body.String(), `"type":"ping"`)
	require.Contains(t, recorder.Body.String(), ": ping\n\n")
	require.NotNil(t, repo.updates[52][grokQuotaSnapshotExtraKey])
}

func TestForwardAsChatCompletionsForGrokStreamingUsesRawXAIChatCompletions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body := []byte(`{"model":"grok","messages":[{"role":"user","content":"hi"}],"stream":true}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	account := &Account{
		ID:          53,
		Name:        "grok",
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token": "access-token",
			"expires_at":   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"base_url":     xai.DefaultCLIBaseURL,
		},
	}
	repo := &grokQuotaAccountRepo{
		mockAccountRepoForPlatform: &mockAccountRepoForPlatform{
			accountsByID: map[int64]*Account{53: account},
		},
	}
	upstreamBody := strings.Join([]string{
		`data: {"id":"chatcmpl_grok","object":"chat.completion.chunk","model":"grok-4.3","choices":[{"index":0,"delta":{"content":"ok"}}]}`,
		"",
		`data: {"id":"chatcmpl_grok","object":"chat.completion.chunk","model":"grok-4.3","choices":[],"usage":{"prompt_tokens":6,"completion_tokens":4,"total_tokens":10,"prompt_tokens_details":{"cached_tokens":1}}}`,
		"",
		"data: [DONE]",
		"",
	}, "\n")
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":                   []string{"text/event-stream"},
			"X-Request-Id":                   []string{"chat-stream-req"},
			"X-Ratelimit-Limit-Requests":     []string{"10"},
			"X-Ratelimit-Remaining-Requests": []string{"7"},
		},
		Body: io.NopCloser(strings.NewReader(upstreamBody)),
	}}
	svc := &OpenAIGatewayService{
		cfg:               rawChatCompletionsTestConfig(),
		httpUpstream:      upstream,
		grokTokenProvider: NewGrokTokenProvider(repo, nil),
		accountRepo:       repo,
	}

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
	require.NoError(t, err)
	require.Equal(t, xai.DefaultCLIBaseURL+"/chat/completions", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer access-token", upstream.lastReq.Header.Get("Authorization"))
	require.Equal(t, "text/event-stream", upstream.lastReq.Header.Get("Accept"))
	require.Equal(t, grokOfficialOAuthUserAgent, upstream.lastReq.Header.Get("User-Agent"))
	require.Equal(t, "grok-4.3", gjson.GetBytes(upstream.lastBody, "model").String())
	require.True(t, gjson.GetBytes(upstream.lastBody, "stream_options.include_usage").Bool())
	require.True(t, result.Stream)
	require.Equal(t, 6, result.Usage.InputTokens)
	require.Equal(t, 4, result.Usage.OutputTokens)
	require.Equal(t, 1, result.Usage.CacheReadInputTokens)
	require.Contains(t, recorder.Body.String(), "data: [DONE]")
	require.NotNil(t, repo.updates[53][grokQuotaSnapshotExtraKey])
}

func TestForwardAsAnthropicForGrokUsesXAIResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body := []byte(`{"model":"grok","max_tokens":32,"stream":false,"messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))

	account := &Account{
		ID:          54,
		Name:        "grok",
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{
			"access_token": "access-token",
			"expires_at":   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"base_url":     xai.DefaultCLIBaseURL,
		},
	}
	repo := &grokQuotaAccountRepo{
		mockAccountRepoForPlatform: &mockAccountRepoForPlatform{
			accountsByID: map[int64]*Account{54: account},
		},
	}
	upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_grok_messages", "grok-4.3")}
	svc := &OpenAIGatewayService{
		httpUpstream:      upstream,
		grokTokenProvider: NewGrokTokenProvider(repo, nil),
		accountRepo:       repo,
	}

	result, err := svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
	require.NoError(t, err)
	require.Equal(t, xai.DefaultCLIBaseURL+"/responses", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer access-token", upstream.lastReq.Header.Get("Authorization"))
	require.Equal(t, grokOfficialOAuthUserAgent, upstream.lastReq.Header.Get("User-Agent"))
	require.Equal(t, "grok-4.3", gjson.GetBytes(upstream.lastBody, "model").String())
	require.True(t, gjson.GetBytes(upstream.lastBody, "stream").Bool())
	require.NotContains(t, string(upstream.lastBody), "chatgpt.com")
	require.Equal(t, "grok", result.Model)
	require.Equal(t, "grok-4.3", result.UpstreamModel)
	require.Equal(t, 5, result.Usage.InputTokens)
	require.Equal(t, 2, result.Usage.OutputTokens)
	require.Contains(t, recorder.Body.String(), `"type":"message"`)
	require.Contains(t, recorder.Body.String(), "ok")
}

func TestHandleGrokAccountUpstreamErrorTempUnschedulesReadinessStates(t *testing.T) {
	tests := []struct {
		name            string
		status          int
		headers         http.Header
		wantReason      string
		wantMinCooldown time.Duration
		wantMaxCooldown time.Duration
	}{
		{
			name:            "unauthorized reauth",
			status:          http.StatusUnauthorized,
			wantReason:      "grok oauth token unauthorized",
			wantMinCooldown: 10*time.Minute - time.Second,
			wantMaxCooldown: 10*time.Minute + time.Second,
		},
		{
			name:            "payment required",
			status:          http.StatusPaymentRequired,
			wantReason:      "grok payment required",
			wantMinCooldown: 30*time.Minute - time.Second,
			wantMaxCooldown: 30*time.Minute + time.Second,
		},
		{
			name:            "forbidden entitlement",
			status:          http.StatusForbidden,
			wantReason:      "grok entitlement or subscription tier denied",
			wantMinCooldown: 30*time.Minute - time.Second,
			wantMaxCooldown: 30*time.Minute + time.Second,
		},
		{
			name:            "rate limited retry after",
			status:          http.StatusTooManyRequests,
			headers:         http.Header{"Retry-After": []string{"45"}},
			wantReason:      "grok rate limited",
			wantMinCooldown: 44 * time.Second,
			wantMaxCooldown: 46 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := &Account{ID: 61, Platform: PlatformGrok, Type: AccountTypeOAuth}
			repo := &grokQuotaAccountRepo{}
			svc := &OpenAIGatewayService{accountRepo: repo}
			before := time.Now()

			svc.handleGrokAccountUpstreamError(context.Background(), account, tt.status, tt.headers, nil)

			require.True(t, svc.isOpenAIAccountRuntimeBlocked(account))
			require.Equal(t, 1, repo.tempUnschedCalls)
			require.Equal(t, account.ID, repo.lastTempUnschedID)
			require.Equal(t, tt.wantReason, repo.lastTempUnschedReason)
			require.True(t, repo.lastTempUnschedUntil.After(before.Add(tt.wantMinCooldown)))
			require.True(t, repo.lastTempUnschedUntil.Before(before.Add(tt.wantMaxCooldown)))
		})
	}
}

func TestHandleGrokAccountUpstreamErrorDoesNotShortenExistingPause(t *testing.T) {
	existingUntil := time.Now().Add(15 * time.Minute)
	account := &Account{
		ID:                      62,
		Platform:                PlatformGrok,
		Type:                    AccountTypeOAuth,
		TempUnschedulableUntil:  &existingUntil,
		TempUnschedulableReason: "existing pause",
	}
	repo := &grokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}

	svc.handleGrokAccountUpstreamError(context.Background(), account, http.StatusTooManyRequests, http.Header{"Retry-After": []string{"45"}}, nil)

	require.Equal(t, 1, repo.tempUnschedCalls)
	require.WithinDuration(t, existingUntil, repo.lastTempUnschedUntil, time.Second)
	value, ok := svc.openaiAccountRuntimeBlockUntil.Load(account.ID)
	require.True(t, ok)
	runtimeUntil, ok := value.(time.Time)
	require.True(t, ok)
	require.WithinDuration(t, existingUntil, runtimeUntil, time.Second)
}
