-- No prompts, provider response bodies, credentials or signed result URLs.
-- No cascading deletes: a financially unresolved hold must remain auditable.
CREATE TABLE IF NOT EXISTS globalaiopc_v2_video_tasks (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id),
    group_id BIGINT NOT NULL REFERENCES groups(id),
    account_id BIGINT NOT NULL REFERENCES accounts(id),
    idempotency_hash CHAR(64) NOT NULL,
    request_hash CHAR(64) NOT NULL,
    task_id VARCHAR(256) UNIQUE,
    snapshot JSONB NOT NULL,
    reserved_cost NUMERIC(20,8) NOT NULL CHECK (reserved_cost > 0),
    amount VARCHAR(96), -- immutable first upstream observation
    settled_amount VARCHAR(96), -- credits actually reconciled, zero for a verified full refund
    absorbed_cost NUMERIC(20,8) CHECK (absorbed_cost >= 0), -- retail difference borne by the platform
    charged_cost NUMERIC(20,8) CHECK (charged_cost >= 0 AND charged_cost <= reserved_cost),
    state TEXT NOT NULL CHECK (state IN ('submitting','unknown','polling','review','settled','refunded')),
    reason TEXT NOT NULL DEFAULT '',
    receipt_ref VARCHAR(128),
    usage_log_id BIGINT,
    poll_attempts INT NOT NULL DEFAULT 0,
    next_poll_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_token UUID,
    lease_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (api_key_id, idempotency_hash),
    CHECK (state <> 'polling' OR task_id IS NOT NULL),
    CHECK ((state IN ('settled','refunded')) = (charged_cost IS NOT NULL AND usage_log_id IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_globalaiopc_v2_poll_due ON globalaiopc_v2_video_tasks(next_poll_at,id) WHERE state='polling';
CREATE INDEX IF NOT EXISTS idx_globalaiopc_v2_manual_review ON globalaiopc_v2_video_tasks(id) WHERE state IN ('submitting','unknown','review');

CREATE TABLE IF NOT EXISTS globalaiopc_v2_video_resolutions (
    id BIGSERIAL PRIMARY KEY,
    task_row_id BIGINT NOT NULL REFERENCES globalaiopc_v2_video_tasks(id),
    actor_id BIGINT NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('bind','settle','refund','absorb_overage')),
    evidence_ref VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
