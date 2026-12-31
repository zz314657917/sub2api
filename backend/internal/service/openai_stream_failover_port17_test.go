package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func port17GatewayContext(ctx context.Context, path string) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, path, nil).WithContext(ctx)
	return c, rec
}

type port17BrokenSSE struct {
	*strings.Reader
	fail error
}

func (r port17BrokenSSE) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		return n, r.fail
	}
	return n, err
}

func TestPort17CompatSSETransportFailover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := &Account{ID: 17, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	http2 := errors.New("stream error: stream ID 41; INTERNAL_ERROR; private upstream detail")
	for _, messages := range []bool{false, true} {
		for _, buffered := range []bool{false, true} {
			for _, ticker := range []bool{false, true} {
				for _, state := range []string{"before", "heartbeat", "after", "unknown", "cancel", "local-limit"} {
					if buffered && state == "after" {
						continue
					}
					t.Run(fmt.Sprintf("messages=%v/buffered=%v/ticker=%v/%s", messages, buffered, ticker, state), func(t *testing.T) {
						cfg := &config.Config{}
						if ticker {
							cfg.Gateway.StreamDataIntervalTimeout = 10
						}
						svc := &OpenAIGatewayService{cfg: cfg}
						ctx, cancel := context.WithCancel(context.Background())
						defer cancel()
						path := "/v1/chat/completions"
						if messages {
							path = "/v1/messages"
						}
						c, rec := port17GatewayContext(ctx, path)
						data := "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_test\",\"status\":\"in_progress\"}}\n\n"
						cause := http2
						switch state {
						case "heartbeat":
							c.Header("Content-Type", "text/event-stream")
							require.NoError(t, writeOpenAIStreamComment(c, ":\n\n"))
						case "after":
							data += "data: {\"type\":\"response.output_text.delta\",\"delta\":\"visible\"}\n\n"
						case "unknown":
							_, _ = c.Writer.WriteString(": untracked\n\n")
						case "cancel":
							cancel()
						case "local-limit":
							cause = bufio.ErrTooLong
						}
						resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(port17BrokenSSE{strings.NewReader(data), cause})}
						var result *OpenAIForwardResult
						var err error
						switch {
						case messages && buffered:
							result, err = svc.handleAnthropicBufferedStreamingResponse(resp, c, account, "client", "billing", "mapped", time.Now())
						case messages:
							result, err = svc.handleAnthropicStreamingResponse(resp, c, account, "client", "billing", "mapped", time.Now())
						case buffered:
							result, err = svc.handleChatBufferedStreamingResponse(resp, c, account, "client", "billing", "mapped", time.Now())
						default:
							result, err = svc.handleChatStreamingResponse(resp, c, account, "client", "billing", "mapped", time.Now(), openAISilentRefusalMinRequestBodyBytes)
						}
						require.Error(t, err)
						var failover *UpstreamFailoverError
						if state == "before" || state == "heartbeat" {
							require.ErrorAs(t, err, &failover)
							code, _, ok := OpenAIStreamReadFailoverDetails(failover)
							require.True(t, ok)
							require.Equal(t, OpenAIUpstreamHTTP2StreamErrorCode, code)
							require.False(t, failover.RetryableOnSameAccount)
							require.Nil(t, result)
							require.NotContains(t, rec.Body.String(), "message_start")
							require.NotContains(t, string(failover.ResponseBody), "private upstream detail")
						} else {
							require.False(t, errors.As(err, &failover))
							if state == "after" {
								require.NotNil(t, result)
								require.Contains(t, rec.Body.String(), "visible")
								require.NotEmpty(t, c.GetString(OpsUpstreamErrorMessageKey))
							}
						}
					})
				}
			}
		}
	}
}

func TestPort17SSETerminalClientErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, event := range []string{"response.failed", "error"} {
		payload := `{"type":"` + event + `","error":{"type":"invalid_request_error","code":"unknown_parameter","param":"temperature","message":"invalid temperature"}}`
		if event == "response.failed" {
			payload = `{"type":"response.failed","response":{"status":"failed","error":{"type":"invalid_request_error","code":"unknown_parameter","param":"temperature","message":"invalid temperature"}}}`
		}
		data := "event: " + event + "\ndata: " + payload + "\n\n"
		for _, path := range []string{"managed", "passthrough", "managed-stream", "passthrough-stream", "chat", "chat-stream", "messages", "messages-stream"} {
			for _, compact := range []bool{false, true} {
				if compact && path != "managed" && path != "passthrough" {
					continue
				}
				t.Run(fmt.Sprintf("%s/%s/compact=%v", event, path, compact), func(t *testing.T) {
					c, rec := port17GatewayContext(context.Background(), "/v1/responses")
					svc := newNonStreamingFailoverService()
					account := newNonStreamingFailoverAccount()
					resp := newNonStreamingSSEResponse()
					resp.Body = io.NopCloser(strings.NewReader(data))
					if compact {
						MarkOpenAICompactClientStream(c)
						stop := StartOpenAICompactSSEKeepalive(c, compactKeepaliveTestInterval)
						defer stop()
						waitForCompactKeepalive()
					}
					var err error
					switch path {
					case "managed":
						_, err = svc.handleSSEToJSON(resp, c, account, []byte(data), "model", "model")
					case "passthrough":
						_, err = svc.handlePassthroughSSEToJSON(resp, c, account, []byte(data), "model", "model")
					case "managed-stream":
						_, err = svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
					case "passthrough-stream":
						_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
					case "chat":
						_, err = svc.handleChatBufferedStreamingResponse(resp, c, account, "model", "model", "model", time.Now())
					case "chat-stream":
						_, err = svc.handleChatStreamingResponse(resp, c, account, "model", "model", "model", time.Now(), 1)
					case "messages":
						_, err = svc.handleAnthropicBufferedStreamingResponse(resp, c, account, "model", "model", "model", time.Now())
					case "messages-stream":
						_, err = svc.handleAnthropicStreamingResponse(resp, c, account, "model", "model", "model", time.Now())
					}
					require.Error(t, err)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(err, &failover))
					require.True(t, c.GetBool(OpsRequestScopedErrorKey))
					require.Contains(t, rec.Body.String(), "unknown_parameter")
					if compact || path == "managed-stream" || path == "passthrough-stream" {
						require.Equal(t, http.StatusOK, rec.Code)
						mark, ok := GetOpsStreamError(c)
						require.True(t, ok)
						require.Equal(t, http.StatusBadRequest, mark.IntendedStatus)
						if compact {
							require.Equal(t, 1, strings.Count(rec.Body.String(), "event: response.failed"))
						}
					} else {
						require.Equal(t, http.StatusBadRequest, rec.Code)
						require.Equal(t, "invalid_request_error", gjson.GetBytes(rec.Body.Bytes(), "error.type").String())
					}
				})
			}
		}
	}
}

func TestPort17CompatSSELocalHTTPTruncation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Content-Length", "1024")
		_, _ = io.WriteString(w, ": upstream heartbeat\n\n")
	}))
	defer server.Close()
	for _, messages := range []bool{false, true} {
		resp, err := server.Client().Get(server.URL)
		require.NoError(t, err)
		c, _ := port17GatewayContext(context.Background(), "/v1/chat/completions")
		s := &OpenAIGatewayService{}
		a := &Account{ID: 17, Platform: PlatformOpenAI}
		if messages {
			_, err = s.handleAnthropicStreamingResponse(resp, c, a, "model", "model", "wire", time.Now())
		} else {
			_, err = s.handleChatStreamingResponse(resp, c, a, "model", "model", "wire", time.Now(), 1)
		}
		_ = resp.Body.Close()
		var failover *UpstreamFailoverError
		require.ErrorAs(t, err, &failover)
		code, _, ok := OpenAIStreamReadFailoverDetails(failover)
		require.True(t, ok)
		require.Equal(t, OpenAIUpstreamStreamReadErrorCode, code)
	}
}

type port17CooldownRepo struct {
	stubOpenAIAccountRepo
	latest           *Account
	modelScope       string
	accountFallbacks int
	accountOverrides int
}

func (r *port17CooldownRepo) GetByID(context.Context, int64) (*Account, error) { return r.latest, nil }
func (r *port17CooldownRepo) SetRateLimited(_ context.Context, _ int64, resetAt time.Time) error {
	r.accountOverrides++
	r.latest.RateLimitResetAt = &resetAt
	return nil
}
func (r *port17CooldownRepo) SetRateLimitedIfLater(_ context.Context, _ int64, resetAt time.Time) error {
	r.accountFallbacks++
	if r.latest.RateLimitResetAt == nil || resetAt.After(*r.latest.RateLimitResetAt) {
		r.latest.RateLimitResetAt = &resetAt
	}
	return nil
}
func (r *port17CooldownRepo) SetModelRateLimit(_ context.Context, _ int64, scope string, resetAt time.Time) error {
	r.modelScope = scope
	r.latest.Extra = map[string]any{modelRateLimitsKey: map[string]any{
		scope: map[string]any{"rate_limit_reset_at": resetAt.UTC().Format(time.RFC3339)},
	}}
	return nil
}

func TestPort17ReadCooldownUsesMappedModel(t *testing.T) {
	c, _ := port17GatewayContext(context.Background(), "/v1/messages")
	account := &Account{ID: 171, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{
		"temp_unschedulable_enabled": true,
		"temp_unschedulable_rules": []any{
			map[string]any{"error_code": 502, "keywords": []any{"unrelated"}, "duration_minutes": 99},
			map[string]any{"error_code": 502, "keywords": []any{OpenAIUpstreamHTTP2StreamErrorCode}, "duration_minutes": 2},
		},
	}}
	repo := &port17CooldownRepo{latest: &Account{ID: account.ID}}
	s := &OpenAIGatewayService{rateLimitService: NewRateLimitService(repo, nil, nil, nil, nil)}
	cause := errors.New("stream error: stream ID 41; INTERNAL_ERROR")
	s.newOpenAICompatStreamReadFailover(c, account, nil, "", "wire-model", cause)
	require.Equal(t, "wire-model", repo.modelScope)
	got := repo.latest.modelRateLimitResetAt("wire-model")
	require.NotNil(t, got)
	require.WithinDuration(t, time.Now().Add(2*time.Minute), *got, 2*time.Second)
	previous := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	require.NoError(t, repo.SetModelRateLimit(context.Background(), account.ID, "wire-model", previous))
	repo.modelScope = ""
	s.newOpenAICompatStreamReadFailover(c, account, nil, "", "wire-model", cause)
	require.Empty(t, repo.modelScope)
	require.Equal(t, previous, *repo.latest.modelRateLimitResetAt("wire-model"))
}

func TestPort17CompatBufferedUsageLimitPreservesExplicitReset(t *testing.T) {
	for _, route := range []string{"chat", "messages"} {
		for _, field := range []string{"code", "type"} {
			t.Run(route+"/"+field, func(t *testing.T) {
				c, rec := port17GatewayContext(context.Background(), "/v1/"+route)
				account := &Account{ID: 171, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
				repo := &port17CooldownRepo{latest: &Account{ID: account.ID, Platform: account.Platform, Type: account.Type}}
				rate := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
				s := &OpenAIGatewayService{rateLimitService: rate}
				rate.SetAccountRuntimeBlocker(s)
				payload := fmt.Sprintf(`{"type":"response.failed","response":{"status":"failed","error":{%q:"usage_limit_reached","message":"plan exhausted","resets_in_seconds":60}}}`, field)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + payload + "\n\n"))}
				start := time.Now()
				var result *OpenAIForwardResult
				var err error
				if route == "chat" {
					result, err = s.handleChatBufferedStreamingResponse(resp, c, account, "client", "billing", "mapped", start)
				} else {
					result, err = s.handleAnthropicBufferedStreamingResponse(resp, c, account, "client", "billing", "mapped", start)
				}
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.Equal(t, http.StatusTooManyRequests, failover.StatusCode)
				require.Nil(t, result)
				require.Empty(t, rec.Body.String())
				require.Equal(t, 1, repo.accountOverrides)
				require.Zero(t, repo.accountFallbacks)
				require.NotNil(t, repo.latest.RateLimitResetAt)
				require.WithinDuration(t, start.Add(time.Minute), *repo.latest.RateLimitResetAt, 2*time.Second)
			})
		}
	}
}

func TestPort17UsageLimitCooldownPreservesLongReset(t *testing.T) {
	const spark = "gpt-5.3-codex-spark"
	for _, model := range []string{"gpt-5.4", spark} {
		for _, offset := range []time.Duration{-time.Hour, 7 * 24 * time.Hour} {
			t.Run(model+"/"+offset.String(), func(t *testing.T) {
				ctx := context.Background()
				c, _ := port17GatewayContext(ctx, "/v1/responses")
				account := &Account{ID: 171, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
				latest := &Account{ID: account.ID, Platform: account.Platform, Type: account.Type}
				repo := &port17CooldownRepo{latest: latest}
				now := time.Now().UTC().Truncate(time.Second)
				previous := now.Add(offset)
				if model == spark {
					require.NoError(t, repo.SetModelRateLimit(ctx, account.ID, model, previous))
					repo.modelScope = ""
				} else {
					latest.RateLimitResetAt = &previous
				}
				rate := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
				s := &OpenAIGatewayService{rateLimitService: rate}
				rate.SetAccountRuntimeBlocker(s)
				payload := []byte(`{"type":"response.failed","response":{"error":{"code":"usage_limit_reached"}}}`)
				err := s.responsesModelStreamFailover(c, account, false, "request", payload, "limit reached", nil, model)
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.Equal(t, http.StatusTooManyRequests, failover.StatusCode)
				got := latest.RateLimitResetAt
				if model == spark {
					require.Zero(t, repo.accountFallbacks)
					got = latest.modelRateLimitResetAt(model)
				} else {
					require.Equal(t, 1, repo.accountFallbacks)
				}
				require.Zero(t, repo.accountOverrides)
				require.NotNil(t, got)
				if offset > 0 {
					require.Equal(t, previous, *got)
				} else {
					require.WithinDuration(t, now.Add(defaultRateLimit429CooldownSeconds*time.Second), *got, 2*time.Second)
				}
				// An explicit upstream reset remains authoritative, even if shorter.
				payload = []byte(`{"type":"error","error":{"type":"usage_limit_reached","resets_in_seconds":60}}`)
				s.applyOpenAIStreamUsageLimit(c, account, model, nil, payload, "limit reached")
				got = latest.RateLimitResetAt
				if model == spark {
					require.Equal(t, model, repo.modelScope)
					got = latest.modelRateLimitResetAt(model)
				} else {
					require.Equal(t, 1, repo.accountOverrides)
				}
				require.NotNil(t, got)
				require.WithinDuration(t, now.Add(time.Minute), *got, 2*time.Second)
			})
		}
	}
}

func TestPort17StreamProviderErrorsAreNotBadRequests(t *testing.T) {
	for _, tc := range []struct{ code, typ, message string }{
		{"invalid_api_key", "invalid_request_error", "credentials rejected"},
		{"model_not_found", "invalid_request_error", "model unavailable"},
		{"insufficient_quota", "invalid_request_error", "billing issue"},
		{"unknown_parameter", "invalid_request_error", "Temporary upstream error, try again"},
		{"unknown_parameter", "server_error", "unexpected server error"},
	} {
		t.Run(tc.code+"/"+tc.typ, func(t *testing.T) {
			payload := []byte(fmt.Sprintf(`{"type":"error","error":{"code":%q,"type":%q,"message":%q}}`, tc.code, tc.typ, tc.message))
			require.False(t, openAIStreamClientError(payload, tc.message))
		})
	}
	require.Equal(t, http.StatusUnauthorized, openAIStreamFailureStatus([]byte(`{"type":"error","status":401,"error":{"code":"usage_limit_reached"}}`), ""))
	for _, path := range []string{"code", "type"} {
		for _, event := range []string{"error", "response.failed"} {
			payload := []byte(fmt.Sprintf(`{"type":%q,"error":{%q:"usage_limit_reached","message":"plan is used"}}`, event, path))
			require.False(t, openAIStreamClientError(payload, "plan is used"))
			require.Equal(t, http.StatusTooManyRequests, openAIStreamFailureStatus(payload, "plan is used"))
			require.True(t, openAICompatTerminalShouldFailover(event, payload, "plan is used"))
		}
	}
}
