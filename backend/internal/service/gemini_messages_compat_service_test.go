package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type geminiCompatHTTPUpstreamStub struct {
	response *http.Response
	err      error
	calls    int
	lastReq  *http.Request
}

func TestConvertClaudeMessagesToGeminiGenerateContent_ToolResultImagesOrdered(t *testing.T) {
	image := func(source map[string]any) map[string]any {
		return map[string]any{"type": "image", "source": source}
	}
	text := func(s string) map[string]any { return map[string]any{"type": "text", "text": s} }
	png := image(map[string]any{"type": "base64", "media_type": "image/png", "data": "aGVsbG8="})
	url := image(map[string]any{"type": "url", "url": "https://example.test/image.jpg", "media_type": "image/jpeg"})
	inline := map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": "aGVsbG8="}}
	file := map[string]any{"fileData": map[string]any{"mimeType": "image/jpeg", "fileUri": "https://example.test/image.jpg"}}
	for _, tc := range []struct {
		name    string
		content any
		leading string
		tail    []any
	}{
		{"text_image_text_url_text", []any{text("before"), png, text("between"), url, text("after")}, "before",
			[]any{inline, map[string]any{"text": "between"}, file, map[string]any{"text": "after"}}},
		{"image_text_image", []any{png, text("middle"), url}, "[image attached below]",
			[]any{inline, map[string]any{"text": "middle"}, file}},
		{"url_only", []any{url}, "[image attached below]", []any{file}},
		{"base64_only", []any{png}, "[image attached below]", []any{inline}},
		{"url_without_mime", []any{image(map[string]any{"type": "url", "url": "https://example.test/image"})},
			"[image attached below]", []any{map[string]any{"fileData": map[string]any{"fileUri": "https://example.test/image"}}}},
		{"text_only", []any{text("one"), text("two")}, "onetwo", nil},
		{"string_legacy", "plain text", "plain text", nil},
		{"object_legacy", map[string]any{"ok": true}, `{"ok":true}`, nil},
		{"empty_legacy", []any{}, "", nil},
		{"invalid_images", []any{nil, image(nil), image(map[string]any{"type": "base64", "data": "x"}),
			image(map[string]any{"type": "base64", "media_type": "image/png"}),
			image(map[string]any{"type": "url", "url": ""}),
			image(map[string]any{"type": "unknown"}), text("kept")}, "kept", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := map[string]any{"messages": []any{
				map[string]any{"role": "assistant", "content": []any{
					map[string]any{"type": "tool_use", "id": "first", "name": "inspect", "input": map[string]any{}},
					map[string]any{"type": "tool_use", "id": "second", "name": "lookup", "input": map[string]any{}},
				}},
				map[string]any{"role": "user", "content": []any{
					text("outside-before"),
					map[string]any{"type": "tool_result", "tool_use_id": "first", "is_error": true, "content": tc.content},
					map[string]any{"type": "tool_result", "tool_use_id": "second", "is_error": false, "content": []any{url, text("second-tail")}},
					map[string]any{"type": "tool_result", "tool_use_id": "unknown", "content": "fallback"},
					text("outside-after"),
				}},
			}}
			body, err := json.Marshal(input)
			require.NoError(t, err)
			converted, err := convertClaudeMessagesToGeminiGenerateContent(body)
			require.NoError(t, err)
			var output map[string]any
			require.NoError(t, json.Unmarshal(converted, &output))
			contents := output["contents"].([]any)
			require.Len(t, contents, 2)
			require.Equal(t, "model", contents[0].(map[string]any)["role"])
			require.Equal(t, "user", contents[1].(map[string]any)["role"])
			response := func(name, content string, isError any) map[string]any {
				r := map[string]any{"content": content}
				if isError != nil {
					r["is_error"] = isError
				}
				return map[string]any{"functionResponse": map[string]any{"name": name, "response": r}}
			}
			want := []any{map[string]any{"text": "outside-before"}, response("inspect", tc.leading, true)}
			want = append(want, tc.tail...)
			want = append(want, response("lookup", "[image attached below]", false), file,
				map[string]any{"text": "second-tail"}, response("tool", "fallback", nil), map[string]any{"text": "outside-after"})
			require.Equal(t, want, contents[1].(map[string]any)["parts"], "exact ordered parts, no loss or duplication")
			calls := contents[0].(map[string]any)["parts"].([]any)
			require.Equal(t, "inspect", calls[0].(map[string]any)["functionCall"].(map[string]any)["name"])
			require.Equal(t, "lookup", calls[1].(map[string]any)["functionCall"].(map[string]any)["name"])
			require.NotContains(t, calls[0].(map[string]any)["functionCall"], "id", "preserve existing upstream ID compatibility")
		})
	}
}

func TestConvertClaudeMessagesToGeminiGenerateContent_ToolResultPDF(t *testing.T) {
	const pdf = `{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"JVBERi0xLjQK"}}`
	const png = `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgo="}}`
	const pdfPart = `{"inlineData":{"mimeType":"application/pdf","data":"JVBERi0xLjQK"}}`
	const pngPart = `{"inlineData":{"mimeType":"image/png","data":"iVBORw0KGgo="}}`
	for _, model := range []string{"gemini-2.5-flash", "gemini-3.1-pro"} {
		t.Run(model, func(t *testing.T) {
			convert := func(t *testing.T, calls, results, later string) []json.RawMessage {
				t.Helper()
				body := []byte(`{"messages":[{"role":"assistant","content":[` + calls + `]},{"role":"user","content":[` + results + `]}` + later + `]}`)
				converted, err := convertClaudeMessagesToGeminiGenerateContent(body, model)
				require.NoError(t, err)
				var output struct{ Contents []json.RawMessage }
				require.NoError(t, json.Unmarshal(converted, &output))
				return output.Contents
			}
			const read = `{"type":"tool_use","id":"pdf-id","name":"Read","input":{}}`
			const lookup = `{"type":"tool_use","id":"lookup-id","name":"Lookup","input":{}}`
			t.Run("pure_pdf_final_turn", func(t *testing.T) {
				turns := convert(t, read, `{"type":"tool_result","tool_use_id":"pdf-id","content":[`+pdf+`]}`, "")
				require.Len(t, turns, 3)
				require.JSONEq(t, `{"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"content":"[document attached below]"}}}]}`, string(turns[1]))
				require.JSONEq(t, `{"role":"user","parts":[`+pdfPart+`]}`, string(turns[2]))
			})
			t.Run("mixed_historical_turn", func(t *testing.T) {
				turns := convert(t, read, `{"type":"tool_result","tool_use_id":"pdf-id","is_error":false,"content":[{"type":"text","text":"before"},`+png+`,`+pdf+`,{"type":"text","text":"after"}]}`, `,{"role":"assistant","content":"Done"},{"role":"user","content":"Thanks"}`)
				require.Len(t, turns, 4)
				if model == "gemini-2.5-flash" {
					require.JSONEq(t, `{"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"content":"before","is_error":false}}},`+pngPart+`,`+pdfPart+`,{"text":"after"}]}`, string(turns[1]))
				} else {
					require.JSONEq(t, `{"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"content":"beforeafter","is_error":false},"parts":[`+pngPart+`]}},`+pdfPart+`]}`, string(turns[1]))
				}
			})
			t.Run("parallel_final_turn_with_user_text", func(t *testing.T) {
				// Reverse result order to exercise the ID-to-name lookup and preserve input order.
				turns := convert(t, lookup+`,`+read, `{"type":"tool_result","tool_use_id":"pdf-id","content":[`+pdf+`]},{"type":"tool_result","tool_use_id":"lookup-id","content":"found"},{"type":"text","text":"continue"}`, "")
				require.Len(t, turns, 3)
				require.JSONEq(t, `{"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"content":"[document attached below]"}}},{"functionResponse":{"name":"Lookup","response":{"content":"found"}}}]}`, string(turns[1]))
				require.JSONEq(t, `{"role":"user","parts":[`+pdfPart+`,{"text":"continue"}]}`, string(turns[2]))
			})
			t.Run("parallel_pdf_explanations_stay_with_their_tool", func(t *testing.T) {
				const otherPDF = `{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"JVBERi0xLjUK"}}`
				const otherPDFPart = `{"inlineData":{"mimeType":"application/pdf","data":"JVBERi0xLjUK"}}`
				results := `{"type":"tool_result","tool_use_id":"pdf-id","content":[` + pdf + `,{"type":"text","text":"first PDF note"},` + png + `]},` +
					`{"type":"tool_result","tool_use_id":"lookup-id","is_error":true,"content":[{"type":"text","text":"found: "},` + otherPDF + `,{"type":"text","text":"second PDF note"},{"type":"text","text":"; done"}]},` +
					`{"type":"text","text":"continue"}`
				readResponse := `{"functionResponse":{"name":"Read","response":{"content":"first PDF note"}}}`
				tail := pdfPart + `,` + pngPart + `,` + otherPDFPart + `,{"text":"continue"}`
				if model != "gemini-2.5-flash" {
					readResponse = `{"functionResponse":{"name":"Read","response":{"content":"first PDF note"},"parts":[` + pngPart + `]}}`
					tail = pdfPart + `,` + otherPDFPart + `,{"text":"continue"}`
				}
				responses := readResponse + `,{"functionResponse":{"name":"Lookup","response":{"content":"found: second PDF note; done","is_error":true}}}`

				// Responses stay in source order even when the calls were in a different order.
				turns := convert(t, lookup+`,`+read, results, "")
				require.Len(t, turns, 3)
				require.JSONEq(t, `{"role":"user","parts":[`+responses+`]}`, string(turns[1]))
				require.JSONEq(t, `{"role":"user","parts":[`+tail+`]}`, string(turns[2]))

				turns = convert(t, lookup+`,`+read, results, `,{"role":"assistant","content":"Done"}`)
				require.Len(t, turns, 3)
				require.JSONEq(t, `{"role":"user","parts":[`+responses+`,`+tail+`]}`, string(turns[1]))

				// Two calls to the same tool still have distinct results and explanations.
				sameName := strings.Replace(lookup, `"name":"Lookup"`, `"name":"Read"`, 1)
				turns = convert(t, sameName+`,`+read, results, "")
				require.Len(t, turns, 3)
				want := strings.Replace(responses, `"name":"Lookup"`, `"name":"Read"`, 1)
				require.JSONEq(t, `{"role":"user","parts":[`+want+`]}`, string(turns[1]))
				require.JSONEq(t, `{"role":"user","parts":[`+tail+`]}`, string(turns[2]))
			})
			t.Run("parallel_non_pdf_tail_keeps_existing_shape", func(t *testing.T) {
				results := `{"type":"tool_result","tool_use_id":"pdf-id","content":[` + pdf + `,{"type":"text","text":"PDF note"}]},` +
					`{"type":"tool_result","tool_use_id":"lookup-id","content":[` + png + `,{"type":"text","text":"image note"}]}`
				turns := convert(t, read+`,`+lookup, results, "")
				require.Len(t, turns, 3)
				lookupResponse := `{"functionResponse":{"name":"Lookup","response":{"content":"[image attached below]"}}}`
				tail := pdfPart + `,` + pngPart + `,{"text":"image note"}`
				if model != "gemini-2.5-flash" {
					lookupResponse = `{"functionResponse":{"name":"Lookup","response":{"content":"image note"},"parts":[` + pngPart + `]}}`
					tail = pdfPart
				}
				require.JSONEq(t, `{"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"content":"PDF note"}}},`+lookupResponse+`]}`, string(turns[1]))
				require.JSONEq(t, `{"role":"user","parts":[`+tail+`]}`, string(turns[2]))
			})
			t.Run("unsupported_documents_keep_existing_behavior", func(t *testing.T) {
				turns := convert(t, read, `{"type":"tool_result","tool_use_id":"pdf-id","content":[
					{"type":"document","source":{"type":"url","media_type":"application/pdf","url":"https://example.test/a.pdf"}},
					{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":""}},
					{"type":"document","source":{"type":"base64","media_type":"application/zip","data":"YWJj"}},
					{"type":"document","source":{"type":"text","media_type":"text/plain","data":"not forwarded"}},
					{"type":"text","text":"kept"}]}`, "")
				require.Len(t, turns, 2)
				require.JSONEq(t, `{"role":"user","parts":[{"functionResponse":{"name":"Read","response":{"content":"kept"}}}]}`, string(turns[1]))
			})
		})
	}
}

func TestGenerateAnthropicMsgIDUsesOfficialShape(t *testing.T) {
	for range 10 {
		require.Regexp(t, `^msg_01[0-9A-Za-z]{22}$`, generateAnthropicMsgID())
	}
}

func (s *geminiCompatHTTPUpstreamStub) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	s.calls++
	s.lastReq = req
	if s.err != nil {
		return nil, s.err
	}
	if s.response == nil {
		return nil, fmt.Errorf("missing stub response")
	}
	resp := *s.response
	return &resp, nil
}

func (s *geminiCompatHTTPUpstreamStub) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return s.Do(req, proxyURL, accountID, accountConcurrency)
}

func TestGeminiForwardAsChatCompletions_OAuthRoutesToGeminiAndReturnsChatFormat(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstreamBody := `data: {"response":{"candidates":[{"content":{"parts":[{"text":"hello from gemini"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":3}}}` + "\n\n" +
		"data: [DONE]\n\n"
	httpStub := &geminiCompatHTTPUpstreamStub{
		response: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(upstreamBody)),
		},
	}
	svc := &GeminiMessagesCompatService{
		tokenProvider: &GeminiTokenProvider{},
		httpUpstream:  httpStub,
		cfg:           &config.Config{},
	}
	account := &Account{
		ID:       101,
		Platform: PlatformGemini,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token": "ya29.test-token",
			"project_id":   "project-1",
		},
		Concurrency: 1,
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gemini-2.5-flash","messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "gemini-2.5-flash", result.Model)
	require.Equal(t, 7, result.Usage.InputTokens)
	require.Equal(t, 3, result.Usage.OutputTokens)

	require.NotNil(t, httpStub.lastReq)
	require.Contains(t, httpStub.lastReq.URL.String(), "/v1internal:streamGenerateContent?alt=sse")
	require.Equal(t, "Bearer ya29.test-token", httpStub.lastReq.Header.Get("Authorization"))
	require.Empty(t, httpStub.lastReq.Header.Get("x-api-key"))
	require.Empty(t, httpStub.lastReq.Header.Get("anthropic-version"))

	var sent map[string]any
	sentBody, err := io.ReadAll(httpStub.lastReq.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(sentBody, &sent))
	require.Equal(t, "gemini-2.5-flash", sent["model"])
	require.Equal(t, "project-1", sent["project"])
	require.Contains(t, fmt.Sprint(sent["request"]), "hi")

	var got map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Equal(t, "chat.completion", got["object"])
	require.Equal(t, "gemini-2.5-flash", got["model"])
	choices, ok := got["choices"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, choices)
	choice, ok := choices[0].(map[string]any)
	require.True(t, ok)
	message, ok := choice["message"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "assistant", message["role"])
	require.Equal(t, "hello from gemini", message["content"])
	usage, ok := got["usage"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(7), usage["prompt_tokens"])
	require.Equal(t, float64(3), usage["completion_tokens"])
	require.Equal(t, float64(10), usage["total_tokens"])
}

func TestGeminiForwardAsChatCompletions_StreamsOpenAIChunksFromGeminiSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstreamBody := `data: {"candidates":[{"content":{"parts":[{"text":"hel"}]}}],"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":1}}` + "\n\n" +
		`data: {"candidates":[{"content":{"parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":2}}` + "\n\n" +
		"data: [DONE]\n\n"
	httpStub := &geminiCompatHTTPUpstreamStub{
		response: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(upstreamBody)),
		},
	}
	svc := &GeminiMessagesCompatService{
		httpUpstream: httpStub,
		cfg:          &config.Config{},
	}
	account := &Account{
		ID:       102,
		Platform: PlatformGemini,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "gemini-api-key",
		},
		Concurrency: 1,
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gemini-2.5-flash","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"hi"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, result.Stream)
	require.Equal(t, 2, result.Usage.InputTokens)
	require.Equal(t, 2, result.Usage.OutputTokens)

	require.NotNil(t, httpStub.lastReq)
	require.Contains(t, httpStub.lastReq.URL.String(), "/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse")
	require.Equal(t, "gemini-api-key", httpStub.lastReq.Header.Get("x-goog-api-key"))

	out := rec.Body.String()
	require.Contains(t, out, `"object":"chat.completion.chunk"`)
	require.Contains(t, out, `"role":"assistant"`)
	require.Contains(t, out, `"content":"hel"`)
	require.Contains(t, out, `"content":"lo"`)
	require.Contains(t, out, `"usage":{"prompt_tokens":2,"completion_tokens":2,"total_tokens":4}`)
	require.Contains(t, out, "data: [DONE]")
}

// TestConvertClaudeToolsToGeminiTools_CustomType 测试custom类型工具转换
func TestConvertClaudeToolsToGeminiTools_CustomType(t *testing.T) {
	tests := []struct {
		name        string
		tools       any
		expectedLen int
		description string
	}{
		{
			name: "Standard tools",
			tools: []any{
				map[string]any{
					"name":         "get_weather",
					"description":  "Get weather info",
					"input_schema": map[string]any{"type": "object"},
				},
			},
			expectedLen: 1,
			description: "标准工具格式应该正常转换",
		},
		{
			name: "Custom type tool (MCP format)",
			tools: []any{
				map[string]any{
					"type": "custom",
					"name": "mcp_tool",
					"custom": map[string]any{
						"description":  "MCP tool description",
						"input_schema": map[string]any{"type": "object"},
					},
				},
			},
			expectedLen: 1,
			description: "Custom类型工具应该从custom字段读取",
		},
		{
			name: "Mixed standard and custom tools",
			tools: []any{
				map[string]any{
					"name":         "standard_tool",
					"description":  "Standard",
					"input_schema": map[string]any{"type": "object"},
				},
				map[string]any{
					"type": "custom",
					"name": "custom_tool",
					"custom": map[string]any{
						"description":  "Custom",
						"input_schema": map[string]any{"type": "object"},
					},
				},
			},
			expectedLen: 1,
			description: "混合工具应该都能正确转换",
		},
		{
			name: "Custom tool without custom field",
			tools: []any{
				map[string]any{
					"type": "custom",
					"name": "invalid_custom",
					// 缺少 custom 字段
				},
			},
			expectedLen: 0, // 应该被跳过
			description: "缺少custom字段的custom工具应该被跳过",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertClaudeToolsToGeminiTools(tt.tools)

			if tt.expectedLen == 0 {
				if result != nil {
					t.Errorf("%s: expected nil result, got %v", tt.description, result)
				}
				return
			}

			if result == nil {
				t.Fatalf("%s: expected non-nil result", tt.description)
			}

			if len(result) != 1 {
				t.Errorf("%s: expected 1 tool declaration, got %d", tt.description, len(result))
				return
			}

			toolDecl, ok := result[0].(map[string]any)
			if !ok {
				t.Fatalf("%s: result[0] is not map[string]any", tt.description)
			}

			funcDecls, ok := toolDecl["functionDeclarations"].([]any)
			if !ok {
				t.Fatalf("%s: functionDeclarations is not []any", tt.description)
			}

			toolsArr, _ := tt.tools.([]any)
			expectedFuncCount := 0
			for _, tool := range toolsArr {
				toolMap, _ := tool.(map[string]any)
				if toolMap["name"] != "" {
					// 检查是否为有效的custom工具
					if toolMap["type"] == "custom" {
						if toolMap["custom"] != nil {
							expectedFuncCount++
						}
					} else {
						expectedFuncCount++
					}
				}
			}

			if len(funcDecls) != expectedFuncCount {
				t.Errorf("%s: expected %d function declarations, got %d",
					tt.description, expectedFuncCount, len(funcDecls))
			}
		})
	}
}

func TestCleanToolSchema_NormalizesGeminiUnsupportedSchemaFields(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"$defs": map[string]any{
			"unused": map[string]any{"type": "string"},
		},
		"definitions": map[string]any{
			"legacy": map[string]any{"type": "number"},
		},
		"properties": map[string]any{
			"path": map[string]any{
				"type": []any{"string", "null"},
			},
			"count": map[string]any{
				"type": []any{"null", "integer"},
			},
			"empty": map[string]any{
				"type": []any{"null"},
			},
		},
	}

	cleaned, ok := cleanToolSchema(schema).(map[string]any)
	require.True(t, ok)
	require.Equal(t, "OBJECT", cleaned["type"])
	require.NotContains(t, cleaned, "$defs")
	require.NotContains(t, cleaned, "definitions")

	properties, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)

	pathSchema, ok := properties["path"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "STRING", pathSchema["type"])

	countSchema, ok := properties["count"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "INTEGER", countSchema["type"])

	emptySchema, ok := properties["empty"].(map[string]any)
	require.True(t, ok)
	require.NotContains(t, emptySchema, "type")
}

func TestCleanToolSchema_DropsAmbiguousExclusiveMinimumWithoutConversion(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"minimum": map[string]any{
				"minimum":          1,
				"exclusiveMinimum": true,
			},
		},
	}

	cleaned, ok := cleanToolSchema(schema).(map[string]any)
	require.True(t, ok)
	properties, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)
	minimum, ok := properties["minimum"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 1, minimum["minimum"])
	require.NotContains(t, minimum, "exclusiveMinimum")
}

func TestCleanToolSchema_RemovesNestedDeprecatedAndNormalizesMixedScalarEnum(t *testing.T) {
	schema := map[string]any{
		"anyOf": []any{
			map[string]any{
				"type":       "string",
				"deprecated": true,
			},
			map[string]any{
				"enum": []any{"enabled", false, float64(1), nil},
			},
		},
	}

	cleaned, ok := cleanToolSchema(schema).(map[string]any)
	require.True(t, ok)
	anyOf, ok := cleaned["anyOf"].([]any)
	require.True(t, ok)
	require.Len(t, anyOf, 2)

	deprecatedSchema, ok := anyOf[0].(map[string]any)
	require.True(t, ok)
	require.NotContains(t, deprecatedSchema, "deprecated")

	enumSchema, ok := anyOf[1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, []any{"enabled", "false", "1", "null"}, enumSchema["enum"])
}

func TestCleanToolSchema_DropsEnumWithNonScalarValue(t *testing.T) {
	schema := map[string]any{
		"enum": []any{"valid", map[string]any{"invalid": true}},
	}

	cleaned, ok := cleanToolSchema(schema).(map[string]any)
	require.True(t, ok)
	require.NotContains(t, cleaned, "enum")
}

func TestConvertClaudeToolsToGeminiTools_PreservesWebSearchAlongsideFunctions(t *testing.T) {
	tools := []any{
		map[string]any{
			"name":         "get_weather",
			"description":  "Get weather info",
			"input_schema": map[string]any{"type": "object"},
		},
		map[string]any{
			"type": "web_search_20250305",
			"name": "web_search",
		},
	}

	result := convertClaudeToolsToGeminiTools(tools)
	require.Len(t, result, 2)

	functionDecl, ok := result[0].(map[string]any)
	require.True(t, ok)
	funcDecls, ok := functionDecl["functionDeclarations"].([]any)
	require.True(t, ok)
	require.Len(t, funcDecls, 1)

	searchDecl, ok := result[1].(map[string]any)
	require.True(t, ok)
	googleSearch, ok := searchDecl["googleSearch"].(map[string]any)
	require.True(t, ok)
	require.Empty(t, googleSearch)
}

func TestGeminiHandleNativeNonStreamingResponse_DebugDisabledDoesNotEmitHeaderLogs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logSink, restore := captureStructuredLog(t)
	defer restore()

	svc := &GeminiMessagesCompatService{
		cfg: &config.Config{
			Gateway: config.GatewayConfig{
				GeminiDebugResponseHeaders: false,
			},
		},
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":      []string{"application/json"},
			"X-RateLimit-Limit": []string{"60"},
		},
		Body: io.NopCloser(strings.NewReader(`{"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":2}}`)),
	}

	usage, err := svc.handleNativeNonStreamingResponse(c, resp, false)
	require.NoError(t, err)
	require.NotNil(t, usage)
	require.False(t, logSink.ContainsMessage("[GeminiAPI]"), "debug 关闭时不应输出 Gemini 响应头日志")
}

func TestGeminiMessagesCompatServiceForward_PreservesRequestedModelAndMappedUpstreamModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	httpStub := &geminiCompatHTTPUpstreamStub{
		response: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"x-request-id": []string{"gemini-req-1"}},
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":"hello"}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5}}`)),
		},
	}
	svc := &GeminiMessagesCompatService{httpUpstream: httpStub, cfg: &config.Config{}}
	account := &Account{
		ID:   1,
		Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "test-key",
			"model_mapping": map[string]any{
				"claude-sonnet-4": "claude-sonnet-4-20250514",
			},
		},
	}
	body := []byte(`{"model":"claude-sonnet-4","max_tokens":16,"messages":[{"role":"user","content":"hello"}]}`)

	result, err := svc.Forward(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "claude-sonnet-4", result.Model)
	require.Equal(t, "claude-sonnet-4-20250514", result.UpstreamModel)
	require.Equal(t, 1, httpStub.calls)
	require.NotNil(t, httpStub.lastReq)
	require.Contains(t, httpStub.lastReq.URL.String(), "/models/claude-sonnet-4-20250514:")
}

func TestGeminiMessagesCompatServiceForward_NormalizesWebSearchToolForAIStudio(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	httpStub := &geminiCompatHTTPUpstreamStub{
		response: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"x-request-id": []string{"gemini-req-2"}},
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":"hello"}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5}}`)),
		},
	}
	svc := &GeminiMessagesCompatService{httpUpstream: httpStub, cfg: &config.Config{}}
	account := &Account{
		ID:   1,
		Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "test-key",
		},
	}
	body := []byte(`{"model":"claude-sonnet-4","max_tokens":16,"messages":[{"role":"user","content":"hello"}],"tools":[{"name":"get_weather","description":"Get weather info","input_schema":{"type":"object"}},{"type":"web_search_20250305","name":"web_search"}]}`)

	result, err := svc.Forward(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, httpStub.lastReq)

	postedBody, err := io.ReadAll(httpStub.lastReq.Body)
	require.NoError(t, err)

	var posted map[string]any
	require.NoError(t, json.Unmarshal(postedBody, &posted))
	tools, ok := posted["tools"].([]any)
	require.True(t, ok)
	require.Len(t, tools, 2)

	searchTool, ok := tools[1].(map[string]any)
	require.True(t, ok)
	_, hasSnake := searchTool["google_search"]
	_, hasCamel := searchTool["googleSearch"]
	require.True(t, hasSnake)
	require.False(t, hasCamel)
	_, hasFuncDecl := searchTool["functionDeclarations"]
	require.False(t, hasFuncDecl)
}

func TestGeminiForwardAsChatCompletions_FunctionNamedWebSearchStaysClientSide(t *testing.T) {
	gin.SetMode(gin.TestMode)

	httpStub := &geminiCompatHTTPUpstreamStub{
		response: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"candidates":[{"content":{"parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":1}}`,
			)),
		},
	}
	svc := &GeminiMessagesCompatService{
		httpUpstream: httpStub,
		cfg:          &config.Config{},
	}
	account := &Account{
		ID:       103,
		Platform: PlatformGemini,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "gemini-api-key",
		},
		Concurrency: 1,
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{
		"model":"gemini-3.6-flash-high",
		"messages":[{"role":"user","content":"search and read"}],
		"tools":[
			{"type":"function","function":{"name":"web_search","description":"Search through the Hermes client","parameters":{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}}},
			{"type":"function","function":{"name":"read_file","description":"Read a local file","parameters":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}}}
		]
	}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, httpStub.lastReq)

	postedBody, err := io.ReadAll(httpStub.lastReq.Body)
	require.NoError(t, err)

	var posted map[string]any
	require.NoError(t, json.Unmarshal(postedBody, &posted))
	tools, ok := posted["tools"].([]any)
	require.True(t, ok)
	require.Len(t, tools, 1, "Chat Completions function tools must not be promoted to Gemini built-ins by name")

	functionTool, ok := tools[0].(map[string]any)
	require.True(t, ok)
	functionDecls, ok := functionTool["functionDeclarations"].([]any)
	require.True(t, ok)
	require.Len(t, functionDecls, 2)
	require.Equal(t, "web_search", functionDecls[0].(map[string]any)["name"])
	require.Equal(t, "read_file", functionDecls[1].(map[string]any)["name"])
	require.NotContains(t, functionTool, "googleSearch")
	require.NotContains(t, functionTool, "google_search")
}

func TestConvertClaudeMessagesToGeminiGenerateContent_AddsThoughtSignatureForToolUse(t *testing.T) {
	claudeReq := map[string]any{
		"model":      "claude-haiku-4-5-20251001",
		"max_tokens": 10,
		"messages": []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "text", "text": "hi"},
				},
			},
			map[string]any{
				"role": "assistant",
				"content": []any{
					map[string]any{"type": "text", "text": "ok"},
					map[string]any{
						"type":  "tool_use",
						"id":    "toolu_123",
						"name":  "default_api:write_file",
						"input": map[string]any{"path": "a.txt", "content": "x"},
						// no signature on purpose
					},
				},
			},
		},
		"tools": []any{
			map[string]any{
				"name":        "default_api:write_file",
				"description": "write file",
				"input_schema": map[string]any{
					"type":       "object",
					"properties": map[string]any{"path": map[string]any{"type": "string"}},
				},
			},
		},
	}
	b, _ := json.Marshal(claudeReq)

	out, err := convertClaudeMessagesToGeminiGenerateContent(b)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "\"functionCall\"") {
		t.Fatalf("expected functionCall in output, got: %s", s)
	}
	if !strings.Contains(s, "\"thoughtSignature\":\""+geminiDummyThoughtSignature+"\"") {
		t.Fatalf("expected injected thoughtSignature %q, got: %s", geminiDummyThoughtSignature, s)
	}
}

func TestEnsureGeminiFunctionCallThoughtSignatures_InsertsWhenMissing(t *testing.T) {
	geminiReq := map[string]any{
		"contents": []any{
			map[string]any{
				"role": "user",
				"parts": []any{
					map[string]any{
						"functionCall": map[string]any{
							"name": "default_api:write_file",
							"args": map[string]any{"path": "a.txt"},
						},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(geminiReq)
	out := ensureGeminiFunctionCallThoughtSignatures(b)
	s := string(out)
	if !strings.Contains(s, "\"thoughtSignature\":\""+geminiDummyThoughtSignature+"\"") {
		t.Fatalf("expected injected thoughtSignature %q, got: %s", geminiDummyThoughtSignature, s)
	}
}

// TestUnwrapGeminiResponse 测试 unwrapGeminiResponse 的各种输入场景
// 关键区别：只有 response 为 JSON 对象/数组时才解包
func TestUnwrapGeminiResponse(t *testing.T) {
	// 构造 >50KB 的大型 JSON 对象
	largePadding := strings.Repeat("x", 50*1024)
	largeInput := []byte(fmt.Sprintf(`{"response":{"id":"big","pad":"%s"}}`, largePadding))
	largeExpected := fmt.Sprintf(`{"id":"big","pad":"%s"}`, largePadding)

	tests := []struct {
		name     string
		input    []byte
		expected string
		wantErr  bool
	}{
		{
			name:     "正常 response 包装（JSON 对象）",
			input:    []byte(`{"response":{"key":"val"}}`),
			expected: `{"key":"val"}`,
		},
		{
			name:     "无包装直接返回",
			input:    []byte(`{"key":"val"}`),
			expected: `{"key":"val"}`,
		},
		{
			name:     "空 JSON",
			input:    []byte(`{}`),
			expected: `{}`,
		},
		{
			name:     "null response 返回原始 body",
			input:    []byte(`{"response":null}`),
			expected: `{"response":null}`,
		},
		{
			name:     "非法 JSON 返回原始 body",
			input:    []byte(`not json`),
			expected: `not json`,
		},
		{
			name:     "response 为基础类型 string 返回原始 body",
			input:    []byte(`{"response":"hello"}`),
			expected: `{"response":"hello"}`,
		},
		{
			name:     "嵌套 response 只解一层",
			input:    []byte(`{"response":{"response":{"inner":true}}}`),
			expected: `{"response":{"inner":true}}`,
		},
		{
			name:     "大型 JSON >50KB",
			input:    largeInput,
			expected: largeExpected,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := unwrapGeminiResponse(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, strings.TrimSpace(string(got)))
		})
	}
}

// ---------------------------------------------------------------------------
// Task 8.1 — extractGeminiUsage 测试
// ---------------------------------------------------------------------------

func TestExtractGeminiUsage(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantNil   bool
		wantUsage *ClaudeUsage
	}{
		{
			name:    "完整 usageMetadata",
			input:   `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":50,"cachedContentTokenCount":20}}`,
			wantNil: false,
			wantUsage: &ClaudeUsage{
				InputTokens:          80,
				OutputTokens:         50,
				CacheReadInputTokens: 20,
			},
		},
		{
			name:    "包含 thoughtsTokenCount",
			input:   `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":20,"thoughtsTokenCount":50}}`,
			wantNil: false,
			wantUsage: &ClaudeUsage{
				InputTokens:          100,
				OutputTokens:         70,
				CacheReadInputTokens: 0,
			},
		},
		{
			name:    "包含 thoughtsTokenCount 与缓存",
			input:   `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":20,"cachedContentTokenCount":30,"thoughtsTokenCount":50}}`,
			wantNil: false,
			wantUsage: &ClaudeUsage{
				InputTokens:          70,
				OutputTokens:         70,
				CacheReadInputTokens: 30,
			},
		},
		{
			name:    "缺失 cachedContentTokenCount",
			input:   `{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":50}}`,
			wantNil: false,
			wantUsage: &ClaudeUsage{
				InputTokens:          100,
				OutputTokens:         50,
				CacheReadInputTokens: 0,
			},
		},
		{
			name:    "无 usageMetadata",
			input:   `{"candidates":[]}`,
			wantNil: true,
		},
		{
			name:    "null usageMetadata",
			input:   `{"usageMetadata":null}`,
			wantNil: true,
		},
		{
			name:    "empty usageMetadata",
			input:   `{"usageMetadata":{}}`,
			wantNil: true,
		},
		{
			name:    "non-object usageMetadata",
			input:   `{"usageMetadata":[]}`,
			wantNil: true,
		},
		{
			name:    "null counters and ancillary metadata",
			input:   `{"usageMetadata":{"promptTokenCount":null,"trafficType":"ON_DEMAND","candidatesTokensDetails":[{"modality":"TEXT","tokenCount":3},{"modality":"IMAGE","tokenCount":null}]}}`,
			wantNil: true,
		},
		{
			name:      "image-only usage",
			input:     `{"usageMetadata":{"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":12}]}}`,
			wantUsage: &ClaudeUsage{ImageOutputTokens: 12},
		},
		{
			name:      "explicit image-only zero",
			input:     `{"usageMetadata":{"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":0}]}}`,
			wantUsage: &ClaudeUsage{},
		},
		{
			name:    "零值字段",
			input:   `{"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":0,"cachedContentTokenCount":0}}`,
			wantNil: false,
			wantUsage: &ClaudeUsage{
				InputTokens:          0,
				OutputTokens:         0,
				CacheReadInputTokens: 0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractGeminiUsage([]byte(tt.input))
			if tt.wantNil {
				if got != nil {
					t.Fatalf("期望返回 nil，实际返回 %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("期望返回非 nil，实际返回 nil")
			}
			if got.InputTokens != tt.wantUsage.InputTokens {
				t.Errorf("InputTokens: 期望 %d，实际 %d", tt.wantUsage.InputTokens, got.InputTokens)
			}
			if got.OutputTokens != tt.wantUsage.OutputTokens {
				t.Errorf("OutputTokens: 期望 %d，实际 %d", tt.wantUsage.OutputTokens, got.OutputTokens)
			}
			if got.CacheReadInputTokens != tt.wantUsage.CacheReadInputTokens {
				t.Errorf("CacheReadInputTokens: 期望 %d，实际 %d", tt.wantUsage.CacheReadInputTokens, got.CacheReadInputTokens)
			}
			require.Equal(t, tt.wantUsage.ImageOutputTokens, got.ImageOutputTokens)
		})
	}
}

func TestGeminiStreamsPreserveUsageAfterEmptyMetadata(t *testing.T) {
	const model = "gemini-2.5-flash"
	const measured = `data: {"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":13,"cachedContentTokenCount":3,"candidatesTokenCount":4,"thoughtsTokenCount":1}}` + "\n\n"
	wantMeasured := ClaudeUsage{InputTokens: 10, OutputTokens: 5, CacheReadInputTokens: 3, observedCache: observedCacheUsage{read: 3, input: 13}}
	for _, tc := range []struct {
		name, tail string
		want       ClaudeUsage
	}{
		{"empty object", `{"usageMetadata":{}}`, wantMeasured},
		{"null", `{"usageMetadata":null}`, wantMeasured},
		{"ancillary fields", `{"usageMetadata":{"promptTokenCount":null,"trafficType":"ON_DEMAND"}}`, wantMeasured},
		{"partial zero", `{"usageMetadata":{"promptTokenCount":0,"cachedContentTokenCount":0,"candidatesTokenCount":0}}`, ClaudeUsage{OutputTokens: 1}},
		{"all counters zero", `{"usageMetadata":{"promptTokenCount":0,"cachedContentTokenCount":0,"candidatesTokenCount":0,"thoughtsTokenCount":0}}`, ClaudeUsage{}},
		{"split and repeated corrections", `{"usage_metadata":{"cached_content_token_count":5,"thoughts_token_count":2}}` + "\n\ndata: " + `{"usageMetadata":{"candidatesTokenCount":8,"candidatesTokensDetails":[{"modality":"IMAGE","tokenCount":3}]}}` + "\n\ndata: " + `{"usage_metadata":{"cached_content_token_count":5,"thoughts_token_count":2}}`, ClaudeUsage{InputTokens: 8, OutputTokens: 10, CacheReadInputTokens: 5, ImageOutputTokens: 3, observedCache: observedCacheUsage{read: 5, input: 13}}},
	} {
		sse := measured + "data: " + tc.tail + "\n\ndata: [DONE]\n\n"
		for _, route := range []string{"messages", "chat", "native", "collected"} {
			t.Run(tc.name+"/"+route, func(t *testing.T) {
				if route == "collected" {
					_, usage, err := collectGeminiSSE(strings.NewReader(sse), false)
					require.NoError(t, err)
					require.Equal(t, &tc.want, usage)
					return
				}
				svc, c, _, _, _ := streamBillingGeminiSetup(t, route, model, sse, io.EOF, false)
				result, err := streamBillingGeminiForward(svc, c, route, model)
				require.NoError(t, err)
				require.Equal(t, tc.want, result.Usage)
			})
		}
	}
}

// ---------------------------------------------------------------------------
// Task 8.2 — estimateGeminiCountTokens 测试
// ---------------------------------------------------------------------------

func TestExtractGeminiUsageV0217Clamp(t *testing.T) {
	for _, metadata := range []string{
		`"cachedContentTokenCount":12980`,
		`"promptTokenCount":10,"cachedContentTokenCount":12980`,
	} {
		t.Run(metadata, func(t *testing.T) {
			usage := extractGeminiUsage([]byte(`{"promptFeedback":{"blockReason":"PROHIBITED_CONTENT"},"usageMetadata":{` + metadata + `}}`))
			require.NotNil(t, usage)
			require.Zero(t, usage.InputTokens)
			require.Equal(t, 12980, usage.CacheReadInputTokens)
		})
	}
}

func TestEstimateGeminiCountTokens(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantGt0   bool // 期望结果 > 0
		wantExact *int // 如果非 nil，期望精确匹配
	}{
		{
			name: "含 systemInstruction 和 contents",
			input: `{
				"systemInstruction":{"parts":[{"text":"You are a helpful assistant."}]},
				"contents":[{"parts":[{"text":"Hello, how are you?"}]}]
			}`,
			wantGt0: true,
		},
		{
			name: "仅 contents，无 systemInstruction",
			input: `{
				"contents":[{"parts":[{"text":"Hello, how are you?"}]}]
			}`,
			wantGt0: true,
		},
		{
			name:      "空 parts",
			input:     `{"contents":[{"parts":[]}]}`,
			wantGt0:   false,
			wantExact: intPtr(0),
		},
		{
			name:      "非文本 parts（inlineData）",
			input:     `{"contents":[{"parts":[{"inlineData":{"mimeType":"image/png"}}]}]}`,
			wantGt0:   false,
			wantExact: intPtr(0),
		},
		{
			name:      "空白文本",
			input:     `{"contents":[{"parts":[{"text":"   "}]}]}`,
			wantGt0:   false,
			wantExact: intPtr(0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := estimateGeminiCountTokens([]byte(tt.input))
			if tt.wantExact != nil {
				if got != *tt.wantExact {
					t.Errorf("期望精确值 %d，实际 %d", *tt.wantExact, got)
				}
				return
			}
			if tt.wantGt0 && got <= 0 {
				t.Errorf("期望返回 > 0，实际 %d", got)
			}
			if !tt.wantGt0 && got != 0 {
				t.Errorf("期望返回 0，实际 %d", got)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Task 8.3 — ParseGeminiRateLimitResetTime 测试
// ---------------------------------------------------------------------------

func TestParseGeminiRateLimitResetTime(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantNil     bool
		approxDelta int64 // 预期的 (返回值 - now) 大约是多少秒
	}{
		{
			name:        "正常 quotaResetDelay",
			input:       `{"error":{"details":[{"metadata":{"quotaResetDelay":"12.345s"}}]}}`,
			wantNil:     false,
			approxDelta: 13, // 向上取整 12.345 -> 13
		},
		{
			name:        "daily quota",
			input:       `{"error":{"message":"quota per day exceeded"}}`,
			wantNil:     false,
			approxDelta: -1, // 不检查精确 delta，仅检查非 nil
		},
		{
			name:    "无 details 且无 regex 匹配",
			input:   `{"error":{"message":"rate limit"}}`,
			wantNil: true,
		},
		{
			name:        "regex 回退匹配",
			input:       `Please retry in 30s`,
			wantNil:     false,
			approxDelta: 30,
		},
		{
			name:    "完全无匹配",
			input:   `{"error":{"code":429}}`,
			wantNil: true,
		},
		{
			name:        "非法 JSON 但 regex 回退仍工作",
			input:       `not json but Please retry in 10s`,
			wantNil:     false,
			approxDelta: 10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Now().Unix()
			got := ParseGeminiRateLimitResetTime([]byte(tt.input))

			if tt.wantNil {
				if got != nil {
					t.Fatalf("期望返回 nil，实际返回 %d", *got)
				}
				return
			}

			if got == nil {
				t.Fatalf("期望返回非 nil，实际返回 nil")
			}

			// approxDelta == -1 表示只检查非 nil，不检查具体值（如 daily quota 场景）
			if tt.approxDelta == -1 {
				// 仅验证返回的时间戳在合理范围内（未来的某个时间）
				if *got < now {
					t.Errorf("期望返回的时间戳 >= now(%d)，实际 %d", now, *got)
				}
				return
			}

			// 使用 +/-2 秒容差进行范围检查
			delta := *got - now
			if delta < tt.approxDelta-2 || delta > tt.approxDelta+2 {
				t.Errorf("期望 delta 约为 %d 秒（+/-2），实际 delta = %d 秒（返回值=%d, now=%d）",
					tt.approxDelta, delta, *got, now)
			}
		})
	}
}

// TestGeminiMessagesHandleStreamingResponse_ClosesToolBlockBeforeText guards the
// tool→text ordering in the Gemini→Anthropic (messages) streaming bridge. When
// Gemini emits a functionCall part followed by a text part, the tool_use content
// block must be closed before the text block opens; otherwise the Anthropic SSE
// stream contains overlapping content blocks. The chat-completions sibling
// already enforces this via closeOpenTool().
func TestGeminiMessagesHandleStreamingResponse_ClosesToolBlockBeforeText(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstreamBody := `data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"get_weather","args":{"city":"SF"}}}]}}]}` + "\n\n" +
		`data: {"candidates":[{"content":{"parts":[{"text":"All done."}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":3}}` + "\n\n" +
		"data: [DONE]\n\n"

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(upstreamBody)),
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	svc := &GeminiMessagesCompatService{}
	result, err := svc.handleStreamingResponse(c, resp, time.Now(), "claude-3-5-sonnet")
	require.NoError(t, err)
	require.NotNil(t, result)

	events := parseAnthropicContentBlockEvents(t, rec.Body.String())

	// Anthropic allows at most one content block open at a time: every
	// content_block_start must be matched by a content_block_stop before the
	// next start. Replay the lifecycle and assert there is no overlap.
	open := -1
	blockTypes := map[int]string{}
	textStarted := false
	toolClosed := false
	toolClosedBeforeText := false
	for _, ev := range events {
		switch ev.event {
		case "content_block_start":
			require.Equalf(t, -1, open,
				"content block %d opened while block %d was still open (overlapping blocks)", ev.index, open)
			open = ev.index
			blockTypes[ev.index] = ev.blockType
			if ev.blockType == "text" {
				textStarted = true
				if toolClosed {
					toolClosedBeforeText = true
				}
			}
		case "content_block_stop":
			require.Equalf(t, open, ev.index,
				"content_block_stop index %d does not match the open block %d", ev.index, open)
			if blockTypes[ev.index] == "tool_use" {
				toolClosed = true
			}
			open = -1
		}
	}

	require.True(t, textStarted, "expected a text content block to be emitted after the tool call")
	require.True(t, toolClosedBeforeText, "tool_use block must be closed before the text block starts")
	require.Equal(t, -1, open, "stream ended with a content block still open")
}

type anthropicContentBlockEvent struct {
	event     string
	index     int
	blockType string
}

// parseAnthropicContentBlockEvents extracts content_block_start/stop events (with
// their index and, for starts, the content block type) from an Anthropic SSE body.
func parseAnthropicContentBlockEvents(t *testing.T, raw string) []anthropicContentBlockEvent {
	t.Helper()
	var events []anthropicContentBlockEvent
	for _, chunk := range strings.Split(raw, "\n\n") {
		var eventName, dataLine string
		for _, line := range strings.Split(chunk, "\n") {
			switch {
			case strings.HasPrefix(line, "event:"):
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				dataLine = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			}
		}
		if eventName != "content_block_start" && eventName != "content_block_stop" {
			continue
		}
		var payload struct {
			Index        int `json:"index"`
			ContentBlock struct {
				Type string `json:"type"`
			} `json:"content_block"`
		}
		require.NoError(t, json.Unmarshal([]byte(dataLine), &payload))
		events = append(events, anthropicContentBlockEvent{
			event:     eventName,
			index:     payload.Index,
			blockType: payload.ContentBlock.Type,
		})
	}
	return events
}
