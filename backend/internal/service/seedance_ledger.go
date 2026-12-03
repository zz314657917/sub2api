package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

var (
	ErrSeedanceTaskNotFound = errors.New("seedance task not found")
	ErrSeedanceTaskConflict = errors.New("seedance task id already bound")
)

func validSeedanceTaskKey(key string) bool {
	id, ok := strings.CutPrefix(key, "seedance:")
	return ok && isSafeUpstreamPathSegment(id)
}

func seedanceBillingID(taskKey string) string {
	// usage_logs.request_id may be limited to 64 bytes. Use a separator that
	// cannot appear in a native ID so a short ID cannot alias a hashed one.
	if len(taskKey) <= 64 {
		return taskKey
	}
	h := sha256.Sum256([]byte(taskKey))
	return "seedance:#" + base64.RawURLEncoding.EncodeToString(h[:])
}

func seedancePrincipal(key *APIKey, user *User) bool {
	return user != nil && user.ID > 0 && key != nil && key.ID > 0 && key.UserID == user.ID &&
		(key.Group == nil || (key.GroupID != nil && key.Group.ID == *key.GroupID))
}

func seedanceOwned(t *OpenAIVideoTask, taskKey string, key *APIKey, user *User) bool {
	if !seedancePrincipal(key, user) || t == nil || t.TaskID != taskKey || t.Provider != OpenAIVideoTaskProviderArk || t.UserID != user.ID || t.APIKeyID != key.ID || t.AccountID <= 0 {
		return false
	}
	if t.GroupID == nil || key.GroupID == nil {
		return t.GroupID == key.GroupID
	}
	return *t.GroupID == *key.GroupID
}

func (s *OpenAIGatewayService) GetOwnedSeedanceTask(ctx context.Context, taskKey string, key *APIKey, user *User) (*OpenAIVideoTask, error) {
	t, err := s.seedanceTaskForPrincipal(ctx, taskKey, key, user)
	if err != nil {
		return nil, err
	}
	if !seedanceOwned(t, taskKey, key, user) {
		return nil, ErrSeedanceTaskNotFound
	}
	return t, nil
}

// ResolveOwnedSeedanceTask reconstructs the request-local key for a bound
// multi-group task. Never run weighted routing again or mutate the auth cache.
// The handler must validate the effective group's subscription before forwarding.
func (s *OpenAIGatewayService) ResolveOwnedSeedanceTask(ctx context.Context, taskKey string, key *APIKey, user *User) (*OpenAIVideoTask, *APIKey, error) {
	t, err := s.seedanceTaskForPrincipal(ctx, taskKey, key, user)
	if err != nil {
		return nil, nil, err
	}
	if t.GroupID == nil {
		return nil, nil, ErrSeedanceTaskNotFound
	}
	id := *t.GroupID
	if key.GroupID != nil && *key.GroupID == id {
		// Only the original default group may use the same fallback as POST.
		if !key.canFallbackToDefaultGroup(retailArkPath, "", t.Model, false) || key.Group.Platform != PlatformOpenAI || (!key.Group.IsSubscriptionType() && !user.CanBindGroup(id, key.Group.IsExclusive)) {
			return nil, nil, ErrSeedanceTaskNotFound
		}
		return t, key, nil
	}
	if key.PinnedAccountID > 0 {
		return nil, nil, ErrSeedanceTaskNotFound
	}
	g := key.routeGroupsByID()[id]
	if g == nil || !g.IsActive() || g.Platform != PlatformOpenAI || key.IsRouteGroupUnavailable(id) || !apiKeyRouteMatchesGroupScope(g, GroupRoutingScopeVideo) || (!g.IsSubscriptionType() && !user.CanBindGroup(id, g.IsExclusive)) {
		return nil, nil, ErrSeedanceTaskNotFound
	}
	for _, route := range key.MultiGroupRoutes {
		if route.GroupID != id || !route.Enabled || !apiKeyRouteMatchesModelRequest(route, g, t.Model, false) {
			continue
		}
		clone := *key
		clone.GroupID, clone.Group = &id, g
		u := *user
		u.UserGroupRPMOverrideGroupID, u.UserGroupRPMOverride = 0, nil
		clone.User = &u
		return t, &clone, nil
	}
	return nil, nil, ErrSeedanceTaskNotFound
}

func (s *OpenAIGatewayService) seedanceTaskForPrincipal(ctx context.Context, taskKey string, key *APIKey, user *User) (*OpenAIVideoTask, error) {
	if !validSeedanceTaskKey(taskKey) || !seedancePrincipal(key, user) {
		return nil, ErrSeedanceTaskNotFound
	}
	if s == nil || s.openaiVideoTaskRepo == nil {
		return nil, errors.New("seedance task storage unavailable")
	}
	t, err := s.openaiVideoTaskRepo.GetByTaskID(ctx, OpenAIVideoTaskProviderArk, taskKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSeedanceTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	if t == nil || t.TaskID != taskKey || t.Provider != OpenAIVideoTaskProviderArk || t.UserID != user.ID || t.APIKeyID != key.ID || t.AccountID <= 0 {
		return nil, ErrSeedanceTaskNotFound
	}
	return t, nil
}

// Stored exclusively in ark.submit_response, never in the native response body.
// Bind the quote to the returned ID as well as the identity/model resolved before POST.
type seedanceTaskQuote struct {
	SeedanceQuote
	TaskID    string `json:"task_id"`
	ChannelID int64  `json:"channel_id"`
}

func (q *SeedanceQuote) checkTaskBinding(userID, keyID, accountID int64, groupID *int64, requested, upstream string) error {
	if q == nil {
		return errors.New("missing seedance creation quote")
	}
	if err := q.validate(); err != nil {
		return err
	}
	if groupID == nil || q.UserID != userID || q.APIKeyID != keyID || q.AccountID != accountID || q.GroupID != *groupID || q.RequestedModel != requested || q.UpstreamModel != upstream {
		return errors.New("seedance quote binding mismatch")
	}
	return nil
}

func readSeedanceTaskQuote(t *OpenAIVideoTask) (*SeedanceQuote, error) {
	if t.SubmitResponse == nil { // ONLY SQL NULL identifies historical Ark pricing.
		return nil, nil
	}
	var snap seedanceTaskQuote
	if err := json.Unmarshal(t.SubmitResponse, &snap); err != nil {
		return nil, fmt.Errorf("invalid seedance quote: %w", err)
	}
	// encoding/json otherwise decodes missing and null scalars as zero values.
	// In particular, an explicitly free quote is not the same as a missing price.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(t.SubmitResponse, &fields); err != nil {
		return nil, err
	}
	required := [...]string{"task_id", "channel_id", "version", "sku", "family", "resolution", "has_reference_video", "unit", "pricing_source", "requested_model", "upstream_model", "user_id", "api_key_id", "group_id", "account_id", "base_output_price_per_token", "rate_multiplier", "output_price_per_token"}
	if len(fields) != len(required) {
		return nil, errors.New("incomplete or unknown seedance quote schema")
	}
	for _, name := range required {
		if value := fields[name]; len(value) == 0 || string(value) == "null" {
			return nil, fmt.Errorf("missing seedance quote field %s", name)
		}
	}
	// Deleting a channel clears the task FK, not the immutable creation quote.
	if snap.TaskID != t.TaskID || snap.ChannelID < 0 || (t.ChannelID != 0 && snap.ChannelID != t.ChannelID) || snap.SKU != t.BillingModel || t.Model != t.OriginalModel {
		return nil, errors.New("seedance quote task mismatch")
	}
	if err := snap.checkTaskBinding(t.UserID, t.APIKeyID, t.AccountID, t.GroupID, t.Model, t.UpstreamModel); err != nil {
		return nil, err
	}
	return &snap.SeedanceQuote, nil
}

func frozenSeedanceCost(q *SeedanceQuote, tokens int) (*CostBreakdown, error) {
	base := float64(tokens) * q.BaseOutputPricePerToken
	actual := float64(tokens) * q.OutputPricePerToken
	if tokens < 0 || math.IsInf(base, 0) || math.IsInf(actual, 0) {
		return nil, errors.New("invalid measured seedance cost")
	}
	// Round the extended charge (never the unit price) exactly as the ledger does.
	// This also makes the stored usage amount agree for fractional sub-cent charges.
	return &CostBreakdown{BillingMode: string(BillingModeToken), OutputCost: base, TotalCost: base, ActualCost: QuantizeUsageBillingAmount(actual)}, nil
}

func (s *OpenAIGatewayService) RecordSeedanceTask(ctx context.Context, in *OpenAIVideoTaskRecordInput) error {
	if s == nil || s.openaiVideoTaskRepo == nil || in == nil || in.Result == nil || !validSeedanceTaskKey(in.Result.ResponseID) || !seedancePrincipal(in.APIKey, in.User) || in.Account == nil || in.Account.ID <= 0 || !in.Account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilitySeedance) {
		return errors.New("incomplete seedance creation snapshot")
	}
	model := firstNonEmptyString(in.OriginalModel, in.Result.Model)
	if model == "" {
		return errors.New("seedance creation model is missing")
	}
	if err := in.Quote.checkTaskBinding(in.User.ID, in.APIKey.ID, in.Account.ID, in.APIKey.GroupID, model, in.Result.UpstreamModel); err != nil {
		return err
	}
	snapshot, err := json.Marshal(seedanceTaskQuote{SeedanceQuote: *in.Quote, TaskID: in.Result.ResponseID, ChannelID: in.ChannelID})
	if err != nil {
		return err
	}
	_, err = s.openaiVideoTaskRepo.UpsertSubmitted(ctx, &OpenAIVideoTaskUpsertInput{
		TaskID: in.Result.ResponseID, Provider: OpenAIVideoTaskProviderArk, UserID: in.User.ID, APIKeyID: in.APIKey.ID, GroupID: in.APIKey.GroupID, AccountID: in.Account.ID,
		Model: model, BillingModel: in.Quote.SKU, UpstreamModel: in.Result.UpstreamModel, ChannelID: in.ChannelID, OriginalModel: model, ChannelMappedModel: in.ChannelMappedModel, BillingModelSource: in.BillingModelSource, ModelMappingChain: in.ModelMappingChain,
		RequestPayloadHash: in.RequestPayloadHash, Status: "submitted", SubmitResponse: snapshot,
	})
	return err
}

type seedanceObservation struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Usage  struct {
		CompletionTokens *int `json:"completion_tokens,omitempty"`
	} `json:"usage"`
}

func readSeedanceObservation(body []byte, taskKey string) (seedanceObservation, error) {
	var o seedanceObservation
	if err := json.Unmarshal(body, &o); err != nil {
		return o, err
	}
	if !isSafeUpstreamPathSegment(o.ID) || SeedanceTaskKey(o.ID) != taskKey || o.Status == "" {
		return o, errors.New("invalid seedance task status response")
	}
	if o.Status == "succeeded" && (o.Usage.CompletionTokens == nil || *o.Usage.CompletionTokens < 0) {
		return o, errors.New("missing or negative seedance completion_tokens")
	}
	return o, nil
}

var ErrSeedanceSettlementPending = errors.New("seedance settlement not yet confirmed")

func (s *OpenAIGatewayService) checkSeedanceDelivery(t *OpenAIVideoTask, observed string) error {
	if observed != "succeeded" {
		return nil
	}
	if t == nil || t.Status != "succeeded" || t.BillingStatus == OpenAIVideoTaskBillingFailedNoCost {
		return errors.New("inconsistent seedance success observation")
	}
	if (s.cfg == nil || s.cfg.RunMode != config.RunModeSimple) && (t.BillingStatus != OpenAIVideoTaskBillingCharged || t.UsageLogID == nil || *t.UsageLogID <= 0) {
		return ErrSeedanceSettlementPending
	}
	return nil
}

func (s *OpenAIGatewayService) SettleSeedanceTask(ctx context.Context, in *OpenAIVideoTaskSettleInput) error {
	if in == nil {
		return ErrSeedanceTaskNotFound
	}
	t, err := s.GetOwnedSeedanceTask(ctx, in.TaskID, in.APIKey, in.User)
	if err != nil {
		return err
	}
	if in.Account == nil || in.Account.ID != t.AccountID {
		return ErrSeedanceTaskNotFound
	}
	o, err := readSeedanceObservation(in.StatusBody, t.TaskID)
	if err != nil {
		return err
	}
	observed := o.Status
	if t.BillingStatus == OpenAIVideoTaskBillingCharged || t.BillingStatus == OpenAIVideoTaskBillingFailedNoCost {
		return s.checkSeedanceDelivery(t, observed)
	}
	if t.CompletedAt == nil {
		billingStatus := OpenAIVideoTaskBillingPending
		switch o.Status {
		case "succeeded":
		case "failed", "cancelled", "canceled", "expired":
			billingStatus = OpenAIVideoTaskBillingFailedNoCost
		default:
			return nil
		}
		// Persist only terminal evidence, not signed CDN URLs, prompts or metadata.
		body, err := json.Marshal(o)
		if err != nil {
			return err
		}
		t, err = s.openaiVideoTaskRepo.UpdateStatus(ctx, &OpenAIVideoTaskStatusUpdate{Provider: OpenAIVideoTaskProviderArk, TaskID: in.TaskID, Status: o.Status, BillingStatus: billingStatus, LastStatusResponse: body})
		if err != nil {
			return err
		}
	}
	if !seedanceOwned(t, in.TaskID, in.APIKey, in.User) || t.AccountID != in.Account.ID {
		return ErrSeedanceTaskNotFound
	}
	if t.Status != "succeeded" || t.BillingStatus != OpenAIVideoTaskBillingPending {
		return s.checkSeedanceDelivery(t, observed)
	}
	o, err = readSeedanceObservation(t.LastStatusResponse, t.TaskID)
	if err != nil {
		return err
	}
	if o.Status != "succeeded" {
		return errors.New("inconsistent seedance terminal evidence")
	}
	if s.billingService == nil || s.usageLogRepo == nil {
		return ErrBillingServiceUnavailable
	}
	if s.cfg == nil || s.cfg.RunMode != config.RunModeSimple {
		_, durable := s.usageLogRepo.(UsageBillingSettlementRepository)
		_, ownership := s.usageLogRepo.(UsageBillingSettlementOwnershipRepository)
		if !durable || !ownership || s.usageBillingRepo == nil {
			return ErrBillingServiceUnavailable
		}
	}
	quote, err := readSeedanceTaskQuote(t)
	if err != nil {
		return err
	}
	billingTier := ""
	if quote != nil {
		billingTier = quote.SKU // Audit label only; never a routable model.
	}
	requestID := seedanceBillingID(t.TaskID)
	billingModel := t.BillingModel
	if t.BillingModelSource == BillingModelSourceUpstream {
		billingModel = firstNonEmptyString(t.UpstreamModel, billingModel)
	}
	err = s.RecordUsage(ctx, &OpenAIRecordUsageInput{
		Result: &OpenAIForwardResult{RequestID: requestID, Model: t.Model, BillingModel: billingModel, UpstreamModel: t.UpstreamModel, Usage: OpenAIUsage{OutputTokens: *o.Usage.CompletionTokens}, Duration: time.Since(t.CreatedAt)},
		APIKey: in.APIKey, User: in.User, Account: in.Account, Subscription: in.Subscription, InboundEndpoint: in.InboundEndpoint, UpstreamEndpoint: in.UpstreamEndpoint, UserAgent: in.UserAgent, IPAddress: in.IPAddress, APIKeyService: in.APIKeyService,
		RequestPayloadHash: firstNonEmptyString(t.RequestPayloadHash, HashUsageRequestPayload([]byte(t.TaskID))), RequestStartedAt: t.CreatedAt, RequestIDOverride: requestID, MediaType: "video", seedanceTokenBilling: true, seedanceQuote: quote, BillingTierOverride: billingTier,
		ChannelUsageFields: ChannelUsageFields{ChannelID: t.ChannelID, OriginalModel: t.OriginalModel, ChannelMappedModel: t.ChannelMappedModel, BillingModelSource: t.BillingModelSource, ModelMappingChain: t.ModelMappingChain},
	})
	if err != nil {
		return err
	}
	t, err = s.openaiVideoTaskRepo.UpdateStatus(ctx, &OpenAIVideoTaskStatusUpdate{Provider: OpenAIVideoTaskProviderArk, TaskID: in.TaskID, SettlementRequestID: requestID})
	if err != nil {
		return err
	}
	return s.checkSeedanceDelivery(t, observed)
}

// Select a real output-token rate, not an implicit zero or a video-second price.
// Ark usage contains no input/context tokens, so interval selection uses zero.
func (s *OpenAIGatewayService) seedanceTokenCost(ctx context.Context, key *APIKey, models []string, tokens UsageTokens, multiplier float64) (*CostBreakdown, error) {
	r := s.resolver
	if r == nil {
		r = NewModelPricingResolver(nil, s.billingService)
	}
	for _, model := range models {
		resolved := r.Resolve(ctx, PricingInput{Model: model, GroupID: key.GroupID, Group: key.Group})
		if resolved.Mode != BillingModeToken {
			return nil, fmt.Errorf("seedance model %s requires token pricing, got %s: %w", model, resolved.Mode, ErrModelPricingUnavailable)
		}
		price := r.GetIntervalPricing(resolved, 0)
		explicit := false
		if iv := FindMatchingInterval(resolved.Intervals, 0); iv != nil {
			explicit = iv.OutputPrice != nil
		} else if len(resolved.Intervals) == 0 && resolved.channelPricing != nil {
			explicit = resolved.channelPricing.OutputPrice != nil
		}
		if price == nil || price.OutputPricePerToken < 0 || (price.OutputPricePerToken == 0 && !explicit) {
			continue
		}
		return s.billingService.CalculateCostUnified(CostInput{Ctx: ctx, Model: model, GroupID: key.GroupID, Group: key.Group, Tokens: tokens, RateMultiplier: multiplier, Resolver: r, Resolved: resolved})
	}
	return nil, fmt.Errorf("seedance output token price for %v: %w", models, ErrModelPricingUnavailable)
}
