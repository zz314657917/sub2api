package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	bepusdtVerificationSnapshotKey = "bepusdt_verification"
	bepusdtSettlementTimeout       = 45 * time.Second
	// Exceeds the entire verified callback's deadline, including the failure
	// write; do not take over an active fulfillment claim on a quick retry.
	bepusdtStaleFulfillmentAge = 2 * time.Minute
)

// The encrypted snapshot belongs to one order/instance. Do not include the
// snapshot in public order DTOs. It must outlive instance rotation or deletion.
type bepusdtVerificationSnapshot struct {
	OutTradeNo string `json:"order"`
	InstanceID string `json:"instance"`
	Token      string `json:"token"`
}

func isBEpusdtOrder(o *dbent.PaymentOrder) bool {
	return o != nil && (o.PaymentType == payment.TypeUSDT || psStringValue(o.ProviderKey) == payment.TypeBEpusdt ||
		o.ProviderSnapshot["provider_key"] == payment.TypeBEpusdt || o.ProviderSnapshot[bepusdtVerificationSnapshotKey] != nil)
}

func bepusdtEncryptionKeyError() error {
	return infraerrors.BadRequest("BEPUSDT_ENCRYPTION_KEY_REQUIRED", "BEpusdt requires a stable TOTP_ENCRYPTION_KEY")
}

func (s *PaymentService) pinBEpusdtVerifier(snapshot map[string]any, sel *payment.InstanceSelection, outTradeNo string) error {
	key := psResumeLegacyVerificationKey(s.configService)
	if len(key) != payment.AES256KeySize {
		return bepusdtEncryptionKeyError()
	}
	if _, err := provider.NewBEpusdt(sel.InstanceID, sel.Config); err != nil {
		return err
	}
	secret, err := json.Marshal(bepusdtVerificationSnapshot{outTradeNo, sel.InstanceID, sel.Config[provider.BEpusdtTokenKey]})
	if err != nil {
		return err
	}
	encrypted, err := payment.Encrypt(string(secret), key)
	if err != nil {
		return err
	}
	snapshot[bepusdtVerificationSnapshotKey] = encrypted
	return nil
}

var ErrBEpusdtInvalidNotification = errors.New("invalid BEpusdt notification")

// HandleBEpusdtWebhook is the only inbound settlement path for USDT. Resolve
// the exact merchant order and verify with its original encrypted credential.
func (s *PaymentService) HandleBEpusdtWebhook(ctx context.Context, raw string) error {
	outTradeNo, err := provider.BEpusdtNotificationOrderID(raw)
	if err != nil {
		return ErrBEpusdtInvalidNotification
	}
	o, err := s.entClient.PaymentOrder.Query().Where(paymentorder.OutTradeNoEQ(outTradeNo)).Only(ctx)
	if err != nil {
		return fmt.Errorf("BEpusdt order lookup: %w", err)
	}
	instanceID := psStringValue(o.ProviderInstanceID)
	instanceNum, err := strconv.ParseInt(instanceID, 10, 64)
	if o.OrderType != payment.OrderTypeBalance || o.PaymentType != payment.TypeUSDT || psStringValue(o.ProviderKey) != payment.TypeBEpusdt || o.ProviderSnapshot["provider_key"] != payment.TypeBEpusdt ||
		instanceNum <= 0 || err != nil || strconv.FormatInt(instanceNum, 10) != instanceID || o.ProviderSnapshot["provider_instance_id"] != instanceID || o.OutTradeNo != outTradeNo {
		return ErrBEpusdtInvalidNotification
	}
	secret, _ := o.ProviderSnapshot[bepusdtVerificationSnapshotKey].(string)
	plaintext, err := payment.Decrypt(secret, psResumeLegacyVerificationKey(s.configService))
	if err != nil {
		return errors.New("BEpusdt verification snapshot unavailable")
	}
	var pinned bepusdtVerificationSnapshot
	if err := json.Unmarshal([]byte(plaintext), &pinned); err != nil || pinned.OutTradeNo != outTradeNo || pinned.InstanceID != instanceID || pinned.Token == "" {
		return errors.New("BEpusdt verification snapshot mismatch")
	}
	n, err := provider.VerifyBEpusdtNotification(raw, pinned.Token)
	if err != nil || n.OrderID != o.OutTradeNo {
		return ErrBEpusdtInvalidNotification
	}
	if n.Status != payment.NotificationStatusSuccess {
		// Some non-payment events arrive before the create response is stored.
		if o.PaymentTradeNo != "" && n.TradeNo != o.PaymentTradeNo {
			return ErrBEpusdtInvalidNotification
		}
		return nil
	}
	if o.PaymentTradeNo == "" {
		return errors.New("BEpusdt order trade binding is not persisted")
	}
	if n.TradeNo != o.PaymentTradeNo || !provider.BEpusdtEqualInvoice(n.Metadata[provider.BEpusdtInvoiceMetadata], strconv.FormatFloat(o.PayAmount, 'f', -1, 64)) {
		return ErrBEpusdtInvalidNotification
	}
	// A fully settled payment replay is acknowledged only after re-verifying
	// the original signed notice and its immutable order/trade/invoice bindings.
	if o.PaidAt != nil && o.CompletedAt != nil && (o.Status == OrderStatusCompleted || psIsRefundStatus(o.Status)) {
		return nil
	}
	// The gateway only waits five seconds; a peer disconnect must not interrupt
	// a durable fulfillment transition once the notification has been verified.
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bepusdtSettlementTimeout)
	defer cancel()
	return s.settleBEpusdtPayment(settleCtx, o)
}

// validatePersistedBEpusdtPayment accepts only a persisted, verified payment fact.
// It never consults gateway/public order state and never creates PaidAt or adopts a trade number.
func (s *PaymentService) validatePersistedBEpusdtPayment(o *dbent.PaymentOrder) error {
	if o == nil || o.OrderType != payment.OrderTypeBalance || o.PaymentType != payment.TypeUSDT ||
		psStringValue(o.ProviderKey) != payment.TypeBEpusdt || o.ProviderSnapshot["provider_key"] != payment.TypeBEpusdt ||
		o.Status != OrderStatusPaid && o.Status != OrderStatusFailed && o.Status != OrderStatusRecharging ||
		o.PaidAt == nil || o.PaidAt.IsZero() || o.CompletedAt != nil || psIsRefundStatus(o.Status) {
		return errors.New("BEpusdt recovery eligibility mismatch")
	}
	instanceID := psStringValue(o.ProviderInstanceID)
	instanceNum, err := strconv.ParseInt(instanceID, 10, 64)
	if err != nil || instanceNum <= 0 || strconv.FormatInt(instanceNum, 10) != instanceID ||
		o.ProviderSnapshot["provider_instance_id"] != instanceID || !validOrderLookupOutTradeNo(o.OutTradeNo) ||
		!provider.ValidBEpusdtTradeID(o.PaymentTradeNo) || o.PayAmount <= 0 || math.IsNaN(o.PayAmount) || math.IsInf(o.PayAmount, 0) {
		return errors.New("BEpusdt recovery binding mismatch")
	}
	key := psResumeLegacyVerificationKey(s.configService)
	secret, _ := o.ProviderSnapshot[bepusdtVerificationSnapshotKey].(string)
	plaintext, err := payment.Decrypt(secret, key)
	if err != nil {
		return errors.New("BEpusdt recovery verifier unavailable")
	}
	var pinned bepusdtVerificationSnapshot
	if err := json.Unmarshal([]byte(plaintext), &pinned); err != nil || pinned.OutTradeNo != o.OutTradeNo || pinned.InstanceID != instanceID || !provider.ValidBEpusdtToken(pinned.Token) {
		return errors.New("BEpusdt recovery verifier mismatch")
	}
	// Validate a positive, exact CNY amount (at most cents), not a float-rounded
	// approximation that could differ from the signed invoice.
	invoice := strconv.FormatFloat(o.PayAmount, 'f', -1, 64)
	if !provider.BEpusdtEqualInvoice(invoice, invoice) {
		return errors.New("BEpusdt recovery invoice invalid")
	}
	return nil
}

func (s *PaymentService) recoverPersistedBEpusdtFulfillment(ctx context.Context, o *dbent.PaymentOrder) error {
	if err := s.validatePersistedBEpusdtPayment(o); err != nil {
		return err
	}
	// The shared fulfillment claim performs the stale-RECHARGING CAS directly;
	// never release the claim to PAID in a separate transition.
	return s.ExecuteBalanceFulfillment(ctx, o.ID)
}

func (s *PaymentService) settleBEpusdtPayment(ctx context.Context, o *dbent.PaymentOrder) error {
	now := time.Now()
	// This transition never changes the invoice or adopts a trade number. A
	// signed, exactly-bound payment wins over local cancel/expiry, at any age.
	count, err := s.entClient.PaymentOrder.Update().Where(
		paymentorder.IDEQ(o.ID), paymentorder.PaymentTradeNoEQ(o.PaymentTradeNo),
		paymentorder.StatusIn(OrderStatusPending, OrderStatusExpired, OrderStatusCancelled),
	).SetStatus(OrderStatusPaid).SetPaidAt(now).ClearFailedAt().ClearFailedReason().Save(ctx)
	if err != nil {
		return fmt.Errorf("persist BEpusdt payment: %w", err)
	}
	if count > 0 {
		s.writeAuditLog(ctx, o.ID, "ORDER_PAID", payment.TypeBEpusdt, map[string]any{"tradeNo": o.PaymentTradeNo, "paidAmount": o.PayAmount})
	}
	current, err := s.entClient.PaymentOrder.Get(ctx, o.ID)
	if err != nil {
		return fmt.Errorf("load BEpusdt settlement: %w", err)
	}
	if current.PaidAt != nil && (current.Status == OrderStatusPaid || current.Status == OrderStatusFailed || current.Status == OrderStatusRecharging) {
		if err := s.ExecuteBalanceFulfillment(ctx, o.ID); err != nil {
			return err
		}
		// A concurrent CAS loser can return nil before the winner fulfills.
		current, err = s.entClient.PaymentOrder.Get(ctx, o.ID)
		if err != nil {
			return fmt.Errorf("check BEpusdt fulfillment: %w", err)
		}
	}
	if current.PaidAt != nil && current.CompletedAt != nil && (current.Status == OrderStatusCompleted || psIsRefundStatus(current.Status)) {
		return nil
	}
	return errors.New("BEpusdt payment not yet fulfilled")
}
