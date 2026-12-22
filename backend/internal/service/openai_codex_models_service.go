package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httpclient"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"golang.org/x/net/http2"
	"golang.org/x/sync/singleflight"
)

// chatgptCodexModelsURL is variable so focused tests can use a local upstream.
var chatgptCodexModelsURL = "https://chatgpt.com/backend-api/codex/models"

const (
	codexModelsManifestCacheBodyLimit  = 1 << 20
	codexModelsManifestCacheMaxEntries = 64
	codexModelsManifestCacheTTL        = 30 * time.Second
	codexModelsManifestCacheStaleTTL   = 5 * time.Minute
	codexModelsManifestRequestTimeout  = 15 * time.Second
)

// CodexModelsManifest carries the representation sent to Codex plus ETag data.
type CodexModelsManifest struct {
	Body         []byte
	ETag         string
	upstreamETag string
	NotModified  bool
}

type codexModelsManifestUpstreamError struct {
	err        error
	retryable  bool
	statusCode int
	headers    http.Header
	body       []byte
}

func (e *codexModelsManifestUpstreamError) Error() string { return e.err.Error() }
func (e *codexModelsManifestUpstreamError) Unwrap() error { return e.err }

// IsRetryableCodexModelsManifestError reports whether another account may
// serve this manifest. API-key 401 responses are intentionally not retried.
func IsRetryableCodexModelsManifestError(err error) bool {
	var upstreamErr *codexModelsManifestUpstreamError
	return errors.As(err, &upstreamErr) && upstreamErr.retryable
}

func isRetryableCodexModelsManifestTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var goAwayErr http2.GoAwayError
	if errors.As(err, &goAwayErr) {
		return true
	}
	var streamErr http2.StreamError
	if errors.As(err, &streamErr) {
		return true
	}
	var connectionErr http2.ConnectionError
	if errors.As(err, &connectionErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	message := strings.ToLower(err.Error())
	if strings.Contains(message, "http2:") && (strings.Contains(message, "goaway") || strings.Contains(message, "refused_stream") || strings.Contains(message, "frame too large")) {
		return true
	}
	if strings.Contains(message, "stream error: stream id ") {
		return true
	}
	for _, code := range []http2.ErrCode{
		http2.ErrCodeNo, http2.ErrCodeProtocol, http2.ErrCodeInternal,
		http2.ErrCodeFlowControl, http2.ErrCodeSettingsTimeout, http2.ErrCodeStreamClosed,
		http2.ErrCodeFrameSize, http2.ErrCodeRefusedStream, http2.ErrCodeCancel,
		http2.ErrCodeCompression, http2.ErrCodeConnect, http2.ErrCodeEnhanceYourCalm,
		http2.ErrCodeInadequateSecurity, http2.ErrCodeHTTP11Required,
	} {
		if strings.Contains(message, "connection error: "+strings.ToLower(code.String())) {
			return true
		}
	}
	return false
}

type codexModelsManifestRequest struct {
	url                string
	headers            http.Header
	proxyURL           string
	accountID          int64
	credentialAccount  *Account
	accountConcurrency int
	useAPIKeyUpstream  bool
	modelMapping       map[string]string
}

type codexModelsManifestCacheEntry struct {
	manifest   *CodexModelsManifest
	order      uint64
	expiresAt  time.Time
	staleUntil time.Time
}

type codexModelsManifestCacheState uint8

const (
	codexModelsManifestCacheMiss codexModelsManifestCacheState = iota
	codexModelsManifestCacheFresh
	codexModelsManifestCacheStale
)

type codexModelsManifestCache struct {
	mu        sync.Mutex
	entries   map[string]codexModelsManifestCacheEntry
	nextOrder uint64
	refresh   singleflight.Group
}

func (c *codexModelsManifestCache) get(key string, now time.Time) (*CodexModelsManifest, codexModelsManifestCacheState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, codexModelsManifestCacheMiss
	}
	if !now.Before(entry.staleUntil) {
		delete(c.entries, key)
		return nil, codexModelsManifestCacheMiss
	}
	if now.Before(entry.expiresAt) {
		return entry.manifest, codexModelsManifestCacheFresh
	}
	return entry.manifest, codexModelsManifestCacheStale
}

func (c *codexModelsManifestCache) set(key string, manifest *CodexModelsManifest, now time.Time) {
	if manifest == nil || len(manifest.Body) > codexModelsManifestCacheBodyLimit {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]codexModelsManifestCacheEntry)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= codexModelsManifestCacheMaxEntries {
		oldestKey := ""
		var oldestOrder uint64
		for candidateKey, entry := range c.entries {
			if !now.Before(entry.staleUntil) {
				delete(c.entries, candidateKey)
				continue
			}
			if oldestKey == "" || entry.order < oldestOrder {
				oldestKey, oldestOrder = candidateKey, entry.order
			}
		}
		if len(c.entries) >= codexModelsManifestCacheMaxEntries && oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.nextOrder++
	c.entries[key] = codexModelsManifestCacheEntry{
		manifest: manifest, order: c.nextOrder,
		expiresAt: now.Add(codexModelsManifestCacheTTL), staleUntil: now.Add(codexModelsManifestCacheStaleTTL),
	}
}

// FetchCodexModelsManifest fetches OAuth manifests verbatim and API-key
// manifests from their custom upstream. Only the latter receive compatibility
// normalization, so OAuth account entitlements stay untouched.
func (s *OpenAIGatewayService) FetchCodexModelsManifest(ctx context.Context, account *Account, clientVersion, ifNoneMatch string) (*CodexModelsManifest, error) {
	if account == nil {
		return nil, infraerrors.New(http.StatusInternalServerError, "OPENAI_CODEX_MODELS_ACCOUNT_REQUIRED", "account is required")
	}
	credAccount, err := resolveCredentialAccount(ctx, s.accountRepo, account)
	if err != nil {
		return nil, infraerrors.Newf(http.StatusInternalServerError, "OPENAI_CODEX_MODELS_CREDENTIALS_FAILED", "resolve credential account: %v", err)
	}
	clientVersion = strings.TrimSpace(clientVersion)
	if clientVersion == "" {
		clientVersion = codexCLIVersion
	}

	endpoint := chatgptCodexModelsURL
	apiKeyUpstream := false
	appendModelsPath := false
	authToken := ""
	switch {
	case credAccount.IsOpenAIOAuth():
		authToken = strings.TrimSpace(credAccount.GetOpenAIAccessToken())
		if authToken == "" && !credAccount.IsOpenAIAgentIdentity() {
			return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_CODEX_MODELS_TOKEN_MISSING", "account has no Codex backend access token")
		}
	case credAccount.IsOpenAIApiKey():
		baseURL := strings.TrimSpace(credAccount.GetCredential("base_url"))
		authToken = strings.TrimSpace(credAccount.GetOpenAIApiKey())
		if authToken == "" {
			return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_CODEX_MODELS_API_KEY_MISSING", "account has no API key for the Codex models upstream")
		}
		if baseURL == "" || isOfficialOpenAIModelsBaseURL(baseURL) {
			return officialAPIKeyCodexManifest(account, ifNoneMatch)
		}
		endpoint, err = s.validateUpstreamBaseURL(baseURL)
		if err != nil {
			return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_API_KEY_UPSTREAM_INVALID", "invalid Codex models upstream base URL: %v", err)
		}
		apiKeyUpstream, appendModelsPath = true, true
	default:
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_ACCOUNT_TYPE_UNSUPPORTED", "account type %q cannot fetch the Codex models manifest", credAccount.Type)
	}

	requestURL, err := buildCodexModelsManifestURL(endpoint, appendModelsPath, clientVersion)
	if err != nil {
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_REQUEST_FAILED", "parse Codex models request URL: %v", err)
	}
	headers := make(http.Header)
	if apiKeyUpstream {
		headers.Set("Authorization", "Bearer "+authToken)
	} else {
		authHeaders, authErr := s.buildOpenAIAuthenticationHeaders(ctx, credAccount, authToken)
		if authErr != nil {
			return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_AUTH_FAILED", "build Codex models authentication: %v", authErr)
		}
		for key, values := range authHeaders {
			for _, value := range values {
				headers.Add(key, value)
			}
		}
		setOpenAIChatGPTAccountHeaders(headers, credAccount)
	}
	headers.Set("Accept", "application/json")
	headers.Set("Originator", openai.CodexDefaultOriginator)
	headerVersion := clientVersion
	if headerVersion == "" || CompareVersions(headerVersion, codexUpstreamMinVersion) < 0 {
		headerVersion = codexCLIVersion
	}
	headers.Set("Version", headerVersion)
	headers.Set("User-Agent", codexCLIUserAgent)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	request := codexModelsManifestRequest{
		url: requestURL.String(), headers: headers, proxyURL: proxyURL, accountID: account.ID,
		credentialAccount: credAccount, accountConcurrency: account.Concurrency, useAPIKeyUpstream: apiKeyUpstream,
	}
	// Project after the upstream cache so a changed allowlist cannot reuse an
	// older projected body or ETag. OAuth remains verbatim when unrestricted.
	filterModels := account.IsOpenAIPassthroughModelFilterEnabled() && len(account.GetModelMapping()) != 0
	if apiKeyUpstream && !filterModels {
		// Cache refreshes can outlive this request. Snapshot rewrites, not passthrough allowlists.
		request.modelMapping = stringMappingFromRaw(account.Credentials["model_mapping"])
	}
	upstreamIfNoneMatch := ifNoneMatch
	if filterModels {
		upstreamIfNoneMatch = ""
	}
	project := func(manifest *CodexModelsManifest, err error) (*CodexModelsManifest, error) {
		if err != nil || !filterModels {
			return manifest, err
		}
		body, err := filterPassthroughCodexModels(manifest.Body, account)
		if err != nil {
			return nil, err
		}
		return codexModelsManifestForClient(&CodexModelsManifest{Body: body, ETag: codexModelsManifestBodyETag(body)}, ifNoneMatch), nil
	}
	if apiKeyUpstream {
		return project(s.fetchCachedAPIKeyCodexModelsManifest(ctx, request, upstreamIfNoneMatch))
	}
	manifest, fetchErr := s.fetchCodexModelsManifestUpstream(ctx, request, upstreamIfNoneMatch)
	if !credAccount.IsOpenAIAgentIdentity() || !isAgentIdentityTaskInvalidCodexModelsError(fetchErr) {
		s.handleCodexModelsManifestAccountAuthError(ctx, account, credAccount, fetchErr)
		return project(manifest, fetchErr)
	}
	if recoverErr := s.recoverAgentIdentityTask(ctx, credAccount, strings.TrimSpace(credAccount.GetCredential("task_id"))); recoverErr != nil {
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_AUTH_FAILED", "agent identity task recovery failed: %v", recoverErr)
	}
	authHeaders, authErr := s.buildOpenAIAuthenticationHeaders(ctx, credAccount, "")
	if authErr != nil {
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_AUTH_FAILED", "build Codex models authentication after task recovery: %v", authErr)
	}
	request.headers.Del("Authorization")
	request.headers.Del("ChatGPT-Account-ID")
	for key, values := range authHeaders {
		for _, value := range values {
			request.headers.Add(key, value)
		}
	}
	setOpenAIChatGPTAccountHeaders(request.headers, credAccount)
	return project(s.fetchCodexModelsManifestUpstream(ctx, request, upstreamIfNoneMatch))
}

func filterPassthroughCodexModels(body []byte, account *Account) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	var models []json.RawMessage
	if err := json.Unmarshal(envelope["models"], &models); err != nil {
		return nil, err
	}
	filtered := make([]json.RawMessage, 0, len(models))
	for _, entry := range models {
		var model struct {
			Slug string `json:"slug"`
		}
		if json.Unmarshal(entry, &model) == nil && model.Slug != "" && account.IsModelSupported(model.Slug) {
			filtered = append(filtered, entry)
		}
	}
	var err error
	envelope["models"], err = json.Marshal(filtered)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

func isAgentIdentityTaskInvalidCodexModelsError(err error) bool {
	var upstreamErr *codexModelsManifestUpstreamError
	return errors.As(err, &upstreamErr) && isAgentIdentityTaskInvalidHTTPResponse(upstreamErr.statusCode, upstreamErr.body)
}

func (s *OpenAIGatewayService) handleCodexModelsManifestAccountAuthError(ctx context.Context, account, credAccount *Account, err error) {
	if s == nil || account == nil || credAccount == nil || !credAccount.IsOpenAIOAuth() || credAccount.IsOpenAIAgentIdentity() {
		return
	}
	var upstreamErr *codexModelsManifestUpstreamError
	if !errors.As(err, &upstreamErr) || upstreamErr.statusCode != http.StatusUnauthorized {
		return
	}
	headers := upstreamErr.headers
	if headers == nil {
		headers = http.Header{}
	}
	s.handleOpenAIAccountUpstreamError(ctx, account, upstreamErr.statusCode, headers, upstreamErr.body)
}

func (s *OpenAIGatewayService) fetchCachedAPIKeyCodexModelsManifest(ctx context.Context, request codexModelsManifestRequest, ifNoneMatch string) (*CodexModelsManifest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cacheKey := buildCodexModelsManifestCacheKey(request)
	manifest, state := s.codexModelsManifestCache.get(cacheKey, time.Now())
	if state == codexModelsManifestCacheFresh {
		return codexModelsManifestForClient(manifest, ifNoneMatch), nil
	}
	resultCh := s.refreshCachedAPIKeyCodexModelsManifest(cacheKey, request)
	if state == codexModelsManifestCacheStale {
		return codexModelsManifestForClient(manifest, ifNoneMatch), nil
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-resultCh:
		if result.Err != nil {
			return nil, result.Err
		}
		manifest, ok := result.Val.(*CodexModelsManifest)
		if !ok || manifest == nil {
			return nil, infraerrors.New(http.StatusInternalServerError, "OPENAI_CODEX_MODELS_REQUEST_FAILED", "invalid shared Codex models manifest result")
		}
		return codexModelsManifestForClient(manifest, ifNoneMatch), nil
	}
}

func (s *OpenAIGatewayService) refreshCachedAPIKeyCodexModelsManifest(cacheKey string, request codexModelsManifestRequest) <-chan singleflight.Result {
	return s.codexModelsManifestCache.refresh.DoChan(cacheKey, func() (any, error) {
		cached, state := s.codexModelsManifestCache.get(cacheKey, time.Now())
		if state == codexModelsManifestCacheFresh {
			return cached, nil
		}
		ifNoneMatch := ""
		if cached != nil {
			ifNoneMatch = cached.upstreamETag
		}
		manifest, err := s.fetchCodexModelsManifestUpstream(context.Background(), request, ifNoneMatch)
		if err != nil {
			return nil, err
		}
		if manifest.NotModified && cached != nil {
			s.codexModelsManifestCache.set(cacheKey, cached, time.Now())
			return cached, nil
		}
		if !manifest.NotModified {
			s.codexModelsManifestCache.set(cacheKey, manifest, time.Now())
		}
		return manifest, nil
	})
}

func (s *OpenAIGatewayService) fetchCodexModelsManifestUpstream(ctx context.Context, request codexModelsManifestRequest, ifNoneMatch string) (*CodexModelsManifest, error) {
	reqCtx, cancel := context.WithTimeout(ctx, codexModelsManifestRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, request.url, nil)
	if err != nil {
		return nil, infraerrors.Newf(http.StatusInternalServerError, "OPENAI_CODEX_MODELS_REQUEST_FAILED", "create Codex models request: %v", err)
	}
	req.Header = request.headers.Clone()
	if ifNoneMatch = strings.TrimSpace(ifNoneMatch); ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}

	var resp *http.Response
	if request.useAPIKeyUpstream {
		if s.httpUpstream == nil {
			return nil, infraerrors.New(http.StatusInternalServerError, "OPENAI_CODEX_MODELS_UPSTREAM_NOT_CONFIGURED", "Codex models upstream HTTP client is not configured")
		}
		resp, err = s.httpUpstream.Do(req, request.proxyURL, request.accountID, request.accountConcurrency)
	} else {
		client, clientErr := httpclient.GetClient(httpclient.Options{
			ProxyURL: request.proxyURL, Timeout: codexModelsManifestRequestTimeout, ResponseHeaderTimeout: 10 * time.Second,
		})
		if clientErr != nil {
			return nil, infraerrors.Newf(http.StatusInternalServerError, "OPENAI_CODEX_MODELS_PROXY_INVALID", "invalid proxy configuration: %v", clientErr)
		}
		resp, err = client.Do(req)
	}
	if err != nil {
		return nil, &codexModelsManifestUpstreamError{
			err:       infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_UPSTREAM_FAILED", "Codex models manifest request failed: %v", err),
			retryable: isRetryableCodexModelsManifestTransportError(err),
		}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified {
		return &CodexModelsManifest{ETag: resp.Header.Get("ETag"), NotModified: true}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		body = s.redactAgentIdentitySensitiveBody(reqCtx, request.credentialAccount, body)
		message := strings.TrimSpace(string(body))
		if message == "" {
			message = resp.Status
		}
		return nil, &codexModelsManifestUpstreamError{
			err:        infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_UPSTREAM_FAILED", "Codex models manifest upstream error %d: %s", resp.StatusCode, message),
			statusCode: resp.StatusCode, headers: resp.Header.Clone(), body: body,
			retryable: (resp.StatusCode == http.StatusUnauthorized && !request.useAPIKeyUpstream) || resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode >= 500 && resp.StatusCode < 600),
		}
	}
	bodyLimit := resolveModelsListReadLimit(s.cfg)
	body, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit+1))
	if err != nil {
		return nil, &codexModelsManifestUpstreamError{
			err:       infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_UPSTREAM_FAILED", "read Codex models manifest response: %v", err),
			retryable: isRetryableCodexModelsManifestTransportError(err),
		}
	}
	if int64(len(body)) > bodyLimit {
		return nil, &codexModelsManifestUpstreamError{
			err:       infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_UPSTREAM_FAILED", "codex models manifest response exceeds %d bytes", bodyLimit),
			retryable: true,
		}
	}
	upstreamBody := body
	if request.useAPIKeyUpstream {
		body = convertOpenAIModelListToCodexManifest(body)
	}
	if err := validateCodexModelsManifestEnvelope(body); err != nil {
		return nil, &codexModelsManifestUpstreamError{
			err:       infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_UPSTREAM_INVALID_MANIFEST", "Codex models manifest upstream returned an invalid envelope: %v", err),
			retryable: true,
		}
	}
	if request.useAPIKeyUpstream {
		body, err = adjustAPIKeyCodexModelsManifestForMapping(body, request.modelMapping)
		if err != nil {
			return nil, &codexModelsManifestUpstreamError{
				err:       infraerrors.Newf(http.StatusBadGateway, "OPENAI_CODEX_MODELS_UPSTREAM_INVALID_MANIFEST", "Codex models manifest upstream could not be adjusted: %v", err),
				retryable: true,
			}
		}
	}
	etag := resp.Header.Get("ETag")
	manifest := &CodexModelsManifest{Body: body, ETag: etag}
	if request.useAPIKeyUpstream {
		manifest.upstreamETag = etag
		if !bytes.Equal(body, upstreamBody) {
			manifest.ETag = codexModelsManifestBodyETag(body)
		}
	}
	return manifest, nil
}

func codexModelsManifestBodyETag(body []byte) string {
	sum := sha256.Sum256(body)
	return fmt.Sprintf(`"%x"`, sum)
}

var apiKeyCodexModelsWithoutResponsesLite = map[string]struct{}{
	"gpt-6.3-astra": {},
	"gpt-6.1-terra": {},
	"gpt-6-astra":   {},
	"gpt-5.6-sol":   {}, "gpt-5.6-terra": {}, "gpt-5.6-luna": {},
}

// Official API keys do not expose the subscription-only Codex catalog.
// Project the account's configured text models instead of querying ChatGPT.
func officialAPIKeyCodexManifest(account *Account, ifNoneMatch string) (*CodexModelsManifest, error) {
	mapping := account.GetModelMapping()
	ids := openai.DefaultModelIDs()
	for source := range mapping {
		if source != "" && !strings.Contains(source, "*") {
			ids = append(ids, source)
		}
	}
	sort.Strings(ids)
	models := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		if (i > 0 && ids[i-1] == id) || !account.IsModelSupported(id) {
			continue
		}
		target := id
		if !account.IsOpenAIPassthroughEnabled() {
			target = account.GetMappedModel(id)
		}
		if isOpenAIImageGenerationModel(target) || target == openai.CodexUsageProbeModel {
			continue
		}
		entry := map[string]any{"slug": id, "use_responses_lite": false}
		if isOpenAIGPT63AstraModel(target) && accountUsesResponsesForForward(account) {
			entry["input_modalities"] = []string{"text", "image", "audio"}
		}
		models = append(models, entry)
	}
	if account.IsOpenAIPassthroughEnabled() {
		mapping = nil
	}
	body, err := json.Marshal(map[string]any{"models": models})
	if err != nil {
		return nil, err
	}
	body, err = adjustAPIKeyCodexModelsManifestForMapping(body, mapping)
	if err != nil {
		return nil, err
	}
	return codexModelsManifestForClient(&CodexModelsManifest{Body: body, ETag: codexModelsManifestBodyETag(body)}, ifNoneMatch), nil
}

func adjustAPIKeyCodexModelsManifest(body []byte) ([]byte, error) {
	return adjustAPIKeyCodexModelsManifestForMapping(body, nil)
}

func adjustAPIKeyCodexModelsManifestForMapping(body []byte, mapping map[string]string) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode JSON object: %w", err)
	}
	var models []json.RawMessage
	if err := json.Unmarshal(envelope["models"], &models); err != nil {
		return nil, fmt.Errorf("decode top-level models array: %w", err)
	}
	var astraDefaults map[string]json.RawMessage
	changed := false
	for i, rawModel := range models {
		var model map[string]json.RawMessage
		if err := json.Unmarshal(rawModel, &model); err != nil || model == nil {
			continue
		}
		var slug string
		if err := json.Unmarshal(model["slug"], &slug); err != nil {
			continue
		}
		modelChanged := false
		// Reasoning and Astra completion follow the target, not the public slug.
		target, _ := resolveRequestedModelInMapping(mapping, slug)
		liteModel := slug
		astra := openai.GPT63ModelID(target)
		gpt62 := isCodexManifestGPT62(target)
		if astra != "" || gpt62 {
			modelChanged = completeCodexManifestReasoning(model, gpt62)
		}
		if astra != "" {
			liteModel = astra
			if astraDefaults == nil {
				if err := json.Unmarshal(openai.CodexGPT63AstraMetadata, &astraDefaults); err != nil {
					return nil, fmt.Errorf("decode Astra descriptor: %w", err)
				}
				// Do not inject low into a relay subset that may not offer it.
				delete(astraDefaults, "default_reasoning_level")
				delete(astraDefaults, "supported_reasoning_levels")
				// A subscription descriptor cannot establish audio support for a relay.
				astraDefaults["input_modalities"] = json.RawMessage(`["text","image"]`)
			}
			merged, err := mergeGPT63ManifestDefaults(model, astraDefaults)
			if err != nil {
				return nil, fmt.Errorf("complete Astra model %q: %w", slug, err)
			}
			modelChanged = modelChanged || merged
		} else if openai.GPT63ModelID(slug) != "" {
			liteModel = target
		} else if openai.IsGPT61TerraModelSpelling(slug) {
			var defaults map[string]json.RawMessage
			if err := json.Unmarshal(openai.CodexGPT61TerraMetadata, &defaults); err != nil {
				return nil, fmt.Errorf("decode Terra descriptor: %w", err)
			}
			for key, value := range defaults {
				if gpt62 && (key == "default_reasoning_level" || key == "supported_reasoning_levels") {
					continue
				}
				if _, present := model[key]; !present {
					model[key] = value
					modelChanged = true
				}
			}
		} else if openai.IsGPT61SolModelSpelling(slug) {
			if contextWindow, present := model["context_window"]; !present || bytes.Equal(bytes.TrimSpace(contextWindow), []byte("null")) {
				model["context_window"] = json.RawMessage("500000")
				modelChanged = true
			}
		}
		if _, targeted := apiKeyCodexModelsWithoutResponsesLite[liteModel]; targeted {
			rawLite := model["use_responses_lite"]
			if string(rawLite) == "true" || (astra != "" && string(rawLite) != "false") {
				model["use_responses_lite"] = json.RawMessage("false")
				modelChanged = true
			}
		}
		if !modelChanged {
			continue
		}
		adjusted, err := json.Marshal(model)
		if err != nil {
			return nil, fmt.Errorf("encode model %q: %w", slug, err)
		}
		models[i], changed = adjusted, true
	}
	if !changed {
		return body, nil
	}
	adjustedModels, err := json.Marshal(models)
	if err != nil {
		return nil, fmt.Errorf("encode top-level models array: %w", err)
	}
	envelope["models"] = adjustedModels
	adjusted, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("encode JSON object: %w", err)
	}
	return adjusted, nil
}

// Match upstream GPT62ModelID without accepting arbitrary variants or snapshots.
func isCodexManifestGPT62(model string) bool {
	id := canonicalizeOpenAIModelAliasSpelling(model)
	for _, base := range []string{"gpt-6.2-sol", "gpt-6.2-astra"} {
		if id == base {
			return true
		}
		if suffix, ok := strings.CutPrefix(id, base+"-"); ok {
			switch suffix {
			case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
				return true
			}
		}
	}
	return false
}

// Both official GPT-6.2 descriptors share GPT-6.3's default and all levels
// except persistent. Only project those two fields, not the Astra tool policy.
var (
	codexAstraDefaultEffort = gjson.GetBytes(openai.CodexGPT63AstraMetadata, "default_reasoning_level")
	codexGPT63Levels        = gjson.GetBytes(openai.CodexGPT63AstraMetadata, "supported_reasoning_levels")
	codexGPT62Levels        = codexGPT63Levels.Get(`#(effort!="persistent")#`)
)

func completeCodexManifestReasoning(model map[string]json.RawMessage, gpt62 bool) bool {
	current := gjson.ParseBytes(model["supported_reasoning_levels"])
	if current.Type != gjson.Null && !current.IsArray() {
		return false
	}
	for _, level := range current.Array() {
		if level.Get("effort").String() != "none" && level.String() != "none" {
			return false // Preserve relay subsets and their optional default together.
		}
	}
	levels := codexGPT63Levels
	if gpt62 {
		levels = codexGPT62Levels
	}
	model["supported_reasoning_levels"] = json.RawMessage(levels.Raw)
	var effort string
	_ = json.Unmarshal(model["default_reasoning_level"], &effort)
	if !slices.ContainsFunc(levels.Array(), func(level gjson.Result) bool { return level.Get("effort").String() == effort }) {
		model["default_reasoning_level"] = json.RawMessage(codexAstraDefaultEffort.Raw)
	}
	return true
}

// mergeGPT63ManifestDefaults fills partial descriptors without replacing relay
// overrides. Only the exact old fallback prompt is known to be stale.
func mergeGPT63ManifestDefaults(model, defaults map[string]json.RawMessage) (bool, error) {
	changed := false
	for key, fallback := range defaults {
		value, present := model[key]
		if present {
			switch key {
			case "service_tiers", "supports_search_tool", "apply_patch_tool_type", "comp_hash", "tool_mode", "multi_agent_reasoning_effort", "multi_agent_version":
				// An explicit null disables a workflow or tool capability.
				continue
			case "instructions_template":
				var template string
				if json.Unmarshal(value, &template) == nil && (template == "" || template == openai.CodexBaseInstructionsForModel("gpt-5.5")) {
					present = false
				}
			}
		}
		if !present || (string(value) == "null" && string(fallback) != "null") {
			model[key] = fallback
			changed = true
			continue
		}
		if len(fallback) == 0 || fallback[0] != '{' || len(value) == 0 || value[0] != '{' {
			continue
		}
		var current, nested map[string]json.RawMessage
		if err := json.Unmarshal(value, &current); err != nil {
			return false, err
		}
		if err := json.Unmarshal(fallback, &nested); err != nil {
			return false, err
		}
		merged, err := mergeGPT63ManifestDefaults(current, nested)
		if err != nil {
			return false, err
		}
		if merged {
			model[key], err = json.Marshal(current)
			if err != nil {
				return false, err
			}
			changed = true
		}
	}
	return changed, nil
}

func convertOpenAIModelListToCodexManifest(body []byte) []byte {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil || envelope == nil {
		return body
	}
	if _, ok := envelope["models"]; ok {
		return body
	}
	data, ok := envelope["data"]
	if !ok {
		return body
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return body
	}
	models := make([]map[string]json.RawMessage, 0, len(entries))
	for _, entry := range entries {
		var id string
		if json.Unmarshal(entry["id"], &id) != nil {
			continue
		}
		if id = strings.TrimSpace(id); id != "" {
			// Preserve upstream capabilities, including explicit null workflow
			// overrides, when adapting the OpenAI envelope to Codex.
			entry["slug"], _ = json.Marshal(id)
			delete(entry, "id")
			models = append(models, entry)
		}
	}
	if len(models) == 0 {
		return body
	}
	converted, err := json.Marshal(map[string]any{"models": models})
	if err != nil {
		return body
	}
	return converted
}

func validateCodexModelsManifestEnvelope(body []byte) error {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("decode JSON object: %w", err)
	}
	if envelope == nil {
		return errors.New("expected a JSON object")
	}
	models, ok := envelope["models"]
	if !ok {
		return errors.New("missing top-level models array")
	}
	models = bytes.TrimSpace(models)
	if len(models) == 0 || models[0] != '[' {
		return errors.New("top-level models field is not an array")
	}
	return nil
}

func buildCodexModelsManifestCacheKey(request codexModelsManifestRequest) string {
	hasher := sha256.New()
	_, _ = fmt.Fprintf(hasher, "%d\n%s\n%s\n", request.accountID, request.proxyURL, request.url)
	if len(request.modelMapping) != 0 {
		// The cached descriptor depends on the alias target, even when the upstream ETag is unchanged.
		_ = json.NewEncoder(hasher).Encode(request.modelMapping)
	}
	headerNames := make([]string, 0, len(request.headers))
	for name := range request.headers {
		headerNames = append(headerNames, strings.ToLower(name))
	}
	sort.Strings(headerNames)
	for _, name := range headerNames {
		_, _ = fmt.Fprintf(hasher, "%s\n", name)
		for _, value := range request.headers[name] {
			_, _ = fmt.Fprintf(hasher, "%s\n", value)
		}
	}
	return fmt.Sprintf("%x", hasher.Sum(nil))
}

func codexModelsManifestForClient(manifest *CodexModelsManifest, ifNoneMatch string) *CodexModelsManifest {
	if manifest == nil {
		return nil
	}
	if codexModelsManifestETagMatches(ifNoneMatch, manifest.ETag) {
		return &CodexModelsManifest{ETag: manifest.ETag, NotModified: true}
	}
	return manifest
}

func codexModelsManifestETagMatches(ifNoneMatch, etag string) bool {
	etag = strings.TrimSpace(etag)
	if etag == "" {
		return false
	}
	normalize := func(value string) string {
		value = strings.TrimSpace(value)
		if len(value) >= 2 && strings.EqualFold(value[:2], "W/") {
			value = strings.TrimSpace(value[2:])
		}
		return value
	}
	want := normalize(etag)
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || normalize(candidate) == want {
			return true
		}
	}
	return false
}

func isOfficialOpenAIModelsBaseURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	hostname := strings.TrimSuffix(parsed.Hostname(), ".")
	return strings.EqualFold(hostname, "api.openai.com")
}

func buildCodexModelsManifestURL(endpoint string, appendModelsPath bool, clientVersion string) (*url.URL, error) {
	requestURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if requestURL.Fragment != "" {
		return nil, fmt.Errorf("URL fragments are not supported")
	}
	query := requestURL.Query()
	requestURL.RawQuery = ""
	requestURL.ForceQuery = false
	if appendModelsPath {
		requestURL, err = url.Parse(buildOpenAIModelsURL(requestURL.String()))
		if err != nil {
			return nil, err
		}
	}
	query.Set("client_version", clientVersion)
	requestURL.RawQuery = query.Encode()
	return requestURL, nil
}
