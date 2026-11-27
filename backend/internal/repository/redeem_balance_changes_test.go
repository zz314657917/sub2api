package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestListBalanceChanges(t *testing.T) {
	ctx := context.Background()
	_, client := newUserEntRepo(t) // isolated in-memory SQLite
	repo := NewRedeemCodeRepository(client)
	owner := client.User.Create().SetEmail("owner@example.test").SetPasswordHash("hash").SaveX(ctx).ID
	other := client.User.Create().SetEmail("other@example.test").SetPasswordHash("hash").SaveX(ctx).ID
	usedAt := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	older := usedAt.Add(-time.Hour)
	add := func(user int64, code, typ string, amount float64, status string, at *time.Time) int64 {
		return client.RedeemCode.Create().SetCode(code).SetType(typ).SetValue(amount).
			SetStatus(status).SetUsedBy(user).SetNillableUsedAt(at).SaveX(ctx).ID
	}
	order := func(user int64, code, trade string) {
		client.PaymentOrder.Create().SetUserID(user).SetUserEmail("payer@example.test").SetUserName("payer").
			SetRechargeCode(code).SetOutTradeNo(trade).SetPayAmount(50).SetAmount(60).SetPaymentType("alipay").
			SetPaymentTradeNo(trade).SetExpiresAt(usedAt).SetClientIP("localhost").SetSrcHost("example.test").SaveX(ctx)
	}
	const used = service.StatusUsed
	const balance = service.RedeemTypeBalance
	const admin = service.AdjustmentTypeAdminBalance
	credit := add(owner, "credit", admin, 20, used, &usedAt)
	debit := add(owner, "debit", admin, -3.5, used, &usedAt)
	paid := add(owner, "package", balance, 60, used, &usedAt)
	manual := add(owner, "voucher", balance, 7, used, &older)
	order(owner, "package", "one")
	order(owner, "package", "two")
	order(other, "voucher", "foreign")
	order(owner, "debit", "admin-collision")
	foreign := add(other, "other-credit", admin, 50, used, &usedAt)
	add(owner, "bonus", service.RedeemTypeMonthlyRecharge, 10, used, &usedAt)
	add(owner, "reward", service.RedeemTypeFirstRechargeBonus, 5, used, &usedAt)
	add(owner, "zero-adjust", admin, 0, used, &usedAt)
	add(owner, "invalid-debit", balance, -1, used, &usedAt)
	add(owner, "zero-credit", balance, 0, used, &usedAt)
	add(owner, "unused", balance, 1, service.StatusUnused, &usedAt)
	add(owner, "no-time", admin, 1, used, nil)

	want := []service.BalanceChangeItem{
		{ID: paid, UsedAt: usedAt, Source: "payment", Amount: 60},
		{ID: debit, UsedAt: usedAt, Source: "admin_debit", Amount: -3.5},
		{ID: credit, UsedAt: usedAt, Source: "admin_credit", Amount: 20},
		{ID: manual, UsedAt: older, Source: "redeem", Amount: 7},
	}
	for i, expected := range [][]service.BalanceChangeItem{want[:2], want[2:], {}} {
		items, total, err := repo.ListBalanceChanges(ctx, owner, pagination.PaginationParams{Page: i + 1, PageSize: 2})
		require.NoError(t, err)
		require.EqualValues(t, 4, total)
		require.Equal(t, expected, items)
	}
	items, total, err := repo.ListBalanceChanges(ctx, other, pagination.PaginationParams{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, []service.BalanceChangeItem{{ID: foreign, UsedAt: usedAt, Source: "admin_credit", Amount: 50}}, items)
}
