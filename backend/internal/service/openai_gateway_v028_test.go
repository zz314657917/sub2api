package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type v028PanickingSSEBody struct {
	data   string
	closed int
}

func (b *v028PanickingSSEBody) Read(dst []byte) (int, error) {
	if len(b.data) == 0 {
		panic("simulated read failure")
	}
	n := copy(dst, b.data)
	b.data = b.data[n:]
	return n, nil
}

func (b *v028PanickingSSEBody) Close() error { b.closed++; return nil }

func TestOpenAIV028SSEReaderPanic(t *testing.T) {
	const terminal = `{"type":"response.completed","response":{"id":"resp_panic","usage":{"input_tokens":9,"output_tokens":4}}}`
	const delta = `{"type":"response.output_text.delta","delta":"hello"}`
	for _, mode := range []string{"ordinary", "passthrough"} {
		for _, tc := range []struct {
			name, event string
			terminal    bool
		}{
			{name: "before output"},
			{name: "after delta", event: delta},
			{name: "after terminal", event: terminal, terminal: true},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				svc := &OpenAIGatewayService{cfg: &config.Config{}}
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
				body := &v028PanickingSSEBody{}
				if tc.event != "" {
					// Omit the final LF so the reader has to attempt another Read before reporting the panic.
					body.data = "data: " + tc.event + "\n"
				}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}
				var usage *OpenAIUsage
				var err error
				if mode == "passthrough" {
					result, readErr := svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.4", "gpt-5.4")
					require.NotNil(t, result)
					usage, err = result.usage, readErr
				} else {
					result, readErr := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.4", "gpt-5.4")
					require.NotNil(t, result)
					usage, err = result.usage, readErr
				}
				if tc.terminal {
					require.NoError(t, err)
					require.Equal(t, 9, usage.InputTokens)
					require.Equal(t, 4, usage.OutputTokens)
				} else {
					require.ErrorIs(t, err, ErrOpenAISSEReaderPanic)
					var failover *UpstreamFailoverError
					require.NotErrorAs(t, err, &failover)
					require.Zero(t, usage.InputTokens)
				}
				if tc.event != "" {
					eventType := gjson.Get(tc.event, "type").String()
					require.Equal(t, 1, strings.Count(rec.Body.String(), eventType))
				} else {
					require.Empty(t, rec.Body.String())
				}
				require.NotContains(t, rec.Body.String(), `"type":"error"`)
				require.NoError(t, resp.Body.Close())
				require.Equal(t, 1, body.closed)
			})
		}
	}
}

func TestOpenAIV028NonStreamWithSSEHeader(t *testing.T) {
	const complete = `{"id":"resp_test","model":"gpt-5.4","output":[{"type":"message","content":[{"type":"output_text","text":"data: event: quoted"}]}],"usage":{"input_tokens":9,"output_tokens":4}}`
	const noUsage = `{"id":"resp_legacy","output":[]}`
	for _, mode := range []string{"ordinary", "passthrough"} {
		for _, tc := range []struct {
			name, body, contentType string
			input                   int
		}{
			{"mislabelled JSON", complete, "application/json", 9},
			{"legacy JSON without usage", noUsage, "text/event-stream", 0},
			{"real SSE", "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":" + complete + "}\n\n", "application/json", 9},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				svc := &OpenAIGatewayService{cfg: &config.Config{}}
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(tc.body))}
				var usage *OpenAIUsage
				if mode == "passthrough" {
					result, err := svc.handleNonStreamingResponsePassthrough(c.Request.Context(), resp, c, account, "gpt-5.4", "gpt-5.4")
					require.NoError(t, err)
					usage = result.usage
				} else {
					result, err := svc.handleNonStreamingResponse(c.Request.Context(), resp, c, account, "gpt-5.4", "gpt-5.4")
					require.NoError(t, err)
					usage = result.usage
				}
				require.Equal(t, tc.input, usage.InputTokens)
				require.Contains(t, rec.Result().Header.Get("Content-Type"), tc.contentType)
				if tc.input > 0 {
					require.Equal(t, 4, usage.OutputTokens)
					require.JSONEq(t, complete, rec.Body.String())
				} else {
					require.Equal(t, noUsage, rec.Body.String())
				}
			})
		}
	}
}

func TestOpenAIV028MiniMaxM4BillingPrecedence(t *testing.T) {
	svc := newTestBillingService()
	for _, model := range []string{"vendor/MiniMax-M4", "claude-router/MiniMax-M4"} {
		t.Run(model, func(t *testing.T) {
			p, err := svc.GetModelPricing(model)
			require.NoError(t, err)
			require.Equal(t, 0.80e-6, p.InputPricePerToken)
			require.Equal(t, 3.10e-6, p.OutputPricePerToken)
			require.Equal(t, 0.05e-6, p.CacheReadPricePerToken)
		})
	}
	for _, model := range []string{"minimax-m40", "minimax-m4-preview", "minimax-m4/other"} {
		require.Nil(t, svc.getFallbackPricing(model))
		require.Equal(t, "xhigh", normalizeOpenAIReasoningEffortForModel("max", model))
	}
	require.Equal(t, "max", normalizeOpenAIReasoningEffortForModel("MAX", "vendor/MiniMax-M4"))
	svc.pricingService = &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"minimax-m4": {InputCostPerToken: 2e-6, OutputCostPerToken: 7e-6, CacheReadInputTokenCost: 0.2e-6},
	}}
	p, err := svc.GetModelPricing("minimax-m4")
	require.NoError(t, err)
	require.Equal(t, 2e-6, p.InputPricePerToken)
	require.Equal(t, 7e-6, p.OutputPricePerToken)
	p, err = svc.GetModelPricingWithChannel("minimax-m4", &ChannelModelPricing{InputPrice: testPtrFloat64(0), OutputPrice: testPtrFloat64(5e-6), CacheReadPrice: testPtrFloat64(0)})
	require.NoError(t, err)
	require.Zero(t, p.InputPricePerToken)
	require.Equal(t, 5e-6, p.OutputPricePerToken)
	require.Zero(t, p.CacheReadPricePerToken)
}

func TestOpenAIV028MiniMaxM4RecordsWireEffortAndCosts(t *testing.T) {
	const body = `{"model":"MiniMax-M4","input":"hello","stream":true,"reasoning":{"effort":"max"}}`
	const completed = `{"type":"response.completed","response":{"id":"resp_m4","model":"MiniMax-M4","status":"completed","output":[],"usage":{"input_tokens":1200,"input_tokens_details":{"cached_tokens":800},"output_tokens":300}}}`
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + completed + "\n\n"))}}
	usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.cfg.Default.RateMultiplier = 1
	svc.httpUpstream = upstream
	account := &Account{ID: 1, Platform: PlatformMiniMax, Type: AccountTypeAPIKey, Credentials: map[string]any{"account_mode": AccountModePayG, "api_protocol": APIProtocolResponses, "api_key": "test-key"}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	ctx := c.Request.Context()
	result, err := svc.Forward(ctx, c, account, []byte(body))
	require.NoError(t, err)
	require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
	require.NoError(t, svc.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: result, Account: account, User: &User{ID: 21}, APIKey: &APIKey{ID: 22, Group: &Group{Platform: PlatformMiniMax, RateMultiplier: 1}}}))
	log := usageRepo.lastLog
	require.NotNil(t, log)
	require.NotNil(t, log.ReasoningEffort)
	require.Equal(t, "max", *log.ReasoningEffort)
	require.Equal(t, 400, log.InputTokens)
	require.Equal(t, 300, log.OutputTokens)
	require.Equal(t, 800, log.CacheReadTokens)
	require.InDelta(t, 0.00032, log.InputCost, 1e-12)
	require.InDelta(t, 0.00093, log.OutputCost, 1e-12)
	require.InDelta(t, 0.00004, log.CacheReadCost, 1e-12)
	require.InDelta(t, 0.00129, billingRepo.lastCmd.BalanceCost, 1e-12)
}
