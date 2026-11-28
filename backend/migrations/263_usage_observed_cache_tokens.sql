-- Unreported upstream telemetry stays NULL, including on historical rows.
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS observed_cache_read_tokens integer,
    ADD COLUMN IF NOT EXISTS observed_cache_input_tokens integer;
