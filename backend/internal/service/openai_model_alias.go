package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

func lastOpenAIModelSegment(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	if strings.Contains(model, "/") {
		parts := strings.Split(model, "/")
		model = parts[len(parts)-1]
	}
	return strings.TrimSpace(model)
}

func canonicalizeOpenAIModelAliasSpelling(model string) string {
	model = strings.ToLower(lastOpenAIModelSegment(model))
	if model == "" {
		return ""
	}

	normalized := strings.ReplaceAll(model, "_", "-")
	normalized = strings.Join(strings.Fields(normalized), "-")
	for strings.Contains(normalized, "--") {
		normalized = strings.ReplaceAll(normalized, "--", "-")
	}

	if strings.HasPrefix(normalized, "gpt5") {
		normalized = "gpt-5" + strings.TrimPrefix(normalized, "gpt5")
	}
	if !strings.HasPrefix(normalized, "gpt-") && !strings.Contains(normalized, "codex") {
		return ""
	}

	replacements := []struct {
		from string
		to   string
	}{
		{"gpt-5.4mini", "gpt-5.4-mini"},
		{"gpt-5.4nano", "gpt-5.4-nano"},
		{"gpt-5.3-codexspark", "gpt-5.3-codex-spark"},
		{"gpt-5.3codexspark", "gpt-5.3-codex-spark"},
		{"gpt-5.3codex", "gpt-5.3-codex"},
	}
	for _, replacement := range replacements {
		normalized = strings.ReplaceAll(normalized, replacement.from, replacement.to)
	}
	return normalized
}

func normalizeKnownOpenAICodexModel(model string) string {
	normalized := canonicalizeOpenAIModelAliasSpelling(model)
	if normalized == "" {
		return ""
	}
	if modelID := openai.GPT63ModelID(normalized); modelID != "" {
		return modelID
	}
	if strings.HasPrefix(normalized, "gpt-6.3-astra-") {
		return ""
	}
	if openai.IsGPT61TerraModelSpelling(normalized) {
		return "gpt-6.1-terra"
	}
	// Unknown Terra spellings must not fall through to broad Codex aliases.
	if strings.HasPrefix(normalized, "gpt-6.1-terra-") {
		return ""
	}
	if openai.IsGPT61SolModelSpelling(normalized) {
		return "gpt-6.1-sol"
	}

	if mapped := getNormalizedCodexModel(normalized); mapped != "" {
		return mapped
	}
	if strings.HasSuffix(normalized, "-openai-compact") {
		if mapped := getNormalizedCodexModel(strings.TrimSuffix(normalized, "-openai-compact")); mapped != "" {
			return mapped
		}
	}
	if mapped, handled := normalizeOpenAIGPT56Alias(normalized); handled {
		return mapped
	}

	switch {
	case isOpenAIGPT6AstraModel(normalized):
		return "gpt-6-astra"
	case normalized == "gpt-6-sol" || normalized == "gpt-6-luna":
		return normalized
	case strings.Contains(normalized, "gpt-5.5-pro"):
		return "gpt-5.5-pro"
	case strings.Contains(normalized, "gpt-5.5"):
		return "gpt-5.5"
	case strings.Contains(normalized, "gpt-5.4-mini"):
		return "gpt-5.4-mini"
	case strings.Contains(normalized, "gpt-5.4-nano"):
		return "gpt-5.4-nano"
	case strings.Contains(normalized, "gpt-5.4"):
		return "gpt-5.4"
	case strings.Contains(normalized, "gpt-5.2"):
		return "gpt-5.2"
	case strings.Contains(normalized, "gpt-5.3-codex-spark"):
		return "gpt-5.3-codex-spark"
	case strings.Contains(normalized, "gpt-5.3-codex"):
		return "gpt-5.3-codex"
	case strings.Contains(normalized, "gpt-5.3"):
		return "gpt-5.3-codex"
	case strings.Contains(normalized, "codex"):
		return "gpt-5.3-codex"
	case strings.Contains(normalized, "gpt-5"):
		return "gpt-5.4"
	default:
		return ""
	}
}

// isOpenAIGPT6AstraModel reports the public GPT-6 alias and Astra variants.
// Unrelated GPT-6 families remain outside the known-model allowlist.
func isOpenAIGPT6AstraModel(model string) bool {
	normalized := canonicalizeOpenAIModelAliasSpelling(model)
	return normalized == "gpt-6" || normalized == "gpt-6-astra"
}

func isOpenAIGPT63AstraModel(model string) bool {
	return openai.GPT63ModelID(model) != ""
}

// Keep pricing aliases separate from request capability/model validation.
func isOpenAIGPT6AstraPricingModel(model string) bool {
	if isOpenAIGPT6AstraModel(model) {
		return true
	}
	canonical := canonicalizeOpenAIModelAliasSpelling(model)
	suffix, ok := strings.CutPrefix(canonical, "gpt-6-astra-")
	if !ok {
		return false
	}
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
		return true
	}
	return false
}

func normalizeOpenAIGPT56Alias(normalized string) (string, bool) {
	const prefix = "gpt-5.6"
	if normalized == prefix {
		return "gpt-5.6-sol", true
	}

	suffix, ok := strings.CutPrefix(normalized, prefix+"-")
	if !ok {
		return "", false
	}

	variants := []struct {
		name   string
		target string
	}{
		{name: "sol", target: "gpt-5.6-sol"},
		{name: "terra", target: "gpt-5.6-terra"},
		{name: "luna", target: "gpt-5.6-luna"},
	}
	for _, variant := range variants {
		if suffix == variant.name {
			return variant.target, true
		}
		if variantSuffix, found := strings.CutPrefix(suffix, variant.name+"-"); found {
			if isOpenAIGPT56Suffix(variantSuffix) {
				return variant.target, true
			}
			return "", true
		}
	}

	if isOpenAIGPT56Suffix(suffix) {
		return "gpt-5.6-sol", true
	}
	return "", true
}

func isOpenAIGPT56Suffix(suffix string) bool {
	return suffix == "max" || isKnownCodexModelSuffix(suffix)
}

func isOpenAIGPT56Model(model string) bool {
	normalized := canonicalizeOpenAIModelAliasSpelling(model)
	mapped, handled := normalizeOpenAIGPT56Alias(normalized)
	return handled && mapped != ""
}

func appendUsageBillingModelCandidate(candidates []string, seen map[string]struct{}, model string) []string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return candidates
	}
	add := func(candidate string) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			return
		}
		key := strings.ToLower(candidate)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
	}

	add(trimmed)
	if canonical := canonicalizeOpenAIModelAliasSpelling(trimmed); canonical != "" {
		add(canonical)
	}
	if normalized := normalizeKnownOpenAICodexModel(trimmed); normalized != "" {
		add(normalized)
	}
	return candidates
}

func usageBillingModelCandidates(primary string, alternates ...string) []string {
	seen := make(map[string]struct{}, 1+len(alternates))
	candidates := appendUsageBillingModelCandidate(nil, seen, primary)
	for _, alternate := range alternates {
		candidates = appendUsageBillingModelCandidate(candidates, seen, alternate)
	}
	return candidates
}

func firstUsageBillingModel(candidates []string) string {
	for _, candidate := range candidates {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
