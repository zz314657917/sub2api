//go:build unit

package service

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	"github.com/stretchr/testify/require"
)

const beTestToken = "synthetic-original-token"

func beTestConfig(base string) map[string]string {
	return map[string]string{"gatewayUrl": base, "notifyUrl": "https://merchant.example/api/v1/payment/webhook/bepusdt", "apiToken": beTestToken}
}

func withBEConfirmation(config map[string]string) map[string]string {
	confirmed := make(map[string]string, len(config)+1)
	for key, value := range config {
		confirmed[key] = value
	}
	confirmed["usdtOnlyConfirmed"] = "true"
	return confirmed
}

func beTestNotice(o *dbent.PaymentOrder, trade, amount string, status int, token string) string {
	canonical := fmt.Sprintf("actual_amount=4.123000&amount=%s&order_id=%s&status=%d&trade_id=%s", amount, o.OutTradeNo, status, trade)
	return fmt.Sprintf(`{"actual_amount":"4.123000","amount":%s,"order_id":%q,"status":%d,"trade_id":%q,"signature":"%x"}`, amount, o.OutTradeNo, status, trade, md5.Sum([]byte(canonical+token)))
}

type beTestUserRepo struct {
	rechargePackageTxUserRepo
	user *User
	fail atomic.Bool
}

func (r *beTestUserRepo) GetByID(context.Context, int64) (*User, error) { return r.user, nil }
func (r *beTestUserRepo) UpdateBalance(ctx context.Context, id int64, amount float64) error {
	if r.fail.Swap(false) {
		return errors.New("synthetic storage failure")
	}
	return r.rechargePackageTxUserRepo.UpdateBalance(ctx, id, amount)
}

func TestBEpusdtCreateSettleAndReplay(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClientWithSQLiteOptions(t, "&_time_format=sqlite")
	u := createRechargePackageTestUser(t, ctx, client, "bepusdt")
	rep := &beTestUserRepo{user: &User{ID: u.ID, Email: u.Email, Username: u.Username, Status: payment.EntityStatusActive}}
	var gateway *httptest.Server
	var calls atomic.Int64
	gateway = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/v1/order/create-order" {
			t.Errorf("unexpected gateway request %s", r.URL.Path)
			w.WriteHeader(500)
			return
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req["amount"] != 55.0 || req["currencies"] != "USDT" || req["fiat"] != "CNY" {
			t.Errorf("unexpected gateway order: %v", req["amount"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status_code": 200, "data": map[string]any{"trade_id": "BepMockTrade012345", "order_id": req["order_id"], "amount": "55.00", "fiat": "CNY", "status": 1, "payment_url": gateway.URL + "/pay/checkout/BepMockTrade012345"}})
	}))
	defer gateway.Close()
	key := []byte(strings.Repeat("k", payment.AES256KeySize))
	settings := &paymentConfigSettingRepoStub{values: map[string]string{
		SettingPaymentEnabled: "true", SettingRechargeFeeRate: "10",
		SettingRechargePackages: `[{"id":"pkg","label":"Test tier","pay_amount":50,"fixed_bonus_amount":3,"first_bonus_percent":20,"enabled":true}]`,
	}}
	cfgSvc := NewPaymentConfigService(client, settings, key)
	svc := &PaymentService{entClient: client, configService: cfgSvc, userRepo: rep, loadBalancer: payment.NewDefaultLoadBalancer(client, key)}
	svc.providerFactoryForTest = func(providerKey, instanceID string, config map[string]string) (payment.Provider, error) {
		p, err := provider.CreateProvider(providerKey, instanceID, config)
		if err != nil {
			return nil, err
		}
		if be, ok := p.(*provider.BEpusdt); ok {
			be.SetHTTPTransportForTest(gateway.Client().Transport)
		}
		return p, nil
	}
	inst, err := cfgSvc.CreateProviderInstance(ctx, CreateProviderInstanceRequest{ProviderKey: payment.TypeBEpusdt, Name: "BE test", Enabled: true, SupportedTypes: []string{payment.TypeUSDT}, Config: withBEConfirmation(beTestConfig(gateway.URL))})
	require.NoError(t, err)
	res, err := svc.CreateOrder(ctx, CreateOrderRequest{UserID: u.ID, OrderType: payment.OrderTypeBalance, PaymentType: payment.TypeUSDT, Amount: 50, RechargePackageID: "pkg", ReturnURL: "https://merchant.example/payment/result", SrcHost: "merchant.example"})
	require.NoError(t, err)
	require.Equal(t, 55.0, res.PayAmount)
	require.Equal(t, gateway.URL+"/pay/checkout/BepMockTrade012345", res.PayURL)
	second, err := svc.CreateOrder(ctx, CreateOrderRequest{UserID: u.ID, OrderType: payment.OrderTypeBalance, PaymentType: payment.TypeUSDT, Amount: 50, RechargePackageID: "pkg", ReturnURL: "https://merchant.example/payment/result", SrcHost: "merchant.example"})
	require.NoError(t, err)
	require.Equal(t, 55.0, second.PayAmount)
	require.EqualValues(t, 2, calls.Load())
	o, err := svc.GetOrder(ctx, res.OrderID, u.ID)
	require.NoError(t, err)
	require.Equal(t, "BepMockTrade012345", o.PaymentTradeNo)
	require.NotContains(t, fmt.Sprint(o.ProviderSnapshot), beTestToken)
	require.NoError(t, svc.HandleBEpusdtWebhook(ctx, beTestNotice(o, o.PaymentTradeNo, "55", 1, beTestToken)))
	_, err = svc.VerifyOrderByOutTradeNo(ctx, o.OutTradeNo, u.ID)
	require.NoError(t, err)
	_, err = svc.VerifyOrderPublic(ctx, o.OutTradeNo)
	require.NoError(t, err)
	require.EqualValues(t, 2, calls.Load())
	requireBEUserBalance(t, ctx, client, u.ID, 0)
	_, err = svc.CancelOrder(ctx, o.ID, u.ID)
	require.NoError(t, err)
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetStatus(OrderStatusExpired).SetUpdatedAt(time.Now().Add(-24 * time.Hour)).Save(ctx)
	require.NoError(t, err)
	rotated, err := cfgSvc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{Config: map[string]string{"apiToken": "synthetic-new-token"}})
	require.NoError(t, err)
	require.NotEqual(t, inst.Config, rotated.Config)
	secondOrder, err := svc.GetOrder(ctx, second.OrderID, u.ID)
	require.NoError(t, err)
	_, err = client.PaymentOrder.UpdateOneID(secondOrder.ID).SetStatus(OrderStatusCancelled).Save(ctx)
	require.NoError(t, err)
	require.NoError(t, cfgSvc.DeleteProviderInstance(ctx, inst.ID))
	for _, raw := range []string{
		beTestNotice(o, "wrongTrade", "55", 2, beTestToken),
		beTestNotice(o, o.PaymentTradeNo, "55.01", 2, beTestToken),
		beTestNotice(o, o.PaymentTradeNo, "55", 2, "synthetic-new-token"),
	} {
		require.Error(t, svc.HandleBEpusdtWebhook(ctx, raw))
	}
	_, err = svc.GetWebhookProviders(ctx, payment.TypeEasyPay, o.OutTradeNo)
	require.Error(t, err)
	rep.fail.Store(true)
	paid := beTestNotice(o, o.PaymentTradeNo, "55", 2, beTestToken)
	require.Error(t, svc.HandleBEpusdtWebhook(ctx, paid))
	current, err := client.PaymentOrder.Get(ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusFailed, current.Status)
	require.NotNil(t, current.PaidAt)
	requireBEUserBalance(t, ctx, client, u.ID, 0)
	// Admin retry must apply the same immutable verifier/binding checks as the
	// scheduled recovery path; a paid_at field alone is not payment evidence.
	withoutVerifier := make(map[string]any, len(current.ProviderSnapshot))
	for key, value := range current.ProviderSnapshot {
		if key != bepusdtVerificationSnapshotKey {
			withoutVerifier[key] = value
		}
	}
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetProviderSnapshot(withoutVerifier).Save(ctx)
	require.NoError(t, err)
	require.ErrorContains(t, svc.RetryFulfillment(ctx, o.ID), "payment evidence is invalid")
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetProviderSnapshot(o.ProviderSnapshot).Save(ctx)
	require.NoError(t, err)
	current, err = client.PaymentOrder.Get(ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusFailed, current.Status)
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetPaidAt(time.Time{}).Save(ctx)
	require.NoError(t, err)
	require.ErrorContains(t, svc.RetryFulfillment(ctx, o.ID), "payment evidence is invalid")
	recoveredZeroTime, err := svc.ReconcilePersistedBEpusdtOrders(ctx)
	require.NoError(t, err)
	require.Zero(t, recoveredZeroTime)
	requireBEUserBalance(t, ctx, client, u.ID, 0)
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetPaidAt(time.Now()).Save(ctx)
	require.NoError(t, err)
	// Pause after the fulfillment claim has been committed, but before the
	// balance transaction, so a concurrent duplicate and stale local cancel /
	// expiry attempts exercise actual CAS losers without relying on sleeps.
	claimed, resume := make(chan struct{}), make(chan struct{})
	defer close(resume)
	var paused atomic.Bool
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetUpdatedAt(time.Now().UTC().Add(-3 * time.Minute)).Save(ctx)
	require.NoError(t, err)
	client.PaymentOrder.Use(func(next dbent.Mutator) dbent.Mutator {
		return dbent.MutateFunc(func(ctx context.Context, mutation dbent.Mutation) (dbent.Value, error) {
			v, err := next.Mutate(ctx, mutation)
			m, ok := mutation.(*dbent.PaymentOrderMutation)
			if ok && err == nil && v == 1 {
				if status, _ := m.Status(); status == OrderStatusRecharging && paused.CompareAndSwap(false, true) {
					close(claimed)
					<-resume
				}
			}
			return v, err
		})
	})
	recoveredResult := make(chan struct {
		count int
		err   error
	}, 1)
	go func() {
		count, err := svc.ReconcilePersistedBEpusdtOrders(ctx)
		recoveredResult <- struct {
			count int
			err   error
		}{count: count, err: err}
	}()
	select {
	case <-claimed:
	case result := <-recoveredResult:
		t.Fatalf("scheduled recovery finished without taking the claim: recovered=%d err=%v", result.count, result.err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for fulfillment claim")
	}
	require.ErrorContains(t, svc.HandleBEpusdtWebhook(ctx, paid), "not yet fulfilled")
	require.Error(t, svc.RetryFulfillment(ctx, o.ID))
	secondRecovery := make(chan struct {
		count int
		err   error
	}, 1)
	go func() {
		count, err := svc.ReconcilePersistedBEpusdtOrders(ctx)
		secondRecovery <- struct {
			count int
			err   error
		}{count: count, err: err}
	}()
	for _, status := range []string{OrderStatusCancelled, OrderStatusExpired} {
		result, err := svc.cancelCore(ctx, o, status, "test", "stale pending snapshot")
		require.NoError(t, err)
		require.Equal(t, checkPaidResultAlreadyPaid, result)
	}
	requireBEUserBalance(t, ctx, client, u.ID, 0)
	resume <- struct{}{}
	firstRecovery := <-recoveredResult
	require.NoError(t, firstRecovery.err)
	require.Equal(t, 1, firstRecovery.count)
	secondResult := <-secondRecovery
	require.NoError(t, secondResult.err)
	require.Zero(t, secondResult.count)
	require.NoError(t, svc.HandleBEpusdtWebhook(ctx, paid))
	current, err = client.PaymentOrder.Get(ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusCompleted, current.Status)
	require.Equal(t, 55.0, current.PayAmount)
	require.Equal(t, 60.0, current.Amount)
	requireBEUserBalance(t, ctx, client, u.ID, 60)
	require.EqualValues(t, 2, calls.Load())

	// The first recharge has consumed the first-purchase bonus. A second paid
	// package order is claimed before that transition, so its original snapshot
	// still carries first-purchase credit. Fail only after the credit transaction
	// commits: claim-version cleanup must mark FAILED, then retry is idempotent.
	secondOrder, err = svc.GetOrder(ctx, second.OrderID, u.ID)
	require.NoError(t, err)
	require.Equal(t, 60.0, secondOrder.Amount)
	secondPaid := beTestNotice(secondOrder, secondOrder.PaymentTradeNo, "55", 2, beTestToken)
	completionFailure := errors.New("synthetic post-credit completion failure")
	var failCompletion atomic.Bool
	client.PaymentOrder.Use(func(next dbent.Mutator) dbent.Mutator {
		return dbent.MutateFunc(func(ctx context.Context, mutation dbent.Mutation) (dbent.Value, error) {
			m, ok := mutation.(*dbent.PaymentOrderMutation)
			if ok {
				if status, exists := m.Status(); exists && status == OrderStatusCompleted && failCompletion.CompareAndSwap(true, false) {
					return nil, completionFailure
				}
			}
			return next.Mutate(ctx, mutation)
		})
	})
	failCompletion.Store(true)
	require.ErrorContains(t, svc.HandleBEpusdtWebhook(ctx, secondPaid), completionFailure.Error())
	secondOrder, err = client.PaymentOrder.Get(ctx, second.OrderID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusFailed, secondOrder.Status)
	require.Equal(t, 53.0, secondOrder.Amount)
	require.NotNil(t, secondOrder.PaidAt)
	requireBEUserBalance(t, ctx, client, u.ID, 113)
	require.NoError(t, svc.RetryFulfillment(ctx, second.OrderID))
	secondOrder, err = client.PaymentOrder.Get(ctx, second.OrderID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusCompleted, secondOrder.Status)
	require.Equal(t, 53.0, secondOrder.Amount)
	requireBEUserBalance(t, ctx, client, u.ID, 113)
	require.NoError(t, svc.HandleBEpusdtWebhook(ctx, secondPaid))
	requireBEUserBalance(t, ctx, client, u.ID, 113)
	require.EqualValues(t, 2, calls.Load())

	// Model an interruption after the balance transaction committed, but
	// before completion was saved. An old claim can be retried exactly once.
	_, err = client.PaymentOrder.UpdateOneID(o.ID).SetStatus(OrderStatusRecharging).ClearCompletedAt().
		SetUpdatedAt(time.Now().Add(-3 * time.Minute)).Save(ctx)
	require.NoError(t, err)
	recovered, err := svc.ReconcilePersistedBEpusdtOrders(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, recovered)
	requireBEUserBalance(t, ctx, client, u.ID, 113)
	_, _, err = svc.PrepareRefund(ctx, o.ID, 0, "", false, true)
	require.ErrorContains(t, err, "manual")
}

func TestBEpusdtRecoveryFindsPaidBehindActiveClaims(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClientWithSQLiteOptions(t, "&_time_format=sqlite")
	user := createRechargePackageTestUser(t, ctx, client, "recovery-window")
	now := time.Now().UTC().Truncate(time.Microsecond)
	createOrder := func(index int, status string) *dbent.PaymentOrder {
		id := fmt.Sprintf("recovery-window-%03d", index)
		order, err := client.PaymentOrder.Create().
			SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
			SetAmount(50).SetPayAmount(55).SetFeeRate(0).SetRechargeCode("RC-" + id).
			SetOutTradeNo("sub2_" + id).SetPaymentType(payment.TypeUSDT).
			SetPaymentTradeNo("BepTrade" + fmt.Sprintf("%03d", index)).SetOrderType(payment.OrderTypeBalance).
			SetProviderInstanceID("1").SetProviderKey(payment.TypeBEpusdt).
			SetProviderSnapshot(map[string]any{"provider_key": payment.TypeBEpusdt, "provider_instance_id": "1"}).
			SetStatus(status).SetExpiresAt(now.Add(time.Hour)).SetPaidAt(now).
			SetClientIP("127.0.0.1").SetSrcHost("merchant.example").SetUpdatedAt(now).Save(ctx)
		require.NoError(t, err)
		return order
	}
	for i := 0; i < 105; i++ {
		createOrder(i, OrderStatusRecharging)
	}
	paid := createOrder(105, OrderStatusPaid)
	svc := &PaymentService{entClient: client}
	_, err := svc.ReconcilePersistedBEpusdtOrders(ctx)
	require.NoError(t, err)
	current, err := client.PaymentOrder.Get(ctx, paid.ID)
	require.NoError(t, err)
	// The deliberately missing verifier makes recovery fail closed and records
	// FAILED, proving the PAID row was selected despite over 100 active claims.
	require.Equal(t, OrderStatusFailed, current.Status)
}

func requireBEUserBalance(t *testing.T, ctx context.Context, c *dbent.Client, id int64, amount float64) {
	t.Helper()
	u, err := c.User.Get(ctx, id)
	require.NoError(t, err)
	require.Equal(t, amount, u.Balance)
	require.Equal(t, amount, u.TotalRecharged)
}

func TestBEpusdtConfigEncryptionAndSelectionGuards(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	key := []byte(strings.Repeat("k", payment.AES256KeySize))
	configSvc := NewPaymentConfigService(client, &paymentConfigSettingRepoStub{}, key)
	req := CreateProviderInstanceRequest{ProviderKey: payment.TypeBEpusdt, Name: "BE test", Enabled: true, SupportedTypes: []string{payment.TypeUSDT}, Config: withBEConfirmation(beTestConfig("https://cashier.example"))}
	_, err := NewPaymentConfigService(client, &paymentConfigSettingRepoStub{}, nil).CreateProviderInstance(ctx, req)
	require.ErrorContains(t, err, "TOTP_ENCRYPTION_KEY")
	inst, err := configSvc.CreateProviderInstance(ctx, req)
	require.NoError(t, err)
	require.NotContains(t, inst.Config, beTestToken)
	require.Equal(t, "redirect", inst.PaymentMode)
	masked, err := configSvc.ProviderResponse(inst)
	require.NoError(t, err)
	require.NotContains(t, masked.Config, "apiToken")
	lb := payment.NewDefaultLoadBalancer(client, key)
	_, err = configSvc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{Config: map[string]string{"apiToken": "********", "usdtOnlyConfirmed": "true"}})
	require.NoError(t, err)
	decoded, err := lb.GetInstanceConfig(ctx, inst.ID)
	require.NoError(t, err)
	require.Equal(t, beTestToken, decoded["apiToken"])
	bad := true
	_, err = configSvc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{RefundEnabled: &bad})
	require.ErrorContains(t, err, "manual")
	_, err = configSvc.UpdateProviderInstance(ctx, inst.ID, UpdateProviderInstanceRequest{SupportedTypes: []string{payment.TypeAlipay}})
	require.Error(t, err)
	require.Error(t, validateProviderRequest(payment.TypeEasyPay, "invalid", payment.TypeUSDT))
	svc := &PaymentService{loadBalancer: lb}
	for _, orderType := range []string{payment.OrderTypeSubscription, payment.OrderTypeGroupBuy, "unknown", ""} {
		_, err := svc.selectCreateOrderInstance(ctx, CreateOrderRequest{PaymentType: payment.TypeUSDT, OrderType: orderType}, &PaymentConfig{}, 55)
		require.ErrorContains(t, err, "only for balance")
	}
	sel, err := svc.selectCreateOrderInstance(ctx, CreateOrderRequest{PaymentType: payment.TypeUSDT, OrderType: payment.OrderTypeBalance}, &PaymentConfig{}, 55)
	require.NoError(t, err)
	require.Equal(t, payment.TypeBEpusdt, sel.ProviderKey)
}
