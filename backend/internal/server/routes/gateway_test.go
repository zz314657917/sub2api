package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newGatewayRoutesTestRouter(platforms ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	platform := service.PlatformOpenAI
	if len(platforms) > 0 && strings.TrimSpace(platforms[0]) != "" {
		platform = strings.TrimSpace(platforms[0])
	}
	openAIGatewayHandler := &handler.OpenAIGatewayHandler{}
	asyncImageHandler := handler.NewAsyncImageHandler(service.NewImageTaskService(nil), openAIGatewayHandler)

	RegisterGatewayRoutes(
		router,
		&handler.Handlers{
			Gateway:       &handler.GatewayHandler{},
			OpenAIGateway: openAIGatewayHandler,
			AsyncImage:    asyncImageHandler,
		},
		servermiddleware.APIKeyAuthMiddleware(func(c *gin.Context) {
			groupID := int64(1)
			c.Set(string(servermiddleware.ContextKeyAPIKey), &service.APIKey{
				GroupID: &groupID,
				Group: &service.Group{
					Platform:              platform,
					AllowMessagesDispatch: true,
				},
			})
			c.Set(string(servermiddleware.ContextKeyUser), servermiddleware.AuthSubject{UserID: 1, Concurrency: 1})
			c.Next()
		}),
		nil,
		nil,
		nil,
		nil,
		&config.Config{
			Gateway: config.GatewayConfig{MaxBodySize: 1024 * 1024},
		},
	)

	return router
}

type retailRouteKeys struct {
	service.APIKeyRepository
	key service.APIKey
}

func (r retailRouteKeys) GetByKeyForAuth(_ context.Context, token string) (*service.APIKey, error) {
	if token != "test-retail-bearer" {
		return nil, service.ErrAPIKeyNotFound
	}
	k := r.key
	return &k, nil
}

type retailRouteGroups struct {
	service.GroupRepository
	group *service.Group
	reads atomic.Int32
	fail  atomic.Bool
}

func (r *retailRouteGroups) GetByIDLite(_ context.Context, id int64) (*service.Group, error) {
	r.reads.Add(1)
	if r.fail.Load() {
		return nil, errors.New("private group storage error")
	}
	if r.group.ID != id {
		return nil, service.ErrGroupNotFound
	}
	return r.group, nil
}

type retailRouteChannels struct {
	service.ChannelRepository
	channel service.Channel
}

func (r retailRouteChannels) ListAll(context.Context) ([]service.Channel, error) {
	return []service.Channel{r.channel}, nil
}
func (r retailRouteChannels) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{7: service.PlatformOpenAI}, nil
}

type retailRouteAccounts struct {
	service.AccountRepository
	account service.Account
}

func (r retailRouteAccounts) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]service.Account, error) {
	return []service.Account{r.account}, nil
}

func (r retailRouteAccounts) ListAllByGroup(context.Context, int64) ([]service.Account, error) {
	return []service.Account{r.account}, nil
}

type officialRetailSettings struct{ service.SettingRepository }

func (officialRetailSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{"globalaiopc_v2_seedance_official_multiplier": "1.20"}, nil
}

type officialRetailAdmission struct{ service.GlobalAIOPCV2Ledger }

func (officialRetailAdmission) AllowsVideoRetailV2(_ context.Context, user, key, group, account int64) (bool, error) {
	return user == 2 && key == 3 && group == 7 && account == 9, nil
}

func TestVideoRetailOfficialBearerPriceAfterConfirmation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const model = "doubao-seedance-2-5-260628"
	g := &service.Group{ID: 7, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 3,
		AllowImageGeneration: true, RoutingScope: service.GroupRoutingScopeVideo, SubscriptionType: "standard"}
	key := service.APIKey{ID: 3, UserID: 2, User: &service.User{ID: 2, Status: service.StatusActive}, Status: service.StatusActive, Group: g, GroupID: &g.ID}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	keys := service.NewAPIKeyService(retailRouteKeys{key: key}, nil, &retailRouteGroups{group: g}, nil, nil, nil, cfg)
	a := service.Account{ID: 9, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
		GroupIDs: []int64{g.ID}, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true},
		Credentials: map[string]any{"api_key": "fake-local", "base_url": "https://mock.invalid", "model_mapping": map[string]any{model: model}}}
	ref := false
	sku := service.GlobalAIOPCV2SKU{SKU: "sd_2.5_discount_nvid.resolution_720p", Revision: "local", ModelKey: "sd_2.5_discount_v1", ChildModelKey: "sd_2.5_discount_nvid",
		Resolution: "720p", HasReferenceVideo: &ref, BillingUnit: "TIME_TOKEN_BASED", Configured: true, UnitPrice: "1.5", InputTokenPrice: "44.1", OutputTokenPrice: "44.1"}
	unsold := sku
	unsold.SKU, unsold.Resolution = "sd_2.5_discount_nvid.resolution_1080p", "1080p"
	for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(&a, []service.GlobalAIOPCV2SKU{sku, unsold}) {
		a.Extra[k] = v
	}
	settings := service.NewSettingService(officialRetailSettings{}, cfg)
	s := service.NewOpenAIGatewayService(retailRouteAccounts{account: a}, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, settings, nil)
	h := handler.ProvideOpenAIGatewayHandler(s, nil, nil, nil, keys, nil, nil, nil, cfg, nil, nil, officialRetailAdmission{})
	router := gin.New()
	RegisterGatewayRoutes(router, &handler.Handlers{OpenAIGateway: h, Gateway: &handler.GatewayHandler{}}, servermiddleware.NewAPIKeyAuthMiddleware(keys, nil, cfg), keys, nil, nil, nil, cfg)
	prices := func() string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, servermiddleware.VideoRetailPricesPath, nil)
		req.Header.Set("Authorization", "Bearer test-retail-bearer")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		for _, private := range []string{"fake-local", "sd_2.5_discount", "44.1", "multiplier", "max_credits"} {
			require.NotContains(t, w.Body.String(), private)
		}
		return w.Body.String()
	}
	require.NotContains(t, prices(), `"pricing_mode":"actual_credits"`)
	catalog, err := service.ReadGlobalAIOPCV2Catalog(&a, nil)
	require.NoError(t, err)
	batch := service.GlobalAIOPCV2OfficialBatchRequest{CatalogRevision: catalog.CatalogRevision,
		Items: []service.GlobalAIOPCV2OfficialSelection{{SKU: sku.SKU, SKURevision: sku.Revision, MaxCredits: "20"}}}
	multiplier := service.NewGlobalAIOPCV2OfficialMultiplier(context.Background(), settings)
	preview, err := service.PreviewGlobalAIOPCV2Official(&a, batch, multiplier)
	require.NoError(t, err)
	batch.PreviewVersion = preview.PreviewVersion
	update, err := service.NewGlobalAIOPCV2OfficialConfirmUpdate(&a, batch, multiplier)
	require.NoError(t, err)
	for k, v := range update {
		a.Extra[k] = v
	}
	var response struct {
		Items []json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(prices()), &response))
	require.Len(t, response.Items, 1)
	require.JSONEq(t, `{"provider":"3zapi","model":"doubao-seedance-2-5-260628","resolution":"720p","has_reference_video":false,"billing_unit":"million_total_tokens","pricing_mode":"actual_credits","unit_price":"52.92","quote_status":"quoted"}`, string(response.Items[0]))
}

func TestVideoRetailArkBearerGroupPriceMatchesNativeFreeze(t *testing.T) {
	gin.SetMode(gin.TestMode)
	row := func(res, suffix string, price float64) service.ChannelModelPricing {
		return service.ChannelModelPricing{Platform: service.PlatformOpenAI, Models: []string{"ark-seedance-2.0-standard-" + res + "-" + suffix}, OutputPrice: &price}
	}
	g := &service.Group{ID: 7, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 1.5, AllowImageGeneration: true, ModelPricing: []service.ChannelModelPricing{row("720p", "refvideo", 0.0000144), row("720p", "no-refvideo", 0)}}
	groups := &retailRouteGroups{group: g}
	key := service.APIKey{ID: 3, UserID: 2, User: &service.User{ID: 2, Status: service.StatusActive}, Status: service.StatusActive, Group: g, GroupID: &g.ID}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	keys := service.NewAPIKeyService(retailRouteKeys{key: key}, nil, groups, nil, nil, nil, cfg)
	ch := service.NewChannelService(retailRouteChannels{channel: service.Channel{ID: 6, Status: service.StatusActive, GroupIDs: []int64{7}, ModelPricing: []service.ChannelModelPricing{row("720p", "refvideo", 0.00005), row("720p", "no-refvideo", 0.00006), row("1080p", "refvideo", 0.000005)}}}, groups, nil, nil)
	a := service.Account{ID: 9, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Credentials: map[string]any{"api_key": "synthetic", "base_url": "https://example.invalid/api/v3", "openai_capabilities": []string{"seedance"}, "model_mapping": map[string]any{"video": "ep-seedance"}}, Extra: map[string]any{"seedance_endpoint_models": map[string]any{"ep-seedance": "doubao-seedance-2-0-260128"}}}
	s := service.NewOpenAIGatewayService(retailRouteAccounts{account: a}, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, ch, nil, nil, nil)
	h := handler.ProvideOpenAIGatewayHandler(s, nil, nil, nil, keys, nil, nil, nil, cfg, nil, nil, nil)
	router := gin.New()
	RegisterGatewayRoutes(router, &handler.Handlers{OpenAIGateway: h, Gateway: &handler.GatewayHandler{}}, servermiddleware.NewAPIKeyAuthMiddleware(keys, nil, cfg), keys, nil, nil, nil, cfg)
	server := httptest.NewServer(router)
	defer server.Close()
	get := func() *http.Response {
		req, err := http.NewRequest(http.MethodGet, server.URL+servermiddleware.VideoRetailPricesPath, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer test-retail-bearer")
		resp, err := server.Client().Do(req)
		require.NoError(t, err)
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		return resp
	}
	resp := get()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var pricing service.VideoRetailPrices
	err := json.NewDecoder(resp.Body).Decode(&pricing)
	resp.Body.Close()
	require.NoError(t, err)
	require.EqualValues(t, 1, groups.reads.Load())
	authed, err := keys.GetByKey(context.Background(), "test-retail-bearer")
	require.NoError(t, err)
	require.Empty(t, authed.Group.ModelPricing)
	type spec struct {
		res string
		ref bool
	}
	want := map[spec]struct {
		amount string
		value  float64
	}{{"720p", true}: {"21.6", 21.6}, {"720p", false}: {"0", 0}, {"1080p", true}: {"7.5", 7.5}}
	for _, item := range pricing.Items {
		dim := spec{item.Resolution, item.HasReferenceVideo}
		expected, ok := want[dim]
		if !ok {
			require.Nil(t, item.UnitPrice)
			continue
		}
		require.Equal(t, "video", item.Model)
		require.NotNil(t, item.UnitPrice)
		require.Equal(t, expected.amount, *item.UnitPrice)
		frozen, err := s.PrepareSeedanceCreate(context.Background(), &a, authed, []byte(`{}`), service.SeedanceRequestInfo{Model: item.Model, Resolution: item.Resolution, HasReferenceVideo: item.HasReferenceVideo}, service.ChannelMappingResult{}, time.Now())
		require.NoError(t, err)
		require.InDelta(t, expected.value, frozen.Quote().OutputPricePerToken*1e6, 1e-12)
		delete(want, dim)
	}
	require.Empty(t, want)
	groups.fail.Store(true)
	resp = get()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.NotContains(t, string(b), "private group storage error")
}

func TestGlobalAIOPCV2PublicRouteSurface(t *testing.T) {
	router := newGatewayRoutesTestRouter()
	root := service.GlobalAIOPCV2TasksPath
	for _, tc := range []struct {
		method, path string
		code         int
	}{{"POST", root, 401}, {"GET", root + "/mcp-1", 401}, {"GET", root, 404}, {"DELETE", root + "/mcp-1", 404}, {"POST", root + "/mcp-1", 404}} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, tc.code, w.Code, tc.method+" "+tc.path)
	}
	require.Equal(t, root, handler.NormalizeInboundEndpoint(root+"/mcp-1"))
	require.Equal(t, root, handler.DeriveUpstreamEndpoint(root, root+"/mcp-1", service.PlatformOpenAI))
	require.Equal(t, service.GroupRoutingScopeVideo, service.RoutingScopeForRequest(root, "Future-Model", false))
}

func TestGatewayRoutesSeedanceNativeAliases(t *testing.T) {
	router := newGatewayRoutesTestRouter()
	for _, prefix := range []string{"/api/v3", "/v3", "/v1", ""} {
		root := prefix + "/contents/generations/tasks"
		for _, tc := range []struct {
			method, path string
			registered   bool
		}{
			{http.MethodPost, root, true}, {http.MethodGet, root + "/task-1", true}, {http.MethodDelete, root + "/task-1", true},
			{http.MethodGet, root, false}, {http.MethodDelete, root, false}, {http.MethodPost, root + "/task-1", false},
		} {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if tc.registered {
				require.Equal(t, http.StatusUnauthorized, w.Code, tc.method+" "+tc.path)
				require.Equal(t, handler.EndpointSeedanceTasks, handler.NormalizeInboundEndpoint(tc.path))
				require.Equal(t, handler.EndpointSeedanceTasks, handler.DeriveUpstreamEndpoint(handler.EndpointSeedanceTasks, tc.path, service.PlatformOpenAI))
			} else {
				require.Equal(t, http.StatusNotFound, w.Code, tc.method+" "+tc.path)
			}
		}
	}
	require.Equal(t, handler.EndpointTasks, handler.NormalizeInboundEndpoint("/v1/tasks/task-1"))
}

func TestGatewayRoutesOpenAIResponsesCompactPathIsRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter()

	for _, path := range []string{
		"/v1/responses/compact",
		"/responses/compact",
		"/backend-api/codex/responses",
		"/backend-api/codex/responses/compact",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"gpt-5"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)
		require.NotEqual(t, http.StatusNotFound, w.Code, "path=%s should hit OpenAI responses handler", path)
	}
}

func TestGatewayRoutesResponsesSubpathRejectsNonConformingSubpaths(t *testing.T) {
	router := newGatewayRoutesTestRouter()

	paths := []string{
		"/v1/responses/../../x/y",
		"/v1/responses/..%2f..%2fx/y",
		"/v1/responses/%2e%2e/%2e%2e/x",
		"/responses/%2e%2e%2fx",
		"/backend-api/codex/responses/..%2f..%2fx",
		`/v1/responses/..\..\x`,
		"/v1/responses/%3fa=b",
		"/v1/responses/x%23frag",
		"/v1/responses/compact%2f..",
		"/v1/responses/compact%20",
		"/v1/responses/" + strings.Repeat("a", 129),
		"/v1/responses/a/b/c/d/e/f/g/h/i",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"gpt-5"}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)
			require.Equal(t, http.StatusNotFound, w.Code, "path=%s must be rejected at the edge", path)
			require.Contains(t, w.Body.String(), "Unsupported responses subpath", "path=%s", path)
		})
	}
}

func TestGatewayRoutesOpenAIImagesPathsAreRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter()

	for _, path := range []string{
		"/v1/images/generations",
		"/v1/images/edits",
		"/v1/midjourney/generations",
		"/images/generations",
		"/images/edits",
		"/midjourney/generations",
	} {
		model := "gpt-image-2"
		if strings.Contains(path, "midjourney") {
			model = "midjourney"
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"`+model+`","prompt":"draw a cat"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)
		require.NotEqual(t, http.StatusNotFound, w.Code, "path=%s should hit OpenAI images handler", path)
	}
}

func TestGatewayRoutesAsyncImagePathsAreRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter()
	routes := make(map[string]bool)
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	for _, route := range []string{
		"POST /v1/images/generations/async",
		"POST /v1/images/edits/async",
		"GET /v1/images/tasks/:task_id",
		"POST /images/generations/async",
		"POST /images/edits/async",
		"GET /images/tasks/:task_id",
	} {
		require.True(t, routes[route], "missing route %s", route)
	}
}

func TestResolveAPIKeyRouteForJSONModelReadsMultipartImageModel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("model", "gpt-image-2"))
	require.NoError(t, writer.WriteField("prompt", "edit this image"))
	part, err := writer.CreateFormFile("image", "input.png")
	require.NoError(t, err)
	_, err = io.WriteString(part, "png")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	defaultGroupID := int64(1)
	imageGroupID := int64(2)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(body.Bytes()))
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	c.Set(string(servermiddleware.ContextKeyAPIKey), &service.APIKey{
		GroupID: &defaultGroupID,
		Group: &service.Group{
			ID:       defaultGroupID,
			Platform: service.PlatformOpenAI,
			Status:   service.StatusActive,
			Hydrated: true,
		},
		MultiGroupRouteGroups: []*service.Group{
			{
				ID:                   imageGroupID,
				Platform:             service.PlatformOpenAI,
				Status:               service.StatusActive,
				RoutingScope:         service.GroupRoutingScopeImage,
				AllowImageGeneration: true,
				ModelMatchPatterns:   []string{"gpt-image-*"},
				Hydrated:             true,
			},
		},
		MultiGroupRoutes: []domain.APIKeyMultiGroupRoute{
			{GroupID: imageGroupID, Priority: 1, Weight: 1, Enabled: true, ImageOnly: true},
		},
	})

	ok := resolveAPIKeyRouteForJSONModel(c, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{}), "/v1/images/edits", true)

	require.True(t, ok)
	resolved, exists := servermiddleware.GetAPIKeyFromContext(c)
	require.True(t, exists)
	require.NotNil(t, resolved.Group)
	require.Equal(t, imageGroupID, *resolved.GroupID)
}

func TestGatewayRoutesOpenAIVideosPathsAreRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter()

	req := httptest.NewRequest(http.MethodPost, "/v1/videos/generations", strings.NewReader(`{"model":"doubao-seedance-2.0","prompt":"make a video"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusNotFound, w.Code)

	taskReq := httptest.NewRequest(http.MethodGet, "/v1/tasks/task_123?language=zh", nil)
	taskW := httptest.NewRecorder()

	router.ServeHTTP(taskW, taskReq)
	require.NotEqual(t, http.StatusNotFound, taskW.Code)
}

func TestGatewayRoutesGrokAllowsCLICompatibilityEntrypoints(t *testing.T) {
	router := newGatewayRoutesTestRouter(service.PlatformGrok)

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/v1/messages"},
		{http.MethodPost, "/v1/chat/completions"},
		{http.MethodPost, "/chat/completions"},
		{http.MethodGet, "/v1/responses"},
		{http.MethodGet, "/responses"},
		{http.MethodGet, "/backend-api/codex/responses"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"model":"grok"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)
		require.NotEqual(t, http.StatusNotFound, w.Code, "method=%s path=%s", tc.method, tc.path)
		require.NotContains(t, w.Body.String(), "not supported for Grok groups")
	}

	for _, path := range []string{
		"/v1/responses",
		"/responses",
		"/backend-api/codex/responses",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"grok","input":"hi"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)
		require.NotEqual(t, http.StatusNotFound, w.Code, "path=%s should still reach Responses handler", path)
	}
}

func TestGatewayRoutesGrokCountTokensIsRejectedAtPlatformGate(t *testing.T) {
	router := newGatewayRoutesTestRouter(service.PlatformGrok)

	req := httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", strings.NewReader(`{"model":"grok","messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), "Token counting is not supported for this platform")
}

func TestGatewayRoutesOpenAICountTokensPathIsRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter(service.PlatformOpenAI)

	req := httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", strings.NewReader(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestGatewayRoutesNonOpenAICountTokensPathStillRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter(service.PlatformAnthropic)

	req := httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusNotFound, w.Code)
}

func TestResolveAPIKeyRouteForJSONModelReroutesMessagesBeforeDispatch(t *testing.T) {
	gin.SetMode(gin.TestMode)

	defaultGroupID := int64(1)
	openAIGroupID := int64(2)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"gpt-5"}`))
	c.Set(string(servermiddleware.ContextKeyAPIKey), &service.APIKey{
		GroupID: &defaultGroupID,
		Group: &service.Group{
			ID:           defaultGroupID,
			Platform:     service.PlatformAnthropic,
			Status:       service.StatusActive,
			Hydrated:     true,
			RoutingScope: service.GroupRoutingScopeInference,
		},
		MultiGroupRouteGroups: []*service.Group{
			{
				ID:                    openAIGroupID,
				Platform:              service.PlatformOpenAI,
				Status:                service.StatusActive,
				Hydrated:              true,
				RoutingScope:          service.GroupRoutingScopeInference,
				ModelMatchPatterns:    []string{"gpt-*"},
				AllowMessagesDispatch: true,
			},
		},
		MultiGroupRoutes: []domain.APIKeyMultiGroupRoute{
			{
				GroupID:       openAIGroupID,
				Enabled:       true,
				Priority:      1,
				Weight:        1,
				ModelPatterns: []string{"gpt-*"},
			},
		},
	})

	ok := resolveAPIKeyRouteForJSONModel(c, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{}), "/v1/messages", false)

	require.True(t, ok)
	resolved, ok := servermiddleware.GetAPIKeyFromContext(c)
	require.True(t, ok)
	require.NotNil(t, resolved.Group)
	require.Equal(t, openAIGroupID, *resolved.GroupID)
	require.Equal(t, service.PlatformOpenAI, resolved.Group.Platform)
}

func TestResolveAPIKeyRouteForJSONModelReturnsFalseWhenResolvedGroupUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)

	groupID := int64(1)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5"}`))
	c.Set(string(servermiddleware.ContextKeyAPIKey), &service.APIKey{
		GroupID: &groupID,
		Group: &service.Group{
			ID:       groupID,
			Platform: service.PlatformOpenAI,
			Status:   service.StatusDisabled,
			Hydrated: true,
		},
		MultiGroupRoutes: []domain.APIKeyMultiGroupRoute{
			{GroupID: groupID, Enabled: true, Priority: 1, Weight: 1},
		},
	})

	ok := resolveAPIKeyRouteForJSONModel(c, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{}), "/v1/chat/completions", false)

	require.False(t, ok)
	require.True(t, c.IsAborted())
}

func TestResolveAPIKeyRouteForJSONModelEnforcesDeferredGroupBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)

	groupID := int64(1)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5"}`))
	c.Set(string(servermiddleware.ContextKeyDeferredGroupBilling), true)
	c.Set(string(servermiddleware.ContextKeyAPIKey), &service.APIKey{
		UserID:  9,
		GroupID: &groupID,
		User: &service.User{
			ID:      9,
			Balance: 0,
		},
		Group: &service.Group{
			ID:       groupID,
			Platform: service.PlatformOpenAI,
			Status:   service.StatusActive,
			Hydrated: true,
		},
		MultiGroupRoutes: []domain.APIKeyMultiGroupRoute{
			{GroupID: groupID, Enabled: true, Priority: 1, Weight: 1},
		},
	})

	ok := resolveAPIKeyRouteForJSONModel(c, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{}), "/v1/chat/completions", false)

	require.False(t, ok)
	require.True(t, c.IsAborted())
	require.Equal(t, http.StatusForbidden, c.Writer.Status())
}

func TestResolveAPIKeyRouteForJSONModel_GrokImageIntentPassiveNamespaceUsesTextRoute(t *testing.T) {
	c := newGrokImageIntentRoutingContext(`{"model":"grok-4.5","tools":[{"type":"namespace","name":"image_gen"}],"tool_choice":"auto"}`)

	ok := resolveAPIKeyRouteForJSONModel(c, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{}), "/v1/responses", false)

	require.True(t, ok)
	resolved, exists := servermiddleware.GetAPIKeyFromContext(c)
	require.True(t, exists)
	require.NotNil(t, resolved.Group)
	require.Equal(t, int64(3), *resolved.GroupID)
	require.Equal(t, service.PlatformGrok, resolved.Group.Platform)
}

func TestResolveAPIKeyRouteForJSONModel_GrokImageIntentExplicitSignalUsesImageRoute(t *testing.T) {
	c := newGrokImageIntentRoutingContext(`{"model":"grok-4.5","tools":[{"type":"namespace","name":"image_gen"}],"tool_choice":{"type":"namespace","name":"image_gen"}}`)

	ok := resolveAPIKeyRouteForJSONModel(c, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{}), "/v1/responses", false)

	require.True(t, ok)
	resolved, exists := servermiddleware.GetAPIKeyFromContext(c)
	require.True(t, exists)
	require.NotNil(t, resolved.Group)
	require.Equal(t, int64(2), *resolved.GroupID)
	require.Equal(t, service.PlatformOpenAI, resolved.Group.Platform)
}

func newGrokImageIntentRoutingContext(body string) *gin.Context {
	groupID := int64(1)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	c.Set(string(servermiddleware.ContextKeyAPIKey), &service.APIKey{
		GroupID: &groupID,
		Group: &service.Group{
			ID:           groupID,
			Platform:     service.PlatformGrok,
			Status:       service.StatusActive,
			Hydrated:     true,
			RoutingScope: service.GroupRoutingScopeInference,
		},
		MultiGroupRouteGroups: []*service.Group{
			{
				ID:                   2,
				Platform:             service.PlatformOpenAI,
				Status:               service.StatusActive,
				RoutingScope:         service.GroupRoutingScopeImage,
				ModelMatchPatterns:   []string{"grok-*"},
				AllowImageGeneration: true,
				Hydrated:             true,
			},
			{
				ID:                 3,
				Platform:           service.PlatformGrok,
				Status:             service.StatusActive,
				RoutingScope:       service.GroupRoutingScopeInference,
				ModelMatchPatterns: []string{"grok-*"},
				Hydrated:           true,
			},
		},
		MultiGroupRoutes: []domain.APIKeyMultiGroupRoute{
			{
				GroupID:       2,
				Enabled:       true,
				Priority:      1,
				Weight:        1,
				ImageOnly:     true,
				ModelPatterns: []string{"grok-*"},
			},
			{
				GroupID:       3,
				Enabled:       true,
				Priority:      2,
				Weight:        1,
				TextOnly:      true,
				ModelPatterns: []string{"grok-*"},
			},
		},
	})
	return c
}

func TestFeature20261108GatewayRoutesBindExactAsyncEngine(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	require.NoError(t, engine.SetTrustedProxies(nil))
	engine.RemoteIPHeaders = []string{"X-Task-IP"}
	async := handler.NewAsyncImageHandler(service.NewImageTaskService(nil), &handler.OpenAIGatewayHandler{})
	RegisterGatewayRoutes(engine, &handler.Handlers{Gateway: &handler.GatewayHandler{}, OpenAIGateway: &handler.OpenAIGatewayHandler{}, AsyncImage: async}, servermiddleware.APIKeyAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil, nil, nil, &config.Config{Gateway: config.GatewayConfig{MaxBodySize: 1024 * 1024}})
	// Same-engine initialization is idempotent; an unrelated ingress engine or
	// nil cannot replace the route registration's exact binding.
	require.NotPanics(t, func() { async.BindEngine(engine) })
	require.Panics(t, func() { async.BindEngine(gin.New()) })
	require.Panics(t, func() { async.BindEngine(nil) })
	require.NotPanics(t, func() { async.BindEngine(engine) })
}
