CREATE TABLE vip_v2_settings (
    singleton boolean PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    version bigint NOT NULL CHECK (version > 1),
    config jsonb NOT NULL
);

CREATE TABLE vip_v2_admin_grants (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id),
    actor_id bigint NOT NULL REFERENCES users(id),
    request_id text NOT NULL,
    reason text NOT NULL,
    level smallint NOT NULL CHECK (level BETWEEN 1 AND 5),
    starts_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > starts_at),
    revoked_at timestamptz,
    revoked_by bigint REFERENCES users(id),
    revoke_request_id text,
    revoke_reason text,
    UNIQUE (actor_id, request_id),
    UNIQUE (revoked_by, revoke_request_id)
);
CREATE INDEX vip_v2_admin_grants_user_expiry ON vip_v2_admin_grants (user_id, expires_at) WHERE revoked_at IS NULL;

CREATE TABLE vip_v2_usage_events (
    api_key_id bigint NOT NULL,
    request_id text NOT NULL,
    user_id bigint NOT NULL REFERENCES users(id),
    business_day date NOT NULL,
    points numeric(24,8) NOT NULL CHECK (points > 0),
    PRIMARY KEY (api_key_id, request_id)
);
CREATE TABLE vip_v2_usage_daily (
    user_id bigint NOT NULL REFERENCES users(id),
    business_day date NOT NULL,
    points numeric(24,8) NOT NULL CHECK (points >= 0),
    PRIMARY KEY (user_id, business_day)
);

-- Each final settlement event and its daily aggregate commit together. The
-- date range over seven indexed aggregate rows rolls forward at site midnight;
-- it does not depend on a request or worker having processed that user before.
CREATE FUNCTION vip_v2_credit_usage(p_key bigint, p_request text, p_user bigint, p_snapshot jsonb, p_points numeric) RETURNS void LANGUAGE sql AS $$
    WITH inserted AS (
        INSERT INTO vip_v2_usage_events(api_key_id,request_id,user_id,business_day,points)
        SELECT p_key,p_request,p_user,(p_snapshot->>'BusinessDay')::date,round(p_points,8)
        WHERE p_snapshot IS NOT NULL AND round(p_points,8)>0
        ON CONFLICT DO NOTHING RETURNING user_id,business_day,points
    )
    INSERT INTO vip_v2_usage_daily(user_id,business_day,points)
    SELECT user_id,business_day,points FROM inserted
    ON CONFLICT(user_id,business_day) DO UPDATE SET points=vip_v2_usage_daily.points+EXCLUDED.points;
$$;

CREATE FUNCTION vip_v2_on_usage_applied() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c jsonb; s jsonb; a record;
BEGIN
    SELECT payload->'primary' INTO c FROM usage_billing_settlement_outbox WHERE usage_log_id=NEW.id;
    s := c->'VIPUsage';
    IF s IS NULL OR NEW.media_type='video' THEN RETURN NEW; END IF;
    SELECT status,upstream_usd,intent,payer INTO a FROM apimart_actual_settlements WHERE usage_log_id=NEW.id;
    IF FOUND THEN
        IF a.status<>'settled' THEN RETURN NEW; END IF;
        IF a.intent->>'Policy'='cost_multiplier' AND a.payer<>'exempt' THEN
            PERFORM vip_v2_credit_usage(NEW.api_key_id,NEW.request_id,NEW.user_id,s,a.upstream_usd*(s->>'BeforeVIPRate')::numeric);
            RETURN NEW;
        END IF;
    END IF;
    PERFORM vip_v2_credit_usage(NEW.api_key_id,NEW.request_id,NEW.user_id,s,(s->>'Points')::numeric);
    RETURN NEW;
END;
$$;
CREATE TRIGGER vip_v2_usage_applied AFTER UPDATE OF billing_status ON usage_logs
    FOR EACH ROW WHEN (NEW.billing_status='applied' AND OLD.billing_status IS DISTINCT FROM NEW.billing_status)
    EXECUTE FUNCTION vip_v2_on_usage_applied();

CREATE FUNCTION vip_v2_on_actual_settled() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s jsonb; billed record;
BEGIN
    s:=NEW.command->'VIPUsage';
    IF s IS NULL OR NEW.kind='video' THEN RETURN NEW; END IF;
    SELECT request_id,billing_status INTO billed FROM usage_logs WHERE id=NEW.usage_log_id;
    IF NOT FOUND OR billed.billing_status<>'applied' THEN RETURN NEW; END IF;
    PERFORM vip_v2_credit_usage(NEW.api_key_id,billed.request_id,NEW.user_id,s,
        CASE WHEN NEW.intent->>'Policy'='cost_multiplier' AND NEW.payer<>'exempt'
             THEN NEW.upstream_usd*(s->>'BeforeVIPRate')::numeric ELSE (s->>'Points')::numeric END);
    RETURN NEW;
END;
$$;
CREATE TRIGGER vip_v2_actual_settled AFTER UPDATE OF status ON apimart_actual_settlements
    FOR EACH ROW WHEN (NEW.status='settled' AND OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION vip_v2_on_actual_settled();

CREATE TABLE vip_v2_recharge_grants (
    user_id bigint NOT NULL REFERENCES users(id),
    business_day date NOT NULL,
    day_start timestamptz NOT NULL,
    day_end timestamptz NOT NULL CHECK (day_end > day_start),
    level smallint NOT NULL CHECK (level BETWEEN 2 AND 5),
    reached_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > reached_at),
    qualified boolean NOT NULL,
    PRIMARY KEY (user_id, business_day, level)
);
CREATE INDEX vip_v2_recharge_grants_user_expiry ON vip_v2_recharge_grants (user_id, expires_at) WHERE qualified;
CREATE TABLE vip_v2_recharge_queue (
    order_id bigint PRIMARY KEY REFERENCES payment_orders(id) ON DELETE CASCADE,
    revision bigint NOT NULL DEFAULT 1,
    allow_new_grants boolean NOT NULL,
    user_id bigint NOT NULL,
    completed_at timestamptz NOT NULL
);
CREATE FUNCTION vip_v2_queue_recharge() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE new_recharge boolean; refunded boolean;
BEGIN
    new_recharge := NEW.status='COMPLETED' AND OLD.completed_at IS DISTINCT FROM NEW.completed_at
        AND EXISTS (SELECT 1 FROM vip_v2_settings WHERE singleton AND config->>'enabled'='true');
    refunded := NEW.status IN ('REFUNDED','PARTIALLY_REFUNDED')
        AND (OLD.refund_at IS DISTINCT FROM NEW.refund_at OR OLD.refund_amount IS DISTINCT FROM NEW.refund_amount OR OLD.status IS DISTINCT FROM NEW.status);
    IF NEW.order_type='balance' AND NEW.completed_at IS NOT NULL AND (new_recharge OR refunded) THEN
        IF refunded THEN
            -- Serialize with the recharge reconciler. A committed refund must never
            -- leave an ineligible grant visible, even when VIP is disabled.
            PERFORM id FROM users WHERE id=NEW.user_id FOR NO KEY UPDATE;
            UPDATE vip_v2_recharge_grants g SET qualified=FALSE
            FROM vip_v2_settings cfg
            CROSS JOIN LATERAL jsonb_array_elements(cfg.config->'tiers') t
            WHERE cfg.singleton AND g.user_id=NEW.user_id AND g.qualified
              AND g.expires_at>statement_timestamp()
              AND NEW.completed_at>=g.day_start AND NEW.completed_at<g.day_end
              AND g.level=(t->>'level')::smallint
              AND (t->>'recharge_threshold')::numeric > (
                  SELECT COALESCE(SUM(CASE WHEN jsonb_typeof(o.provider_snapshot->'recharge_package_pay_amount')='number'
                     THEN GREATEST((o.provider_snapshot->'recharge_package_pay_amount')::numeric,0) *
                         (1-CASE WHEN o.status IN ('REFUNDED','PARTIALLY_REFUNDED') AND o.refund_at IS NOT NULL AND o.amount>0
                             THEN LEAST(GREATEST(o.refund_amount/o.amount,0),1) ELSE 0 END)
                     ELSE 0 END),0)
                  FROM payment_orders o
                  WHERE o.user_id=g.user_id AND o.order_type='balance'
                    AND o.completed_at>=g.day_start AND o.completed_at<g.day_end
              );
        END IF;
        INSERT INTO vip_v2_recharge_queue(order_id,allow_new_grants,user_id,completed_at)
        VALUES(NEW.id,new_recharge,NEW.user_id,NEW.completed_at)
        ON CONFLICT(order_id) DO UPDATE SET revision=vip_v2_recharge_queue.revision+1,
            allow_new_grants=vip_v2_recharge_queue.allow_new_grants OR EXCLUDED.allow_new_grants;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER vip_v2_recharge_changed AFTER UPDATE OF completed_at,status,refund_amount,refund_at ON payment_orders
    FOR EACH ROW EXECUTE FUNCTION vip_v2_queue_recharge();

CREATE TABLE vip_v2_recharge_anomalies (
    order_id bigint PRIMARY KEY REFERENCES payment_orders(id),
    observed_at timestamptz NOT NULL DEFAULT now(),
    reason text NOT NULL
);

-- Preserve existing and unclassified accounts verbatim. New-account writers that
-- can prove an omitted limit may opt into the tier with this side table.
CREATE TABLE vip_v2_concurrency_follow (
    user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE
);

CREATE FUNCTION vip_v2_pin_concurrency() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM vip_v2_concurrency_follow WHERE user_id=NEW.id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER vip_v2_concurrency_explicit AFTER UPDATE OF concurrency ON users
    FOR EACH ROW EXECUTE FUNCTION vip_v2_pin_concurrency();
