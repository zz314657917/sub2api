package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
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

func (p RechargePackage) bonus(first bool) float64 {
	if first {
		if gift := p.firstBonusAmount(); gift > 0 {
			return gift
		}
	}
	fixed, _ := p.bonusTerms()
	return fixed
}

func (p RechargePackage) credit(first bool) float64 {
	return normalizePaymentPackageAmount(p.PayAmount + p.bonus(first))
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
	claims, err := rechargePackageClaims(ctx, s.entClient, req.UserID, 0)
	_, claimed := claims[firstRechargePackageBonusRedeemCode(req.UserID, pkg.PayAmount)]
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

// Index all tiers together so checkout, order creation and locked fulfillment
// apply the same history without issuing a query for every displayed package.
func rechargePackageClaims(ctx context.Context, client *dbent.Client, userID, excludeOrderID int64) (map[string]*time.Time, error) {
	if client == nil || userID <= 0 {
		return nil, nil
	}
	markers, err := client.RedeemCode.Query().Where(firstRechargePackageBonusPredicate(userID)).
		Select(redeemcode.FieldCode, redeemcode.FieldNotes, redeemcode.FieldUsedAt).All(ctx)
	if err != nil {
		return nil, err
	}
	claims := make(map[string]*time.Time)
	var legacyOrders []int64
	for _, marker := range markers {
		if marker.Notes != nil && *marker.Notes == rechargePackageMarkerNotes(excludeOrderID) {
			continue
		}
		if strings.HasPrefix(marker.Code, rechargePackageCodePrefix(userID)) {
			claims[marker.Code] = marker.UsedAt
		} else if marker.Notes != nil {
			// Pre-tier codes have no price. Only their linked order can identify it.
			var id int64
			if _, err := fmt.Sscanf(*marker.Notes, "monthly recharge bonus order %d", &id); err == nil && id > 0 {
				legacyOrders = append(legacyOrders, id)
			}
		}
	}

	// A used balance code proves credit even if finalizing the order failed.
	credited := paymentorder.And(paymentorder.StatusIn(OrderStatusFailed, OrderStatusRecharging),
		paymentorder.RechargeCodeNEQ(""), func(q *sql.Selector) {
			r := sql.Table(redeemcode.Table)
			used := sql.Select(r.C(redeemcode.FieldCode)).From(r).Where(sql.And(
				sql.EQ(r.C(redeemcode.FieldType), RedeemTypeBalance), sql.EQ(r.C(redeemcode.FieldStatus), StatusUsed),
				sql.EQ(r.C(redeemcode.FieldUsedBy), userID)))
			q.Where(sql.In(q.C(paymentorder.FieldRechargeCode), used))
		})
	orders, err := client.PaymentOrder.Query().Where(paymentorder.UserIDEQ(userID), paymentorder.IDNEQ(excludeOrderID),
		paymentorder.OrderTypeEQ(payment.OrderTypeBalance), paymentorder.Or(
			paymentorder.CompletedAtNotNil(), paymentorder.IDIn(legacyOrders...), credited,
			paymentorder.StatusIn(OrderStatusCompleted, OrderStatusRefundRequested, OrderStatusRefunding,
				OrderStatusRefundPending, OrderStatusPartiallyRefunded, OrderStatusRefunded, OrderStatusRefundFailed),
		)).Select(paymentorder.FieldProviderSnapshot, paymentorder.FieldAmount, paymentorder.FieldCompletedAt,
		paymentorder.FieldPayAmount, paymentorder.FieldFeeRate).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range orders {
		code := firstRechargePackageBonusRedeemCode(userID, rechargeOrderTierAmount(o))
		if prev, ok := claims[code]; !ok || prev == nil || (o.CompletedAt != nil && o.CompletedAt.Before(*prev)) {
			claims[code] = o.CompletedAt
		}
	}
	return claims, nil
}

func rechargeOrderTierAmount(o *dbent.PaymentOrder) float64 {
	if amount := floatSnapshotValue(o.ProviderSnapshot, "recharge_package_pay_amount"); amount > 0 {
		return amount
	}
	if o.PayAmount <= 0 || stringSnapshotValue(o.ProviderSnapshot, "recharge_package_id") != "" {
		return o.Amount // Same fallback as monthlyRechargeDecisionFromOrder for incomplete snapshots.
	}
	// Pre-package orders stored the charge including a rounded-up fee.
	if o.FeeRate > 0 {
		digits := int32(payment.CurrencyMaxFractionDigits(PaymentOrderCurrency(o)))
		return decimal.NewFromFloat(o.PayAmount).Div(decimal.NewFromFloat(o.FeeRate).Shift(-2).Add(decimal.NewFromInt(1))).Truncate(digits).InexactFloat64()
	}
	return o.PayAmount
}

func (s *PaymentService) RechargePackageCheckoutViews(ctx context.Context, userID int64, packages []RechargePackage) ([]RechargePackageCheckoutView, bool, string, error) {
	claims, err := rechargePackageClaims(ctx, s.entClient, userID, 0)
	if err != nil {
		return nil, false, "", err
	}
	var claimedAt *time.Time
	var anyClaimed, anyAvailable bool
	views := make([]RechargePackageCheckoutView, 0, len(packages))
	for _, pkg := range packages {
		if !pkg.Enabled {
			continue
		}
		fixed, percent := pkg.bonusTerms()
		first := pkg.firstBonusAmount()
		effectiveFirst := first
		at, claimed := claims[firstRechargePackageBonusRedeemCode(userID, pkg.PayAmount)]
		if claimed {
			effectiveFirst = 0
			anyClaimed = true
			if at != nil && (claimedAt == nil || at.After(*claimedAt)) {
				claimedAt = at
			}
		} else if first > 0 {
			anyAvailable = true
		}
		views = append(views, RechargePackageCheckoutView{
			ID: pkg.ID, Label: pkg.Label, PayAmount: pkg.PayAmount, CreditedAmount: pkg.credit(true),
			BonusAmount: pkg.bonus(true), EffectiveCreditedAmount: pkg.credit(!claimed),
			EffectiveBonusAmount: pkg.bonus(!claimed), SortOrder: pkg.SortOrder,
			FixedBonusAmount: fixed, FirstBonusPercent: percent, FirstBonusAmount: first, EffectiveFirstBonusAmount: effectiveFirst,
		})
	}
	// Older clients have one flag. Do not mark every tier claimed if any bonus remains.
	if !anyClaimed || anyAvailable {
		return views, false, "", nil
	}
	claimedAtStr := ""
	if claimedAt != nil {
		claimedAtStr = claimedAt.UTC().Format(time.RFC3339)
	}
	return views, true, claimedAtStr, nil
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
		claims, err := rechargePackageClaims(ctx, client, o.UserID, o.ID)
		if err != nil {
			return nil, err
		}
		_, claimed := claims[firstRechargePackageBonusRedeemCode(o.UserID, decision.Package.PayAmount)]
		amount := decision.Package.credit(!claimed)
		if amount != o.Amount {
			// Preserve the exact BEpusdt claim version. SetAmount otherwise
			// advances updated_at, causing markFailed's claim CAS to miss this
			// worker and leave a paid order stuck in RECHARGING.
			update := client.PaymentOrder.UpdateOneID(o.ID).SetAmount(amount)
			if isBEpusdtOrder(o) {
				update.SetUpdatedAt(o.UpdatedAt)
			}
			o, err = update.Save(ctx)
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
		code = firstRechargePackageBonusRedeemCode(o.UserID, d.Package.PayAmount)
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

func rechargePackageCodePrefix(userID int64) string {
	return "FRPB" + strings.ToUpper(strconv.FormatInt(userID, 36)) + "-"
}

func firstRechargePackageBonusRedeemCode(userID int64, payAmount float64) string {
	// Base 36 keeps both the account and price in cents within the 32-byte code limit.
	cents := decimal.NewFromFloat(payAmount).Shift(2).Round(0).IntPart()
	return rechargePackageCodePrefix(userID) + strings.ToUpper(strconv.FormatInt(cents, 36))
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
