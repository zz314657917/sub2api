ALTER TABLE channel_monitors ADD COLUMN IF NOT EXISTS stream_probe_enabled boolean NOT NULL DEFAULT false;
ALTER TABLE channel_monitor_histories ADD COLUMN IF NOT EXISTS probe_first_token_ms integer CHECK (probe_first_token_ms >= 0);
