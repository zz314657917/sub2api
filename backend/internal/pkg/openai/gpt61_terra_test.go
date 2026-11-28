package openai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFeature20261108TerraDescriptorAndEffort(t *testing.T) {
	var descriptor map[string]any
	if err := json.Unmarshal(CodexGPT61TerraMetadata, &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor["default_reasoning_level"] != "low" || descriptor["context_window"] != float64(500000) || descriptor["max_context_window"] != float64(872000) {
		t.Fatal(descriptor)
	}
	for _, effort := range []string{"none", "low", "medium", "high", "xhigh", "max"} {
		if err := ValidateGPT61TerraReasoningEffort("gpt-6.1-terra", effort); err != nil {
			t.Fatal(err)
		}
	}
	for _, effort := range []string{"minimal", "ultra", "invalid"} {
		if ValidateGPT61TerraReasoningEffort("gpt-6.1-terra", effort) == nil {
			t.Fatal(effort)
		}
	}
	for _, model := range []string{"gpt-6.1-terra", "openai/gpt_6.1_terra-max", "gpt-6.1-terra-openai-compact"} {
		if !IsGPT61TerraModelSpelling(model) || !strings.Contains(CodexBaseInstructionsForModel(model), "You") {
			t.Fatal(model)
		}
	}
	for _, model := range []string{"gpt-6.1-terra-unknown", "gpt-6.1-terra-ultra", "gpt-6.1-sol"} {
		if IsGPT61TerraModelSpelling(model) {
			t.Fatal(model)
		}
	}
}
