package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

var _ service.APIMartSettlementStore = (*usageBillingRepository)(nil)
var _ service.APIMartAdminReader = (*accountRepository)(nil)

func (r *accountRepository) ListAPIMartActuals(ctx context.Context, accountID, beforeID int64, limit int) ([]service.APIMartAdminRow, error) {
	if accountID <= 0 || beforeID < 0 || limit < 1 || limit > 100 {
		return nil, service.ErrUsageBillingCommandInvalid
	}
	rows, err := r.sql.QueryContext(ctx, `SELECT id,kind,status,reason,created_at,original_amount,upstream_usd,adjustment FROM apimart_actual_settlements WHERE account_id=$1 AND ($2::bigint=0 OR id<$2) ORDER BY id DESC LIMIT $3`, accountID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []service.APIMartAdminRow{}
	for rows.Next() {
		var v service.APIMartAdminRow
		if err := rows.Scan(&v.ID, &v.Kind, &v.Status, &v.Reason, &v.CreatedAt, &v.OriginalAmount, &v.UpstreamUSD, &v.Adjustment); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func registerAPIMartUsage(ctx context.Context, tx *sql.Tx, c *service.UsageBillingCommand) error {
	i := c.APIMartSettlement
	if !i.Valid() || i.Kind == "video" || c.UsageLogID <= 0 {
		return service.ErrUsageBillingCommandInvalid
	}
	// Never attach a new payment instruction to an unrelated or historical row.
	var created time.Time
	err := tx.QueryRowContext(ctx, `SELECT created_at FROM usage_logs WHERE id=$1 AND user_id=$2 AND api_key_id=$3 AND account_id=$4 AND request_id=$5 AND group_id IS NOT DISTINCT FROM $6 AND billing_status='pending'`, c.UsageLogID, c.UserID, c.APIKeyID, c.AccountID, c.RequestID, c.GroupID).Scan(&created)
	if err != nil {
		return err
	}
	return insertAPIMart(ctx, tx, c, created, c.BalanceCost+c.PrepaidBalanceCost+c.SubscriptionCost)
}
func registerAPIMartVideo(ctx context.Context, tx *sql.Tx, t *service.OpenAIVideoTask, in *service.OpenAIVideoTaskUpsertInput) error {
	i := in.APIMartSettlement
	if !i.Valid() || i.Kind != "video" || t.Provider != service.OpenAIVideoTaskProviderOpenAI || i.TaskIDs[0] != t.TaskID || (i.Model != t.UpstreamModel && !(t.UpstreamModel == "" && i.Model == t.Model)) || t.UserID != in.UserID || t.APIKeyID != in.APIKeyID || t.AccountID != in.AccountID {
		return service.ErrUsageBillingCommandInvalid
	}
	return insertAPIMart(ctx, tx, &service.UsageBillingCommand{RequestID: "video_task:" + t.TaskID, UserID: t.UserID, AccountID: t.AccountID, APIKeyID: t.APIKeyID, GroupID: t.GroupID, APIMartPayer: "video", APIMartSettlement: i}, t.CreatedAt, t.ReservedCost-t.RefundedCost)
}

// Attach the actual local terminal payment to an explicitly opted-in video.
// Never create an intent from polling, including old in-flight tasks. The
// original local outbox stays authoritative for prepaid vs subscription effects.
func bindAPIMartVideoPayment(ctx context.Context, tx *sql.Tx, paid *service.UsageBillingCommand) error {
	var id int64
	var original float64
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT id, original_amount,command FROM apimart_actual_settlements WHERE kind='video' AND local_request_id=$1 AND intent->>'Policy'='cost_multiplier' FOR UPDATE`, paid.RequestID).Scan(&id, &original, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var frozen service.UsageBillingCommand
	if err = json.Unmarshal(raw, &frozen); err != nil {
		return err
	}
	i := frozen.APIMartSettlement
	if !i.Valid() || paid.UserID != frozen.UserID || paid.APIKeyID != frozen.APIKeyID || paid.AccountID != frozen.AccountID || !sameAPIMartID(paid.GroupID, frozen.GroupID) {
		return service.ErrUsageBillingRequestConflict
	}
	bound := *paid
	bound.APIMartSettlement = i
	switch {
	case i.VideoSubscriptionID != nil:
		if !sameAPIMartID(i.VideoSubscriptionID, paid.SubscriptionID) || original != 0 || paid.BalanceCost != 0 || paid.PrepaidBalanceCost != 0 || paid.BillingType != service.BillingTypeSubscription {
			return service.ErrUsageBillingRequestConflict
		}
		bound.APIMartPayer = "subscription"
	case original > 0:
		if paid.PrepaidBalanceCost != original || paid.BalanceCost != 0 || paid.SubscriptionCost != 0 || paid.SubscriptionID != nil {
			return service.ErrUsageBillingRequestConflict
		}
		bound.APIMartPayer = "wallet"
	default:
		return service.ErrUsageBillingRequestConflict
	}
	cmd, err := json.Marshal(bound)
	if err != nil {
		return err
	}
	return exactAPIMartUpdate(ctx, tx, `UPDATE apimart_actual_settlements SET command=$2,usage_log_id=$3,original_amount=$4,subscription_id=$5,payer=$6,next_at=NOW() WHERE id=$1 AND usage_log_id IS NULL AND status='pending'`, id, string(cmd), paid.UsageLogID, paid.PrepaidBalanceCost+paid.SubscriptionCost, paid.SubscriptionID, bound.APIMartPayer)
}
func sameAPIMartID(a, b *int64) bool { return a == b || a != nil && b != nil && *a == *b }
func insertAPIMart(ctx context.Context, tx *sql.Tx, c *service.UsageBillingCommand, created time.Time, original float64) error {
	i := c.APIMartSettlement
	b, err := json.Marshal(i)
	if err != nil {
		return err
	}
	cmd, err := json.Marshal(c)
	if err != nil {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO apimart_actual_settlements(account_id,user_id,api_key_id,group_id,subscription_id,payer,kind,local_request_id,usage_log_id,intent,command,original_amount,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9::bigint,0),$10,$11,$12,$13) RETURNING id`, c.AccountID, c.UserID, c.APIKeyID, c.GroupID, c.SubscriptionID, c.APIMartPayer, i.Kind, c.RequestID, c.UsageLogID, string(b), string(cmd), original, created).Scan(&id)
	if err != nil {
		return err
	}
	for _, t := range i.TaskIDs {
		if err := bindAPIMartID(ctx, tx, id, i.CredentialHash, "task", t); err != nil {
			return err
		}
	}
	if i.RequestID != "" {
		if err := bindAPIMartID(ctx, tx, id, i.CredentialHash, "request", i.RequestID); err != nil {
			return err
		}
	}
	if i.ActualUSD != nil {
		_, err = tx.ExecContext(ctx, `UPDATE apimart_actual_settlements SET status='settled',upstream_usd=$2,adjustment=0,settled_at=NOW() WHERE id=$1`, id, *i.ActualUSD)
	}
	return err
}
func bindAPIMartID(ctx context.Context, tx *sql.Tx, id int64, hash, kind, key string) error {
	var owner int64
	err := tx.QueryRowContext(ctx, `INSERT INTO apimart_actual_bindings(credential_hash,namespace,identity,settlement_id) VALUES($1,$2,$3,$4) ON CONFLICT(credential_hash,namespace,identity) DO UPDATE SET settlement_id=apimart_actual_bindings.settlement_id RETURNING settlement_id`, hash, kind, key, id).Scan(&owner)
	if err == nil && owner != id {
		return service.ErrUsageBillingRequestConflict
	}
	return err
}
func (r *usageBillingRepository) ClaimAPIMart(ctx context.Context) (*service.APIMartSettlementJob, error) {
	var j service.APIMartSettlementJob
	var b, receipt, partial []byte
	err := r.db.QueryRowContext(ctx, `WITH due AS(SELECT id FROM apimart_actual_settlements WHERE status='pending' AND next_at<=NOW() ORDER BY next_at,id LIMIT 1 FOR UPDATE SKIP LOCKED) UPDATE apimart_actual_settlements s SET next_at=NOW()+interval '2 minutes', attempts=s.attempts+1 FROM due WHERE s.id=due.id RETURNING s.id,s.account_id,s.user_id,s.api_key_id,s.attempts,s.cursor_token,s.window_end,s.watermark,s.intent,s.created_at,COALESCE(s.group_id,0),s.evidence,s.partial_receipts`).Scan(&j.ID, &j.AccountID, &j.UserID, &j.APIKeyID, &j.Attempts, &j.Cursor, &j.WindowEnd, &j.Watermark, &b, &j.CreatedAt, &j.GroupID, &receipt, &partial)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &j.Intent); err != nil {
		return nil, err
	}
	if len(partial) > 0 {
		if err = json.Unmarshal(partial, &j.Partial); err != nil {
			return nil, err
		}
	}
	if len(receipt) > 0 {
		if err = json.Unmarshal(receipt, &j.Evidence); err != nil {
			return nil, err
		}
	}
	return &j, nil
}
func (r *usageBillingRepository) RetryAPIMart(ctx context.Context, j *service.APIMartSettlementJob, reason string) error {
	delay := min(3600, 5<<min(j.Attempts, 10))
	if reason == "scanning" {
		delay = 5
	}
	partial, err := json.Marshal(j.Partial)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE apimart_actual_settlements SET cursor_token=$3,reason=$4,next_at=NOW()+$5*interval '1 second',window_end=$6,watermark=$7,partial_receipts=$8 WHERE id=$1 AND attempts=$2 AND status='pending'`, j.ID, j.Attempts, j.Cursor, reason, delay, j.WindowEnd, j.Watermark, string(partial))
	return err
}
func (r *usageBillingRepository) ApplyAPIMart(ctx context.Context, j *service.APIMartSettlementJob, evidence []service.APIMartActualEvidence) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cmd, frozen []byte
	var original float64
	var attempts int
	var status string
	err = tx.QueryRowContext(ctx, `SELECT command,original_amount,attempts,status,evidence FROM apimart_actual_settlements WHERE id=$1 FOR UPDATE`, j.ID).Scan(&cmd, &original, &attempts, &status, &frozen)
	if err != nil {
		return err
	}
	if status == "settled" || attempts != j.Attempts {
		return nil
	}
	var c service.UsageBillingCommand
	if err = json.Unmarshal(cmd, &c); err != nil {
		return err
	}
	i := c.APIMartSettlement
	if !i.Valid() || c.AccountID != j.AccountID || c.UserID != j.UserID || c.APIKeyID != j.APIKeyID {
		return service.ErrUsageBillingRequestConflict
	}
	ids := i.TaskIDs
	if i.RequestID != "" {
		ids = []string{i.RequestID}
	}
	if len(ids) == 0 || len(ids) != len(evidence) {
		return service.ErrUsageBillingCommandInvalid
	}
	usd := decimal.Zero
	seen := map[string]bool{}
	for n, e := range evidence {
		if ids[n] == "" || e.RecordID != ids[n] || seen[e.RecordID] || e.CostUSD < 0 || math.IsNaN(e.CostUSD) || math.IsInf(e.CostUSD, 0) {
			return service.ErrUsageBillingCommandInvalid
		}
		if usd, ok := i.TaskActualUSD[e.RecordID]; ok && usd != e.CostUSD {
			return service.ErrUsageBillingRequestConflict
		}
		seen[e.RecordID] = true
		if err := bindAPIMartID(ctx, tx, j.ID, i.CredentialHash, "record", e.RecordID); err != nil {
			return err
		}
		usd = usd.Add(decimal.NewFromFloat(e.CostUSD))
	}
	if len(frozen) > 0 {
		var prior []service.APIMartActualEvidence
		if err = json.Unmarshal(frozen, &prior); err != nil {
			return err
		}
		if len(prior) != len(evidence) {
			return service.ErrUsageBillingRequestConflict
		}
		for n := range prior {
			if prior[n].RecordID != evidence[n].RecordID || prior[n].CostUSD != evidence[n].CostUSD {
				return service.ErrUsageBillingRequestConflict
			}
		}
	} else {
		receipt, err := json.Marshal(evidence)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE apimart_actual_settlements SET upstream_usd=$2,evidence=$3 WHERE id=$1`, j.ID, usd.String(), string(receipt)); err != nil {
			return err
		}
	}
	if i.Kind == "video" && i.ExplicitVideoMultiplier != nil {
		// Upstream may publish consume before the terminal request has been billed.
		// Freeze procurement now; never subtract a speculative reservation or pay twice.
		var billingStatus string
		if err = tx.QueryRowContext(ctx, `SELECT billing_status FROM openai_video_tasks WHERE provider='openai' AND task_id=$1 AND user_id=$2 AND api_key_id=$3 AND account_id=$4`, i.TaskIDs[0], c.UserID, c.APIKeyID, c.AccountID).Scan(&billingStatus); err != nil {
			return err
		}
		if billingStatus == service.OpenAIVideoTaskBillingFailedNoCost || billingStatus == service.OpenAIVideoTaskBillingRefunded {
			_, err = tx.ExecContext(ctx, `UPDATE apimart_actual_settlements SET status='settled',adjustment=0,reason='video_not_delivered',settled_at=NOW() WHERE id=$1`, j.ID)
			if err != nil {
				return err
			}
			return tx.Commit()
		}
		if billingStatus != service.OpenAIVideoTaskBillingCharged || c.UsageLogID <= 0 {
			if err = tx.Commit(); err != nil {
				return err
			}
			return service.ErrUsageBillingCommandInvalid
		}
	}
	// Fixed-price traffic records procurement only. The original payment path
	// (including failed-video refunds/trial coverage) retains full ownership.
	target := decimal.NewFromFloat(original)
	if i.Policy == "cost_multiplier" && c.APIMartPayer != "exempt" {
		target = usd.Mul(decimal.NewFromFloat(i.Multiplier)).Round(service.UsageBillingMonetaryScale)
	}
	delta, _ := target.Sub(decimal.NewFromFloat(original)).Round(service.UsageBillingMonetaryScale).Float64()
	if delta != 0 {
		// Preserve verified procurement even if funds or the original payment rail
		// are unavailable. Roll back *all* financial effects to this savepoint.
		if _, err = tx.ExecContext(ctx, `SAVEPOINT before_payment`); err != nil {
			return err
		}
		if paymentErr := r.adjustAPIMart(ctx, tx, j.ID, &c, delta); paymentErr != nil {
			if _, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT before_payment`); err != nil {
				return err
			}
			if err = tx.Commit(); err != nil {
				return err
			}
			return paymentErr
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE apimart_actual_settlements SET status='settled',upstream_usd=$2,adjustment=$3,reason='',settled_at=NOW() WHERE id=$1`, j.ID, usd.String(), delta)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *usageBillingRepository) adjustAPIMart(ctx context.Context, tx *sql.Tx, id int64, c *service.UsageBillingCommand, delta float64) error {
	var log service.UsageLog
	log.UserID = c.UserID
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM usage_logs WHERE id=$1 AND billing_status='applied' AND user_id=$2 AND api_key_id=$3 AND account_id=$4 FOR UPDATE`, c.UsageLogID, c.UserID, c.APIKeyID, c.AccountID).Scan(&log.CreatedAt); err != nil {
		return err
	}
	// Composite/free paths must never silently turn into wallet payments. A
	// settled revenue-share payout cannot be clawed back without its own ledger.
	if c.APIMartPayer != "wallet" && c.APIMartPayer != "subscription" {
		return service.ErrUsageBillingCommandInvalid
	}
	adj := &service.UsageBillingCommand{RequestID: fmt.Sprintf("apimart:adjust:%d", id), APIKeyID: c.APIKeyID, UserID: c.UserID, AccountID: c.AccountID, SubscriptionID: c.SubscriptionID, RequestPayloadHash: c.RequestFingerprint, BalanceCost: delta, UsageLogID: c.UsageLogID, BillingType: c.BillingType}
	adj.Normalize()
	ok, err := r.claimUsageBillingKey(ctx, tx, adj)
	if err != nil {
		return err
	}
	if !ok {
		return service.ErrUsageBillingRequestConflict
	}
	if c.APIMartPayer == "wallet" {
		if delta > 0 {
			_, err = deductBalanceOnly(ctx, tx, c.UserID, delta, true)
		} else {
			err = exactAPIMartUpdate(ctx, tx, `UPDATE users SET balance=balance-$2,updated_at=NOW() WHERE id=$1 AND deleted_at IS NULL`, c.UserID, delta)
		}
	} else {
		err = exactAPIMartUpdate(ctx, tx, `UPDATE user_subscriptions s SET daily_usage_usd=GREATEST(0,s.daily_usage_usd+CASE WHEN COALESCE(s.daily_window_start,$5)<=$5 THEN $4 ELSE 0 END), weekly_usage_usd=GREATEST(0,s.weekly_usage_usd+CASE WHEN COALESCE(s.weekly_window_start,$5)<=$5 THEN $4 ELSE 0 END),monthly_usage_usd=GREATEST(0,s.monthly_usage_usd+CASE WHEN COALESCE(s.monthly_window_start,$5)<=$5 THEN $4 ELSE 0 END),updated_at=NOW() FROM groups g WHERE s.id=$1 AND s.user_id=$2 AND s.group_id=$3 AND s.deleted_at IS NULL AND g.id=s.group_id AND ($4<=0 OR ((g.daily_limit_usd IS NULL OR g.daily_limit_usd<=0 OR s.daily_usage_usd+$4<=g.daily_limit_usd) AND (g.weekly_limit_usd IS NULL OR g.weekly_limit_usd<=0 OR s.weekly_usage_usd+$4<=g.weekly_limit_usd) AND (g.monthly_limit_usd IS NULL OR g.monthly_limit_usd<=0 OR s.monthly_usage_usd+$4<=g.monthly_limit_usd)))`, c.SubscriptionID, c.UserID, c.GroupID, delta, log.CreatedAt)
	}
	if err != nil {
		return err
	}
	if c.APIKeyQuotaCost > 0 {
		err = exactAPIMartUpdate(ctx, tx, `UPDATE api_keys SET quota_used=GREATEST(0,quota_used+$2),status=CASE WHEN status='quota_exhausted' AND quota_used+$2<quota THEN 'active' WHEN status='active' AND quota>0 AND quota_used+$2>=quota THEN 'quota_exhausted' ELSE status END WHERE id=$1 AND user_id=$3`, c.APIKeyID, delta, c.UserID)
		if err != nil {
			return err
		}
	}
	if c.APIKeyRateLimitCost > 0 {
		err = exactAPIMartUpdate(ctx, tx, `UPDATE api_keys SET usage_5h=GREATEST(0,usage_5h+CASE WHEN window_5h_start<=$3 THEN $2 ELSE 0 END),usage_1d=GREATEST(0,usage_1d+CASE WHEN window_1d_start<=$3 THEN $2 ELSE 0 END),usage_7d=GREATEST(0,usage_7d+CASE WHEN window_7d_start<=$3 THEN $2 ELSE 0 END) WHERE id=$1`, c.APIKeyID, delta, log.CreatedAt)
		if err != nil {
			return err
		}
	}
	if c.AccountShareOwnerUserID > 0 {
		err = exactAPIMartUpdate(ctx, tx, `UPDATE account_share_ledger SET actual_cost=actual_cost+$5,owner_amount=round((actual_cost+$5)*owner_rate_percent/100,8),platform_amount=(actual_cost+$5)-round((actual_cost+$5)*owner_rate_percent/100,8),updated_at=NOW() WHERE request_id=$1 AND api_key_id=$2 AND owner_user_id=$3 AND account_id=$4 AND status IN ('frozen','available') AND actual_cost+$5>=0`, c.RequestID, c.APIKeyID, c.AccountShareOwnerUserID, c.AccountID, delta)
		if err != nil {
			return err
		}
	}
	if _, err = r.insertUsageBillingEntry(ctx, tx, adj); err != nil {
		return err
	}
	if err = exactAPIMartUpdate(ctx, tx, `UPDATE usage_logs SET actual_cost=actual_cost+$2 WHERE id=$1`, c.UsageLogID, delta); err != nil {
		return err
	}
	return adjustUserUsageDailyActualCost(ctx, tx, &log, delta)
}
func exactAPIMartUpdate(ctx context.Context, tx *sql.Tx, q string, args ...any) error {
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return service.ErrUsageBillingCommandInvalid
	}
	return err
}
