package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// 国产供应商（kimi/zhipu/deepseek）的响应式冷却辅助。
//
// 与 openai/anthropic 不同：
//   - 余额不足是「可恢复」状态（充值/检测恢复后自动重新调度），不能走 handleAuthError
//     永久置 status=error。这里改为 SetTempUnschedulable，由 CN 余额检测周期任务
//     （cn_provider_balance_check_service.go）在余额恢复后 ClearTempUnschedulable。
//   - Coding Plan 滚动窗口耗尽（429）的冷却终点应是真实的窗口重置时间（已由
//     CNProviderQuotaService 落入 account.Extra 快照），而非默认的秒级兜底。

// cnBalanceExtraSuffixLow 标记账号响应过「余额不足」，供余额检测任务区分
// 「确属余额不足」与「尚未探测」。
const cnBalanceExtraSuffixLow = "balance_low"

const kimiConcurrentRequestLimitMessage = "You've reached your concurrent request limit. Please wait for your ongoing requests to finish and try again."

const cnConcurrencyLimitReasonPrefix = "cn_concurrency_limit"

const cnQuotaExhausted403ErrorType = "access_terminated_error"

const cnQuotaExhaustedReasonPrefix = "cn_quota_exhausted"

func isCNProviderConcurrencyLimit403(account *Account, upstreamMsg string) bool {
	return account != nil && account.Platform == PlatformKimi &&
		strings.TrimSpace(upstreamMsg) == kimiConcurrentRequestLimitMessage
}

// isCNProviderQuotaExhausted403 only recognizes the recoverable Coding Plan
// quota signal. Other 403 responses must retain the existing breaker path.
func isCNProviderQuotaExhausted403(account *Account, responseBody []byte, upstreamMsg string) bool {
	if account == nil || !account.IsCNProvider() || !cnAccountIsCodingPlan(account) {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(upstreamMsg))
	if strings.Contains(msg, "usage limit") || strings.Contains(msg, "quota will reset") {
		return true
	}
	return strings.EqualFold(
		strings.TrimSpace(gjson.GetBytes(responseBody, "error.type").String()),
		cnQuotaExhausted403ErrorType,
	)
}

// handleCNProviderQuotaExhausted403 pauses a recoverable Coding Plan quota
// exhaustion until its next known window reset. A missing or unwritable
// snapshot falls back to a bounded temporary pause and never SetError.
func (s *RateLimitService) handleCNProviderQuotaExhausted403(
	ctx context.Context,
	account *Account,
	upstreamMsg string,
) {
	if until := cnProviderQuotaSnapshotReset(account, time.Now()); until != nil {
		if err := s.accountRepo.SetRateLimited(ctx, account.ID, *until); err == nil {
			s.notifyAccountSchedulingBlocked(account, *until, cnQuotaExhaustedReasonPrefix)
			slog.Info("cn_quota_exhausted_rate_limited",
				"account_id", account.ID,
				"platform", account.Platform,
				"reset_at", *until,
			)
			return
		} else {
			slog.Warn("cn_quota_exhausted_set_rate_limited_failed", "account_id", account.ID, "error", err)
		}
	}

	reason := cnQuotaExhaustedReasonPrefix
	if msg := strings.TrimSpace(upstreamMsg); msg != "" {
		reason += ": " + msg
	}
	until := time.Now().Add(time.Duration(openAI403CooldownMinutesDefault) * time.Minute)
	if err := s.accountRepo.SetTempUnschedulable(ctx, account.ID, until, reason); err != nil {
		slog.Warn("cn_quota_exhausted_set_temp_unschedulable_failed", "account_id", account.ID, "error", err)
		return
	}
	s.notifyAccountSchedulingBlocked(account, until, cnQuotaExhaustedReasonPrefix)
	slog.Info("cn_quota_exhausted_temp_unschedulable",
		"account_id", account.ID,
		"platform", account.Platform,
		"until", until.UTC(),
	)
}

func (s *RateLimitService) handleCNProviderConcurrencyLimit403(ctx context.Context, account *Account) {
	until := time.Now().Add(time.Duration(openAI403CooldownMinutesDefault) * time.Minute)
	reason := cnConcurrencyLimitReasonPrefix + ": " + kimiConcurrentRequestLimitMessage
	if err := s.accountRepo.SetTempUnschedulable(ctx, account.ID, until, reason); err != nil {
		slog.Warn("cn_concurrency_limit_set_temp_unschedulable_failed", "account_id", account.ID, "error", err)
		return
	}
	slog.Info("cn_provider_concurrency_limited",
		"account_id", account.ID,
		"platform", account.Platform,
		"until", until.UTC(),
	)
}

// cnProviderResponseIndicatesInsufficientBalance 通过响应体文案识别余额不足
// （智谱 payg 无独立余额端点，仅能靠响应文案识别）。
func cnProviderResponseIndicatesInsufficientBalance(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	s := strings.ToLower(string(body))
	return strings.Contains(s, "余额不足") ||
		strings.Contains(s, "insufficient balance") ||
		strings.Contains(s, "insufficient_credit") ||
		strings.Contains(s, "balance is not enough") ||
		strings.Contains(s, "no enough balance")
}

// A frequency-only response may use the existing short 429 fallback, but only
// when every observed local quota window is usable and comfortably below 90%.
func cnProviderResponseIndicatesFrequencyLimit(platform string, body []byte) bool {
	message := strings.ToLower(string(body))
	for _, marker := range []string{
		"额度", "配额", "限额", "用量", "已用尽", "耗尽", "用完", "余额", "欠费",
		"quota", "usage limit", "insufficient", "balance", "credit",
	} {
		if strings.Contains(message, marker) {
			return false
		}
	}
	// 智谱 1305 的平台过载与账号额度无关，沿用限频的短冷却护栏。
	if platform == PlatformZhipu && strings.Contains(message, "访问量过大") {
		return true
	}
	for _, marker := range []string{
		"速率限制", "请求频率", "访问频率", "请求过于频繁", "请求太频繁",
		"too many requests", "rate limit exceeded", "rate_limit_exceeded", "ratelimit exceeded",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func cnProviderQuotaSnapshotAllowsFrequencyCooldown(account *Account) bool {
	if account == nil {
		return false
	}
	seen := false
	for _, suffix := range []string{cnExtraSuffix5hUsed, cnExtraSuffixWeeklyUsed} {
		raw, present := account.Extra[cnExtraKey(account.Platform, suffix)]
		if !present {
			continue
		}
		seen = true
		var percent float64
		var err error
		switch value := raw.(type) {
		case float64:
			percent = value
		case float32:
			percent = float64(value)
		case int:
			percent = float64(value)
		case int64:
			percent = float64(value)
		case json.Number:
			if !json.Valid([]byte(value)) {
				return false
			}
			percent, err = value.Float64()
		case string:
			value = strings.TrimSpace(value)
			if !json.Valid([]byte(value)) {
				return false
			}
			percent, err = strconv.ParseFloat(value, 64)
		default:
			return false
		}
		// Do not treat a malformed snapshot as zero usage.
		if err != nil || math.IsNaN(percent) || math.IsInf(percent, 0) || percent < 0 || percent >= 90 {
			return false
		}
	}
	return seen
}

// handleCNProviderInsufficientBalance 把余额不足标记为可恢复的临时停调：
// 写入 balance_low 快照 + SetTempUnschedulable 一个余额检测周期，
// 由周期任务在余额恢复后清除。返回前已通知调度阻塞。
func (s *RateLimitService) handleCNProviderInsufficientBalance(
	ctx context.Context,
	account *Account,
	upstreamMsg string,
) {
	msg := cnBalanceLowReason(upstreamMsg)

	if err := s.accountRepo.UpdateExtra(ctx, account.ID, map[string]any{
		cnExtraKey(account.Platform, cnBalanceExtraSuffixLow): true,
	}); err != nil {
		slog.Warn("cn_balance_low_mark_failed", "account_id", account.ID, "error", err)
	}

	until := time.Now().Add(s.cnBalanceCooldownDuration())
	if err := s.accountRepo.SetTempUnschedulable(ctx, account.ID, until, msg); err != nil {
		slog.Warn("cn_balance_set_temp_unschedulable_failed", "account_id", account.ID, "error", err)
		return
	}
	slog.Info("cn_provider_insufficient_balance",
		"account_id", account.ID,
		"platform", account.Platform,
		"until", until.UTC(),
	)
}

// cnBalanceCooldownDuration 返回余额不足临时停调的持续时长（= 2× 余额检测周期，
// 默认 20 分钟）。周期任务会在余额恢复后提前清除，故此处只需保证冷却覆盖到下一次
// 周期检测即可。
func (s *RateLimitService) cnBalanceCooldownDuration() time.Duration {
	minutes := 10
	if s != nil && s.cfg != nil {
		if cfgMin := s.cfg.Gateway.CNProviders.BalanceCheckIntervalMinutes; cfgMin > 0 {
			minutes = cfgMin
		}
	}
	cooldown := time.Duration(minutes) * time.Minute * 2
	if cooldown < time.Minute {
		cooldown = 10 * time.Minute
	}
	return cooldown
}

// cnProviderQuotaSnapshotReset 读取 Coding Plan 账号快照中最早一个仍在未来的窗口
// 重置时间（5h / weekly）。429 多数由 5h 滚动窗口触发，取较早的重置点可避免
// 把账号冷却到 weekly 重置（可达数天）的过度停调；如果确是 weekly 窗口耗尽，
// 周期额度探测刷新快照后阈值评估会再次停调到正确的时间点。
// 无快照或均已过期返回 nil。
func cnProviderQuotaSnapshotReset(account *Account, now time.Time) *time.Time {
	if account == nil || !account.IsCNProvider() || !cnAccountIsCodingPlan(account) || len(account.Extra) == 0 {
		return nil
	}
	provider := account.Platform
	var earliest *time.Time
	for _, suffix := range []string{cnExtraSuffix5hReset, cnExtraSuffixWeeklyReset} {
		t := parseCNProviderResetAt(account.Extra[cnExtraKey(provider, suffix)])
		if t == nil || !t.After(now) {
			continue
		}
		if earliest == nil || t.Before(*earliest) {
			earliest = t
		}
	}
	return earliest
}

// applyCNProviderReactive429 处理国产供应商的 429 响应。
// 返回 true 表示已处理（调用方应 return），false 表示未命中、继续走默认 429 逻辑。
func (s *RateLimitService) applyCNProviderReactive429(
	ctx context.Context,
	account *Account,
	headers http.Header,
	responseBody []byte,
) bool {
	if !account.IsCNProvider() {
		return false
	}
	// 1) 余额不足文案：可恢复临时停调（含智谱 payg 这类无余额端点的场景）。
	if cnProviderResponseIndicatesInsufficientBalance(responseBody) {
		s.handleCNProviderInsufficientBalance(ctx, account, extractUpstreamErrorMessage(responseBody))
		return true
	}
	// 2) Frequency-only Coding Plan 429s with safe snapshots use the configured
	// short fallback in handle429 instead of pausing until a window reset.
	if cnAccountIsCodingPlan(account) &&
		cnProviderResponseIndicatesFrequencyLimit(account.Platform, responseBody) &&
		cnProviderQuotaSnapshotAllowsFrequencyCooldown(account) {
		return false
	}
	// 3) Coding Plan 窗口耗尽：冷却到快照中最早的窗口重置点（见
	// cnProviderQuotaSnapshotReset：429 多由 5h 窗口触发，取较早点避免过度停调）。
	if cnAccountIsCodingPlan(account) {
		if until := cnProviderQuotaSnapshotReset(account, time.Now()); until != nil {
			if err := s.accountRepo.SetRateLimited(ctx, account.ID, *until); err != nil {
				slog.Warn("rate_limit_set_failed", "account_id", account.ID, "error", err)
				return true
			}
			slog.Info("cn_coding_plan_rate_limited",
				"account_id", account.ID,
				"platform", account.Platform,
				"reset_at", *until,
			)
			return true
		}
	}
	return false
}

func parseCNProviderResetAt(raw any) *time.Time {
	var parsed time.Time
	switch value := raw.(type) {
	case time.Time:
		parsed = value
	case *time.Time:
		if value == nil {
			return nil
		}
		parsed = *value
	case string:
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		var err error
		parsed, err = time.Parse(time.RFC3339, value)
		if err != nil {
			return nil
		}
	case float64:
		if value <= 0 {
			return nil
		}
		if value < 1_000_000_000_000 {
			value *= 1000
		}
		parsed = time.UnixMilli(int64(value)).UTC()
	case json.Number:
		numeric, err := value.Float64()
		if err != nil || numeric <= 0 {
			return nil
		}
		if numeric < 1_000_000_000_000 {
			numeric *= 1000
		}
		parsed = time.UnixMilli(int64(numeric)).UTC()
	default:
		return nil
	}
	if parsed.IsZero() {
		return nil
	}
	parsed = parsed.UTC()
	return &parsed
}
