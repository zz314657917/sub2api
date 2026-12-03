package handler

import (
	"context"
	"database/sql"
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
