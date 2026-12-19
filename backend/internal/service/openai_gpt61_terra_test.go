package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
)

func TestFeature20261108TerraWSFirstAndLaterFrame(t *testing.T) {
	testMappedWSFirstAndLaterFrame(t, "gpt-6.1-terra", "none")
}

func TestGPT63WSFirstAndLaterFrame(t *testing.T) {
	testMappedWSFirstAndLaterFrame(t, "gpt-6.3-astra-2026-12-11", "max")
}

func TestGPT63GroupCeilingWSFirstAndLaterFrame(t *testing.T) {
	testMappedWSFrames(t, "gpt-6.3-astra-2026-12-11", "high", true)
}

func testMappedWSFirstAndLaterFrame(t *testing.T, model, validEffort string) {
	t.Helper()
	testMappedWSFrames(t, model, validEffort, false)
}

func testMappedWSFrames(t *testing.T, model, validEffort string, ceiling bool) {
	t.Helper()
	for _, firstInvalid := range []bool{true, false} {
		t.Run(fmt.Sprintf("firstInvalid=%t", firstInvalid), func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.APIKeyEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			cfg.Gateway.OpenAIWS.QueueLimitPerConn = 8
			cfg.Gateway.OpenAIWS.DialTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3
			event := []byte(fmt.Sprintf(`{"type":"response.completed","response":{"id":"resp_terra","model":%q,"status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`, model))
			capture := &openAIWSCaptureConn{events: [][]byte{event}}
			dialer := &openAIWSCaptureDialer{conn: capture}
			pool := newOpenAIWSConnPool(cfg)
			pool.setClientDialerForTest(dialer)
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: &httpUpstreamRecorder{}, cache: &stubGatewayCache{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(), openaiWSPool: pool}
			account := &Account{ID: 20261108, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Credentials: map[string]any{"api_key": "sk-fake-feature", "model_mapping": map[string]any{"public": model}}, Extra: map[string]any{"responses_websockets_v2_enabled": true}}
			errs := make(chan error, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := coderws.Accept(w, r, nil)
				if err != nil {
					errs <- err
					return
				}
				defer conn.CloseNow()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = r
				ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
				defer cancel()
				if ceiling {
					ctx = groupEffortContext(ctx, PlatformComposite, validEffort, "deny")
				}
				_, first, err := conn.Read(ctx)
				if err != nil {
					errs <- err
					return
				}
				errs <- svc.ProxyResponsesWebSocketFromClient(ctx, c, conn, account, "sk-fake-feature", first, nil)
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
			require.NoError(t, err)
			defer client.CloseNow()
			invalid := []byte(`{"type":"response.create","model":"public","reasoning":{"effort":"minimal"},"input":"hi"}`)
			if !firstInvalid {
				valid := fmt.Sprintf(`{"type":"response.create","model":"public","reasoning":{"effort":%q},"temperature":0.4,"input":"hi"}`, validEffort)
				require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(valid)))
				if isOpenAIGPT63AstraModel(model) {
					invalid = []byte(`{"type":"response.create","reasoning":{"effort":"none"},"input":"hi"}`)
				}
				_, _, err = client.Read(ctx)
				require.NoError(t, err)
			}
			if ceiling {
				invalid = []byte(`{"type":"response.create","model":"public","reasoning":{"experimental":{"persistent":{}}},"input":"hi"}`)
				if !firstInvalid {
					invalid = []byte(`{"type":"response.create","input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`)
				}
			}
			require.NoError(t, client.Write(ctx, coderws.MessageText, invalid))
			select {
			case err = <-errs:
				if isOpenAIGPT63AstraModel(model) && !ceiling {
					require.ErrorContains(t, err, "请将推理等级改为「低」或更高")
				} else {
					require.ErrorContains(t, err, "reasoning effort")
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			capture.mu.Lock()
			writes := len(capture.writes)
			last := capture.lastWrite
			capture.mu.Unlock()
			if !firstInvalid && isOpenAIGPT63AstraModel(model) {
				require.Equal(t, model, last["model"])
				require.NotContains(t, last, "temperature")
				require.Equal(t, validEffort, last["reasoning"].(map[string]any)["effort"])
			}
			want := 0
			if !firstInvalid {
				want = 1
			}
			require.Equal(t, want, writes)
		})
	}
}

func TestFeature20261108TerraProtocolsRejectBeforeUpstream(t *testing.T) {
	for _, protocol := range []string{"responses", "chat", "raw", "messages"} {
		for _, field := range []string{`"reasoning":{"effort":"minimal"}`, `"reasoning_effort":"minimal"`, `"output_config":{"effort":"minimal"}`} {
			t.Run(protocol+field, func(t *testing.T) {
				body := `{"model":"public","messages":[{"role":"user","content":"hi"}],"input":"hi","max_tokens":100,` + field + `}`
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"public": "gpt-6.1-terra"}}}
				svc := &OpenAIGatewayService{cfg: &config.Config{}}
				var err error
				switch protocol {
				case "responses":
					_, err = svc.Forward(context.Background(), c, account, []byte(body))
				case "chat":
					_, err = svc.forwardAsChatCompletions(context.Background(), c, account, []byte(body), "", "", false)
				case "raw":
					_, err = svc.forwardAsRawChatCompletions(context.Background(), c, account, []byte(body), "")
				case "messages":
					_, err = svc.ForwardAsAnthropic(context.Background(), c, account, []byte(body), "", "")
				}
				if err == nil || !strings.Contains(err.Error(), "reasoning effort") || recorder.Code != 400 {
					t.Fatalf("%v status=%d body=%s", err, recorder.Code, recorder.Body.String())
				}
			})
		}
	}
}

func TestFeature20261108TerraMappedValidationAndManifest(t *testing.T) {
	for _, body := range []string{`{"model":"public","reasoning":{"effort":"minimal"}}`, `{"model":"public","reasoning_effort":"minimal"}`, `{"model":"public","output_config":{"effort":"ultra"}}`, `{"model":"gpt_6.1_terra-minimal"}`} {
		if err := validateGPT61TerraCompatRequest([]byte(body), "gpt-6.1-terra"); err == nil {
			t.Fatal(body)
		}
		if err := validateGPT61TerraCompatRequest([]byte(body), "gpt-6.1-sol"); err != nil {
			t.Fatal(err)
		}
	}
	for _, effort := range []string{"none", "max"} {
		req := &apicompat.AnthropicRequest{Model: "gpt-6.1-terra-" + effort}
		applyOpenAICompatModelNormalization(req)
		if req.Model != "gpt-6.1-terra" || req.OutputConfig == nil || req.OutputConfig.Effort != effort {
			t.Fatalf("%#v", req)
		}
	}
	body, err := adjustAPIKeyCodexModelsManifest([]byte(`{"models":[{"slug":"gpt-6.1-terra","context_window":null,"model_messages":null,"default_reasoning_level":"high"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Models []map[string]any `json:"models"`
	}
	if err = json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	m := envelope.Models[0]
	if m["context_window"] != nil || m["model_messages"] != nil || m["default_reasoning_level"] != "high" || m["max_context_window"] != float64(872000) || m["use_responses_lite"] != false {
		t.Fatal(m)
	}
	if rejectTerraChatOnlyTools([]byte(`{"tools":[{"type":"function"}]}`), "gpt-6.1-terra") == nil {
		t.Fatal("tools dropped")
	}
}

// This probe deliberately uses only pre-feature interfaces, so its baseline
// failures demonstrate missing behavior rather than missing new symbols.
func TestFeature20261108TerraLegacyInterfaces(t *testing.T) {
	for _, model := range []string{"gpt-6.1-terra", "openai/gpt_6.1_terra-max", "gpt-6.1-terra-none", "gpt-6.1-terra-openai-compact"} {
		if got := normalizeKnownOpenAICodexModel(model); got != "gpt-6.1-terra" {
			t.Errorf("normalize %q = %q, want Terra", model, got)
		}
	}
	for _, model := range []string{"gpt-6.1-terra-unknown", "gpt-6.1-terra-2026-10-27", "gpt-6.1-terra-pro"} {
		if got := normalizeKnownOpenAICodexModel(model); got != "" {
			t.Errorf("unknown %q inherits %q", model, got)
		}
	}
	for _, effort := range []string{"none", "low", "medium", "high", "xhigh", "max"} {
		if got := normalizeOpenAIReasoningEffortForModel(effort, "gpt-6.1-terra"); got != effort {
			t.Errorf("effort %q = %q", effort, got)
		}
	}
	if !shouldAutoInjectPromptCacheKeyForCompat("gpt-6.1-terra") {
		t.Error("Terra cache identity missing")
	}
}
