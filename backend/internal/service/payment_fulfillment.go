package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentauditlog"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// ErrOrderNotFound is returned by HandlePaymentNotification when the webhook
// references an out_trade_no that does not exist in our DB. Callers (webhook
// handlers) should treat this as a terminal, non-retryable condition and still
// respond with a 2xx success to the provider — otherwise the provider will keep
// retrying forever (e.g. when a foreign environment's webhook endpoint is
// misconfigured to point at us, or when our orders table has been wiped).
var ErrOrderNotFound = errors.New("payment order not found")

// --- Payment Notification & Fulfillment ---

func (s *PaymentService) HandlePaymentNotification(ctx context.Context, n *payment.PaymentNotification, pk string) error {
	if strings.EqualFold(strings.TrimSpace(pk), payment.TypeBEpusdt) {
		return ErrBEpusdtInvalidNotification // dedicated signed webhook only
	}
	if n.Status != payment.NotificationStatusSuccess {
		return nil
	}
	// Look up order by out_trade_no (the external order ID we sent to the provider)
	order, err := s.entClient.PaymentOrder.Query().Where(paymentorder.OutTradeNo(n.OrderID)).Only(ctx)
	if err != nil {
		// Fallback only for true legacy "sub2_N" DB-ID payloads when the
		// current out_trade_no lookup genuinely did not find an order.
		if oid, ok := parseLegacyPaymentOrderID(n.OrderID, err); ok {
			return s.confirmPayment(ctx, oid, n.TradeNo, n.Amount, pk, n.Metadata)
		}
		if dbent.IsNotFound(err) {
			return fmt.Errorf("%w: out_trade_no=%s", ErrOrderNotFound, n.OrderID)
		}
		return fmt.Errorf("lookup order failed for out_trade_no %s: %w", n.OrderID, err)
	}
	return s.confirmPayment(ctx, order.ID, n.TradeNo, n.Amount, pk, n.Metadata)
}

func parseLegacyPaymentOrderID(orderID string, lookupErr error) (int64, bool) {
	if !dbent.IsNotFound(lookupErr) {
		return 0, false
	}
	orderID = strings.TrimSpace(orderID)
	if !strings.HasPrefix(orderID, orderIDPrefix) {
		return 0, false
	}
	trimmed := strings.TrimPrefix(orderID, orderIDPrefix)
	if trimmed == "" || trimmed == orderID {
		return 0, false
	}
	oid, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || oid <= 0 {
		return 0, false
	}
	return oid, true
}

func (s *PaymentService) confirmPayment(ctx context.Context, oid int64, tradeNo string, paid float64, pk string, metadata map[string]string) error {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		slog.Error("order not found", "orderID", oid)
		return nil
	}
	if isBEpusdtOrder(o) {
		return ErrBEpusdtInvalidNotification
	}
	instanceProviderKey := ""
	if inst, instErr := s.getOrderProviderInstance(ctx, o); instErr == nil && inst != nil {
		instanceProviderKey = inst.ProviderKey
	}
	expectedProviderKey := expectedNotificationProviderKeyForOrder(s.registry, o, instanceProviderKey)
	if expectedProviderKey != "" && strings.TrimSpace(pk) != "" && !strings.EqualFold(expectedProviderKey, strings.TrimSpace(pk)) {
		s.writeAuditLog(ctx, o.ID, "PAYMENT_PROVIDER_MISMATCH", pk, map[string]any{
			"expectedProvider": expectedProviderKey,
			"actualProvider":   pk,
			"tradeNo":          tradeNo,
		})
		return fmt.Errorf("provider mismatch: expected %s, got %s", expectedProviderKey, pk)
	}
	if err := validateProviderNotificationMetadata(o, pk, metadata); err != nil {
		s.writeAuditLog(ctx, o.ID, "PAYMENT_PROVIDER_METADATA_MISMATCH", pk, map[string]any{
			"detail":  err.Error(),
			"tradeNo": tradeNo,
		})
		return err
	}
	if !isValidProviderAmount(paid) {
		s.writeAuditLog(ctx, o.ID, "PAYMENT_INVALID_AMOUNT", pk, map[string]any{
			"expected": o.PayAmount,
			"paid":     paid,
			"tradeNo":  tradeNo,
		})
		return fmt.Errorf("invalid paid amount from provider: %v", paid)
	}
	if math.Abs(paid-o.PayAmount) > paymentAmountToleranceForCurrency(PaymentOrderCurrency(o)) {
		s.writeAuditLog(ctx, o.ID, "PAYMENT_AMOUNT_MISMATCH", pk, map[string]any{"expected": o.PayAmount, "paid": paid, "tradeNo": tradeNo})
		return fmt.Errorf("amount mismatch: expected %s, got %s", strconv.FormatFloat(o.PayAmount, 'f', -1, 64), strconv.FormatFloat(paid, 'f', -1, 64))
	}
	providerKey := expectedProviderKey
	if providerKey == "" {
		providerKey = pk
	}
	return s.toPaid(ctx, o, tradeNo, paid, pk, paymentMethodFingerprint(providerKey, metadata))
}

func paymentAmountToleranceForCurrency(currency string) float64 {
	minorUnit := payment.CurrencyMinorUnit(currency)
	if minorUnit <= 2 {
		return amountToleranceCNY
	}
	return math.Pow10(-minorUnit) / 2
}

func isValidProviderAmount(amount float64) bool {
	return amount > 0 && !math.IsNaN(amount) && !math.IsInf(amount, 0)
}

func validateProviderNotificationMetadata(order *dbent.PaymentOrder, providerKey string, metadata map[string]string) error {
	return validateProviderSnapshotMetadata(order, providerKey, metadata)
}

func expectedNotificationProviderKey(registry *payment.Registry, orderPaymentType string, orderProviderKey string, instanceProviderKey string) string {
	if key := strings.TrimSpace(instanceProviderKey); key != "" {
		return key
	}
	if key := strings.TrimSpace(orderProviderKey); key != "" {
		return key
	}
	if registry != nil {
		if key := strings.TrimSpace(registry.GetProviderKey(payment.PaymentType(orderPaymentType))); key != "" {
			return key
		}
	}
	return strings.TrimSpace(orderPaymentType)
}

func (s *PaymentService) toPaid(ctx context.Context, o *dbent.PaymentOrder, tradeNo string, paid float64, pk string, methodFingerprint string) error {
	previousStatus := o.Status
	now := time.Now()
	grace := now.Add(-paymentGraceMinutes * time.Minute)
	c, err := s.entClient.PaymentOrder.Update().Where(
		paymentorder.IDEQ(o.ID),
		paymentorder.Or(
			paymentorder.StatusEQ(OrderStatusPending),
			paymentorder.StatusEQ(OrderStatusCancelled),
			paymentorder.And(
				paymentorder.StatusEQ(OrderStatusExpired),
				paymentorder.UpdatedAtGTE(grace),
			),
		),
	).SetStatus(OrderStatusPaid).SetPayAmount(paid).SetPaymentTradeNo(tradeNo).SetPaidAt(now).ClearFailedAt().ClearFailedReason().Save(ctx)
	if err != nil {
		return fmt.Errorf("update to PAID: %w", err)
	}
	if c == 0 {
		return s.alreadyProcessed(ctx, o)
	}
	s.persistPaymentMethodFingerprint(ctx, o.ID, methodFingerprint)
	if previousStatus == OrderStatusCancelled || previousStatus == OrderStatusExpired {
		slog.Info("order recovered from webhook payment success",
			"orderID", o.ID,
			"previousStatus", previousStatus,
			"tradeNo", tradeNo,
			"provider", pk,
		)
		s.writeAuditLog(ctx, o.ID, "ORDER_RECOVERED", pk, map[string]any{
			"previous_status": previousStatus,
			"tradeNo":         tradeNo,
			"paidAmount":      paid,
			"reason":          "webhook payment success received after order " + previousStatus,
		})
	}
	s.writeAuditLog(ctx, o.ID, "ORDER_PAID", pk, map[string]any{"tradeNo": tradeNo, "paidAmount": paid})
	return s.executeFulfillment(ctx, o.ID)
}

func (s *PaymentService) persistPaymentMethodFingerprint(ctx context.Context, orderID int64, fingerprint string) {
	fingerprint = strings.TrimSpace(fingerprint)
	if s == nil || s.entClient == nil || orderID <= 0 || fingerprint == "" {
		return
	}
	if _, err := s.entClient.ExecContext(ctx, `
UPDATE payment_orders
SET payment_method_fingerprint = $1,
    updated_at = NOW()
WHERE id = $2
  AND payment_method_fingerprint = ''`, fingerprint, orderID); err != nil {
		slog.Warn("persist payment method fingerprint failed", "orderID", orderID, "error", err)
	}
}

func (s *PaymentService) alreadyProcessed(ctx context.Context, o *dbent.PaymentOrder) error {
	cur, err := s.entClient.PaymentOrder.Get(ctx, o.ID)
	if err != nil {
		return nil
	}
	switch cur.Status {
	case OrderStatusCompleted, OrderStatusRefunded:
		return nil
	case OrderStatusFailed:
		return s.executeFulfillment(ctx, o.ID)
	case OrderStatusPaid, OrderStatusRecharging:
		return fmt.Errorf("order %d is being processed", o.ID)
	case OrderStatusExpired:
		slog.Warn("webhook payment success for expired order beyond grace period",
			"orderID", o.ID,
			"status", cur.Status,
			"updatedAt", cur.UpdatedAt,
		)
		s.writeAuditLog(ctx, o.ID, "PAYMENT_AFTER_EXPIRY", "system", map[string]any{
			"status":    cur.Status,
			"updatedAt": cur.UpdatedAt,
			"reason":    "payment arrived after expiry grace period",
		})
		return nil
	default:
		return nil
	}
}

func (s *PaymentService) executeFulfillment(ctx context.Context, oid int64) error {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}
	switch o.OrderType {
	case payment.OrderTypeSubscription:
		return s.ExecuteSubscriptionFulfillment(ctx, oid)
	case payment.OrderTypeGroupBuy:
		return s.ExecuteGroupBuyFulfillment(ctx, oid)
	default:
		return s.ExecuteBalanceFulfillment(ctx, oid)
	}
}

func (s *PaymentService) ExecuteGroupBuyFulfillment(ctx context.Context, oid int64) error {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.Status == OrderStatusCompleted {
		return nil
	}
	if psIsRefundStatus(o.Status) {
		return infraerrors.BadRequest("INVALID_STATUS", "refund-related order cannot fulfill")
	}
	if o.Status != OrderStatusPaid && o.Status != OrderStatusFailed {
		return infraerrors.BadRequest("INVALID_STATUS", "order cannot fulfill in status "+o.Status)
	}
	if s.groupBuySvc == nil {
		return infraerrors.InternalServer("GROUP_BUY_FULFILLMENT_NOT_CONFIGURED", "group buy fulfillment is not configured")
	}
	c, err := s.entClient.PaymentOrder.Update().
		Where(paymentorder.IDEQ(oid), paymentorder.StatusIn(OrderStatusPaid, OrderStatusFailed)).
		SetStatus(OrderStatusRecharging).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("lock group buy fulfillment: %w", err)
	}
	if c == 0 {
		return nil
	}
	if err := s.groupBuySvc.HandleGroupBuyOrderPaid(ctx, oid); err != nil {
		s.markFailed(ctx, oid, balanceFulfillmentClaim{}, err)
		return err
	}
	if err := s.markCompleted(ctx, o, "GROUP_BUY_SEAT_PAID"); err != nil {
		s.markFailed(ctx, oid, balanceFulfillmentClaim{}, err)
		return err
	}
	return nil
}

type balanceFulfillmentClaim struct {
	bePusdt   bool
	updatedAt time.Time
}

func (s *PaymentService) ExecuteBalanceFulfillment(ctx context.Context, oid int64) error {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.Status == OrderStatusCompleted {
		return nil
	}
	if psIsRefundStatus(o.Status) {
		return infraerrors.BadRequest("INVALID_STATUS", "refund-related order cannot fulfill")
	}
	beOrder := isBEpusdtOrder(o)
	if beOrder {
		if err := s.validatePersistedBEpusdtPayment(o); err != nil {
			return infraerrors.BadRequest("INVALID_STATUS", "BEpusdt payment evidence is invalid")
		}
	}
	if o.Status != OrderStatusPaid && o.Status != OrderStatusFailed && !(beOrder && o.Status == OrderStatusRecharging) {
		return infraerrors.BadRequest("INVALID_STATUS", "order cannot fulfill in status "+o.Status)
	}
	// Keep the claim timestamp in the same location as the value read from
	// storage, and advance by one persisted microsecond for a distinct CAS
	// version. Stale-claim eligibility is checked with Go time comparisons
	// below rather than SQLite's timezone-unaware string comparison.
	claimTime := time.Now().In(o.UpdatedAt.Location()).Truncate(time.Microsecond)
	minClaimTime := o.UpdatedAt.Truncate(time.Microsecond).Add(time.Microsecond)
	if claimTime.Before(minClaimTime) {
		claimTime = minClaimTime
	}
	claim := s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(oid))
	if beOrder {
		if o.PaidAt == nil || o.OrderType != payment.OrderTypeBalance || o.CompletedAt != nil {
			return infraerrors.BadRequest("INVALID_STATUS", "BEpusdt order lacks durable paid evidence")
		}
		claim.Where(
			paymentorder.StatusEQ(o.Status),
			paymentorder.UpdatedAtEQ(o.UpdatedAt),
			paymentorder.PaidAtNotNil(),
			paymentorder.CompletedAtIsNil(),
			paymentorder.OrderTypeEQ(payment.OrderTypeBalance),
		)
		if o.Status == OrderStatusRecharging {
			// Compare instants in Go. SQLite stores timestamps as text, and its
			// lexical LT does not normalize offsets such as +08:00 vs UTC.
			if o.UpdatedAt.After(time.Now().Add(-bepusdtStaleFulfillmentAge)) {
				return infraerrors.Conflict("CONFLICT", "BEpusdt payment not yet fulfilled: order is being processed")
			}
		}
		// Keep every BEpusdt claim (including admin retries) shorter than the
		// stale-claim recovery window used by verified callbacks.
		boundedCtx, cancel := context.WithTimeout(ctx, bepusdtSettlementTimeout)
		defer cancel()
		ctx = boundedCtx
	} else {
		// Preserve the original ordinary-payment state gate: only a paid or
		// failed order can be claimed, never an order another worker claimed.
		claim.Where(paymentorder.StatusIn(OrderStatusPaid, OrderStatusFailed))
	}
	claim.SetStatus(OrderStatusRecharging)
	if beOrder {
		claim.SetUpdatedAt(claimTime)
		claim.ClearFailedAt().ClearFailedReason()
	}
	c, err := claim.Save(ctx)
	if err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	if c == 0 {
		return nil
	}
	claimVersion := balanceFulfillmentClaim{bePusdt: beOrder}
	if beOrder {
		claimVersion.updatedAt = claimTime
	}
	if err := s.doBalance(ctx, o); err != nil {
		s.markFailed(ctx, oid, claimVersion, err)
		return err
	}
	return nil
}

// redeemAction represents the idempotency decision for balance fulfillment.
type redeemAction int

const (
	// redeemActionCreate: code does not exist — create it, then redeem.
	redeemActionCreate redeemAction = iota
	// redeemActionRedeem: code exists but is unused — skip creation, redeem only.
	redeemActionRedeem
	// redeemActionSkipCompleted: code exists and is already used — skip to mark completed.
	redeemActionSkipCompleted
)

// resolveRedeemAction decides the idempotency action based on an existing redeem code lookup.
// existing is the result of GetByCode; lookupErr is the error from that call.
func resolveRedeemAction(existing *RedeemCode, lookupErr error) (redeemAction, error) {
	if lookupErr != nil {
		if errors.Is(lookupErr, ErrRedeemCodeNotFound) {
			return redeemActionCreate, nil
		}
		return redeemActionCreate, fmt.Errorf("lookup payment redeem code: %w", lookupErr)
	}
	if existing == nil {
		return redeemActionCreate, nil
	}
	if existing.IsUsed() {
		return redeemActionSkipCompleted, nil
	}
	return redeemActionRedeem, nil
}

func validatePaymentRedeemCode(o *dbent.PaymentOrder, code *RedeemCode) error {
	if o == nil || code == nil {
		return errors.New("payment redeem code validation requires an order and code")
	}
	if code.Code != o.RechargeCode {
		return fmt.Errorf("payment redeem code mismatch for order %d", o.ID)
	}
	if code.Type != RedeemTypeBalance {
		return fmt.Errorf("payment redeem code type mismatch for order %d: got %s", o.ID, code.Type)
	}
	if math.IsNaN(code.Value) || math.IsInf(code.Value, 0) || math.Abs(code.Value-o.Amount) > 1e-8 {
		return fmt.Errorf("payment redeem code amount mismatch for order %d: expected %.8f, got %.8f", o.ID, o.Amount, code.Value)
	}
	switch code.Status {
	case StatusUnused:
		if code.UsedBy != nil {
			return fmt.Errorf("unused payment redeem code has a user for order %d", o.ID)
		}
	case StatusUsed:
		if code.UsedBy == nil || *code.UsedBy != o.UserID {
			return fmt.Errorf("payment redeem code user mismatch for order %d", o.ID)
		}
	default:
		return fmt.Errorf("payment redeem code has invalid status for order %d: %s", o.ID, code.Status)
	}
	return nil
}

func (s *PaymentService) doBalance(ctx context.Context, o *dbent.PaymentOrder) error {
	o, err := s.creditBalanceOrder(ctx, o)
	if err != nil {
		return err
	}
	if s.redeemService != nil {
		s.redeemService.invalidateRedeemCaches(ctx, o.UserID, &RedeemCode{Type: RedeemTypeBalance})
	}
	if err := s.applyAffiliateRebateForOrder(ctx, o); err != nil {
		return err
	}
	if err := s.applyFirstRechargeBonusForOrder(ctx, o); err != nil {
		return err
	}
	if err := s.applyAffiliateFirstRechargeRewardForOrder(ctx, o); err != nil {
		return err
	}
	return s.markCompleted(ctx, o, "RECHARGE_SUCCESS")
}

func (s *PaymentService) applyFirstRechargeBonusForOrder(ctx context.Context, o *dbent.PaymentOrder) error {
	if s == nil || s.welfareService == nil || o == nil || !legacyWelfareFirstRechargeAllowed(o) {
		return nil
	}
	if _, err := s.welfareService.GrantFirstRechargeBonusForOrder(ctx, o.ID); err != nil {
		s.writeAuditLog(ctx, o.ID, "FIRST_RECHARGE_BONUS_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("grant first recharge bonus: %w", err)
	}
	return nil
}

func (s *PaymentService) markCompleted(ctx context.Context, o *dbent.PaymentOrder, auditAction string) error {
	now := time.Now()
	updated, err := s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(o.ID), paymentorder.StatusEQ(OrderStatusRecharging)).SetStatus(OrderStatusCompleted).SetCompletedAt(now).Save(ctx)
	if err != nil {
		return fmt.Errorf("mark completed: %w", err)
	}
	s.writeAuditLog(ctx, o.ID, auditAction, "system", map[string]any{
		"rechargeCode":   o.RechargeCode,
		"creditedAmount": o.Amount,
		"payAmount":      o.PayAmount,
	})
	if updated > 0 {
		completedAt := now
		o.CompletedAt = &completedAt
		s.recalculateMembershipBestEffort(ctx, o, "payment_completed")
		s.notifyPaymentCompletedBestEffort(ctx, o)
		s.dispatchPaymentFulfillmentNotification(o, auditAction)
	}
	return nil
}

func (s *PaymentService) dispatchPaymentFulfillmentNotification(o *dbent.PaymentOrder, auditAction string) {
	if s == nil || s.notificationEmailService == nil || o == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), emailSendTimeout)
		defer cancel()

		var err error
		switch auditAction {
		case "RECHARGE_SUCCESS":
			err = s.sendBalanceRechargeSuccessNotification(ctx, o)
		case "SUBSCRIPTION_SUCCESS":
			err = s.sendSubscriptionPurchaseSuccessNotification(ctx, o)
		default:
			return
		}
		if err != nil {
			slog.Warn("payment fulfillment notification email failed", "order_id", o.ID, "action", auditAction, "err", err.Error())
		}
	}()
}

func (s *PaymentService) sendBalanceRechargeSuccessNotification(ctx context.Context, o *dbent.PaymentOrder) error {
	currentBalance := ""
	if s.userRepo != nil {
		if user, err := s.userRepo.GetByID(ctx, o.UserID); err == nil && user != nil {
			currentBalance = fmt.Sprintf("%.2f", user.Balance)
		}
	}
	return s.notificationEmailService.Send(ctx, NotificationEmailSendInput{
		Event:          NotificationEmailEventBalanceRechargeSuccess,
		RecipientEmail: o.UserEmail,
		RecipientName:  firstNonEmpty(o.UserName, o.UserEmail),
		UserID:         o.UserID,
		SourceType:     "payment_order",
		SourceID:       strconv.FormatInt(o.ID, 10),
		Variables: map[string]string{
			"recharge_amount": fmt.Sprintf("%.2f", o.Amount),
			"current_balance": currentBalance,
			"order_id":        strconv.FormatInt(o.ID, 10),
		},
	})
}

func (s *PaymentService) sendSubscriptionPurchaseSuccessNotification(ctx context.Context, o *dbent.PaymentOrder) error {
	variables := map[string]string{
		"subscription_group": "Subscription",
		"subscription_days":  "",
		"expiry_time":        "",
		"order_id":           strconv.FormatInt(o.ID, 10),
	}
	if o.SubscriptionDays != nil {
		variables["subscription_days"] = strconv.Itoa(*o.SubscriptionDays)
	}
	if o.SubscriptionGroupID != nil {
		if s.groupRepo != nil {
			if group, err := s.groupRepo.GetByID(ctx, *o.SubscriptionGroupID); err == nil && group != nil && strings.TrimSpace(group.Name) != "" {
				variables["subscription_group"] = group.Name
			}
		}
		if s.subscriptionSvc != nil {
			if sub, err := s.subscriptionSvc.GetActiveSubscription(ctx, o.UserID, *o.SubscriptionGroupID); err == nil && sub != nil {
				variables["expiry_time"] = sub.ExpiresAt.Format("2006-01-02 15:04")
			}
		}
	}
	return s.notificationEmailService.Send(ctx, NotificationEmailSendInput{
		Event:          NotificationEmailEventSubscriptionPurchaseSuccess,
		RecipientEmail: o.UserEmail,
		RecipientName:  firstNonEmpty(o.UserName, o.UserEmail),
		UserID:         o.UserID,
		SourceType:     "payment_order",
		SourceID:       strconv.FormatInt(o.ID, 10),
		Variables:      variables,
	})
}

func (s *PaymentService) notifyPaymentCompletedBestEffort(ctx context.Context, o *dbent.PaymentOrder) {
	if s == nil || s.systemTicketSvc == nil || o == nil || o.UserID <= 0 {
		return
	}
	event := NewPaymentCompletedSystemTicketNotification(o.ID, o.OutTradeNo, o.OrderType, o.Amount, o.PayAmount, completedAtForNotification(o))
	s.systemTicketSvc.NotifyEventBestEffort(ctx, "service.payment", o.UserID, event)
}

func completedAtForNotification(o *dbent.PaymentOrder) time.Time {
	if o != nil && o.CompletedAt != nil && !o.CompletedAt.IsZero() {
		return *o.CompletedAt
	}
	return time.Now()
}

func (s *PaymentService) recalculateMembershipBestEffort(ctx context.Context, o *dbent.PaymentOrder, reason string) {
	if s == nil || s.membershipSvc == nil || o == nil || o.OrderType != payment.OrderTypeBalance || o.CompletedAt == nil {
		return
	}
	if err := s.membershipSvc.RecalculateVIPRecharge(ctx, o.UserID, o.ID, *o.CompletedAt); err != nil {
		s.writeAuditLog(ctx, o.ID, "MEMBERSHIP_RECALC_FAILED", "system", map[string]any{
			"reason": reason,
			"error":  err.Error(),
		})
		slog.Warn("membership recalculation failed", "orderID", o.ID, "userID", o.UserID, "reason", reason, "error", err)
	}
}

func membershipRecalculationPeriodTime(o *dbent.PaymentOrder) time.Time {
	if o == nil {
		return time.Time{}
	}
	if o.CompletedAt != nil && !o.CompletedAt.IsZero() {
		return *o.CompletedAt
	}
	if o.PaidAt != nil && !o.PaidAt.IsZero() {
		return *o.PaidAt
	}
	return o.CreatedAt
}

func (s *PaymentService) ExecuteSubscriptionFulfillment(ctx context.Context, oid int64) error {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.Status == OrderStatusCompleted {
		return nil
	}
	if psIsRefundStatus(o.Status) {
		return infraerrors.BadRequest("INVALID_STATUS", "refund-related order cannot fulfill")
	}
	if o.Status != OrderStatusPaid && o.Status != OrderStatusFailed {
		return infraerrors.BadRequest("INVALID_STATUS", "order cannot fulfill in status "+o.Status)
	}
	if o.SubscriptionGroupID == nil || o.SubscriptionDays == nil {
		return infraerrors.BadRequest("INVALID_STATUS", "missing subscription info")
	}
	c, err := s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(oid), paymentorder.StatusIn(OrderStatusPaid, OrderStatusFailed)).SetStatus(OrderStatusRecharging).Save(ctx)
	if err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	if c == 0 {
		return nil
	}
	if err := s.doSub(ctx, o); err != nil {
		s.markFailed(ctx, oid, balanceFulfillmentClaim{}, err)
		return err
	}
	return nil
}

func (s *PaymentService) doSub(ctx context.Context, o *dbent.PaymentOrder) error {
	gid := *o.SubscriptionGroupID
	days := *o.SubscriptionDays
	g, err := s.groupRepo.GetByID(ctx, gid)
	if err != nil || g.Status != payment.EntityStatusActive {
		return fmt.Errorf("group %d no longer exists or inactive", gid)
	}
	orderNote := fmt.Sprintf("payment order %d", o.ID)
	// Idempotency: check audit log or subscription notes to see if this order already assigned the subscription.
	// Prevents double-extension on retry after first-recharge bonus or markCompleted fails.
	assigned, err := s.subscriptionAlreadyAssignedForOrder(ctx, o, orderNote)
	if err != nil {
		return err
	}
	if assigned {
		slog.Info("subscription already assigned for order, skipping", "orderID", o.ID, "groupID", gid)
	} else {
		_, _, err = s.subscriptionSvc.AssignOrExtendSubscription(ctx, &AssignSubscriptionInput{UserID: o.UserID, GroupID: gid, ValidityDays: days, AssignedBy: 0, Notes: orderNote})
		if err != nil {
			return fmt.Errorf("assign subscription: %w", err)
		}
		if err := s.writeAuditLogStrict(ctx, o.ID, "SUBSCRIPTION_ASSIGNED", "system", map[string]any{
			"groupID":      gid,
			"validityDays": days,
		}); err != nil {
			return fmt.Errorf("record subscription assignment: %w", err)
		}
	}
	if err := s.applyFirstRechargeBonusForOrder(ctx, o); err != nil {
		return err
	}
	if err := s.applyAffiliateFirstRechargeRewardForOrder(ctx, o); err != nil {
		return err
	}
	if err := s.markCompleted(ctx, o, "SUBSCRIPTION_SUCCESS"); err != nil {
		return err
	}
	return nil
}

func (s *PaymentService) subscriptionAlreadyAssignedForOrder(ctx context.Context, o *dbent.PaymentOrder, orderNote string) (bool, error) {
	if s == nil || o == nil || o.SubscriptionGroupID == nil {
		return false, nil
	}
	if s.hasAuditLog(ctx, o.ID, "SUBSCRIPTION_ASSIGNED") {
		return true, nil
	}
	if s.subscriptionSvc == nil {
		return false, nil
	}
	sub, err := s.subscriptionSvc.GetActiveSubscription(ctx, o.UserID, *o.SubscriptionGroupID)
	if err != nil {
		if errors.Is(err, ErrSubscriptionNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("check subscription assignment: %w", err)
	}
	return sub != nil && subscriptionNotesContainOrder(sub.Notes, orderNote), nil
}

func subscriptionNotesContainOrder(notes string, orderNote string) bool {
	for _, line := range strings.Split(notes, "\n") {
		if strings.TrimSpace(line) == orderNote {
			return true
		}
	}
	return false
}

func (s *PaymentService) hasAuditLog(ctx context.Context, orderID int64, action string) bool {
	oid := strconv.FormatInt(orderID, 10)
	c, _ := s.entClient.PaymentAuditLog.Query().
		Where(paymentauditlog.OrderIDEQ(oid), paymentauditlog.ActionEQ(action)).
		Limit(1).Count(ctx)
	return c > 0
}

func (s *PaymentService) applyAffiliateFirstRechargeRewardForOrder(ctx context.Context, o *dbent.PaymentOrder) error {
	if s == nil || s.affiliateService == nil || s.userRepo == nil || o == nil || o.ID <= 0 || o.UserID <= 0 || o.Amount <= 0 {
		return nil
	}
	first, err := s.isFirstRechargeRewardOrder(ctx, o)
	if err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_FIRST_RECHARGE_REWARD_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("check affiliate first recharge reward order: %w", err)
	}
	if !first {
		return nil
	}

	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_FIRST_RECHARGE_REWARD_FAILED", "system", map[string]any{
			"error": fmt.Sprintf("begin affiliate first recharge reward tx: %v", err),
		})
		return fmt.Errorf("begin affiliate first recharge reward tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	txCtx := dbent.NewTxContext(ctx, tx)
	rewardAmount, inviterID, err := s.affiliateService.GrantInviteeFirstRechargeReward(txCtx, o.UserID, o.ID)
	if err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_FIRST_RECHARGE_REWARD_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("grant affiliate first recharge reward: %w", err)
	}
	if rewardAmount <= 0 {
		if err := tx.Commit(); err != nil {
			s.writeAuditLog(ctx, o.ID, "AFFILIATE_FIRST_RECHARGE_REWARD_FAILED", "system", map[string]any{
				"error": fmt.Sprintf("commit skipped affiliate first recharge reward tx: %v", err),
			})
			return fmt.Errorf("commit skipped affiliate first recharge reward tx: %w", err)
		}
		return nil
	}
	if err := grantWelfareBalance(txCtx, s.userRepo, o.UserID, rewardAmount); err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_FIRST_RECHARGE_REWARD_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("grant invitee first recharge reward: %w", err)
	}
	if err := s.writeAffiliateFirstRechargeRewardAudit(txCtx, o.ID, inviterID, o.UserID, rewardAmount); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_FIRST_RECHARGE_REWARD_FAILED", "system", map[string]any{
			"error": fmt.Sprintf("commit affiliate first recharge reward tx: %v", err),
		})
		return fmt.Errorf("commit affiliate first recharge reward tx: %w", err)
	}
	s.invalidateAffiliateFirstRechargeRewardCaches(ctx, o.UserID)
	s.notifyAffiliateInviterFirstRechargeRewardBestEffort(ctx, inviterID, o.UserID, rewardAmount)
	s.notifyAffiliateInviteeFirstRechargeRewardBestEffort(ctx, o.UserID, rewardAmount)
	return nil
}

func (s *PaymentService) isFirstRechargeRewardOrder(ctx context.Context, o *dbent.PaymentOrder) (bool, error) {
	if s == nil || s.entClient == nil || o == nil || o.ID <= 0 || o.UserID <= 0 || o.Amount <= 0 {
		return false, nil
	}
	if !isFirstRechargeBonusEligibleOrder(o) || !isFirstRechargeBonusEligibleOrderStatus(o.Status) {
		return false, nil
	}
	if o.Status == OrderStatusFailed && !paymentOrderHasPaymentEvidence(o) {
		return false, nil
	}
	count, err := s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.UserIDEQ(o.UserID),
			paymentorder.OrderTypeIn(firstRechargeBonusEligibleOrderTypes()...),
			paymentorder.AmountGT(0),
			paymentorder.IDLT(o.ID),
			firstRechargeBlockingOrderPredicate(),
		).
		Limit(1).
		Count(ctx)
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

func (s *PaymentService) writeAffiliateFirstRechargeRewardAudit(ctx context.Context, orderID, inviterID, inviteeUserID int64, amount float64) error {
	client := s.entClient
	if tx := dbent.TxFromContext(ctx); tx != nil {
		client = tx.Client()
	}
	if client == nil || orderID <= 0 {
		return nil
	}
	detail, _ := json.Marshal(map[string]any{
		"inviter_user_id": inviterID,
		"invitee_user_id": inviteeUserID,
		"reward_amount":   amount,
	})
	if _, err := client.PaymentAuditLog.Create().
		SetOrderID(strconv.FormatInt(orderID, 10)).
		SetAction("AFFILIATE_FIRST_RECHARGE_REWARD_APPLIED").
		SetDetail(string(detail)).
		SetOperator("system").
		Save(ctx); err != nil {
		return fmt.Errorf("write affiliate first recharge reward audit: %w", err)
	}
	return nil
}

func (s *PaymentService) invalidateAffiliateFirstRechargeRewardCaches(ctx context.Context, userID int64) {
	if s == nil || userID <= 0 {
		return
	}
	if s.affiliateService != nil {
		s.affiliateService.invalidateAffiliateCaches(ctx, userID)
	}
}

func (s *PaymentService) notifyAffiliateInviterFirstRechargeRewardBestEffort(ctx context.Context, inviterID int64, inviteeUserID int64, amount float64) {
	if s == nil || s.systemTicketSvc == nil || inviterID <= 0 || inviteeUserID <= 0 {
		return
	}
	event := NewAffiliateFirstRechargeRewardSystemTicketNotification(inviteeUserID, amount, false)
	s.systemTicketSvc.NotifyEventBestEffort(ctx, "service.payment", inviterID, event)
}

func (s *PaymentService) notifyAffiliateInviteeFirstRechargeRewardBestEffort(ctx context.Context, inviteeUserID int64, amount float64) {
	if s == nil || s.systemTicketSvc == nil || inviteeUserID <= 0 {
		return
	}
	event := NewAffiliateInviteeFirstRechargeRewardSystemTicketNotification(amount)
	s.systemTicketSvc.NotifyEventBestEffort(ctx, "service.payment", inviteeUserID, event)
}

func (s *PaymentService) applyAffiliateRebateForOrder(ctx context.Context, o *dbent.PaymentOrder) error {
	if o == nil || o.OrderType != payment.OrderTypeBalance || o.Amount <= 0 {
		return nil
	}
	if s.affiliateService == nil {
		return nil
	}

	// Package credit includes promotional points; only the original package
	// price earns a rebate. Use the order snapshot, not current package settings
	// or PayAmount (which can include a payment processing fee).
	baseAmount := o.Amount
	if packagePayAmount := floatSnapshotValue(o.ProviderSnapshot, "recharge_package_pay_amount"); isValidProviderAmount(packagePayAmount) {
		baseAmount = packagePayAmount
	}

	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
			"error": fmt.Sprintf("begin affiliate rebate tx: %v", err),
		})
		return fmt.Errorf("begin affiliate rebate tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	txCtx := dbent.NewTxContext(ctx, tx)
	claimed, err := s.tryClaimAffiliateRebateAudit(txCtx, tx.Client(), o.ID, baseAmount)
	if err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("claim affiliate rebate audit: %w", err)
	}
	if !claimed {
		return nil
	}

	sourceOrderID := o.ID
	rebateAmount, err := s.affiliateService.AccrueInviteRebateForOrder(txCtx, o.UserID, baseAmount, &sourceOrderID)
	if err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("accrue affiliate rebate: %w", err)
	}

	if rebateAmount <= 0 {
		if err := s.updateClaimedAffiliateRebateAudit(txCtx, tx.Client(), o.ID, "AFFILIATE_REBATE_SKIPPED", map[string]any{
			"baseAmount": baseAmount,
			"reason":     "no inviter bound or rebate amount <= 0",
		}); err != nil {
			s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
				"error": err.Error(),
			})
			return fmt.Errorf("update affiliate rebate skipped audit: %w", err)
		}
		if err := tx.Commit(); err != nil {
			s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
				"error": fmt.Sprintf("commit affiliate rebate tx: %v", err),
			})
			return fmt.Errorf("commit affiliate rebate tx: %w", err)
		}
		return nil
	}

	if err := s.updateClaimedAffiliateRebateAudit(txCtx, tx.Client(), o.ID, "AFFILIATE_REBATE_APPLIED", map[string]any{
		"baseAmount":   baseAmount,
		"rebateAmount": rebateAmount,
	}); err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
			"error": err.Error(),
		})
		return fmt.Errorf("update affiliate rebate applied audit: %w", err)
	}

	if err := tx.Commit(); err != nil {
		s.writeAuditLog(ctx, o.ID, "AFFILIATE_REBATE_FAILED", "system", map[string]any{
			"error": fmt.Sprintf("commit affiliate rebate tx: %v", err),
		})
		return fmt.Errorf("commit affiliate rebate tx: %w", err)
	}
	return nil
}

func (s *PaymentService) tryClaimAffiliateRebateAudit(ctx context.Context, client *dbent.Client, orderID int64, baseAmount float64) (bool, error) {
	if client == nil {
		return false, errors.New("nil payment client")
	}
	oid := strconv.FormatInt(orderID, 10)
	detail, _ := json.Marshal(map[string]any{
		"baseAmount": baseAmount,
		"status":     "reserved",
	})
	rows, err := client.QueryContext(ctx, `
INSERT INTO payment_audit_logs (order_id, action, detail, operator, created_at)
SELECT $1::text, 'AFFILIATE_REBATE_APPLIED', $2::text, 'system', NOW()
WHERE NOT EXISTS (
	SELECT 1
	FROM payment_audit_logs
	WHERE order_id = $1::text
	  AND action IN ('AFFILIATE_REBATE_APPLIED', 'AFFILIATE_REBATE_SKIPPED')
)
ON CONFLICT (order_id, action) DO NOTHING
RETURNING id`, oid, string(detail))
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, err
		}
		return false, nil
	}
	var claimID int64
	if err := rows.Scan(&claimID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *PaymentService) updateClaimedAffiliateRebateAudit(ctx context.Context, client *dbent.Client, orderID int64, action string, detail map[string]any) error {
	if client == nil {
		return errors.New("nil payment client")
	}
	oid := strconv.FormatInt(orderID, 10)
	detailJSON, _ := json.Marshal(detail)
	updated, err := client.PaymentAuditLog.Update().
		Where(
			paymentauditlog.OrderIDEQ(oid),
			paymentauditlog.ActionEQ("AFFILIATE_REBATE_APPLIED"),
		).
		SetAction(action).
		SetDetail(string(detailJSON)).
		SetOperator("system").
		Save(ctx)
	if err != nil {
		return err
	}
	if updated == 0 {
		return errors.New("affiliate rebate claim log not found")
	}
	return nil
}

func (s *PaymentService) markFailed(ctx context.Context, oid int64, claim balanceFulfillmentClaim, cause error) {
	now := time.Now()
	r := psErrMsg(cause)
	// Only the exact claim version may be failed. In particular, an old BEpusdt
	// worker must not overwrite a newer retry's RECHARGING state.
	updateCtx := ctx
	cancel := func() {}
	if claim.bePusdt {
		updateCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	}
	defer cancel()
	query := s.entClient.PaymentOrder.Update().
		Where(paymentorder.IDEQ(oid), paymentorder.StatusEQ(OrderStatusRecharging))
	if claim.bePusdt {
		query.Where(paymentorder.UpdatedAtEQ(claim.updatedAt), paymentorder.PaidAtNotNil(), paymentorder.CompletedAtIsNil())
	}
	c, e := query.SetStatus(OrderStatusFailed).SetFailedAt(now).SetFailedReason(r).SetUpdatedAt(now.UTC().Truncate(time.Microsecond)).Save(updateCtx)
	if e != nil {
		slog.Error("mark FAILED", "orderID", oid, "error", e)
	}
	if c > 0 {
		s.writeAuditLog(updateCtx, oid, "FULFILLMENT_FAILED", "system", map[string]any{"reason": r})
	}
}

func (s *PaymentService) RetryFulfillment(ctx context.Context, oid int64) error {
	o, err := s.entClient.PaymentOrder.Get(ctx, oid)
	if err != nil {
		return infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.PaidAt == nil {
		return infraerrors.BadRequest("INVALID_STATUS", "order is not paid")
	}
	if isBEpusdtOrder(o) {
		if o.OrderType != payment.OrderTypeBalance || o.PaymentType != payment.TypeUSDT ||
			psStringValue(o.ProviderKey) != payment.TypeBEpusdt || o.ProviderSnapshot["provider_key"] != payment.TypeBEpusdt ||
			o.CompletedAt != nil || (o.Status != OrderStatusPaid && o.Status != OrderStatusFailed && o.Status != OrderStatusRecharging) {
			return infraerrors.BadRequest("INVALID_STATUS", "BEpusdt order is not eligible for fulfillment retry")
		}
		if o.Status == OrderStatusRecharging && o.UpdatedAt.After(time.Now().Add(-bepusdtStaleFulfillmentAge)) {
			return infraerrors.Conflict("CONFLICT", "order is being processed")
		}
		s.writeAuditLog(ctx, oid, "RECHARGE_RETRY", "admin", map[string]any{"detail": "admin manual retry"})
		return s.ExecuteBalanceFulfillment(ctx, oid)
	}
	if psIsRefundStatus(o.Status) {
		return infraerrors.BadRequest("INVALID_STATUS", "refund-related order cannot retry")
	}
	if o.Status == OrderStatusRecharging {
		return infraerrors.Conflict("CONFLICT", "order is being processed")
	}
	if o.Status == OrderStatusCompleted {
		return infraerrors.BadRequest("INVALID_STATUS", "order already completed")
	}
	if o.Status != OrderStatusFailed && o.Status != OrderStatusPaid {
		return infraerrors.BadRequest("INVALID_STATUS", "only paid and failed orders can retry")
	}
	_, err = s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(oid), paymentorder.StatusIn(OrderStatusFailed, OrderStatusPaid)).SetStatus(OrderStatusPaid).ClearFailedAt().ClearFailedReason().Save(ctx)
	if err != nil {
		return fmt.Errorf("reset for retry: %w", err)
	}
	s.writeAuditLog(ctx, oid, "RECHARGE_RETRY", "admin", map[string]any{"detail": "admin manual retry"})
	return s.executeFulfillment(ctx, oid)
}
