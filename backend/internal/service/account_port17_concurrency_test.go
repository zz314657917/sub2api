//go:build unit

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/imroc/req/v3"
	"github.com/stretchr/testify/require"
)

func TestPort17AccountMappingConcurrentReadersAndCopies(t *testing.T) {
	raw := map[string]any{"public": "physical"}
	account := &Account{Platform: PlatformOpenAI, Credentials: map[string]any{"model_mapping": raw}}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			<-start
			for range 64 {
				copy := *account
				copy.Platform = PlatformAntigravity
				if got := copy.GetMappedModel("public"); got != "physical" || !copy.IsModelSupported("gemini-3-flash") {
					t.Errorf("invalid Antigravity copy mapping: %q", got)
					return
				}
				if got := account.GetMappedModel("public"); got != "physical" || account.IsModelSupported("gemini-3-flash") {
					t.Errorf("invalid original mapping: %q", got)
					return
				}
				account.GetModelMapping()["public"] = "not shared"
			}
		})
	}
	close(start)
	wg.Wait()

	raw["public"] = "physical-new"
	require.Equal(t, "physical-new", account.GetMappedModel("public"))
	account.Credentials["model_mapping"] = map[string]any{"public": "replacement"}
	require.Equal(t, "replacement", account.GetMappedModel("public"))
	account.Credentials = map[string]any{"model_mapping": map[string]any{"public": true}}
	require.Nil(t, account.GetModelMapping())
	copy := *account
	copy.Platform = PlatformGrok
	require.Equal(t, "grok-4.3", copy.GetMappedModel("grok"))
	copy.Credentials = nil
	require.Equal(t, "grok-4.3", copy.GetMappedModel("grok"))
}

func TestPort17OpenAIProbeReservationsConcurrentAndOwned(t *testing.T) {
	svc := &AccountUsageService{cache: NewUsageCache()}
	now := time.Unix(1000, 0)
	start := make(chan struct{})
	var wg sync.WaitGroup
	attempts := make(chan *openAIForceProbeAttempt, 64)
	var ordinary atomic.Int32
	for range cap(attempts) {
		wg.Go(func() {
			<-start
			if attempt, ok := svc.reserveOpenAIForceProbe(99, now); ok {
				attempts <- attempt
			}
			if _, ok := svc.reserveOpenAICodexProbe(99, now, false); ok {
				ordinary.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	require.Len(t, attempts, 1)
	require.EqualValues(t, 1, ordinary.Load())
	first := <-attempts
	_, ok := svc.reserveOpenAIForceProbe(100, now)
	require.True(t, ok, "cooldown is per account")
	_, ok = svc.reserveOpenAIForceProbe(99, now.Add(openAIForceProbeCooldown-time.Nanosecond))
	require.False(t, ok)
	boundary := now.Add(openAIForceProbeCooldown)
	second, ok := svc.reserveOpenAIForceProbe(99, boundary)
	require.True(t, ok)
	svc.releaseOpenAIForceProbe(99, first)
	_, ok = svc.reserveOpenAIForceProbe(99, boundary)
	require.False(t, ok, "late failed attempt must not remove newer cooldown")
	svc.releaseOpenAIForceProbe(99, second)
	third, ok := svc.reserveOpenAIForceProbe(99, boundary)
	require.True(t, ok)
	require.NotSame(t, second, third)
	svc.releaseOpenAIForceProbe(99, second)
	_, ok = svc.reserveOpenAIForceProbe(99, boundary)
	require.False(t, ok, "attempt identity is unique even at the same timestamp")
}

func TestPort17OpenAIForceProbeFailureAllowsRetry(t *testing.T) {
	svc := &AccountUsageService{cache: NewUsageCache()}
	observedAt := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	account := &Account{ID: 101, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{
		"codex_5h_used_percent":  31.0,
		"codex_usage_updated_at": observedAt.Format(time.RFC3339),
	}}
	for range 2 {
		// Missing access token fails before any network call.
		usage, err := svc.getOpenAIUsage(context.Background(), account, true)
		require.NoError(t, err)
		require.Equal(t, errorCodeNetworkError, usage.ErrorCode)
		require.Equal(t, "passive", usage.Source)
		require.Equal(t, observedAt.Unix(), usage.UpdatedAt.Unix())
		require.True(t, usage.Stale)
		require.Equal(t, 31.0, usage.FiveHour.Utilization)
	}
	_, ok := svc.reserveOpenAICodexProbe(account.ID, time.Now(), false)
	require.False(t, ok, "ordinary failure backoff must remain in place")
}

func TestPort17OpenAIShadowForceProbeNoSnapshotThenSuccess(t *testing.T) {
	parent := newOpenAIQuotaTestAccount()
	shadow := Account{ID: 777, ParentAccountID: &parent.ID, Platform: PlatformOpenAI, Type: AccountTypeOAuth, QuotaDimension: QuotaDimensionSpark}
	repo := &accountUsageCodexProbeRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{*parent, shadow}}}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		payload := `{}`
		if calls.Add(1) > 1 {
			payload = `{"additional_rate_limits":[{"metered_feature":"codex_bengalfox","rate_limit":{"primary_window":{"used_percent":25,"reset_after_seconds":3600,"limit_window_seconds":18000},"secondary_window":{"used_percent":12,"reset_after_seconds":86400,"limit_window_seconds":604800}}}]}`
		}
		_, _ = w.Write([]byte(payload))
	}))
	defer server.Close()
	withOpenAIQuotaTestURLs(t, server.URL)
	quota := newOpenAIQuotaService(repo, nil, NewOpenAITokenProvider(nil, newOpenAITokenCacheStub(), nil), func(string) (*req.Client, error) {
		return req.C().SetTimeout(time.Second), nil
	})
	svc := &AccountUsageService{cache: NewUsageCache(), accountRepo: repo, openAIQuotaService: quota}

	first, err := svc.getOpenAIUsage(context.Background(), &shadow, true)
	require.NoError(t, err)
	require.Equal(t, errorCodeNetworkError, first.ErrorCode)
	require.Nil(t, first.UpdatedAt)
	second, err := svc.getOpenAIUsage(context.Background(), &shadow, true)
	require.NoError(t, err)
	require.Empty(t, second.ErrorCode)
	require.Equal(t, "active", second.Source)
	require.Equal(t, 25.0, second.FiveHour.Utilization)
	third, err := svc.getOpenAIUsage(context.Background(), &shadow, true)
	require.NoError(t, err)
	require.Empty(t, third.ErrorCode)
	require.Equal(t, "passive", third.Source)
	require.Equal(t, 25.0, third.FiveHour.Utilization)
	require.EqualValues(t, 2, calls.Load())
}
