-- Permanent desktop provisioning identity, not an authorization session.
-- A deleted API key leaves a tombstone: reconnecting must never mint a new key.
CREATE TABLE IF NOT EXISTS desktop_model_key_bindings (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id VARCHAR(64) NOT NULL,
    api_key_id BIGINT REFERENCES api_keys(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, client_id),
    UNIQUE (api_key_id)
);
