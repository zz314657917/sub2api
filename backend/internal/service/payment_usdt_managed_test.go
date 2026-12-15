//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
	"github.com/stretchr/testify/require"
)

type managedMock struct {
	t                                  *testing.T
	wallet                             map[string]any
	origin                             string
	readonly, pending, fail, duplicate bool
	mismatch                           string
	onDispatch                         func()
}

func (m *managedMock) RoundTrip(r *http.Request) (*http.Response, error) {
	t := m.t
	require.Equal(t, "bepusdt:8080", r.URL.Host)
	w := httptest.NewRecorder()
	if m.fail {
		w.WriteHeader(503)
		return w.Result(), nil
	}
	if r.Method == "GET" {
		require.Equal(t, "/test-entry", r.URL.Path)
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "example", Path: "/"})
		w.Header().Set("Location", "/#/login")
		w.WriteHeader(302)
		return w.Result(), nil
	}
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body))
	if r.URL.Path == "/api/v1/order/create-transaction" {
		if m.onDispatch != nil {
			m.onDispatch()
		}
		require.Equal(t, "usdt.erc20", body["trade_type"])
		require.Equal(t, m.wallet["address"], body["address"])
		require.NotContains(t, body, "currencies")
		require.Equal(t, "https://main.example"+usdtgate.CallbackPath, body["notify_url"])
		require.True(t, strings.HasPrefix(body["redirect_url"].(string), "https://alt.example/payment/result?"))
		require.NotEmpty(t, body["signature"])
		data := map[string]any{"trade_id": "managedTrade123456", "order_id": body["order_id"], "trade_type": body["trade_type"], "token": body["address"], "amount": "50", "actual_amount": "7.1", "status": 1, "fiat": "CNY", "payment_url": m.origin + "/pay/checkout/managedTrade123456"}
		if m.mismatch == "trade_id" {
			data["trade_id"] = "short"
			data["payment_url"] = m.origin + "/pay/checkout/short"
		} else if m.mismatch != "" {
			data[m.mismatch] = "incorrect"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status_code": 200, "data": data})
		return w.Result(), nil
	}
	cookie, err := r.Cookie("session")
	require.NoError(t, err)
	require.Equal(t, "example", cookie.Value)
	if r.URL.Path != "/api/auth/login" {
		require.Equal(t, "private-session", r.Header.Get("Authorization"))
	}
	env := map[string]any{"code": 200}
	switch r.URL.Path {
	case "/api/auth/login":
		env["data"] = map[string]any{"token": "private-session"}
	case "/api/conf/gets":
		env["data"] = map[string]any{"api_auth_token": beTestToken, "api_app_uri": m.origin, "payment_checkout": "official", "system_install_lock": "1"}
	case "/api/conf/set":
		require.Equal(t, "api_app_uri", body["key"])
		m.origin = body["value"].(string)
	case "/api/wallet/list":
		env["data"] = []any{}
		if m.wallet != nil {
			env["data"] = []any{m.wallet}
			env["total"] = 1
		}
		if m.duplicate {
			env["total"] = 2
		}
	case "/api/wallet/add", "/api/wallet/mod":
		if !m.readonly {
			body["id"] = 1
			body["match_addr"] = body["address"]
			m.wallet = body
		}
	case "/api/order/list":
		env["data"] = []any{}
		if m.pending {
			env["total"] = 1
		}
	default:
		t.Fatalf("unexpected gateway route %s", r.URL.Path)
	}
	_ = json.NewEncoder(w).Encode(env)
	return w.Result(), nil
}

func managedFixture(t *testing.T) (*PaymentConfigService, *managedMock, ManagedUSDTRequest) {
	client := newPaymentConfigServiceTestClientWithSQLiteOptions(t, "&_time_format=sqlite")
	settings := &paymentConfigSettingRepoStub{values: map[string]string{SettingPaymentEnabled: "true", SettingEnabledPaymentTypes: "bepusdt", SettingRechargePackages: `[{"id":"pkg","label":"Test","pay_amount":50,"fixed_bonus_amount":3,"first_bonus_percent":20,"enabled":true}]`}}
	s := NewPaymentConfigService(client, settings, []byte(strings.Repeat("k", 32)))
	m := &managedMock{t: t}
	s.managedGateway = &managedUSDTGateway{credentials: usdtgate.Credentials{Token: beTestToken, Secure: "/test-entry"}, transport: m}
	on := true
	return s, m, ManagedUSDTRequest{Enabled: &on, Revision: "0", GatewayOrigin: "https://cash.example", CallbackOrigin: "https://main.example", ReturnOrigins: []string{"https://alt.example"}, Address: "0x" + strings.Repeat("1", 40), Network: "erc20", Confirmed: true}
}

func TestManagedUSDTActivationAndIsolation(t *testing.T) {
	ctx := context.Background()
	s, m, req := managedFixture(t)
	state, err := s.ManagedUSDT(ctx, nil)
	require.NoError(t, err)
	require.True(t, state.Available && !state.Enabled && !state.Configured)
	m.readonly = true
	_, err = s.ManagedUSDT(ctx, &req)
	require.Error(t, err)
	require.Zero(t, s.entClient.PaymentProviderInstance.Query().CountX(ctx))
	m.readonly = false
	m.pending = true
	_, err = s.ManagedUSDT(ctx, &req)
	require.ErrorContains(t, err, "USDT_MANAGED_PENDING")
	m.pending = false
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.ManagedUSDT(ctx, &req); results <- e }()
	}
	wg.Wait()
	close(results)
	successes := 0
	for e := range results {
		if e == nil {
			successes++
		} else {
			require.ErrorContains(t, e, "USDT_MANAGED_CONFLICT")
		}
	}
	require.Equal(t, 1, successes)
	state, err = s.ManagedUSDT(ctx, nil)
	require.NoError(t, err)
	require.True(t, state.Enabled && state.Ready)
	require.Equal(t, []string{"https://cash.example/pay/checkout/"}, s.USDTCheckoutSources(ctx))
	list, err := s.ListProviderInstancesWithConfig(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.True(t, list[0].Managed)
	require.Empty(t, list[0].Config)
	raw, _ := json.Marshal(state)
	require.NotContains(t, string(raw), beTestToken)
	off := false
	_, err = s.UpdateProviderInstance(ctx, state.ProviderID, UpdateProviderInstanceRequest{Enabled: &off})
	require.Error(t, err)
	require.Error(t, s.DeleteProviderInstance(ctx, state.ProviderID))
	manual := CreateProviderInstanceRequest{ProviderKey: payment.TypeBEpusdt, Name: "manual", Enabled: true, SupportedTypes: []string{payment.TypeUSDT}, Config: withBEConfirmation(beTestConfig("https://manual.example"))}
	_, err = s.CreateProviderInstance(ctx, manual)
	require.ErrorContains(t, err, "USDT_MANAGED_MODE_CONFLICT")
	manual.Enabled = false
	other, err := s.CreateProviderInstance(ctx, manual)
	require.NoError(t, err)
	enable := UpdateProviderInstanceRequest{Enabled: req.Enabled, Config: manual.Config}
	_, err = s.UpdateProviderInstance(ctx, other.ID, enable)
	require.ErrorContains(t, err, "USDT_MANAGED_MODE_CONFLICT")
	req.Revision = state.Revision
	req.Address = "0x" + strings.Repeat("2", 40)
	_, err = s.ManagedUSDT(ctx, &req)
	require.Error(t, err)
	req.ChangeConfirmed = true
	state, err = s.ManagedUSDT(ctx, &req)
	require.NoError(t, err)
	require.Equal(t, req.Address, state.Address)
	m.duplicate = true
	state, err = s.ManagedUSDT(ctx, nil)
	require.NoError(t, err)
	require.False(t, state.Ready)
	m.fail = true
	state, err = s.ManagedUSDT(ctx, &ManagedUSDTRequest{Revision: state.Revision, Enabled: &off})
	require.NoError(t, err)
	require.False(t, state.Enabled)
	require.Empty(t, s.USDTCheckoutSources(ctx))
	_, err = s.UpdateProviderInstance(ctx, other.ID, enable)
	require.NoError(t, err)
	require.Equal(t, []string{"https://manual.example/pay/checkout/"}, s.USDTCheckoutSources(ctx))
	req.Revision = state.Revision
	_, err = s.ManagedUSDT(ctx, &req)
	require.ErrorContains(t, err, "USDT_MANAGED_MODE_CONFLICT")
}

func TestManagedUSDTCreateSettleAndDisable(t *testing.T) {
	ctx := context.Background()
	s, m, req := managedFixture(t)
	state, err := s.ManagedUSDT(ctx, &req)
	require.NoError(t, err)
	u := createRechargePackageTestUser(t, ctx, s.entClient, "managed")
	rep := &beTestUserRepo{user: &User{ID: u.ID, Email: u.Email, Username: u.Username, Status: payment.EntityStatusActive}}
	ps := &PaymentService{entClient: s.entClient, configService: s, userRepo: rep, loadBalancer: payment.NewDefaultLoadBalancer(s.entClient, s.encryptionKey)}
	ps.providerFactoryForTest = func(k, id string, cfg map[string]string) (payment.Provider, error) {
		p, e := provider.NewBEpusdt(id, cfg)
		if e == nil {
			p.SetHTTPTransportForTest(m)
		}
		return p, e
	}
	create := CreateOrderRequest{UserID: u.ID, OrderType: payment.OrderTypeBalance, PaymentType: payment.TypeUSDT, Amount: 50, RechargePackageID: "pkg", ReturnURL: "https://evil.example/payment/result", SrcHost: "evil.example", SrcURL: "https://evil.example"}
	_, err = ps.CreateOrder(ctx, create)
	require.ErrorContains(t, err, "INVALID_RETURN_URL")
	create.ReturnURL = "https://alt.example/payment/result"
	values := s.settingRepo.(*paymentConfigSettingRepoStub).values
	for k, disabled := range map[string]string{SettingPaymentEnabled: "false", SettingEnabledPaymentTypes: "stripe", SettingBalancePayDisabled: "true"} {
		orig := values[k]
		values[k] = disabled
		limits, e := s.GetAvailableMethodLimits(ctx)
		require.NoError(t, e)
		require.NotContains(t, limits.Methods, payment.TypeUSDT)
		_, e = ps.CreateOrder(ctx, create)
		require.Error(t, e)
		values[k] = orig
	}
	limits, err := s.GetAvailableMethodLimits(ctx)
	require.NoError(t, err)
	require.Contains(t, limits.Methods, payment.TypeUSDT)
	res, err := ps.CreateOrder(ctx, create)
	require.NoError(t, err)
	require.Equal(t, m.origin+"/pay/checkout/managedTrade123456", res.PayURL)
	req.Revision = state.Revision
	req.ChangeConfirmed = true
	req.Network = "bep20"
	_, err = s.ManagedUSDT(ctx, &req)
	require.ErrorContains(t, err, "USDT_MANAGED_PENDING")
	order, err := ps.GetOrder(ctx, res.OrderID, u.ID)
	require.NoError(t, err)
	m.fail = true
	off := false
	key := s.encryptionKey
	s.encryptionKey = nil
	state, err = s.ManagedUSDT(ctx, &ManagedUSDTRequest{Revision: state.Revision, Enabled: &off})
	require.NoError(t, err)
	require.False(t, state.Enabled)
	s.encryptionKey = key
	require.Error(t, ps.HandleBEpusdtWebhook(ctx, beTestNotice(order, order.PaymentTradeNo, "50", 2, "bad")))
	for range 2 {
		require.NoError(t, ps.HandleBEpusdtWebhook(ctx, beTestNotice(order, order.PaymentTradeNo, "50", 2, beTestToken)))
	}
	requireBEUserBalance(t, ctx, s.entClient, u.ID, 60)
}

func TestManagedUSDTDispatchGuard(t *testing.T) {
	ctx := context.Background()
	s, m, req := managedFixture(t)
	state, err := s.ManagedUSDT(ctx, &req)
	require.NoError(t, err)
	u := createRechargePackageTestUser(t, ctx, s.entClient, "dispatch")
	ps := &PaymentService{entClient: s.entClient, configService: s, loadBalancer: payment.NewDefaultLoadBalancer(s.entClient, s.encryptionKey),
		userRepo: &beTestUserRepo{user: &User{ID: u.ID, Email: u.Email, Username: u.Username, Status: payment.EntityStatusActive}}}
	create := CreateOrderRequest{UserID: u.ID, OrderType: payment.OrderTypeBalance, PaymentType: payment.TypeUSDT, Amount: 50, RechargePackageID: "pkg", ReturnURL: "https://alt.example/payment/result"}
	cancelBeforeDispatch := true
	ps.providerFactoryForTest = func(k, id string, cfg map[string]string) (payment.Provider, error) {
		if cancelBeforeDispatch {
			order := s.entClient.PaymentOrder.Query().OnlyX(ctx)
			_, err := ps.CancelOrder(ctx, order.ID, u.ID)
			require.NoError(t, err)
		}
		p, err := provider.NewBEpusdt(id, cfg)
		require.NoError(t, err)
		p.SetHTTPTransportForTest(m)
		return p, nil
	}
	m.onDispatch = func() { t.Fatal("cancelled reservation dispatched") }
	_, err = ps.CreateOrder(ctx, create)
	require.Error(t, err)
	require.Equal(t, OrderStatusCancelled, s.entClient.PaymentOrder.Query().OnlyX(ctx).Status)

	cancelBeforeDispatch = false
	req.Revision, req.ChangeConfirmed = state.Revision, true
	req.Address = "0x" + strings.Repeat("2", 40)
	changed := make(chan error, 1)
	m.onDispatch = func() {
		if managedLocal.TryLock() {
			managedLocal.Unlock()
			t.Fatal("wallet lock released during gateway dispatch")
		}
		m.pending = true
		go func() { _, err := s.ManagedUSDT(ctx, &req); changed <- err }()
	}
	_, err = ps.CreateOrder(ctx, create)
	require.NoError(t, err)
	require.ErrorContains(t, <-changed, "USDT_MANAGED_PENDING")
	require.Equal(t, state.Address, m.wallet["address"])
}

func TestManagedUSDTRejectMismatch(t *testing.T) {
	_, m, req := managedFixture(t)
	m.origin = req.GatewayOrigin
	m.wallet = map[string]any{"address": req.Address}
	cfg, err := req.config(beTestToken)
	require.NoError(t, err)
	p, err := provider.NewBEpusdt("1", cfg)
	require.NoError(t, err)
	p.SetHTTPTransportForTest(m)
	for _, key := range []string{"trade_id", "trade_type", "token", "actual_amount", "order_id", "amount", "payment_url", "fiat", "status"} {
		m.mismatch = key
		_, err = p.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: "123", PaymentType: payment.TypeUSDT, Amount: "50", ReturnURL: "https://alt.example/payment/result?order_id=1"})
		require.Error(t, err, key)
	}
}
