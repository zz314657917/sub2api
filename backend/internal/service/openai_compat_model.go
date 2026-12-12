package service

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

// Only effort and compact aliases collapse to the base ID on the wire.
// A dated snapshot must stay pinned even though it shares the base price.
func splitGPT63Model(model string) (string, string) {
	base := openai.GPT63ModelID(model)
	if base == "" {
		return "", ""
	}
	canonical := canonicalizeOpenAIModelAliasSpelling(model)
	suffix, _ := strings.CutPrefix(canonical, base+"-")
	if canonical == base || suffix == "openai-compact" {
		return base, ""
	}
	if isCodexDateSuffix(suffix) {
		return canonical, ""
	}
	return base, suffix
}

func NormalizeOpenAICompatRequestedModel(model string) string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return ""
	}
	if id, _ := splitGPT63Model(trimmed); id != "" {
		return id
	}
	if openai.IsGPT61TerraModelSpelling(trimmed) {
		return "gpt-6.1-terra"
	}

	normalized, _, ok := splitOpenAICompatReasoningModel(trimmed)
	if !ok || normalized == "" {
		return trimmed
	}
	return normalized
}

func applyOpenAICompatModelNormalization(req *apicompat.AnthropicRequest) {
	if req == nil {
		return
	}

	if isOpenAIGPT63AstraModel(req.Model) || openai.IsGPT61TerraModelSpelling(req.Model) {
		canonical := canonicalizeOpenAIModelAliasSpelling(req.Model)
		req.Model = NormalizeOpenAICompatRequestedModel(req.Model)
		if suffix, ok := strings.CutPrefix(canonical, req.Model+"-"); ok && suffix != "openai-compact" && (req.OutputConfig == nil || strings.TrimSpace(req.OutputConfig.Effort) == "") {
			if req.OutputConfig == nil {
				req.OutputConfig = &apicompat.AnthropicOutputConfig{}
			}
			req.OutputConfig.Effort = suffix
		}
		return
	}

	originalModel := strings.TrimSpace(req.Model)
	if originalModel == "" {
		return
	}

	normalizedModel, derivedEffort, hasReasoningSuffix := splitOpenAICompatReasoningModel(originalModel)
	if hasReasoningSuffix && normalizedModel != "" {
		req.Model = normalizedModel
	}

	if req.OutputConfig != nil && strings.TrimSpace(req.OutputConfig.Effort) != "" {
		return
	}

	claudeEffort := openAIReasoningEffortToClaudeOutputEffort(derivedEffort)
	if claudeEffort == "" {
		return
	}

	if req.OutputConfig == nil {
		req.OutputConfig = &apicompat.AnthropicOutputConfig{}
	}
	req.OutputConfig.Effort = claudeEffort
}

func splitOpenAICompatReasoningModel(model string) (normalizedModel string, reasoningEffort string, ok bool) {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return "", "", false
	}

	if id, effort := splitGPT63Model(trimmed); id != "" {
		return id, effort, effort != ""
	}
	modelID := trimmed
	if strings.Contains(modelID, "/") {
		parts := strings.Split(modelID, "/")
		modelID = parts[len(parts)-1]
	}
	modelID = strings.TrimSpace(modelID)
	if !strings.HasPrefix(strings.ToLower(modelID), "gpt-") {
		return trimmed, "", false
	}

	parts := strings.FieldsFunc(strings.ToLower(modelID), func(r rune) bool {
		switch r {
		case '-', '_', ' ':
			return true
		default:
			return false
		}
	})
	if len(parts) == 0 {
		return trimmed, "", false
	}

	last := strings.NewReplacer("-", "", "_", "", " ", "").Replace(parts[len(parts)-1])
	switch last {
	case "none", "minimal":
	case "low", "medium", "high":
		reasoningEffort = last
	case "xhigh", "extrahigh":
		reasoningEffort = "xhigh"
	default:
		return trimmed, "", false
	}

	return normalizeCodexModel(modelID), reasoningEffort, true
}

func openAIReasoningEffortToClaudeOutputEffort(effort string) string {
	switch strings.TrimSpace(effort) {
	case "low", "medium", "high":
		return effort
	case "xhigh":
		return "max"
	default:
		return ""
	}
}

func openAICompatAnthropicReasoningEffort(req *apicompat.AnthropicRequest, upstreamModel, convertedEffort string) string {
	if convertedEffort == "none" {
		return convertedEffort
	}
	if req != nil && openai.IsGPT61TerraModelSpelling(upstreamModel) && req.OutputConfig != nil && (req.Thinking == nil || req.Thinking.Type != "disabled") {
		effort := strings.ToLower(strings.TrimSpace(req.OutputConfig.Effort))
		if effort == "none" || effort == "max" {
			return effort
		}
	}
	if req == nil || req.OutputConfig == nil || !strings.EqualFold(strings.TrimSpace(req.OutputConfig.Effort), "max") {
		return convertedEffort
	}
	if normalized := normalizeOpenAIReasoningEffortForModel(req.OutputConfig.Effort, upstreamModel); normalized != "" {
		return normalized
	}
	return convertedEffort
}
