package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	apptimezone "github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *membershipRepository) LoadVIPSettings(ctx context.Context) (service.VIPSettings, error) {
	var cfg service.VIPSettings
	var raw []byte
	var version int64
	err := r.db.QueryRowContext(ctx, `SELECT version, config FROM vip_v2_settings WHERE singleton`).Scan(&version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return service.DefaultVIPSettings(), nil
	}
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal(raw, &cfg)
	cfg.Version = version
	return cfg, err
}

func (r *membershipRepository) SaveVIPSettings(ctx context.Context, cfg service.VIPSettings) (service.VIPSettings, error) {
	expected := cfg.Version
	cfg.Version++
	raw, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	var version int64
	if expected == 1 {
		err = r.db.QueryRowContext(ctx, `INSERT INTO vip_v2_settings(singleton,version,config) VALUES (TRUE,$1,$2) ON CONFLICT DO NOTHING RETURNING version`, cfg.Version, string(raw)).Scan(&version)
	} else {
		err = r.db.QueryRowContext(ctx, `UPDATE vip_v2_settings SET version=$2,config=$3 WHERE singleton AND version=$1 RETURNING version`, expected, cfg.Version, string(raw)).Scan(&version)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return service.VIPSettings{}, service.ErrVIPVersion
	}
	return cfg, err
}

func (r *membershipRepository) LoadVIPState(ctx context.Context, userID int64, now, start, end time.Time) (service.VIPState, error) {
	var out service.VIPState
	var overrides []byte
	var level sql.NullInt64
	var expiry sql.NullTime
	err := r.db.QueryRowContext(ctx, `
 SELECT COALESCE((SELECT SUM(points) FROM vip_v2_usage_daily WHERE user_id=$1 AND business_day >= $3::date AND business_day < $4::date),0),
        EXISTS(SELECT 1 FROM vip_v2_concurrency_follow WHERE user_id=$1), EXISTS(SELECT 1 FROM vip_v2_final_price_users WHERE user_id=$1),
        COALESCE((SELECT jsonb_object_agg(group_id,rate_multiplier) FROM user_group_rate_multipliers WHERE user_id=$1 AND rate_multiplier IS NOT NULL),'{}'::jsonb), g.level,g.expires_at
 FROM (VALUES (1)) seed(n)
 LEFT JOIN LATERAL(
   SELECT level,expires_at FROM vip_v2_recharge_grants g
   WHERE user_id=$1 AND qualified AND reached_at<=$2 AND expires_at>$2
   ORDER BY level DESC,expires_at DESC LIMIT 1
 ) g ON TRUE
 `, userID, now, start.Format(time.DateOnly), end.Format(time.DateOnly)).Scan(&out.Points, &out.FollowConcurrency, &out.GroupOverrideFinalPrice, &overrides, &level, &expiry)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(overrides, &out.GroupRates); err != nil { return out, err }
	if level.Valid {
		out.Recharge = &service.VIPGrant{Level: int(level.Int64), ExpiresAt: &expiry.Time}
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id,level,expires_at,reason,expires_at IS NULL FROM vip_v2_admin_grants WHERE user_id=$1 AND revoked_at IS NULL AND starts_at<=$2 AND (expires_at IS NULL OR expires_at>$2) ORDER BY level DESC,expires_at DESC NULLS FIRST,id`, userID, now)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var g service.VIPGrant
		if err = rows.Scan(&g.ID, &g.Level, &g.ExpiresAt, &g.Reason, &g.Permanent); err != nil {
			return out, err
		}
		out.Admin = append(out.Admin, g)
	}
	return out, rows.Err()
}

func (r *membershipRepository) CreateVIPGrant(ctx context.Context, userID, actorID int64, now time.Time, in service.VIPGrantInput) (int64, error) {
	var id int64
	// Existing request can be replayed after expiration, but must match its original intent.
	err := r.db.QueryRowContext(ctx, `SELECT id FROM vip_v2_admin_grants WHERE actor_id=$1 AND request_id=$2 AND user_id=$3 AND reason=$4 AND level=$5 AND expires_at IS NOT DISTINCT FROM $6::timestamptz`, actorID, in.RequestID, userID, in.Reason, in.Level, in.ExpiresAt).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(now) {
		return 0, infraerrors.BadRequest("VIP_INVALID_GRANT", "Grant expiration must be in the future")
	}
	err = r.db.QueryRowContext(ctx, `
 INSERT INTO vip_v2_admin_grants (actor_id,request_id,user_id,reason,level,expires_at,starts_at)
 SELECT $1,$2,id,$4,$5,$6,$7 FROM users WHERE id=$3 AND deleted_at IS NULL
 ON CONFLICT(actor_id,request_id) DO UPDATE SET request_id=EXCLUDED.request_id
 WHERE vip_v2_admin_grants.user_id=EXCLUDED.user_id AND vip_v2_admin_grants.reason=EXCLUDED.reason AND vip_v2_admin_grants.level=EXCLUDED.level AND vip_v2_admin_grants.expires_at IS NOT DISTINCT FROM EXCLUDED.expires_at
 RETURNING id`, actorID, in.RequestID, userID, in.Reason, in.Level, in.ExpiresAt, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrVIPGrantConflict
	}
	return id, err
}

func (r *membershipRepository) RevokeVIPGrant(ctx context.Context, userID, grantID, actorID int64, now time.Time, in service.VIPGrantInput) error {
	var id int64
	err := r.db.QueryRowContext(ctx, `
 UPDATE vip_v2_admin_grants SET revoked_at=COALESCE(revoked_at,$4),revoked_by=$3,revoke_request_id=$5,revoke_reason=$6
 WHERE user_id=$1 AND id=$2 AND ((revoked_at IS NULL AND starts_at<=$4 AND (expires_at IS NULL OR expires_at>$4)) OR (revoked_by=$3 AND revoke_request_id=$5 AND revoke_reason=$6)) RETURNING id`, userID, grantID, actorID, now, in.RequestID, in.Reason).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrVIPGrantNotFound
	}
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Code == "23505" {
		return service.ErrVIPGrantConflict
	}
	return err
}

func (r *membershipRepository) ReconcileVIPRecharge(ctx context.Context, cfg service.VIPSettings) error {
	type item struct {
		order, user int64
		at          time.Time
	}
	rows, err := r.db.QueryContext(ctx, `SELECT order_id,user_id,completed_at FROM vip_v2_recharge_queue ORDER BY order_id LIMIT 100`)
	if err != nil {
		return err
	}
	var batch []item
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.order, &x.user, &x.at); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var firstErr error
	for _, x := range batch {
		if err := r.RecalculateVIPRecharge(ctx, x.user, x.order, x.at, cfg); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
	}
	return firstErr
}

func (r *membershipRepository) RecalculateVIPRecharge(ctx context.Context, userID, orderID int64, at time.Time, cfg service.VIPSettings) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE`, userID); err != nil {
		return err
	}
	start := apptimezone.StartOfDay(at)
	var found bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM payment_orders WHERE id=$1 AND user_id=$2 AND order_type='balance' AND completed_at >= $3 AND completed_at < $4)`, orderID, userID, start, start.AddDate(0, 0, 1)).Scan(&found); err != nil {
		return err
	}
	if !found {
		return nil
	}
	var allowNew bool
	var revision int64
	if err := tx.QueryRowContext(ctx, `SELECT allow_new_grants,revision FROM vip_v2_recharge_queue WHERE order_id=$1`, orderID).Scan(&allowNew, &revision); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	const snapshot = `provider_snapshot->'recharge_package_pay_amount'`
	const valid = `CASE WHEN jsonb_typeof(` + snapshot + `)='number' THEN (` + snapshot + `)::numeric > 0 ELSE FALSE END`
	if _, err = tx.ExecContext(ctx, `INSERT INTO vip_v2_recharge_anomalies(order_id,reason) SELECT id,'missing_provable_principal' FROM payment_orders WHERE user_id=$1 AND completed_at >=$2 AND completed_at<$3 AND order_type='balance' AND NOT (`+valid+`) ON CONFLICT DO NOTHING`, userID, start, start.AddDate(0, 0, 1)); err != nil {
		return err
	}
	for _, tier := range cfg.Tiers {
		if tier.RechargeThreshold == nil {
			continue
		}
		_, err = tx.ExecContext(ctx, `
   WITH net_orders AS (
    SELECT id,completed_at,(`+snapshot+`)::numeric * (1-CASE WHEN status IN ('REFUNDED','PARTIALLY_REFUNDED') AND refund_at IS NOT NULL AND amount>0 THEN LEAST(GREATEST(refund_amount/amount,0),1) ELSE 0 END) net
    FROM payment_orders WHERE user_id=$1 AND completed_at >=$2 AND completed_at<$3 AND order_type='balance' AND (`+valid+`)
   ), running AS (
    SELECT completed_at,SUM(net) OVER(ORDER BY completed_at,id) net FROM net_orders
   ), qualified AS (SELECT MIN(completed_at) at FROM running WHERE net >= $6)
   INSERT INTO vip_v2_recharge_grants(user_id,business_day,day_start,day_end,level,reached_at,expires_at,qualified)
   SELECT $1,$4::date,$2,$3,$5,at,at+interval '120 hours',TRUE FROM qualified WHERE at IS NOT NULL AND $7::boolean
   ON CONFLICT(user_id,business_day,level) DO UPDATE SET qualified=TRUE`, userID, start, start.AddDate(0, 0, 1), start.Format(time.DateOnly), tier.Level, *tier.RechargeThreshold, allowNew)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
   UPDATE vip_v2_recharge_grants SET qualified=FALSE WHERE user_id=$1 AND business_day=$4::date AND level=$5 AND qualified AND (
    SELECT COALESCE(SUM((`+snapshot+`)::numeric * (1-CASE WHEN status IN ('REFUNDED','PARTIALLY_REFUNDED') AND refund_at IS NOT NULL AND amount>0 THEN LEAST(GREATEST(refund_amount/amount,0),1) ELSE 0 END)),0)
    FROM payment_orders WHERE user_id=$1 AND completed_at >=$2 AND completed_at<$3 AND order_type='balance' AND (`+valid+`)
   ) < $6`, userID, start, start.AddDate(0, 0, 1), start.Format(time.DateOnly), tier.Level, *tier.RechargeThreshold)
		if err != nil {
			return err
		}
	}
	// Atomically expose the recomputed grant only when no newer event replaced this one.
	if _, err := tx.ExecContext(ctx, `DELETE FROM vip_v2_recharge_queue WHERE order_id=$1 AND revision=$2`, orderID, revision); err != nil {
		return err
	}
	return tx.Commit()
}
