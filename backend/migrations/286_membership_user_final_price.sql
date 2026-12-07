-- Absence preserves the existing VIP factor on customer overrides.
CREATE TABLE vip_v2_final_price_users (
    user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE
);
