ALTER TABLE welfare_recharge_draw_rounds
    ADD COLUMN minimum_yesterday_spend NUMERIC(12,2)
    CHECK (minimum_yesterday_spend > 0 AND minimum_yesterday_spend <= 1000000000);
