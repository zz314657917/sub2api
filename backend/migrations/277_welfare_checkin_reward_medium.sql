ALTER TABLE welfare_daily_checkins ADD COLUMN reward_medium TEXT CHECK (reward_medium IN ('balance'));
ALTER TABLE welfare_daily_checkin_milestone_claims ADD COLUMN reward_medium TEXT CHECK (reward_medium IN ('balance'));
