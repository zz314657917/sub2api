package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Test-only transport remaps the fixed official origin to a local HTTP fixture.
// No DNS or traffic to APIMart is needed.
type apimartTestTransport struct {
	HTTPUpstream
	t     *testing.T
	srv   *httptest.Server
	calls int
}

func (m *apimartTestTransport) Do(req *http.Request, proxy string, id int64, _ int) (*http.Response, error) {
	m.calls++
	require.Equal(m.t, "https://api.apimart.ai", req.URL.Scheme+"://"+req.URL.Host)
	require.Equal(m.t, int64(9), id)
	require.Empty(m.t, proxy)
	require.True(m.t, HTTPUpstreamRedirectsDisabled(req.Context()))
	require.Equal(m.t, "Bearer fixture-key", req.Header.Get("Authorization"))
	require.Equal(m.t, "GET", req.Method)
	local, err := http.NewRequestWithContext(req.Context(), req.Method, m.srv.URL+req.URL.RequestURI(), nil)
	if err != nil {
		return nil, err
	}
	local.Header = req.Header.Clone()
	return m.srv.Client().Do(local)
}
func apimartFixture(t *testing.T, handler http.HandlerFunc) (*Account, *apimartTestTransport) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return &Account{ID: 9, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"base_url": "https://api.apimart.ai/v1", "api_key": "fixture-key"}}, &apimartTestTransport{t: t, srv: srv}
}
func TestAPIMartBillingUserCannotSetVideoMultiplier(t *testing.T) {
	_, err := (&UserAccountService{}).Create(context.Background(), 1, CreateAccountRequest{Type: AccountTypeOAuth, Credentials: map[string]any{apimartVideoMultiplierKey: 2.5}})
	require.ErrorIs(t, err, ErrUserAccountAPIKeyBlocked)
}
func TestAPIMartBillingVideoMultiplierManagement(t *testing.T) {
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": apimartBillingOrigin}}
	require.NoError(t, normalizeAPIMartVideoMultiplier(a))
	require.NotContains(t, a.Credentials, apimartVideoMultiplierKey)
	for _, v := range []any{0., -1., 1e12, true, "2"} {
		a.Credentials[apimartVideoMultiplierKey] = v
		require.Error(t, normalizeAPIMartVideoMultiplier(a))
	}
	a.Credentials[apimartVideoMultiplierKey] = 2.5
	require.NoError(t, normalizeAPIMartVideoMultiplier(a))
	require.Nil(t, a.RateMultiplier)
	a.Credentials["base_url"] = "https://other.example"
	require.Error(t, normalizeAPIMartVideoMultiplier(a))
	a.Credentials["base_url"] = apimartBillingOrigin
	var owner int64 = 1
	a.OwnerUserID = &owner
	require.Error(t, normalizeAPIMartVideoMultiplier(a))
	a.OwnerUserID = nil
	a.Credentials[apimartVideoMultiplierKey] = nil
	require.NoError(t, normalizeAPIMartVideoMultiplier(a))
	require.NotContains(t, a.Credentials, apimartVideoMultiplierKey)
}
func TestAPIMartBillingAdminSetAndClearVideoMultiplier(t *testing.T) {
	ctx := context.Background()
	repo := &upstreamBillingProbeAccountRepo{}
	svc := &adminServiceImpl{accountRepo: repo}
	a, err := svc.CreateAccount(ctx, &CreateAccountInput{Name: "fixture", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": apimartBillingOrigin, "api_key": "fixture"}, SkipDefaultGroupBind: true})
	require.NoError(t, err)
	require.NotContains(t, a.Credentials, apimartVideoMultiplierKey)
	for _, v := range []any{2.5, nil} {
		a, err = svc.UpdateAccount(ctx, a.ID, &UpdateAccountInput{Credentials: map[string]any{"base_url": apimartBillingOrigin, apimartVideoMultiplierKey: v}})
		require.NoError(t, err)
		if v == nil {
			require.NotContains(t, a.Credentials, apimartVideoMultiplierKey)
		} else {
			require.Equal(t, v, a.Credentials[apimartVideoMultiplierKey])
		}
		require.Equal(t, "fixture", a.GetCredential("api_key"))
		require.Nil(t, a.RateMultiplier)
	}
	_, err = svc.BulkUpdateAccounts(ctx, &BulkUpdateAccountsInput{AccountIDs: []int64{a.ID}, Credentials: map[string]any{apimartVideoMultiplierKey: 2.5}})
	require.Error(t, err)
}
func TestAPIMartBillingSixEndpoints(t *testing.T) {
	now := time.Unix(1796130000, 0).UTC()
	failUsage := false
	a, transport := apimartFixture(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/v1/pricing/model":
			require.Equal(t, "demo", q.Get("model"))
			require.Equal(t, "6", q.Get("duration"))
			io.WriteString(w, `{"success":true,"data":{"unit":"per_second","unit_price_usd":0.01,"total_usd":0.06,"estimated":true}}`)
		case "/v1/logs/requests/task_9":
			io.WriteString(w, `{"success":true,"data":[{"id":"task_9","type":"error","model":"demo","cost_usd":0},{"id":"task_9","type":"consume","model":"demo","cost_usd":0.05,"cost_credits":0.5}]}`)
		case "/v1/logs/requests":
			require.Equal(t, "prev+=", q.Get("cursor"))
			require.Equal(t, "1796130000", q.Get("end_timestamp"))
			io.WriteString(w, `{"success":true,"data":[{"id":"a","type":"consume"},{"id":"a","type":"consume"},{"id":"a","type":"error"}],"has_more":true,"next_cursor":"second-page=","watermark":1796129900}`)
		case "/v1/usage":
			require.Equal(t, "key", q.Get("scope"))
			if failUsage {
				w.WriteHeader(503)
				return
			}
			io.WriteString(w, `{"success":true,"data":{"total":{"cost_usd":1.25}}}`)
		case "/v1/balance":
			io.WriteString(w, `{"success":true,"remain_balance":-1,"remain_credits":-1,"unlimited_quota":true}`)
		case "/v1/user/balance":
			io.WriteString(w, `{"success":true,"remain_balance":4,"remain_credits":40,"used_credits":2,"message":"secret test string"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	ctx := context.Background()
	c := NewAPIMartBillingClient(transport)
	p, err := c.ModelPrice(ctx, a, APIMartPriceQuery{Model: "demo", Duration: 6})
	require.NoError(t, err)
	require.Equal(t, 0.06, *p.TotalUSD)
	e, err := c.APIMartActualLookup(ctx, a, APIMartActualQuery{AccountID: 9, TaskID: "task_9", Model: "demo"})
	require.NoError(t, err)
	require.Equal(t, 0.5, e.Credits)
	page, err := c.ListRequests(ctx, a, APIMartLogListQuery{Start: now.Add(-time.Hour), End: now, Cursor: "prev+=", PageSize: 20})
	require.NoError(t, err)
	require.Len(t, page.Records, 2)
	require.True(t, page.HasMore)
	require.Equal(t, "second-page=", page.NextCursor)
	a.Extra = map[string]any{UpstreamBillingRateSyncEnabledExtraKey: true}
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{9: a}}
	s := newUpstreamBillingProbeTestService(repo, transport, nil)
	s.now = func() time.Time { return now }
	snap, err := s.probeLoadedAccount(ctx, a, 30)
	require.NoError(t, err)
	require.Equal(t, "ok", snap.Status)
	require.Nil(t, snap.SyncedRateMultiplier)
	require.Nil(t, a.RateMultiplier)
	require.Equal(t, true, snap.Data["key_unlimited"])
	require.Equal(t, 40., snap.Data["account_balance_credits"])
	require.Equal(t, 1.25, snap.Data["usage_usd"])
	require.NotContains(t, snap.Data, "message")
	require.Equal(t, 6, transport.calls)
	failUsage = true
	snap, err = s.probeLoadedAccount(ctx, a, 30)
	require.NoError(t, err)
	require.Equal(t, "failed", snap.Status)
	require.Equal(t, 1.25, snap.Data["usage_usd"])
}
func TestAPIMartBillingActualsRequireBoundTerminalCharge(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		ok         bool
	}{
		{"explicit zero", `{"data":[{"id":"r","type":"consume","model":"m","cost_usd":0}]}`, true},
		{"failed response", `{"success":false,"data":[{"id":"r","type":"consume","model":"m","cost_usd":1}]}`, false},
		{"error only", `{"data":[{"id":"r","type":"error","model":"m","cost_usd":0}]}`, false},
		{"missing", `{"data":[{"id":"r","type":"consume","model":"m"}]}`, false},
		{"wrong id", `{"data":[{"id":"other","type":"consume","model":"m","cost_usd":1}]}`, false},
		{"wrong model", `{"data":[{"id":"r","type":"consume","model":"other","cost_usd":1}]}`, false},
		{"disagree units", `{"data":[{"id":"r","type":"consume","model":"m","cost_usd":1,"cost_credits":11}]}`, false},
		{"conflict", `{"data":[{"id":"r","type":"consume","model":"m","cost_usd":1},{"id":"r","type":"consume","model":"m","cost_usd":2}]}`, false},
		{"oversize", strings.Repeat("x", (1<<20)+1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, tr := apimartFixture(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tt.body) })
			c := NewAPIMartBillingClient(tr)
			e, err := c.APIMartActualLookup(context.Background(), a, APIMartActualQuery{AccountID: 9, RequestID: "r", Model: "m"})
			if tt.ok {
				require.NoError(t, err)
				require.Zero(t, e.CostUSD)
			} else {
				require.Error(t, err)
				require.Nil(t, e)
			}
		})
	}
}
func TestAPIMartBillingRejectsOtherAccountBeforeNetwork(t *testing.T) {
	a, tr := apimartFixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	c := NewAPIMartBillingClient(tr)
	ctx := context.Background()
	q := APIMartActualQuery{AccountID: 1, TaskID: "task", Model: "m"}
	_, err := c.APIMartActualLookup(ctx, a, q)
	require.Error(t, err)
	for _, host := range []string{"https://globalaiopc.example/v1", "https://api.apimart.ai.example", "http://api.apimart.ai", "https://api.apimart.ai:8443", "https://x@api.apimart.ai", "https://api.apimart.ai/relay"} {
		a.Credentials["base_url"] = host
		_, err = c.ModelPrice(ctx, a, APIMartPriceQuery{Model: "m"})
		require.Error(t, err)
	}
	require.Zero(t, tr.calls)
}
