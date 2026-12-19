// Package openai provides helpers and types for OpenAI API integration.
package openai

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// Model represents an OpenAI model
type Model struct {
	ID          string `json:"id"`
	Object      string `json:"object"`
	Created     int64  `json:"created"`
	OwnedBy     string `json:"owned_by"`
	Type        string `json:"type"`
	DisplayName string `json:"display_name"`
}

// DefaultModels OpenAI models list
var DefaultModels = []Model{
	{ID: "gpt-5.6-sol", Object: "model", Created: 1780876800, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.6 Sol"},
	{ID: "gpt-6.3-astra", Object: "model", Created: 1796947200, OwnedBy: "openai", Type: "model", DisplayName: "GPT-6.3 Astra"},
	{ID: "gpt-6.1-terra", Object: "model", Created: 1792972800, OwnedBy: "openai", Type: "model", DisplayName: "GPT-6.1 Terra"},
	{ID: "gpt-6-astra", Object: "model", Created: 1788480000, OwnedBy: "openai", Type: "model", DisplayName: "GPT-6 Astra"},
	{ID: "gpt-6", Object: "model", Created: 1788480000, OwnedBy: "openai", Type: "model", DisplayName: "GPT-6 (Astra)"},
	{ID: "gpt-6-sol", Object: "model", Created: 1788480000, OwnedBy: "openai", Type: "model", DisplayName: "GPT-6 Sol"},
	{ID: "gpt-6-luna", Object: "model", Created: 1788480000, OwnedBy: "openai", Type: "model", DisplayName: "GPT-6 Luna"},
	{ID: "gpt-5.6", Object: "model", Created: 1780876800, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.6 (Sol)"},
	{ID: "gpt-5.6-terra", Object: "model", Created: 1780876800, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.6 Terra"},
	{ID: "gpt-5.6-luna", Object: "model", Created: 1780876800, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.6 Luna"},
	{ID: "gpt-5.5", Object: "model", Created: 1776873600, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.5"},
	{ID: "gpt-5.4", Object: "model", Created: 1738368000, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.4"},
	{ID: "gpt-5.4-mini", Object: "model", Created: 1738368000, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.4 Mini"},
	{ID: "gpt-5.3-codex", Object: "model", Created: 1735689600, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.3 Codex"},
	{ID: "gpt-5.3-codex-spark", Object: "model", Created: 1735689600, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.3 Codex Spark"},
	{ID: "codex-auto-review", Object: "model", Created: 1776902400, OwnedBy: "openai", Type: "model", DisplayName: "Codex Auto Review"},
	{ID: "gpt-5.2", Object: "model", Created: 1733875200, OwnedBy: "openai", Type: "model", DisplayName: "GPT-5.2"},
	{ID: "gpt-image-1", Object: "model", Created: 1733875200, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 1"},
	{ID: "gpt-image-1.5", Object: "model", Created: 1735689600, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 1.5"},
	{ID: "gpt-image-2", Object: "model", Created: 1738368000, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2"},
	{ID: "gpt-image-2.6-flare", Object: "model", Created: 1793404800, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2.6 Flare"},
	{ID: "gpt-image-2.6-sunburst", Object: "model", Created: 1793404800, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2.6 Sunburst"},
	{ID: "gpt-image-2.5-flare", Object: "model", Created: 1788825600, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2.5 Flare"},
	{ID: "gpt-image-2.5-sunburst", Object: "model", Created: 1788825600, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2.5 Sunburst"},
	{ID: "gpt-image-2.5-flare-2026-09-08", Object: "model", Created: 1788825600, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2.5 Flare (2026-09-08)"},
	{ID: "gpt-image-2.5-sunburst-2026-09-08", Object: "model", Created: 1788825600, OwnedBy: "openai", Type: "model", DisplayName: "GPT Image 2.5 Sunburst (2026-09-08)"},
}

// DefaultModelIDs returns the default model ID list
func DefaultModelIDs() []string {
	ids := make([]string, len(DefaultModels))
	for i, m := range DefaultModels {
		ids[i] = m.ID
	}
	return ids
}

// DefaultTestModel default model for testing OpenAI accounts
const DefaultTestModel = "gpt-5.4"

// CodexUsageProbeModel is the model used for OAuth Codex usage probes.
const CodexUsageProbeModel = "codex-auto-review"

// DefaultInstructions default instructions for non-Codex CLI requests
// Content loaded from instructions.txt at compile time
//
//go:embed instructions.txt
var DefaultInstructions string

// instructionsGPT51 / instructionsGPT52 / instructionsGPT55 are the Codex CLI
// base prompts for non-codex GPT-5.x models. GPT-5.5 is also the latest
// fallback for GPT-5.3/GPT-5.4 and unknown models.
//
//go:embed instructions_gpt5_1.txt
var instructionsGPT51 string

//go:embed instructions_gpt5_2.txt
var instructionsGPT52 string

//go:embed instructions_gpt5_5.txt
var instructionsGPT55 string

// Source: upstream b939fa9d4, openai/codex models.json at 121f91fd5d9d.
//
//go:embed instructions_gpt6_astra.txt
var instructionsGPT6Astra string

// CodexGPT63AstraMetadata is the official Codex descriptor for GPT-6.3 Astra.
//
//go:embed codex_gpt63_astra.json
var CodexGPT63AstraMetadata []byte

// CodexGPT61TerraMetadata is the official descriptor bundled by the fixed
// openai/codex 126a0ee92ed2c5e73cd8a8f7e37563e8527552d7 snapshot.
//
//go:embed codex_gpt61_terra.json
var CodexGPT61TerraMetadata []byte

func latestCodexInstructions() string {
	if v := strings.TrimSpace(instructionsGPT55); v != "" {
		return instructionsGPT55
	}
	return DefaultInstructions
}

func codexDescriptorInstructions(data []byte) string {
	var descriptor struct {
		ModelMessages struct {
			InstructionsTemplate string `json:"instructions_template"`
		} `json:"model_messages"`
	}
	if err := json.Unmarshal(data, &descriptor); err != nil {
		panic(err)
	}
	return descriptor.ModelMessages.InstructionsTemplate
}

var (
	instructionsGPT63Astra = codexDescriptorInstructions(CodexGPT63AstraMetadata)
	instructionsGPT61Terra = codexDescriptorInstructions(CodexGPT61TerraMetadata)
)

// CodexBaseInstructionsForModel returns the closest Codex base prompt for a
// model. Codex-family models use the GPT-5 Codex prompt, GPT-5.1/5.2/5.5 use
// their matching prompts, and unversioned or unknown models fall back to the
// latest known prompt.
func CodexBaseInstructionsForModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(m, '/'); slash >= 0 {
		m = strings.TrimSpace(m[slash+1:])
	}
	m = strings.ReplaceAll(m, "_", "-")
	m = strings.Join(strings.Fields(m), "-")
	for strings.Contains(m, "--") {
		m = strings.ReplaceAll(m, "--", "-")
	}
	switch {
	case GPT63ModelID(m) != "":
		return instructionsGPT63Astra
	case IsGPT61TerraModelSpelling(m):
		return instructionsGPT61Terra
	case m == "gpt-6" || m == "gpt-6-astra" || strings.HasPrefix(m, "gpt-6-astra-"):
		if strings.TrimSpace(instructionsGPT6Astra) != "" {
			return instructionsGPT6Astra
		}
	case strings.Contains(m, "codex"):
		return DefaultInstructions
	case strings.HasPrefix(m, "gpt-5.5"):
		return latestCodexInstructions()
	case strings.HasPrefix(m, "gpt-5.2"):
		if v := strings.TrimSpace(instructionsGPT52); v != "" {
			return instructionsGPT52
		}
	case strings.HasPrefix(m, "gpt-5.1"):
		if v := strings.TrimSpace(instructionsGPT51); v != "" {
			return instructionsGPT51
		}
	}
	return latestCodexInstructions()
}

// IsGPT6SolOrLunaModelSpelling accepts the two official IDs and local effort
// and compact suffixes, but not other GPT-6 families or unknown variants.
func IsGPT6SolOrLunaModelSpelling(model string) bool {
	id := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(id, '/'); slash >= 0 {
		id = id[slash+1:]
	}
	id = strings.ReplaceAll(id, "_", "-")
	for strings.Contains(id, "--") {
		id = strings.ReplaceAll(id, "--", "-")
	}
	for _, base := range []string{"gpt-6-sol", "gpt-6-luna"} {
		if id == base {
			return true
		}
		suffix, ok := strings.CutPrefix(id, base+"-")
		if !ok {
			continue
		}
		switch suffix {
		case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
			return true
		}
	}
	return false
}

// GPT63ModelID returns the canonical GPT-6.3 Astra model ID for published
// snapshots and supported reasoning spellings. Unknown variants are rejected.
func GPT63ModelID(model string) string {
	id := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(id, '/'); slash >= 0 {
		id = id[slash+1:]
	}
	id = strings.ReplaceAll(id, "_", "-")
	id = strings.Join(strings.Fields(id), "-")
	for strings.Contains(id, "--") {
		id = strings.ReplaceAll(id, "--", "-")
	}
	if id == "gpt-6.3-astra" {
		return id
	}
	if suffix, ok := strings.CutPrefix(id, "gpt-6.3-astra-"); ok {
		switch suffix {
		case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
			return "gpt-6.3-astra"
		}
		if isGPT6DateSuffix(suffix) {
			return "gpt-6.3-astra"
		}
	}
	return ""
}

func isGPT6DateSuffix(suffix string) bool {
	if len(suffix) != 10 || suffix[4] != '-' || suffix[7] != '-' {
		return false
	}
	for i := 0; i < len(suffix); i++ {
		if i == 4 || i == 7 {
			continue
		}
		if suffix[i] < '0' || suffix[i] > '9' {
			return false
		}
	}
	return true
}

// RequiresResponsesForToolCalls reports models whose tool calls require Responses.
func RequiresResponsesForToolCalls(model string) bool {
	return GPT63ModelID(model) != "" || IsGPT61TerraModelSpelling(model)
}

// ValidateGPT63ReasoningEffort rejects none and minimal. Codex uses the
// distinct wire value "disabled" for Persistent mode.
func ValidateGPT63ReasoningEffort(model, effort string) error {
	if GPT63ModelID(model) == "" {
		return nil
	}
	var label string
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "none":
		label = "无"
	case "minimal":
		label = "最低"
	default:
		return nil
	}
	return fmt.Errorf("GPT-6.3 Astra 不支持推理等级「%s」。请将推理等级改为「低」或更高，然后重新发送。", label)
}

// IsGPT61TerraModelSpelling recognizes Terra and its supported local suffixes.
func IsGPT61TerraModelSpelling(model string) bool {
	id := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(id, '/'); slash >= 0 {
		id = id[slash+1:]
	}
	id = strings.ReplaceAll(id, "_", "-")
	id = strings.Join(strings.Fields(id), "-")
	for strings.Contains(id, "--") {
		id = strings.ReplaceAll(id, "--", "-")
	}
	if id == "gpt-6.1-terra" {
		return true
	}
	suffix, ok := strings.CutPrefix(id, "gpt-6.1-terra-")
	if !ok {
		return false
	}
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
		return true
	}
	return false
}

// ValidateGPT61TerraReasoningEffort uses the API scale, not the Codex
// descriptor's separate low-through-ultra scale.
func ValidateGPT61TerraReasoningEffort(model, effort string) error {
	if !IsGPT61TerraModelSpelling(model) {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "", "none", "low", "medium", "high", "xhigh", "max":
		return nil
	default:
		return fmt.Errorf("gpt-6.1-terra does not support reasoning effort %q; use none, low, medium, high, xhigh or max", effort)
	}
}

// IsGPT61SolModelSpelling recognizes pricing aliases without accepting unknown variants.
func IsGPT61SolModelSpelling(model string) bool {
	id := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(id, '/'); slash >= 0 {
		id = id[slash+1:]
	}
	id = strings.ReplaceAll(id, "_", "-")
	id = strings.Join(strings.Fields(id), "-")
	for strings.Contains(id, "--") {
		id = strings.ReplaceAll(id, "--", "-")
	}
	if id == "gpt-6.1-sol" {
		return true
	}
	suffix, ok := strings.CutPrefix(id, "gpt-6.1-sol-")
	if !ok {
		return false
	}
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
		return true
	}
	return false
}
