CREATE TABLE welfare_recharge_draw_rounds (
    id BIGSERIAL PRIMARY KEY,
    capacity INTEGER NOT NULL CHECK (capacity BETWEEN 1 AND 1000),
    winner_count INTEGER NOT NULL CHECK (winner_count BETWEEN 1 AND capacity),
    reward_amount NUMERIC(12,2) NOT NULL CHECK (reward_amount > 0 AND reward_amount <= 10000),
    opened_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    opened_by BIGINT NOT NULL,
    settled_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX welfare_recharge_draw_one_open_round
    ON welfare_recharge_draw_rounds ((1)) WHERE settled_at IS NULL;

CREATE TABLE welfare_recharge_draw_entries (
    round_id BIGINT NOT NULL REFERENCES welfare_recharge_draw_rounds(id),
    user_id BIGINT NOT NULL,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reward_redeem_code_id BIGINT UNIQUE REFERENCES redeem_codes(id),
    PRIMARY KEY (round_id, user_id)
);

CREATE INDEX welfare_recharge_draw_entries_by_user
    ON welfare_recharge_draw_entries (user_id, round_id DESC);
