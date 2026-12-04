ALTER TABLE welfare_recharge_draw_rounds
    ADD COLUMN canceled_at TIMESTAMPTZ,
    ADD COLUMN canceled_by BIGINT,
    ADD CONSTRAINT welfare_recharge_draw_cancel_state CHECK (
        (canceled_at IS NULL AND canceled_by IS NULL)
        OR (canceled_at IS NOT NULL AND canceled_by IS NOT NULL AND canceled_by > 0 AND settled_at IS NULL)
    );

DROP INDEX welfare_recharge_draw_one_open_round;
CREATE UNIQUE INDEX welfare_recharge_draw_one_open_round
    ON welfare_recharge_draw_rounds ((1)) WHERE settled_at IS NULL AND canceled_at IS NULL;
