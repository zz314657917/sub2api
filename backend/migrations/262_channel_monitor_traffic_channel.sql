-- No backfill: a monitor is attributed only after an administrator selects a channel.
ALTER TABLE channel_monitors
    ADD COLUMN IF NOT EXISTS traffic_channel_id BIGINT
        CONSTRAINT channel_monitors_traffic_channel_fk REFERENCES channels(id) ON DELETE SET NULL;
