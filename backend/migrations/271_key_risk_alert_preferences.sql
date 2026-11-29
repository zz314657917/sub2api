-- NULL epoch means the existing global scan start applies. Only a transition
-- from suppressed to enabled advances a personal/key epoch.
ALTER TABLE users ADD COLUMN key_risk_alerts_enabled boolean NOT NULL DEFAULT true,
                  ADD COLUMN key_risk_alerts_enabled_at timestamptz;
ALTER TABLE api_keys ADD COLUMN risk_alerts_muted boolean NOT NULL DEFAULT false,
                     ADD COLUMN risk_alerts_resumed_at timestamptz;
ALTER TABLE api_key_risk_alerts ADD COLUMN cancelled_at timestamptz;
CREATE INDEX api_key_risk_alert_uncancelled_owner ON api_key_risk_alerts(user_id,api_key_id) WHERE cancelled_at IS NULL;
