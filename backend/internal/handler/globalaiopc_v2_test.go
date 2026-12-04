package handler

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type localV2PricingStore struct {
	modelMarketSettingRepoStub
	reads int
	err   error
}

func (s *localV2PricingStore) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	for _, key := range keys {
		if key == "globalaiopc_v2_seedance_special_multiplier" {
			s.reads++
			if s.err != nil {
				return nil, s.err
			}
		}
	}
	return s.modelMarketSettingRepoStub.GetMultiple(ctx, keys)
}

type localV2BillingCache struct{ service.BillingCache }

func (localV2BillingCache) GetUserBalance(context.Context, int64) (float64, error) { return 100, nil }

// Exercise the real handler, group resolution, scheduler, reservation and GET
// recovery together. Transport only accepts the local fixture address.
type localV2HandlerLedger struct{ v2SubmitLedger }

func (l *localV2HandlerLedger) LookupReplay(ctx context.Context, uid, kid, gid int64, idem, hash string) (*service.GlobalAIOPCV2Task, error) {
	if l.fresh || l.task.APIKeyID != kid || l.task.UserID != uid {
		return nil, sql.ErrNoRows
	}
	if l.task.RequestHash != hash {
		return nil, service.ErrGlobalAIOPCV2Conflict
	}
	return &l.task, nil
}
func (l *localV2HandlerLedger) Reserve(ctx context.Context, r service.GlobalAIOPCV2Reservation) (*service.GlobalAIOPCV2Task, bool, error) {
	l.task = service.GlobalAIOPCV2Task{ID: 11, UserID: r.UserID, APIKeyID: r.APIKeyID, AccountID: r.AccountID, GroupID: r.GroupID, RequestHash: r.RequestHash, Snapshot: r.Snapshot}
	return l.v2SubmitLedger.Reserve(ctx, r)
}
func (l *localV2HandlerLedger) GetByPrincipal(ctx context.Context, uid, kid int64, id string) (*service.GlobalAIOPCV2Task, error) {
	if l.task.UserID != uid || l.task.APIKeyID != kid || l.task.TaskID != id {
		return nil, sql.ErrNoRows
	}
	return &l.task, nil
}
func (l *localV2HandlerLedger) Observe(ctx context.Context, id, aid int64, tid string, o service.GlobalAIOPCV2Terminal) (*service.GlobalAIOPCV2Task, error) {
	l.task.Amount = o.Amount
	return &l.task, nil
}
func TestGlobalAIOPCV2HandlerLocalLifecycle(t *testing.T) {
	const body = `{"model":"sd_2.5_flash_special","prompt":"sample"}`
	const id = "mcp-example"
	root := service.GlobalAIOPCV2TasksPath
	var posts, gets atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local" {
			http.Error(w, "auth", 401)
			return
		}
		if r.Method == "POST" && r.URL.Path == root {
			posts.Add(1)
			w.WriteHeader(201)
			w.Write([]byte(`{"id":"mcp-example","status":"queued","amount":4,"refund":{"credits":4},"future":{"cost":4}}`))
			return
		}
		if r.Method == "GET" && r.URL.Path == root+"/"+id {
			gets.Add(1)
			w.Write([]byte(`{"id":"mcp-example","task_id":"inner","status":"completed","result_url":"https://cdn.example/video?sig=local","amount":3,"refundReceipt":"internal","result":{"purchase_cost":3},"future":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mock.Close()
	gid := int64(100)
	g := &service.Group{ID: gid, Platform: service.PlatformOpenAI, Status: service.StatusActive, AllowImageGeneration: true, RoutingScope: service.GroupRoutingScopeVideo, Hydrated: true, ModelMatchPatterns: []string{"sd_2.5_flash_special"}}
	k := &service.APIKey{ID: 3, UserID: 7, User: &service.User{ID: 7, Status: service.StatusActive}, GroupID: &gid, Group: g}
	a := service.Account{ID: 4, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{gid}, Credentials: map[string]any{"base_url": mock.URL, "api_key": "local"}, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true}}
	sku := service.GlobalAIOPCV2SKU{ModelKey: "sd_2.5_flash_special", SKU: "s", Revision: "rev", BillingUnit: "TIME_BASED", UnitPrice: "3", Configured: true}
	for key, v := range service.NewGlobalAIOPCV2CatalogUpdate(&a, []service.GlobalAIOPCV2SKU{sku}) {
		a.Extra[key] = v
	}
	store := &localV2PricingStore{modelMarketSettingRepoStub: modelMarketSettingRepoStub{values: map[string]string{"globalaiopc_v2_seedance_special_multiplier": "1.30"}}}
	settings := service.NewSettingService(store, &config.Config{})
	rule, e := service.NewGlobalAIOPCV2RuleUpdate(&a, service.GlobalAIOPCV2Rule{SKU: "s", SKURevision: "rev", Mode: "cost_multiplier", CreditRate: "1", MaxCredits: "10", CostMultiplier: "1.30", Confirmed: true}, service.NewGlobalAIOPCV2Multiplier(context.Background(), settings))
	store.reads = 0
	require.NoError(t, e)
	for key, v := range rule {
		a.Extra[key] = v
	}
	repo := &featureSizeHandlerRepo{openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{a}}}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	conc := service.NewConcurrencyService(nil)
	billing := service.NewBillingCacheService(localV2BillingCache{}, nil, nil, nil, nil, nil, cfg)
	t.Cleanup(billing.Stop)
	gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, conc, nil, nil, billing, localArkHTTP{server: mock}, &service.DeferredService{}, nil, nil, nil, nil, nil, settings, nil)
	ledger := &localV2HandlerLedger{v2SubmitLedger{fresh: true}}
	h := &OpenAIGatewayHandler{gatewayService: gateway, v2Ledger: ledger, billingCacheService: billing, concurrencyHelper: NewConcurrencyHelper(conc, SSEPingFormatNone, time.Second), apiKeyService: &service.APIKeyService{}, cfg: cfg}
	call := func(key *service.APIKey, method, idem, requestBody string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		path := root
		if method == "GET" {
			path += "/" + id
			c.Params = gin.Params{{Key: "task_id", Value: id}}
		}
		c.Request = httptest.NewRequest(method, path, strings.NewReader(requestBody))
		if idem != "" {
			c.Request.Header.Set("Idempotency-Key", idem)
		}
		middleware.SetAPIKeyContext(c, key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID})
		h.GlobalAIOPCV2Tasks(c)
		return w
	}
	require.Equal(t, 400, call(k, "POST", "", body).Code)
	for _, callback := range []string{`"callback_url":"https://example.test/task"`, `"options":{"webHookUrl":"https://example.test/task"}`} {
		w := call(k, "POST", "blocked", `{"model":"sd_2.5_flash_special",`+callback+`}`)
		require.Equal(t, 400, w.Code)
		require.Contains(t, w.Body.String(), "query the task")
		require.Zero(t, posts.Load())
		require.True(t, ledger.fresh)
	}
	simpleCfg := *cfg
	simpleCfg.RunMode = config.RunModeSimple
	h.cfg = &simpleCfg
	w := call(k, "POST", "i", body)
	require.Equal(t, http.StatusForbidden, w.Code)
	require.Contains(t, w.Body.String(), "Simple mode")
	require.True(t, ledger.fresh, "simple mode must not reserve")
	require.Zero(t, posts.Load())
	require.Zero(t, gets.Load())

	h.cfg = cfg
	store.err = errors.New("private settings database diagnostic")
	w = call(k, "POST", "i", body)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), store.err.Error())
	require.True(t, ledger.fresh)
	require.Zero(t, posts.Load())
	require.Equal(t, 1, store.reads)
	store.err = nil
	w = call(k, "POST", "i", body)
	require.Equal(t, 201, w.Code, w.Body.String())
	require.JSONEq(t, `{"id":"mcp-example","status":"queued"}`, w.Body.String())
	require.Equal(t, "1.30", ledger.task.Snapshot.CostMultiplier)
	require.Equal(t, 2, store.reads)
	store.err = errors.New("settings offline during replay and GET")
	h.cfg = &simpleCfg
	w = call(k, "POST", "i", `{"model":"sd_2.5_flash_special","prompt":"different"}`)
	require.Equal(t, http.StatusConflict, w.Code)
	alter := *k
	alterGroup := *g
	alterGroup.ID++
	alter.GroupID = &alterGroup.ID
	alter.Group = &alterGroup
	w = call(&alter, "POST", "i", body)
	require.Equal(t, 404, w.Code)
	require.Empty(t, w.Header().Get("Content-Location"))
	const completed = `{"id":"mcp-example","status":"completed","result_url":"https://cdn.example/video?sig=local"}`
	w = call(k, "POST", "i", body)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.JSONEq(t, completed, w.Body.String())
	require.Equal(t, "true", w.Header().Get("Idempotency-Replayed"))
	w = call(k, "GET", "", "")
	require.Equal(t, 200, w.Code, w.Body.String())
	require.JSONEq(t, completed, w.Body.String())
	require.Equal(t, "3", *ledger.task.Amount)
	require.Equal(t, 2, store.reads, "bound requests must not consult current policy")
	charged, err := ledger.task.Snapshot.Charge(*ledger.task.Amount)
	require.NoError(t, err)
	require.Equal(t, "3.90000000", charged)
	require.EqualValues(t, 1, posts.Load())
	require.EqualValues(t, 2, gets.Load())
}

func TestGlobalAIOPCV2RequiredIdempotencyKey(t *testing.T) {
	for _, values := range [][]string{nil, {""}, {" "}, {"x ", "y"}, {"x", "y"}, {" key "}} {
		_, ok := v2IdempotencyKey(http.Header{"Idempotency-Key": values})
		require.False(t, ok)
	}
	id, ok := v2IdempotencyKey(http.Header{"Idempotency-Key": {"request-42"}})
	require.True(t, ok)
	require.Equal(t, "request-42", id)
}
func TestGlobalAIOPCV2PreReserveQuoteSelection(t *testing.T) {
	for _, pinned := range []int64{0, 1} {
		var selected, released []int64
		pick := func(excluded map[int64]struct{}) (*service.AccountSelectionResult, error) {
			for _, id := range []int64{1, 2} {
				if _, skip := excluded[id]; !skip {
					selected = append(selected, id)
					return &service.AccountSelectionResult{Account: &service.Account{ID: id}, ReleaseFunc: func() { released = append(released, id) }}, nil
				}
			}
			return nil, service.ErrNoAvailableAccounts
		}
		s, a, _, err := selectQuotedV2Account(context.Background(), pinned, pick, func(id int64) (*service.Account, service.GlobalAIOPCV2PriceSnapshot, error) {
			if id == 1 {
				return nil, service.GlobalAIOPCV2PriceSnapshot{}, errNoV2Quote
			}
			return &service.Account{ID: id}, service.GlobalAIOPCV2PriceSnapshot{}, nil
		})
		require.Equal(t, []int64{1}, released)
		if pinned > 0 {
			require.ErrorIs(t, err, errNoV2Quote)
			require.Equal(t, []int64{1}, selected)
		} else {
			require.NoError(t, err)
			require.Equal(t, []int64{1, 2}, selected)
			require.EqualValues(t, 2, a.ID)
			s.ReleaseFunc()
			require.Equal(t, []int64{1, 2}, released)
		}
	}
}
func TestGlobalAIOPCV2RecoverCurrentRepresentation(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", service.GlobalAIOPCV2TasksPath, nil)
		h := new(OpenAIGatewayHandler)
		task := &service.GlobalAIOPCV2Task{TaskID: "native-id"}
		native := `{"id":"native-id","status":"completed","future":"extension"}`
		h.serveV2Bound(c, task, func() (*service.GlobalAIOPCV2Response, error) {
			if unavailable {
				return nil, context.DeadlineExceeded
			}
			return &service.GlobalAIOPCV2Response{StatusCode: 200, Body: []byte(native)}, nil
		})
		require.Equal(t, "true", w.Header().Get("Idempotency-Replayed"))
		require.Equal(t, service.GlobalAIOPCV2TasksPath+"/native-id", w.Header().Get("Content-Location"))
		if unavailable {
			require.Equal(t, 503, w.Code)
			require.Contains(t, w.Body.String(), "native-id")
		} else {
			require.Equal(t, 200, w.Code)
			require.JSONEq(t, `{"id":"native-id","status":"completed"}`, w.Body.String())
		}
	}
}

func TestGlobalAIOPCV2PublicResponseBoundaries(t *testing.T) {
	h := new(OpenAIGatewayHandler)
	for _, tc := range []struct{ name, body, want string }{
		{"create id only", `{"id":"native","amount":1}`, `{"id":"native"}`},
		{"unknown status", `{"id":"native","status":"private upstream error"}`, `{"id":"native"}`},
		{"failed", `{"id":"native","status":"failed","error":{"message":"billed 8"},"refund":8}`, `{"id":"native","status":"failed","error":{"type":"task_failed","message":"Video generation failed."}}`},
		{"missing link", `{"id":"native","status":"completed","result":{"url":"https://cdn.example/other","amount":1}}`, `{"id":"native","status":"completed"}`},
		{"unexpected link shape", `{"id":"native","status":"completed","result_url":{"url":"https://cdn.example/video","bill":1}}`, `{"id":"native","status":"completed"}`},
		{"non-URL string", `{"id":"native","status":"completed","result_url":"billed 8"}`, `{"id":"native","status":"completed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			h.writePublicV2Task(c, &service.GlobalAIOPCV2Response{StatusCode: 200, Body: []byte(tc.body)})
			require.JSONEq(t, tc.want, w.Body.String())
		})
	}
	// Non-success bodies are private, even when they are JSON and look like tasks.
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, service.GlobalAIOPCV2TasksPath, nil)
		h.serveV2Bound(c, &service.GlobalAIOPCV2Task{TaskID: "native"}, func() (*service.GlobalAIOPCV2Response, error) {
			return &service.GlobalAIOPCV2Response{StatusCode: 429, Body: []byte(`{"id":"upstream","error":"sensitive supplier balance"}`)}, nil
		})
		require.NotContains(t, w.Body.String(), "sensitive supplier balance")
		if method == "POST" {
			require.Equal(t, 503, w.Code)
			require.Contains(t, w.Body.String(), "native")
		} else {
			require.Equal(t, 502, w.Code)
		}
	}
}

type v2SubmitLedger struct {
	service.GlobalAIOPCV2Ledger
	task      service.GlobalAIOPCV2Task
	denied    bool
	unknown   bool
	fresh     bool
	bindError error
}

func (l *v2SubmitLedger) Reserve(context.Context, service.GlobalAIOPCV2Reservation) (*service.GlobalAIOPCV2Task, bool, error) {
	if l.denied {
		return nil, false, service.ErrInsufficientBalance
	}
	f := l.fresh
	l.fresh = false
	return &l.task, f, nil
}
func (l *v2SubmitLedger) Bind(_ context.Context, _, _ int64, id string) error {
	if l.bindError != nil {
		return l.bindError
	}
	l.task.TaskID = id
	return nil
}
func (l *v2SubmitLedger) MarkUnknown(_ context.Context, _ int64) error { l.unknown = true; return nil }
func TestGlobalAIOPCV2ReserveSendOnce(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		denied, timeout, badBody, bindFail bool
	}{{name: "success"}, {name: "insufficient", denied: true}, {name: "unknown acceptance", timeout: true}, {name: "ambiguous ID", badBody: true}, {name: "bind failed", bindFail: true}} {
		t.Run(tc.name, func(t *testing.T) {
			l := &v2SubmitLedger{fresh: true, denied: tc.denied}
			in := service.GlobalAIOPCV2Reservation{}
			calls := 0
			if tc.bindFail {
				l.bindError = errors.New("disk failure")
			}
			send := func(context.Context) (*service.GlobalAIOPCV2Response, error) {
				calls++
				if tc.timeout {
					return nil, context.DeadlineExceeded
				}
				b := `{"id":"native-id","status":"queued","future":"field"}`
				if tc.badBody {
					b = `{"task_id":"inner"}`
				}
				return &service.GlobalAIOPCV2Response{StatusCode: 202, Body: []byte(b)}, nil
			}
			resp, _, err := submitGlobalAIOPCV2(context.Background(), l, in, send)
			if tc.denied {
				require.ErrorIs(t, err, service.ErrInsufficientBalance)
				require.Zero(t, calls)
				return
			}
			if tc.timeout || tc.badBody || tc.bindFail {
				require.True(t, l.unknown)
				require.ErrorIs(t, err, errV2SubmissionUnknown)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.Equal(t, 202, resp.StatusCode)
				require.Contains(t, string(resp.Body), "future")
				require.Equal(t, "native-id", l.task.TaskID)
			}
			_, replay, err := submitGlobalAIOPCV2(context.Background(), l, in, send)
			require.NoError(t, err)
			require.NotNil(t, replay)
			require.Equal(t, 1, calls)
		})
	}
}
