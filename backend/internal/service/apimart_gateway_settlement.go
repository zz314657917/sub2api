package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// The retry ticket binds a read-only provider lookup to the original bridge user,
// selected account and credential. It cannot authorize generation or settlement.
type studioImageTicket struct {
	Account                  int64
	User, Group, Model, Task string
	Created                  int64
}

func studioImageMAC(a *Account, data []byte) []byte {
	mac := hmac.New(sha256.New, []byte(strings.TrimSpace(a.GetCredential("api_key"))))
	mac.Write([]byte("sub2api/studio/apimart/image/v1\x00"))
	mac.Write(data)
	return mac.Sum(nil)
}
func (t studioImageTicket) sign(a *Account) string {
	if t.User == "" || !apimartIdentifier(t.Task) || APIMartCredentialHash(a) == "" {
		return ""
	}
	data, _ := json.Marshal(t)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(data) + "." + enc.EncodeToString(studioImageMAC(a, data))
}
func (s *OpenAIGatewayService) LookupStudioImageCost(ctx context.Context, user, group, task, token string) (map[string]any, error) {
	invalid := errors.New("original image receipt unavailable")
	if !IsStudioBridgeGatewayContext(ctx) || s == nil || s.accountRepo == nil || len(token) > 2048 {
		return nil, invalid
	}
	payload, signature, ok := strings.Cut(token, ".")
	enc := base64.RawURLEncoding
	data, e := enc.DecodeString(payload)
	sig, se := enc.DecodeString(signature)
	var t studioImageTicket
	if !ok || e != nil || se != nil || len(sig) != sha256.Size || json.Unmarshal(data, &t) != nil || t.User == "" || t.User != user || t.Group != group || t.Task != task || !apimartIdentifier(task) || t.Account <= 0 {
		return nil, invalid
	}
	a, e := s.accountRepo.GetByID(ctx, t.Account)
	if e != nil || a == nil || a.ID != t.Account || APIMartCredentialHash(a) == "" || !hmac.Equal(sig, studioImageMAC(a, data)) {
		return nil, invalid
	}
	actual, e := NewAPIMartBillingClient(s.httpUpstream).APIMartActualLookup(ctx, a, APIMartActualQuery{AccountID: a.ID, Model: t.Model, TaskID: t.Task, CreatedAt: time.Unix(t.Created, 0)})
	if e != nil || actual == nil {
		return nil, invalid
	}
	return map[string]any{"task_id": task, "account_id": a.ID, "status": "completed", "credits_cost": actual.Credits}, nil
}

// A local usage ID (or a Responses body ID) is not a provider billing receipt.
// Only the account selected by the forwarder and the model actually sent can identify the supplier.
func apimartReceiptID(id string) string {
	id = strings.TrimSpace(id)
	if !apimartIdentifier(id) {
		return ""
	}
	return id
}

func newAPIMartGatewayIntent(ctx context.Context, account *Account, kind, wireModel string, fields ChannelUsageFields, models ...string) *APIMartSettlementIntent {
	if IsStudioBridgeGatewayContext(ctx) || !apimartActualsEligible(account, wireModel, fields, models...) {
		return nil
	}
	return &APIMartSettlementIntent{Version: 1, Kind: kind, Model: strings.TrimSpace(wireModel), CredentialHash: APIMartCredentialHash(account)}
}

func apimartActualsEligible(account *Account, wireModel string, fields ChannelUsageFields, models ...string) bool {
	if !IsAPIMartBillingAccount(account) || account.IsGlobalAIOPCV2() || strings.TrimSpace(wireModel) == "" {
		return false
	}
	for _, model := range append(models, wireModel, fields.OriginalModel, fields.ChannelMappedModel) {
		if isAPIMartGPTImage2Model(model) || (model != "" && isAPIMartGPTImage2Model(account.GetMappedModel(model))) {
			return false
		}
	}
	for _, model := range strings.Split(fields.ModelMappingChain, "→") {
		if isAPIMartGPTImage2Model(model) {
			return false
		}
	}
	return true
}

func (s *OpenAIGatewayService) apimartUsageIntent(ctx context.Context, in *OpenAIRecordUsageInput, billingModels []string, cost *CostBreakdown, rate float64) *APIMartSettlementIntent {
	// Video intents belong to create/bind, never to polling (including historical tasks).
	if in.MediaType == "video" || in.CyberBlocked || in.seedanceQuote != nil || in.seedanceTokenBilling {
		return nil
	}
	r := in.Result
	kind := "chat"
	if r.ImageCount > 0 || r.ImageProcurementOnly || IsImageGenerationEndpoint(in.InboundEndpoint) {
		kind = "image"
		if r.ImageCount == 0 && (!r.ImageProcurementOnly || len(r.APIMartTaskIDs) == 0) {
			return nil
		}
		// Legacy measured image usage may contain only the old cost override and
		// a redacted account. It is already priced, not a new supplier submission.
		if r.CostOverride != nil && len(r.APIMartTaskIDs) == 0 && r.APIMartRequestID == "" && r.ResponseHeaders.Get("X-Oneapi-Request-Id") == "" && APIMartCredentialHash(in.Account) == "" {
			return nil
		}
	}
	i := newAPIMartGatewayIntent(ctx, in.Account, kind, firstNonEmptyString(r.UpstreamModel, r.Model), in.ChannelUsageFields, r.Model, r.BillingModel)
	if i == nil {
		return nil
	}
	for _, id := range r.APIMartTaskIDs {
		if apimartReceiptID(id) == "" {
			if r.ImageProcurementOnly {
				return nil
			}
			i.TaskIDs = nil
			break
		}
		i.TaskIDs = append(i.TaskIDs, id)
	}
	i.RequestID = apimartReceiptID(r.APIMartRequestID)
	// WebSocket handshakes can be reused across turns: never use their response headers as receipts.
	if i.RequestID == "" && !r.OpenAIWSMode {
		i.RequestID = apimartReceiptID(r.ResponseHeaders.Get("X-Oneapi-Request-Id"))
	}
	if len(r.APIMartTaskIDs) > 0 {
		i.RequestID = ""
	}
	i.Policy = "cost_multiplier"
	i.Multiplier = rate
	if kind == "image" && len(i.TaskIDs) > 0 {
		i.TaskActualUSD = r.APIMartTaskActualUSD
		if r.ImageProcurementOnly {
			i.Policy = "fixed" // retain procurement now or on reconciliation; never charge the caller
			i.Multiplier = 0
			if len(i.TaskIDs) == len(i.TaskActualUSD) {
				total := 0.
				for _, id := range i.TaskIDs {
					total += i.TaskActualUSD[id]
				}
				i.ActualUSD = &total
			}
			return i
		}
		if r.CostOverride != nil {
			actual := r.CostOverride.TotalCost
			i.ActualUSD = &actual
		}
		return i
	}
	for _, model := range billingModels {
		if s.resolveOpenAIChannelPricing(ctx, model, in.APIKey) != nil {
			i.Policy = "fixed"
			i.FixedAmount = cost.ActualCost
			break
		}
	}
	return i
}

// The non-OpenAI native adapters use the same account/receipt boundary and keep
// their existing configured sale prices. Never register cache storage housekeeping.
func (s *GatewayService) apimartNativeUsageIntent(ctx context.Context, in *recordUsageCoreInput, model string, cost *CostBreakdown, rate float64) *APIMartSettlementIntent {
	r := in.Result
	if isCacheStorageOnlyResult(r) {
		return nil
	}
	kind := "chat"
	if r.ImageCount > 0 {
		kind = "image"
	}
	i := newAPIMartGatewayIntent(ctx, in.Account, kind, firstNonEmptyString(r.UpstreamModel, r.Model), in.ChannelUsageFields, r.Model)
	if i == nil {
		return nil
	}
	i.RequestID = apimartReceiptID(r.APIMartRequestID)
	i.Policy = "cost_multiplier"
	i.Multiplier = rate
	if s.resolveChannelPricing(ctx, model, in.APIKey) != nil {
		i.Policy = "fixed"
		i.FixedAmount = cost.ActualCost
	}
	return i
}

func apimartVideoIntent(ctx context.Context, in *OpenAIVideoTaskRecordInput, quoted float64) *APIMartSettlementIntent {
	r := in.Result
	i := newAPIMartGatewayIntent(ctx, in.Account, "video", firstNonEmptyString(r.UpstreamModel, r.Model), in.ChannelUsageFields, r.Model, r.BillingModel)
	if i == nil {
		return nil
	}
	i.TaskIDs = []string{r.VideoTaskID}
	i.Policy = "fixed"
	i.FixedAmount = quoted
	if in.EstimatedCost != nil && in.EstimatedCost.apimartVideoAdmissionRate != nil {
		rate := *in.EstimatedCost.apimartVideoAdmissionRate
		i.Policy, i.Multiplier, i.ExplicitVideoMultiplier = "cost_multiplier", rate, &rate
		if in.ReservedCost == 0 && in.Subscription != nil && in.Subscription.ID > 0 {
			id := in.Subscription.ID
			i.VideoSubscriptionID = &id
		}
	}
	return i
}

// Only a numeric administrator setting on the selected supplier authorizes cost-based video sales.
// Group, membership and account statistics multipliers have different meanings.
func apimartAdminVideoCostMultiplier(a *Account) (float64, bool) {
	if !IsAPIMartBillingAccount(a) || a.Platform != PlatformOpenAI || a.IsGlobalAIOPCV2() || a.OwnerUserID != nil {
		return 0, false
	}
	var rate float64
	switch v := a.Credentials["apimart_video_cost_multiplier"].(type) {
	case float64:
		rate = v
	case json.Number:
		var err error
		rate, err = v.Float64()
		if err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return rate, rate > 0 && validAPIMartMoney(rate)
}
