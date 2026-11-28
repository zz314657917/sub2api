//go:build integration

package repository

import (
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestChannelTrafficRollingWindowsInPostgres(t *testing.T) {
	tx := testTx(t)
	asOf := time.Date(2026, 3, 17, 12, 15, 0, 0, time.UTC)
	// Run the production SQL in an isolated temporary table (rolled back by testTx).
	_, err := tx.Exec(`CREATE TEMP TABLE usage_logs (channel_id bigint, user_id bigint, stream boolean, first_token_ms integer, observed_cache_read_tokens integer, observed_cache_input_tokens integer, created_at timestamptz) ON COMMIT DROP`)
	require.NoError(t, err)
	for _, r := range []struct {
		channel, user     int
		stream            bool
		ttft, read, input any
		age               time.Duration
	}{
		{2, 11, true, 20, 5, 10, 7 * 24 * time.Hour}, {2, 12, true, 40, nil, nil, time.Hour},
		{2, 12, false, 300, 0, 90, time.Hour}, // known zero miss, heavily weighted; sync TTFT excluded
		{2, 13, true, -1, 900, 5, time.Hour},  // malformed observations ignored independently
		{2, 12, true, nil, 100, 100, 15 * 24 * time.Hour}, {2, 12, true, 90, nil, nil, 30 * 24 * time.Hour},
		{2, 12, true, 900, 900, 900, 30*24*time.Hour + time.Second}, {2, 12, true, 900, 900, 900, 0},
		{3, 11, true, 0, nil, nil, time.Hour}, {8, 11, true, 900, 900, 900, time.Hour},
	} {
		_, err := tx.Exec(`INSERT INTO usage_logs VALUES ($1,$2,$3,$4,$5,$6,$7)`, r.channel, r.user, r.stream, r.ttft, r.read, r.input, asOf.Add(-r.age))
		require.NoError(t, err)
	}
	rows, err := tx.Query(channelTrafficSQL, pq.Array([]int64{2, 3}), asOf.Add(-30*24*time.Hour), asOf.Add(-15*24*time.Hour), asOf.Add(-7*24*time.Hour), asOf)
	require.NoError(t, err)
	defer rows.Close()
	got := map[int64][6]*float64{}
	for rows.Next() {
		var id int64
		var v [6]*float64
		require.NoError(t, rows.Scan(&id, &v[0], &v[1], &v[2], &v[3], &v[4], &v[5]))
		got[id] = v
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, 2)
	for i, want := range []float64{30, 5, 30, 52.5, 50, 52.5} {
		require.NotNil(t, got[2][i])
		require.Equal(t, want, *got[2][i])
	}
	for _, i := range []int{0, 2, 4} {
		require.Equal(t, 0., *got[3][i])
		require.Nil(t, got[3][i+1])
	}
}
