package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type sevenUsageAccountRepo struct {
	AccountRepository
	account *Account
	calls   int
}

func (r *sevenUsageAccountRepo) GetByID(context.Context, int64) (*Account, error) {
	r.calls++
	return r.account, nil
}

type sevenUsageStatsRepo struct {
	UsageLogRepository
	calls int
}

func (r *sevenUsageStatsRepo) GetAccountWindowStats(context.Context, int64, time.Time) (*usagestats.AccountStats, error) {
	r.calls++
	return &usagestats.AccountStats{Requests: 3}, nil
}

func TestSevenSetupTokenWeeklyPassiveParity(t *testing.T) {
	end := time.Now().Add(time.Hour)
	sample := time.Now().UTC().Truncate(time.Second)
	account := &Account{ID: 77, Platform: PlatformAnthropic, Type: AccountTypeSetupToken, SessionWindowEnd: &end, Extra: map[string]any{"session_window_utilization": 0.25, "passive_usage_7d_utilization": 0.4, "passive_usage_7d_reset": end.Unix(), "passive_usage_7d_oi_utilization": 0.6, "passive_usage_7d_oi_reset": end.Unix(), "passive_usage_sampled_at": sample.Format(time.RFC3339)}}
	var infos []*UsageInfo
	for _, passive := range []bool{false, true} {
		repo := &sevenUsageAccountRepo{account: account}
		stats := &sevenUsageStatsRepo{}
		svc := &AccountUsageService{accountRepo: repo, usageLogRepo: stats, cache: &UsageCache{}}
		var info *UsageInfo
		var err error
		if passive {
			info, err = svc.GetPassiveUsage(context.Background(), 77)
		} else {
			info, err = svc.GetUsage(context.Background(), 77, true)
		}
		require.NoError(t, err)
		require.Equal(t, 1, repo.calls)
		require.Equal(t, 1, stats.calls)
		require.NotNil(t, info.SevenDay)
		require.NotNil(t, info.SevenDayFable)
		require.Equal(t, 40.0, info.SevenDay.Utilization)
		require.Equal(t, 60.0, info.SevenDayFable.Utilization)
		require.Equal(t, 25.0, info.FiveHour.Utilization)
		require.Equal(t, int64(3), info.FiveHour.WindowStats.Requests)
		require.Equal(t, sample, *info.UpdatedAt)
		require.Equal(t, "passive", info.Source)
		infos = append(infos, info)
	}
	require.Equal(t, infos[0].SevenDay.Utilization, infos[1].SevenDay.Utilization)
}
