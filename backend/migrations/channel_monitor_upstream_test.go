package migrations

import (
	"os"
	"strings"
	"testing"
)

func TestMiniMaxMigrationRedefinesOnlyLocalConstraints(t *testing.T) {
	data, err := FS.ReadFile("283_add_minimax_platform.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(data)
	for _, required := range []string{"'kimi','zhipu','deepseek','minimax'", "'probe','quota','quota_probe'", "provider <> 'antigravity' OR check_mode = 'quota'"} {
		if !strings.Contains(sql, required) {
			t.Errorf("migration missing %s", required)
		}
	}
	for _, forbidden := range []string{"provider <> 'minimax'", "user_platform_quotas", "channel_monitors_provider_check", "channel_monitor_request_templates"} {
		if strings.Contains(sql, forbidden) {
			t.Errorf("unexpected migration clause: %s", forbidden)
		}
	}
}

func TestMonitorTrafficChannelMigrationLeavesLegacyRowsUnbound(t *testing.T) {
	data, err := os.ReadFile("262_channel_monitor_traffic_channel.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.ToUpper(string(data))
	for _, required := range []string{"TRAFFIC_CHANNEL_ID BIGINT", "REFERENCES CHANNELS(ID) ON DELETE SET NULL"} {
		if !strings.Contains(sql, required) {
			t.Errorf("missing %s", required)
		}
	}
	for _, forbidden := range []string{"DEFAULT", "NOT NULL", "UPDATE ", "INSERT INTO"} {
		if strings.Contains(sql, forbidden) {
			t.Errorf("unexpected legacy binding: %s", forbidden)
		}
	}
}

func TestChannelMonitorUpstreamMigrationIsAdditiveAndPrivate(t *testing.T) {
	data, err := os.ReadFile("253_channel_monitor_upstream.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(data)
	for _, required := range []string{"DEFAULT 'chat_completions'", "DEFAULT 'probe'", "DEFAULT 0",
		"ON DELETE SET NULL", "quota JSONB", "'minimax'", "'antigravity'", "interval_seconds - jitter_seconds >= 15"} {
		if !strings.Contains(sql, required) {
			t.Errorf("migration missing %s", required)
		}
	}
	for _, denied := range []string{"opencode_go", "INSERT INTO settings", "DROP TABLE", "DELETE FROM", "UPDATE accounts"} {
		if strings.Contains(sql, denied) {
			t.Errorf("unexpected operation %s", denied)
		}
	}
}
