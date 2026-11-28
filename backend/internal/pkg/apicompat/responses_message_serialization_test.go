package apicompat

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSevenResponsesMessageWireConsistency(t *testing.T) {
	for _, tc := range []struct {
		name  string
		parts []ResponsesContentPart
		want  string
	}{
		{"empty", nil, `[]`},
		{"text", []ResponsesContentPart{{Type: "output_text", Text: ""}}, `[{"type":"output_text","text":"","annotations":[],"logprobs":[]}]`},
		{"refusal", []ResponsesContentPart{{Type: "refusal", Refusal: "no"}}, `[{"type":"refusal","refusal":"no"}]`},
		{"empty refusal", []ResponsesContentPart{{Type: "refusal", Refusal: ""}}, `[{"type":"refusal","refusal":""}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := ResponsesOutput{Type: "message", ID: "msg", Role: "assistant", Content: tc.parts}
			raw, err := json.Marshal(item)
			require.NoError(t, err)
			var direct map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(raw, &direct))
			require.JSONEq(t, tc.want, string(direct["content"]))
			for _, event := range []string{"response.output_item.added", "response.output_item.done", "response.completed"} {
				evt := ResponsesStreamEvent{Type: event, Item: &item, Response: &ResponsesResponse{Output: []ResponsesOutput{item}}}
				raw, err = json.Marshal(evt)
				require.NoError(t, err)
				var wire map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(raw, &wire))
				if event == "response.completed" {
					var response struct {
						Output []map[string]json.RawMessage `json:"output"`
					}
					require.NoError(t, json.Unmarshal(wire["response"], &response))
					require.JSONEq(t, tc.want, string(response.Output[0]["content"]))
				} else {
					var nested map[string]json.RawMessage
					require.NoError(t, json.Unmarshal(wire["item"], &nested))
					require.JSONEq(t, tc.want, string(nested["content"]))
				}
			}
			for _, part := range tc.parts {
				for _, event := range []string{"response.content_part.added", "response.content_part.done"} {
					raw, err = json.Marshal(ResponsesStreamEvent{Type: event, Part: &part})
					require.NoError(t, err)
					var wire map[string]json.RawMessage
					require.NoError(t, json.Unmarshal(raw, &wire))
					require.JSONEq(t, tc.want, "["+string(wire["part"])+"]")
				}
			}
		})
	}
}
