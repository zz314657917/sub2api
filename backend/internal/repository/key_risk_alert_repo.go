package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type keyRiskAlertRepository struct{ db *sql.DB }

func NewKeyRiskAlertRepository(db *sql.DB) service.KeyRiskAlertRepository {
	return &keyRiskAlertRepository{db}
}

func (r *keyRiskAlertRepository) Scan(ctx context.Context, start, middle, end time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A durable watermark and row lock prevent older or duplicate scans from
	// reopening a closed episode, even with multiple scheduler instances.
	var enabled time.Time
	var last sql.NullTime
	if err = tx.QueryRowContext(ctx, `SELECT enabled_at,last_scan_end FROM api_key_risk_scan_state WHERE singleton FOR UPDATE`).Scan(&enabled, &last); err != nil {
		return err
	}
	if start.Before(enabled) || (last.Valid && !end.After(last.Time)) {
		return nil
	}
	if _, err = tx.ExecContext(ctx, `UPDATE api_key_risk_alerts SET ended_at=last_hit_at + interval '24 hours'
 WHERE ended_at IS NULL AND last_hit_at <= $1`, end.Add(-24*time.Hour)); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `WITH shared_sources AS (
 SELECT l.user_id,l.api_key_id,l.risk_source_key FROM usage_logs l
 JOIN users u ON u.id=l.user_id AND u.deleted_at IS NULL AND u.key_risk_alerts_enabled
 JOIN api_keys k ON k.id=l.api_key_id AND k.user_id=l.user_id AND k.deleted_at IS NULL AND NOT k.risk_alerts_muted
 WHERE l.created_at >= $1 AND l.created_at < $3 AND l.risk_source_key IS NOT NULL
   AND (u.key_risk_alerts_enabled_at IS NULL OR u.key_risk_alerts_enabled_at <= $1)
   AND (k.risk_alerts_resumed_at IS NULL OR k.risk_alerts_resumed_at <= $1)
 GROUP BY l.user_id,l.api_key_id,l.risk_source_key
 HAVING count(*) FILTER (WHERE l.created_at < $2) >= 2
    AND count(*) FILTER (WHERE l.created_at >= $2) >= 2
 ), hits AS (
 SELECT user_id,api_key_id,count(*) AS source_count FROM shared_sources
 GROUP BY user_id,api_key_id HAVING count(*) >= 2
 )
 INSERT INTO api_key_risk_alerts(user_id,api_key_id,key_name,detected_at,last_hit_at,source_count)
 SELECT h.user_id,h.api_key_id,k.name,$3,$3,h.source_count FROM hits h
 JOIN api_keys k ON k.id=h.api_key_id AND k.user_id=h.user_id AND k.deleted_at IS NULL
 ON CONFLICT(api_key_id) WHERE ended_at IS NULL DO UPDATE
 SET last_hit_at=excluded.last_hit_at,source_count=excluded.source_count`, start, middle, end)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE api_key_risk_scan_state SET last_scan_end=$1 WHERE singleton`, end); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *keyRiskAlertRepository) List(ctx context.Context, userID int64) ([]service.KeyRiskAlert, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT a.id,a.key_name,a.api_key_id,a.detected_at,a.source_count`+eligibleKeyRiskEvents+` AND a.user_id=$1 AND a.acknowledged_at IS NULL ORDER BY a.detected_at DESC,a.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]service.KeyRiskAlert, 0)
	for rows.Next() {
		var e service.KeyRiskAlert
		if err := rows.Scan(&e.ID, &e.KeyName, &e.APIKeyID, &e.DetectedAt, &e.SourceCount); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (r *keyRiskAlertRepository) Ack(ctx context.Context, userID, id int64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE api_key_risk_alerts SET acknowledged_at=COALESCE(acknowledged_at,now()) WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n != 0, err
}
func (r *keyRiskAlertRepository) PendingNotifications(ctx context.Context, limit int) ([]service.KeyRiskNotification, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT a.id,a.key_name,a.api_key_id,a.detected_at,a.source_count,a.user_id`+eligibleKeyRiskEvents+` AND a.notified_at IS NULL ORDER BY a.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []service.KeyRiskNotification
	for rows.Next() {
		var e service.KeyRiskNotification
		if err := rows.Scan(&e.ID, &e.KeyName, &e.APIKeyID, &e.DetectedAt, &e.SourceCount, &e.UserID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (r *keyRiskAlertRepository) MarkNotified(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE api_key_risk_alerts SET notified_at=now() WHERE id=$1 AND notified_at IS NULL AND cancelled_at IS NULL`, id)
	return err
}
