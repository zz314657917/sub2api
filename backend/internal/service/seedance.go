package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type SeedanceEndpoint string

const SeedanceTasksPath = "/api/v3/contents/generations/tasks"

const (
	SeedanceEndpointCreate SeedanceEndpoint = "seedance_create"
	SeedanceEndpointStatus SeedanceEndpoint = "seedance_status"
	SeedanceEndpointDelete SeedanceEndpoint = "seedance_delete"
)

// IsSeedanceTasksPath recognizes only the native collection and its task resource,
// including the Gin route template used by endpoint normalization.
func IsSeedanceTasksPath(path string) bool {
	path, _, _ = strings.Cut(path, "?")
	for _, prefix := range []string{"/api/v3", "/v3", "/v1", ""} {
		root := prefix + "/contents/generations/tasks"
		if path == root {
			return true
		}
		if id, ok := strings.CutPrefix(path, root+"/"); ok {
			return id == ":task_id" || isSafeUpstreamPathSegment(id)
		}
	}
	return false
}

// SeedanceTaskKey isolates ownership and billing keys from other video providers.
func SeedanceTaskKey(id string) string { return "seedance:" + strings.TrimSpace(id) }

type SeedanceRequestInfo struct {
	DurationSeconds   int64
	Model             string
	Prompt            string
	InputImageURLs    []string
	Resolution        string
	HasReferenceVideo bool
}

func (r SeedanceRequestInfo) ModerationBody() []byte {
	return (&OpenAIImagesRequest{Prompt: r.Prompt, InputImageURLs: r.InputImageURLs}).ModerationBody()
}

func ParseSeedanceRequest(body []byte) (SeedanceRequestInfo, error) {
	var info SeedanceRequestInfo
	root := gjson.ParseBytes(body)
	if !gjson.ValidBytes(body) || !root.IsObject() {
		return info, fmt.Errorf("request body must be a JSON object")
	}
	if seedanceHasCallback(root) {
		return info, fmt.Errorf("Seedance callbacks (callback_url) are not supported; poll the task ID instead")
	}
	if !seedanceUniqueFields(root, "model", "content", "resolution", "draft", "draft_task", "service_tier", "sku", "billing_sku", "unit_price", "output_price_per_token") {
		return info, fmt.Errorf("ambiguous Seedance request fields")
	}
	model := root.Get("model")
	if model.Type != gjson.String || strings.TrimSpace(model.String()) == "" {
		return info, fmt.Errorf("model is required")
	}
	info.Model = strings.TrimSpace(model.String())
	if isSeedancePricingKey(info.Model) {
		return info, fmt.Errorf("internal Seedance pricing keys are not models")
	}
	for _, field := range []string{"sku", "billing_sku", "unit_price", "output_price_per_token"} {
		if root.Get(field).Exists() {
			return info, fmt.Errorf("Seedance pricing must not be specified by the client")
		}
	}
	if draft := root.Get("draft"); (draft.Exists() && draft.Type != gjson.False) || root.Get("draft_task").Exists() {
		return info, fmt.Errorf("Seedance draft mode is not priced")
	}
	if tier := root.Get("service_tier"); tier.Exists() && (tier.Type != gjson.String || tier.String() != "default") {
		return info, fmt.Errorf("only the default Seedance service_tier is priced")
	}
	info.Resolution = "720p" // Ark's documented default for the priced families.
	if resolution := root.Get("resolution"); resolution.Exists() {
		info.Resolution = strings.ToLower(strings.TrimSpace(resolution.String()))
		switch info.Resolution {
		case "480p", "720p", "1080p", "4k":
		default:
			return info, fmt.Errorf("unsupported Seedance resolution")
		}
	}
	content := root.Get("content")
	items := content.Array()
	if !content.IsArray() || len(items) == 0 {
		return info, fmt.Errorf("content must be a non-empty array")
	}
	var texts []string
	var firstFrames, lastFrames, referenceImages, referenceVideos, referenceAudio int
	for _, item := range items {
		if !item.IsObject() || !seedanceUniqueFields(item, "type", "role", "text", "image_url", "video_url", "audio_url", "draft_task") {
			return info, fmt.Errorf("invalid Seedance content item")
		}
		typ, role := item.Get("type").String(), item.Get("role").String()
		// An item must not include a second form of media inconsistent with its type.
		for _, field := range []string{"video_url", "image_url", "audio_url", "draft_task"} {
			if typ != field && item.Get(field).Exists() {
				return info, fmt.Errorf("Seedance media must match its declared content type")
			}
		}
		switch typ {
		case "text":
			text := item.Get("text")
			if text.Type != gjson.String {
				return info, fmt.Errorf("Seedance text must be a string")
			}
			lower := strings.ToLower(text.String())
			if strings.Contains(lower, "--rs") || strings.Contains(lower, "--resolution") {
				return info, fmt.Errorf("set Seedance resolution in the top-level resolution field, not the prompt")
			}
			texts = append(texts, text.String())
		case "image_url":
			image := item.Get("image_url")
			imageURL := image.Get("url")
			if !image.IsObject() || !seedanceUniqueFields(image, "url") || imageURL.Type != gjson.String || strings.TrimSpace(imageURL.String()) == "" {
				return info, fmt.Errorf("invalid Seedance image_url")
			}
			switch role {
			case "", "first_frame":
				firstFrames++
			case "last_frame":
				lastFrames++
			case "reference_image":
				referenceImages++
			default:
				return info, fmt.Errorf("invalid Seedance image_url role")
			}
			info.InputImageURLs = append(info.InputImageURLs, imageURL.String())
		case "video_url":
			video := item.Get("video_url")
			videoURL := video.Get("url")
			if role != "reference_video" || !video.IsObject() || !seedanceUniqueFields(video, "url") || videoURL.Type != gjson.String || !validSeedanceVideoReference(videoURL.String()) {
				return info, fmt.Errorf("Seedance reference video requires role reference_video and an HTTP(S) or asset:// video_url")
			}
			referenceVideos++
		case "audio_url":
			audio := item.Get("audio_url")
			audioURL := audio.Get("url")
			if role != "reference_audio" || !audio.IsObject() || !seedanceUniqueFields(audio, "url") || audioURL.Type != gjson.String || strings.TrimSpace(audioURL.String()) == "" {
				return info, fmt.Errorf("Seedance reference audio requires role reference_audio and an audio_url object with a non-empty URL")
			}
			referenceAudio++
		case "draft_task":
			return info, fmt.Errorf("Seedance draft tasks are not priced")
		default:
			return info, fmt.Errorf("unsupported Seedance content type")
		}
	}
	if referenceVideos > 3 || firstFrames > 1 || lastFrames > 1 || (lastFrames != 0 && firstFrames == 0) ||
		((firstFrames != 0 || lastFrames != 0) && (referenceVideos != 0 || referenceImages != 0 || referenceAudio != 0)) ||
		(referenceAudio != 0 && referenceVideos == 0 && referenceImages == 0) {
		return info, fmt.Errorf("unsupported combination of Seedance frames or reference media")
	}
	info.HasReferenceVideo = referenceVideos != 0
	info.Prompt = strings.Join(texts, "\n")
	return info, nil
}

// A provider callback bypasses the gateway's response projection and settlement.
// Examine each decoded top-level key, not its value (or free-form prompt text).
func seedanceHasCallback(root gjson.Result) bool {
	found := false
	root.ForEach(func(k, _ gjson.Result) bool {
		name := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(k.String(), "_", ""), "-", ""))
		switch name {
		case "callback", "callbackurl", "webhook", "webhookurl":
			found = true
		}
		return !found
	})
	return found
}

// Refuse duplicate and non-canonical spellings of spec fields. Otherwise a
// downstream JSON decoder could read a different value than the quote parser.
func seedanceUniqueFields(object gjson.Result, fields ...string) bool {
	seen := make(map[string]bool, len(fields))
	unique := true
	object.ForEach(func(k, _ gjson.Result) bool {
		name := k.String()
		for _, field := range fields {
			if strings.EqualFold(name, field) {
				unique = !seen[field] && name == field && k.Raw == `"`+field+`"`
				seen[field] = true
				return unique
			}
		}
		return true
	})
	return unique
}

func validSeedanceVideoReference(value string) bool {
	if value == "" || strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return true
	case "asset":
		return isSafeUpstreamPathSegment(u.Host) && u.Path == "" && u.RawQuery == "" && !u.ForceQuery
	default:
		return false
	}
}

func buildSeedanceURL(base string, endpoint SeedanceEndpoint, rawID string) (string, error) {
	base = strings.TrimRight(base, "/")
	if !strings.HasSuffix(base, "/v3") {
		base += "/api/v3"
	}
	base += "/contents/generations/tasks"
	switch endpoint {
	case SeedanceEndpointCreate:
		return base, nil
	case SeedanceEndpointStatus, SeedanceEndpointDelete:
		if err := validateUpstreamPathSegment("Seedance task ID", rawID); err != nil {
			return "", err
		}
		return base + "/" + rawID, nil
	default:
		return "", fmt.Errorf("invalid Seedance endpoint")
	}
}

// Project known native fields individually. In particular neither content, usage,
// nor error is safe to copy wholesale from an Ark-compatible provider.
func seedancePublicStatus(body []byte, taskKey string) (gin.H, error) {
	root := gjson.ParseBytes(body)
	if !seedanceUniqueFields(root, "id", "status", "usage") || !seedanceUniqueFields(root.Get("usage"), "completion_tokens") {
		return nil, fmt.Errorf("ambiguous seedance status response")
	}
	o, err := readSeedanceObservation(body, taskKey)
	if err != nil {
		return nil, err
	}
	out := gin.H{"id": o.ID, "status": o.Status}
	switch o.Status {
	case "queued", "running", "expired", "cancelled", "canceled":
	case "failed":
		out["error"] = gin.H{"code": "task_failed", "message": "Video generation failed"}
	case "succeeded":
		content := gin.H{}
		for _, field := range []string{"video_url", "last_frame_url"} {
			v := root.Get("content." + field)
			if v.Type != gjson.String {
				continue
			}
			u, err := url.Parse(v.String())
			if err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil {
				content[field] = v.String() // keep signed result URLs intact
			}
		}
		if len(content) != 0 {
			out["content"] = content
		}
	default:
		return nil, fmt.Errorf("unrecognized seedance task status")
	}
	if n := o.Usage.CompletionTokens; n != nil && *n >= 0 {
		out["usage"] = gin.H{"completion_tokens": *n}
	}
	if v := root.Get("model"); v.Type == gjson.String && seedanceModelFamily(v.String()) != "" {
		out["model"] = v.String()
	}
	for _, field := range []string{"created_at", "updated_at", "seed", "duration", "frames", "framespersecond"} {
		if v := root.Get(field); v.Type == gjson.Number {
			if n, err := strconv.ParseInt(v.Raw, 10, 64); err == nil {
				out[field] = n
			}
		}
	}
	if v := root.Get("generate_audio"); v.Type == gjson.True || v.Type == gjson.False {
		out["generate_audio"] = v.Bool()
	}
	switch v := root.Get("resolution").String(); v {
	case "480p", "720p", "1080p", "4k":
		out["resolution"] = v
	}
	switch v := root.Get("ratio").String(); v {
	case "16:9", "9:16", "4:3", "3:4", "1:1", "21:9", "adaptive":
		out["ratio"] = v
	}
	return out, nil
}

// ForwardSeedance keeps the original provider response only for internal use.
// beforeSuccess may persist ownership or settle raw usage before exposing the projected response.
// Never retry an asynchronous create: even a transport error may hide an accepted job.
func (s *OpenAIGatewayService) ForwardSeedance(ctx context.Context, c *gin.Context, account *Account, endpoint SeedanceEndpoint, taskID string, create *SeedanceCreate, beforeSuccess func(*OpenAIForwardResult) error) (*OpenAIForwardResult, error) {
	if !account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilitySeedance) {
		return nil, fmt.Errorf("seedance requires an opted-in OpenAI API key account with a custom base URL")
	}
	base, err := s.validateUpstreamBaseURL(account.GetCredential("base_url"))
	if err != nil {
		return nil, err
	}
	rawID := strings.TrimPrefix(taskID, "seedance:")
	target, err := buildSeedanceURL(base, endpoint, rawID)
	if err != nil {
		return nil, err
	}
	method := http.MethodGet
	var model, upstreamModel string
	var body []byte
	switch endpoint {
	case SeedanceEndpointCreate:
		if create == nil || create.quote.AccountID != account.ID || beforeSuccess == nil {
			return nil, fmt.Errorf("Seedance create requires a prepared quote and task recorder")
		}
		model, upstreamModel = create.quote.RequestedModel, create.quote.UpstreamModel
		body = create.body
		if seedanceHasCallback(gjson.ParseBytes(body)) {
			return nil, fmt.Errorf("Seedance callbacks (callback_url) are not supported; poll the task ID instead")
		}
		method = http.MethodPost
	case SeedanceEndpointDelete:
		method = http.MethodDelete
	}
	token := strings.TrimSpace(account.GetCredential("api_key"))
	if token == "" {
		return nil, fmt.Errorf("seedance account missing api_key")
	}
	started := time.Now()
	// Do not let a 307/308 replay a potentially paid create, or send the account key to a redirect target.
	req, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(ctx), method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	resp, err := s.httpUpstream.Do(req, proxy, account.ID, account.Concurrency)
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	responseBody, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Never forward a provider Location, request ID, price header, or error body.
		code := resp.StatusCode
		if code < 400 || code > 599 {
			code = http.StatusBadGateway
		}
		c.JSON(code, gin.H{"error": gin.H{"code": "upstream_error", "message": "Failed to process Seedance task"}})
		return nil, fmt.Errorf("seedance upstream status %d", resp.StatusCode)
	}
	var public gin.H
	result := &OpenAIForwardResult{Model: model, BillingModel: model, UpstreamModel: upstreamModel, Duration: time.Since(started), ResponseHeaders: resp.Header.Clone(), ResponseBody: responseBody}
	switch endpoint {
	case SeedanceEndpointCreate:
		root := gjson.ParseBytes(responseBody)
		id := root.Get("id")
		if !gjson.ValidBytes(responseBody) || !root.IsObject() || !seedanceUniqueFields(root, "id") || id.Type != gjson.String || !isSafeUpstreamPathSegment(id.String()) {
			return nil, fmt.Errorf("seedance create response missing or invalid task ID")
		}
		result.ResponseID = SeedanceTaskKey(id.String())
		public = gin.H{"id": id.String()}
	case SeedanceEndpointStatus:
		result.ResponseID = SeedanceTaskKey(rawID)
		public, err = seedancePublicStatus(responseBody, result.ResponseID)
		if err != nil {
			return nil, err
		}
		result.UpstreamModel = gjson.GetBytes(responseBody, "model").String()
		if gjson.GetBytes(responseBody, "status").String() == "succeeded" {
			result.Usage.OutputTokens = max(0, int(gjson.GetBytes(responseBody, "usage.completion_tokens").Int()))
		}
	}
	if beforeSuccess != nil {
		if err := beforeSuccess(result); err != nil {
			return nil, err
		}
	}
	if endpoint == SeedanceEndpointDelete {
		c.Status(resp.StatusCode) // DELETE is an acknowledgement, never return the provider body.
		c.Writer.WriteHeaderNow()
	} else {
		c.JSON(resp.StatusCode, public)
	}
	return result, nil
}

// SelectSeedanceTaskAccount rechecks the bound account. Task lookups can neither
// fall back to another account nor bind/refresh an ordinary sticky session.
func (s *OpenAIGatewayService) SelectSeedanceTaskAccount(ctx context.Context, groupID *int64, boundAccountID int64, requestedModel string, userID int64) (*AccountSelectionResult, error) {
	return s.selectBoundVideoTaskAccount(ctx, groupID, boundAccountID, requestedModel, userID, OpenAIEndpointCapabilitySeedance)
}

func (s *OpenAIGatewayService) SelectGlobalAIOPCV2TaskAccount(ctx context.Context, groupID *int64, boundAccountID int64, requestedModel string, userID int64) (*AccountSelectionResult, error) {
	return s.selectBoundVideoTaskAccount(ctx, groupID, boundAccountID, requestedModel, userID, OpenAIEndpointCapabilityGlobalAIOPCV2)
}

func (s *OpenAIGatewayService) selectBoundVideoTaskAccount(ctx context.Context, groupID *int64, boundAccountID int64, requestedModel string, userID int64, capability OpenAIEndpointCapability) (*AccountSelectionResult, error) {
	pinnedID, pinned := pinnedAccountIDFromContext(ctx)
	if boundAccountID <= 0 || (pinned && pinnedID != boundAccountID) {
		return nil, ErrNoAvailableAccounts
	}
	ctx = s.withOpenAIQuotaAutoPauseContext(withAccountPoolUserID(ctx, userID))
	account, err := s.accountRepo.GetByID(ctx, boundAccountID)
	if err != nil {
		return nil, err
	}
	if account == nil || account.ID != boundAccountID {
		return nil, ErrNoAvailableAccounts
	}
	// Local private pools select a user's own account across groups; shared
	// and managed pinned accounts must retain their group membership.
	private := !pinned && accountIsOwnedPrivatePoolAccount(account, userID) &&
		(accountPoolStrategyUsesPrivateOnly(ctx) || accountPoolStrategyIsPrivateFirst(ctx))
	if !private && (!openAIStickyAccountMatchesGroup(account, groupID) || (!pinned && !accountAllowedByAPIKeyPoolStrategy(ctx, account, userID))) {
		return nil, ErrNoAvailableAccounts
	}
	scheduler := &defaultOpenAIAccountScheduler{service: s}
	req := OpenAIAccountScheduleRequest{GroupID: groupID, RequestedModel: requestedModel, RequiredCapability: capability, RequiredAccountCapability: AccountCapabilityVideo}
	if !account.IsSchedulableForModelWithContext(ctx, requestedModel) || !scheduler.isAccountRequestCompatible(ctx, account, req) || !scheduler.parentHealthy(account, ctx) {
		return nil, ErrNoAvailableAccounts
	}
	slot, err := s.tryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
	if err != nil {
		return nil, err
	}
	if slot.Acquired {
		return &AccountSelectionResult{Account: account, Acquired: true, ReleaseFunc: slot.ReleaseFunc}, nil
	}
	cfg := s.schedulingConfig()
	return &AccountSelectionResult{Account: account, WaitPlan: &AccountWaitPlan{AccountID: account.ID, MaxConcurrency: account.Concurrency, Timeout: cfg.StickySessionWaitTimeout, MaxWaiting: cfg.StickySessionMaxWaiting}}, nil
}
