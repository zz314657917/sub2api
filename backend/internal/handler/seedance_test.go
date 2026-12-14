package handler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Keep this smoke test entirely local; never use a configured Ark endpoint or key.
type localArkHTTP struct {
	service.HTTPUpstream
	server *httptest.Server
}

func (u localArkHTTP) Do(req *http.Request, proxy string, accountID int64, concurrency int) (*http.Response, error) {
	if req.URL.Scheme+"://"+req.URL.Host != u.server.URL {
		return nil, fmt.Errorf("not the local Ark fixture")
	}
	if u.HTTPUpstream == nil { // Shared fixtures can omit transport configuration.
		u.HTTPUpstream = repository.NewHTTPUpstream(&config.Config{})
	}
	return u.HTTPUpstream.Do(req, proxy, accountID, concurrency)
}

type localOfficialSeedanceLedger struct {
	service.GlobalAIOPCV2Ledger
	tasks   map[string]*service.GlobalAIOPCV2Task
	nextID  int64
	unknown bool
}

func newLocalOfficialSeedanceLedger() *localOfficialSeedanceLedger {
	return &localOfficialSeedanceLedger{tasks: make(map[string]*service.GlobalAIOPCV2Task)}
}
func (l *localOfficialSeedanceLedger) LookupReplay(_ context.Context, uid, kid, _ int64, idem, hash string) (*service.GlobalAIOPCV2Task, error) {
	// Match the production SHA-256 representation of the internal idempotency key.
	sum := sha256.Sum256([]byte(idem))
	key := hex.EncodeToString(sum[:])
	t := l.tasks[key]
	if t == nil || t.UserID != uid || t.APIKeyID != kid {
		return nil, sql.ErrNoRows
	}
	if t.RequestHash != hash {
		return nil, service.ErrGlobalAIOPCV2Conflict
	}
	return t, nil
}
func (l *localOfficialSeedanceLedger) Reserve(_ context.Context, in service.GlobalAIOPCV2Reservation) (*service.GlobalAIOPCV2Task, bool, error) {
	sum := sha256.Sum256([]byte(in.IdempotencyKey))
	key := hex.EncodeToString(sum[:])
	if old := l.tasks[key]; old != nil {
		if old.RequestHash != in.RequestHash || old.UserID != in.UserID || old.APIKeyID != in.APIKeyID {
			return nil, false, service.ErrGlobalAIOPCV2Conflict
		}
		return old, false, nil
	}
	l.nextID++
	t := &service.GlobalAIOPCV2Task{ID: l.nextID, UserID: in.UserID, APIKeyID: in.APIKeyID, GroupID: in.GroupID, AccountID: in.AccountID, IdempotencyHash: key, RequestHash: in.RequestHash, Snapshot: in.Snapshot, State: "submitting"}
	l.tasks[key] = t
	return t, true, nil
}
func (l *localOfficialSeedanceLedger) GetOfficialSeedanceByPrincipal(_ context.Context, uid, kid int64, id string) (*service.GlobalAIOPCV2Task, error) {
	for _, t := range l.tasks {
		if t.UserID == uid && t.APIKeyID == kid && service.GlobalAIOPCV2OfficialSeedancePublicID(t) == id {
			return t, nil
		}
	}
	return nil, sql.ErrNoRows
}
func (l *localOfficialSeedanceLedger) GetByPrincipal(_ context.Context, uid, kid int64, id string) (*service.GlobalAIOPCV2Task, error) {
	for _, t := range l.tasks {
		if t.UserID == uid && t.APIKeyID == kid && t.TaskID == id && !t.Snapshot.OfficialSeedance {
			return t, nil
		}
	}
	return nil, sql.ErrNoRows
}
func (l *localOfficialSeedanceLedger) Bind(_ context.Context, id, _ int64, taskID string) error {
	for _, t := range l.tasks {
		if t.ID == id {
			t.TaskID, t.State = taskID, "polling"
			return nil
		}
	}
	return sql.ErrNoRows
}
func (l *localOfficialSeedanceLedger) MarkUnknown(_ context.Context, id int64) error {
	l.unknown = true
	for _, t := range l.tasks {
		if t.ID == id {
			t.State = "unknown"
			return nil
		}
	}
	return sql.ErrNoRows
}
func (l *localOfficialSeedanceLedger) Observe(_ context.Context, id, _ int64, _ string, terminal service.GlobalAIOPCV2Terminal) (*service.GlobalAIOPCV2Task, error) {
	for _, t := range l.tasks {
		if t.ID == id {
			t.Amount = terminal.Amount
			if terminal.Status == "succeeded" {
				if cost, err := t.Snapshot.Charge(*terminal.Amount); err == nil {
					t.ChargedCost, t.State = &cost, "settled"
				}
			} else {
				t.State = "refunded"
				zero := "0"
				t.ChargedCost = &zero
			}
			return t, nil
		}
	}
	return nil, sql.ErrNoRows
}

type localArkTasks struct {
	service.OpenAIVideoTaskRepository // unexpected APIMart reservation calls must fail this test
	task                              *service.OpenAIVideoTask
}

func (s *localArkTasks) UpsertSubmitted(_ context.Context, in *service.OpenAIVideoTaskUpsertInput) (*service.OpenAIVideoTask, error) {
	s.task = &service.OpenAIVideoTask{TaskID: in.TaskID, Provider: in.Provider, AccountID: in.AccountID, APIKeyID: in.APIKeyID, UserID: in.UserID, GroupID: in.GroupID, Status: in.Status, BillingStatus: service.OpenAIVideoTaskBillingPending, BillingModel: in.BillingModel, Model: in.Model, OriginalModel: in.OriginalModel, UpstreamModel: in.UpstreamModel, ChannelID: in.ChannelID, RequestPayloadHash: in.RequestPayloadHash, SubmitResponse: in.SubmitResponse, CreatedAt: time.Now()}
	return s.task, nil
}
func (s *localArkTasks) GetByTaskID(_ context.Context, provider, id string) (*service.OpenAIVideoTask, error) {
	if s.task == nil || s.task.TaskID != id || s.task.Provider != provider {
		return nil, sql.ErrNoRows
	}
	return s.task, nil
}
func (s *localArkTasks) UpdateStatus(_ context.Context, in *service.OpenAIVideoTaskStatusUpdate) (*service.OpenAIVideoTask, error) {
	if in.SettlementRequestID != "" {
		s.task.BillingStatus = service.OpenAIVideoTaskBillingCharged
	} else {
		now := time.Now()
		s.task.CompletedAt = &now
		s.task.Status = in.Status
		s.task.BillingStatus = in.BillingStatus
		s.task.LastStatusResponse = in.LastStatusResponse
	}
	return s.task, nil
}

func TestOfficialSeedanceHandlerLocalLifecycle(t *testing.T) {
	const publicModel = "doubao-seedance-2-5-260628"
	const upstreamModel = "sd_2.5_discount_v1"
	const vendorID = "local-official-task"
	const root = service.SeedanceTasksPath
	const upstreamRoot = service.GlobalAIOPCV2TasksPath
	var posts, gets atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-official" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST " + upstreamRoot:
			posts.Add(1)
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != upstreamModel || body["prompt"] != "waves" || body["resolution"] != "720p" || body["duration"] != float64(4) {
				http.Error(w, "bad translated request", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"id":"local-official-task","status":"queued","amount":10,"purchase_cost":9}`)
		case "GET " + upstreamRoot + "/" + vendorID:
			n := gets.Add(1)
			if n == 1 {
				_, _ = io.WriteString(w, `{"id":"local-official-task","status":"processing","amount":10}`)
			} else {
				_, _ = io.WriteString(w, `{"id":"local-official-task","task_id":"private-vendor-id","status":"completed","amount":"10","result_url":"https://cdn.example/video.mp4","cost":9}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()

	gid := int64(101)
	group := &service.Group{ID: gid, Hydrated: true, Platform: service.PlatformOpenAI, Status: service.StatusActive, AllowImageGeneration: true, RoutingScope: service.GroupRoutingScopeVideo, ModelMatchPatterns: []string{publicModel}}
	key := &service.APIKey{ID: 31, UserID: 71, User: &service.User{ID: 71, Status: service.StatusActive}, GroupID: &gid, Group: group}
	account := service.Account{ID: 41, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{gid}, Credentials: map[string]any{"base_url": mock.URL, "api_key": "local-official", "model_mapping": map[string]any{publicModel: upstreamModel}}, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true}}
	ref := false
	sku := service.GlobalAIOPCV2SKU{SKU: "local-720p-nvid", Revision: "catalog-rev", ModelKey: upstreamModel, ChildModelKey: "sd_2.5_discount_nvid", BillingUnit: "TIME_TOKEN_BASED", UnitPrice: "3", PriceDisplay: "6.3折", InputTokenPrice: "1", OutputTokenPrice: "1", Resolution: "720p", HasReferenceVideo: &ref, Configured: true}
	for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(&account, []service.GlobalAIOPCV2SKU{sku}) {
		account.Extra[k] = v
	}
	catalog, err := service.ReadGlobalAIOPCV2Catalog(&account, func() (string, error) { return "1.20", nil })
	require.NoError(t, err)
	batch := service.GlobalAIOPCV2OfficialBatchRequest{CatalogRevision: catalog.CatalogRevision, Items: []service.GlobalAIOPCV2OfficialSelection{{SKU: sku.SKU, SKURevision: sku.Revision}}}
	preview, err := service.PreviewGlobalAIOPCV2Official(&account, batch, func() (string, error) { return "1.20", nil })
	require.NoError(t, err)
	batch.PreviewVersion = preview.PreviewVersion
	confirmed, err := service.NewGlobalAIOPCV2OfficialConfirmUpdate(&account, batch, func() (string, error) { return "1.20", nil })
	require.NoError(t, err)
	account.Extra[service.GlobalAIOPCV2OfficialExtraKey] = confirmed[service.GlobalAIOPCV2OfficialExtraKey]

	// An earlier account offering only 1080p must not hide the 720p account.
	other := account
	other.ID++
	other.Extra = map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true}
	otherSKU := sku
	otherSKU.SKU, otherSKU.Resolution = "local-1080p-nvid", "1080p"
	for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(&other, []service.GlobalAIOPCV2SKU{otherSKU}) {
		other.Extra[k] = v
	}
	otherCatalog, err := service.ReadGlobalAIOPCV2Catalog(&other, nil)
	require.NoError(t, err)
	batch.CatalogRevision, batch.Items[0].SKU, batch.PreviewVersion = otherCatalog.CatalogRevision, otherSKU.SKU, ""
	preview, err = service.PreviewGlobalAIOPCV2Official(&other, batch, func() (string, error) { return "1.20", nil })
	require.NoError(t, err)
	batch.PreviewVersion = preview.PreviewVersion
	confirmed, err = service.NewGlobalAIOPCV2OfficialConfirmUpdate(&other, batch, func() (string, error) { return "1.20", nil })
	require.NoError(t, err)
	other.Extra[service.GlobalAIOPCV2OfficialExtraKey] = confirmed[service.GlobalAIOPCV2OfficialExtraKey]
	repo := &featureSizeHandlerRepo{openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{other, account}}}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	conc := service.NewConcurrencyService(nil)
	billing := service.NewBillingCacheService(localV2BillingCache{}, nil, nil, nil, nil, nil, cfg)
	t.Cleanup(billing.Stop)
	settings := service.NewSettingService(&localV2PricingStore{modelMarketSettingRepoStub: modelMarketSettingRepoStub{values: map[string]string{"globalaiopc_v2_seedance_official_multiplier": "1.20"}}}, cfg)
	gateway := service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, conc, service.NewBillingService(cfg, nil), nil, billing, localArkHTTP{server: mock}, &service.DeferredService{}, nil, nil, nil, nil, nil, settings, nil)
	ledger := newLocalOfficialSeedanceLedger()
	h := &OpenAIGatewayHandler{gatewayService: gateway, v2Ledger: ledger, billingCacheService: billing, concurrencyHelper: NewConcurrencyHelper(conc, SSEPingFormatNone, time.Second), apiKeyService: &service.APIKeyService{}, cfg: cfg}
	body := `{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"waves"}]}`
	call := func(k *service.APIKey, method, id, idem, requestBody string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		path := root
		if id != "" {
			path += "/" + id
			c.Params = gin.Params{{Key: "task_id", Value: id}}
		}
		c.Request = httptest.NewRequest(method, path, strings.NewReader(requestBody))
		c.Request.Header.Set("Content-Type", "application/json")
		if idem != "" {
			c.Request.Header.Set("Idempotency-Key", idem)
		}
		middleware.SetAPIKeyContext(c, k)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: k.UserID})
		h.SeedanceTasks(c)
		return w
	}
	for _, invalid := range []struct {
		field  string
		status int
	}{
		{`"duration":31`, 400},
		{`"unknown_option":true`, 400},
		{`"resolution":"4k"`, 422},
	} {
		request := strings.Replace(body, `{`, `{`+invalid.field+`,`, 1)
		w := call(key, http.MethodPost, "", "", request)
		require.Equal(t, invalid.status, w.Code, w.Body.String())
	}
	require.Empty(t, ledger.tasks)
	require.Zero(t, posts.Load())
	created := call(key, http.MethodPost, "", "", body)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var createdJSON map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &createdJSON))
	publicID, ok := createdJSON["id"].(string)
	require.True(t, ok)
	require.True(t, service.IsGlobalAIOPCV2OfficialSeedancePublicID(publicID))
	require.Len(t, createdJSON, 1)
	require.Equal(t, root+"/"+publicID, created.Header().Get("Content-Location"))
	replay := call(key, http.MethodPost, "", "", body)
	require.Equal(t, http.StatusOK, replay.Code, replay.Body.String())
	require.JSONEq(t, `{"id":"`+publicID+`"}`, replay.Body.String())
	require.Equal(t, "true", replay.Header().Get("Idempotency-Replayed"))
	require.EqualValues(t, 1, posts.Load())
	poll := call(key, http.MethodGet, publicID, "", "")
	require.Equal(t, http.StatusOK, poll.Code, poll.Body.String())
	require.JSONEq(t, `{"id":"`+publicID+`","model":"doubao-seedance-2-5-260628","status":"running"}`, poll.Body.String())
	completed := call(key, http.MethodGet, publicID, "", "")
	require.Equal(t, http.StatusOK, completed.Code, completed.Body.String())
	require.JSONEq(t, `{"id":"`+publicID+`","model":"doubao-seedance-2-5-260628","status":"succeeded","content":{"video_url":"https://cdn.example/video.mp4"}}`, completed.Body.String())
	require.NotContains(t, completed.Body.String(), "private-vendor-id")
	require.NotContains(t, completed.Body.String(), "amount")
	wrongKey := *key
	wrongKey.ID++
	before := gets.Load()
	require.Equal(t, http.StatusNotFound, call(&wrongKey, http.MethodGet, publicID, "", "").Code)
	require.Equal(t, before, gets.Load())
	wrongGroup := *key
	badGroup := *group
	badGroup.ID++
	wrongGroup.Group, wrongGroup.GroupID = &badGroup, &badGroup.ID
	require.Equal(t, http.StatusNotFound, call(&wrongGroup, http.MethodGet, publicID, "", "").Code)
	// The public adapter task is available to its original key's receipt only.
	task, err := ledger.GetOfficialSeedanceByPrincipal(context.Background(), key.UserID, key.ID, publicID)
	require.NoError(t, err)
	require.Equal(t, account.ID, task.AccountID)
	require.EqualValues(t, 4, task.Snapshot.DurationSeconds)
	require.Equal(t, "12", task.Snapshot.MaxCredits)
	require.Equal(t, "settled", task.State, "the status request must settle without a second observation")
	require.Equal(t, "12.00000000", *task.ChargedCost)
	receiptValue, err := gateway.VideoRetailReceipt(context.Background(), ledger, key, "3zapi", publicID)
	require.NoError(t, err)
	require.Equal(t, "settled", receiptValue.BillingStatus)
	require.Equal(t, "12", *receiptValue.ActualCost)
	require.Nil(t, receiptValue.Usage)
	require.EqualValues(t, 2, gets.Load())

	// A new explicit key creates a distinct order; a conflicting retry never posts.
	second := call(key, http.MethodPost, "", "new-order", body)
	require.Equal(t, http.StatusCreated, second.Code, second.Body.String())
	require.NotEqual(t, publicID, gjson.Get(second.Body.String(), "id").String())
	retry := call(key, http.MethodPost, "", "new-order", body)
	require.Equal(t, http.StatusOK, retry.Code)
	require.JSONEq(t, second.Body.String(), retry.Body.String())
	conflict := call(key, http.MethodPost, "", "new-order", strings.Replace(body, "waves", "rain", 1))
	require.Equal(t, http.StatusConflict, conflict.Code)
	require.EqualValues(t, 2, posts.Load())
}

func TestSeedanceHandlerLocalArkLifecycle(t *testing.T) {
	const id = "cgt-local-1"
	const body = `{"model":"video-alias","content":[{"type":"text","text":"waves"}],"generate_audio":true}`
	const root = "/api/v3/contents/generations/tasks"
	var calls, polls atomic.Int32
	ark := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer local-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == root:
			b, err := io.ReadAll(r.Body)
			if err != nil || gjson.GetBytes(b, "model").String() != "ep-local" || !gjson.GetBytes(b, "generate_audio").Bool() {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if code := gjson.GetBytes(b, "fixture_redirect").Int(); code == 307 || code == 308 {
				w.Header().Set("Location", "/redirected?purchase=7.65")
				w.Header().Set("X-Private-Price", "7.65")
				w.WriteHeader(int(code))
				_, _ = io.WriteString(w, `{"purchase":7.65}`)
				return
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"id":%q}`, id)
		case r.Method == http.MethodGet && r.URL.Path == root+"/"+id:
			status := "succeeded"
			if polls.Add(1) == 1 {
				status = "running"
			}
			fmt.Fprintf(w, `{"id":%q,"status":%q,"usage":{"completion_tokens":43},"content":{"video_url":"https://example.invalid/media"}}`, id, status)
		case r.Method == http.MethodDelete && r.URL.Path == root+"/"+id:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ark.Close()
	groupID := int64(100)
	price := 0.002
	group := &service.Group{ID: groupID, Hydrated: true, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: 1, AllowImageGeneration: true, ModelPricing: []service.ChannelModelPricing{{Models: []string{"ark-seedance-2.0-standard-720p-no-refvideo"}, BillingMode: service.BillingModeToken, OutputPrice: &price}}}
	key := &service.APIKey{ID: 3, UserID: 7, User: &service.User{ID: 7, Status: service.StatusActive}, GroupID: &groupID, Group: group}
	account := service.Account{ID: 4, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{groupID}, Credentials: map[string]any{"api_key": "local-key", "base_url": ark.URL, "model_mapping": map[string]any{"video-alias": "ep-local"}, "openai_capabilities": []string{"seedance"}}, Extra: map[string]any{"seedance_endpoint_models": map[string]any{"ep-local": "doubao-seedance-2-0-260128"}}}
	repo := &featureSizeHandlerRepo{openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{account}}}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	concurrency := service.NewConcurrencyService(nil)
	billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg)
	t.Cleanup(billing.Stop)
	logs := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 4)}
	gateway := service.NewOpenAIGatewayService(repo, logs, nil, nil, nil, nil, nil, cfg, nil, concurrency, service.NewBillingService(cfg, nil), nil, billing, localArkHTTP{server: ark, HTTPUpstream: repository.NewHTTPUpstream(cfg)}, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	tasks := &localArkTasks{}
	gateway.SetOpenAIVideoTaskRepository(tasks)
	h := &OpenAIGatewayHandler{gatewayService: gateway, billingCacheService: billing, concurrencyHelper: NewConcurrencyHelper(concurrency, SSEPingFormatNone, time.Second), apiKeyService: &service.APIKeyService{}, cfg: cfg}
	requestBody := body
	var pristine *service.APIKey // auth snapshot taken before the path-only route was applied
	call := func(k *service.APIKey, method, id, contentType string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		path := root
		if id != "" {
			path += "/" + id
			c.Params = gin.Params{{Key: "task_id", Value: id}}
		}
		c.Request = httptest.NewRequest(method, path, strings.NewReader(requestBody))
		c.Request.Header.Set("Content-Type", contentType)
		if pristine != nil {
			c.Set(string(middleware.ContextKeyAPIKeyFirstResponsePristine), pristine)
		}
		if k != nil {
			middleware.SetAPIKeyContext(c, k)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: k.UserID})
		}
		h.SeedanceTasks(c)
		return w
	}
	require.Equal(t, 401, call(nil, http.MethodPost, "", "application/json").Code)
	require.Equal(t, 415, call(key, http.MethodPost, "", "text/plain").Code)
	group.AllowImageGeneration = false
	require.Equal(t, 403, call(key, http.MethodPost, "", "application/json").Code)
	group.AllowImageGeneration = true
	configured := group.ModelPricing[0]
	for _, pricing := range []service.ChannelModelPricing{
		{Models: []string{"video-alias"}, OutputPrice: &price},
		{Models: []string{"ark-seedance-*"}, OutputPrice: &price},
		{Models: configured.Models, BillingMode: service.BillingModeVideo, OutputPrice: &price},
		{Models: configured.Models, BillingMode: service.BillingModeToken},
	} {
		group.ModelPricing[0] = pricing
		resp := call(key, http.MethodPost, "", "application/json")
		require.Equal(t, 503, resp.Code, resp.Body.String())
		require.Zero(t, calls.Load())
	}
	group.ModelPricing[0] = configured
	bindings := account.Extra["seedance_endpoint_models"].(map[string]any)
	for _, invalid := range []any{nil, "doubao-seedance-2-0-unverified", []string{"doubao-seedance-2-0-260128", "doubao-seedance-2-5-260628"}} {
		bindings["ep-local"] = invalid
		resp := call(key, http.MethodPost, "", "application/json")
		require.Equal(t, 400, resp.Code, resp.Body.String())
		require.Zero(t, calls.Load())
	}
	bindings["ep-local"] = "doubao-seedance-2-0-260128"
	for _, invalid := range []string{
		`{"model":"video-alias","content":[{"type":"text","text":"waves --rs 4k"}]}`,
		`{"model":"video-alias","resolution":"720p","content":[{"type":"text","text":"waves --rs 4k"}]}`,
		`{"model":"video-alias","content":[{"type":"draft_task","draft_task":{"id":"draft-local"}}]}`,
		`{"model":"video-alias","content":[{"type":"text","text":"waves"}],"draft":true}`,
		`{"model":"video-alias","content":[{"type":"text","text":"waves"}],"service_tier":"flex"}`,
		`{"model":"video-alias","content":[{"type":"video_url","video_url":{"url":"https://example.invalid/v.mp4"}}]}`,
		`{"model":"video-alias","content":[{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.invalid/v.mp4"}},{"type":"audio_url","role":"reference_audio","audio_url":{"url":42}}]}`,
		`{"model":"video-alias","content":[{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.invalid/v.mp4"}},{"type":"audio_url","role":"reference_audio"}]}`,
		`{"model":"ark-seedance-2.0-standard-720p-no-refvideo","content":[{"type":"text","text":"waves"}]}`,
	} {
		requestBody = invalid
		resp := call(key, http.MethodPost, "", "application/json")
		require.Equal(t, 400, resp.Code, resp.Body.String())
		require.Zero(t, calls.Load())
	}
	for _, field := range []string{`"callback_url":"https://fixture.invalid/hook"`, `"callback_url":null`, `"callbackURL":""`, `"call\u0062ack_url":"https://fixture.invalid/hook"`, `"callback_url":"","callback_url":"https://fixture.invalid/hook"`, `"webhook_url":"https://fixture.invalid/hook"`} {
		requestBody = strings.TrimSuffix(body, "}") + "," + field + "}"
		resp := call(key, http.MethodPost, "", "application/json")
		require.Equal(t, 400, resp.Code)
		require.Contains(t, resp.Body.String(), "poll the task ID")
		require.Zero(t, calls.Load())
	}
	requestBody = body
	require.Nil(t, tasks.task)
	// The path-only route matches video requests but not this model. POST must
	// fall back to the authenticated default, which has no explicit route.
	group.RoutingScope, group.ModelMatchPatterns = service.GroupRoutingScopeVideo, []string{"video-*"}
	other := *group
	other.ID++
	other.ModelMatchPatterns = []string{"another-model"}
	defaultKey := *key
	defaultKey.MultiGroupRouteGroups = []*service.Group{&other}
	defaultKey.MultiGroupRoutes = []domain.APIKeyMultiGroupRoute{{GroupID: other.ID, Enabled: true}}
	pathKey := defaultKey.ResolveForRequest(root, "")
	require.Equal(t, other.ID, *pathKey.GroupID)
	pristine = &defaultKey
	w := call(pathKey, http.MethodPost, "", "application/json; charset=utf-8")
	pristine = nil
	require.Equal(t, 201, w.Code, w.Body.String())
	require.JSONEq(t, `{"id":"cgt-local-1"}`, w.Body.String())
	require.Equal(t, "seedance:"+id, tasks.task.TaskID)
	require.Equal(t, "ep-local", tasks.task.UpstreamModel)
	require.Equal(t, service.OpenAIVideoTaskProviderArk, tasks.task.Provider)
	require.Len(t, logs.created, 0)
	wrongKey := *key
	wrongKey.ID++
	wrongUser := *key
	wrongUser.UserID++
	wrongUser.User = &service.User{ID: wrongUser.UserID}
	otherGroup := *group
	otherGroup.ID++
	wrongGroup := *key
	wrongGroup.Group = &otherGroup
	wrongGroup.GroupID = &otherGroup.ID
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		for _, k := range []*service.APIKey{&wrongKey, &wrongUser, &wrongGroup} {
			require.Equal(t, 404, call(k, method, id, "").Code)
		}
		require.Equal(t, 404, call(key, method, "unknown", "").Code)
	}
	require.EqualValues(t, 1, calls.Load())
	// Authentication can initially pick a different group for a bodyless poll.
	// Recover the creation group only while its route still authorizes this key.
	multi := wrongGroup
	videoGroup := *group
	videoGroup.Hydrated = true
	videoGroup.RoutingScope = service.GroupRoutingScopeVideo
	videoGroup.ModelMatchPatterns = []string{"video-*"}
	multi.MultiGroupRouteGroups = []*service.Group{&videoGroup}
	multi.MultiGroupRoutes = []domain.APIKeyMultiGroupRoute{{GroupID: groupID, Enabled: true, ModelPatterns: []string{"video-*"}}}
	pristine = &multi
	w = call(&multi, http.MethodGet, id, "")
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "running")
	multi.MultiGroupRoutes[0].Enabled = false
	require.Equal(t, 404, call(&multi, http.MethodDelete, id, "").Code)
	// A temporary group's ID alone cannot authorize fallback. Only the
	// pristine key's default (or an eligible explicit route) can do so.
	unlisted := defaultKey
	unlisted.Group, unlisted.GroupID = &other, &other.ID
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		pristine = nil
		require.Equal(t, 401, call(pathKey, method, id, "").Code)
		pristine = &wrongKey
		require.Equal(t, 401, call(pathKey, method, id, "").Code)
		pristine = &unlisted
		require.Equal(t, 404, call(&defaultKey, method, id, "").Code)
	}
	require.EqualValues(t, 2, calls.Load())
	require.Len(t, logs.created, 0)
	// Even if another group now matches the model, don't reselect it.
	other.ModelMatchPatterns = []string{"video-*"}
	pristine = &defaultKey
	for i := 0; i < 2; i++ {
		w = call(pathKey, http.MethodGet, id, "")
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), "example.invalid/media")
	}
	require.Len(t, logs.created, 1)
	log := <-logs.created
	require.Equal(t, "seedance:"+id, log.RequestID)
	require.Equal(t, 43, log.OutputTokens)
	require.InDelta(t, 0.086, log.TotalCost, 1e-9)
	w = call(pathKey, http.MethodDelete, id, "")
	pristine = nil
	require.Equal(t, groupID, *defaultKey.GroupID)
	require.Equal(t, other.ID, *pathKey.GroupID)
	require.Equal(t, 204, w.Code, w.Body.String())
	require.Empty(t, w.Body.String())
	require.Len(t, logs.created, 0)
	require.EqualValues(t, 5, calls.Load())
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		before := calls.Load()
		requestBody = fmt.Sprintf(`%s,"fixture_redirect":%d}`, strings.TrimSuffix(body, "}"), code)
		w = call(key, http.MethodPost, "", "application/json")
		require.Equal(t, http.StatusBadGateway, w.Code)
		require.JSONEq(t, `{"error":{"code":"upstream_error","message":"Failed to process Seedance task"}}`, w.Body.String())
		require.Empty(t, w.Header().Get("Location"))
		require.Empty(t, w.Header().Get("X-Private-Price"))
		require.Equal(t, before+1, calls.Load(), "redirect target must receive no request")
	}
}
