package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type networkTransportRepo struct {
	AccountRepository
	calls       int
	id          int64
	until       time.Time
	reason      string
	contextErr  error
	hasDeadline bool
	writeErr    error
}

func (r *networkTransportRepo) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.calls++
	r.id, r.until, r.reason = id, until, reason
	r.contextErr = ctx.Err()
	_, r.hasDeadline = ctx.Deadline()
	return r.writeErr
}

type networkTransportBody struct{ closes int }

func (*networkTransportBody) Read([]byte) (int, error) { return 0, io.EOF }
func (b *networkTransportBody) Close() error           { b.closes++; return nil }

type networkTransportHTTP struct {
	calls        int
	err          error
	bodies       []*networkTransportBody
	beforeReturn func()
	lastReq      *http.Request
}

func (u *networkTransportHTTP) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.calls++
	u.lastReq = req
	if u.beforeReturn != nil {
		u.beforeReturn()
	}
	b := &networkTransportBody{}
	u.bodies = append(u.bodies, b)
	return &http.Response{Body: b, Header: make(http.Header)}, u.err
}
func (u *networkTransportHTTP) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, id, concurrency)
}

func networkTransportContext(ctx context.Context) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
	return c, rec
}

func networkTransportAccount() *Account {
	return &Account{ID: 201, Name: "transport-test", Platform: PlatformAnthropic, Type: AccountTypeAPIKey,
		Concurrency: 1, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "test-key", "base_url": "https://api.anthropic.com"}}
}

func requireNetworkTransportFailover(t *testing.T, err error, body []byte) {
	t.Helper()
	var failover *UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Equal(t, http.StatusBadGateway, failover.StatusCode)
	require.Equal(t, string(body), string(failover.ResponseBody))
	require.False(t, failover.RetryableOnSameAccount)
}

func TestNetworkTransportClassification(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		durable bool
	}{
		{"proxy_auth", errors.New("SOCKS5 username/password authentication failed"), true},
		{"proxy_407", errors.New("Proxy Authentication Required"), true},
		{"refused", fmt.Errorf("dial: %w", syscall.ECONNREFUSED), true},
		{"host_unreachable", syscall.EHOSTUNREACH, true},
		{"network_unreachable", syscall.ENETUNREACH, true},
		{"dns_not_found", &net.DNSError{Err: "missing", Name: "proxy.invalid", IsNotFound: true}, true},
		{"dns_timeout", &net.DNSError{Err: "timeout", IsTimeout: true}, false},
		{"reset", syscall.ECONNRESET, false},
		{"eof", io.EOF, false},
		{"unexpected_eof", io.ErrUnexpectedEOF, false},
		{"timeout", errors.New("proxyconnect tcp: i/o timeout"), false},
		{"canceled", context.Canceled, false},
		{"live_deadline", context.DeadlineExceeded, false},
		{"nil", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) { require.Equal(t, tc.durable, classifyOpenAITransportError(tc.err).Persistent) })
	}
}

func TestNetworkTransportContextError(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	wrapped := fmt.Errorf("round trip: %w", context.Canceled)
	for _, tc := range []struct {
		name      string
		ctx       context.Context
		err, want error
	}{
		{"canceled_overrides_durable", canceled, syscall.ECONNREFUSED, context.Canceled},
		{"expired_overrides_eof", expired, io.EOF, context.DeadlineExceeded},
		{"wrapped_cancel", context.Background(), wrapped, wrapped},
		{"live_deadline", context.Background(), context.DeadlineExceeded, nil},
		{"durable", context.Background(), syscall.ECONNREFUSED, nil},
		{"transient", context.Background(), io.EOF, nil},
	} {
		t.Run(tc.name, func(t *testing.T) { require.Equal(t, tc.want, upstreamTransportContextError(tc.ctx, tc.err)) })
	}
}

func TestNetworkTransportDirectHelpers(t *testing.T) {
	for _, owner := range []string{"openai", "gateway", "gemini"} {
		for _, scenario := range []string{"durable", "transient", "canceled", "expired", "live_deadline"} {
			t.Run(owner+"/"+scenario, func(t *testing.T) {
				ctx := context.Background()
				err := error(io.EOF)
				var wantContext error
				switch scenario {
				case "durable":
					err = syscall.ECONNREFUSED
				case "canceled":
					var cancel context.CancelFunc
					ctx, cancel = context.WithCancel(ctx)
					cancel()
					err = syscall.ECONNREFUSED
					wantContext = context.Canceled
				case "expired":
					var cancel context.CancelFunc
					ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
					defer cancel()
					err = syscall.ECONNREFUSED
					wantContext = context.DeadlineExceeded
				case "live_deadline":
					err = context.DeadlineExceeded
				}
				c, rec := networkTransportContext(ctx)
				repo := &networkTransportRepo{}
				account := networkTransportAccount()
				before := time.Now()
				var got error
				wantBody := gatewayTransportFailoverBody
				switch owner {
				case "openai":
					got = (&OpenAIGatewayService{accountRepo: repo}).handleOpenAIUpstreamTransportError(ctx, c, account, err, true)
					wantBody = openAITransportFailoverBody
				case "gateway":
					got = (&GatewayService{accountRepo: repo}).handleUpstreamTransportError(ctx, c, account, err, OpsUpstreamErrorEvent{UpstreamURL: "https://upstream.test/v1/messages", Passthrough: true})
				case "gemini":
					got = (&GeminiMessagesCompatService{accountRepo: repo}).handleUpstreamTransportError(ctx, c, account, err)
					wantBody = geminiTransportFailoverBody
				}
				require.False(t, c.Writer.Written())
				require.Zero(t, rec.Body.Len())
				if wantContext != nil {
					require.ErrorIs(t, got, wantContext)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(got, &failover))
					_, exists := c.Get(OpsUpstreamErrorsKey)
					require.False(t, exists)
					require.Zero(t, repo.calls)
					return
				}
				requireNetworkTransportFailover(t, got, wantBody)
				raw, exists := c.Get(OpsUpstreamErrorsKey)
				require.True(t, exists)
				events := raw.([]*OpsUpstreamErrorEvent)
				require.Len(t, events, 1)
				require.Equal(t, account.ID, events[0].AccountID)
				require.Equal(t, account.Name, events[0].AccountName)
				require.Equal(t, account.Platform, events[0].Platform)
				require.Equal(t, "request_error", events[0].Kind)
				require.Zero(t, events[0].UpstreamStatusCode)
				if owner == "gateway" {
					require.True(t, events[0].Passthrough)
					require.Equal(t, "https://upstream.test/v1/messages", events[0].UpstreamURL)
				}
				if scenario == "durable" {
					require.Equal(t, 1, repo.calls)
					require.Equal(t, account.ID, repo.id)
					require.WithinDuration(t, before.Add(10*time.Minute), repo.until, 2*time.Second)
					require.Contains(t, repo.reason, "upstream transport error (proxy/network):")
					require.NoError(t, repo.contextErr)
					require.True(t, repo.hasDeadline)
				} else {
					require.Zero(t, repo.calls)
				}
			})
		}
	}
}

func TestGatewayTransportForwardEntrances(t *testing.T) {
	for _, path := range []string{"standard", "passthrough", "bedrock", "responses", "chat"} {
		for _, scenario := range []string{"durable", "transient", "canceled", "expired", "live_deadline"} {
			t.Run(path+"/"+scenario, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if scenario == "expired" {
					cancel()
					ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
					defer cancel()
				}
				u := &networkTransportHTTP{err: io.EOF}
				if scenario == "durable" {
					u.err = syscall.ECONNREFUSED
				}
				if scenario == "live_deadline" {
					u.err = context.DeadlineExceeded
				}
				if scenario == "canceled" {
					u.err = fmt.Errorf("upstream: %w", context.Canceled)
					u.beforeReturn = cancel
				}
				if scenario == "expired" {
					u.err = fmt.Errorf("upstream: %w", context.DeadlineExceeded)
				}
				c, rec := networkTransportContext(ctx)
				repo := &networkTransportRepo{}
				svc := &GatewayService{cfg: &config.Config{}, accountRepo: repo, httpUpstream: u, rateLimitService: &RateLimitService{}}
				account := networkTransportAccount()
				body := []byte(`{"model":"claude-3-5-sonnet-latest","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
				parsed := &ParsedRequest{Body: body, Model: "claude-3-5-sonnet-latest"}
				var result *ForwardResult
				var err error
				switch path {
				case "standard":
					result, err = svc.Forward(ctx, c, account, parsed)
				case "passthrough":
					result, err = svc.forwardAnthropicAPIKeyPassthrough(ctx, c, account, body, parsed.Model, parsed.Model, false, time.Now())
				case "bedrock":
					account.Type = AccountTypeBedrock
					account.Credentials["auth_mode"] = "apikey"
					_, err = svc.executeBedrockUpstream(ctx, c, account, body, "anthropic.claude-3-haiku-20240307-v1:0", "us-east-1", false, nil, "test-key", "")
				case "responses":
					result, err = svc.ForwardAsResponses(ctx, c, account, []byte(`{"model":"claude-3-5-sonnet-latest","input":"hello"}`), parsed)
				case "chat":
					result, err = svc.ForwardAsChatCompletions(ctx, c, account, body, parsed)
				}
				require.Nil(t, result)
				require.Equal(t, 1, u.calls)
				require.Len(t, u.bodies, 1)
				require.Equal(t, 1, u.bodies[0].closes)
				require.False(t, c.Writer.Written())
				require.Zero(t, rec.Body.Len())
				if scenario == "canceled" || scenario == "expired" {
					wantContext := context.Canceled
					if scenario == "expired" {
						wantContext = context.DeadlineExceeded
					}
					require.ErrorIs(t, err, wantContext)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(err, &failover))
					_, exists := c.Get(OpsUpstreamErrorsKey)
					require.False(t, exists)
					require.Zero(t, repo.calls)
					return
				}
				requireNetworkTransportFailover(t, err, gatewayTransportFailoverBody)
				if scenario == "durable" {
					require.Equal(t, 1, repo.calls)
				} else {
					require.Zero(t, repo.calls)
				}
				raw, exists := c.Get(OpsUpstreamErrorsKey)
				require.True(t, exists)
				events := raw.([]*OpsUpstreamErrorEvent)
				require.Len(t, events, 1)
				if path == "standard" || path == "passthrough" || path == "bedrock" {
					require.Equal(t, safeUpstreamURL(u.lastReq.URL.String()), events[0].UpstreamURL)
				}
				require.Equal(t, path == "passthrough", events[0].Passthrough)
			})
		}
	}
}

func TestNetworkTransportRepositoryFailureStillFailsOver(t *testing.T) {
	repo := &networkTransportRepo{writeErr: errors.New("fixture write failure")}
	c, _ := networkTransportContext(context.Background())
	err := (&GatewayService{accountRepo: repo}).handleUpstreamTransportError(context.Background(), c, networkTransportAccount(), syscall.ECONNREFUSED, OpsUpstreamErrorEvent{})
	requireNetworkTransportFailover(t, err, gatewayTransportFailoverBody)
	require.Equal(t, 1, repo.calls)
}

func TestNetworkTransportResponseCleanup(t *testing.T) {
	closeUpstreamTransportErrorResponse(nil)
	closeUpstreamTransportErrorResponse(&http.Response{})
	body := &networkTransportBody{}
	closeUpstreamTransportErrorResponse(&http.Response{Body: body})
	require.Equal(t, 1, body.closes)
	// Ensure the fixture error is not accidentally classified through its URL.
	require.False(t, classifyOpenAITransportError(errors.New(strings.Join([]string{"proxyconnect", "timeout"}, ": "))).Persistent)
}
