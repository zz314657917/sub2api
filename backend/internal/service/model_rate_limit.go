package service

import (
	"context"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
)

const (
	antigravityGeminiModelRateLimitKey = "antigravity:gemini"
	antigravityArgonModelRateLimitKey  = "antigravity:gemini:argon"
	modelRateLimitsKey                 = "model_rate_limits"
	openAICodexSparkRateLimitReason    = "openai_codex_spark_rate_limit"
	// anthropicFableRateLimitKey 是 7d_oi（Fable 专属窗口）的家族级 scope。
	// 命中后所有 Fable 变体（含 5.1 和 TTL 后缀）都不再调度到该账号。
	anthropicFableRateLimitKey = "claude-fable-5"
)

func normalizeModelRateLimitLookupKey(modelKey string) string {
	modelKey = strings.TrimSpace(modelKey)
	if isCodexSparkModel(modelKey) {
		return normalizeCodexModel(modelKey)
	}
	return modelKey
}

// isRateLimitActiveForKey 检查指定 key 的限流是否生效
func (a *Account) isRateLimitActiveForKey(key string) bool {
	resetAt := a.modelRateLimitResetAt(key)
	return resetAt != nil && time.Now().Before(*resetAt)
}

// getRateLimitRemainingForKey 获取指定 key 的限流剩余时间，0 表示未限流或已过期
func (a *Account) getRateLimitRemainingForKey(key string) time.Duration {
	resetAt := a.modelRateLimitResetAt(key)
	if resetAt == nil {
		return 0
	}
	remaining := time.Until(*resetAt)
	if remaining > 0 {
		return remaining
	}
	return 0
}

func (a *Account) isModelRateLimitedWithContext(ctx context.Context, requestedModel string) bool {
	for _, key := range a.modelRateLimitKeysForRequest(ctx, requestedModel) {
		if a.isRateLimitActiveForKey(key) {
			return true
		}
	}
	return false
}

// GetModelRateLimitRemainingTime 获取模型限流剩余时间
// 返回 0 表示未限流或已过期
func (a *Account) GetModelRateLimitRemainingTime(requestedModel string) time.Duration {
	return a.GetModelRateLimitRemainingTimeWithContext(context.Background(), requestedModel)
}

func (a *Account) GetModelRateLimitRemainingTimeWithContext(ctx context.Context, requestedModel string) time.Duration {
	remaining := time.Duration(0)
	for _, key := range a.modelRateLimitKeysForRequest(ctx, requestedModel) {
		if candidate := a.getRateLimitRemainingForKey(key); candidate > remaining {
			remaining = candidate
		}
	}
	return remaining
}

func (a *Account) modelRateLimitKeysForRequest(ctx context.Context, requestedModel string) []string {
	if a == nil {
		return nil
	}

	modelKey := a.GetMappedModel(requestedModel)
	if a.Platform == PlatformAntigravity {
		modelKey = resolveFinalAntigravityModelKey(ctx, a, requestedModel)
	}
	modelKey = normalizeModelRateLimitLookupKey(modelKey)
	if modelKey == "" {
		return nil
	}

	if a.Platform == PlatformAntigravity {
		return antigravityModelRateLimitKeys(a, modelKey)
	}
	keys := []string{modelKey}
	if a.Platform == PlatformOpenAI {
		// Responses records cooldowns under the wire model. Keep legacy mapped keys too.
		if limits, _ := a.Extra[modelRateLimitsKey].(map[string]any); len(limits) > 0 {
			model, compact := requestedModel, false
			if forward, ok := openAIForwardModelFromContext(ctx); ok {
				model, compact = forward.model, forward.useCompactModelMapping
			}
			if actual := resolveOpenAIAccountUpstreamModelForRequest(a, model, compact); actual != "" && actual != modelKey {
				keys = append(keys, actual)
			}
		}
	}
	if a.Platform == PlatformAnthropic && isAnthropicFableModel(modelKey) && modelKey != anthropicFableRateLimitKey {
		keys = append(keys, anthropicFableRateLimitKey)
	}
	return keys
}

func isAnthropicFableModel(model string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(model)), "fable")
}

func resolveFinalAntigravityModelKey(ctx context.Context, account *Account, requestedModel string) string {
	modelKey, ok := resolveGeminiThinkingVariantForLevel(account, requestedModel, "high")
	if !ok {
		modelKey = mapAntigravityModel(account, requestedModel)
	}
	if modelKey == "" {
		return ""
	}
	// thinking 会影响 Antigravity 最终模型名（例如 claude-sonnet-4-5 -> claude-sonnet-4-5-thinking）
	if enabled, ok := ThinkingEnabledFromContext(ctx); ok {
		modelKey = applyThinkingModelSuffix(modelKey, enabled)
	}
	return modelKey
}

func isAntigravityGeminiModel(model string) bool {
	return strings.HasPrefix(normalizeAntigravityModelName(model), "gemini-")
}

func antigravityModelRateLimitKeys(account *Account, model string) []string {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil
	}
	keys := []string{model}
	if isAntigravityGeminiModel(model) && !isAntigravityGeminiImageModel(model) && model != antigravityGeminiModelRateLimitKey {
		familyKey := antigravityGeminiModelRateLimitKey
		// Pro has a separate Argon quota pool. Ultra and unknown plans retain
		// the shared Gemini scope; Argon variants still cool down together.
		if account != nil && strings.EqualFold(strings.TrimSpace(antigravity.TierIDToPlanType(account.GetCredential("plan_type"))), "Pro") {
			normalized := normalizeAntigravityModelName(model)
			if normalized == "gemini-4-argon" || strings.HasPrefix(normalized, "gemini-4-argon-") {
				familyKey = antigravityArgonModelRateLimitKey
			}
		}
		keys = append(keys, familyKey)
	}
	return keys
}

func isAntigravityGeminiImageModel(model string) bool {
	normalized := normalizeAntigravityModelName(model)
	return strings.HasPrefix(normalized, "gemini-") && strings.Contains(normalized, "-image")
}

func (a *Account) modelRateLimitResetAt(scope string) *time.Time {
	if a == nil || a.Extra == nil || scope == "" {
		return nil
	}
	rawLimits, ok := a.Extra[modelRateLimitsKey].(map[string]any)
	if !ok {
		return nil
	}
	rawLimit, ok := rawLimits[scope].(map[string]any)
	if !ok {
		return nil
	}
	resetAtRaw, ok := rawLimit["rate_limit_reset_at"].(string)
	if !ok || strings.TrimSpace(resetAtRaw) == "" {
		return nil
	}
	resetAt, err := time.Parse(time.RFC3339, resetAtRaw)
	if err != nil {
		return nil
	}
	return &resetAt
}
