CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_channel_created_at
    ON usage_logs (channel_id, created_at)
    WHERE channel_id IS NOT NULL;
