package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/gemini"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type geminiV027AccountRepo struct {
	service.AccountRepository
	byGroup map[int64][]service.Account
}

type geminiV027ModelsUpstream struct {
	service.HTTPUpstream
	status   int
	body     string
	requests []*http.Request
}

func (u *geminiV027ModelsUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.requests = append(u.requests, req)
	return &http.Response{StatusCode: u.status, Header: http.Header{"Content-Type": {"application/json"}, "X-Request-Id": {"native-id"}}, Body: io.NopCloser(strings.NewReader(u.body))}, nil
}

func (s *geminiV027AccountRepo) ListSchedulableByGroupIDAndPlatforms(_ context.Context, groupID int64, platforms []string) ([]service.Account, error) {
	allowed := make(map[string]struct{}, len(platforms))
	for _, platform := range platforms {
		allowed[platform] = struct{}{}
	}
	var accounts []service.Account
	for _, account := range s.byGroup[groupID] {
		if _, ok := allowed[account.Platform]; ok {
			accounts = append(accounts, account)
		}
	}
	return accounts, nil
}

func TestGeminiNativeModelsUsesDeclaredMappings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(505)
	repo := &geminiV027AccountRepo{byGroup: map[int64][]service.Account{groupID: {
		{ID: 1, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Credentials: map[string]any{"api_key": "fake", "model_mapping": map[string]any{"gemini-4-argon": "gemini-4-argon"}}},
		{ID: 2, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Credentials: map[string]any{"api_key": "fake", "model_mapping": map[string]any{"gemini-3.8-*": "gemini-3.8-flash"}}},
	}}}
	h := &GatewayHandler{geminiCompatService: service.NewGeminiMessagesCompatService(repo, nil, nil, nil, nil, nil, nil, nil, &config.Config{})}
	for _, tt := range []struct {
		model    string
		status   int
		contains string
	}{
		{"", http.StatusOK, "models/gemini-3.8-*"},
		{"gemini-3.8-flash", http.StatusOK, "models/gemini-3.8-flash"},
		{"gemini-4-argon", http.StatusOK, "models/gemini-4-argon"},
		{"gemini-4-argon-high", http.StatusNotFound, "models/gemini-4-argon-high is not found"},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1beta/models", nil)
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformGemini}})
		if tt.model == "" {
			c.Request.URL.RawQuery = "pageSize=1&pageToken=ignored-by-local-catalog"
			h.GeminiV1BetaListModels(c)
			require.Contains(t, rec.Body.String(), "models/gemini-4-argon")
		} else {
			c.Params = gin.Params{{Key: "model", Value: tt.model}}
			h.GeminiV1BetaGetModel(c)
		}
		require.Equal(t, tt.status, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), tt.contains)
	}
}

func TestV027GeminiModelListMixedOptOutAndGroupIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID, otherGroupID := int64(502), int64(503)
	repo := &geminiV027AccountRepo{byGroup: map[int64][]service.Account{
		groupID:      {{ID: 1, Platform: service.PlatformAntigravity, Status: service.StatusActive, Schedulable: true, Credentials: map[string]any{"model_mapping": map[string]any{"gemini-opted-out": "upstream"}}}},
		otherGroupID: {{ID: 2, Platform: service.PlatformAntigravity, Status: service.StatusActive, Schedulable: true, Extra: map[string]any{"mixed_scheduling": true}, Credentials: map[string]any{"model_mapping": map[string]any{"gemini-other-group": "upstream"}}}},
	}}
	compat := service.NewGeminiMessagesCompatService(repo, nil, nil, nil, nil, nil, nil, nil, &config.Config{})
	models, err := compat.AntigravityGeminiModelIDs(context.Background(), &groupID, true)
	require.NoError(t, err)
	require.Empty(t, models)
	models, err = compat.AntigravityGeminiModelIDs(context.Background(), &otherGroupID, true)
	require.NoError(t, err)
	require.Contains(t, models, "gemini-other-group")
}

func TestV027GeminiModelListPreservesNativeResponseAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(504)
	repo := &geminiV027AccountRepo{byGroup: map[int64][]service.Account{groupID: {{
		ID: 1, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "fake", "base_url": "https://example.test"},
	}}}}
	for _, tt := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, `{"models":[{"name":"models/gemini-native","inputTokenLimit":123}],"nextPageToken":"next"}`},
		{http.StatusTooManyRequests, `{"error":"rate limited"}`},
	} {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			upstream := &geminiV027ModelsUpstream{status: tt.status, body: tt.body}
			cfg := &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}}}
			h := &GatewayHandler{geminiCompatService: service.NewGeminiMessagesCompatService(repo, nil, nil, nil, nil, nil, upstream, nil, cfg)}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1beta/models", nil)
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformGemini}})
			h.GeminiV1BetaListModels(c)
			require.Equal(t, tt.status, rec.Code)
			if tt.status == http.StatusOK {
				require.Equal(t, "native-id", rec.Header().Get("X-Request-Id"))
				require.Contains(t, rec.Body.String(), `"inputTokenLimit":123`)
				require.Contains(t, rec.Body.String(), `"nextPageToken":"next"`)
			} else {
				require.JSONEq(t, tt.body, rec.Body.String())
			}
		})
	}
}

func TestGeminiModelListAIStudioPagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(525)
	const agModel = "models/gemini-local-custom"
	const cursor = " +/with spaces?&key=token-value%25#雪 "
	ai := service.Account{
		ID: 1, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "fixture-disabled-key", "base_url": "https://fixture.invalid/custom/?tenant=fixture"},
	}
	ag := service.Account{
		ID: 2, Platform: service.PlatformAntigravity, Status: service.StatusActive, Schedulable: true,
		Extra:       map[string]any{"mixed_scheduling": true},
		Credentials: map[string]any{"model_mapping": map[string]any{"gemini-local-custom": "upstream"}},
	}
	repo := &geminiV027AccountRepo{byGroup: map[int64][]service.Account{groupID: {ai, ag}}}
	upstream := &geminiV027ModelsUpstream{status: http.StatusOK}
	h := &GatewayHandler{geminiCompatService: service.NewGeminiMessagesCompatService(repo, nil, nil, nil, nil, nil, upstream, nil, &config.Config{})}
	request := func(rawQuery string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1beta/models?"+rawQuery, nil)
		c.Request.Header.Set("x-goog-api-key", "fixture-client-header-key")
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformGemini}})
		h.GeminiV1BetaListModels(c)
		return rec
	}

	firstBody, err := json.Marshal(map[string]any{
		"models":        []map[string]any{{"name": "models/gemini-native", "custom": true}},
		"nextPageToken": cursor,
	})
	require.NoError(t, err)
	upstream.body = string(firstBody)
	first := request("pageSize=2&key=fixture-client-key&access_token=fixture-client-token&extra=ignored")
	require.Equal(t, http.StatusOK, first.Code)
	require.Equal(t, "native-id", first.Header().Get("X-Request-Id"))
	require.Contains(t, first.Body.String(), agModel)
	require.Contains(t, first.Body.String(), `"custom":true`)
	var page struct{ NextPageToken string }
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &page))
	require.Equal(t, cursor, page.NextPageToken)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "/custom/v1beta/models", upstream.requests[0].URL.Path)
	require.Equal(t, url.Values{"tenant": {"fixture"}, "pageSize": {"2"}}, upstream.requests[0].URL.Query())
	require.Equal(t, "fixture-disabled-key", upstream.requests[0].Header.Get("x-goog-api-key"))

	upstream.body = `{"models":[{"name":"models/gemini-native-second"}]}`
	continuation := url.Values{"pageToken": {page.NextPageToken}, "pageSize": {"0"}, "key": {"fixture-client-key"}}
	second := request(continuation.Encode())
	require.Equal(t, http.StatusOK, second.Code)
	require.Equal(t, upstream.body, second.Body.String())
	require.Len(t, upstream.requests, 2)
	require.Equal(t, url.Values{"tenant": {"fixture"}, "pageToken": {cursor}}, upstream.requests[1].URL.Query())
	require.Empty(t, upstream.requests[1].URL.Fragment)

	upstream.status = http.StatusForbidden
	upstream.body = `{"error":{"message":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}}`
	denied := request(continuation.Encode())
	require.Equal(t, http.StatusForbidden, denied.Code)
	require.Equal(t, upstream.body, denied.Body.String())
	require.Equal(t, "native-id", denied.Header().Get("X-Request-Id"))

	// The legacy fallback remains available for requests that aren't continuing an upstream page.
	fallback := request("")
	require.Equal(t, http.StatusOK, fallback.Code)
	require.Contains(t, fallback.Body.String(), agModel)
	require.Len(t, upstream.requests, 4)

	for _, raw := range []string{"pageSize=-1", "pageSize=invalid", "pageSize=1&pageSize=-1", "pageToken=x%0Ay", "pageToken=%zz", "pageToken=a&pageToken=b", "pageToken=" + strings.Repeat("a", 4097)} {
		invalid := request(raw)
		require.Equal(t, http.StatusBadRequest, invalid.Code)
	}
	require.Len(t, upstream.requests, 4)

	repo.byGroup[groupID] = []service.Account{ag}
	unavailable := request(continuation.Encode())
	require.Equal(t, http.StatusServiceUnavailable, unavailable.Code)
	require.NotContains(t, unavailable.Body.String(), agModel)
	require.Len(t, upstream.requests, 4)

	vertex := ai
	vertex.ID, vertex.Type = 3, service.AccountTypeServiceAccount
	vertex.Credentials = map[string]any{"auth_mode": "apikey", "api_key": "fixture-vertex-key"}
	repo.byGroup[groupID] = []service.Account{vertex, ag}
	unavailable = request(continuation.Encode())
	require.Equal(t, http.StatusServiceUnavailable, unavailable.Code)
	require.NotContains(t, unavailable.Body.String(), agModel)
	require.Len(t, upstream.requests, 4)

	vertexList := request("")
	require.Equal(t, http.StatusOK, vertexList.Code)
	require.Contains(t, vertexList.Body.String(), agModel)
	require.Len(t, upstream.requests, 4)
}

func TestV027GeminiModelListUsesMappedAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name          string
		forced, mixed bool
	}{
		{"mixed", false, true},
		{"forced", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			groupID := int64(501)
			repo := &geminiV027AccountRepo{byGroup: map[int64][]service.Account{groupID: {{
				ID: 1, Platform: service.PlatformAntigravity, Status: service.StatusActive, Schedulable: true, Extra: map[string]any{"mixed_scheduling": tt.mixed},
				Credentials: map[string]any{"model_mapping": map[string]any{"gemini-local-custom": "gemini-upstream", "claude-hidden": "claude-upstream"}},
			}}}}
			compat := service.NewGeminiMessagesCompatService(repo, nil, nil, nil, nil, nil, nil, nil, &config.Config{})
			models, err := compat.AntigravityGeminiModelIDs(context.Background(), &groupID, !tt.forced)
			require.NoError(t, err)
			require.Equal(t, []string{"gemini-3-flash", "gemini-3.1-pro-high", "gemini-3.1-pro-low", "gemini-local-custom"}, models)
			h := &GatewayHandler{geminiCompatService: compat}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1beta/models", nil)
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformGemini}})
			if tt.forced {
				c.Set(string(middleware.ContextKeyForcePlatform), service.PlatformAntigravity)
			}
			h.GeminiV1BetaListModels(c)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var got gemini.ModelsListResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
			names := make([]string, 0, len(got.Models))
			for _, model := range got.Models {
				names = append(names, model.Name)
			}
			require.Contains(t, names, "models/gemini-local-custom")
			require.NotContains(t, names, "models/claude-hidden")
		})
	}
}

func TestV027GeminiModelListPreservesUpstreamMetadata(t *testing.T) {
	body := []byte(`{"models":[{"name":"models/gemini-native","inputTokenLimit":123,"custom":{"x":true}}],"nextPageToken":"next"}`)
	merged, ok := appendUpstreamGeminiModels(body, []gemini.Model{gemini.FallbackModel("gemini-native"), gemini.FallbackModel("gemini-local-custom")})
	require.True(t, ok)
	require.Contains(t, string(merged), `"inputTokenLimit":123`)
	require.Contains(t, string(merged), `"nextPageToken":"next"`)
	require.Contains(t, string(merged), "gemini-local-custom")
	for _, invalid := range [][]byte{[]byte(`null`), []byte(`{"models":{}}`)} {
		got, ok := appendUpstreamGeminiModels(invalid, nil)
		require.False(t, ok)
		require.Equal(t, invalid, got)
	}
}
