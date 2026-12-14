package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type globalAIOPCV2Ledger struct {
	db      *sql.DB
	billing *service.BillingCacheService
	keys    *service.APIKeyService
}

func NewGlobalAIOPCV2Ledger(db *sql.DB, billing *service.BillingCacheService, keys *service.APIKeyService) service.GlobalAIOPCV2Ledger {
	return &globalAIOPCV2Ledger{db, billing, keys}
}

// Never turn a cache failure after commit into permission to retry a paid submission.
func (r *globalAIOPCV2Ledger) invalidate(ctx context.Context, userID int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if r.billing != nil {
		if err := r.billing.InvalidateUserBalance(ctx, userID); err != nil {
			logger.LegacyPrintf("repository.globalaiopc_v2", "balance cache invalidation failed for user %d: %v", userID, err)
		}
	}
	if r.keys != nil {
		r.keys.InvalidateAuthCacheByUserID(ctx, userID)
	}
}

func (r *globalAIOPCV2Ledger) MarkPollReview(ctx context.Context, id int64, token string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET state='review',reason='poll_exhausted',lease_token=NULL,lease_until=NULL,updated_at=NOW() WHERE id=$1 AND state='polling' AND lease_token=$2::uuid AND lease_until>NOW()`, id, token)
	return err
}

const v2TaskCols = `id,user_id,api_key_id,group_id,account_id,COALESCE(task_id,''),idempotency_hash,state,snapshot,reserved_cost::text,amount,settled_amount,absorbed_cost::text,charged_cost::text,reason,request_hash,COALESCE(lease_token::text,''),poll_attempts,created_at`
const v2Reviewable = `(state IN ('unknown','review') OR (state='submitting' AND created_at < NOW()-INTERVAL '15 minutes'))`

var v2Hash = regexp.MustCompile(`^[0-9a-f]{64}$`)
var v2Ref = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
var v2DecimalEvidence = regexp.MustCompile(`^-?[0-9]{1,64}(\.[0-9]{1,24})?$`)

func scanV2Task(s interface{ Scan(...any) error }) (*service.GlobalAIOPCV2Task, error) {
	var t service.GlobalAIOPCV2Task
	var b []byte
	if err := s.Scan(&t.ID, &t.UserID, &t.APIKeyID, &t.GroupID, &t.AccountID, &t.TaskID, &t.IdempotencyHash, &t.State, &b, &t.ReservedCost, &t.Amount, &t.SettledAmount, &t.AbsorbedCost, &t.ChargedCost, &t.Reason, &t.RequestHash, &t.LeaseToken, &t.PollAttempts, &t.CreatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &t.Snapshot); err != nil {
		return nil, err
	}
	return &t, nil
}
func v2IdempotencyHash(s string) any {
	if s == "" {
		return nil
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
func v2Lookup(ctx context.Context, q openAIVideoTaskQuerier, userID, keyID, groupID int64, idem, hash string) (*service.GlobalAIOPCV2Task, error) {
	t, err := scanV2Task(q.QueryRowContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE api_key_id=$1 AND user_id=$2 AND idempotency_hash=$3`, keyID, userID, v2IdempotencyHash(idem)))
	if err != nil {
		return nil, err
	}
	if t.RequestHash != hash || (groupID != 0 && groupID != t.GroupID) {
		return nil, service.ErrGlobalAIOPCV2Conflict
	}
	return t, nil
}
func (r *globalAIOPCV2Ledger) LookupReplay(ctx context.Context, userID, keyID, groupID int64, idem, hash string) (*service.GlobalAIOPCV2Task, error) {
	return v2Lookup(ctx, r.db, userID, keyID, groupID, idem, hash)
}
func (r *globalAIOPCV2Ledger) GetOwned(ctx context.Context, userID, keyID, groupID int64, taskID string) (*service.GlobalAIOPCV2Task, error) {
	return scanV2Task(r.db.QueryRowContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND task_id=$4`, userID, keyID, groupID, taskID))
}
func (r *globalAIOPCV2Ledger) GetByPrincipal(ctx context.Context, userID, keyID int64, taskID string) (*service.GlobalAIOPCV2Task, error) {
	return scanV2Task(r.db.QueryRowContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE user_id=$1 AND api_key_id=$2 AND task_id=$3 AND snapshot->>'official_seedance' IS DISTINCT FROM 'true'`, userID, keyID, taskID))
}

func (r *globalAIOPCV2Ledger) GetOfficialSeedanceByPrincipal(ctx context.Context, userID, keyID int64, publicID string) (*service.GlobalAIOPCV2Task, error) {
	if !service.IsGlobalAIOPCV2OfficialSeedancePublicID(publicID) {
		return nil, sql.ErrNoRows
	}
	hash := strings.TrimPrefix(publicID, "sdv2-")
	t, err := scanV2Task(r.db.QueryRowContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE user_id=$1 AND api_key_id=$2 AND idempotency_hash=$3 AND snapshot->>'official_seedance'='true'`, userID, keyID, hash))
	if err != nil {
		return nil, err
	}
	if service.GlobalAIOPCV2OfficialSeedancePublicID(t) != publicID {
		return nil, sql.ErrNoRows
	}
	return t, nil
}

func (r *globalAIOPCV2Ledger) Reserve(ctx context.Context, in service.GlobalAIOPCV2Reservation) (*service.GlobalAIOPCV2Task, bool, error) {
	if !v2Hash.MatchString(in.RequestHash) || strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 256 || in.Snapshot.AccountID != in.AccountID || !in.Snapshot.Confirmed || in.Snapshot.ModelKey == "" || len(in.Snapshot.ModelKey) > 100 || in.Snapshot.SKU == "" {
		return nil, false, service.ErrGlobalAIOPCV2InvalidEvidence
	}
	cost, err := in.Snapshot.ReserveAmount()
	if err != nil {
		return nil, false, err
	}
	b, err := json.Marshal(in.Snapshot)
	if err != nil {
		return nil, false, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	// Claim first; a concurrent insert waits on the unique key's transaction. Only
	// the owner debits the user and receives permission to send the paid POST.
	t, err := scanV2Task(tx.QueryRowContext(ctx, `INSERT INTO globalaiopc_v2_video_tasks(user_id,api_key_id,group_id,account_id,idempotency_hash,request_hash,snapshot,reserved_cost,state) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8::numeric,'submitting') ON CONFLICT (api_key_id,idempotency_hash) DO NOTHING RETURNING `+v2TaskCols, in.UserID, in.APIKeyID, in.GroupID, in.AccountID, v2IdempotencyHash(in.IdempotencyKey), in.RequestHash, string(b), cost))
	if errors.Is(err, sql.ErrNoRows) {
		t, err = v2Lookup(ctx, tx, in.UserID, in.APIKeyID, in.GroupID, in.IdempotencyKey, in.RequestHash)
		return t, false, err
	}
	if err != nil {
		return nil, false, err
	}
	// This path implements balance only; never silently bypass subscription, key
	// budgets, rolling spend limits or shared-account compensation. Validate the
	// current rows, not a stale scheduler/auth cache. Hold until the debit commits.
	var ok int
	admissionQuery := v2AdmissionQuery
	admissionArgs := []any{in.UserID, in.APIKeyID, in.GroupID, in.AccountID}
	if in.Snapshot.OfficialSeedance {
		admissionQuery += ` AND a.extra->'globalaiopc_v2_catalog'->>'identity'=$5
			AND EXISTS (SELECT 1 FROM jsonb_array_elements(a.extra->'globalaiopc_v2_catalog'->'skus') current_sku
				WHERE current_sku->>'sku'=$6 AND current_sku->>'revision'=$7 AND current_sku->>'configured'='true'
				AND current_sku->>'model_key'=$10 AND current_sku->>'billing_unit'='TIME_TOKEN_BASED'
				AND current_sku->>'unit_price'=$11 AND $12::bigint BETWEEN 4 AND CASE WHEN $8='doubao-seedance-2-5-260628' THEN 30 ELSE 15 END
				AND $11::text::numeric * $12::bigint = $13::numeric
				AND ($9::text='' OR $13::numeric <= NULLIF($9::text,'')::numeric))
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->>'identity'=$5
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->>'public_model'=$8
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->>'enabled'='true'
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->'rule'->>'sku_revision'=$7
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->'rule'->>'max_credits'=$9
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->'rule'->>'confirmed'='true'
			AND a.extra->'globalaiopc_v2_rule_official_seedance'->'rules'->$6->'rule'->>'sku'=$6`
		admissionArgs = append(admissionArgs, in.Snapshot.AccountIdentity, in.Snapshot.SKU, in.Snapshot.SKURevision, in.Snapshot.PublicModel, in.Snapshot.RuleMaxCredits, in.Snapshot.ModelKey, in.Snapshot.UnitPrice, in.Snapshot.DurationSeconds, in.Snapshot.MaxCredits)
	}
	err = tx.QueryRowContext(ctx, admissionQuery+` FOR SHARE OF k,g,ag,a`, admissionArgs...).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, service.ErrGlobalAIOPCV2BillingUnsupported
	}
	if err != nil {
		return nil, false, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE users SET balance=balance-$2::numeric,updated_at=NOW() WHERE id=$1 AND deleted_at IS NULL AND status='active' AND balance >= $2::numeric RETURNING 1`, in.UserID, cost).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, service.ErrInsufficientBalance
	}
	if err != nil {
		return nil, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	r.invalidate(ctx, t.UserID)
	return t, true, nil
}

const v2AdmissionQuery = `SELECT 1 FROM api_keys k
 JOIN groups g ON g.id=$3 JOIN account_groups ag ON ag.group_id=g.id AND ag.account_id=$4 JOIN accounts a ON a.id=ag.account_id
 WHERE k.id=$2 AND k.user_id=$1 AND k.deleted_at IS NULL AND k.status='active' AND (k.expires_at IS NULL OR k.expires_at>NOW())
 AND ((k.multi_group_routes='[]'::jsonb AND k.group_id=g.id) OR k.multi_group_routes @> jsonb_build_array(jsonb_build_object('group_id',g.id,'enabled',true)))
 AND k.quota=0 AND k.rate_limit_5h=0 AND k.rate_limit_1d=0 AND k.rate_limit_7d=0
 AND g.subscription_type='standard' AND g.routing_scope='video' AND g.platform='openai' AND g.status='active' AND g.deleted_at IS NULL
 AND a.deleted_at IS NULL AND a.status='active' AND a.platform='openai' AND a.type='apikey' AND a.parent_account_id IS NULL AND a.owner_user_id IS NULL
 AND a.extra @> '{"globalaiopc_v2_enabled":true}'::jsonb
 AND COALESCE((a.extra->>'quota_limit')::numeric,0)=0 AND COALESCE((a.extra->>'quota_daily_limit')::numeric,0)=0
 AND COALESCE((a.extra->>'quota_weekly_limit')::numeric,0)=0 AND COALESCE((a.extra->>'quota_monthly_limit')::numeric,0)=0`

func (r *globalAIOPCV2Ledger) AllowsVideoRetailV2(ctx context.Context, userID, keyID, groupID, accountID int64) (bool, error) {
	var ok int
	err := r.db.QueryRowContext(ctx, v2AdmissionQuery, userID, keyID, groupID, accountID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func v2Affected(result sql.Result, err error) error {
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return service.ErrGlobalAIOPCV2Conflict
		}
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.ErrGlobalAIOPCV2Conflict
	}
	return err
}
func (r *globalAIOPCV2Ledger) Bind(ctx context.Context, id, accountID int64, taskID string) error {
	if !service.IsGlobalAIOPCV2TaskID(taskID) {
		return service.ErrGlobalAIOPCV2InvalidEvidence
	}
	return v2Affected(r.db.ExecContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET task_id=$3,state=CASE WHEN task_id IS NULL THEN 'polling' ELSE state END,reason=CASE WHEN task_id IS NULL THEN '' ELSE reason END,updated_at=NOW() WHERE id=$1 AND account_id=$2 AND ((task_id IS NULL AND state IN ('submitting','unknown')) OR task_id=$3)`, id, accountID, taskID))
}
func (r *globalAIOPCV2Ledger) MarkUnknown(ctx context.Context, id int64) error {
	return v2Affected(r.db.ExecContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET state='unknown',reason='submission_unconfirmed',updated_at=NOW() WHERE id=$1 AND task_id IS NULL AND state IN ('submitting','unknown')`, id))
}

func v2Tasks(rows *sql.Rows) ([]service.GlobalAIOPCV2Task, error) {
	defer rows.Close()
	out := make([]service.GlobalAIOPCV2Task, 0)
	for rows.Next() {
		t, err := scanV2Task(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}
func (r *globalAIOPCV2Ledger) ClaimPoll(ctx context.Context, limit int, lease time.Duration) ([]service.GlobalAIOPCV2Task, error) {
	if limit < 1 || limit > 100 || lease < time.Second || lease > time.Hour {
		return nil, service.ErrGlobalAIOPCV2InvalidEvidence
	}
	rows, err := r.db.QueryContext(ctx, `WITH due AS (SELECT id FROM globalaiopc_v2_video_tasks WHERE state='polling' AND next_poll_at<=NOW() AND (lease_until IS NULL OR lease_until<=NOW()) ORDER BY next_poll_at,id LIMIT $1 FOR UPDATE SKIP LOCKED) UPDATE globalaiopc_v2_video_tasks SET lease_token=$2::uuid,lease_until=NOW()+$3::bigint*INTERVAL '1 millisecond',poll_attempts=poll_attempts+1,updated_at=NOW() WHERE id IN (SELECT id FROM due) RETURNING `+v2TaskCols, limit, uuid.NewString(), lease.Milliseconds())
	if err != nil {
		return nil, err
	}
	return v2Tasks(rows)
}
func (r *globalAIOPCV2Ledger) ReleasePoll(ctx context.Context, id int64, token string, delay time.Duration) error {
	if delay < 0 || delay > 24*time.Hour {
		return service.ErrGlobalAIOPCV2InvalidEvidence
	}
	_, err := r.db.ExecContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET lease_token=NULL,lease_until=NULL,next_poll_at=NOW()+$3::bigint*INTERVAL '1 millisecond',updated_at=NOW() WHERE id=$1 AND state='polling' AND lease_token=$2::uuid`, id, token, delay.Milliseconds())
	return err
}
func (r *globalAIOPCV2Ledger) ListReview(ctx context.Context, afterID int64, limit int) ([]service.GlobalAIOPCV2Task, int64, error) {
	if afterID < 0 || limit < 1 || limit > 100 {
		return nil, 0, service.ErrGlobalAIOPCV2InvalidEvidence
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE id>$1 AND `+v2Reviewable+` ORDER BY id LIMIT $2`, afterID, limit+1)
	if err != nil {
		return nil, 0, err
	}
	ts, err := v2Tasks(rows)
	if err != nil {
		return nil, 0, err
	}
	if len(ts) > limit {
		return ts[:limit], ts[limit-1].ID, nil
	}
	return ts, 0, nil
}

func (r *globalAIOPCV2Ledger) Observe(ctx context.Context, id, accountID int64, taskID string, terminal service.GlobalAIOPCV2Terminal) (*service.GlobalAIOPCV2Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t, err := scanV2Task(tx.QueryRowContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE id=$1 AND account_id=$2 AND task_id=$3 FOR UPDATE`, id, accountID, taskID))
	if err != nil {
		return nil, err
	}
	if t.State != "polling" {
		return t, nil
	}
	state, reason, cost := "review", "", ""
	var amount *string
	var receipt any
	if terminal.Amount != nil && v2DecimalEvidence.MatchString(*terminal.Amount) {
		amount = terminal.Amount
	}
	switch terminal.Status {
	case "succeeded":
		if amount == nil {
			reason = "amount_missing_or_invalid"
		} else if cost, err = t.Snapshot.Charge(*amount); err != nil {
			reason = "amount_invalid_or_above_cap"
		} else {
			state = "settled"
		}
	case "failed", "cancelled":
		if !v2Ref.MatchString(terminal.RefundReceipt) {
			reason = "refund_not_verified"
		} else {
			state = "refunded"
			cost = "0.00000000"
			receipt = terminal.RefundReceipt
		}
	default:
		return nil, service.ErrGlobalAIOPCV2InvalidEvidence
	}
	if state == "review" {
		t, err = scanV2Task(tx.QueryRowContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET state='review',reason=$2,amount=$3,lease_token=NULL,lease_until=NULL,updated_at=NOW() WHERE id=$1 RETURNING `+v2TaskCols, t.ID, reason, amount))
	} else {
		t.Amount = amount // first (and only) upstream terminal observation
		t, err = finalizeV2(ctx, tx, t, state, amount, cost, "0", receipt)
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if t.State == "settled" || t.State == "refunded" {
		r.invalidate(ctx, t.UserID)
	}
	return t, nil
}

// Caller holds the task row lock. Credit the unused hold, record actual usage,
// and close the task in one commit. Amounts remain decimal strings through SQL.
func finalizeV2(ctx context.Context, tx *sql.Tx, t *service.GlobalAIOPCV2Task, state string, amount *string, cost, absorbed string, receipt any) (*service.GlobalAIOPCV2Task, error) {
	if err := v2Affected(tx.ExecContext(ctx, `UPDATE users SET balance=balance+($2::numeric-$3::numeric),updated_at=NOW() WHERE id=$1 AND $3::numeric BETWEEN 0 AND $2::numeric`, t.UserID, t.ReservedCost, cost)); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("globalaiopc-v2:%d", t.ID)
	model, endpoint := t.Snapshot.ModelKey, service.GlobalAIOPCV2TasksPath
	if t.Snapshot.OfficialSeedance {
		upstream, ok := service.GlobalAIOPCV2OfficialSeedanceUpstreamModel(t.Snapshot.PublicModel)
		if !ok || upstream != t.Snapshot.ModelKey {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		model, endpoint = t.Snapshot.PublicModel, service.SeedanceTasksPath
		if service.GlobalAIOPCV2OfficialSeedancePublicID(t) == "" {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		// request_id is VARCHAR(64); keep the full scoped digest without the public prefix.
		key = t.IdempotencyHash
	}
	var logID int64
	// Account statistics represent procurement (net credits × conversion), not
	// the user's retail price. Refunded jobs have no net account spend.
	netCredits := "0"
	if state == "settled" {
		if amount == nil {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		netCredits = *amount
	}
	err := tx.QueryRowContext(ctx, `WITH logged AS (
		INSERT INTO usage_logs(user_id,api_key_id,group_id,account_id,request_id,model,requested_model,upstream_model,
			total_cost,actual_cost,rate_multiplier,account_stats_cost,account_rate_multiplier,billing_type,request_type,media_type,
			billing_mode,billing_status,inbound_endpoint,upstream_endpoint)
		VALUES ($1,$2,$3,$4,$5,$6,$6,$6,$7::numeric,$7::numeric,1,$9::numeric*$10::numeric,1,0,1,'video',
			'upstream_credits','applied',$11,$11) RETURNING id,user_id,created_at,actual_cost
	), rollup AS (
		INSERT INTO user_usage_daily_stats(user_id,usage_date,requests,actual_cost,night_requests)
		SELECT user_id,(created_at AT TIME ZONE $8)::date,1,actual_cost,(EXTRACT(HOUR FROM created_at AT TIME ZONE $8)<6)::int FROM logged
		ON CONFLICT(user_id,usage_date) DO UPDATE SET requests=user_usage_daily_stats.requests+1,
			actual_cost=user_usage_daily_stats.actual_cost+EXCLUDED.actual_cost,
			night_requests=user_usage_daily_stats.night_requests+EXCLUDED.night_requests,updated_at=NOW()
	) SELECT id FROM logged`, t.UserID, t.APIKeyID, t.GroupID, t.AccountID, key, model, cost, usageStatsTimezoneName(), netCredits, t.Snapshot.CreditRate, endpoint).Scan(&logID)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO billing_usage_entries(usage_log_id,ledger_key,user_id,api_key_id,billing_type,delta_usd) VALUES($1,$2,$3,$4,0,$5::numeric)`, logID, key, t.UserID, t.APIKeyID, cost)
	if err != nil {
		return nil, err
	}
	return scanV2Task(tx.QueryRowContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET state=$2,amount=COALESCE(amount,$3),charged_cost=$4::numeric,usage_log_id=$5,receipt_ref=$6,settled_amount=$7,absorbed_cost=$8::numeric,reason='',lease_token=NULL,lease_until=NULL,updated_at=NOW() WHERE id=$1 RETURNING `+v2TaskCols, t.ID, state, t.Amount, cost, logID, receipt, netCredits, absorbed))
}
func (r *globalAIOPCV2Ledger) Resolve(ctx context.Context, id, actorID int64, in service.GlobalAIOPCV2Resolution) (*service.GlobalAIOPCV2Task, error) {
	if actorID <= 0 || !v2Ref.MatchString(in.EvidenceRef) {
		return nil, service.ErrGlobalAIOPCV2InvalidEvidence
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t, err := scanV2Task(tx.QueryRowContext(ctx, `SELECT `+v2TaskCols+` FROM globalaiopc_v2_video_tasks WHERE id=$1 AND `+v2Reviewable+` FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrGlobalAIOPCV2Conflict
	}
	if err != nil {
		return nil, err
	}
	switch in.Action {
	case "bind":
		if t.TaskID != "" || !service.IsGlobalAIOPCV2TaskID(in.TaskID) || in.Amount != nil {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		t, err = scanV2Task(tx.QueryRowContext(ctx, `UPDATE globalaiopc_v2_video_tasks SET task_id=$2,state='polling',next_poll_at=NOW(),reason='',updated_at=NOW() WHERE id=$1 RETURNING `+v2TaskCols, id, in.TaskID))
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, service.ErrGlobalAIOPCV2Conflict
		}
	case "settle", "absorb_overage":
		if in.Amount == nil || in.TaskID != "" || !v2DecimalEvidence.MatchString(*in.Amount) {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		credits, e := decimal.NewFromString(*in.Amount)
		if e != nil || credits.IsNegative() {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		// A bill cannot silently revise the first valid upstream amount downwards.
		if t.Amount != nil {
			seen, e := decimal.NewFromString(*t.Amount)
			if e != nil || (!seen.IsNegative() && !seen.Equal(credits)) {
				return nil, service.ErrGlobalAIOPCV2InvalidEvidence
			}
		}
		p := t.Snapshot
		cap, e := decimal.NewFromString(p.MaxCredits)
		if e != nil {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		over := credits.GreaterThan(cap)
		if over != (in.Action == "absorb_overage") {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		// Compute the uncapped retail valuation only for an explicit platform
		// write-off; never change the frozen snapshot or charge beyond the hold.
		if over {
			p.MaxCredits = *in.Amount
		}
		retail, e := p.Charge(*in.Amount)
		if e != nil {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		cost, absorbed := retail, "0"
		if over {
			v, _ := decimal.NewFromString(retail)
			reserved, e := decimal.NewFromString(t.ReservedCost)
			if e != nil || v.LessThan(reserved) {
				return nil, service.ErrGlobalAIOPCV2InvalidEvidence
			}
			cost = t.ReservedCost
			absorbed = v.Sub(reserved).StringFixed(8)
		}
		t, err = finalizeV2(ctx, tx, t, "settled", in.Amount, cost, absorbed, nil)
	case "refund":
		if in.Amount != nil || in.TaskID != "" {
			return nil, service.ErrGlobalAIOPCV2InvalidEvidence
		}
		t, err = finalizeV2(ctx, tx, t, "refunded", t.Amount, "0.00000000", "0", in.EvidenceRef)
	default:
		return nil, service.ErrGlobalAIOPCV2InvalidEvidence
	}
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO globalaiopc_v2_video_resolutions(task_row_id,actor_id,action,evidence_ref) VALUES($1,$2,$3,$4)`, id, actorID, in.Action, in.EvidenceRef)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if t.State == "settled" || t.State == "refunded" {
		r.invalidate(ctx, t.UserID)
	}
	return t, nil
}
