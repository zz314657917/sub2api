package apicompat

import "testing"

func TestFeature20261108TerraConversions(t *testing.T) {
	for _, effort := range []string{"none", "low", "medium", "high", "xhigh", "max"} {
		chat, err := ChatCompletionsToResponses(&ChatCompletionsRequest{Model: "gpt-6.1-terra", ReasoningEffort: effort})
		if err != nil || chat.Reasoning == nil || chat.Reasoning.Effort != effort {
			t.Fatalf("chat %s: %#v %v", effort, chat, err)
		}
		messages, err := AnthropicToResponses(&AnthropicRequest{Model: "gpt-6.1-terra", OutputConfig: &AnthropicOutputConfig{Effort: effort}})
		if err != nil || messages.Reasoning == nil || messages.Reasoning.Effort != effort {
			t.Fatalf("messages %s: %#v %v", effort, messages, err)
		}
	}
	for _, effort := range []string{"minimal", "ultra", "invalid"} {
		if _, err := ChatCompletionsToResponses(&ChatCompletionsRequest{Model: "gpt-6.1-terra", ReasoningEffort: effort}); err == nil {
			t.Fatal(effort)
		}
		if _, err := AnthropicToResponses(&AnthropicRequest{Model: "gpt-6.1-terra", OutputConfig: &AnthropicOutputConfig{Effort: effort}}); err == nil {
			t.Fatal(effort)
		}
	}
}
