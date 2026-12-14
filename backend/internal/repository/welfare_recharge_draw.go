package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *welfareRepository) rechargeDrawExecutor(ctx context.Context) (sqlQueryExecutor, error) {
	if tx := dbent.TxFromContext(ctx); tx != nil {
		if exec := sqlExecutorFromEntClient(tx.Client()); exec != nil {
			return exec, nil
		}
		return nil, errors.New("recharge draw transaction has no SQL executor")
	}
	return r.executor(ctx)
}

func (r *welfareRepository) RechargeDrawQualification(ctx context.Context, userID int64, minimum float64) (total float64, eligible bool, err error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return 0, false, err
	}
	err = scanSingleRow(ctx, exec, `
		SELECT total, total >= $2::numeric FROM (
			SELECT COALESCE(SUM(GREATEST(0, amount - CASE WHEN refund_at IS NOT NULL THEN refund_amount ELSE 0 END)), 0) AS total
			FROM payment_orders WHERE user_id = $1 AND order_type = 'balance' AND completed_at IS NOT NULL
		) qualification`, []any{userID, minimum}, &total, &eligible)
	return
}

const rechargeDrawRoundColumns = `r.id, r.capacity, r.winner_count, r.reward_amount, r.minimum_net_recharge, r.minimum_yesterday_spend, r.opened_at, r.settled_at, r.canceled_at, r.canceled_by`

func (r *welfareRepository) RechargeDrawRounds(ctx context.Context, limit int, includeCanceled bool) ([]service.WelfareRechargeDrawRound, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, `SELECT `+rechargeDrawRoundColumns+`,
		(SELECT COUNT(*) FROM welfare_recharge_draw_entries e WHERE e.round_id = r.id)
		FROM welfare_recharge_draw_rounds r WHERE $2 OR r.canceled_at IS NULL
		ORDER BY COALESCE(r.settled_at, r.canceled_at) DESC NULLS FIRST, r.id DESC LIMIT $1`, limit, includeCanceled)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]service.WelfareRechargeDrawRound, 0)
	for rows.Next() {
		var round service.WelfareRechargeDrawRound
		if err := rows.Scan(&round.ID, &round.Capacity, &round.WinnerCount, &round.RewardAmount, &round.MinimumNetRecharge, &round.MinimumYesterdaySpend, &round.OpenedAt, &round.SettledAt, &round.CanceledAt, &round.CanceledBy, &round.JoinedCount); err != nil {
			return nil, err
		}
		result = append(result, round)
	}
	return result, rows.Err()
}

const rechargeDrawEntrySelect = `SELECT e.round_id, e.joined_at, r.settled_at, r.canceled_at, r.minimum_net_recharge,
	CASE WHEN e.reward_redeem_code_id IS NOT NULL THEN r.reward_amount ELSE 0 END
	FROM welfare_recharge_draw_entries e JOIN welfare_recharge_draw_rounds r ON r.id = e.round_id`

const rechargeDrawPaidJoin = ` JOIN redeem_codes rc ON rc.id = e.reward_redeem_code_id AND rc.status = 'used' AND rc.used_by = e.user_id AND rc.type = 'welfare_draw_reward' AND rc.used_at IS NOT NULL`

func (r *welfareRepository) RechargeDrawRecentWinners(ctx context.Context, limit int) ([]service.WelfareRechargeDrawRecentWinner, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, `SELECT e.round_id, rc.value, COALESCE(u.username, ''), COALESCE(u.email, '')
		FROM welfare_recharge_draw_entries e JOIN welfare_recharge_draw_rounds r ON r.id=e.round_id`+rechargeDrawPaidJoin+`
		LEFT JOIN users u ON u.id = e.user_id AND u.deleted_at IS NULL
		WHERE r.settled_at IS NOT NULL ORDER BY r.settled_at DESC, r.id DESC, rc.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]service.WelfareRechargeDrawRecentWinner, 0)
	for rows.Next() {
		var winner service.WelfareRechargeDrawRecentWinner
		var username, email string
		if err := rows.Scan(&winner.RoundID, &winner.RewardAmount, &username, &email); err != nil {
			return nil, err
		}
		winner.DisplayName = service.DrawWinnerDisplayName(username, email)
		result = append(result, winner)
	}
	return result, rows.Err()
}

func (r *welfareRepository) RechargeDrawCounts(ctx context.Context, userID int64) (participated, wins int64, err error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return 0, 0, err
	}
	err = scanSingleRow(ctx, exec, `SELECT count(*), count(*) FILTER (WHERE r.settled_at IS NOT NULL AND rc.id IS NOT NULL)
		FROM welfare_recharge_draw_entries e JOIN welfare_recharge_draw_rounds r ON r.id=e.round_id LEFT`+rechargeDrawPaidJoin+`
		WHERE e.user_id=$1`, []any{userID}, &participated, &wins)
	return
}

func (r *welfareRepository) RechargeDrawMyWins(ctx context.Context, userID int64, limit int) ([]service.WelfareRechargeDrawEntry, error) {
	query := `SELECT e.round_id, e.joined_at, r.settled_at, r.canceled_at, r.minimum_net_recharge, rc.value
		FROM welfare_recharge_draw_entries e JOIN welfare_recharge_draw_rounds r ON r.id=e.round_id` + rechargeDrawPaidJoin + `
		WHERE e.user_id=$1 AND r.settled_at IS NOT NULL ORDER BY r.settled_at DESC, r.id DESC LIMIT $2`
	return r.listRechargeDrawEntries(ctx, query, userID, limit)
}

func (r *welfareRepository) RechargeDrawHistory(ctx context.Context, userID int64, limit int) ([]service.WelfareRechargeDrawEntry, error) {
	return r.listRechargeDrawEntries(ctx, rechargeDrawEntrySelect+` WHERE e.user_id = $1 ORDER BY e.round_id DESC LIMIT $2`, userID, limit)
}

func (r *welfareRepository) listRechargeDrawEntries(ctx context.Context, query string, userID int64, limit int) ([]service.WelfareRechargeDrawEntry, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]service.WelfareRechargeDrawEntry, 0)
	for rows.Next() {
		var entry service.WelfareRechargeDrawEntry
		if err := rows.Scan(&entry.RoundID, &entry.JoinedAt, &entry.SettledAt, &entry.CanceledAt, &entry.MinimumNetRecharge, &entry.RewardAmount); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}

func (r *welfareRepository) LockRechargeDrawEnabled(ctx context.Context) (bool, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return false, err
	}
	// Hold both switches until commit so a settings save cannot complete while
	// an enabled draw write is still in flight.
	rows, err := exec.QueryContext(ctx, `SELECT value FROM settings WHERE key IN ($1, $2) ORDER BY key FOR SHARE`, service.SettingKeyWelfareEnabled, service.SettingKeyWelfareRechargeDrawEnabled)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	enabled := 0
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return false, err
		}
		if value == "true" {
			enabled++
		}
	}
	return enabled == 2, rows.Err()
}

func (r *welfareRepository) LockRechargeDrawRound(ctx context.Context, roundID int64) (*service.WelfareRechargeDrawRound, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	var round service.WelfareRechargeDrawRound
	err = scanSingleRow(ctx, exec, `SELECT `+rechargeDrawRoundColumns+` FROM welfare_recharge_draw_rounds r WHERE id = $1 FOR UPDATE`,
		[]any{roundID}, &round.ID, &round.Capacity, &round.WinnerCount, &round.RewardAmount, &round.MinimumNetRecharge, &round.MinimumYesterdaySpend, &round.OpenedAt, &round.SettledAt, &round.CanceledAt, &round.CanceledBy)
	if err == sql.ErrNoRows {
		return nil, service.ErrWelfareDrawClosed
	}
	if err != nil {
		return nil, err
	}
	return &round, nil
}

func (r *welfareRepository) GetRechargeDrawEntry(ctx context.Context, roundID, userID int64) (*service.WelfareRechargeDrawEntry, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	var entry service.WelfareRechargeDrawEntry
	err = scanSingleRow(ctx, exec, rechargeDrawEntrySelect+` WHERE e.round_id = $1 AND e.user_id = $2`,
		[]any{roundID, userID}, &entry.RoundID, &entry.JoinedAt, &entry.SettledAt, &entry.CanceledAt, &entry.MinimumNetRecharge, &entry.RewardAmount)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

func (r *welfareRepository) InsertRechargeDrawRound(ctx context.Context, adminID int64, params service.WelfareRechargeDrawParams) (*service.WelfareRechargeDrawRound, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	round := service.WelfareRechargeDrawRound{WelfareRechargeDrawParams: params}
	err = scanSingleRow(ctx, exec, `INSERT INTO welfare_recharge_draw_rounds (opened_by, capacity, winner_count, reward_amount, minimum_net_recharge, minimum_yesterday_spend)
		VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT ((1)) WHERE settled_at IS NULL AND canceled_at IS NULL DO NOTHING RETURNING id, opened_at`,
		[]any{adminID, params.Capacity, params.WinnerCount, params.RewardAmount, params.MinimumNetRecharge, params.MinimumYesterdaySpend}, &round.ID, &round.OpenedAt)
	if err == sql.ErrNoRows {
		return nil, service.ErrWelfareDrawAlreadyOpen
	}
	if err != nil {
		return nil, err
	}
	return &round, nil
}

func (r *welfareRepository) InsertRechargeDrawEntry(ctx context.Context, roundID, userID int64) error {
	return r.writeRechargeDrawRow(ctx, `INSERT INTO welfare_recharge_draw_entries (round_id, user_id) VALUES ($1,$2)`, roundID, userID)
}

func (r *welfareRepository) ListRechargeDrawEntrantIDs(ctx context.Context, roundID int64) ([]int64, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, `SELECT user_id FROM welfare_recharge_draw_entries WHERE round_id = $1`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *welfareRepository) SetRechargeDrawReward(ctx context.Context, roundID, userID, auditID int64) error {
	return r.writeRechargeDrawRow(ctx, `UPDATE welfare_recharge_draw_entries SET reward_redeem_code_id = $3
		WHERE round_id = $1 AND user_id = $2 AND reward_redeem_code_id IS NULL`, roundID, userID, auditID)
}

func (r *welfareRepository) CountRechargeDrawEntries(ctx context.Context, roundID int64) (int, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return 0, err
	}
	var count int
	err = scanSingleRow(ctx, exec, `SELECT COUNT(*) FROM welfare_recharge_draw_entries WHERE round_id = $1`, []any{roundID}, &count)
	return count, err
}

func (r *welfareRepository) MarkRechargeDrawCanceled(ctx context.Context, roundID, adminID int64, canceledAt time.Time) error {
	return r.writeRechargeDrawRow(ctx, `UPDATE welfare_recharge_draw_rounds SET canceled_at = $2, canceled_by = $3
		WHERE id = $1 AND settled_at IS NULL AND canceled_at IS NULL`, roundID, canceledAt, adminID)
}

func (r *welfareRepository) SettleRechargeDrawRound(ctx context.Context, roundID int64, settledAt time.Time) error {
	return r.writeRechargeDrawRow(ctx, `UPDATE welfare_recharge_draw_rounds SET settled_at = $2
		WHERE id = $1 AND settled_at IS NULL AND canceled_at IS NULL`, roundID, settledAt)
}

func (r *welfareRepository) writeRechargeDrawRow(ctx context.Context, statement string, args ...any) error {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return err
	}
	result, err := exec.ExecContext(ctx, statement, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("recharge draw write affected %d rows, expected 1", affected)
	}
	return nil
}
