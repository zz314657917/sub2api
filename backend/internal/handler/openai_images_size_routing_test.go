package handler

import (
	"bytes"
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type featureSizeHandlerRepo struct {
	openAIWSFailoverHandlerAccountRepoStub
}

func (r *featureSizeHandlerRepo) ListByPlatform(context.Context, string) ([]service.Account, error) {
	return r.accounts, nil
}
func (r *featureSizeHandlerRepo) ListAllByGroup(context.Context, int64) ([]service.Account, error) {
	return r.accounts, nil
}
func featureSizeHandler(t *testing.T) (*OpenAIGatewayHandler, *featureSizeHandlerRepo, *retryHandlerUpstream) {
	t.Helper()
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	repo := &featureSizeHandlerRepo{openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{100}, Credentials: map[string]any{"api_key": "fake-size-handler-key", "base_url": "http://127.0.0.1:1"}, Extra: map[string]any{service.AccountExtraOpenAIImageSizeTiers: []string{"1K"}}}}}}
	up := &retryHandlerUpstream{respond: func(*http.Request, int64, int) *http.Response {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(`{"data":[{"b64_json":"YQ=="}]}`))}
	}}
	concurrency := service.NewConcurrencyService(nil)
	billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg)
	t.Cleanup(billing.Stop)
	gateway := service.NewOpenAIGatewayService(repo, &openAIWSUsageHandlerUsageLogRepoStub{}, nil, nil, nil, nil, nil, cfg, nil, concurrency, service.NewBillingService(cfg, nil), nil, billing, up, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	h := &OpenAIGatewayHandler{gatewayService: gateway, billingCacheService: billing, apiKeyService: &service.APIKeyService{}, concurrencyHelper: NewConcurrencyHelper(concurrency, SSEPingFormatNone, time.Second), cfg: cfg, imageLimiter: &imageConcurrencyLimiter{}}
	return h, repo, up
}
func featureSizeHandlerContext(path, ct string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", path, bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", ct)
	group := int64(100)
	c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 1, UserID: 7, GroupID: &group, User: &service.User{ID: 7, Status: service.StatusActive}, Group: &service.Group{ID: group, Platform: service.PlatformOpenAI, Status: service.StatusActive, AllowImageGeneration: true}})
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7, Concurrency: 0})
	return c, rec
}
func TestFeature20261108ImageSizeHTTPJSONMultipart(t *testing.T) {
	for _, path := range []string{"/v1/images/generations", "/v1/images/edits"} {
		for _, mp := range []bool{false, true} {
			h, _, up := featureSizeHandler(t)
			body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"cat","size":"2048x1024","images":[{"image_url":"https://example.test/image.png"}]}`)
			ct := "application/json"
			if mp {
				var b bytes.Buffer
				w := multipart.NewWriter(&b)
				for k, v := range map[string]string{"model": "gpt-image-2.6-flare", "prompt": "cat", "size": "2048x1024"} {
					require.NoError(t, w.WriteField(k, v))
				}
				if path == "/v1/images/edits" {
					p, e := w.CreateFormFile("image", "a.png")
					require.NoError(t, e)
					_, e = p.Write([]byte("image"))
					require.NoError(t, e)
				}
				require.NoError(t, w.Close())
				body = b.Bytes()
				ct = w.FormDataContentType()
			}
			c, rec := featureSizeHandlerContext(path, ct, body)
			h.Images(c)
			require.Equal(t, 400, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "2K tier")
			require.Empty(t, up.ids)
		}
	}
}
func TestFeature20261108ImageSizeResponsesMultipleTools(t *testing.T) {
	h, _, up := featureSizeHandler(t)
	c, rec := featureSizeHandlerContext("/v1/responses", "application/json", []byte(`{"model":"gpt-5","input":"cat","tools":[{"type":"image_generation","size":"1024x1024"},{"type":"image_generation","size":"2048x1024"}]}`))
	h.Responses(c)
	require.Equal(t, 400, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "2K tier")
	require.Empty(t, up.ids)
}
