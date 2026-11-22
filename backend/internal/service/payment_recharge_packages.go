package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/ent/predicate"
	"github.com/Wei-Shaw/sub2api/ent/redeemcode"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/shopspring/decimal"
)

const (
	monthlyRechargeBonusAudit   = "MONTHLY_RECHARGE_BONUS_GRANTED"
	rechargePackageBonusVersion = 1
)

type rechargePackageOrderDecision struct {
	Package     RechargePackage
	Period      string
	BonusAmount float64
	BaseCredit  float64
}

// Missing terms mean a legacy tier: only the historical first-purchase
// difference is carried forward. An explicit zero switches to the new terms.
func (p RechargePackage) bonusTerms() (fixed, percent float64) {
	if p.FixedBonusAmount != nil {
		fixed = *p.FixedBonusAmount
	}
	if p.FirstBonusPercent != nil {
		percent = *p.FirstBonusPercent
	}
	if p.FixedBonusAmount == nil && p.FirstBonusPercent == nil && p.PayAmount > 0 {
		percent = normalizePaymentPackageAmount(p.CreditedAmount-p.PayAmount) / p.PayAmount * 100
	}
	return
}

func (p RechargePackage) firstBonusAmount() float64 {
	_, percent := p.bonusTerms()
	amount, _ := rechargePackageFirstBonus(p.PayAmount, percent).Float64()
	return amount
}

func rechargePackageFirstBonus(pay, percent float64) decimal.Decimal {
	return decimal.NewFromFloat(pay).Mul(decimal.NewFromFloat(percent)).Shift(-2).Round(2)
}

func (p RechargePackage) credit(first bool) float64 {
	fixed, _ := p.bonusTerms()
	amount := normalizePaymentPackageAmount(p.PayAmount + fixed)
	if first {
		amount = normalizePaymentPackageAmount(amount + p.firstBonusAmount())
	}
	return amount
}

func (s *PaymentService) resolveRechargePackageForOrder(ctx context.Context, req CreateOrderRequest, cfg *PaymentConfig) (*RechargePackage, bool, error) {
	if req.OrderType != payment.OrderTypeBalance {
		return nil, false, nil
	}
	packageID := strings.TrimSpace(req.RechargePackageID)
	if packageID == "" {
		return nil, false, infraerrors.BadRequest("RECHARGE_PACKAGE_REQUIRED", "balance recharge requires a recharge package")
	}
	pkg, ok := findEnabledRechargePackage(cfg.RechargePackages, packageID)
	if !ok {
		return nil, false, infraerrors.BadRequest("RECHARGE_PACKAGE_NOT_AVAILABLE", "recharge package is not available").
			WithMetadata(map[string]string{"package_id": packageID})
	}
	if (cfg.MinAmount > 0 && pkg.PayAmount < cfg.MinAmount) || (cfg.MaxAmount > 0 && pkg.PayAmount > cfg.MaxAmount) {
		return nil, false, infraerrors.BadRequest("INVALID_AMOUNT", "amount out of range").
			WithMetadata(map[string]string{"min": fmt.Sprintf("%.2f", cfg.MinAmount), "max": fmt.Sprintf("%.2f", cfg.MaxAmount)})
	}
	claimed, _, err := s.MonthlyRechargeBonusClaimStatus(ctx, req.UserID)
	return pkg, !claimed, err
}

func findEnabledRechargePackage(packages []RechargePackage, id string) (*RechargePackage, bool) {
	id = strings.TrimSpace(id)
	for _, pkg := range packages {
		if pkg.Enabled && pkg.ID == id {
			cp := pkg
			return &cp, true
		}
	}
	return nil, false
}

func (s *PaymentService) MonthlyRechargeBonusClaimStatus(ctx context.Context, userID int64) (bool, *time.Time, error) {
	if s == nil || s.entClient == nil || userID <= 0 {
		return false, nil, nil
	}
	return rechargePackageClaimStatus(ctx, s.entClient, userID, 0)
}

func rechargePackageClaimStatus(ctx context.Context, client *dbent.Client, userID, excludeOrderID int64) (bool, *time.Time, error) {
	markers := client.RedeemCode.Query().Where(firstRechargePackageBonusPredicate(userID))
	if excludeOrderID > 0 {
		markers.Where(redeemcode.Or(redeemcode.NotesIsNil(), redeemcode.NotesNEQ(rechargePackageMarkerNotes(excludeOrderID))))
	}
	reward, err := markers.Order(redeemcode.ByUsedAt(), redeemcode.ByCreatedAt()).First(ctx)
	if err == nil {
		return true, reward.UsedAt, nil
	}
	if !dbent.IsNotFound(err) {
		return false, nil, err
	}

	orders := client.PaymentOrder.Query().Where(paymentorder.UserIDEQ(userID), paymentorder.IDNEQ(excludeOrderID), paymentorder.OrderTypeEQ(payment.OrderTypeBalance))
	completed, err := orders.Clone().Where(paymentorder.Or(
		paymentorder.CompletedAtNotNil(),
		paymentorder.StatusIn(OrderStatusCompleted, OrderStatusRefundRequested, OrderStatusRefunding,
			OrderStatusRefundPending, OrderStatusPartiallyRefunded, OrderStatusRefunded, OrderStatusRefundFailed),
	)).Order(paymentorder.ByCompletedAt(), paymentorder.ByCreatedAt()).First(ctx)
	if err == nil {
		return true, completed.CompletedAt, nil
	}
	if !dbent.IsNotFound(err) {
		return false, nil, err
	}

	// Fulfillment can commit before the order is marked COMPLETED. A used
	// success code tied to a balance order is independent proof of that credit.
	codes, err := orders.Where(paymentorder.StatusIn(OrderStatusFailed, OrderStatusRecharging), paymentorder.RechargeCodeNEQ("")).Select(paymentorder.FieldRechargeCode).Strings(ctx)
	if err != nil || len(codes) == 0 {
		return false, nil, err
	}
	credited, err := client.RedeemCode.Query().Where(redeemcode.CodeIn(codes...), redeemcode.TypeEQ(RedeemTypeBalance),
		redeemcode.StatusEQ(StatusUsed), redeemcode.UsedByEQ(userID)).Order(redeemcode.ByUsedAt()).First(ctx)
	if dbent.IsNotFound(err) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return true, credited.UsedAt, nil
}

func (s *PaymentService) RechargePackageCheckoutViews(ctx context.Context, userID int64, packages []RechargePackage) ([]RechargePackageCheckoutView, bool, string, error) {
	claimed, claimedAt, err := s.MonthlyRechargeBonusClaimStatus(ctx, userID)
	if err != nil {
		return nil, false, "", err
	}
	claimedAtStr := ""
	if claimedAt != nil {
		claimedAtStr = claimedAt.UTC().Format(time.RFC3339)
	}
	views := make([]RechargePackageCheckoutView, 0, len(packages))
	for _, pkg := range packages {
		if !pkg.Enabled {
			continue
		}
		fixed, percent := pkg.bonusTerms()
		first := pkg.firstBonusAmount()
		effectiveFirst := first
		if claimed {
			effectiveFirst = 0
		}
		views = append(views, RechargePackageCheckoutView{
			ID: pkg.ID, Label: pkg.Label, PayAmount: pkg.PayAmount, CreditedAmount: pkg.credit(true),
			BonusAmount: normalizePaymentPackageAmount(fixed + first), EffectiveCreditedAmount: pkg.credit(!claimed),
			EffectiveBonusAmount: normalizePaymentPackageAmount(fixed + effectiveFirst), SortOrder: pkg.SortOrder,
			FixedBonusAmount: fixed, FirstBonusPercent: percent, FirstBonusAmount: first, EffectiveFirstBonusAmount: effectiveFirst,
		})
	}
	return views, claimed, claimedAtStr, nil
}

// creditBalanceOrder serializes all balance orders for one user, including
// legacy orders without a package. The order amount, redemption evidence,
// first-purchase marker and balance commit together before downstream rewards.
func (s *PaymentService) creditBalanceOrder(ctx context.Context, o *dbent.PaymentOrder) (*dbent.PaymentOrder, error) {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin balance fulfillment: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	// A write before any read acquires the row lock in PostgreSQL and also
	// avoids a read-to-write lock upgrade in SQLite.
	locked, err := client.User.Update().Where(user.IDEQ(o.UserID)).AddBalance(0).Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("lock balance user: %w", err)
	}
	if locked != 1 {
		return nil, ErrUserNotFound
	}
	o, err = client.PaymentOrder.Get(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(o.RechargeCode) == "" {
		return nil, fmt.Errorf("missing payment redeem code for order %d", o.ID)
	}

	existing, err := client.RedeemCode.Query().Where(redeemcode.CodeEQ(o.RechargeCode)).Only(ctx)
	if err != nil && !dbent.IsNotFound(err) {
		return nil, err
	}
	if existing != nil {
		if err := validatePaymentRedeemCode(o, &RedeemCode{Code: existing.Code, Type: existing.Type, Value: existing.Value, Status: existing.Status, UsedBy: existing.UsedBy}); err != nil {
			return nil, err
		}
		if existing.Status == StatusUsed {
			return o.Unwrap(), nil
		}
		if existing.ExpiresAt != nil && !existing.ExpiresAt.After(s.nowTime()) {
			return nil, ErrRedeemCodeExpired
		}
	}
	if o.Status != OrderStatusRecharging {
		return nil, fmt.Errorf("order %d cannot credit balance from %s", o.ID, o.Status)
	}

	decision := monthlyRechargeDecisionFromOrder(o)
	if decision.Package.ID != "" {
		claimed, _, err := rechargePackageClaimStatus(ctx, client, o.UserID, o.ID)
		if err != nil {
			return nil, err
		}
		amount := decision.BaseCredit
		if !claimed {
			amount = normalizePaymentPackageAmount(amount + decision.BonusAmount)
		}
		if amount != o.Amount {
			o, err = client.PaymentOrder.UpdateOneID(o.ID).SetAmount(amount).Save(ctx)
			if err != nil {
				return nil, err
			}
		}
		if err := s.recordRechargePackageDecision(ctx, client, o, decision, !claimed); err != nil {
			return nil, err
		}
	}

	now := s.nowTime().UTC()
	if existing == nil {
		_, err = client.RedeemCode.Create().SetCode(o.RechargeCode).SetType(RedeemTypeBalance).
			SetValue(o.Amount).SetStatus(StatusUsed).SetUsedBy(o.UserID).SetUsedAt(now).Save(ctx)
	} else {
		_, err = client.RedeemCode.UpdateOneID(existing.ID).Where(redeemcode.StatusEQ(StatusUnused)).
			SetValue(o.Amount).SetStatus(StatusUsed).SetUsedBy(o.UserID).SetUsedAt(now).Save(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("record payment redeem code: %w", err)
	}
	if err := s.userRepo.UpdateBalance(dbent.NewTxContext(ctx, tx), o.UserID, o.Amount); err != nil {
		return nil, fmt.Errorf("credit payment balance: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit balance fulfillment: %w", err)
	}
	return o.Unwrap(), nil
}

func rechargePackageMarkerNotes(orderID int64) string {
	return fmt.Sprintf("monthly recharge bonus order %d", orderID)
}

func (s *PaymentService) recordRechargePackageDecision(ctx context.Context, client *dbent.Client, o *dbent.PaymentOrder, d rechargePackageOrderDecision, first bool) error {
	var action string
	var bonus float64
	var code string
	if first {
		// A legacy interrupted fulfillment may already have its own marker/audit.
		own, err := client.RedeemCode.Query().Where(firstRechargePackageBonusPredicate(o.UserID),
			redeemcode.NotesEQ(rechargePackageMarkerNotes(o.ID))).Exist(ctx)
		if err != nil || own {
			return err
		}
		code = firstRechargePackageBonusRedeemCode(o.UserID)
		bonus = d.BonusAmount
		_, err = client.RedeemCode.Create().SetCode(code).SetType(RedeemTypeMonthlyRecharge).
			SetValue(bonus).SetStatus(StatusUsed).SetUsedBy(o.UserID).SetUsedAt(s.nowTime().UTC()).
			SetNotes(rechargePackageMarkerNotes(o.ID)).Save(ctx)
		if err != nil {
			return err
		}
		action = monthlyRechargeBonusAudit
	} else {
		action = "MONTHLY_RECHARGE_BONUS_SKIPPED"
	}
	detail, err := json.Marshal(map[string]any{
		"package_id": d.Package.ID, "pay_amount": d.Package.PayAmount, "credited_amount": o.Amount,
		"bonus_amount": bonus, "period": d.Period, "redeemCode": code,
	})
	if err != nil {
		return err
	}
	_, err = client.PaymentAuditLog.Create().SetOrderID(strconv.FormatInt(o.ID, 10)).SetAction(action).
		SetDetail(string(detail)).SetOperator("system").Save(ctx)
	return err
}

func monthlyRechargeDecisionFromOrder(o *dbent.PaymentOrder) rechargePackageOrderDecision {
	if o == nil {
		return rechargePackageOrderDecision{}
	}
	snapshot := o.ProviderSnapshot
	packageID := stringSnapshotValue(snapshot, "recharge_package_id")
	if packageID == "" {
		return rechargePackageOrderDecision{}
	}
	payAmount := normalizePaymentPackageAmount(floatSnapshotValue(snapshot, "recharge_package_pay_amount"))
	if payAmount <= 0 {
		// Old inconsistent snapshots must not treat the fee-inclusive charge as credit.
		payAmount = normalizePaymentPackageAmount(o.Amount)
	}
	creditedAmount := normalizePaymentPackageAmount(floatSnapshotValue(snapshot, "recharge_package_credited_amount"))
	if creditedAmount <= 0 {
		creditedAmount = normalizePaymentPackageAmount(o.Amount)
	}
	period := stringSnapshotValue(snapshot, "monthly_recharge_bonus_period")
	if period == "" {
		period = monthlyRechargeBonusPeriod(timezone.Now())
	}
	pkg := RechargePackage{ID: packageID, PayAmount: payAmount, CreditedAmount: creditedAmount}
	if floatSnapshotValue(snapshot, "recharge_package_bonus_version") == rechargePackageBonusVersion {
		fixed := floatSnapshotValue(snapshot, "recharge_package_fixed_bonus_amount")
		percent := floatSnapshotValue(snapshot, "recharge_package_first_bonus_percent")
		pkg.FixedBonusAmount, pkg.FirstBonusPercent = &fixed, &percent
	}
	return rechargePackageOrderDecision{Package: pkg, Period: period, BonusAmount: pkg.firstBonusAmount(), BaseCredit: pkg.credit(false)}
}

func monthlyRechargeBonusPeriod(now time.Time) string {
	return timezone.StartOfMonth(now).Format("200601")
}

func (s *PaymentService) nowTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func monthlyRechargeBonusRedeemCode(userID int64, period string) string {
	return "MRB" + strings.ReplaceAll(period, "-", "") + "U" + strings.ToUpper(strconv.FormatInt(userID, 36))
}

func firstRechargePackageBonusRedeemCode(userID int64) string {
	return "FRPB" + strings.ToUpper(strconv.FormatInt(userID, 36))
}

func firstRechargePackageBonusPredicate(userID int64) predicate.RedeemCode {
	return redeemcode.And(redeemcode.TypeEQ(RedeemTypeMonthlyRecharge), redeemcode.StatusEQ(StatusUsed), redeemcode.UsedByEQ(userID))
}

func stringSnapshotValue(snapshot map[string]any, key string) string {
	if value, ok := snapshot[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func floatSnapshotValue(snapshot map[string]any, key string) float64 {
	switch value := snapshot[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		v, _ := value.Float64()
		return v
	default:
		return 0
	}
}
