package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestChannelTrafficBatchQueryAndEmptyWindows(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	require.NoError(t, err)
	defer db.Close()
	r := &channelMonitorRepository{db: db}
	ctx := context.Background()
	end := time.Now().UTC()
	const day = 24 * time.Hour
	v, err := r.ComputeTrafficMetrics(ctx, nil, end)
	require.NoError(t, err)
	require.Empty(t, v)
	mock.ExpectQuery(channelTrafficSQL).WithArgs("{10,20}", end.Add(-30*day), end.Add(-15*day), end.Add(-7*day), end).WillReturnRows(sqlmock.NewRows([]string{"channel_id", "ttft7", "cache7", "ttft15", "cache15", "ttft30", "cache30"}).AddRow(20, nil, 0., 23., nil, 35., 2.25))
	v, err = r.ComputeTrafficMetrics(ctx, []int64{10, 20}, end)
	require.NoError(t, err)
	require.Len(t, v, 2)
	require.NotNil(t, v[10])
	require.Nil(t, v[10].Days30.AvgFirstTokenMs)
	require.Nil(t, v[10].Days30.CacheReadPct)
	require.Nil(t, v[20].Days7.AvgFirstTokenMs)
	require.Equal(t, 0., *v[20].Days7.CacheReadPct)
	require.Equal(t, 23., *v[20].Days15.AvgFirstTokenMs)
	require.Nil(t, v[20].Days15.CacheReadPct)
	require.Equal(t, 35., *v[20].Days30.AvgFirstTokenMs)
	require.Equal(t, 2.25, *v[20].Days30.CacheReadPct)
	require.NoError(t, mock.ExpectationsWereMet())
}
