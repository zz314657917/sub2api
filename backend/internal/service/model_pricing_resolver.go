package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// PricingSource 定价来源标识
const (
	PricingSourceGroup    = "group"
	PricingSourceChannel  = "channel"
	PricingSourceLiteLLM  = "litellm"
	PricingSourceFallback = "fallback"
)

// ResolvedPricing 统一定价解析结果
type ResolvedPricing struct {
	// Mode 计费模式
	Mode BillingMode

	// Token 模式：基础定价（来自 LiteLLM 或 fallback）
	BasePricing *ModelPricing

	// Token 模式：区间定价列表（如有，覆盖 BasePricing 中的对应字段）
	Intervals []PricingInterval

	// 按次/图片模式：分层定价
	RequestTiers []PricingInterval

	// 按次/图片模式：默认价格（未命中层级时使用）
	DefaultPerRequestPrice float64

	// 来源标识
	Source string // "channel", "litellm", "fallback"

	// 是否支持缓存细分
	SupportsCacheBreakdown bool

	// 渠道定价原始配置，供区间定价补充图片输入/输出价格。
	channelPricing *ChannelModelPricing

	longContextPricingEnabled bool
}

// ModelPricingResolver 统一模型定价解析器。
// 解析链：Channel → LiteLLM → Fallback。
type ModelPricingResolver struct {
	channelService *ChannelService
	billingService *BillingService
}

// NewModelPricingResolver 创建定价解析器实例
func NewModelPricingResolver(channelService *ChannelService, billingService *BillingService) *ModelPricingResolver {
	return &ModelPricingResolver{
		channelService: channelService,
		billingService: billingService,
	}
}

// PricingInput 定价解析输入
type PricingInput struct {
	Model   string
	GroupID *int64 // nil 表示不检查渠道
	Group   *Group
}

// apiKeyPricingGroupID returns the group identity used for pricing lookups.
// Settlement often carries GroupID without hydrating Group, so callers must
// not require the relation object before resolving channel pricing.
func apiKeyPricingGroupID(apiKey *APIKey) *int64 {
	if apiKey == nil {
		return nil
	}
	if apiKey.GroupID != nil {
		return apiKey.GroupID
	}
	if apiKey.Group != nil {
		groupID := apiKey.Group.ID
		return &groupID
	}
	return nil
}

// Resolve 解析模型定价。
// 1. 获取基础定价（LiteLLM → Fallback）
// 2. 如果指定了 GroupID，查找渠道定价并覆盖
func (r *ModelPricingResolver) Resolve(ctx context.Context, input PricingInput) *ResolvedPricing {
	group := input.Group
	if group == nil && input.GroupID != nil && r.channelService != nil && r.channelService.groupRepo != nil {
		loaded, err := r.channelService.groupRepo.GetByIDLite(ctx, *input.GroupID)
		if err != nil {
			slog.Warn("load group pricing for resolver failed; falling back to channel/builtin pricing", "group_id", *input.GroupID, "error", err)
		} else {
			group = loaded
		}
	}
	longContextPricingEnabled := group == nil || group.LongContextPricingEnabled
	if groupPricing := matchGroupModelPricing(group, input.Model); groupPricing != nil {
		if groupPricing.BillingMode == "" || groupPricing.BillingMode == BillingModeToken {
			stripped := groupPricing.Clone()
			stripped.Intervals = nil
			groupPricing = &stripped
		}
		resolved := r.resolveConfiguredPricing(groupPricing, input.Model, PricingSourceGroup)
		resolved.longContextPricingEnabled = longContextPricingEnabled
		return resolved
	}
	var chPricing *ChannelModelPricing
	if input.GroupID != nil && r.channelService != nil {
		chPricing = r.lookupChannelPricingNormalized(ctx, *input.GroupID, input.Model)
		if chPricing != nil {
			mode := chPricing.BillingMode
			if mode == "" {
				mode = BillingModeToken
			}
			if mode == BillingModePerRequest || mode == BillingModeImage || mode == BillingModeVideo {
				resolved := &ResolvedPricing{
					Mode:   mode,
					Source: PricingSourceChannel,
				}
				resolved.longContextPricingEnabled = longContextPricingEnabled
				r.applyRequestTierOverrides(chPricing, resolved, input.Model)
				return resolved
			}
		}
	}

	// 1. 获取基础定价
	basePricing, source := r.resolveBasePricing(input.Model)

	resolved := &ResolvedPricing{
		Mode:                   BillingModeToken,
		BasePricing:            basePricing,
		Source:                 source,
		SupportsCacheBreakdown: basePricing != nil && basePricing.SupportsCacheBreakdown,
	}
	resolved.longContextPricingEnabled = longContextPricingEnabled

	// 2. 如果有 GroupID，尝试渠道覆盖
	if chPricing != nil {
		resolved.Source = PricingSourceChannel
		resolved.channelPricing = chPricing
		r.applyTokenOverrides(chPricing, resolved)
	} else if input.GroupID != nil && r.channelService != nil {
		r.applyChannelOverrides(ctx, *input.GroupID, input.Model, resolved)
	}

	return resolved
}

func (r *ModelPricingResolver) resolveConfiguredPricing(config *ChannelModelPricing, model, source string) *ResolvedPricing {
	mode := config.BillingMode
	if mode == "" {
		mode = BillingModeToken
	}
	resolved := &ResolvedPricing{Mode: mode, Source: source, channelPricing: config}
	if mode == BillingModePerRequest || mode == BillingModeImage || mode == BillingModeVideo {
		r.applyRequestTierOverrides(config, resolved, model)
		return resolved
	}
	resolved.BasePricing, _ = r.resolveBasePricing(model)
	resolved.SupportsCacheBreakdown = resolved.BasePricing != nil && resolved.BasePricing.SupportsCacheBreakdown
	r.applyTokenOverrides(config, resolved)
	return resolved
}

type seedancePricingGroupKey struct{}

// The authentication snapshot does not carry group ModelPricing. Even an empty
// snapshot from a cache hit is not evidence that the group has no overrides.
// Resolve the current authoritative row before considering channel fallback.
func loadSeedancePricingGroup(ctx context.Context, channels *ChannelService, group *Group) (*Group, error) {
	if group == nil || !group.IsActive() || group.Platform != PlatformOpenAI {
		return nil, fmt.Errorf("Seedance pricing requires an active OpenAI group")
	}
	if cached, _ := ctx.Value(seedancePricingGroupKey{}).(*Group); cached != nil && cached.ID == group.ID {
		return cached, nil
	}
	if channels == nil || channels.groupRepo == nil {
		return group, nil
	}
	loaded, err := channels.groupRepo.GetByIDLite(ctx, group.ID)
	if err != nil {
		return nil, fmt.Errorf("load Seedance group pricing: %w", err)
	}
	if loaded == nil || loaded.ID != group.ID || !loaded.IsActive() || loaded.Platform != PlatformOpenAI {
		return nil, fmt.Errorf("Seedance pricing group is unavailable")
	}
	return loaded, nil
}

// resolveSeedancePricing deliberately does not use regular model lookup: its
// wildcard, interval and provider-default fallbacks cannot price an Ark SKU.
func (r *ModelPricingResolver) resolveSeedancePricing(ctx context.Context, group *Group, sku string) (float64, string, error) {
	group, err := loadSeedancePricingGroup(ctx, r.channelService, group)
	if err != nil {
		return 0, "", err
	}
	if price, found, err := exactSeedanceOutputPrice(group.ModelPricing, sku, true); found || err != nil {
		return price, PricingSourceGroup, err
	}
	if r.channelService != nil {
		channel, err := r.channelService.GetChannelForGroup(ctx, group.ID)
		if err != nil {
			return 0, "", fmt.Errorf("load Seedance pricing channel: %w", err)
		}
		if channel != nil {
			if price, found, err := exactSeedanceOutputPrice(channel.ModelPricing, sku, false); found || err != nil {
				return price, PricingSourceChannel, err
			}
		}
	}
	return 0, "", fmt.Errorf("no exact Seedance output price for %s", sku)
}

func exactSeedanceOutputPrice(entries []ChannelModelPricing, sku string, groupEntry bool) (float64, bool, error) {
	var matched *ChannelModelPricing
	for i := range entries {
		entry := &entries[i]
		if !groupEntry && entry.Platform != PlatformOpenAI {
			continue
		}
		for _, model := range entry.Models {
			if normalizeChannelPricingModelName(model) != sku {
				continue
			}
			if matched != nil {
				return 0, true, fmt.Errorf("multiple exact Seedance prices for %s", sku)
			}
			matched = entry
		}
	}
	if matched == nil {
		return 0, false, nil
	}
	if (matched.Platform != PlatformOpenAI && matched.Platform != "") ||
		(matched.BillingMode != BillingModeToken && matched.BillingMode != "") ||
		len(matched.Intervals) != 0 || matched.OutputPrice == nil || !validSeedanceAmount(*matched.OutputPrice) {
		return 0, true, fmt.Errorf("Seedance SKU %s requires a flat, explicit token output price", sku)
	}
	// The existing group/channel editors convert display prices per million to
	// site balance units per token when writing OutputPrice. Do not convert twice.
	return *matched.OutputPrice, true, nil
}

func matchGroupModelPricing(group *Group, model string) *ChannelModelPricing {
	if group == nil || isSeedancePricingKey(model) {
		return nil
	}
	model = normalizeChannelPricingModelName(model)
	var wildcard *ChannelModelPricing
	for i := range group.ModelPricing {
		entry := &group.ModelPricing[i]
		for _, pattern := range entry.Models {
			normalized := normalizeChannelPricingModelName(pattern)
			if normalized == model {
				copy := entry.Clone()
				return &copy
			}
			if strings.HasSuffix(normalized, "*") && strings.HasPrefix(model, strings.TrimSuffix(normalized, "*")) && wildcard == nil {
				copy := entry.Clone()
				wildcard = &copy
			}
		}
	}
	return wildcard
}

// resolveBasePricing 从 LiteLLM 或 Fallback 获取基础定价
func (r *ModelPricingResolver) resolveBasePricing(model string) (*ModelPricing, string) {
	pricing, err := r.billingService.GetModelPricing(model)
	if err != nil {
		slog.Debug("failed to get model pricing from LiteLLM, using fallback",
			"model", model, "error", err)
		return nil, PricingSourceFallback
	}
	return pricing, PricingSourceLiteLLM
}

// lookupChannelPricingNormalized 查找渠道定价：先用字面模型名做精确/通配匹配，
// 未命中时用与官方兜底价一致的归一化模型名再查一次。
//
// 官方兜底价对 OpenAI/Codex 族会把 gpt-5.6-luna-high 这类变体名归一化到基名，
// 而渠道定价此前只认字面名。两者不对称会导致渠道自定义价格被官方价格覆盖。
// 字面名优先，保证具体变体的显式配价不被基名覆盖；非 OpenAI 模型
// normalizeKnownOpenAICodexModel 返回空串，此处天然 no-op。
func (r *ModelPricingResolver) lookupChannelPricingNormalized(ctx context.Context, groupID int64, model string) *ChannelModelPricing {
	if r.channelService == nil {
		return nil
	}
	if pricing := r.channelService.GetChannelModelPricing(ctx, groupID, model); pricing != nil {
		return pricing
	}
	normalized := normalizeKnownOpenAICodexModel(model)
	if normalized == "" || strings.EqualFold(normalized, strings.TrimSpace(model)) {
		return nil
	}
	return r.channelService.GetChannelModelPricing(ctx, groupID, normalized)
}

// applyChannelOverrides 应用渠道定价覆盖
func (r *ModelPricingResolver) applyChannelOverrides(ctx context.Context, groupID int64, model string, resolved *ResolvedPricing) {
	chPricing := r.lookupChannelPricingNormalized(ctx, groupID, model)
	if chPricing == nil {
		return
	}

	resolved.Source = PricingSourceChannel
	resolved.channelPricing = chPricing
	resolved.Mode = chPricing.BillingMode
	if resolved.Mode == "" {
		resolved.Mode = BillingModeToken
	}

	switch resolved.Mode {
	case BillingModeToken:
		r.applyTokenOverrides(chPricing, resolved)
	case BillingModePerRequest, BillingModeImage, BillingModeVideo:
		r.applyRequestTierOverrides(chPricing, resolved, model)
	}
}

// applyTokenOverrides 应用 token 模式的渠道覆盖
func (r *ModelPricingResolver) applyTokenOverrides(chPricing *ChannelModelPricing, resolved *ResolvedPricing) {
	// 过滤掉所有价格字段都为空的无效 interval
	validIntervals := filterValidIntervals(chPricing.Intervals)

	// 如果有有效的区间定价，使用区间
	if len(validIntervals) > 0 {
		resolved.Intervals = validIntervals
		// 区间不匹配时回退到 BasePricing，也需要覆盖图片价格
		if resolved.BasePricing == nil {
			resolved.BasePricing = &ModelPricing{}
		} else {
			// 防止修改 fallbackPrices 中的共享指针
			cloned := *resolved.BasePricing
			resolved.BasePricing = &cloned
		}
		applyChannelImagePriceOverrides(chPricing, resolved.BasePricing)
		return
	}

	// 否则用 flat 字段覆盖 BasePricing
	if resolved.BasePricing == nil {
		resolved.BasePricing = &ModelPricing{}
	} else {
		// 渠道覆盖是请求级状态，不能修改 BillingService 共享的 fallback 指针。
		cloned := *resolved.BasePricing
		resolved.BasePricing = &cloned
	}

	if chPricing.InputPrice != nil {
		resolved.BasePricing.InputPricePerToken = *chPricing.InputPrice
		resolved.BasePricing.InputPricePerTokenPriority = *chPricing.InputPrice
	}
	if chPricing.OutputPrice != nil {
		resolved.BasePricing.OutputPricePerToken = *chPricing.OutputPrice
		resolved.BasePricing.OutputPricePerTokenPriority = *chPricing.OutputPrice
	}
	if chPricing.CacheWritePrice != nil {
		resolved.BasePricing.CacheCreationPricePerToken = *chPricing.CacheWritePrice
		resolved.BasePricing.CacheCreationPricePerTokenPriority = *chPricing.CacheWritePrice
		resolved.BasePricing.CacheCreationPriceExplicit = true
		resolved.BasePricing.CacheCreation12hMultiplier = 0
		resolved.BasePricing.CacheCreation5mPrice = *chPricing.CacheWritePrice
		resolved.BasePricing.CacheCreation1hPrice = *chPricing.CacheWritePrice
	}
	if chPricing.CacheReadPrice != nil {
		resolved.BasePricing.CacheReadPricePerToken = *chPricing.CacheReadPrice
		resolved.BasePricing.CacheReadPricePerTokenPriority = *chPricing.CacheReadPrice
	}
	applyChannelImagePriceOverrides(chPricing, resolved.BasePricing)
}

// applyChannelImagePriceOverrides 仅覆盖显式配置的图片价（含 0）。
// nil 保留目录价及标记；目录也无图片价时由计费逻辑回退文本价。
func applyChannelImagePriceOverrides(chPricing *ChannelModelPricing, pricing *ModelPricing) {
	if chPricing == nil {
		return
	}
	if chPricing.ImageInputPrice != nil {
		pricing.ImageInputPricePerToken = *chPricing.ImageInputPrice
		pricing.ImageInputPriceExplicit = true
	}
	if chPricing.ImageOutputPrice != nil {
		pricing.ImageOutputPricePerToken = *chPricing.ImageOutputPrice
		pricing.ImageOutputPriceExplicit = true
	}
}

// applyRequestTierOverrides 应用按次/图片模式的渠道覆盖
func (r *ModelPricingResolver) applyRequestTierOverrides(chPricing *ChannelModelPricing, resolved *ResolvedPricing, model string) {
	resolved.RequestTiers = filterValidIntervals(chPricing.Intervals)
	if isAPIMartGPTImage2OfficialModel(model) && resolved.Mode == BillingModeImage {
		resolved.RequestTiers = appendAPIMartGPTImage2OfficialIntervals(resolved.RequestTiers)
	}
	if chPricing.PerRequestPrice != nil {
		resolved.DefaultPerRequestPrice = *chPricing.PerRequestPrice
	}
}

// filterValidIntervals 过滤掉所有价格字段都为空的无效 interval。
// 前端可能创建了只有 min/max 但无价格的空 interval。
func filterValidIntervals(intervals []PricingInterval) []PricingInterval {
	var valid []PricingInterval
	for _, iv := range intervals {
		if iv.InputPrice != nil || iv.OutputPrice != nil ||
			iv.CacheWritePrice != nil || iv.CacheReadPrice != nil ||
			iv.PerRequestPrice != nil {
			valid = append(valid, iv)
		}
	}
	return valid
}

// GetIntervalPricing 根据 context token 数获取区间定价。
// 如果有区间列表，找到匹配区间并构造 ModelPricing；否则直接返回 BasePricing。
func (r *ModelPricingResolver) GetIntervalPricing(resolved *ResolvedPricing, totalContextTokens int) *ModelPricing {
	if len(resolved.Intervals) == 0 {
		return resolved.BasePricing
	}

	iv := FindMatchingInterval(resolved.Intervals, totalContextTokens)
	if iv == nil {
		return resolved.BasePricing
	}

	pricing := intervalToModelPricing(iv, resolved.SupportsCacheBreakdown, nil)
	if base := resolved.BasePricing; base != nil {
		// 区间只继承图片元数据，不改变其文本、缓存和长上下文覆盖语义。
		pricing.ImageInputPricePerToken = base.ImageInputPricePerToken
		pricing.ImageInputPriceExplicit = base.ImageInputPriceExplicit
		pricing.ImageOutputPricePerToken = base.ImageOutputPricePerToken
		pricing.ImageOutputPriceExplicit = base.ImageOutputPriceExplicit
	}
	applyChannelImagePriceOverrides(resolved.channelPricing, pricing)
	return pricing
}

// intervalToModelPricing 将区间定价转换为 ModelPricing
func intervalToModelPricing(iv *PricingInterval, supportsCacheBreakdown bool, chPricing *ChannelModelPricing) *ModelPricing {
	pricing := &ModelPricing{
		SupportsCacheBreakdown: supportsCacheBreakdown,
	}
	if iv.InputPrice != nil {
		pricing.InputPricePerToken = *iv.InputPrice
		pricing.InputPricePerTokenPriority = *iv.InputPrice
	}
	if iv.OutputPrice != nil {
		pricing.OutputPricePerToken = *iv.OutputPrice
		pricing.OutputPricePerTokenPriority = *iv.OutputPrice
	}
	if iv.CacheWritePrice != nil {
		pricing.CacheCreationPricePerToken = *iv.CacheWritePrice
		pricing.CacheCreationPricePerTokenPriority = *iv.CacheWritePrice
		pricing.CacheCreationPriceExplicit = true
		pricing.CacheCreation12hMultiplier = 0
		pricing.CacheCreation5mPrice = *iv.CacheWritePrice
		pricing.CacheCreation1hPrice = *iv.CacheWritePrice
	}
	if iv.CacheReadPrice != nil {
		pricing.CacheReadPricePerToken = *iv.CacheReadPrice
		pricing.CacheReadPricePerTokenPriority = *iv.CacheReadPrice
	}
	// 区间不携带图片价，仅应用渠道级显式配置。
	applyChannelImagePriceOverrides(chPricing, pricing)
	return pricing
}

// GetRequestTierPrice 根据层级标签获取按次价格
func (r *ModelPricingResolver) GetRequestTierPrice(resolved *ResolvedPricing, tierLabel string) float64 {
	tierLabel = strings.TrimSpace(tierLabel)
	if resolved == nil || tierLabel == "" {
		return 0
	}

	findTierPrice := func(label string) (float64, bool) {
		label = strings.TrimSpace(label)
		if label == "" {
			return 0, false
		}
		for _, tier := range resolved.RequestTiers {
			if strings.TrimSpace(tier.TierLabel) == label && tier.PerRequestPrice != nil {
				return *tier.PerRequestPrice, true
			}
		}
		return 0, false
	}

	if price, ok := findTierPrice(tierLabel); ok {
		return price
	}

	if price, ok := findAPIMartImageTierPrice(resolved, tierLabel); ok {
		return price
	}

	// quality 档未命中时，回退到基础尺寸档，例如 2K:high -> 2K。
	if baseTier, _, ok := strings.Cut(tierLabel, ":"); ok {
		if price, ok := findTierPrice(baseTier); ok {
			return price
		}
		return 0
	}

	// 部分 OpenAI 兼容上游不传 quality，只能识别出 1K/2K/4K。
	// 如果渠道只配置了质量档，按 medium 作为无 quality 请求的默认兜底。
	if _, ok := ClassifyImageBillingTier(tierLabel); ok {
		if price, ok := findTierPrice(tierLabel + ":medium"); ok {
			return price
		}
	}
	return 0
}

func findAPIMartImageTierPrice(resolved *ResolvedPricing, tierLabel string) (float64, bool) {
	if resolved == nil || resolved.Mode != BillingModeImage {
		return 0, false
	}
	size, quality, ok := strings.Cut(strings.TrimSpace(tierLabel), ":")
	if !ok {
		return 0, false
	}
	if price, ok := lookupAPIMartGPTImage2OfficialPrice(size, quality); !ok || price <= 0 {
		return 0, false
	}
	for _, tier := range resolved.RequestTiers {
		if strings.TrimSpace(tier.TierLabel) == apimartImagePriceKey(size, quality) && tier.PerRequestPrice != nil {
			return *tier.PerRequestPrice, true
		}
	}
	return 0, false
}

// GetRequestTierPriceByContext 根据 context token 数获取按次价格
func (r *ModelPricingResolver) GetRequestTierPriceByContext(resolved *ResolvedPricing, totalContextTokens int) float64 {
	iv := FindMatchingInterval(resolved.RequestTiers, totalContextTokens)
	if iv != nil && iv.PerRequestPrice != nil {
		return *iv.PerRequestPrice
	}
	return 0
}
