package service

import (
	"context"
	"math"
	"net/url"
	"strings"

	"github.com/tidwall/gjson"
)

const (
	APIProtocolAdaptive            = "adaptive"
	DefaultMiniMaxBaseURL          = "https://api.minimaxi.com/v1"
	DefaultMiniMaxAnthropicBaseURL = "https://api.minimaxi.com/anthropic"
)

func MiniMaxDefaultModels() []string { return []string{"MiniMax-M3", "MiniMax-M2.7", "MiniMax-M2.5"} }
func IsMiniMaxModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(m, "minimax/") || strings.HasPrefix(m, "minimax-") || strings.HasPrefix(m, "abab5") || strings.HasPrefix(m, "abab6") || strings.HasPrefix(m, "abab7")
}
func miniMaxTextEndpoint(path string) bool {
	switch strings.TrimSuffix(path, "/") {
	case "/v1/messages", "/v1/messages/count_tokens", "/v1/chat/completions", "/chat/completions", "/v1/responses", "/responses", "/backend-api/codex/responses":
		return true
	}
	return false
}

// Existing routes win collisions. An unprefixed alias must actually be mapped
// by a schedulable MiniMax member of this group, not another group's account.
func (s *APIKeyService) ResolveMiniMaxCompositeRequest(ctx context.Context, key *APIKey, path, forced, model string, image bool) *APIKey {
	if key == nil || key.Group == nil || key.Group.Platform != PlatformComposite || image || (forced != "" && forced != PlatformMiniMax) || !miniMaxTextEndpoint(path) || model == "" || s == nil || s.compositeAccounts == nil {
		return key
	}
	accounts, err := s.compositeAccounts.ListSchedulableByGroupID(ctx, key.Group.ID)
	if err != nil {
		return key
	}
	miniMaxMatch, legacyMember := false, false
	for i := range accounts {
		a := &accounts[i]
		_, mapped := a.ResolveMappedModel(model)
		if !a.IsMiniMax() {
			legacyMember = true
			if mapped {
				return key
			}
			continue
		}
		if mapped || (IsMiniMaxModel(model) && a.IsModelSupported(model)) {
			miniMaxMatch = true
		}
	}
	if !miniMaxMatch {
		return key
	}
	if legacyMember {
		for _, id := range defaultCatalogModelIDs(PlatformComposite) {
			if id == model {
				return key
			}
		}
	}
	copyKey, group := *key, *key.Group
	group.Platform = PlatformMiniMax
	copyKey.Group = &group
	return &copyKey
}
func (a *Account) IsMiniMax() bool { return a != nil && a.Platform == PlatformMiniMax }
func (a *Account) usesConfiguredNativeResponses() bool {
	return (a.IsMiniMax() || a.IsDeepseek()) && (a.GetAPIProtocol() == APIProtocolResponses || a.GetAPIProtocol() == APIProtocolAdaptive)
}
func (a *Account) minimaxProtocolOverride(protocol string) string {
	switch urls := a.Credentials["api_base_urls"].(type) {
	case map[string]any:
		v, _ := urls[protocol].(string)
		return strings.TrimSpace(v)
	case map[string]string:
		return strings.TrimSpace(urls[protocol])
	}
	return ""
}
func (a *Account) minimaxBaseURL(protocol string) string {
	if a.GetAPIProtocol() == APIProtocolAdaptive {
		if base := a.minimaxProtocolOverride(protocol); base != "" {
			return base
		}
	}
	if protocol == APIProtocolChatCompletions || a.GetAPIProtocol() == protocol {
		if base := strings.TrimSpace(a.GetCredential("base_url")); base != "" {
			return base
		}
	}
	if protocol == APIProtocolAnthropic {
		return DefaultMiniMaxAnthropicBaseURL
	}
	return DefaultMiniMaxBaseURL
}
func (a *Account) responsesBaseURL() string {
	if a.IsMiniMax() {
		return a.minimaxBaseURL(APIProtocolResponses)
	}
	return a.GetOpenAIBaseURL()
}

// An adaptive account shares one key for all its endpoints. Do not send a
// relay key to the official billing service even if just one endpoint is custom.
func miniMaxQuotaURL(a *Account) string {
	if !a.IsMiniMax() || a.Type != AccountTypeAPIKey || a.GetAccountMode() != AccountModeCoding {
		return ""
	}
	bases := []string{a.GetOpenAIBaseURL(), strings.TrimSpace(a.GetCredential("base_url"))}
	if a.GetAPIProtocol() == APIProtocolAdaptive {
		for _, p := range []string{APIProtocolChatCompletions, APIProtocolAnthropic, APIProtocolResponses} {
			bases = append(bases, a.minimaxProtocolOverride(p))
		}
	}
	host := "api.minimaxi.com"
	for i, base := range bases {
		if base == "" {
			continue
		}
		u, err := url.Parse(base)
		if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
			return ""
		}
		switch strings.ToLower(u.Hostname()) {
		case "api.minimax.io":
			if i == 0 {
				host = "api.minimax.io"
			}
		case "api.minimax.com", "api.minimaxi.com":
		default:
			return ""
		}
	}
	return "https://" + host + "/v1/api/openplatform/coding_plan/remains"
}
func parseMiniMaxUsageTiers(body []byte) []CNQuotaTier {
	var tiers []CNQuotaTier
	for _, item := range gjson.GetBytes(body, "model_remains").Array() {
		if !strings.EqualFold(item.Get("model_name").String(), "general") {
			continue
		}
		add := func(window, percent, reset string) {
			remaining, ok := cnParseF64(item.Get(percent).Value())
			if ok && !math.IsNaN(remaining) && !math.IsInf(remaining, 0) {
				tiers = append(tiers, CNQuotaTier{Window: window, UsedPercent: math.Max(0, math.Min(100, 100-remaining)), ResetAt: cnNormalizeResetTime(item.Get(reset).Value())})
			}
		}
		add("5h", "current_interval_remaining_percent", "end_time")
		if item.Get("current_weekly_status").Int() == 1 {
			add("weekly", "current_weekly_remaining_percent", "weekly_end_time")
		}
		break
	}
	return tiers
}
