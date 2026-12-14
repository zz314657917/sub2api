package service

import (
	"math"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestWelfareRechargeDrawWinnerDisplayName(t *testing.T) {
	for _, test := range []struct{ username, email, want string }{
		{" 小星星 ", "alice@example.com", "小星星"},
		{"  ", "alice@example.com", "a***e@example.com"},
		{"alice@example.com", "", "a***e@example.com"},
		{"", "测试者@example.com", "测***者@example.com"},
		{"", "ab@example.com", "a***@example.com"},
		{"", "a@example.com", "***@example.com"},
		{"", "", ""},
		{"", "not-an-email", ""},
		{"", "a@b@example.com", ""},
	} {
		require.Equal(t, test.want, DrawWinnerDisplayName(test.username, test.email))
	}
}

func TestWelfareRechargeDrawParams(t *testing.T) {
	for _, params := range []WelfareRechargeDrawParams{{60, 6, 5, 500, nil}, {1, 1, 0.01, 0.01, nil}, {1000, 1000, 10000, WelfareRechargeDrawMaximum, nil}} {
		require.True(t, params.valid(), "%+v", params)
	}
	for _, params := range []WelfareRechargeDrawParams{
		{0, 1, 5, 500, nil}, {1001, 1, 5, 500, nil}, {60, 0, 5, 500, nil}, {60, 61, 5, 500, nil}, {60, 6, 0, 500, nil},
		{60, 6, 5.001, 500, nil}, {60, 6, 10000.01, 500, nil}, {60, 6, math.NaN(), 500, nil},
		{60, 6, 5, 0, nil}, {60, 6, 5, -1, nil}, {60, 6, 5, 300.001, nil}, {60, 6, 5, WelfareRechargeDrawMaximum + 0.01, nil},
	} {
		require.False(t, params.valid(), "%+v", params)
	}
}

func TestWelfareRechargeDrawYesterdaySpendParams(t *testing.T) {
	for _, tc := range []struct {
		amount float64
		valid  bool
	}{{10, true}, {0.01, true}, {WelfareRechargeDrawMaximum, true}, {0, false}, {-1, false}, {10.001, false}, {math.NaN(), false}, {math.Inf(1), false}, {WelfareRechargeDrawMaximum + 0.01, false}} {
		params := WelfareRechargeDrawParams{60, 6, 5, 500, &tc.amount}
		require.Equal(t, tc.valid, params.valid(), "%v", tc.amount)
	}
}

func TestWelfareRechargeDrawYesterdayUsesLocalCalendar(t *testing.T) {
	name, local := timezone.Name(), time.Local
	t.Cleanup(func() { require.NoError(t, timezone.Init(name)); time.Local = local })
	require.NoError(t, timezone.Init("America/New_York"))
	for _, tc := range []struct {
		now, start, end time.Time
	}{
		{time.Date(2026, 3, 9, 17, 0, 0, 0, time.UTC), time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 4, 0, 0, 0, time.UTC)},
		{time.Date(2026, 11, 2, 17, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC), time.Date(2026, 11, 2, 5, 0, 0, 0, time.UTC)},
	} {
		start, end := rechargeDrawYesterday(tc.now)
		require.Equal(t, tc.start, start.UTC())
		require.Equal(t, tc.end, end.UTC())
	}
}

func TestWelfareRechargeDrawWinnersWithoutReplacement(t *testing.T) {
	entrants := make([]int64, 60)
	for i := range entrants {
		entrants[i] = int64(i + 1)
	}
	winners, err := pickRechargeDrawWinners(entrants, 6)
	require.NoError(t, err)
	require.Len(t, winners, 6)
	seen := make(map[int64]bool)
	for _, id := range winners {
		require.GreaterOrEqual(t, id, int64(1))
		require.LessOrEqual(t, id, int64(60))
		require.False(t, seen[id])
		seen[id] = true
	}
	_, err = pickRechargeDrawWinners(entrants, 61)
	require.ErrorIs(t, err, ErrWelfareDrawInvalid)
}
