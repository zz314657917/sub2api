-- NULL is intentionally the default: old rows and writers without evidence
-- cannot participate, even if a plausible ip_address was recorded.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS risk_source_key CIDR
    CHECK (risk_source_key IS NULL OR
           (family(risk_source_key) = 4 AND masklen(risk_source_key) = 32) OR
           (family(risk_source_key) = 6 AND masklen(risk_source_key) = 64));
-- Use the existing created_at index for the ten-minute scan; do not index or
-- rewrite the entire historical usage table on feature rollout.
CREATE TABLE IF NOT EXISTS api_key_risk_scan_state (
    singleton BOOLEAN PRIMARY KEY CHECK (singleton),
    enabled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_scan_end TIMESTAMPTZ
);
INSERT INTO api_key_risk_scan_state(singleton) VALUES (true) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS api_key_risk_alerts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    key_name TEXT NOT NULL,
    detected_at TIMESTAMPTZ NOT NULL,
    last_hit_at TIMESTAMPTZ NOT NULL,
    source_count INTEGER NOT NULL CHECK (source_count >= 2),
    acknowledged_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    notified_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_api_key_risk_active ON api_key_risk_alerts(api_key_id) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_api_key_risk_pending ON api_key_risk_alerts(user_id, detected_at DESC) WHERE acknowledged_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_api_key_risk_notify ON api_key_risk_alerts(id) WHERE notified_at IS NULL;
