package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHandleUpstreamError_CNProviderHTML403SkipsAccountPenalty(t *testing.T) {
	for _, platform := range []string{PlatformKimi, PlatformZhipu, PlatformDeepseek} {
		svc, repo, counter := newHTML403Service(1)
		account := &Account{ID: 601, Platform: platform, Type: AccountTypeAPIKey}

		require.False(t, svc.HandleUpstreamError(context.Background(), account,
			http.StatusForbidden, http.Header{}, []byte("<html><body>Access denied</body></html>")), platform)
		require.Zero(t, counter.increments, platform)
		require.Zero(t, repo.tempCalls, platform)
		require.Zero(t, repo.setErrorCalls, platform)
	}
}

func TestHandleUpstreamError_CNProviderStructured403TempUnschedulable(t *testing.T) {
	svc, repo, counter := newHTML403Service(1)
	account := &Account{ID: 602, Platform: PlatformKimi, Type: AccountTypeAPIKey}

	require.True(t, svc.HandleUpstreamError(context.Background(), account,
		http.StatusForbidden, http.Header{}, []byte(`{"error":{"message":"temporary edge rejection"}}`)))
	require.Equal(t, 1, counter.increments)
	require.Equal(t, 1, repo.tempCalls)
	require.Zero(t, repo.setErrorCalls)
}

func TestHandleUpstreamError_CNProviderStructured403ThresholdDisables(t *testing.T) {
	svc, repo, counter := newHTML403Service(openAI403DisableThreshold)
	account := &Account{ID: 603, Platform: PlatformDeepseek, Type: AccountTypeAPIKey}

	require.True(t, svc.HandleUpstreamError(context.Background(), account,
		http.StatusForbidden, http.Header{}, []byte(`{"error":{"message":"provider policy denial"}}`)))
	require.Equal(t, 1, counter.increments)
	require.Zero(t, repo.tempCalls)
	require.Equal(t, 1, repo.setErrorCalls)
}

type kimiConcurrency403RecordingRepo struct {
	*html403AccountRepoStub
	rateCalls int
	rateUntil time.Time
}

func (r *kimiConcurrency403RecordingRepo) SetRateLimited(_ context.Context, _ int64, until time.Time) error {
	r.rateCalls++
	r.rateUntil = until
	return nil
}

func TestHandleUpstreamError_KimiConcurrency403UsesTemporaryCooldown(t *testing.T) {
	svc, sharedRepo, counter := newHTML403Service(openAI403DisableThreshold)
	repo := &kimiConcurrency403RecordingRepo{html403AccountRepoStub: sharedRepo}
	svc.accountRepo = repo
	account := &Account{ID: 604, Platform: PlatformKimi, Type: AccountTypeAPIKey}

	before := time.Now()
	require.True(t, svc.HandleUpstreamError(context.Background(), account,
		http.StatusForbidden, http.Header{}, []byte(`{"error":{"message":"You've reached your concurrent request limit. Please wait for your ongoing requests to finish and try again."}}`)))
	after := time.Now()
	require.Zero(t, counter.increments)
	require.Equal(t, 1, repo.rateCalls)
	require.Zero(t, repo.tempCalls)
	require.Zero(t, repo.setErrorCalls)
	cooldown := time.Duration(defaultRateLimit429CooldownSeconds) * time.Second
	require.False(t, repo.rateUntil.Before(before.Add(cooldown)))
	require.False(t, repo.rateUntil.After(after.Add(cooldown)))
}

func TestHandleUpstreamError_KimiConcurrency403NearMatchKeepsNormalPolicy(t *testing.T) {
	svc, repo, counter := newHTML403Service(openAI403DisableThreshold)
	account := &Account{ID: 605, Platform: PlatformKimi, Type: AccountTypeAPIKey}

	require.True(t, svc.HandleUpstreamError(context.Background(), account,
		http.StatusForbidden, http.Header{}, []byte(`{"error":{"message":"You've reached your concurrent request limit. Please contact support."}}`)))
	require.Equal(t, 1, counter.increments)
	require.Zero(t, repo.tempCalls)
	require.Equal(t, 1, repo.setErrorCalls)
}

func TestHandleUpstreamError_OtherCNProviderWithKimiConcurrencyMessageKeepsNormalPolicy(t *testing.T) {
	svc, repo, counter := newHTML403Service(openAI403DisableThreshold)
	account := &Account{ID: 606, Platform: PlatformZhipu, Type: AccountTypeAPIKey}

	require.True(t, svc.HandleUpstreamError(context.Background(), account,
		http.StatusForbidden, http.Header{}, []byte(`{"error":{"message":"You've reached your concurrent request limit. Please wait for your ongoing requests to finish and try again."}}`)))
	require.Equal(t, 1, counter.increments)
	require.Zero(t, repo.tempCalls)
	require.Equal(t, 1, repo.setErrorCalls)
}
