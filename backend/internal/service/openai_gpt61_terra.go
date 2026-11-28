package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
)

// Run after model mapping and before legacy conversion/normalization. The
// final sent model owns validation even when the public alias is unrelated.
func validateGPT61TerraCompatRequest(body []byte, model string) error {
	if !openai.IsGPT61TerraModelSpelling(model) {
		return nil
	}
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		if err := openai.ValidateGPT61TerraReasoningEffort(model, gjson.GetBytes(body, path).String()); err != nil {
			return err
		}
	}
	for _, candidate := range []string{model, gjson.GetBytes(body, "model").String()} {
		canonical := canonicalizeOpenAIModelAliasSpelling(candidate)
		if strings.HasSuffix(canonical, "-minimal") {
			return openai.ValidateGPT61TerraReasoningEffort(model, "minimal")
		}
	}
	return nil
}

func rejectTerraChatOnlyTools(body []byte, model string) error {
	if openai.IsGPT61TerraModelSpelling(model) && (len(gjson.GetBytes(body, "tools").Array()) > 0 || len(gjson.GetBytes(body, "functions").Array()) > 0) {
		return fmt.Errorf("gpt-6.1-terra requires Responses for tool calls; this account only supports Chat Completions")
	}
	return nil
}
