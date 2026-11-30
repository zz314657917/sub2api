ALTER TABLE welfare_recharge_draw_rounds
    ADD COLUMN minimum_net_recharge NUMERIC(12,2) NOT NULL DEFAULT 500
    CHECK (minimum_net_recharge > 0 AND minimum_net_recharge <= 1000000000);
