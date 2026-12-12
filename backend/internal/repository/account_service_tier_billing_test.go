package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestServiceTierBillingSchedulerMetadata(t *testing.T) {
	account := service.Account{
		Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": "https://relay.test"},
		Extra:       map[string]any{service.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
	}
	got := buildSchedulerMetadataAccount(account)
	require.True(t, got.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled())
	require.Equal(t, "https://relay.test", got.GetOpenAIBaseURL())
	account.Credentials["base_url"] = "https://api.openai.com"
	got = buildSchedulerMetadataAccount(account)
	require.False(t, got.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled())
}

func TestServiceTierBillingBulkAddressResetSQL(t *testing.T) {
	const key = service.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey
	for _, extra := range []map[string]any{nil, {"other": 1}, {key: true}, {key: false}} {
		exec := &recordingSQLExecutor{}
		repo := newAccountRepositoryWithSQL(nil, exec, nil)
		_, err := repo.BulkUpdate(context.Background(), []int64{27}, service.AccountBulkUpdate{
			Credentials: map[string]any{"base_url": "https://relay.test"}, Extra: extra,
		})
		require.NoError(t, err)
		require.NotEmpty(t, exec.queries)
		query := normalizeSQLWhitespace(exec.queries[0])
		if _, explicit := extra[key]; explicit {
			require.NotContains(t, query, "- '"+key+"'")
		} else {
			require.Contains(t, query, "platform = 'openai' AND (credentials ->> 'base_url') IS DISTINCT FROM ($1::jsonb ->> 'base_url')")
			require.Contains(t, query, "- '"+key+"'")
		}
		if len(extra) > 0 {
			require.Contains(t, query, "|| $2::jsonb")
		}
	}
}
