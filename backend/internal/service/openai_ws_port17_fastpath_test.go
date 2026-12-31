//go:build unit

package service

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func port17WSReferencePrefix(items, prefix []json.RawMessage) bool {
	if len(items) < len(prefix) {
		return false
	}
	for i := range prefix {
		if !bytes.Equal(normalizeOpenAIWSJSONForCompareOrRaw(items[i]), normalizeOpenAIWSJSONForCompareOrRaw(prefix[i])) {
			return false
		}
	}
	return true
}

func TestPort17WSReplayPrefixEquivalence(t *testing.T) {
	values := []string{``, ` `, `{"a":1,"b":2}`, ` { "b": 2.0, "a": 1e0 } `, `[1]`, `[1.0]`, `"a"`, `"\u0061"`, `null`, `1`, `1.0`, `-0`, `0`, `true`, `[`, ` {`, ` invalid `, `"<"`, `"\u003c"`}
	for _, a := range values {
		for _, b := range values {
			prefix, items := []json.RawMessage{json.RawMessage(a)}, []json.RawMessage{json.RawMessage(b)}
			require.Equal(t, port17WSReferencePrefix(items, prefix), openAIWSRawItemsHasPrefix(items, prefix), "left=%q right=%q", a, b)
		}
	}
	require.False(t, openAIWSRawItemsHasPrefix(nil, []json.RawMessage{json.RawMessage(`null`)}))
	require.True(t, openAIWSRawItemsHasPrefix([]json.RawMessage{json.RawMessage(`null`)}, nil))
	ok, err := openAIWSInputIsPrefixExtended([]byte(`{"input":[{"b":2,"a":1.0}]}`), []byte(`{"input":[{"a":1,"b":2},"next"]}`))
	require.NoError(t, err)
	require.True(t, ok)
}

func port17WSReferenceBridgeTools(body []byte, inherited openAIWSHTTPBridgeToolState) ([]byte, openAIWSHTTPBridgeToolState, error) {
	present := gjson.GetBytes(body, "tools").Exists()
	out, mapping, err := adaptResponsesClientToolsForFunctionUpstreamWithMapping(body, "OpenAI WS HTTP bridge", inherited.ClientMapping)
	if err != nil {
		return nil, openAIWSHTTPBridgeToolState{}, err
	}
	lowered := inherited.LoweredTools
	if present {
		lowered = json.RawMessage(gjson.GetBytes(out, "tools").Raw)
	} else if len(lowered) > 0 {
		out, err = sjson.SetRawBytes(out, "tools", lowered)
	}
	return out, openAIWSHTTPBridgeToolState{ClientMapping: mapping, LoweredTools: lowered}, err
}

func TestPort17WSBridgeToolsEquivalence(t *testing.T) {
	for _, fixture := range []struct {
		name      string
		body      string
		inherited openAIWSHTTPBridgeToolState
	}{
		{name: "absent", body: `{"input":"hello","service_tier":"fast"}`},
		{name: "inherit function", body: `{"input":"hello","service_tier":"priority"}`, inherited: openAIWSHTTPBridgeToolState{LoweredTools: json.RawMessage(`[{"type":"function","name":"shell"}]`)}},
		{name: "explicit null", body: `{"input":"hello","tools":null}`, inherited: openAIWSHTTPBridgeToolState{LoweredTools: json.RawMessage(`[1]`)}},
		{name: "explicit empty", body: `{"input":"hello","tools":[]}`, inherited: openAIWSHTTPBridgeToolState{LoweredTools: json.RawMessage(`[1]`)}},
		{name: "explicit custom", body: `{"input":"hello","tools":[{"type":"custom","name":"shell"}]}`},
		{name: "inherited custom history", body: `{"input":[{"type":"custom_tool_call","name":"shell","call_id":"call_a","input":"pwd"}]}`, inherited: openAIWSHTTPBridgeToolState{
			ClientMapping: apicompat.ResponsesClientToolMapping{CustomTools: map[string]bool{"shell": true}},
			LoweredTools:  json.RawMessage(`[{"type":"function","name":"shell"}]`),
		}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			body, err := prepareOpenAIWSHTTPBridgeBody([]byte(fixture.body))
			require.NoError(t, err)
			want, wantState, err := port17WSReferenceBridgeTools(body, fixture.inherited)
			require.NoError(t, err)
			got, gotState, err := applyOpenAIWSHTTPBridgeTools(body, fixture.inherited)
			require.NoError(t, err)
			require.Equal(t, want, got)
			require.Equal(t, wantState, gotState)
		})
	}
}

func BenchmarkPort17WSLargeRequest(b *testing.B) {
	large := strings.Repeat("x", 16<<20)
	object := json.RawMessage(`{"content":"` + large + `"}`)
	items := []json.RawMessage{object}
	repeated := []json.RawMessage{append(json.RawMessage(nil), object...)}
	differentKind := []json.RawMessage{json.RawMessage(`"new turn"`)}
	for _, scenario := range []struct {
		name   string
		prefix []json.RawMessage
		want   bool
	}{{"identical_replay", repeated, true}, {"different_kind", differentKind, false}} {
		for _, algorithm := range []struct {
			name  string
			check func([]json.RawMessage, []json.RawMessage) bool
		}{{"reference", port17WSReferencePrefix}, {"fast", openAIWSRawItemsHasPrefix}} {
			b.Run(scenario.name+"/"+algorithm.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if algorithm.check(items, scenario.prefix) != scenario.want {
						b.Fatal("unexpected prefix result")
					}
				}
			})
		}
	}
	body := []byte(`{"input":"` + large + `","stream":true}`)
	for _, algorithm := range []struct {
		name  string
		tools func([]byte, openAIWSHTTPBridgeToolState) ([]byte, openAIWSHTTPBridgeToolState, error)
	}{{"reference", port17WSReferenceBridgeTools}, {"fast", applyOpenAIWSHTTPBridgeTools}} {
		b.Run("no_bridge_tools/"+algorithm.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				out, _, err := algorithm.tools(body, openAIWSHTTPBridgeToolState{})
				if err != nil || len(out) != len(body) {
					b.Fatal("unexpected tool adaptation", err)
				}
			}
		})
	}
}
