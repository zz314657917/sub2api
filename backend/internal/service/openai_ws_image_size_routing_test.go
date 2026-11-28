package service

import (
	"context"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/config"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFeature20261108ImageSizeWSFirstAndLaterFrames(t *testing.T) {
	for _, firstInvalid := range []bool{true, false} {
		t.Run(fmt.Sprint(firstInvalid), func(t *testing.T) {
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
			capture := &openAIWSCaptureConn{events: [][]byte{[]byte(`{"type":"response.completed","response":{"id":"resp_size","model":"gpt-5","status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`)}}
			pool := newOpenAIWSConnPool(cfg)
			pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: capture})
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: &httpUpstreamRecorder{}, cache: &stubGatewayCache{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(), openaiWSPool: pool}
			account := &Account{ID: 26, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Credentials: map[string]any{"api_key": "fake-size-key"}, Extra: map[string]any{"responses_websockets_v2_enabled": true, AccountExtraOpenAIImageSizeTiers: []string{"1K"}}}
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
				_, first, err := conn.Read(ctx)
				if err != nil {
					errs <- err
					return
				}
				errs <- svc.ProxyResponsesWebSocketFromClient(ctx, c, conn, account, "fake-size-key", first, nil)
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
			require.NoError(t, err)
			defer client.CloseNow()
			if !firstInvalid {
				require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5","tools":[{"type":"image_generation","size":"1024x1024"}],"input":"cat"}`)))
				_, _, err = client.Read(ctx)
				require.NoError(t, err)
			}
			require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5","tools":[{"type":"image_generation","size":"1024x1024"},{"type":"image_generation","size":"2049x1024"}],"input":"cat"}`)))
			select {
			case err = <-errs:
				require.ErrorContains(t, err, "image size")
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			capture.mu.Lock()
			writes := len(capture.writes)
			capture.mu.Unlock()
			want := 0
			if !firstInvalid {
				want = 1
			}
			require.Equal(t, want, writes)
			require.EqualValues(t, 26, account.ID)
		})
	}
}
