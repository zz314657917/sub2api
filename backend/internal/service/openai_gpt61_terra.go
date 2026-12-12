package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Run after model mapping and before legacy conversion/normalization. The
// final sent model owns validation even when the public alias is unrelated.
func validateGPT63CompatRequest(body []byte, model string) error {
	if openai.GPT63ModelID(model) == "" {
		return nil
	}
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		if err := openai.ValidateGPT63ReasoningEffort(model, gjson.GetBytes(body, path).String()); err != nil {
			return err
		}
	}
	for _, candidate := range []string{model, gjson.GetBytes(body, "model").String()} {
		if _, effort := splitGPT63Model(candidate); effort != "" {
			if err := openai.ValidateGPT63ReasoningEffort(model, effort); err != nil {
				return err
			}
		}
	}
	return nil
}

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
	if openai.RequiresResponsesForToolCalls(model) && (len(gjson.GetBytes(body, "tools").Array()) > 0 || len(gjson.GetBytes(body, "functions").Array()) > 0) {
		return fmt.Errorf("%s requires Responses for tool calls; this account only supports Chat Completions", normalizeKnownOpenAICodexModel(model))
	}
	return nil
}

func normalizeGPT63ResponsesRequest(body []byte, model string) ([]byte, error) {
	if err := validateGPT63CompatRequest(body, model); err != nil {
		return body, err
	}
	out, _, err := normalizeGPT6ResponsesSampling(body, model)
	return out, err
}

func normalizeGPT6ResponsesSampling(body []byte, model string) ([]byte, bool, error) {
	if !isOpenAIGPT63AstraModel(model) {
		return body, false, nil
	}
	out := body
	changed := false
	for _, key := range []string{"temperature", "top_p", "top_logprobs", "logprobs"} {
		if gjson.GetBytes(out, key).Exists() {
			var err error
			out, err = sjson.DeleteBytes(out, key)
			if err != nil {
				return body, false, err
			}
			changed = true
		}
	}
	if include := gjson.GetBytes(out, "include"); include.IsArray() {
		items := include.Array()
		for i := len(items) - 1; i >= 0; i-- {
			if items[i].String() != "message.output_text.logprobs" {
				continue
			}
			var err error
			out, err = sjson.DeleteBytes(out, fmt.Sprintf("include.%d", i))
			if err != nil {
				return body, false, err
			}
			changed = true
		}
	}
	return out, changed, nil
}
