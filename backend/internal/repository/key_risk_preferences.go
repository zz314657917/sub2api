package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The scan watermark is also the serialization point for preference changes
// and final risk deliveries. Always take it BEFORE any key/event/ticket row
// locks, and run the eligibility read in a separate READ COMMITTED statement.
func lockKeyRiskPreferences(ctx context.Context, tx sqlExecutor) error {
	var singleton bool
	return scanSingleRow(ctx, tx, `SELECT singleton FROM api_key_risk_scan_state WHERE singleton FOR UPDATE`, nil, &singleton)
}

// Caller owns the risk lock and transaction. Compare with the DB row, never
// the editor snapshot: saving the same preference must not advance the epoch.
func setUserKeyRiskPreference(ctx context.Context, tx sqlExecutor, userID int64, enabled bool) error {
	res, err := tx.ExecContext(ctx, `UPDATE users SET key_risk_alerts_enabled=$2,
 key_risk_alerts_enabled_at=CASE WHEN $2 AND NOT key_risk_alerts_enabled THEN clock_timestamp() ELSE key_risk_alerts_enabled_at END
 WHERE id=$1 AND deleted_at IS NULL`, userID, enabled)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrUserNotFound
	}
	if !enabled {
		return cancelKeyRiskEvents(ctx, tx, userID, nil)
	}
	return nil
}
func setKeyRiskPreference(ctx context.Context, tx sqlExecutor, userID, keyID int64, muted bool) error {
	res, err := tx.ExecContext(ctx, `UPDATE api_keys SET risk_alerts_muted=$3,
 risk_alerts_resumed_at=CASE WHEN NOT $3 AND risk_alerts_muted THEN clock_timestamp() ELSE risk_alerts_resumed_at END
 WHERE id=$2 AND user_id=$1 AND deleted_at IS NULL`, userID, keyID, muted)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrAPIKeyNotFound
	}
	if muted {
		return cancelKeyRiskEvents(ctx, tx, userID, &keyID)
	}
	return nil
}
func cancelKeyRiskEvents(ctx context.Context, tx sqlExecutor, userID int64, keyID *int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE api_key_risk_alerts SET cancelled_at=clock_timestamp(), ended_at=COALESCE(ended_at,clock_timestamp())
 WHERE cancelled_at IS NULL AND user_id=$1 AND ($2::bigint IS NULL OR api_key_id=$2)`, userID, keyID)
	return err
}

// Shared by the page, outbox, and the final insert (not cached auth data).
const eligibleKeyRiskEvents = ` FROM api_key_risk_alerts a
 JOIN users u ON u.id=a.user_id AND u.deleted_at IS NULL AND u.key_risk_alerts_enabled
 JOIN api_keys k ON k.id=a.api_key_id AND k.user_id=u.id AND k.deleted_at IS NULL AND NOT k.risk_alerts_muted
 WHERE a.cancelled_at IS NULL `
