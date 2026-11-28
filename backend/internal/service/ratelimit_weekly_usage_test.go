package service

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"net/http"
	"strconv"
	"testing"
	"time"
)

type sevenWeeklyRepo struct {
	sessionWindowMockRepo
	limits, modelLimits int
	events              []string
	callOrder           []string
	limitReset          time.Time
	modelScopes         []string
	modelResets         []time.Time
	modelErr            error
}

func (r *sevenWeeklyRepo) SetRateLimited(_ context.Context, _ int64, reset time.Time) error {
	r.limits++
	r.limitReset = reset
	r.callOrder = append(r.callOrder, "account")
	return nil
}
func (r *sevenWeeklyRepo) SetModelRateLimit(_ context.Context, _ int64, scope string, reset time.Time) error {
	r.modelLimits++
	r.modelScopes = append(r.modelScopes, scope)
	r.modelResets = append(r.modelResets, reset)
	r.callOrder = append(r.callOrder, "model")
	return r.modelErr
}
func (r *sevenWeeklyRepo) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	if _, ok := updates["passive_usage_sampled_at"]; ok {
		r.events = append(r.events, "extra")
		r.callOrder = append(r.callOrder, "sample")
	}
	return r.sessionWindowMockRepo.UpdateExtra(ctx, id, updates)
}

func TestSevenWeeklySamplingWithoutFiveHour(t *testing.T) {
	for _, status := range []int{200, 429} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			repo := &sevenWeeklyRepo{}
			svc := NewRateLimitService(repo, nil, nil, nil, nil)
			account := &Account{ID: 42, Platform: PlatformAnthropic, Type: AccountTypeSetupToken}
			headers := http.Header{}
			headers.Set("anthropic-ratelimit-unified-7d-utilization", "0.4")
			headers.Set("anthropic-ratelimit-unified-7d-reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
			if status == 200 {
				svc.UpdateSessionWindow(context.Background(), account, headers)
			} else {
				svc.HandleUpstreamError(context.Background(), account, status, headers, []byte(`{"error":{"message":"slow down"}}`))
			}
			require.Len(t, repo.updateExtraCalls, 1)
			require.Equal(t, 0.4, repo.updateExtraCalls[0].Updates["passive_usage_7d_utilization"])
			require.Empty(t, repo.sessionWindowCalls)
		})
	}
}

func TestSevenWeeklySampling429EarlyReturns(t *testing.T) {
	for _, window := range []string{"5h", "7d", "7d_oi"} {
		t.Run(window, func(t *testing.T) {
			repo := &sevenWeeklyRepo{}
			svc := NewRateLimitService(repo, nil, nil, nil, nil)
			account := &Account{ID: 42, Platform: PlatformAnthropic, Type: AccountTypeSetupToken}
			headers := http.Header{}
			headers.Set("anthropic-ratelimit-unified-"+window+"-status", "rejected")
			headers.Set("anthropic-ratelimit-unified-"+window+"-utilization", "1")
			headers.Set("anthropic-ratelimit-unified-"+window+"-reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
			headers.Set("anthropic-ratelimit-unified-7d-utilization", "1")
			svc.HandleUpstreamError(context.Background(), account, 429, headers, []byte(`{"error":{"message":"limit"}}`))
			sampled := 0
			for _, call := range repo.updateExtraCalls {
				if call.Updates["passive_usage_sampled_at"] != nil {
					sampled++
				}
			}
			require.Equal(t, 1, sampled)
		})
	}
}

func TestSevenWeeklySampling429WithoutReset(t *testing.T) {
	for _, tc := range []struct {
		name        string
		accountType string
		headers     map[string]string
		want        map[string]any
	}{
		{"weekly", AccountTypeSetupToken, map[string]string{"7d": "0.4"}, map[string]any{"passive_usage_7d_utilization": 0.4}},
		{"five hour", AccountTypeSetupToken, map[string]string{"5h": "0.2"}, map[string]any{"session_window_utilization": 0.2}},
		{"fable", AccountTypeSetupToken, map[string]string{"7d_oi": "0.6"}, map[string]any{"passive_usage_7d_oi_utilization": 0.6}},
		{"combined", AccountTypeSetupToken, map[string]string{"5h": "0.2", "7d": "0.4", "7d_oi": "0.6"}, map[string]any{"session_window_utilization": 0.2, "passive_usage_7d_utilization": 0.4, "passive_usage_7d_oi_utilization": 0.6}},
		{"empty", AccountTypeSetupToken, nil, nil},
		{"oauth weekly", AccountTypeOAuth, map[string]string{"7d": "0.4"}, map[string]any{"passive_usage_7d_utilization": 0.4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &sevenWeeklyRepo{}
			svc := NewRateLimitService(repo, nil, nil, nil, nil)
			account := &Account{ID: 42, Platform: PlatformAnthropic, Type: tc.accountType}
			headers := http.Header{}
			for window, value := range tc.headers {
				headers.Set("anthropic-ratelimit-unified-"+window+"-utilization", value)
			}
			require.False(t, svc.HandleUpstreamError(context.Background(), account, http.StatusTooManyRequests, headers, []byte(`{"error":{"message":"slow down"}}`)))
			require.Equal(t, 1, repo.limits)
			require.Zero(t, repo.modelLimits)
			require.Empty(t, repo.sessionWindowCalls)
			if len(tc.want) == 0 {
				require.Empty(t, repo.updateExtraCalls)
				require.Empty(t, repo.events)
				return
			}
			require.Len(t, repo.updateExtraCalls, 1)
			require.Len(t, repo.events, 1)
			updates := repo.updateExtraCalls[0].Updates
			require.Len(t, updates, len(tc.want)+1)
			for key, value := range tc.want {
				require.Equal(t, value, updates[key])
			}
			_, err := time.Parse(time.RFC3339, updates["passive_usage_sampled_at"].(string))
			require.NoError(t, err)
		})
	}
}

func TestSevenWeeklyFableSamplingPreservesAccountTypes(t *testing.T) {
	for _, accountType := range []string{AccountTypeSetupToken, AccountTypeOAuth, AccountTypeAPIKey} {
		for _, scenario := range []string{"fable only", "five hour combined", "credits required"} {
			t.Run(accountType+"/"+scenario, func(t *testing.T) {
				repo := &sevenWeeklyRepo{}
				svc := NewRateLimitService(repo, nil, nil, nil, nil)
				account := &Account{ID: 42, Platform: PlatformAnthropic, Type: accountType}
				reset := time.Now().Add(48 * time.Hour).Truncate(time.Second)
				fiveHourReset := time.Now().Add(time.Hour).Truncate(time.Second)
				headers := http.Header{}
				headers.Set("anthropic-ratelimit-unified-7d_oi-status", "rejected")
				headers.Set("anthropic-ratelimit-unified-7d_oi-utilization", "1")
				headers.Set("anthropic-ratelimit-unified-7d_oi-reset", strconv.FormatInt(reset.Unix(), 10))
				var body []byte
				wantModels := 1
				wantOrder := []string{"sample", "model"}
				wantSamples := map[string]any{"passive_usage_7d_oi_utilization": 1.0, "passive_usage_7d_oi_reset": reset.Unix()}
				if scenario == "five hour combined" {
					headers.Set("anthropic-ratelimit-unified-5h-status", "rejected")
					headers.Set("anthropic-ratelimit-unified-5h-utilization", "1")
					headers.Set("anthropic-ratelimit-unified-5h-reset", strconv.FormatInt(fiveHourReset.Unix(), 10))
					wantSamples["session_window_utilization"] = 1.0
					wantOrder = append(wantOrder, "account")
				}
				if scenario == "credits required" {
					headers.Set("anthropic-ratelimit-unified-reset", strconv.FormatInt(reset.Unix(), 10))
					body = []byte(`{"error":{"details":{"error_code":"credits_required","model":"claude-fable-5"}}}`)
					wantModels = 2
					if accountType == AccountTypeSetupToken {
						wantOrder = []string{"sample", "model", "model"}
					} else {
						wantOrder = []string{"model", "sample", "model"}
					}
				}
				require.False(t, svc.HandleUpstreamError(context.Background(), account, http.StatusTooManyRequests, headers, body))
				require.Len(t, repo.updateExtraCalls, 1)
				require.Len(t, repo.events, 1)
				updates := repo.updateExtraCalls[0].Updates
				require.Len(t, updates, len(wantSamples)+1)
				for key, value := range wantSamples {
					require.Equal(t, value, updates[key])
				}
				require.NotEmpty(t, updates["passive_usage_sampled_at"])
				require.Equal(t, wantModels, repo.modelLimits)
				for i := 0; i < wantModels; i++ {
					require.Equal(t, anthropicFableRateLimitKey, repo.modelScopes[i])
					require.Equal(t, reset, repo.modelResets[i])
				}
				require.Equal(t, wantOrder, repo.callOrder)
				if scenario == "five hour combined" {
					require.Equal(t, 1, repo.limits)
					require.Equal(t, fiveHourReset, repo.limitReset)
					require.Len(t, repo.sessionWindowCalls, 1)
					require.Equal(t, "rejected", repo.sessionWindowCalls[0].Status)
					require.Equal(t, fiveHourReset, *repo.sessionWindowCalls[0].End)
				} else {
					require.Zero(t, repo.limits)
					require.Empty(t, repo.sessionWindowCalls)
				}
			})
		}
	}
}

func TestSevenWeeklyFableSamplingBeforeModelWriteError(t *testing.T) {
	repo := &sevenWeeklyRepo{modelErr: errors.New("model write failed")}
	svc := NewRateLimitService(repo, nil, nil, nil, nil)
	account := &Account{ID: 42, Platform: PlatformAnthropic, Type: AccountTypeOAuth}
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	headers := http.Header{}
	headers.Set("anthropic-ratelimit-unified-7d_oi-status", "rejected")
	headers.Set("anthropic-ratelimit-unified-7d_oi-utilization", "1")
	headers.Set("anthropic-ratelimit-unified-7d_oi-reset", strconv.FormatInt(reset.Unix(), 10))
	require.False(t, svc.HandleUpstreamError(context.Background(), account, http.StatusTooManyRequests, headers, nil))
	require.Len(t, repo.updateExtraCalls, 1)
	require.Equal(t, 1.0, repo.updateExtraCalls[0].Updates["passive_usage_7d_oi_utilization"])
	require.Equal(t, reset.Unix(), repo.updateExtraCalls[0].Updates["passive_usage_7d_oi_reset"])
	require.Equal(t, []string{"sample", "model"}, repo.callOrder)
	require.Equal(t, 1, repo.modelLimits)
	require.Equal(t, []string{anthropicFableRateLimitKey}, repo.modelScopes)
	require.Equal(t, []time.Time{reset}, repo.modelResets)
	require.Zero(t, repo.limits)
	require.Empty(t, repo.sessionWindowCalls)
}

func TestSevenWeeklyFableSamplingSelectorControls(t *testing.T) {
	for _, tc := range []struct {
		name       string
		headers    map[string]string
		wantModels int
		wantSample bool
	}{
		{"no selector", nil, 0, false},
		{"invalid without reset", map[string]string{"7d_oi-status": "rejected", "7d_oi-utilization": "invalid"}, 0, false},
		{"valid reset without utilization", map[string]string{"7d_oi-status": "rejected", "7d_oi-reset": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)}, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &sevenWeeklyRepo{}
			svc := NewRateLimitService(repo, nil, nil, nil, nil)
			headers := http.Header{}
			for key, value := range tc.headers {
				headers.Set("anthropic-ratelimit-unified-"+key, value)
			}
			require.False(t, svc.HandleUpstreamError(context.Background(), &Account{ID: 42, Platform: PlatformAnthropic, Type: AccountTypeOAuth}, http.StatusTooManyRequests, headers, nil))
			require.Equal(t, tc.wantModels, repo.modelLimits)
			require.Empty(t, repo.sessionWindowCalls)
			if tc.wantSample {
				require.Len(t, repo.updateExtraCalls, 1)
				require.Len(t, repo.updateExtraCalls[0].Updates, 2)
				reset, err := strconv.ParseInt(tc.headers["7d_oi-reset"], 10, 64)
				require.NoError(t, err)
				require.Equal(t, reset, repo.updateExtraCalls[0].Updates["passive_usage_7d_oi_reset"])
				require.NotEmpty(t, repo.updateExtraCalls[0].Updates["passive_usage_sampled_at"])
				require.Zero(t, repo.limits)
				require.Equal(t, []string{"sample", "model"}, repo.callOrder)
			} else {
				require.Empty(t, repo.updateExtraCalls)
				require.Equal(t, 1, repo.limits)
				require.Equal(t, []string{"account"}, repo.callOrder)
			}
		})
	}
}

func TestSevenWeeklySamplingResetKeepsNewSample(t *testing.T) {
	repo := &sevenWeeklyRepo{}
	svc := NewRateLimitService(repo, nil, nil, nil, nil)
	expired := time.Now().Add(-time.Hour)
	account := &Account{ID: 42, Platform: PlatformAnthropic, Type: AccountTypeSetupToken, SessionWindowEnd: &expired}
	headers := http.Header{}
	headers.Set("anthropic-ratelimit-unified-5h-status", "allowed")
	headers.Set("anthropic-ratelimit-unified-7d-utilization", "0.4")
	svc.UpdateSessionWindow(context.Background(), account, headers)
	require.Len(t, repo.updateExtraCalls, 2)
	require.Nil(t, repo.updateExtraCalls[0].Updates["passive_usage_sampled_at"])
	require.Equal(t, 0.4, repo.updateExtraCalls[1].Updates["passive_usage_7d_utilization"])
}
