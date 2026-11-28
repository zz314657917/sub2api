package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestChannelMonitorQuotaPublicDTOProjectionStaysPrivate(t *testing.T) {
	view := &service.UserMonitorView{
		ID: 1, Name: "quota channel", Provider: "kimi", PrimaryModel: "quota",
		PrimaryStatus: "operational", ExtraModels: []service.ExtraModelStatus{{Model: "a", Availability7d: 98}},
	}
	data, err := json.Marshal(userMonitorViewToItem(view))
	require.NoError(t, err)
	require.Contains(t, string(data), `"traffic_metrics":null`)
	view.TrafficMetrics = &service.ChannelTrafficMetrics{}
	data, err = json.Marshal(userMonitorViewToItem(view))
	require.NoError(t, err)
	var item map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &item))
	require.JSONEq(t, `{"7d":{"avg_first_token_ms":null,"cache_read_pct":null},"15d":{"avg_first_token_ms":null,"cache_read_pct":null},"30d":{"avg_first_token_ms":null,"cache_read_pct":null}}`, string(item["traffic_metrics"]))
	for _, secret := range []string{"user_id", "channel_id", "account_id", "traffic_channel_id", "latest_quota", "balance", "credential", "api_key", "endpoint"} {
		require.NotContains(t, strings.ToLower(string(data)), secret)
	}
	require.Contains(t, string(data), `"availability_7d":98`)
	detail, err := json.Marshal(userMonitorDetailToResponse(&service.UserMonitorDetail{ID: 1}))
	require.NoError(t, err)
	require.NotContains(t, string(detail), "quota")
}
