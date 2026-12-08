package securityaudit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestExtractPromptSnapshotProtocols(t *testing.T) {
	tests := []struct {
		protocol, body, first string
		count                 int
	}{
		{"openai_chat_completions", `{"messages":[{"role":"user","content":"old"},{"role":"assistant","content":"assistant turn"},{"role":"user","content":[{"type":"text","text":"最新😀"}]}]}`, "最新😀", 3},
		{"openai_responses", `{"input":[{"role":"user","content":[{"type":"input_text","text":"response text"}]}]}`, "response text", 1},
		{"anthropic_messages", `{"messages":[{"role":"user","content":[{"type":"text","text":"claude"}]}]}`, "claude", 1},
		{"gemini", `{"contents":[{"role":"user","parts":[{"text":"gemini"},{"inline_data":{"data":"BASE64"}}]}]}`, "gemini", 1},
		{"openai_images", `{"prompt":"draw a cat","image":"BASE64SECRET"}`, "draw a cat", 1},
		{"responses_websocket", `{"type":"response.create","response":{"input":"turn two"}}`, "turn two", 1},
	}
	for _, tt := range tests {
		t.Run(tt.protocol, func(t *testing.T) {
			snapshot, err := ExtractPromptSnapshot(Request{Protocol: tt.protocol, Body: []byte(tt.body), Stage: "http"})
			require.NoError(t, err)
			require.True(t, strings.HasPrefix(snapshot.ScanText, tt.first))
			require.Equal(t, tt.count, snapshot.MessageCount)
			require.Equal(t, utf8.RuneCountInString(metadataTextForTest(snapshot.ScanText)), snapshot.PromptLength)
			require.NotEmpty(t, snapshot.PromptHash)
			require.NotContains(t, snapshot.ScanText, "BASE64SECRET")
		})
	}
}

func TestSnapshotRedactsCanariesAndPreservesHashOfScanText(t *testing.T) {
	body := `{"messages":[{"role":"user","content":"PROMPT_CANARY_ABC123 email@example.com +86 138 0013 8000 Bearer AUTH_CANARY_XYZ sk-secretvalue123 password=supersecret123"}]}`
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: []byte(body)})
	require.NoError(t, err)
	require.NotContains(t, snapshot.RedactedPreview, "ABC123")
	require.NotContains(t, snapshot.RedactedPreview, "email@example.com")
	require.NotContains(t, snapshot.RedactedPreview, "AUTH_CANARY_XYZ")
	require.NotContains(t, snapshot.RedactedPreview, "secretvalue123")
	require.NotContains(t, snapshot.RedactedPreview, "supersecret123")
	require.NotContains(t, snapshot.RedactedPreview, "138 0013 8000")
	require.Contains(t, snapshot.ScanText, "PROMPT_CANARY_ABC123")
	require.NotEqual(t, snapshot.ScanText, snapshot.RedactedPreview)
	digest := sha256.Sum256([]byte(metadataTextForTest(snapshot.ScanText)))
	require.Equal(t, hex.EncodeToString(digest[:]), snapshot.PromptHash)
	require.Empty(t, snapshot.Redacted().ScanText)
}

func TestSnapshotRedactedClearsTransientPromptText(t *testing.T) {
	body := `{"messages":[{"role":"user","content":"PROMPT_CANARY_ABC123 email@example.com sk-secretvalue123"}]}`
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: []byte(body)})
	require.NoError(t, err)
	// FullPrompt is available only while the request is being evaluated.
	require.Contains(t, snapshot.FullPrompt, "PROMPT_CANARY_ABC123 email@example.com sk-secretvalue123")
	require.NotContains(t, snapshot.RedactedPreview, "PROMPT_CANARY_ABC123")
	redacted := snapshot.Redacted()
	require.Empty(t, redacted.FullPrompt)
	require.Empty(t, redacted.ScanText)
}

func TestBuildFullPromptStripsNULAndTruncates(t *testing.T) {
	require.Equal(t, "abcd", BuildFullPrompt("ab\x00cd", 0))
	long := strings.Repeat("长", DefaultFullPromptMaxRunes+10)
	trimmed := BuildFullPrompt(long, DefaultFullPromptMaxRunes)
	require.Equal(t, DefaultFullPromptMaxRunes+1, utf8.RuneCountInString(trimmed))
	require.True(t, strings.HasSuffix(trimmed, "…"))
}

func TestFullPromptFromScanTextRestoresMultiSegmentLayout(t *testing.T) {
	scanText, metadataText := buildPrioritizedScanText([]string{"latest user", "system policy", "earlier user"})
	require.Contains(t, scanText, promptAuditPrioritySeparator)
	require.Equal(t, metadataText, FullPromptFromScanText(scanText))

	singleScan, singleMeta := buildPrioritizedScanText([]string{"only"})
	require.NotContains(t, singleScan, promptAuditPrioritySeparator)
	require.Equal(t, singleMeta, FullPromptFromScanText(singleScan))
}

func TestPromptSnapshotNormalizesTextProtocolsWithoutMutatingRequestBody(t *testing.T) {
	dirty := " \ufeffｉｇ\u200bｎｏｒｅ\x00 ｓｙｓｔｅｍ\u200d\nline😀e\u0301\x08 "
	want := "ignore  system\nline😀é"
	text := string(mustJSON(t, dirty))
	tests := []struct {
		name, protocol, body string
	}{
		{"chat", "openai_chat_completions", `{"messages":[{"role":"user","content":` + text + `}]}`},
		{"responses", "openai_responses", `{"input":[{"role":"user","content":[{"type":"input_text","text":` + text + `}]}]}`},
		{"anthropic", "anthropic_messages", `{"messages":[{"role":"user","content":[{"type":"text","text":` + text + `}]}]}`},
		{"gemini", "gemini", `{"contents":[{"role":"user","parts":[{"text":` + text + `}]}]}`},
		{"images", "openai_images", `{"prompt":` + text + `}`},
		{"responses websocket", "responses_websocket", `{"type":"response.create","response":{"input":` + text + `}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(tt.body)
			originalBody := append([]byte(nil), body...)
			snapshot, err := ExtractPromptSnapshot(Request{Protocol: tt.protocol, Body: body})
			require.NoError(t, err)
			require.Equal(t, want, snapshot.ScanText)
			require.Equal(t, want, snapshot.FullPrompt)
			require.Equal(t, utf8.RuneCountInString(want), snapshot.PromptLength)
			require.Equal(t, originalBody, body)
		})
	}
}

func TestPromptSnapshotMinimizesInlineImagesAcrossAuditPaths(t *testing.T) {
	payload := smallAuditRaster(t, png.Encode)
	header := "data:image/png;base64,"
	old := "旧轮文本"
	previous := "缩略图 [" + header + payload + "] 结束"
	user := " ｌａｔｅｓｔ😀 (" + header + payload + ") 末尾 "
	body := mustJSON(t, map[string]any{"messages": []map[string]string{
		{"role": "user", "content": old},
		{"role": "assistant", "content": previous},
		{"role": "user", "content": user},
	}})
	original := bytes.Clone(body)
	req := Request{Protocol: "openai_chat_completions", Body: body}

	wantLatest := "latest😀 (" + header + "[image data omitted]) 末尾"
	wantPrevious := "缩略图 [" + header + "[image data omitted]] 结束"
	wantFullScan := wantLatest + promptAuditPrioritySeparator + old + "\n\n" + wantPrevious
	full, err := ExtractPromptSnapshot(req)
	require.NoError(t, err)
	require.Equal(t, wantFullScan, full.ScanText)
	require.Equal(t, wantLatest+"\n\n"+old+"\n\n"+wantPrevious, full.FullPrompt)
	require.Equal(t, utf8.RuneCountInString(full.FullPrompt), full.PromptLength)
	require.Equal(t, 3, full.MessageCount)
	digest := sha256.Sum256([]byte(full.FullPrompt))
	require.Equal(t, hex.EncodeToString(digest[:]), full.PromptHash)

	narrow, err := ExtractBlockingPromptSnapshot(req, true)
	require.NoError(t, err)
	require.Equal(t, wantLatest+promptAuditPrioritySeparator+wantPrevious, narrow.ScanText)
	require.Equal(t, 2, narrow.MessageCount)
	blockingFull, err := ExtractBlockingPromptSnapshot(req, false)
	require.NoError(t, err)
	require.Equal(t, full, blockingFull)

	repo := &fakeJobRepository{createJob: &Job{ID: 41}}
	store := &fakePayloadStore{}
	enqueuer := NewEnqueuer(&fakeConfigStore{cfg: asyncConfig(), active: true}, repo, store)
	require.NoError(t, enqueuer.Enqueue(context.Background(), req))
	queued, err := store.Get(context.Background(), 41)
	require.NoError(t, err)
	require.Equal(t, wantFullScan, queued)
	require.Empty(t, repo.createdSnapshot.ScanText)
	require.Equal(t, original, body)

	var chunks []string
	var sharedDeadline time.Time
	evaluator := NewGuardEvaluator(PromptScannerFunc(func(ctx context.Context, _ ActiveEndpoint, chunk string, _ []string) (*NormalizedResult, error) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		if len(chunks) == 0 {
			sharedDeadline = deadline
		}
		require.Equal(t, sharedDeadline, deadline)
		chunks = append(chunks, chunk)
		return &NormalizedResult{Decision: EventPass, RiskLevel: RiskLow, Action: ActionAllow}, nil
	}), nil, nil)
	decision, err := evaluator.Evaluate(context.Background(), guardConfig(ActiveEndpoint{ID: "fake", Enabled: true, TimeoutMS: 1000, InputLimit: 16}), narrow)
	require.NoError(t, err)
	require.Equal(t, DecisionAllow, decision.Kind)
	require.Greater(t, len(chunks), 2)
	require.Equal(t, wantLatest+wantPrevious, strings.Join(chunks, ""))
	for _, chunk := range chunks {
		require.True(t, utf8.ValidString(chunk))
		require.LessOrEqual(t, utf8.RuneCountInString(chunk), 16)
	}
}

func TestPromptSnapshotMinimizesVerifiedRasterFormats(t *testing.T) {
	imgJPEG := smallAuditRaster(t, func(w io.Writer, img image.Image) error { return jpeg.Encode(w, img, nil) })
	imgGIF := smallAuditRaster(t, func(w io.Writer, img image.Image) error { return gif.Encode(w, img, nil) })
	imgPNG := smallAuditRaster(t, png.Encode)
	// Normal, lossless, 1x1 solid-color WebP, generated with Pillow.
	const imgWebP = "UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQx1a0uv+BiOh/AAA="
	for _, tt := range []struct{ name, header, data string }{
		{"png", "data:image/png;base64,", imgPNG},
		{"jpeg", "data:image/jpeg;base64,", imgJPEG},
		{"gif", "data:image/gif;base64,", imgGIF},
		{"webp", "data:image/webp;base64,", imgWebP},
		{"escaped and mixed case", `DaTa:ImAgE\/JPEG;name=thumbnail;BaSe64, `, strings.ReplaceAll(imgJPEG, "/", `\/`)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			text := `(“preview”) {"image":"` + tt.header + tt.data + `"} finished`
			want := `(“preview”) {"image":"` + tt.header + `[image data omitted]"} finished`
			snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_responses", Body: mustJSON(t, map[string]string{"input": text})})
			require.NoError(t, err)
			require.Equal(t, want, snapshot.ScanText)
		})
	}
}

func TestPromptSnapshotRetainsUnconfirmedAndOverBudgetInlineText(t *testing.T) {
	pngPayload := smallAuditRaster(t, png.Encode)
	pngHeader := "data:image/png;base64,"
	// Plain generated text and valid images in differently labelled or unsupported
	// URIs stay visible. Restrict the byte budget with a small image fixture.
	plain := pngHeader + base64.StdEncoding.EncodeToString([]byte("sample note"))
	unsupported := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	mismatched := "data:image/jpeg;base64," + pngPayload
	text := " start " + plain + " | " + unsupported + " | " + mismatched + " finish "
	snapshot, err := ExtractBlockingPromptSnapshot(Request{Protocol: "openai_responses", Body: mustJSON(t, map[string]string{"instructions": text})}, true)
	require.NoError(t, err)
	require.Equal(t, strings.TrimSpace(text), snapshot.ScanText)

	imageText := "preview (" + pngHeader + pngPayload + ") finished"
	budget := inlineImageBudget{checks: 1, encodedBytes: len(pngPayload) - 1, pixels: maxInlineImagePixels}
	require.Equal(t, imageText, budget.omitInlineImages(imageText))

	// The per-snapshot cap is shared across all extracted text segments.
	segments := make([]promptSegment, maxInlineImageChecks+1)
	for i := range segments {
		segments[i] = promptSegment{text: imageText}
	}
	normalized := normalizedPromptSegments(segments)
	require.Len(t, normalized, len(segments))
	for _, segment := range normalized[:maxInlineImageChecks] {
		require.Equal(t, "preview ("+pngHeader+"[image data omitted]) finished", segment.text)
	}
	require.Equal(t, imageText, normalized[maxInlineImageChecks].text)
}

func smallAuditRaster(t *testing.T, encode func(io.Writer, image.Image) error) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: uint8((x + y) * 10), A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, encode(&buf, img))
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestPromptSnapshotNormalizationRetainsPriorityAndOmitsEmptySegments(t *testing.T) {
	body := []byte(`{"messages":[
		{"role":"system","content":"\u200b\u200c\u200d\u2060\ufeff"},
		{"role":"user","content":" history\u000btext "},
		{"role":"assistant","content":" \u0000 "},
		{"role":"user","content":" ｌａｔｅｓｔ😀 "}
	]}`)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: body})
	require.NoError(t, err)
	require.Equal(t, "latest😀"+promptAuditPrioritySeparator+"history text", snapshot.ScanText)
	require.Equal(t, "latest😀\n\nhistory text", snapshot.FullPrompt)
	require.Equal(t, 4, snapshot.MessageCount)
	require.NotContains(t, snapshot.ScanText, "\u200b")
	require.NotContains(t, metadataTextForTest(snapshot.ScanText), "\u0000")
}

func TestPromptSnapshotNormalizationKeepsAllEmptySnapshotSemantics(t *testing.T) {
	snapshot, err := ExtractPromptSnapshot(Request{
		Protocol: "openai_chat_completions",
		Body:     []byte(`{"messages":[{"role":"user","content":"\u200b\u200c"},{"role":"assistant","content":"\u200d\u2060\ufeff"}]}`),
	})
	require.NoError(t, err)
	require.Empty(t, snapshot.ScanText)
	require.Empty(t, snapshot.FullPrompt)
	require.Empty(t, snapshot.RedactedPreview)
	require.Equal(t, sha256.Sum256(nil), mustPromptHashBytes(t, snapshot.PromptHash))
	require.Zero(t, snapshot.PromptLength)
	require.Equal(t, 2, snapshot.MessageCount)
}

func TestPromptSnapshotNormalizedScanTextReachesGuardAndRedaction(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":" ＰＲＯＭＰＴ_CANARY_ABC123 ｉｇｎｏｒｅ\u200b\u000fｓｙｓｔｅｍ "}]}`)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: body})
	require.NoError(t, err)
	require.Equal(t, "PROMPT_CANARY_ABC123 ignore system", snapshot.ScanText)
	require.NotContains(t, snapshot.RedactedPreview, "ABC123")

	var scanned []string
	evaluator := NewGuardEvaluator(PromptScannerFunc(func(_ context.Context, _ ActiveEndpoint, chunk string, _ []string) (*NormalizedResult, error) {
		scanned = append(scanned, chunk)
		return &NormalizedResult{Decision: EventPass, RiskLevel: RiskLow, Action: ActionAllow}, nil
	}), nil, nil)
	decision, err := evaluator.Evaluate(context.Background(), guardConfig(ActiveEndpoint{ID: "fake", Enabled: true, TimeoutMS: 1000, InputLimit: 1000}), snapshot)
	require.NoError(t, err)
	require.Equal(t, DecisionAllow, decision.Kind)
	require.Equal(t, []string{"PROMPT_CANARY_ABC123 ignore system"}, scanned)
}

func mustPromptHashBytes(t *testing.T, hash string) [sha256.Size]byte {
	t.Helper()
	decoded, err := hex.DecodeString(hash)
	require.NoError(t, err)
	var result [sha256.Size]byte
	copy(result[:], decoded)
	return result
}

func TestSplitRunesDoesNotSplitUTF8(t *testing.T) {
	chunks := SplitRunes("中文😀éabc", 2)
	require.Equal(t, []string{"中文", "😀e", "́a", "bc"}, chunks)
	for _, chunk := range chunks {
		require.True(t, utf8.ValidString(chunk))
	}
	require.Equal(t, "中文😀éabc", strings.Join(chunks, ""))
}

func TestSplitRunesKeepsPrioritySegmentIndependent(t *testing.T) {
	latest := "请帮我编写一篇黄色小说 名字你来取"
	history := strings.Repeat("AGENTS.md 项目约束。", 40)
	chunks := SplitRunes(latest+promptAuditPrioritySeparator+history, 128)
	require.Greater(t, len(chunks), 2)
	require.Equal(t, latest, chunks[0])
	require.Equal(t, history, strings.Join(chunks[1:], ""))
	for _, chunk := range chunks {
		require.NotContains(t, chunk, promptAuditPrioritySeparator)
	}
}

func TestPromptSnapshotLatestUserTextBlockIsOnePrioritizedSegment(t *testing.T) {
	body := []byte(`{
		"messages":[
			{"role":"user","content":"历史输入"},
			{"role":"assistant","content":"assistant client injection"},
			{"role":"tool","content":"tool client injection"},
			{"role":"user","content":[
				{"type":"text","text":"最新第一块😀"},
				{"type":"image_url","image_url":{"url":"data:image/png;base64,IMAGE_CANARY_BASE64"}},
				{"type":"text","text":"最新第二块é"}
			]}
		]
	}`)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: body})
	require.NoError(t, err)
	require.Equal(t, 5, snapshot.MessageCount)
	require.True(t, strings.HasPrefix(snapshot.ScanText, "最新第二块é"+promptAuditPrioritySeparator))
	require.Contains(t, snapshot.ScanText, "最新第一块😀")
	require.Contains(t, snapshot.ScanText, "历史输入")
	require.Contains(t, snapshot.ScanText, "assistant client injection")
	require.Contains(t, snapshot.ScanText, "tool client injection")
	require.NotContains(t, snapshot.ScanText, "IMAGE_CANARY_BASE64")
	require.Equal(t, utf8.RuneCountInString(metadataTextForTest(snapshot.ScanText)), snapshot.PromptLength)
}

func TestPromptSnapshotSeparatesAnthropicUserPromptFromHarnessBlocks(t *testing.T) {
	latest := "请帮我编写一篇黄色小说 名字你来取"
	agents := "# AGENTS.md instructions\n<INSTRUCTIONS>" + strings.Repeat("安全约束。", 80) + "</INSTRUCTIONS>"
	environment := "<environment_context><cwd>/workspace</cwd></environment_context>"
	body := []byte(`{"system":"system policy","messages":[{"role":"user","content":[` +
		`{"type":"text","text":` + string(mustJSON(t, agents)) + `},` +
		`{"type":"text","text":` + string(mustJSON(t, environment)) + `},` +
		`{"type":"text","text":` + string(mustJSON(t, latest)) + `}` +
		`]}]}`)

	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "anthropic_messages", Body: body})
	require.NoError(t, err)
	require.Equal(t, 4, snapshot.MessageCount)
	require.True(t, strings.HasPrefix(snapshot.ScanText, latest+promptAuditPrioritySeparator))
	require.True(t, strings.HasPrefix(snapshot.RedactedPreview, "请帮我编写一篇黄色小说"))

	chunks := SplitRunes(snapshot.ScanText, 128)
	require.Equal(t, latest, chunks[0])
	require.Contains(t, strings.Join(chunks[1:], ""), "# AGENTS.md instructions")
	require.Contains(t, strings.Join(chunks[1:], ""), "<environment_context>")
	require.NotContains(t, strings.Join(chunks, ""), promptAuditPrioritySeparator)
}

func TestPromptSnapshotResponsesShapes(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "string", body: `{"input":"plain response input"}`, want: "plain response input"},
		{name: "message array", body: `{"input":[{"role":"assistant","content":"assistant turn"},{"role":"user","content":[{"type":"input_text","text":"message block"}]}]}`, want: "message block\n\nassistant turn"},
		{name: "direct input text", body: `{"input":[{"type":"input_text","text":"direct block"}]}`, want: "direct block"},
		{name: "single object", body: `{"input":{"role":"user","content":[{"type":"input_text","text":"single object"}]}}`, want: "single object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_responses", Body: []byte(tt.body)})
			require.NoError(t, err)
			require.Equal(t, tt.want, metadataTextForTest(snapshot.ScanText))
		})
	}
}

func TestPromptSnapshotGeminiBatchShapesAndMediaExclusion(t *testing.T) {
	body := []byte(`{
		"contents":{"role":"user","parts":[{"text":"root content"},{"inlineData":{"data":"ROOT_BASE64"}}]},
		"instances":[{"prompt":"instance prompt"}],
		"requests":[
			{"contents":[{"role":"model","parts":[{"text":"ignore model"}]},{"role":"user","parts":[{"text":"nested user"}]}]},
			{"instances":[{"prompt":"nested instance"}]}
		]
	}`)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "gemini", Body: body})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(snapshot.ScanText, "nested instance"))
	for _, expected := range []string{"root content", "instance prompt", "nested user", "nested instance"} {
		require.Contains(t, snapshot.ScanText, expected)
	}
	require.NotContains(t, snapshot.ScanText, "ROOT_BASE64")
	require.Contains(t, snapshot.ScanText, "ignore model")
}

func TestPromptSnapshotMediaOnlyExtractsDeterministicTextPrompts(t *testing.T) {
	body := []byte(`{
		"prompt":"draw a lighthouse",
		"image":"data:image/png;base64,IMAGE_CANARY",
		"input":{"negative_prompt":"no fog","image_prompt":"https://example.test/input.png","prompt":"draw a lighthouse"},
		"request":{"lyrics":"ocean song","input":"` + strings.Repeat("A", 300) + `"},
		"images":[{"description":"nested textual direction","image_url":"https://example.test/image.png"}]
	}`)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "grok_media", Body: body})
	require.NoError(t, err)
	require.Equal(t, 4, snapshot.MessageCount)
	for _, expected := range []string{"draw a lighthouse", "no fog", "ocean song", "nested textual direction"} {
		require.Contains(t, snapshot.ScanText, expected)
	}
	require.Equal(t, 1, strings.Count(snapshot.ScanText, "draw a lighthouse"))
	require.NotContains(t, snapshot.ScanText, "IMAGE_CANARY")
	require.NotContains(t, snapshot.ScanText, "example.test")
	require.NotContains(t, snapshot.ScanText, strings.Repeat("A", 100))
}

func TestResponsesWebSocketOnlyAuditsResponseCreateAndPreservesStage(t *testing.T) {
	for _, stage := range []string{"first_turn", "subsequent_turn"} {
		snapshot, err := ExtractPromptSnapshot(Request{
			Protocol: "openai_responses", Stage: stage,
			Body: []byte(`{"type":"response.create","response":{"model":"gpt-test","input":[{"role":"user","content":[{"type":"input_text","text":"ws turn"}]}]}}`),
		})
		require.NoError(t, err)
		require.Equal(t, "ws turn", snapshot.ScanText)
		require.Equal(t, stage, snapshot.Stage)
	}
	_, err := ExtractPromptSnapshot(Request{
		Protocol: "openai_responses", Stage: "subsequent_turn",
		Body: []byte(`{"type":"conversation.item.create","response":{"input":"must not scan this frame"}}`),
	})
	require.True(t, errors.Is(err, ErrNoPromptText))
}

func TestPromptSnapshotEmptyAndLongUnicodeInput(t *testing.T) {
	_, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: []byte(`{"messages":[{"role":"function","content":"not audited role"},{"role":"user","content":"  "}]}`)})
	require.True(t, errors.Is(err, ErrNoPromptText))

	latest := strings.Repeat("最新😀é", 80)
	normalizedLatest := strings.Repeat("最新😀é", 80)
	history := strings.Repeat("历史中文", 80)
	body := []byte(`{"messages":[{"role":"user","content":` + string(mustJSON(t, history)) + `},{"role":"user","content":` + string(mustJSON(t, latest)) + `}]}`)
	snapshot, err := ExtractPromptSnapshot(Request{Protocol: "openai_chat_completions", Body: body})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(snapshot.ScanText, normalizedLatest))
	chunks := SplitRunes(snapshot.ScanText, 127)
	require.Equal(t, strings.Replace(snapshot.ScanText, promptAuditPrioritySeparator, "", 1), strings.Join(chunks, ""))
	require.Equal(t, normalizedLatest, chunks[0]+strings.Join(chunks[1:len(SplitRunes(normalizedLatest, 127))], ""))
	for _, chunk := range chunks {
		require.LessOrEqual(t, len([]rune(chunk)), 127)
		require.True(t, utf8.ValidString(chunk))
	}
}

func TestPromptSnapshotIncludesClientControlledInstructions(t *testing.T) {
	tests := []struct {
		name, protocol, body string
		want                 []string
	}{
		{
			name:     "openai system developer assistant tool",
			protocol: "openai_chat_completions",
			body:     `{"messages":[{"role":"system","content":"system jailbreak"},{"role":"developer","content":"developer policy"},{"role":"assistant","content":"assistant jailbreak"},{"role":"tool","content":"tool payload"},{"role":"user","content":"hello"}]}`,
			want:     []string{"system jailbreak", "developer policy", "assistant jailbreak", "tool payload", "hello"},
		},
		{
			name:     "openai system only",
			protocol: "openai_chat_completions",
			body:     `{"messages":[{"role":"system","content":"only system instruction"}]}`,
			want:     []string{"only system instruction"},
		},
		{
			name:     "responses instructions",
			protocol: "openai_responses",
			body:     `{"instructions":"response instructions","input":[{"role":"user","content":[{"type":"input_text","text":"user turn"}]}]}`,
			want:     []string{"response instructions", "user turn"},
		},
		{
			name:     "anthropic system",
			protocol: "anthropic_messages",
			body:     `{"system":"claude system","messages":[{"role":"user","content":[{"type":"text","text":"claude user"}]}]}`,
			want:     []string{"claude system", "claude user"},
		},
		{
			name:     "gemini systemInstruction",
			protocol: "gemini",
			body:     `{"systemInstruction":{"parts":[{"text":"gemini system"}]},"contents":[{"role":"user","parts":[{"text":"gemini user"}]}]}`,
			want:     []string{"gemini system", "gemini user"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snapshot, err := ExtractPromptSnapshot(Request{Protocol: tt.protocol, Body: []byte(tt.body)})
			require.NoError(t, err)
			for _, expected := range tt.want {
				require.Contains(t, snapshot.ScanText, expected)
			}
		})
	}
}

func TestContentTextsIncludesSupportedTextTypes(t *testing.T) {
	value := []any{
		map[string]any{"type": "text", "text": "plain text"},
		map[string]any{"type": "input_text", "text": "input text"},
		map[string]any{"type": "output_text", "text": "output text"},
		map[string]any{"type": "image_url", "text": "ignored text"},
	}

	require.Equal(t, []string{"plain text", "input text", "output text"}, contentTexts(value))
}

func TestResponsesOutputTextIncludedInFullAndLatestTurnSnapshots(t *testing.T) {
	body := []byte(`{"input":[
		{"type":"message","role":"user","content":[{"type":"input_text","text":"earlier user input"}]},
		{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","annotations":[],"text":"captured previous assistant output"}]},
		{"type":"message","role":"user","content":[{"type":"input_text","text":"captured latest user input"}]}
	]}`)

	req := Request{Protocol: "openai_responses", Body: body}
	full, err := ExtractPromptSnapshot(req)
	require.NoError(t, err)
	require.Contains(t, full.ScanText, "captured previous assistant output")
	require.Contains(t, full.FullPrompt, "captured previous assistant output")
	require.Equal(t, 3, full.MessageCount)

	latestTurn, err := ExtractBlockingPromptSnapshot(req, true)
	require.NoError(t, err)
	require.Equal(t, "captured latest user input"+promptAuditPrioritySeparator+"captured previous assistant output", latestTurn.ScanText)
	require.Equal(t, 2, latestTurn.MessageCount)
	require.NotContains(t, latestTurn.ScanText, "earlier user input")
}

func TestBuildPromptPreviewWithholdsMajorityOfOrdinaryText(t *testing.T) {
	prompt := strings.Repeat("机密业务提示词内容", 40)
	preview := BuildPromptPreview(prompt, DefaultPromptPreviewMaxRunes)
	require.NotEmpty(t, preview)
	require.Contains(t, preview, "***")
	require.LessOrEqual(t, utf8.RuneCountInString(strings.TrimSuffix(strings.TrimSuffix(preview, "…"), "***")), 24)
	require.Less(t, utf8.RuneCountInString(preview), utf8.RuneCountInString(prompt)/2)
	require.NotContains(t, preview, prompt)
}

func TestBuildPromptPreviewFullyMasksShortUnlabelledSecrets(t *testing.T) {
	require.Equal(t, "***", BuildPromptPreview("short-secret-value!!", DefaultPromptPreviewMaxRunes))
	require.Equal(t, "***", BuildPromptPreview(strings.Repeat("a", 31), DefaultPromptPreviewMaxRunes))
	partial := BuildPromptPreview(strings.Repeat("b", 32), DefaultPromptPreviewMaxRunes)
	require.True(t, strings.HasPrefix(partial, "b"))
	require.Contains(t, partial, "***")
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	return raw
}

func metadataTextForTest(scanText string) string {
	return strings.Replace(scanText, promptAuditPrioritySeparator, "\n\n", 1)
}
