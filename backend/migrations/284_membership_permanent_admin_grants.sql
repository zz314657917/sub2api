-- NULL expiration is reserved for explicit, revocable admin grants.
ALTER TABLE vip_v2_admin_grants ALTER COLUMN expires_at DROP NOT NULL;
