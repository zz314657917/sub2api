package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type openAIQuotaResetExtraWriterStub struct {
	updates map[string]any
}

func (s *openAIQuotaResetExtraWriterStub) GetByID(context.Context, int64) (*Account, error) {
	return &Account{}, nil
}

func (s *openAIQuotaResetExtraWriterStub) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	s.updates = updates
	return nil
}

func TestOpenAIQuotaServiceCachePostResetSnapshot(t *testing.T) {
	repo := &openAIQuotaResetExtraWriterStub{}
	svc := newOpenAIQuotaService(repo, nil, nil, nil)
	usage := &OpenAIQuotaUsage{
		RateLimit: &OpenAIRateLimit{
			PrimaryWindow:   &OpenAIRateLimitWindow{LimitWindowSeconds: 7 * 86400, UsedPercent: 2},
			SecondaryWindow: &OpenAIRateLimitWindow{LimitWindowSeconds: 5 * 3600, UsedPercent: 1},
		},
		RateLimitResetCredits: &OpenAIRateLimitResetCredits{},
	}
	require.NoError(t, svc.CachePostResetSnapshot(context.Background(), 42, usage))
	require.Equal(t, 1.0, repo.updates["codex_5h_used_percent"])
	require.Equal(t, 2.0, repo.updates["codex_7d_used_percent"])
	require.Equal(t, usage.RateLimitResetCredits, repo.updates[openAIQuotaResetCreditsKey])
}

func TestOpenAIQuotaServiceCacheResetCreditsSnapshot(t *testing.T) {
	t.Run("persists complete positive snapshot", func(t *testing.T) {
		repo := &openAIQuotaResetExtraWriterStub{}
		svc := newOpenAIQuotaService(repo, nil, nil, nil)
		credits := &OpenAIRateLimitResetCredits{
			AvailableCount: 1,
			Credits:        []OpenAIRateLimitResetCreditDetail{{ExpiresAt: "2026-08-07T00:00:00Z"}},
		}

		require.NoError(t, svc.CacheResetCreditsSnapshot(context.Background(), 42, credits))
		require.Equal(t, credits, repo.updates[openAIQuotaResetCreditsKey])
	})

	t.Run("rejects incomplete positive snapshot without overwriting cache", func(t *testing.T) {
		repo := &openAIQuotaResetExtraWriterStub{}
		svc := newOpenAIQuotaService(repo, nil, nil, nil)

		err := svc.CacheResetCreditsSnapshot(context.Background(), 42, &OpenAIRateLimitResetCredits{AvailableCount: 1})

		require.Error(t, err)
		require.Nil(t, repo.updates)
	})
}
