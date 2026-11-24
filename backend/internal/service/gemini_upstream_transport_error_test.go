package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func networkTransportGeminiAccount() *Account {
	return &Account{ID: 701, Name: "gemini-transport", Platform: PlatformGemini, Type: AccountTypeAPIKey,
		Concurrency: 1, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "test-key", "base_url": "https://generativelanguage.googleapis.com"}}
}

func TestGeminiTransportGenerationEntrances(t *testing.T) {
	for _, path := range []string{"messages", "native", "chat"} {
		for _, scenario := range []string{"durable", "transient", "canceled", "expired", "live_deadline"} {
			t.Run(path+"/"+scenario, func(t *testing.T) {
				ctx := context.Background()
				var cancel context.CancelFunc
				u := &networkTransportHTTP{err: io.EOF}
				var wantContext error
				switch scenario {
				case "durable":
					u.err = syscall.ECONNREFUSED
				case "canceled":
					ctx, cancel = context.WithCancel(ctx)
					defer cancel()
					u.beforeReturn = cancel
					u.err = syscall.ECONNREFUSED
					wantContext = context.Canceled
				case "expired":
					ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
					defer cancel()
					u.err = syscall.ECONNREFUSED
					wantContext = context.DeadlineExceeded
				case "live_deadline":
					u.err = context.DeadlineExceeded
				}
				c, rec := networkTransportContext(ctx)
				repo := &networkTransportRepo{}
				svc := &GeminiMessagesCompatService{cfg: &config.Config{}, accountRepo: repo, httpUpstream: u}
				account := networkTransportGeminiAccount()
				body := []byte(`{"model":"gemini-2.5-flash","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
				var result *ForwardResult
				var err error
				switch path {
				case "messages":
					result, err = svc.Forward(ctx, c, account, body)
				case "native":
					result, err = svc.ForwardNative(ctx, c, account, "gemini-2.5-flash", "generateContent", false, []byte(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`))
				case "chat":
					result, err = svc.ForwardAsChatCompletions(ctx, c, account, body)
				}
				require.Nil(t, result)
				require.Equal(t, 1, u.calls)
				require.Len(t, u.bodies, 1)
				require.Equal(t, 1, u.bodies[0].closes)
				require.False(t, c.Writer.Written())
				require.Zero(t, rec.Body.Len())
				if wantContext != nil {
					require.ErrorIs(t, err, wantContext)
					var failover *UpstreamFailoverError
					require.False(t, errors.As(err, &failover))
					_, exists := c.Get(OpsUpstreamErrorsKey)
					require.False(t, exists)
					require.Zero(t, repo.calls)
					return
				}
				requireNetworkTransportFailover(t, err, geminiTransportFailoverBody)
				if scenario == "durable" {
					require.Equal(t, 1, repo.calls)
				} else {
					require.Zero(t, repo.calls)
				}
				raw, exists := c.Get(OpsUpstreamErrorsKey)
				require.True(t, exists)
				events := raw.([]*OpsUpstreamErrorEvent)
				require.Len(t, events, 1)
				require.Equal(t, account.ID, events[0].AccountID)
				require.Equal(t, "request_error", events[0].Kind)
			})
		}
	}
}

func TestGeminiTransportCountTokensEstimatesWithoutRetry(t *testing.T) {
	for _, transportErr := range []error{io.EOF, syscall.ECONNREFUSED} {
		t.Run(transportErr.Error(), func(t *testing.T) {
			u := &networkTransportHTTP{err: transportErr}
			repo := &networkTransportRepo{}
			cfg := &config.Config{}
			cfg.Gateway.MaxSameAccountRetriesGemini = 1
			require.Equal(t, 2, geminiSameAccountMaxAttempts(cfg))
			svc := &GeminiMessagesCompatService{cfg: cfg, accountRepo: repo, httpUpstream: u}
			c, rec := networkTransportContext(context.Background())
			body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hello world"}]}]}`)
			result, err := svc.ForwardNative(context.Background(), c, networkTransportGeminiAccount(), "gemini-2.5-flash", "countTokens", false, body)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, 1, u.calls)
			require.Len(t, u.bodies, 1)
			for _, body := range u.bodies {
				require.Equal(t, 1, body.closes)
			}
			wantCooldown := 0
			if transportErr == syscall.ECONNREFUSED {
				wantCooldown = 1
			}
			require.Equal(t, wantCooldown, repo.calls)
			require.Equal(t, http.StatusOK, rec.Code)
			require.JSONEq(t, `{"totalTokens":`+strconv.Itoa(estimateGeminiCountTokens(body))+`}`, rec.Body.String())
		})
	}
}

func TestGeminiTransportGenerationDoesNotConsumeHTTPRetryBudget(t *testing.T) {
	for _, path := range []string{"messages", "native", "chat"} {
		for _, tc := range []struct {
			name         string
			transportErr error
			retries      int
			wantCalls    int
			wantCooldown int
		}{
			{name: "transient", transportErr: io.EOF, retries: 1, wantCalls: 1},
			{name: "durable", transportErr: syscall.ECONNREFUSED, retries: 4, wantCalls: 1, wantCooldown: 1},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				ctx := context.Background()
				c, rec := networkTransportContext(ctx)
				u := &networkTransportHTTP{err: tc.transportErr}
				repo := &networkTransportRepo{}
				cfg := &config.Config{}
				cfg.Gateway.MaxSameAccountRetriesGemini = tc.retries
				require.Equal(t, tc.retries+1, geminiSameAccountMaxAttempts(cfg))
				svc := &GeminiMessagesCompatService{cfg: cfg, accountRepo: repo, httpUpstream: u}
				account := networkTransportGeminiAccount()
				body := []byte(`{"model":"gemini-2.5-flash","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)
				var result *ForwardResult
				var err error
				switch path {
				case "messages":
					result, err = svc.Forward(ctx, c, account, body)
				case "native":
					result, err = svc.ForwardNative(ctx, c, account, "gemini-2.5-flash", "generateContent", false, []byte(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`))
				case "chat":
					result, err = svc.ForwardAsChatCompletions(ctx, c, account, body)
				}
				require.Nil(t, result)
				requireNetworkTransportFailover(t, err, geminiTransportFailoverBody)
				require.Equal(t, tc.wantCalls, u.calls)
				require.Len(t, u.bodies, tc.wantCalls)
				for _, body := range u.bodies {
					require.Equal(t, 1, body.closes)
				}
				require.Equal(t, tc.wantCooldown, repo.calls)
				require.False(t, c.Writer.Written())
				require.Zero(t, rec.Body.Len())
				raw, exists := c.Get(OpsUpstreamErrorsKey)
				require.True(t, exists)
				events := raw.([]*OpsUpstreamErrorEvent)
				require.Len(t, events, tc.wantCalls)
				for _, event := range events {
					require.Equal(t, account.ID, event.AccountID)
					require.Equal(t, "request_error", event.Kind)
				}
			})
		}
	}
}

func TestGeminiTransportCountTokensCanceledAndExpired(t *testing.T) {
	for _, expired := range []bool{false, true} {
		name := "canceled"
		if expired {
			name = "expired"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			var cancel context.CancelFunc
			want := context.Canceled
			if expired {
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				want = context.DeadlineExceeded
			} else {
				ctx, cancel = context.WithCancel(ctx)
			}
			defer cancel()
			u := &networkTransportHTTP{err: syscall.ECONNREFUSED}
			if !expired {
				u.beforeReturn = cancel
			}
			repo := &networkTransportRepo{}
			svc := &GeminiMessagesCompatService{cfg: &config.Config{}, accountRepo: repo, httpUpstream: u}
			c, rec := networkTransportContext(ctx)
			result, err := svc.ForwardNative(ctx, c, networkTransportGeminiAccount(), "gemini-2.5-flash", "countTokens", false, []byte(`{"contents":[{"parts":[{"text":"hello"}]}]}`))
			require.Nil(t, result)
			require.ErrorIs(t, err, want)
			require.Equal(t, 1, u.calls)
			require.Len(t, u.bodies, 1)
			require.Equal(t, 1, u.bodies[0].closes)
			require.Zero(t, repo.calls)
			require.False(t, c.Writer.Written())
			require.Zero(t, rec.Body.Len())
			_, exists := c.Get(OpsUpstreamErrorsKey)
			require.False(t, exists)
		})
	}
}
