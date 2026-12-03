package repository

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.ArkVideoReceiptReader = (*usageBillingRepository)(nil)

func (r *usageBillingRepository) ReadArkVideoDebit(ctx context.Context, usageID *int64, userID, keyID, accountID int64, billingID string) (string, int, error) {
	if r == nil || r.db == nil {
		return "", 0, errors.New("usage billing repository unavailable")
	}
	// The ledger delta can include subscription and prepaid components. Match the
	// applied durable command as well as the dedup record and exclude composite
	// settlements. None of these checks uses today's account/billing mode.
	const query = `
 SELECT e.delta_usd::text, u.output_tokens
 FROM usage_logs u
 JOIN billing_usage_entries e ON e.usage_log_id = u.id AND e.ledger_key = u.request_id
 JOIN usage_billing_settlement_outbox o ON o.usage_log_id = u.id AND o.request_id = u.request_id AND o.api_key_id = u.api_key_id
 CROSS JOIN LATERAL (SELECT o.payload->'primary' AS p) command
 WHERE ($1::bigint IS NULL OR u.id=$1) AND u.user_id=$2 AND u.api_key_id=$3 AND u.account_id=$4 AND u.request_id=$5
 AND u.billing_status='applied' AND u.billing_type=$6 AND u.subscription_id IS NULL AND u.media_type='video'
 AND e.user_id=u.user_id AND e.api_key_id=u.api_key_id AND e.billing_type=u.billing_type AND e.subscription_id IS NULL AND e.applied
 AND e.delta_usd=u.actual_cost AND e.delta_usd>=0 AND u.output_tokens>=0
 AND o.status='applied' AND NOT (o.payload ? 'trial' OR o.payload ? 'overage')
 AND p @> jsonb_build_object('UsageLogID',u.id,'RequestID',u.request_id,'UserID',u.user_id,'APIKeyID',u.api_key_id,'AccountID',u.account_id,
 'BillingType',u.billing_type,'SubscriptionID',NULL,'SubscriptionCost',0,'PrepaidBalanceCost',0,'BalanceCost',e.delta_usd,'OutputTokens',u.output_tokens)
 AND NOT EXISTS (SELECT 1 FROM billing_usage_entries x WHERE x.usage_log_id=u.id AND x.ledger_key<>e.ledger_key)
 AND (EXISTS (SELECT 1 FROM usage_billing_dedup d WHERE d.request_id=u.request_id AND d.api_key_id=u.api_key_id AND d.request_fingerprint=p->>'RequestFingerprint')
 OR EXISTS (SELECT 1 FROM usage_billing_dedup_archive d WHERE d.request_id=u.request_id AND d.api_key_id=u.api_key_id AND d.request_fingerprint=p->>'RequestFingerprint'))`
	var amount string
	var tokens int
	err := r.db.QueryRowContext(ctx, query, usageID, userID, keyID, accountID, billingID, service.BillingTypeBalance).Scan(&amount, &tokens)
	return amount, tokens, err
}
