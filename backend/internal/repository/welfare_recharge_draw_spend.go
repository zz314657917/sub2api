package repository

import (
	"context"
	"strconv"
	"time"
)

// Use the usage occurrence date, not the time the settlement worker ran.
// The outbox proves the components of modern charges. For older charges only
// recognized balance legs and their attributable voucher debits can be used.
func (r *welfareRepository) RechargeDrawYesterdaySpend(ctx context.Context, userID int64, start, end time.Time, minimum float64) (string, bool, error) {
	exec, err := r.rechargeDrawExecutor(ctx)
	if err != nil {
		return "", false, err
	}
	var total string
	var passed bool
	err = scanSingleRow(ctx, exec, `
	WITH paid AS (
	 SELECT e.delta_usd, e.api_key_id, e.user_id, l.id AS usage_id, l.request_id, l.account_id,
	        CASE WHEN e.ledger_key='legacy:'||e.id::text THEN l.request_id ELSE e.ledger_key END AS charge_key,
	        o.id AS outbox_id, o.payload
	 FROM usage_logs l
	 JOIN billing_usage_entries e ON e.usage_log_id=l.id AND e.user_id=l.user_id AND e.api_key_id=l.api_key_id
	 LEFT JOIN usage_billing_settlement_outbox o ON o.usage_log_id=l.id
	 WHERE l.user_id=$1 AND l.created_at >= $2 AND l.created_at < $3 AND l.billing_status='applied'
	   AND e.applied AND e.billing_type=0 AND e.subscription_id IS NULL AND e.delta_usd>0
	   AND l.subscription_id IS NULL AND NULLIF(btrim(l.request_id),'') IS NOT NULL
	   AND (o.id IS NULL OR (o.status='applied' AND o.request_id=l.request_id AND o.api_key_id=l.api_key_id))
	   AND ((l.billing_type=0 AND (e.ledger_key=l.request_id OR e.ledger_key='legacy:'||e.id::text))
	     OR (l.billing_type=2 AND e.ledger_key=l.request_id||':trial-overage'))
	), unique_legs AS (
	 SELECT p.*, count(*) OVER (PARTITION BY p.usage_id,p.charge_key) AS copies FROM paid p
	), components AS (
	 SELECT p.*, coalesce(cmd.prepaid,0) AS prepaid, v.task_id, round(v.reserved_cost::numeric,10) AS reserved,
	        (SELECT COALESCE(SUM(d.amount-d.refunded_amount),0) FROM welfare_voucher_deductions d
	         WHERE d.user_id=p.user_id AND ((d.operation_type='usage_billing' AND d.operation_key=p.charge_key||':'||p.api_key_id)
	           OR (d.operation_type='openai_video' AND d.operation_key=v.task_id))) AS voucher
	 FROM unique_legs p
	 LEFT JOIN LATERAL (
	   SELECT count(*) AS matches, min((candidate->>'PrepaidBalanceCost')::numeric) AS prepaid,
	          min((candidate->>'BalanceCost')::numeric) AS balance,
	          min((candidate->>'SubscriptionCost')::numeric) AS subscription
	   FROM (VALUES (COALESCE(p.payload->'primary',p.payload)), (p.payload->'overage')) AS parts(candidate)
	   WHERE candidate->>'RequestID'=p.charge_key AND candidate->>'UserID'=p.user_id::text
	     AND candidate->>'APIKeyID'=p.api_key_id::text AND candidate->>'BillingType'='0'
	 ) cmd ON true
	 -- Video settlement may leave usage_log_id unset. The provider/task key is
	 -- unique; require matching request, owner, API key and upstream account.
	 LEFT JOIN openai_video_tasks v ON (v.usage_log_id IS NULL OR v.usage_log_id=p.usage_id) AND v.user_id=p.user_id
	   AND v.api_key_id=p.api_key_id AND v.account_id=p.account_id AND v.provider='openai'
	   AND v.task_id=substring(p.request_id FROM '^video_task:(.+)$') AND v.billing_status='charged' AND v.refunded_cost=0
	 WHERE p.copies=1 AND (p.outbox_id IS NULL OR (cmd.matches=1
	   AND coalesce(cmd.subscription,0)=0 AND coalesce(cmd.balance,0)>=0 AND coalesce(cmd.prepaid,0)>=0
	   AND round(coalesce(cmd.balance,0)+coalesce(cmd.prepaid,0),10)=p.delta_usd))
	), sum_spend AS (
	 SELECT COALESCE(SUM(GREATEST(0, delta_usd-voucher)),0) AS amount
	 FROM components
 WHERE CASE WHEN prepaid > 0 THEN task_id IS NOT NULL AND (reserved=round(prepaid,10) OR round(reserved,8)=prepaid)
	            WHEN request_id LIKE 'video_task:%' THEN task_id IS NOT NULL
	              AND CASE WHEN outbox_id IS NULL THEN reserved=delta_usd ELSE reserved=0 END
	            ELSE true END
	)
	SELECT trim_scale(amount)::text, amount > $4::numeric FROM sum_spend`,
		[]any{userID, start, end, strconv.FormatFloat(minimum, 'f', -1, 64)}, &total, &passed)
	return total, passed, err
}
