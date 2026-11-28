ALTER TABLE groups ADD COLUMN IF NOT EXISTS hide_from_dashboard_group_status boolean NOT NULL DEFAULT false;
