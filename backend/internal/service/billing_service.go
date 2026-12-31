package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"math/bits"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

// APIKeyRateLimitCacheData holds rate limit usage data cached in Redis.
type APIKeyRateLimitCacheData struct {
	Usage5h  float64 `json:"usage_5h"`
	Usage1d  float64 `json:"usage_1d"`
	Usage7d  float64 `json:"usage_7d"`
	Window5h int64   `json:"window_5h"` // unix timestamp, 0 = not started
	Window1d int64   `json:"window_1d"`
	Window7d int64   `json:"window_7d"`
}

// BillingCache defines cache operations for billing service
type BillingCache interface {
	// Balance operations
	GetUserBalance(ctx context.Context, userID int64) (float64, error)
	SetUserBalance(ctx context.Context, userID int64, balance float64) error
	DeductUserBalance(ctx context.Context, userID int64, amount float64) error
	InvalidateUserBalance(ctx context.Context, userID int64) error

	// Subscription operations
	GetSubscriptionCache(ctx context.Context, userID, groupID int64) (*SubscriptionCacheData, error)
	SetSubscriptionCache(ctx context.Context, userID, groupID int64, data *SubscriptionCacheData) error
	UpdateSubscriptionUsage(ctx context.Context, userID, groupID int64, cost float64) error
	InvalidateSubscriptionCache(ctx context.Context, userID, groupID int64) error

	// API Key rate limit operations
	GetAPIKeyRateLimit(ctx context.Context, keyID int64) (*APIKeyRateLimitCacheData, error)
	SetAPIKeyRateLimit(ctx context.Context, keyID int64, data *APIKeyRateLimitCacheData) error
	UpdateAPIKeyRateLimitUsage(ctx context.Context, keyID int64, cost float64) error
	InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error
}

// ModelPricing 模型价格配置（per-token价格，与LiteLLM格式一致）
type ModelPricing struct {
	InputPricePriorityExplicit         bool
	OutputPricePriorityExplicit        bool
	CacheReadPricePriorityExplicit     bool
	LongContextMetadataPresent         bool
	LongContextThresholdInclusive      bool
	UltrafastMultiplier                float64
	InputPricePerToken                 float64 // 每token输入价格 (USD)
	InputPricePerTokenPriority         float64 // priority service tier 下每token输入价格 (USD)
	ImageInputPricePerToken            float64 // 图片输入 token 价格 (USD)，未显式设定且为 0 时回退文本价
	ImageInputPriceExplicit            bool    // 显式零价保持免费，随 ModelPricing 值复制保留
	ImageCacheReadPricePerToken        float64 // 图片缓存输入价格；无独立价格时沿用缓存读取价
	OutputPricePerToken                float64 // 每token输出价格 (USD)
	OutputPricePerTokenPriority        float64 // priority service tier 下每token输出价格 (USD)
	CacheCreationPricePerToken         float64 // 缓存创建每token价格 (USD)
	CacheCreationPricePerTokenPriority float64 // priority service tier 下缓存创建每token价格 (USD)
	CacheCreationPriceExplicit         bool    // 是否由渠道显式设定（为 true 时即使 == 0 也不回退）
	CacheCreationPricePriorityExplicit bool    // priority cache-write 是否由渠道显式设定
	StrictPriorityTier                 bool    // 新模型不能混用不完整 priority 价格与普通 tier 价格
	CacheReadPricePerToken             float64 // 缓存读取每token价格 (USD)
	CacheReadPricePerTokenPriority     float64 // priority service tier 下缓存读取每token价格 (USD)
	CacheCreation12hMultiplier         float64 // OpenAI 12h 相对普通缓存写入的倍率，0 表示沿用统一价
	CacheCreation5mPrice               float64 // 5分钟缓存创建每token价格 (USD)
	CacheCreation1hPrice               float64 // 1小时缓存创建每token价格 (USD)
	SupportsCacheBreakdown             bool    // 是否支持详细的缓存分类
	LongContextInputThreshold          int     // 超过阈值后按整次会话提升输入价格
	LongContextInputMultiplier         float64 // 长上下文整次会话输入倍率
	LongContextOutputMultiplier        float64 // 长上下文整次会话输出倍率
	ImageOutputPricePerToken           float64 // 图片输出 token 价格 (USD)
	ImageOutputPriceExplicit           bool    // 是否由渠道定价显式设定（为 true 时即使 == 0 也不回退）
}

const (
	openAIGPT54LongContextInputThreshold   = 272000
	openAIGPT54LongContextInputMultiplier  = 2.0
	openAIGPT54LongContextOutputMultiplier = 1.5
)

func normalizeBillingServiceTier(serviceTier string) string {
	return strings.ToLower(strings.TrimSpace(serviceTier))
}

func usePriorityServiceTierPricing(serviceTier string, pricing *ModelPricing, tokens UsageTokens) bool {
	if pricing == nil || normalizeBillingServiceTier(serviceTier) != "priority" {
		return false
	}
	if !pricing.StrictPriorityTier {
		return pricing.InputPricePerTokenPriority > 0 || pricing.OutputPricePerTokenPriority > 0 ||
			pricing.CacheCreationPricePerTokenPriority > 0 || pricing.CacheReadPricePerTokenPriority > 0 ||
			pricing.InputPricePriorityExplicit || pricing.OutputPricePriorityExplicit || pricing.CacheReadPricePriorityExplicit
	}
	// Do not mix a partially provided priority card with ordinary-tier rates.
	return (tokens.InputTokens <= 0 || pricing.InputPricePerTokenPriority > 0 || pricing.InputPricePriorityExplicit) &&
		(tokens.OutputTokens <= 0 || pricing.OutputPricePerTokenPriority > 0 || pricing.OutputPricePriorityExplicit) &&
		(tokens.CacheReadTokens <= 0 || pricing.CacheReadPricePerTokenPriority > 0 || pricing.CacheReadPricePriorityExplicit) &&
		(tokens.CacheCreationTokens <= 0 || (!pricing.SupportsCacheBreakdown &&
			(pricing.CacheCreationPricePerTokenPriority > 0 || pricing.CacheCreationPricePriorityExplicit)) ||
			hasExplicitZeroPriority5mPricing(pricing, tokens))
}

// A complete free card can cover a 5m write without mixing paid TTL rates.
// Keep the existing whole-tier fallback for nonzero/partial cards and any 1h
// writes: the single priority write field does not specify a 1h priority price.
func hasExplicitZeroPriority5mPricing(pricing *ModelPricing, tokens UsageTokens) bool {
	return pricing.SupportsCacheBreakdown &&
		pricing.CacheCreationPricePriorityExplicit && pricing.CacheCreationPricePerTokenPriority == 0 &&
		tokens.CacheCreation1hTokens <= 0 &&
		tokens.ImageInputTokens <= 0 && tokens.ImageOutputTokens <= 0 && tokens.ImageCacheReadTokens <= 0 &&
		(tokens.InputTokens <= 0 || (pricing.InputPricePriorityExplicit && pricing.InputPricePerTokenPriority == 0)) &&
		(tokens.OutputTokens <= 0 || (pricing.OutputPricePriorityExplicit && pricing.OutputPricePerTokenPriority == 0)) &&
		(tokens.CacheReadTokens <= 0 || (pricing.CacheReadPricePriorityExplicit && pricing.CacheReadPricePerTokenPriority == 0))
}

func serviceTierCostMultiplier(serviceTier string) float64 {
	switch normalizeBillingServiceTier(serviceTier) {
	case "priority", OpenAIFastTierUltrafast:
		return 2.0
	case "flex":
		return 0.5
	default:
		return 1.0
	}
}

// UsageTokens 使用的token数量
type UsageTokens struct {
	InputTokens            int
	ImageInputTokens       int
	ImageCacheReadTokens   int
	OutputTokens           int
	CacheCreationTokens    int
	CacheReadTokens        int
	CacheCreation5mTokens  int
	CacheCreation1hTokens  int
	CacheCreation30mTokens int
	CacheCreation12hTokens int
	ImageOutputTokens      int
}

// CostBreakdown 费用明细
type CostBreakdown struct {
	vipPreflightBefore        *float64 // un-discounted customer price, present on VIP admission estimates
	apimartVideoAdmissionRate *float64 // private snapshot, set only by verified video admission quote
	InputCost                 float64  // 文本输入费用（不含图片输入）
	ImageInputCost            float64  // 图片输入 token 费用
	OutputCost                float64
	ImageOutputCost           float64
	CacheCreationCost         float64
	CacheReadCost             float64
	TotalCost                 float64
	ActualCost                float64 // 应用倍率后的实际费用
	BillingMode               string  // 计费模式（"token"/"per_request"/"image"/"video"），由 CalculateCostUnified 填充
	LongContextBillingApplied bool
}

// ErrModelPricingUnavailable indicates that none of the configured pricing
// sources can price the requested model.
var ErrModelPricingUnavailable = errors.New("pricing not found")

// BillingService 计费服务
type BillingService struct {
	pricingNow       func() time.Time
	cfg              *config.Config
	pricingService   *PricingService
	fallbackPrices   map[string]*ModelPricing // 硬编码回退价格
	fallbackWarnSeen sync.Map
}

// NewBillingService 创建计费服务实例
func NewBillingService(cfg *config.Config, pricingService *PricingService) *BillingService {
	s := &BillingService{
		cfg:            cfg,
		pricingService: pricingService,
		fallbackPrices: make(map[string]*ModelPricing),
	}

	// 初始化硬编码回退价格（当动态价格不可用时使用）
	s.initFallbackPricing()

	return s
}

// initFallbackPricing 初始化硬编码回退价格（当动态价格不可用时使用）
// 价格单位：USD per token（与LiteLLM格式一致）
func (s *BillingService) initFallbackPricing() {
	// Claude 4.5 Opus
	s.fallbackPrices["claude-opus-4.5"] = &ModelPricing{
		InputPricePerToken:         5e-6,    // $5 per MTok
		OutputPricePerToken:        25e-6,   // $25 per MTok
		CacheCreationPricePerToken: 6.25e-6, // $6.25 per MTok
		CacheReadPricePerToken:     0.5e-6,  // $0.50 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 4 Sonnet
	s.fallbackPrices["claude-sonnet-4"] = &ModelPricing{
		InputPricePerToken:         3e-6,    // $3 per MTok
		OutputPricePerToken:        15e-6,   // $15 per MTok
		CacheCreationPricePerToken: 3.75e-6, // $3.75 per MTok
		CacheReadPricePerToken:     0.3e-6,  // $0.30 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3.5 Sonnet
	s.fallbackPrices["claude-3-5-sonnet"] = &ModelPricing{
		InputPricePerToken:         3e-6,    // $3 per MTok
		OutputPricePerToken:        15e-6,   // $15 per MTok
		CacheCreationPricePerToken: 3.75e-6, // $3.75 per MTok
		CacheReadPricePerToken:     0.3e-6,  // $0.30 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3.5 Haiku
	s.fallbackPrices["claude-3-5-haiku"] = &ModelPricing{
		InputPricePerToken:         1e-6,    // $1 per MTok
		OutputPricePerToken:        5e-6,    // $5 per MTok
		CacheCreationPricePerToken: 1.25e-6, // $1.25 per MTok
		CacheReadPricePerToken:     0.1e-6,  // $0.10 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3 Opus
	s.fallbackPrices["claude-3-opus"] = &ModelPricing{
		InputPricePerToken:         15e-6,    // $15 per MTok
		OutputPricePerToken:        75e-6,    // $75 per MTok
		CacheCreationPricePerToken: 18.75e-6, // $18.75 per MTok
		CacheReadPricePerToken:     1.5e-6,   // $1.50 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3 Haiku
	s.fallbackPrices["claude-3-haiku"] = &ModelPricing{
		InputPricePerToken:         0.25e-6, // $0.25 per MTok
		OutputPricePerToken:        1.25e-6, // $1.25 per MTok
		CacheCreationPricePerToken: 0.3e-6,  // $0.30 per MTok
		CacheReadPricePerToken:     0.03e-6, // $0.03 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 4.6 Opus (与4.5同价)
	s.fallbackPrices["claude-opus-4.6"] = s.fallbackPrices["claude-opus-4.5"]

	// Claude 4.7 Opus (与4.6同价)
	s.fallbackPrices["claude-opus-4.7"] = s.fallbackPrices["claude-opus-4.6"]

	// Claude 4.8 Opus (与4.7同价)
	s.fallbackPrices["claude-opus-4.8"] = s.fallbackPrices["claude-opus-4.7"]
	// Claude Opus 5（与4.8同价：$5 输入 / $25 输出 per MTok）
	s.fallbackPrices["claude-opus-5"] = s.fallbackPrices["claude-opus-4.8"]
	s.fallbackPrices["claude-opus-5-5"] = &ModelPricing{
		InputPricePerToken:         4e-6,
		OutputPricePerToken:        20e-6,
		CacheCreationPricePerToken: 5e-6,
		CacheReadPricePerToken:     0.2e-6,
		CacheCreation5mPrice:       5e-6,
		CacheCreation1hPrice:       8e-6,
		SupportsCacheBreakdown:     true,
		StrictPriorityTier:         true,
	}

	// Claude Fable 5.x：输入 $10 / 输出 $50 / cache write $12.5 per MTok。
	// Fable 5.1 的 cache read 降至 $0.25 per MTok；本地已有 5m/1h
	// breakdown 字段，先用内置价支持两档，渠道独立 1h 价格仍延期。
	s.fallbackPrices["claude-fable-5"] = &ModelPricing{
		InputPricePerToken:         10e-6,
		OutputPricePerToken:        50e-6,
		CacheCreationPricePerToken: 12.5e-6,
		CacheCreation5mPrice:       12.5e-6,
		CacheCreation1hPrice:       20e-6,
		CacheReadPricePerToken:     1e-6,
		SupportsCacheBreakdown:     true,
	}
	s.fallbackPrices["claude-fable-5-1"] = &ModelPricing{
		InputPricePerToken:         10e-6,
		OutputPricePerToken:        50e-6,
		CacheCreationPricePerToken: 12.5e-6,
		CacheCreation5mPrice:       12.5e-6,
		CacheCreation1hPrice:       20e-6,
		CacheReadPricePerToken:     0.25e-6,
		SupportsCacheBreakdown:     true,
	}

	// Gemini 3.1 Pro
	s.fallbackPrices["gemini-3.1-pro"] = &ModelPricing{
		InputPricePerToken:         2e-6,   // $2 per MTok
		OutputPricePerToken:        12e-6,  // $12 per MTok
		CacheCreationPricePerToken: 2e-6,   // $2 per MTok
		CacheReadPricePerToken:     0.2e-6, // $0.20 per MTok
		SupportsCacheBreakdown:     false,
	}

	// OpenAI GPT-5.4（业务指定价格）
	s.fallbackPrices["gpt-5.4"] = &ModelPricing{
		InputPricePerToken:             2.5e-6,  // $2.5 per MTok
		InputPricePerTokenPriority:     5e-6,    // $5 per MTok
		OutputPricePerToken:            15e-6,   // $15 per MTok
		OutputPricePerTokenPriority:    30e-6,   // $30 per MTok
		CacheCreationPricePerToken:     2.5e-6,  // $2.5 per MTok
		CacheReadPricePerToken:         0.25e-6, // $0.25 per MTok
		CacheReadPricePerTokenPriority: 0.5e-6,  // $0.5 per MTok
		SupportsCacheBreakdown:         false,
		LongContextInputThreshold:      openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:     openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:    openAIGPT54LongContextOutputMultiplier,
	}
	// GPT-5.5 / GPT-5.5 Pro 暂无独立定价，回退到 GPT-5.4
	s.fallbackPrices["gpt-5.5"] = s.fallbackPrices["gpt-5.4"]
	s.fallbackPrices["gpt-5.5-pro"] = s.fallbackPrices["gpt-5.4"]

	// GPT-5.6 preview family pricing.
	s.fallbackPrices["gpt-6.1-terra"] = &ModelPricing{
		InputPricePerToken: 1e-6, OutputPricePerToken: 5e-6,
		InputPricePerTokenPriority: 2e-6, OutputPricePerTokenPriority: 10e-6,
		CacheCreationPricePerToken: 1.25e-6, CacheCreationPricePerTokenPriority: 2.5e-6,
		CacheReadPricePerToken: 0.05e-6, CacheReadPricePerTokenPriority: 0.1e-6,
		CacheCreationPriceExplicit: true, CacheCreationPricePriorityExplicit: true, StrictPriorityTier: true,
		LongContextInputThreshold: 272000, LongContextInputMultiplier: 2,
		LongContextOutputMultiplier: 1.5, LongContextMetadataPresent: true,
	}
	s.fallbackPrices["gpt-6.1-sol"] = &ModelPricing{
		InputPricePerToken: 2e-6, OutputPricePerToken: 10e-6,
		InputPricePerTokenPriority: 4e-6, OutputPricePerTokenPriority: 20e-6,
		CacheCreationPricePerToken: 2.5e-6, CacheCreationPricePerTokenPriority: 5e-6,
		CacheReadPricePerToken: 0.1e-6, CacheReadPricePerTokenPriority: 0.2e-6,
		CacheCreationPriceExplicit: true, CacheCreationPricePriorityExplicit: true, StrictPriorityTier: true,
		LongContextInputThreshold: 272000, LongContextInputMultiplier: 2,
		LongContextOutputMultiplier: 1.5, LongContextMetadataPresent: true,
	}
	s.fallbackPrices["grok-4.7"] = &ModelPricing{
		InputPricePerToken: 2e-6, OutputPricePerToken: 6e-6, CacheReadPricePerToken: 0.5e-6,
		LongContextInputThreshold: 200000, LongContextThresholdInclusive: true,
		LongContextInputMultiplier: 2, LongContextOutputMultiplier: 2, LongContextMetadataPresent: true,
	}
	s.fallbackPrices["gpt-6.3-astra"] = s.modelPricingFromLiteLLM("gpt-6.3-astra", openAIGPT63AstraFallbackPricing)
	s.fallbackPrices["gpt-6-astra"] = &ModelPricing{
		LongContextMetadataPresent:         true,
		InputPricePerToken:                 10e-6,
		InputPricePerTokenPriority:         20e-6,
		OutputPricePerToken:                50e-6,
		OutputPricePerTokenPriority:        100e-6,
		CacheCreationPricePerToken:         12.5e-6,
		CacheCreationPricePerTokenPriority: 25e-6,
		CacheReadPricePerToken:             1e-6,
		CacheReadPricePerTokenPriority:     2e-6,
		LongContextInputThreshold:          272_000,
		LongContextInputMultiplier:         2,
		LongContextOutputMultiplier:        1.5,
	}
	s.fallbackPrices["gpt-6-sol"] = &ModelPricing{
		InputPricePerToken:                 2e-6,
		InputPricePerTokenPriority:         4e-6,
		OutputPricePerToken:                10e-6,
		OutputPricePerTokenPriority:        20e-6,
		CacheCreationPricePerToken:         2.5e-6,
		CacheCreationPricePerTokenPriority: 5e-6,
		CacheReadPricePerToken:             0.2e-6,
		CacheReadPricePerTokenPriority:     0.4e-6,
		CacheCreationPriceExplicit:         true,
		CacheCreationPricePriorityExplicit: true,
		StrictPriorityTier:                 true,
		LongContextInputThreshold:          272_000,
		LongContextInputMultiplier:         2,
		LongContextOutputMultiplier:        1.5,
	}
	s.fallbackPrices["gpt-6-luna"] = &ModelPricing{
		InputPricePerToken:                 0.1e-6,
		InputPricePerTokenPriority:         0.2e-6,
		OutputPricePerToken:                0.5e-6,
		OutputPricePerTokenPriority:        1e-6,
		CacheCreationPricePerToken:         0.125e-6,
		CacheCreationPricePerTokenPriority: 0.25e-6,
		CacheReadPricePerToken:             0.01e-6,
		CacheReadPricePerTokenPriority:     0.02e-6,
		CacheCreationPriceExplicit:         true,
		CacheCreationPricePriorityExplicit: true,
		StrictPriorityTier:                 true,
		LongContextInputThreshold:          272_000,
		LongContextInputMultiplier:         2,
		LongContextOutputMultiplier:        1.5,
	}

	s.fallbackPrices["gpt-5.6-sol"] = newOpenAIGPT56FallbackModelPricing(5e-6, 30e-6)
	s.fallbackPrices["gpt-5.6-terra"] = newOpenAIGPT56FallbackModelPricing(2e-6, 12e-6)
	s.fallbackPrices["gpt-5.6-luna"] = newOpenAIGPT56FallbackModelPricing(0.2e-6, 1.2e-6)

	s.fallbackPrices["gpt-5.4-mini"] = &ModelPricing{
		InputPricePerToken:     7.5e-7,
		OutputPricePerToken:    4.5e-6,
		CacheReadPricePerToken: 7.5e-8,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["gpt-5.4-nano"] = &ModelPricing{
		InputPricePerToken:     2e-7,
		OutputPricePerToken:    1.25e-6,
		CacheReadPricePerToken: 2e-8,
		SupportsCacheBreakdown: false,
	}
	// OpenAI GPT-5.2（本地兜底）
	s.fallbackPrices["gpt-5.2"] = &ModelPricing{
		InputPricePerToken:             1.75e-6,
		InputPricePerTokenPriority:     3.5e-6,
		OutputPricePerToken:            14e-6,
		OutputPricePerTokenPriority:    28e-6,
		CacheCreationPricePerToken:     1.75e-6,
		CacheReadPricePerToken:         0.175e-6,
		CacheReadPricePerTokenPriority: 0.35e-6,
		SupportsCacheBreakdown:         false,
	}
	// Codex 族兜底统一按 GPT-5.3 Codex 价格计费
	s.fallbackPrices["gpt-5.3-codex"] = &ModelPricing{
		InputPricePerToken:             1.5e-6, // $1.5 per MTok
		InputPricePerTokenPriority:     3e-6,   // $3 per MTok
		OutputPricePerToken:            12e-6,  // $12 per MTok
		OutputPricePerTokenPriority:    24e-6,  // $24 per MTok
		CacheCreationPricePerToken:     1.5e-6, // $1.5 per MTok
		CacheReadPricePerToken:         0.15e-6,
		CacheReadPricePerTokenPriority: 0.3e-6,
		SupportsCacheBreakdown:         false,
	}

	// 国产 LLM 兜底定价（官方 USD 或按公开人民币价格折算后的 per-token 口径）。
	s.fallbackPrices["deepseek-v4-pro"] = deepseekBasePricing("deepseek-v4-pro")
	s.fallbackPrices["deepseek-v4-flash"] = deepseekBasePricing("deepseek-v4-flash")

	// GLM-5.3 / GLM-5.2 / GLM-5.1 使用同一官方 USD 价卡，单独登记避免被 glm-5 旧价抢先匹配。
	s.fallbackPrices["glm-5.3-flash"] = &ModelPricing{InputPricePerToken: 0.15e-6, OutputPricePerToken: 0.5e-6, CacheReadPricePerToken: 0.03e-6}
	s.fallbackPrices["glm-5.3"] = &ModelPricing{InputPricePerToken: 1.4e-6, OutputPricePerToken: 4.4e-6, CacheReadPricePerToken: 0.26e-6}
	s.fallbackPrices["glm-5.2"] = &ModelPricing{InputPricePerToken: 1.4e-6, OutputPricePerToken: 4.4e-6, CacheReadPricePerToken: 0.26e-6}
	s.fallbackPrices["glm-5.1"] = &ModelPricing{InputPricePerToken: 1.4e-6, OutputPricePerToken: 4.4e-6, CacheReadPricePerToken: 0.26e-6}
	s.fallbackPrices["glm-5"] = &ModelPricing{InputPricePerToken: 1e-6, OutputPricePerToken: 3.2e-6, CacheReadPricePerToken: 0.2e-6}
	s.fallbackPrices["glm-5-turbo"] = &ModelPricing{InputPricePerToken: 1.2e-6, OutputPricePerToken: 4e-6, CacheReadPricePerToken: 0.24e-6}
	s.fallbackPrices["glm-4.7"] = &ModelPricing{InputPricePerToken: 0.6e-6, OutputPricePerToken: 2.2e-6, CacheReadPricePerToken: 0.11e-6}
	s.fallbackPrices["glm-4.7-flashx"] = &ModelPricing{InputPricePerToken: 0.07e-6, OutputPricePerToken: 0.4e-6, CacheReadPricePerToken: 0.01e-6}
	s.fallbackPrices["glm-4.7-flash"] = &ModelPricing{InputPricePerToken: 0, OutputPricePerToken: 0}
	s.fallbackPrices["glm-4.6"] = &ModelPricing{InputPricePerToken: 0.6e-6, OutputPricePerToken: 2.2e-6, CacheReadPricePerToken: 0.11e-6}
	s.fallbackPrices["glm-4.5"] = &ModelPricing{InputPricePerToken: 0.6e-6, OutputPricePerToken: 2.2e-6, CacheReadPricePerToken: 0.11e-6}
	s.fallbackPrices["glm-4.5-x"] = &ModelPricing{InputPricePerToken: 2.2e-6, OutputPricePerToken: 8.9e-6, CacheReadPricePerToken: 0.45e-6}
	s.fallbackPrices["glm-4.5-air"] = &ModelPricing{InputPricePerToken: 0.2e-6, OutputPricePerToken: 1.1e-6, CacheReadPricePerToken: 0.03e-6}
	s.fallbackPrices["glm-4.5-airx"] = &ModelPricing{InputPricePerToken: 1.1e-6, OutputPricePerToken: 4.5e-6, CacheReadPricePerToken: 0.22e-6}
	s.fallbackPrices["glm-4.5-flash"] = &ModelPricing{InputPricePerToken: 0, OutputPricePerToken: 0}
	s.fallbackPrices["glm-4-32b-0414-128k"] = &ModelPricing{InputPricePerToken: 0.1e-6, OutputPricePerToken: 0.1e-6}

	// Kimi Code bare aliases share the configured K3 pricing.
	s.fallbackPrices["kimi-k3"] = &ModelPricing{
		InputPricePerToken:         20e-6,
		OutputPricePerToken:        100e-6,
		CacheReadPricePerToken:     2e-6,
		CacheCreationPricePerToken: 20e-6,
		CacheCreation5mPrice:       20e-6,
		CacheCreation1hPrice:       40e-6,
		SupportsCacheBreakdown:     true,
	}
	s.fallbackPrices["kimi-k2.6"] = &ModelPricing{InputPricePerToken: 0.95e-6, OutputPricePerToken: 4e-6, CacheReadPricePerToken: 0.15e-6}
	s.fallbackPrices["kimi-for-coding"] = &ModelPricing{InputPricePerToken: 0.95e-6, OutputPricePerToken: 4e-6, CacheReadPricePerToken: 0.15e-6}
	s.fallbackPrices["kimi-k2.5"] = &ModelPricing{InputPricePerToken: 0.60e-6, OutputPricePerToken: 3e-6, CacheReadPricePerToken: 0.098e-6}
	s.fallbackPrices["kimi-k2-thinking"] = &ModelPricing{InputPricePerToken: 0.56e-6, OutputPricePerToken: 2.24e-6, CacheReadPricePerToken: 0.14e-6}
	s.fallbackPrices["kimi-k2"] = &ModelPricing{InputPricePerToken: 0.56e-6, OutputPricePerToken: 2.24e-6, CacheReadPricePerToken: 0.14e-6}

	s.fallbackPrices["minimax-m4"] = &ModelPricing{InputPricePerToken: 0.80e-6, OutputPricePerToken: 3.10e-6, CacheReadPricePerToken: 0.05e-6}
	s.fallbackPrices["minimax-m3"] = &ModelPricing{InputPricePerToken: 0.60e-6, OutputPricePerToken: 2.40e-6, CacheReadPricePerToken: 0.12e-6}
	s.fallbackPrices["minimax-m2.7-highspeed"] = &ModelPricing{InputPricePerToken: 0.60e-6, OutputPricePerToken: 2.40e-6, CacheReadPricePerToken: 0.06e-6}
	s.fallbackPrices["minimax-m2.7"] = &ModelPricing{InputPricePerToken: 0.30e-6, OutputPricePerToken: 1.20e-6, CacheReadPricePerToken: 0.06e-6}
	s.fallbackPrices["minimax-m2.5"] = &ModelPricing{InputPricePerToken: 0.30e-6, OutputPricePerToken: 1.20e-6, CacheReadPricePerToken: 0.03e-6}
	s.fallbackPrices["minimax-m2.1"] = &ModelPricing{InputPricePerToken: 0.30e-6, OutputPricePerToken: 1.20e-6, CacheReadPricePerToken: 0.03e-6}
	s.fallbackPrices["minimax-m2"] = &ModelPricing{InputPricePerToken: 0.30e-6, OutputPricePerToken: 1.20e-6, CacheReadPricePerToken: 0.03e-6}

	s.fallbackPrices["doubao-embedding-vision"] = &ModelPricing{
		InputPricePerToken:      0.098e-6,
		ImageInputPricePerToken: 0.252e-6,
		OutputPricePerToken:     0,
		SupportsCacheBreakdown:  false,
	}

	// xAI Grok 4.3 (official docs: $1.25 input / $2.50 output per MTok)
	s.fallbackPrices["grok-4.3"] = &ModelPricing{
		InputPricePerToken:         1.25e-6,
		OutputPricePerToken:        2.5e-6,
		CacheReadPricePerToken:     0,
		SupportsCacheBreakdown:     false,
		LongContextInputThreshold:  1000000,
		LongContextInputMultiplier: 1,
	}
	// xAI Grok 4.5: $2 input / $0.30 cached input / $6 output per MTok.
	// Prompt tokens above 200k use the 2x input-side and output-side rates.
	s.fallbackPrices["grok-4.5"] = &ModelPricing{
		InputPricePerToken:          2e-6,
		OutputPricePerToken:         6e-6,
		CacheCreationPricePerToken:  2e-6,
		CacheReadPricePerToken:      0.3e-6,
		SupportsCacheBreakdown:      false,
		LongContextInputThreshold:   200000,
		LongContextInputMultiplier:  2,
		LongContextOutputMultiplier: 2,
	}
	// xAI Grok Build 0.1 (official docs: $1 input / $2 output per MTok)
	s.fallbackPrices["grok-build-0.1"] = &ModelPricing{
		InputPricePerToken:     1e-6,
		OutputPricePerToken:    2e-6,
		SupportsCacheBreakdown: false,
	}
}

func newOpenAIGPT56FallbackModelPricing(inputPricePerToken, outputPricePerToken float64) *ModelPricing {
	return &ModelPricing{
		InputPricePerToken:                 inputPricePerToken,
		InputPricePerTokenPriority:         inputPricePerToken * 2,
		OutputPricePerToken:                outputPricePerToken,
		OutputPricePerTokenPriority:        outputPricePerToken * 2,
		CacheCreationPricePerToken:         inputPricePerToken * 1.25,
		CacheCreationPricePerTokenPriority: inputPricePerToken * 2 * 1.25,
		CacheReadPricePerToken:             inputPricePerToken * 0.1,
		CacheReadPricePerTokenPriority:     inputPricePerToken * 0.2,
		SupportsCacheBreakdown:             false,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
}

// getFallbackPricing 根据模型系列获取回退价格
func (s *BillingService) getFallbackPricing(model string) *ModelPricing {
	modelLower := strings.ToLower(model)
	if requiresCodexDirectImages(modelLower) {
		return s.modelPricingFromLiteLLM(model, openAIGPTImage26FallbackPricing)
	}
	if known, reserved := kimi31ProPricingKey(modelLower); reserved {
		if known {
			return s.modelPricingFromLiteLLM(model, kimi31ProDefaultPricing())
		}
		return nil
	}
	if key, reserved := newModelPricingKey(modelLower); reserved {
		if key == "" {
			return nil
		}
		return s.modelPricingFromLiteLLM(model, newModelStaticPricing(key))
	}
	if pricing, reserved := geminiUpstreamDefaultPricing(modelLower); reserved {
		if pricing == nil {
			return nil
		}
		return s.modelPricingFromLiteLLM(model, pricing)
	}
	if known := deepseekPricingModel(modelLower); known != "" {
		if strings.HasPrefix(known, "deepseek-v4-pro") {
			return s.fallbackPrices["deepseek-v4-pro"]
		}
		return s.fallbackPrices["deepseek-v4-flash"]
	}
	if strings.HasPrefix(modelLower, "deepseek-") {
		return nil
	}

	// Exact model IDs take precedence over model-family keywords in route prefixes.
	if lastOpenAIModelSegment(modelLower) == "minimax-m4" {
		return s.fallbackPrices["minimax-m4"]
	}

	// 按模型系列匹配
	if strings.Contains(modelLower, "fable-5-1") || strings.Contains(modelLower, "fable-5.1") ||
		strings.Contains(modelLower, "fable5.1") || strings.Contains(modelLower, "fable51") {
		return s.fallbackPrices["claude-fable-5-1"]
	}
	if strings.Contains(modelLower, "fable-5") || strings.Contains(modelLower, "fable5") {
		return s.fallbackPrices["claude-fable-5"]
	}
	if strings.Contains(modelLower, "opus") {
		if claude.IsOpus55(modelLower) {
			return s.fallbackPrices["claude-opus-5-5"]
		}
		// 先判 Opus 5，避免落入旧 Opus 家族的高价兜底。
		if strings.Contains(modelLower, "opus-5") || strings.Contains(modelLower, "opus5") {
			return s.fallbackPrices["claude-opus-5"]
		}
		if strings.Contains(modelLower, "4.8") || strings.Contains(modelLower, "4-8") {
			return s.fallbackPrices["claude-opus-4.8"]
		}
		if strings.Contains(modelLower, "4.7") || strings.Contains(modelLower, "4-7") {
			return s.fallbackPrices["claude-opus-4.7"]
		}
		if strings.Contains(modelLower, "4.6") || strings.Contains(modelLower, "4-6") {
			return s.fallbackPrices["claude-opus-4.6"]
		}
		if strings.Contains(modelLower, "4.5") || strings.Contains(modelLower, "4-5") {
			return s.fallbackPrices["claude-opus-4.5"]
		}
		return s.fallbackPrices["claude-3-opus"]
	}
	if strings.Contains(modelLower, "sonnet") {
		if strings.Contains(modelLower, "4") && !strings.Contains(modelLower, "3") {
			return s.fallbackPrices["claude-sonnet-4"]
		}
		return s.fallbackPrices["claude-3-5-sonnet"]
	}
	if strings.Contains(modelLower, "haiku") {
		if strings.Contains(modelLower, "3-5") || strings.Contains(modelLower, "3.5") {
			return s.fallbackPrices["claude-3-5-haiku"]
		}
		return s.fallbackPrices["claude-3-haiku"]
	}
	// Claude 未知型号统一回退到 Sonnet，避免计费中断。
	if strings.Contains(modelLower, "claude") {
		return s.fallbackPrices["claude-sonnet-4"]
	}
	if strings.Contains(modelLower, "gemini-3.1-pro") || strings.Contains(modelLower, "gemini-3-1-pro") {
		return s.fallbackPrices["gemini-3.1-pro"]
	}

	if strings.Contains(modelLower, "deepseek-v4-flash") {
		return s.fallbackPrices["deepseek-v4-flash"]
	}
	if strings.Contains(modelLower, "deepseek-v4-pro") {
		return s.fallbackPrices["deepseek-v4-pro"]
	}
	if strings.Contains(modelLower, "deepseek-chat") || strings.Contains(modelLower, "deepseek-reasoner") {
		return s.fallbackPrices["deepseek-v4-flash"]
	}

	if strings.Contains(modelLower, "glm-5.3-flash") || strings.Contains(modelLower, "glm-5.3flash") {
		return s.fallbackPrices["glm-5.3-flash"]
	}
	if strings.Contains(modelLower, "glm-5.3") {
		return s.fallbackPrices["glm-5.3"]
	}
	if strings.Contains(modelLower, "glm-5.2") {
		return s.fallbackPrices["glm-5.2"]
	}
	if strings.Contains(modelLower, "glm-5.1") {
		return s.fallbackPrices["glm-5.1"]
	}
	if strings.Contains(modelLower, "glm-5-turbo") || strings.Contains(modelLower, "glm-5turbo") {
		return s.fallbackPrices["glm-5-turbo"]
	}
	if strings.Contains(modelLower, "glm-5") {
		return s.fallbackPrices["glm-5"]
	}
	if strings.Contains(modelLower, "glm-4.7-flashx") {
		return s.fallbackPrices["glm-4.7-flashx"]
	}
	if strings.Contains(modelLower, "glm-4.7-flash") {
		return s.fallbackPrices["glm-4.7-flash"]
	}
	if strings.Contains(modelLower, "glm-4.7") {
		return s.fallbackPrices["glm-4.7"]
	}
	if strings.Contains(modelLower, "glm-4.6") {
		return s.fallbackPrices["glm-4.6"]
	}
	if strings.Contains(modelLower, "glm-4.5-flash") {
		return s.fallbackPrices["glm-4.5-flash"]
	}
	if strings.Contains(modelLower, "glm-4.5-x") || strings.Contains(modelLower, "glm-4.5x") {
		return s.fallbackPrices["glm-4.5-x"]
	}
	if strings.Contains(modelLower, "glm-4.5-airx") || strings.Contains(modelLower, "glm-4.5airx") {
		return s.fallbackPrices["glm-4.5-airx"]
	}
	if strings.Contains(modelLower, "glm-4.5-air") || strings.Contains(modelLower, "glm-4.5air") {
		return s.fallbackPrices["glm-4.5-air"]
	}
	if strings.Contains(modelLower, "glm-4.5") {
		return s.fallbackPrices["glm-4.5"]
	}
	if strings.Contains(modelLower, "glm-4-32b") {
		return s.fallbackPrices["glm-4-32b-0414-128k"]
	}

	if strings.Contains(modelLower, "kimi-for-coding") {
		return s.fallbackPrices["kimi-for-coding"]
	}
	// K3 must be checked before K2. Bare Code aliases are exact to avoid
	// charging unknown K3-like model names. The [1m] suffix is client syntax,
	// not a Kimi API model ID, so it deliberately does not match here.
	if isKimiK3Model(modelLower) {
		return s.fallbackPrices["kimi-k3"]
	}
	if strings.Contains(modelLower, "kimi-k2.6") || strings.Contains(modelLower, "kimi-k2-6") {
		return s.fallbackPrices["kimi-k2.6"]
	}
	if strings.Contains(modelLower, "kimi-k2.5") || strings.Contains(modelLower, "kimi-k2-5") {
		return s.fallbackPrices["kimi-k2.5"]
	}
	if strings.Contains(modelLower, "kimi-k2-thinking") {
		return s.fallbackPrices["kimi-k2-thinking"]
	}
	if strings.Contains(modelLower, "kimi-k2") || strings.Contains(modelLower, "kimi/k2") {
		return s.fallbackPrices["kimi-k2"]
	}

	if strings.Contains(modelLower, "minimax-m3") {
		return s.fallbackPrices["minimax-m3"]
	}
	if strings.Contains(modelLower, "minimax-m2.7-highspeed") || strings.Contains(modelLower, "minimax-m2-7-highspeed") {
		return s.fallbackPrices["minimax-m2.7-highspeed"]
	}
	if strings.Contains(modelLower, "minimax-m2.7") || strings.Contains(modelLower, "minimax-m2-7") {
		return s.fallbackPrices["minimax-m2.7"]
	}
	if strings.Contains(modelLower, "minimax-m2.5") || strings.Contains(modelLower, "minimax-m2-5") {
		return s.fallbackPrices["minimax-m2.5"]
	}
	if strings.Contains(modelLower, "minimax-m2.1") || strings.Contains(modelLower, "minimax-m2-1") {
		return s.fallbackPrices["minimax-m2.1"]
	}
	if strings.Contains(modelLower, "minimax-m2") {
		return s.fallbackPrices["minimax-m2"]
	}

	if strings.Contains(modelLower, "doubao-embedding-vision") {
		return s.fallbackPrices["doubao-embedding-vision"]
	}

	// OpenAI 仅匹配已知 GPT-5/Codex 族，避免未知 OpenAI 型号误计价。
	if isOpenAIGPT63AstraModel(modelLower) {
		return s.fallbackPrices["gpt-6.3-astra"]
	}
	if isOpenAIGPT6AstraPricingModel(modelLower) {
		return s.fallbackPrices["gpt-6-astra"]
	}
	if openai.IsGPT6SolOrLunaModelSpelling(modelLower) {
		if strings.HasPrefix(canonicalizeOpenAIModelAliasSpelling(modelLower), "gpt-6-luna") {
			return s.fallbackPrices["gpt-6-luna"]
		}
		return s.fallbackPrices["gpt-6-sol"]
	}
	if normalized := normalizeKnownOpenAICodexModel(modelLower); normalized != "" {
		switch normalized {
		case "gpt-6.1-terra":
			return s.fallbackPrices["gpt-6.1-terra"]
		case "gpt-6.1-sol":
			return s.fallbackPrices["gpt-6.1-sol"]
		case "gpt-6-astra":
			return s.fallbackPrices["gpt-6-astra"]
		case "gpt-5.6-sol":
			return s.fallbackPrices["gpt-5.6-sol"]
		case "gpt-5.6-terra":
			return s.fallbackPrices["gpt-5.6-terra"]
		case "gpt-5.6-luna":
			return s.fallbackPrices["gpt-5.6-luna"]
		case "gpt-5.5-pro":
			return s.fallbackPrices["gpt-5.5-pro"]
		case "gpt-5.5":
			return s.fallbackPrices["gpt-5.5"]
		case "gpt-5.4-mini":
			return s.fallbackPrices["gpt-5.4-mini"]
		case "gpt-5.4-nano":
			return s.fallbackPrices["gpt-5.4-nano"]
		case "gpt-5.4":
			return s.fallbackPrices["gpt-5.4"]
		case "gpt-5.2":
			return s.fallbackPrices["gpt-5.2"]
		case "gpt-5.3-codex", "gpt-5.3-codex-spark":
			return s.fallbackPrices["gpt-5.3-codex"]
		}
	}

	nativeGrokModel := normalizeGrokProviderModel(modelLower)
	switch nativeGrokModel {
	case "grok-4.7", "grok-4.7-latest":
		return s.fallbackPrices["grok-4.7"]
	case "grok", "grok-latest", "grok-4.3":
		return s.fallbackPrices["grok-4.3"]
	case "grok-build", "grok-build-0.1":
		return s.fallbackPrices["grok-build-0.1"]
	}
	if isUnknownGrokTextModel(nativeGrokModel) {
		return s.fallbackPrices["grok-4.5"]
	}

	return nil
}

func normalizeGrokProviderModel(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	for _, prefix := range []string{"xai/", "x-ai/", "grok/"} {
		if strings.HasPrefix(model, prefix) {
			return normalizeGrokProviderModel(strings.TrimSpace(strings.TrimPrefix(model, prefix)))
		}
	}
	return model
}

func isUnknownGrokTextModel(model string) bool {
	if isGrokMediaFamilyModel(model) {
		return false
	}
	switch {
	case strings.HasPrefix(model, "grok-build"),
		strings.HasPrefix(model, "grok-composer"),
		strings.HasPrefix(model, "composer-"):
		return true
	case len(model) > len("grok-") && strings.HasPrefix(model, "grok-"):
		rest := model[len("grok-"):]
		return rest[0] >= '0' && rest[0] <= '9'
	default:
		return false
	}
}

func isGrokMediaFamilyModel(model string) bool {
	for _, marker := range []string{"imagine", "image", "video", "audio", "voice", "speech", "tts", "transcribe", "realtime", "search"} {
		if strings.Contains(model, marker) {
			return true
		}
	}
	return false
}

// GetModelPricing 获取模型价格配置
func (s *BillingService) GetModelPricing(model string) (*ModelPricing, error) {
	// 标准化模型名称（转小写）
	model = strings.ToLower(model)

	if known, reserved := kimi31ProPricingKey(model); reserved {
		if known {
			return s.modelPricingFromLiteLLM(model, kimi31ProDefaultPricing()), nil
		}
		return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
	}
	if pricing := deepseekBasePricing(model); pricing != nil {
		return pricing, nil
	}
	// 1. 优先从动态价格服务获取
	if s.pricingService != nil {
		litellmPricing := s.pricingService.GetModelPricing(model)
		// LiteLLM 中仅有图片价、没有 token 价的条目不能用于 token 计费，
		// 否则普通请求会被按零价落账；图片计费路径仍直接读取图片价格。
		if litellmPricing != nil && litellmPricing.TokenPricingAbsent {
			litellmPricing = nil
		}
		if litellmPricing != nil {
			return s.modelPricingFromLiteLLM(model, litellmPricing), nil
		}
	}

	if key, reserved := newModelPricingKey(model); reserved {
		if key == "" {
			return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
		}
		return s.modelPricingFromLiteLLM(model, newModelStaticPricing(key)), nil
	}
	if strings.HasPrefix(model, "deepseek-") {
		return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
	}
	if pricing, reserved := geminiUpstreamDefaultPricing(model); reserved {
		if pricing == nil {
			return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
		}
		return s.modelPricingFromLiteLLM(model, pricing), nil
	}
	// 2. 使用硬编码回退价格
	fallback := s.getFallbackPricing(model)
	if fallback != nil {
		if _, seen := s.fallbackWarnSeen.LoadOrStore(model, struct{}{}); !seen {
			log.Printf("[Billing] Using fallback pricing for model: %s", model)
		}
		return s.applyModelSpecificPricingPolicy(model, fallback), nil
	}

	return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
}

func (s *BillingService) modelPricingFromLiteLLM(model string, litellmPricing *LiteLLMModelPricing) *ModelPricing {
	key, _ := newModelPricingKey(model)
	switch key {
	case "", "gemini-helium", "gemini-4-neon", "gemini-3.5-flash-lite":
		// These new Gemini cards are fallbacks only; an exact catalog card
		// remains authoritative, including absent or explicitly zero prices.
	default:
		litellmPricing = supplementNewModelPricing(litellmPricing, key)
	}
	fallback, _ := geminiUpstreamDefaultPricing(model)
	knownGemini := fallback != nil
	isOpus55 := claude.IsOpus55(model) || key == "claude-opus-5-5"
	// 启用 5m/1h 分类计费的条件：
	// 1. 存在 1h 价格
	// 2. 1h 价格 > 5m 价格（防止 LiteLLM 数据错误导致少收费）
	price5m := litellmPricing.CacheCreationInputTokenCost
	price1h := litellmPricing.CacheCreationInputTokenCostAbove1hr
	// For Opus 5.5, missing cache fields follow its known 5m/1h
	// ratios; an explicit zero is a price, not missing data.
	if isOpus55 {
		if !litellmPricing.CacheCreationInputTokenCostExplicit {
			price5m = litellmPricing.InputCostPerToken * 1.25
		}
		if !litellmPricing.CacheCreationInputTokenCostAbove1hrExplicit {
			price1h = price5m * 1.6
		}
	}
	enableBreakdown := (price1h > 0 && price1h > price5m) ||
		(isOpus55 && litellmPricing.CacheCreationInputTokenCostAbove1hrExplicit)
	cacheRead := litellmPricing.CacheReadInputTokenCost
	if isOpus55 && !litellmPricing.CacheReadInputTokenCostExplicit {
		cacheRead = litellmPricing.InputCostPerToken * 0.05
	}
	isGPT63 := isOpenAIGPT63AstraModel(model)
	geminiRoute := lastSegment(normalizeModelNameForPricing(model))
	keepPriorityExplicit := key != "" || knownGemini || isGPT63 || geminiOfflinePriceBase(geminiRoute) != geminiRoute
	var cache12hMultiplier float64
	if isGPT63 && (!litellmPricing.CacheCreationInputTokenCostExplicit || litellmPricing.CacheCreationInputTokenCost == openAIGPT63AstraFallbackPricing.CacheCreationInputTokenCost) {
		cache12hMultiplier = 2
	}
	return s.applyModelSpecificPricingPolicy(model, &ModelPricing{
		CacheCreation12hMultiplier:         cache12hMultiplier,
		InputPricePriorityExplicit:         keepPriorityExplicit && litellmPricing.InputCostPerTokenPriorityExplicit,
		OutputPricePriorityExplicit:        keepPriorityExplicit && litellmPricing.OutputCostPerTokenPriorityExplicit,
		CacheReadPricePriorityExplicit:     keepPriorityExplicit && litellmPricing.CacheReadInputTokenCostPriorityExplicit,
		InputPricePerToken:                 litellmPricing.InputCostPerToken,
		InputPricePerTokenPriority:         litellmPricing.InputCostPerTokenPriority,
		OutputPricePerToken:                litellmPricing.OutputCostPerToken,
		OutputPricePerTokenPriority:        litellmPricing.OutputCostPerTokenPriority,
		CacheCreationPricePerToken:         price5m,
		CacheCreationPricePerTokenPriority: litellmPricing.CacheCreationInputTokenCostPriority,
		CacheCreationPriceExplicit:         litellmPricing.CacheCreationInputTokenCostExplicit,
		CacheCreationPricePriorityExplicit: litellmPricing.CacheCreationInputTokenCostPriorityExplicit,
		StrictPriorityTier:                 isOpus55 || isGPT63 || openai.IsGPT6SolOrLunaModelSpelling(model) || openai.IsGPT61SolModelSpelling(model) || openai.IsGPT61TerraModelSpelling(model),
		CacheReadPricePerToken:             cacheRead,
		CacheReadPricePerTokenPriority:     litellmPricing.CacheReadInputTokenCostPriority,
		CacheCreation5mPrice:               price5m,
		CacheCreation1hPrice:               price1h,
		SupportsCacheBreakdown:             enableBreakdown,
		LongContextInputThreshold:          litellmPricing.LongContextInputTokenThreshold,
		LongContextMetadataPresent:         litellmPricing.LongContextMetadataPresent,
		LongContextThresholdInclusive:      key == "grok-4.7-fast" || strings.EqualFold(litellmPricing.LiteLLMProvider, "xai"),
		LongContextInputMultiplier:         litellmPricing.LongContextInputCostMultiplier,
		LongContextOutputMultiplier:        litellmPricing.LongContextOutputCostMultiplier,
		ImageInputPricePerToken:            litellmPricing.InputCostPerImageToken,
		ImageCacheReadPricePerToken:        litellmPricing.CacheReadInputImageTokenCost,
		ImageOutputPricePerToken:           litellmPricing.OutputCostPerImageToken,
	})
}

// GetModelPricingWithChannel 获取模型定价，渠道配置的价格覆盖默认值
// 仅覆盖渠道中非 nil 的价格字段，nil 字段使用默认定价
func (s *BillingService) GetModelPricingWithChannel(model string, channelPricing *ChannelModelPricing) (*ModelPricing, error) {
	pricing, err := s.GetModelPricing(model)
	if err != nil {
		// Reserved K3.1 variants have no default, but explicit administrator
		// pricing remains usable, just as in the unified resolver.
		if _, reserved := kimi31ProPricingKey(model); !reserved || channelPricing == nil {
			return nil, err
		}
		pricing = &ModelPricing{}
	}
	if channelPricing == nil {
		return pricing, nil
	}
	// 防止渠道覆盖修改 fallbackPrices 中的共享指针。
	cloned := *pricing
	pricing = &cloned
	if channelPricing.InputPrice != nil {
		pricing.InputPricePerToken = *channelPricing.InputPrice
		pricing.InputPricePerTokenPriority = *channelPricing.InputPrice
	}
	if channelPricing.OutputPrice != nil {
		pricing.OutputPricePerToken = *channelPricing.OutputPrice
		pricing.OutputPricePerTokenPriority = *channelPricing.OutputPrice
	}
	if channelPricing.CacheWritePrice != nil {
		pricing.CacheCreationPricePerToken = *channelPricing.CacheWritePrice
		pricing.CacheCreationPricePerTokenPriority = *channelPricing.CacheWritePrice
		pricing.CacheCreationPriceExplicit = true
		pricing.CacheCreationPricePriorityExplicit = true
		pricing.CacheCreation12hMultiplier = 0
		pricing.CacheCreation5mPrice = *channelPricing.CacheWritePrice
		pricing.CacheCreation1hPrice = *channelPricing.CacheWritePrice
	}
	if channelPricing.CacheReadPrice != nil {
		pricing.CacheReadPricePerToken = *channelPricing.CacheReadPrice
		pricing.CacheReadPricePerTokenPriority = *channelPricing.CacheReadPrice
	}
	applyChannelImagePriceOverrides(channelPricing, pricing)
	return pricing, nil
}

// --- 统一计费入口 ---

// CostInput 统一计费输入
type CostInput struct {
	PricingAt      time.Time
	Ctx            context.Context
	Model          string
	GroupID        *int64 // 用于渠道定价查找
	Group          *Group
	Tokens         UsageTokens
	RequestCount   int     // 按次计费时使用
	UsageUnits     float64 // video 模式：视频数量乘以时长秒数
	SizeTier       string  // 按次/图片模式的层级标签（"1K","2K","4K","HD" 等）
	RateMultiplier float64
	ServiceTier    string                // "priority","flex","" 等
	Resolver       *ModelPricingResolver // 定价解析器
	Resolved       *ResolvedPricing      // 可选：预解析的定价结果（避免重复 Resolve 调用）
	// LongContextBillingEnabled is the OpenAI account-level veto. nil keeps
	// the group/preset decision, which is required for Grok and other platforms.
	LongContextBillingEnabled *bool
	// DisableModelLongContextPricing exempts the model-card surcharge only;
	// administrator prices/intervals and normal account/group gates are unchanged.
	DisableModelLongContextPricing bool
}

// CalculateCostUnified 统一计费入口，支持 token、按次、图片和视频计费模式。
// 使用 ModelPricingResolver 解析定价，然后根据 BillingMode 分发计算。
func (s *BillingService) CalculateCostUnified(input CostInput) (*CostBreakdown, error) {
	if input.PricingAt.IsZero() {
		input.PricingAt = requestPricingTime(input.Ctx)
	}
	input.PricingAt = billingReferenceTime(input.PricingAt)
	if input.Resolver == nil && matchGroupModelPricing(input.Group, input.Model) != nil {
		input.Resolver = NewModelPricingResolver(nil, s)
	}
	if input.Resolver == nil && input.Resolved != nil {
		input.Resolver = NewModelPricingResolver(nil, s)
	}
	if input.Resolver == nil {
		// 无 Resolver，回退到旧路径
		applyLongContextBilling := true
		if input.Group != nil {
			applyLongContextBilling = input.Group.LongContextPricingEnabled
		}
		if input.LongContextBillingEnabled != nil {
			applyLongContextBilling = applyLongContextBilling && *input.LongContextBillingEnabled
		}
		return s.calculateCostInternalWithPolicy(input.Model, input.Tokens, input.RateMultiplier, input.ServiceTier, nil, applyLongContextBilling && !input.DisableModelLongContextPricing, input.PricingAt)
	}

	// 优先使用预解析结果，避免重复 Resolve 调用
	resolved := input.Resolved
	if resolved == nil {
		resolved = input.Resolver.Resolve(input.Ctx, PricingInput{
			Model:   input.Model,
			GroupID: input.GroupID,
			Group:   input.Group,
		})
	}

	// 保存时强制 > 0；若仍有负数泄漏（缓存/迁移残留），按 0 处理避免按 1x 误扣。
	if input.RateMultiplier < 0 {
		input.RateMultiplier = 0
	}

	var breakdown *CostBreakdown
	var err error
	switch resolved.Mode {
	case BillingModePerRequest, BillingModeImage, BillingModeVideo:
		breakdown, err = s.calculatePerRequestCost(resolved, input)
	default: // BillingModeToken
		breakdown, err = s.calculateTokenCost(resolved, input)
	}
	if err == nil && breakdown != nil {
		breakdown.BillingMode = string(resolved.Mode)
		if breakdown.BillingMode == "" {
			breakdown.BillingMode = string(BillingModeToken)
		}
	}
	return breakdown, err
}

// calculateTokenCost 按 token 区间计费
func (s *BillingService) calculateTokenCost(resolved *ResolvedPricing, input CostInput) (*CostBreakdown, error) {
	totalContext := saturatingAddNonNegativeInts(input.Tokens.InputTokens, input.Tokens.CacheCreationTokens)
	totalContext = saturatingAddNonNegativeInts(totalContext, input.Tokens.CacheReadTokens)

	pricing := input.Resolver.GetIntervalPricing(resolved, totalContext)
	if pricing == nil {
		return nil, fmt.Errorf("no pricing available for model: %s: %w", input.Model, ErrModelPricingUnavailable)
	}

	// K3.1 domestic standard policy belongs only to default pricing. Preserve
	// all administrator overrides, including zero and interval prices.
	_, kimi31Reserved := kimi31ProPricingKey(input.Model)
	if !kimi31Reserved || (resolved.Source != PricingSourceGroup && resolved.Source != PricingSourceChannel) {
		pricing = s.applyModelSpecificPricingPolicy(input.Model, pricing)
	}
	if resolved.Source != PricingSourceGroup && resolved.Source != PricingSourceChannel {
		pricing = defaultPricingAt(input.Model, pricing, input.PricingAt)
	}

	// 长上下文定价仅在无区间定价时应用（区间定价已包含上下文分层）
	applyLongCtx := len(resolved.Intervals) == 0 && resolved.longContextPricingEnabled && !input.DisableModelLongContextPricing
	if input.LongContextBillingEnabled != nil {
		applyLongCtx = applyLongCtx && *input.LongContextBillingEnabled
	}

	return s.computeTokenBreakdown(pricing, input.Tokens, input.RateMultiplier, input.ServiceTier, applyLongCtx), nil
}

// computeTokenBreakdown 是 token 计费的核心逻辑，由 calculateTokenCost 和 calculateCostInternal 共用。
// applyLongCtx 控制是否检查长上下文定价（区间定价已自含上下文分层，不需要额外应用）。
func (s *BillingService) computeTokenBreakdown(
	pricing *ModelPricing, tokens UsageTokens,
	rateMultiplier float64, serviceTier string,
	applyLongCtx bool,
) *CostBreakdown {
	// 保存时强制 > 0；若仍有负数泄漏，按 0 处理避免按 1x 误扣。
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}

	inputPrice := pricing.InputPricePerToken
	outputPrice := pricing.OutputPricePerToken
	cacheReadPrice := pricing.CacheReadPricePerToken
	cacheCreationPrice := pricing.CacheCreationPricePerToken
	cacheCreationMultiplier := 1.0
	tierMultiplier := 1.0

	if usePriorityServiceTierPricing(serviceTier, pricing, tokens) {
		if pricing.InputPricePerTokenPriority > 0 || pricing.InputPricePriorityExplicit {
			inputPrice = pricing.InputPricePerTokenPriority
		}
		if pricing.OutputPricePerTokenPriority > 0 || pricing.OutputPricePriorityExplicit {
			outputPrice = pricing.OutputPricePerTokenPriority
		}
		if pricing.CacheReadPricePerTokenPriority > 0 || pricing.CacheReadPricePriorityExplicit {
			cacheReadPrice = pricing.CacheReadPricePerTokenPriority
		}
		if pricing.CacheCreationPricePerTokenPriority > 0 ||
			(pricing.StrictPriorityTier && pricing.CacheCreationPricePriorityExplicit) ||
			(!pricing.StrictPriorityTier && pricing.CacheCreationPriceExplicit) {
			cacheCreationPrice = pricing.CacheCreationPricePerTokenPriority
		}
	} else {
		tierMultiplier = serviceTierCostMultiplier(serviceTier)
		if normalizeBillingServiceTier(serviceTier) == OpenAIFastTierUltrafast && pricing.UltrafastMultiplier > 0 {
			tierMultiplier = pricing.UltrafastMultiplier
		}
		if pricing.StrictPriorityTier && normalizeBillingServiceTier(serviceTier) == "fast" {
			tierMultiplier = 2
		}
	}

	longContextPricingEligible := applyLongCtx && s.shouldApplySessionLongContextPricing(tokens, pricing)
	var baselineCost *CostBreakdown
	if longContextPricingEligible {
		baselineCost = s.computeTokenBreakdown(pricing, tokens, rateMultiplier, serviceTier, false)
		inputMultiplier := longContextMultiplierOrOne(pricing.LongContextInputMultiplier)
		inputPrice *= inputMultiplier
		outputPrice *= longContextMultiplierOrOne(pricing.LongContextOutputMultiplier)
		// 缓存读取本质上是输入侧的复用，应与 input 一同应用长上下文倍率；
		// 否则 cache hit 越多，少计的费用越多（见 #2293）。
		cacheReadPrice *= inputMultiplier
		// 缓存创建（cache_write）也是输入侧操作，三档价格（标准 / 5m / 1h）
		// 都通过 computeCacheCreationCost 直接读取 pricing.*，不会经过这里
		// 的倍率修改，因此显式向下传一个倍率，避免长上下文场景下被漏乘。
		cacheCreationMultiplier = inputMultiplier
	}

	bd := &CostBreakdown{}
	if tokens.ImageInputTokens > 0 {
		imageInputTokens := tokens.ImageInputTokens
		textInputTokens := tokens.InputTokens - imageInputTokens
		if textInputTokens < 0 {
			textInputTokens = 0
			imageInputTokens = tokens.InputTokens
		}
		imageInputPrice := pricing.ImageInputPricePerToken
		if imageInputPrice == 0 && !pricing.ImageInputPriceExplicit {
			imageInputPrice = inputPrice
		}
		bd.InputCost = float64(textInputTokens) * inputPrice
		bd.ImageInputCost = float64(imageInputTokens) * imageInputPrice
	} else {
		bd.InputCost = float64(tokens.InputTokens) * inputPrice
	}

	// 分离图片输出 token 与文本输出 token
	textOutputTokens := tokens.OutputTokens - tokens.ImageOutputTokens
	if textOutputTokens < 0 {
		textOutputTokens = 0
	}
	bd.OutputCost = float64(textOutputTokens) * outputPrice

	// 图片输出 token 费用（独立费率）
	if tokens.ImageOutputTokens > 0 {
		imgPrice := pricing.ImageOutputPricePerToken
		if imgPrice == 0 && !pricing.ImageOutputPriceExplicit {
			imgPrice = outputPrice // 回退到常规输出价格
		}
		bd.ImageOutputCost = float64(tokens.ImageOutputTokens) * imgPrice
	}

	// 缓存创建费用
	bd.CacheCreationCost = s.computeCacheCreationCost(pricing, tokens, cacheCreationPrice, cacheCreationMultiplier)
	if normalizeBillingServiceTier(serviceTier) == "priority" &&
		pricing.CacheCreationPricePriorityExplicit && pricing.CacheCreationPricePerTokenPriority == 0 {
		bd.CacheCreationCost = 0
		if pricing.StrictPriorityTier && pricing.SupportsCacheBreakdown {
			// The explicit zero covers 5m only. Preserve the standard 1h
			// bucket and the existing whole-tier multiplier instead of
			// inventing a free 1h priority price.
			_, write1h := normalizeCacheCreationBreakdown(tokens)
			bd.CacheCreationCost = float64(write1h) * pricing.CacheCreation1hPrice * cacheCreationMultiplier
		}
	}

	bd.CacheReadCost = float64(tokens.CacheReadTokens) * cacheReadPrice
	if imageCached := min(max(tokens.ImageCacheReadTokens, 0), max(tokens.CacheReadTokens, 0)); imageCached > 0 && pricing.ImageCacheReadPricePerToken > 0 {
		bd.CacheReadCost = float64(tokens.CacheReadTokens-imageCached)*cacheReadPrice + float64(imageCached)*pricing.ImageCacheReadPricePerToken
	}

	if tierMultiplier != 1.0 {
		bd.InputCost *= tierMultiplier
		bd.ImageInputCost *= tierMultiplier
		bd.OutputCost *= tierMultiplier
		bd.ImageOutputCost *= tierMultiplier
		bd.CacheCreationCost *= tierMultiplier
		bd.CacheReadCost *= tierMultiplier
	}

	bd.TotalCost = bd.InputCost + bd.ImageInputCost + bd.OutputCost + bd.ImageOutputCost +
		bd.CacheCreationCost + bd.CacheReadCost
	bd.ActualCost = bd.TotalCost * rateMultiplier
	bd.LongContextBillingApplied = baselineCost != nil && bd.ActualCost > baselineCost.ActualCost

	return bd
}

// computeCacheCreationCost 计算缓存创建费用（支持 5m/1h 分类或标准计费）。
// multiplier 用于长上下文等场景下的整体价格缩放（普通调用传 1.0 即可）。
func (s *BillingService) computeCacheCreationCost(pricing *ModelPricing, tokens UsageTokens, flatPrice, multiplier float64) float64 {
	short, long := tokens.CacheCreation30mTokens, tokens.CacheCreation12hTokens
	if pricing.CacheCreation12hMultiplier > 0 && tokens.CacheCreationTokens > 0 && short >= 0 && long >= 0 && short <= tokens.CacheCreationTokens && long == tokens.CacheCreationTokens-short {
		return (float64(short) + float64(long)*pricing.CacheCreation12hMultiplier) * flatPrice * multiplier
	}
	if pricing.SupportsCacheBreakdown && (pricing.CacheCreation5mPrice > 0 || pricing.CacheCreation1hPrice > 0) {
		cacheCreation5mTokens, cacheCreation1hTokens := normalizeCacheCreationBreakdown(tokens)
		if cacheCreation5mTokens == 0 && cacheCreation1hTokens == 0 && tokens.CacheCreationTokens > 0 {
			// API 未返回 ephemeral 明细，回退到全部按 5m 单价计费
			return float64(tokens.CacheCreationTokens) * pricing.CacheCreation5mPrice * multiplier
		}
		return float64(cacheCreation5mTokens)*pricing.CacheCreation5mPrice*multiplier +
			float64(cacheCreation1hTokens)*pricing.CacheCreation1hPrice*multiplier
	}
	return float64(tokens.CacheCreationTokens) * flatPrice * multiplier
}

// normalizeCacheCreationBreakdown caps contradictory 5m/1h details at an explicitly
// positive aggregate while retaining their reported ratio as closely as integer tokens allow.
func normalizeCacheCreationBreakdown(tokens UsageTokens) (int, int) {
	cacheCreation5mTokens := tokens.CacheCreation5mTokens
	cacheCreation1hTokens := tokens.CacheCreation1hTokens
	aggregate := tokens.CacheCreationTokens
	if cacheCreation5mTokens < 0 {
		cacheCreation5mTokens = 0
	}
	if cacheCreation1hTokens < 0 {
		cacheCreation1hTokens = 0
	}
	if aggregate <= 0 || (cacheCreation5mTokens <= aggregate && cacheCreation1hTokens <= aggregate-cacheCreation5mTokens) {
		return cacheCreation5mTokens, cacheCreation1hTokens
	}

	detailTotal := float64(cacheCreation5mTokens) + float64(cacheCreation1hTokens)
	normalized5mTokens := math.Round(float64(aggregate) * float64(cacheCreation5mTokens) / detailTotal)
	if normalized5mTokens >= float64(aggregate) {
		cacheCreation5mTokens = aggregate
	} else {
		cacheCreation5mTokens = int(normalized5mTokens)
	}
	return cacheCreation5mTokens, aggregate - cacheCreation5mTokens
}

// calculatePerRequestCost 按次、图片或视频计费。
func (s *BillingService) calculatePerRequestCost(resolved *ResolvedPricing, input CostInput) (*CostBreakdown, error) {
	units := float64(input.RequestCount)
	if resolved != nil && resolved.Mode == BillingModeVideo && input.UsageUnits > 0 {
		units = input.UsageUnits
	}
	if units <= 0 {
		units = 1
	}

	var unitPrice float64

	if input.SizeTier != "" {
		unitPrice = input.Resolver.GetRequestTierPrice(resolved, input.SizeTier)
	}

	if unitPrice == 0 {
		totalContext := input.Tokens.InputTokens + input.Tokens.CacheCreationTokens + input.Tokens.CacheReadTokens
		unitPrice = input.Resolver.GetRequestTierPriceByContext(resolved, totalContext)
	}

	// 回退到默认按次价格
	if unitPrice == 0 {
		unitPrice = resolved.DefaultPerRequestPrice
	}

	totalCost := unitPrice * units
	actualCost := totalCost * input.RateMultiplier

	return &CostBreakdown{
		TotalCost:  totalCost,
		ActualCost: actualCost,
	}, nil
}

// CalculateCost 计算使用费用
func (s *BillingService) CalculateCost(model string, tokens UsageTokens, rateMultiplier float64) (*CostBreakdown, error) {
	return s.calculateCostInternal(model, tokens, rateMultiplier, "", nil)
}

func (s *BillingService) CalculateCostWithServiceTier(model string, tokens UsageTokens, rateMultiplier float64, serviceTier string) (*CostBreakdown, error) {
	return s.calculateCostInternal(model, tokens, rateMultiplier, serviceTier, nil)
}

func (s *BillingService) calculateCostWithServiceTierPolicy(model string, tokens UsageTokens, rateMultiplier float64, serviceTier string, longContextBillingEnabled bool) (*CostBreakdown, error) {
	return s.calculateCostInternalWithPolicy(model, tokens, rateMultiplier, serviceTier, nil, longContextBillingEnabled)
}

func (s *BillingService) calculateCostInternal(model string, tokens UsageTokens, rateMultiplier float64, serviceTier string, channelPricing *ChannelModelPricing) (*CostBreakdown, error) {
	return s.calculateCostInternalWithPolicy(model, tokens, rateMultiplier, serviceTier, channelPricing, true)
}

func (s *BillingService) calculateCostInternalWithPolicy(model string, tokens UsageTokens, rateMultiplier float64, serviceTier string, channelPricing *ChannelModelPricing, longContextBillingEnabled bool, pricingTimes ...time.Time) (*CostBreakdown, error) {
	var pricing *ModelPricing
	var err error
	if channelPricing != nil {
		pricing, err = s.GetModelPricingWithChannel(model, channelPricing)
	} else {
		pricing, err = s.GetModelPricing(model)
	}
	if err != nil {
		return nil, err
	}

	if channelPricing == nil {
		at := time.Time{}
		if len(pricingTimes) > 0 {
			at = pricingTimes[0]
		}
		pricing = defaultPricingAt(model, pricing, at)
	}
	// 旧路径始终检查长上下文定价（无区间定价概念）
	return s.computeTokenBreakdown(pricing, tokens, rateMultiplier, serviceTier, longContextBillingEnabled), nil
}

func isKimiK3Model(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	return model == "kimi-k3" || strings.HasSuffix(model, "/kimi-k3") ||
		model == "k3" || model == "k3-256k" ||
		strings.HasSuffix(model, "/k3") || strings.HasSuffix(model, "/k3-256k")
}

func (s *BillingService) applyModelSpecificPricingPolicy(model string, pricing *ModelPricing) *ModelPricing {
	if pricing == nil {
		return nil
	}
	if isKimiK3Model(model) {
		cloned := *pricing
		cloned.InputPricePerToken = 20e-6
		cloned.OutputPricePerToken = 100e-6
		cloned.CacheReadPricePerToken = 2e-6
		cloned.CacheCreationPricePerToken = 20e-6
		cloned.CacheCreation5mPrice = 20e-6
		cloned.CacheCreation1hPrice = 40e-6
		cloned.SupportsCacheBreakdown = true
		return &cloned
	}
	normalized := normalizeKnownOpenAICodexModel(model)
	isGPT56 := normalized == "gpt-5.6-sol" || normalized == "gpt-5.6-terra" || normalized == "gpt-5.6-luna"
	isGPT63 := isOpenAIGPT63AstraModel(model)
	isGPT6 := openai.IsGPT6SolOrLunaModelSpelling(model) || openai.IsGPT61SolModelSpelling(model) || openai.IsGPT61TerraModelSpelling(model) || isGPT63
	isAstra := isOpenAIGPT6AstraPricingModel(model)
	usesLongContextPricing := isOpenAIGPT54Model(model) || isGPT6 || isAstra
	if !isGPT56 && !isGPT6 && !usesLongContextPricing {
		return pricing
	}
	needsLongContextPolicy := usesLongContextPricing && !pricing.LongContextMetadataPresent &&
		(pricing.LongContextInputThreshold <= 0 || pricing.LongContextInputMultiplier <= 0 || pricing.LongContextOutputMultiplier <= 0)
	needsCacheCreationPolicy := (isGPT56 || isGPT6) && !pricing.CacheCreationPriceExplicit &&
		(pricing.CacheCreationPricePerToken <= 0 ||
			(pricing.InputPricePerTokenPriority > 0 && pricing.CacheCreationPricePerTokenPriority <= 0))
	usesUltrafast := !isGPT63 && (isAstra || openAIModelSupportsUltrafast(model))
	if !needsLongContextPolicy && !needsCacheCreationPolicy && !usesUltrafast {
		return pricing
	}
	cloned := *pricing
	if usesUltrafast {
		cloned.UltrafastMultiplier = 3
	}
	if needsCacheCreationPolicy {
		if cloned.CacheCreationPricePerToken <= 0 {
			cloned.CacheCreationPricePerToken = cloned.InputPricePerToken * 1.25
		}
		if cloned.CacheCreationPricePerTokenPriority <= 0 {
			cloned.CacheCreationPricePerTokenPriority = cloned.InputPricePerTokenPriority * 1.25
		}
	}
	if needsLongContextPolicy {
		if cloned.LongContextInputThreshold <= 0 {
			cloned.LongContextInputThreshold = openAIGPT54LongContextInputThreshold
		}
		if cloned.LongContextInputMultiplier <= 0 {
			cloned.LongContextInputMultiplier = openAIGPT54LongContextInputMultiplier
		}
		if cloned.LongContextOutputMultiplier <= 0 {
			cloned.LongContextOutputMultiplier = openAIGPT54LongContextOutputMultiplier
		}
	}
	return &cloned
}

func longContextMultiplierOrOne(multiplier float64) float64 {
	if multiplier <= 0 {
		return 1
	}
	return multiplier
}

func (s *BillingService) shouldApplySessionLongContextPricing(tokens UsageTokens, pricing *ModelPricing) bool {
	if pricing == nil || pricing.LongContextInputThreshold <= 0 {
		return false
	}
	if pricing.LongContextInputMultiplier <= 1 && pricing.LongContextOutputMultiplier <= 1 {
		return false
	}
	totalInputTokens := saturatingAddNonNegativeInts(tokens.InputTokens, tokens.CacheCreationTokens)
	totalInputTokens = saturatingAddNonNegativeInts(totalInputTokens, tokens.CacheReadTokens)
	if pricing.LongContextThresholdInclusive {
		return totalInputTokens >= pricing.LongContextInputThreshold
	}
	return totalInputTokens > pricing.LongContextInputThreshold
}

func isOpenAIGPT54Model(model string) bool {
	// 仅当模型字符串实际属于已知 GPT-5/Codex 族时才做归一判定，避免
	// normalizeCodexModel 的默认兜底把非 OpenAI 模型（claude-*、gemini-*、gpt-4o）
	// 误识别为 gpt-5.4。
	normalized := normalizeKnownOpenAICodexModel(model)
	return normalized == "gpt-5.4" || normalized == "gpt-5.5" || normalized == "gpt-5.5-pro" ||
		normalized == "gpt-5.6-sol" || normalized == "gpt-5.6-terra" || normalized == "gpt-5.6-luna"
}

// CalculateCostWithConfig 使用配置中的默认倍率计算费用
func (s *BillingService) CalculateCostWithConfig(model string, tokens UsageTokens) (*CostBreakdown, error) {
	multiplier := s.cfg.Default.RateMultiplier
	if multiplier <= 0 {
		multiplier = 1.0
	}
	return s.CalculateCost(model, tokens, multiplier)
}

// CalculateCostWithLongContext 计算费用，支持长上下文双倍计费
// threshold: 阈值（如 200000），超过此值的部分按 extraMultiplier 倍计费
// extraMultiplier: 超出部分的倍率（如 2.0 表示双倍）
//
// 示例：缓存 210k + 输入 10k = 220k，阈值 200k，倍率 2.0
// 拆分为：范围内 (200k, 0) + 范围外 (10k, 10k)
// 范围内正常计费，范围外 × 2 计费
func (s *BillingService) CalculateCostWithLongContext(model string, tokens UsageTokens, rateMultiplier float64, threshold int, extraMultiplier float64, pricingTimes ...time.Time) (*CostBreakdown, error) {
	at := time.Time{}
	if len(pricingTimes) > 0 {
		at = pricingTimes[0]
	}
	at = billingReferenceTime(at)
	calculate := func(tokens UsageTokens, rate float64) (*CostBreakdown, error) {
		return s.calculateCostInternalWithPolicy(model, tokens, rate, "", nil, true, at)
	}
	pricing, err := s.GetModelPricing(model)
	if err != nil {
		return nil, err
	}
	if deepseekPricingModel(model) != "" {
		return calculate(tokens, rateMultiplier)
	}
	// Metadata (including explicit disabled policy) selects whole-session billing
	// before splitting; otherwise the catalog ladder could be charged twice.
	if pricing.LongContextMetadataPresent {
		return s.computeTokenBreakdown(pricing, tokens, rateMultiplier, "", true), nil
	}
	// 未启用长上下文计费，直接走正常计费
	if threshold <= 0 || extraMultiplier <= 1 {
		return calculate(tokens, rateMultiplier)
	}

	// 计算总输入 token（缓存读取 + 新输入）
	total := saturatingAddNonNegativeInts(tokens.CacheReadTokens, tokens.InputTokens)
	if total <= threshold {
		return calculate(tokens, rateMultiplier)
	}

	// 拆分成范围内和范围外
	var inRangeCacheTokens, inRangeInputTokens int
	var outRangeCacheTokens, outRangeInputTokens int

	if tokens.CacheReadTokens >= threshold {
		// 缓存已超过阈值：范围内只有缓存，范围外是超出的缓存+全部输入
		inRangeCacheTokens = threshold
		inRangeInputTokens = 0
		outRangeCacheTokens = tokens.CacheReadTokens - threshold
		outRangeInputTokens = tokens.InputTokens
	} else {
		// 缓存未超过阈值：范围内是全部缓存+部分输入，范围外是剩余输入
		inRangeCacheTokens = tokens.CacheReadTokens
		inRangeInputTokens = threshold - tokens.CacheReadTokens
		outRangeCacheTokens = 0
		outRangeInputTokens = tokens.InputTokens - inRangeInputTokens
	}

	// 图片输入 token 是 InputTokens 的子集，但 usage 不包含它们在上下文中的
	// 精确位置。按阈值内外的输入 token 比例拆分，既保持总数守恒，也避免把
	// 全部图片费用武断地归到某一侧。
	imageInputTokens := tokens.ImageInputTokens
	if imageInputTokens < 0 {
		imageInputTokens = 0
	}
	if imageInputTokens > tokens.InputTokens {
		imageInputTokens = tokens.InputTokens
	}
	inRangeImageInputTokens := proportionalTokenCount(imageInputTokens, inRangeInputTokens, tokens.InputTokens)
	outRangeImageInputTokens := imageInputTokens - inRangeImageInputTokens

	// 范围内部分：正常计费
	inRangeTokens := UsageTokens{
		InputTokens:            inRangeInputTokens,
		ImageInputTokens:       inRangeImageInputTokens,
		OutputTokens:           tokens.OutputTokens, // 输出只算一次
		CacheCreationTokens:    tokens.CacheCreationTokens,
		CacheReadTokens:        inRangeCacheTokens,
		CacheCreation5mTokens:  tokens.CacheCreation5mTokens,
		CacheCreation1hTokens:  tokens.CacheCreation1hTokens,
		CacheCreation30mTokens: tokens.CacheCreation30mTokens,
		CacheCreation12hTokens: tokens.CacheCreation12hTokens,
		ImageOutputTokens:      tokens.ImageOutputTokens,
	}
	inRangeCost, err := calculate(inRangeTokens, rateMultiplier)
	if err != nil {
		return nil, err
	}

	// 范围外部分：× extraMultiplier 计费
	outRangeTokens := UsageTokens{
		InputTokens:      outRangeInputTokens,
		ImageInputTokens: outRangeImageInputTokens,
		CacheReadTokens:  outRangeCacheTokens,
	}
	outRangeCost, err := calculate(outRangeTokens, rateMultiplier*extraMultiplier)
	if err != nil {
		return inRangeCost, fmt.Errorf("out-range cost: %w", err)
	}

	// 合并成本
	return &CostBreakdown{
		InputCost:         inRangeCost.InputCost + outRangeCost.InputCost,
		ImageInputCost:    inRangeCost.ImageInputCost + outRangeCost.ImageInputCost,
		OutputCost:        inRangeCost.OutputCost,
		ImageOutputCost:   inRangeCost.ImageOutputCost,
		CacheCreationCost: inRangeCost.CacheCreationCost,
		CacheReadCost:     inRangeCost.CacheReadCost + outRangeCost.CacheReadCost,
		TotalCost:         inRangeCost.TotalCost + outRangeCost.TotalCost,
		ActualCost:        inRangeCost.ActualCost + outRangeCost.ActualCost,
	}, nil
}

func proportionalTokenCount(value, part, total int) int {
	if value <= 0 || part <= 0 || total <= 0 {
		return 0
	}
	if value > total {
		value = total
	}
	if part > total {
		part = total
	}
	hi, lo := bits.Mul64(uint64(value), uint64(part))
	quotient, _ := bits.Div64(hi, lo, uint64(total))
	return int(quotient)
}

func saturatingAddNonNegativeInts(a, b int) int {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	maxInt := int(^uint(0) >> 1)
	if a > maxInt-b {
		return maxInt
	}
	return a + b
}

// ListSupportedModels 列出所有支持的模型（现在总是返回true，因为有模糊匹配）
func (s *BillingService) ListSupportedModels() []string {
	models := make([]string, 0)
	// 返回回退价格支持的模型系列
	for model := range s.fallbackPrices {
		models = append(models, model)
	}
	return models
}

// IsModelSupported 检查模型是否支持（现在总是返回true，因为有模糊匹配回退）
func (s *BillingService) IsModelSupported(model string) bool {
	// 所有Claude模型都有回退价格支持
	modelLower := strings.ToLower(model)
	return strings.Contains(modelLower, "claude") ||
		strings.Contains(modelLower, "opus") ||
		strings.Contains(modelLower, "sonnet") ||
		strings.Contains(modelLower, "haiku")
}

// GetEstimatedCost 估算费用（用于前端展示）
func (s *BillingService) GetEstimatedCost(model string, estimatedInputTokens, estimatedOutputTokens int) (float64, error) {
	tokens := UsageTokens{
		InputTokens:  estimatedInputTokens,
		OutputTokens: estimatedOutputTokens,
	}

	breakdown, err := s.CalculateCostWithConfig(model, tokens)
	if err != nil {
		return 0, err
	}

	return breakdown.ActualCost, nil
}

// GetPricingServiceStatus 获取价格服务状态
func (s *BillingService) GetPricingServiceStatus() map[string]any {
	if s.pricingService != nil {
		return s.pricingService.GetStatus()
	}
	return map[string]any{
		"model_count":  len(s.fallbackPrices),
		"last_updated": "using fallback",
		"local_hash":   "N/A",
	}
}

// ForceUpdatePricing 强制更新价格数据
func (s *BillingService) ForceUpdatePricing() error {
	if s.pricingService != nil {
		return s.pricingService.ForceUpdate()
	}
	return fmt.Errorf("pricing service not initialized")
}

// ImagePriceConfig 图片计费配置
type ImagePriceConfig struct {
	Price1K *float64 // 1K 尺寸价格（nil 表示使用默认值）
	Price2K *float64 // 2K 尺寸价格（nil 表示使用默认值）
	Price4K *float64 // 4K 尺寸价格（nil 表示使用默认值）
}

// CalculateImageCost 计算图片生成费用
// model: 请求的模型名称（用于获取 LiteLLM 默认价格）
// imageSize: 图片尺寸 "1K", "2K", "4K"
// imageCount: 生成的图片数量
// groupConfig: 分组配置的价格（可能为 nil，表示使用默认值）
// rateMultiplier: 费率倍数
func (s *BillingService) CalculateImageCost(model string, imageSize string, imageCount int, groupConfig *ImagePriceConfig, rateMultiplier float64) *CostBreakdown {
	if imageCount <= 0 {
		return &CostBreakdown{}
	}
	imageSize = NormalizeImageBillingTierOrDefault(imageSize)

	// 获取单价
	unitPrice := s.getImageUnitPrice(model, imageSize, groupConfig)

	// 计算总费用
	totalCost := unitPrice * float64(imageCount)

	// 应用倍率（保存时强制 > 0；负数按 0 处理避免按 1x 误扣）
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	actualCost := totalCost * rateMultiplier

	return &CostBreakdown{
		TotalCost:   totalCost,
		ActualCost:  actualCost,
		BillingMode: string(BillingModeImage),
	}
}

// getImageUnitPrice 获取图片单价
func (s *BillingService) getImageUnitPrice(model string, imageSize string, groupConfig *ImagePriceConfig) float64 {
	// 优先使用分组配置的价格
	if groupConfig != nil {
		switch imageSize {
		case "1K":
			if groupConfig.Price1K != nil {
				return *groupConfig.Price1K
			}
		case "2K":
			if groupConfig.Price2K != nil {
				return *groupConfig.Price2K
			}
		case "4K":
			if groupConfig.Price4K != nil {
				return *groupConfig.Price4K
			}
		}
	}

	// 回退到 LiteLLM 默认价格
	return s.getDefaultImagePrice(model, imageSize)
}

// getDefaultImagePrice 获取 LiteLLM 默认图片价格
func (s *BillingService) getDefaultImagePrice(model string, imageSize string) float64 {
	// Only the finite new image cards use this fallback and explicit-zero policy.
	if fallback, _ := geminiUpstreamDefaultPricing(model); fallback != nil && fallback.Mode == "image_generation" {
		basePrice := fallback.OutputCostPerImage
		if s.pricingService != nil {
			if pricing := s.pricingService.GetModelPricing(model); pricing != nil &&
				(pricing.OutputCostPerImageExplicit || pricing.OutputCostPerImage > 0) {
				basePrice = pricing.OutputCostPerImage
			}
		}
		switch imageSize {
		case "2K":
			return basePrice * 1.5
		case "4K":
			return basePrice * 2
		default:
			return basePrice
		}
	}
	basePrice := 0.0

	// 从 PricingService 获取 output_cost_per_image
	if s.pricingService != nil {
		pricing := s.pricingService.GetModelPricing(model)
		if pricing != nil && pricing.OutputCostPerImage > 0 {
			basePrice = pricing.OutputCostPerImage
		}
	}

	// 如果没有找到价格，使用硬编码默认值（$0.134，来自 gemini-3-pro-image-preview）
	if basePrice <= 0 {
		basePrice = 0.134
	}

	// 2K 尺寸 1.5 倍，4K 尺寸翻倍
	if imageSize == "2K" {
		return basePrice * 1.5
	}
	if imageSize == "4K" {
		return basePrice * 2
	}

	return basePrice
}
