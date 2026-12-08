package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/pkg/gemini"
	"github.com/Wei-Shaw/sub2api/internal/pkg/googleapi"
	"github.com/Wei-Shaw/sub2api/internal/util/responseheaders"
)

// Keep the old exported helpers for callers outside the native handler.
func (s *GeminiMessagesCompatService) SelectAccountForAIStudioEndpoints(ctx context.Context, groupID *int64) (*Account, error) {
	return s.SelectAccountForModelsEndpoints(ctx, groupID)
}

func (s *GeminiMessagesCompatService) ForwardAIStudioGET(ctx context.Context, account *Account, path string) (*UpstreamHTTPResult, error) {
	if path == "/v1beta/models" {
		return s.ForwardListModels(ctx, account)
	}
	if strings.HasPrefix(path, "/v1beta/models/") {
		return s.ForwardGetModel(ctx, account, strings.TrimPrefix(path, "/v1beta/models/"))
	}
	return s.forwardGeminiModelsGET(ctx, account, path, GeminiListModelsQuery{})
}

const maxGeminiListModelsPageTokenBytes = 4096

// GeminiListModelsQuery contains the only client query parameters allowed on an AI Studio list request.
type GeminiListModelsQuery struct {
	PageSize  int
	PageToken string
}

// ParseGeminiListModelsQuery validates a requested size and keeps the cursor opaque.
func ParseGeminiListModelsQuery(rawPageSize, rawPageToken string) (GeminiListModelsQuery, error) {
	query := GeminiListModelsQuery{PageToken: rawPageToken}
	if rawPageSize != "" {
		size, err := strconv.Atoi(rawPageSize)
		if err != nil {
			return GeminiListModelsQuery{}, errors.New("pageSize must be a non-negative integer")
		}
		query.PageSize = size
	}
	if err := query.validate(); err != nil {
		return GeminiListModelsQuery{}, err
	}
	return query, nil
}

func (q GeminiListModelsQuery) validate() error {
	if q.PageSize < 0 {
		return errors.New("pageSize must be a non-negative integer")
	}
	if len(q.PageToken) > maxGeminiListModelsPageTokenBytes || strings.ContainsFunc(q.PageToken, unicode.IsControl) {
		return errors.New("invalid pageToken")
	}
	return nil
}

func (q GeminiListModelsQuery) urlValues() url.Values {
	if q.PageSize == 0 && q.PageToken == "" {
		return nil
	}
	values := url.Values{}
	if q.PageSize > 0 {
		values.Set("pageSize", strconv.Itoa(q.PageSize))
	}
	if q.PageToken != "" {
		values.Set("pageToken", q.PageToken)
	}
	return values
}

// DeclaredModelIDs 在分组内每个可调度 Gemini 账号都有生效的 model_mapping（含 Google One 的默认映射）时，
// 返回这些映射键的并集（去重排序，通配符键原样保留）。有账号未配置映射时该账号接受任意模型，返回空，
// 模型接口由选中账号的上游应答。
func (s *GeminiMessagesCompatService) DeclaredModelIDs(ctx context.Context, groupID *int64) ([]string, error) {
	// Pinned requests must still validate and query the pinned account instead of exposing the group's union.
	if _, pinned := pinnedAccountIDFromContext(ctx); pinned {
		return nil, nil
	}
	accounts, err := s.listSchedulableAccountsOnce(ctx, groupID, PlatformGemini, true)
	if err != nil {
		return nil, fmt.Errorf("query accounts failed: %w", err)
	}
	seen := make(map[string]struct{})
	for i := range accounts {
		if accounts[i].Platform != PlatformGemini {
			continue
		}
		mapping := accounts[i].GetModelMapping()
		if len(mapping) == 0 {
			return nil, nil
		}
		for model := range mapping {
			seen[model] = struct{}{}
		}
	}
	models := make([]string, 0, len(seen))
	for model := range seen {
		models = append(models, model)
	}
	sort.Strings(models)
	return models, nil
}

// DeclaredModelsCover 判断声明的模型中是否有条目覆盖 model：键末尾的 * 按前缀匹配，
// 模型别名按请求路径查映射时的规则归一后再比较。
func DeclaredModelsCover(declared []string, model string) bool {
	normalized := normalizeRequestedModelForLookup(PlatformGemini, model)
	for _, pattern := range declared {
		if matchWildcard(pattern, model) || matchWildcard(pattern, normalized) {
			return true
		}
	}
	return false
}

func (s *GeminiMessagesCompatService) ForwardListModels(ctx context.Context, account *Account) (*UpstreamHTTPResult, error) {
	return s.ForwardListModelsWithQuery(ctx, account, GeminiListModelsQuery{})
}

// ForwardListModelsWithQuery forwards pagination only to AI Studio. Vertex uses its own discovery pagination.
func (s *GeminiMessagesCompatService) ForwardListModelsWithQuery(ctx context.Context, account *Account, query GeminiListModelsQuery) (*UpstreamHTTPResult, error) {
	if account == nil {
		return nil, errors.New("account is nil")
	}
	if !account.IsVertexServiceAccount() {
		if err := query.validate(); err != nil {
			return nil, err
		}
		return s.forwardGeminiModelsGET(ctx, account, "/v1beta/models", query)
	}
	if account.IsVertexAPIKey() {
		return geminiModelsJSONResult(http.StatusOK, gemini.FallbackModelsList())
	}
	modelIDs, failure, err := s.listVertexGeminiModels(ctx, account, vertexDiscoveryLocation(account.VertexLocation("")))
	if err != nil || failure != nil {
		return failure, err
	}
	models := make([]gemini.Model, 0, len(modelIDs))
	for _, id := range modelIDs {
		models = append(models, gemini.FallbackModel(id))
	}
	return geminiModelsJSONResult(http.StatusOK, gemini.ModelsListResponse{Models: models})
}

func (s *GeminiMessagesCompatService) ForwardGetModel(ctx context.Context, account *Account, model string) (*UpstreamHTTPResult, error) {
	if account == nil {
		return nil, errors.New("account is nil")
	}
	if !IsSafeGeminiModelPathSegment(model) {
		return nil, errors.New("invalid model in URL")
	}
	if !account.IsVertexServiceAccount() {
		return s.forwardGeminiModelsGET(ctx, account, "/v1beta/models/"+model, GeminiListModelsQuery{})
	}
	if account.IsVertexAPIKey() {
		return geminiModelsJSONResult(http.StatusOK, gemini.FallbackModel(model))
	}
	modelIDs, failure, err := s.listVertexGeminiModels(ctx, account, vertexDiscoveryLocation(account.VertexLocation(model)))
	if err != nil || failure != nil {
		return failure, err
	}
	if slices.Contains(modelIDs, model) {
		return geminiModelsJSONResult(http.StatusOK, gemini.FallbackModel(model))
	}
	return geminiModelsJSONResult(http.StatusNotFound, map[string]any{
		"error": map[string]any{
			"code":    http.StatusNotFound,
			"message": fmt.Sprintf("models/%s is not found", model),
			"status":  googleapi.HTTPStatusToGoogleStatus(http.StatusNotFound),
		},
	})
}

func (s *GeminiMessagesCompatService) listVertexGeminiModels(ctx context.Context, account *Account, location string) ([]string, *UpstreamHTTPResult, error) {
	// Validate configuration before a token provider can perform any token exchange.
	if err := validateVertexPublisherAccount(account, location); err != nil {
		return nil, nil, err
	}
	if s.tokenProvider == nil {
		return nil, nil, errors.New("gemini token provider not configured")
	}
	accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(accessToken) == "" {
		return nil, nil, errors.New("no Vertex access token is available")
	}
	var failure *UpstreamHTTPResult
	models, err := listVertexGeminiPublisherModels(location, func(_ int, listURL string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+accessToken)
		res, err := s.doGeminiModelsGET(req, account)
		if err != nil {
			return nil, err
		}
		if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
			failure = res
			return nil, errors.New("upstream model list returned non-2xx status")
		}
		return res.Body, nil
	})
	if failure != nil {
		return nil, failure, nil
	}
	return models, nil, err
}

func (s *GeminiMessagesCompatService) doGeminiModelsGET(req *http.Request, account *Account) (*UpstreamHTTPResult, error) {
	if s.httpUpstream == nil {
		return nil, errors.New("upstream HTTP client not configured")
	}
	resp, err := s.httpUpstream.Do(req, upstreamModelsProxyURL(account), account.ID, account.Concurrency)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readModelsResponseBody(resp.Body, resolveModelsListReadLimit(s.cfg))
	if err != nil {
		return nil, err
	}
	headers := responseheaders.FilterHeaders(resp.Header, s.responseHeaderFilter)
	if values := resp.Header.Values("Www-Authenticate"); len(values) > 0 {
		headers["Www-Authenticate"] = append([]string(nil), values...)
	}
	return &UpstreamHTTPResult{StatusCode: resp.StatusCode, Headers: headers, Body: body}, nil
}

func geminiModelsJSONResult(status int, payload any) (*UpstreamHTTPResult, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return &UpstreamHTTPResult{
		StatusCode: status,
		Headers:    http.Header{"Content-Type": {"application/json; charset=utf-8"}},
		Body:       body,
	}, nil
}
