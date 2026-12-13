package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	wsSeed          = `{"type":"response.create","model":"gpt-5.1","store":false,"input":[{"type":"input_text","text":"seed"}]}`
	wsExternalSeed  = `{"type":"response.create","model":"gpt-5.1","store":true,"previous_response_id":"resp_external","input":[{"type":"input_text","text":"delta"}]}`
	wsDelta         = `{"type":"response.create","model":"gpt-5.1","store":false,"previous_response_id":"resp_seed","input":[{"type":"input_text","text":"follow-up"}]}`
	wsToolOutput    = `{"type":"response.create","model":"gpt-5.1","store":false,"previous_response_id":"resp_seed","input":[{"type":"function_call_output","call_id":"call_1","output":"ok"}]}`
	wsSeedDone      = `{"type":"response.completed","response":{"id":"resp_seed"}}`
	wsAssistantDone = `{"type":"response.completed","response":{"id":"resp_seed","output":[{"type":"message","role":"assistant","id":"msg_1","content":[{"type":"output_text","text":"PLUM"}]}]}}`
	wsToolDone      = `{"type":"response.completed","response":{"id":"resp_seed","output":[{"type":"function_call","call_id":"call_1","name":"lookup","arguments":"{}"}]}}`
	wsComplete      = `{"type":"response.completed","response":{"id":"resp_ok"}}`
	wsPrevError     = `{"type":"error","error":{"code":"previous_response_not_found","message":"Previous response not found."}}`
)

type wsReplayTestSession struct {
	client    *coderws.Conn
	serverErr chan error
	terminals chan string
	dialer    *openAIWSQueueDialer
}

func wsReplayEvents(frames ...string) [][]byte {
	var events [][]byte
	for _, frame := range frames {
		events = append(events, []byte(frame))
	}
	return events
}

func startWSReplaySession(t *testing.T, accountType string, conns ...openAIWSClientConn) *wsReplayTestSession {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	ws := &cfg.Gateway.OpenAIWS
	ws.Enabled, ws.APIKeyEnabled, ws.OAuthEnabled, ws.ResponsesWebsocketsV2 = true, true, true, true
	ws.IngressPreviousResponseRecoveryEnabled = true
	ws.MaxConnsPerAccount, ws.MaxIdlePerAccount, ws.QueueLimitPerConn = 2, 2, 8
	ws.DialTimeoutSeconds, ws.ReadTimeoutSeconds, ws.WriteTimeoutSeconds = 3, 3, 3
	st := &wsReplayTestSession{serverErr: make(chan error, 1), terminals: make(chan string, 8), dialer: &openAIWSQueueDialer{conns: conns}}
	pool := newOpenAIWSConnPool(cfg)
	pool.setClientDialerForTest(st.dialer)
	t.Cleanup(pool.Close)
	svc := &OpenAIGatewayService{cfg: cfg, cache: &stubGatewayCache{}, httpUpstream: &httpUpstreamRecorder{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(), openaiWSPool: pool}
	account := &Account{ID: 211, Platform: PlatformOpenAI, Type: accountType, Status: StatusActive, Schedulable: true, Concurrency: 1, Extra: map[string]any{"responses_websockets_v2_enabled": true}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := coderws.Accept(w, r, nil)
		if err != nil {
			st.serverErr <- err
			return
		}
		defer conn.CloseNow()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = r
		_, first, err := conn.Read(r.Context())
		if err == nil {
			err = svc.ProxyResponsesWebSocketFromClient(r.Context(), c, conn, account, "sk-test", first, &OpenAIWSIngressHooks{AfterTurn: func(_ int, result *OpenAIForwardResult, _ error) {
				if result != nil {
					st.terminals <- result.UpstreamTerminalEvent
				}
			}})
		}
		st.serverErr <- err
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	require.NoError(t, err)
	st.client = client
	t.Cleanup(func() { _ = client.CloseNow() })
	return st
}

func (st *wsReplayTestSession) send(t *testing.T, payload string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, st.client.Write(ctx, coderws.MessageText, []byte(payload)))
}
func (st *wsReplayTestSession) read(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, msg, err := st.client.Read(ctx)
	require.NoError(t, err)
	return string(msg)
}
func (st *wsReplayTestSession) terminal(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-st.terminals:
		require.Equal(t, want, got)
	case <-time.After(2 * time.Second):
		t.Fatal("turn did not finish before the upstream read timeout")
	}
}
func (st *wsReplayTestSession) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-st.serverErr:
		return err
	case <-time.After(4 * time.Second):
		t.Fatal("ingress did not exit")
		return nil
	}
}
func (st *wsReplayTestSession) close(t *testing.T) {
	t.Helper()
	require.NoError(t, st.client.Close(coderws.StatusNormalClosure, "done"))
	require.NoError(t, st.wait(t))
}

type wsReplayTestTurn struct {
	payload string
	events  []string
}

func TestOpenAIGatewayService_ProxyResponsesWebSocketFromClient_PreviousResponseNotFoundFailLoud(t *testing.T) {
	changed := strings.Replace(wsDelta, `"input":`, `"instructions":"changed","input":`, 1)
	partial := `{"type":"response.output_text.delta","item_id":"msg_1","delta":"partial"}`
	for _, tc := range []struct {
		name  string
		turns []wsReplayTestTurn
	}{
		{"external_seed", []wsReplayTestTurn{{wsExternalSeed, []string{wsPrevError}}}},
		{"external_parent_after_full_turn", []wsReplayTestTurn{{wsSeed, []string{wsSeedDone}}, {strings.Replace(wsDelta, "resp_seed", "resp_external", 1), []string{wsPrevError}}}},
		{"external_chain_strict_eval", []wsReplayTestTurn{{wsExternalSeed, []string{wsSeedDone}}, {changed, []string{wsPrevError}}}},
		{"omitted_assistant_strict_eval", []wsReplayTestTurn{{wsSeed, []string{wsAssistantDone}}, {changed, []string{wsPrevError}}}},
		{"streamed_but_not_retained", []wsReplayTestTurn{{wsSeed, []string{partial, wsSeedDone}}, {wsDelta, []string{wsPrevError}}}},
		{"streamed_assistant_missing_from_tool_only_terminal", []wsReplayTestTurn{{wsSeed, []string{partial, wsToolDone}}, {wsDelta, []string{wsPrevError}}}},
		{"unpaired_call_removed_from_replay", []wsReplayTestTurn{{wsSeed, []string{wsToolDone}}, {wsDelta, []string{wsPrevError}}}},
		{"current_tool_output", []wsReplayTestTurn{{wsSeed, []string{wsToolDone}}, {wsToolOutput, []string{wsPrevError}}}},
		{"earlier_tool_output", []wsReplayTestTurn{{wsSeed, []string{wsToolDone}}, {wsToolOutput, []string{wsComplete}}, {strings.Replace(wsDelta, "resp_seed", "resp_ok", 1), []string{wsPrevError}}}},
		{"already_wrote_downstream", []wsReplayTestTurn{{wsSeed, []string{wsSeedDone}}, {wsDelta, []string{`{"type":"response.created","response":{"id":"resp_started"}}`, wsPrevError}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var frames []string
			for _, turn := range tc.turns {
				frames = append(frames, turn.events...)
			}
			first := &openAIWSCaptureConn{events: wsReplayEvents(append(frames, wsComplete)...)}
			st := startWSReplaySession(t, AccountTypeAPIKey, first)
			for _, turn := range tc.turns {
				st.send(t, turn.payload)
				for _, frame := range turn.events {
					require.JSONEq(t, frame, st.read(t))
				}
				st.terminal(t, gjson.Get(turn.events[len(turn.events)-1], "type").String())
			}
			// A bare error releases this turn without waiting for another upstream frame.
			st.send(t, wsSeed)
			require.JSONEq(t, wsComplete, st.read(t))
			st.terminal(t, "response.completed")
			st.close(t)
			require.Equal(t, 1, st.dialer.DialCount())
			require.Len(t, first.writes, len(tc.turns)+1)
			for i, turn := range tc.turns {
				require.Equal(t, gjson.Get(turn.payload, "previous_response_id").String(), gjson.Get(requestToJSONString(first.writes[i]), "previous_response_id").String())
			}
			require.False(t, gjson.Get(requestToJSONString(first.writes[len(tc.turns)]), "previous_response_id").Exists())
		})
	}
}

func TestOpenAIGatewayService_ProxyResponsesWebSocketFromClient_PreviousResponseNotFoundReplaysAssistant(t *testing.T) {
	delta := `{"type":"response.output_text.delta","item_id":"msg_1","delta":"PLUM"}`
	done := `{"type":"response.output_item.done","item":` + gjson.Get(wsAssistantDone, "response.output.0").Raw + `}`
	first := &openAIWSCaptureConn{events: wsReplayEvents(delta, done, wsAssistantDone, wsPrevError)}
	second := &openAIWSCaptureConn{events: wsReplayEvents(wsComplete)}
	st := startWSReplaySession(t, AccountTypeOAuth, first, second)
	st.send(t, wsSeed)
	require.JSONEq(t, delta, st.read(t))
	require.JSONEq(t, done, st.read(t))
	require.JSONEq(t, wsAssistantDone, st.read(t))
	st.send(t, wsDelta)
	require.JSONEq(t, wsComplete, st.read(t))
	st.close(t)
	require.Equal(t, 2, st.dialer.DialCount())
	require.Len(t, second.writes, 1)
	full := requestToJSONString(second.writes[0])
	require.False(t, gjson.Get(full, "previous_response_id").Exists())
	require.Len(t, gjson.Get(full, "input").Array(), 3)
	require.Equal(t, "seed", gjson.Get(full, "input.0.text").String())
	require.Equal(t, "assistant", gjson.Get(full, "input.1.role").String())
	require.Equal(t, "PLUM", gjson.Get(full, "input.1.content.0.text").String())
	require.Equal(t, "follow-up", gjson.Get(full, "input.2.text").String())
}

func TestOpenAIGatewayService_ProxyResponsesWebSocketFromClient_PreflightReplayCompleteness(t *testing.T) {
	prev := openAIWSIngressPreflightPingIdle
	openAIWSIngressPreflightPingIdle = 0
	defer func() { openAIWSIngressPreflightPingIdle = prev }()
	for _, tc := range []struct {
		name, seed, done, delta string
		allow                   bool
	}{{"external_chain", wsExternalSeed, wsSeedDone, wsDelta, false}, {"omitted_assistant", wsSeed, wsAssistantDone, wsDelta, false}, {"paired_tool", wsSeed, wsToolDone, wsToolOutput, true}} {
		t.Run(tc.name, func(t *testing.T) {
			first := &openAIWSPreflightFailConn{events: wsReplayEvents(tc.done)}
			second := &openAIWSCaptureConn{events: wsReplayEvents(wsComplete)}
			st := startWSReplaySession(t, AccountTypeAPIKey, first, second)
			st.send(t, tc.seed)
			require.JSONEq(t, tc.done, st.read(t))
			st.send(t, tc.delta)
			if !tc.allow {
				var closeErr *OpenAIWSClientCloseError
				require.ErrorAs(t, st.wait(t), &closeErr)
				require.Equal(t, coderws.StatusPolicyViolation, closeErr.StatusCode())
				require.Equal(t, 1, st.dialer.DialCount())
				require.Empty(t, second.writes)
				return
			}
			require.JSONEq(t, wsComplete, st.read(t))
			st.close(t)
			require.Len(t, second.writes, 1)
			full := requestToJSONString(second.writes[0])
			require.False(t, gjson.Get(full, "previous_response_id").Exists())
			require.Len(t, gjson.Get(full, "input").Array(), 3)
			require.Equal(t, "function_call", gjson.Get(full, "input.1.type").String())
			require.Equal(t, "function_call_output", gjson.Get(full, "input.2.type").String())
			require.Equal(t, "call_1", gjson.Get(full, "input.1.call_id").String())
			require.Equal(t, "call_1", gjson.Get(full, "input.2.call_id").String())
		})
	}
}
