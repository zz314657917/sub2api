package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
	"time"
)

type sevenConcurrencyRepo struct {
	html403AccountRepoStub
	calls int
	reset time.Time
}

func (r *sevenConcurrencyRepo) SetRateLimited(_ context.Context, _ int64, reset time.Time) error {
	r.calls++
	r.reset = reset
	return nil
}
func TestSevenKimiConcurrencyUsesFallback(t *testing.T) {
	repo := &sevenConcurrencyRepo{}
	svc := NewRateLimitService(repo, nil, nil, nil, nil)
	account := &Account{ID: 7, Platform: PlatformKimi, Type: AccountTypeAPIKey}
	before := time.Now()
	require.True(t, svc.HandleUpstreamError(context.Background(), account, http.StatusForbidden, http.Header{}, []byte(`{"error":{"message":"`+kimiConcurrentRequestLimitMessage+`"}}`)))
	after := time.Now()
	require.Equal(t, 1, repo.calls)
	require.Zero(t, repo.tempCalls)
	require.Zero(t, repo.setErrorCalls)
	require.False(t, repo.reset.Before(before.Add(5*time.Second)))
	require.False(t, repo.reset.After(after.Add(5*time.Second)))
}
