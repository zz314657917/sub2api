package apicompat

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSevenResponsesReasoningFallback(t *testing.T) {
	for _, tc := range []struct{ name, summary, content, want string }{
		{"missing", "null", `[{"type":"reasoning_text","text":"raw "},{"type":"reasoning_text","text":"thought"}]`, "raw thought"},
		{"empty", "[]", `[{"type":"reasoning_text","text":"fallback"}]`, "fallback"},
		{"empty_text", `[{"type":"summary_text","text":""}]`, `[{"type":"reasoning_text","text":"fallback"}]`, "fallback"},
		{"summary", `[{"type":"summary_text","text":"short "},{"type":"summary_text","text":"summary"}]`, `[{"type":"reasoning_text","text":"ignored"}]`, "short summary"},
		{"whitespace", `[{"type":"summary_text","text":" "}]`, `[{"type":"reasoning_text","text":"ignored"}]`, " "},
		{"nonreasoning", "[]", `[{"type":"output_text","text":"ignored"}]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var resp ResponsesResponse
			require.NoError(t, json.Unmarshal([]byte(`{"status":"completed","output":[{"type":"reasoning","summary":`+tc.summary+`,"content":`+tc.content+`,"encrypted_content":"opaque"},{"type":"message","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":20,"output_tokens":15,"total_tokens":35,"output_tokens_details":{"reasoning_tokens":10}}}`), &resp))
			chat := ResponsesToChatCompletions(&resp, "model")
			require.Equal(t, tc.want, chat.Choices[0].Message.ReasoningContent)
			require.Equal(t, 15, chat.Usage.CompletionTokens)
			require.Equal(t, 10, chat.Usage.CompletionTokensDetails.ReasoningTokens)
			anthropic := ResponsesToAnthropic(&resp, "model")
			if tc.want != "" {
				require.Len(t, anthropic.Content, 2)
				require.Equal(t, tc.want, anthropic.Content[0].Thinking)
			} else {
				require.Len(t, anthropic.Content, 1)
			}
			require.Equal(t, 15, anthropic.Usage.OutputTokens)
		})
	}
}

func TestSevenResponsesReasoningPerItem(t *testing.T) {
	resp := &ResponsesResponse{Status: "completed", Output: []ResponsesOutput{
		{Type: "reasoning", Summary: []ResponsesSummary{{Type: "summary_text", Text: "one "}}, Content: []ResponsesContentPart{{Type: "reasoning_text", Text: "ignored"}}},
		{Type: "reasoning", Content: []ResponsesContentPart{{Type: "reasoning_text", Text: "two"}}},
		{Type: "function_call", CallID: "call_x", Name: "lookup", Arguments: "{}"},
	}}
	chat := ResponsesToChatCompletions(resp, "model")
	require.Equal(t, "one two", chat.Choices[0].Message.ReasoningContent)
	require.Equal(t, "tool_calls", chat.Choices[0].FinishReason)
	require.Len(t, chat.Choices[0].Message.ToolCalls, 1)
	anthropic := ResponsesToAnthropic(resp, "model")
	require.Len(t, anthropic.Content, 3)
	require.Equal(t, "one ", anthropic.Content[0].Thinking)
	require.Equal(t, "two", anthropic.Content[1].Thinking)
	require.Equal(t, "tool_use", anthropic.Content[2].Type)
	require.Equal(t, "tool_use", anthropic.StopReason)
}
