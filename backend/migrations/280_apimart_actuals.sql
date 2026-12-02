-- New traffic only: never infer a payer or pricing rule from historical logs/tasks.
CREATE TABLE IF NOT EXISTS apimart_actual_settlements (
 id BIGSERIAL PRIMARY KEY, account_id BIGINT NOT NULL, user_id BIGINT NOT NULL, api_key_id BIGINT NOT NULL,
 group_id BIGINT, subscription_id BIGINT, payer TEXT NOT NULL, kind TEXT NOT NULL,
 local_request_id TEXT NOT NULL, usage_log_id BIGINT, intent JSONB NOT NULL, command JSONB NOT NULL, evidence JSONB, partial_receipts JSONB,
 original_amount NUMERIC(20,8) NOT NULL CHECK(original_amount>=0), upstream_usd NUMERIC(20,8), adjustment NUMERIC(20,8),
 status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','settled')),
 attempts INT NOT NULL DEFAULT 0, cursor_token TEXT NOT NULL DEFAULT '', window_end BIGINT NOT NULL DEFAULT 0, watermark BIGINT NOT NULL DEFAULT 0,
 next_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), reason TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), settled_at TIMESTAMPTZ,
 UNIQUE(api_key_id,local_request_id), UNIQUE(usage_log_id)
);
CREATE INDEX IF NOT EXISTS apimart_pending_due ON apimart_actual_settlements(next_at,id) WHERE status='pending';
CREATE INDEX IF NOT EXISTS apimart_explicit_video_request ON apimart_actual_settlements(local_request_id) WHERE kind='video' AND intent->>'Policy'='cost_multiplier';
-- Key scope, not local account row: two local accounts may use the same upstream credential.
CREATE TABLE IF NOT EXISTS apimart_actual_bindings (
 credential_hash TEXT NOT NULL, namespace TEXT NOT NULL, identity TEXT NOT NULL,
 settlement_id BIGINT NOT NULL REFERENCES apimart_actual_settlements(id),
 PRIMARY KEY(credential_hash, namespace, identity)
);
