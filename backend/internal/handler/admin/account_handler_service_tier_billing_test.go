package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type tierBillingAdminStub struct{ *stubAdminService }

func (s *tierBillingAdminStub) GetAccount(context.Context, int64) (*service.Account, error) {
	return &service.Account{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth}, nil
}

func TestServiceTierBillingHandlerRejectsBeforeWrites(t *testing.T) {
	svc := &tierBillingAdminStub{newStubAdminService()}
	h := &AccountHandler{adminService: svc}
	r := gin.New()
	r.POST("/create", h.Create)
	r.POST("/batch", h.BatchCreate)
	r.POST("/import", h.ImportCodexSession)
	r.POST("/oauth/:id", h.ApplyOAuthCredentials)
	const bad = `{"name":"bad","platform":"openai","type":"apikey","credentials":{},"extra":{"openai_ignore_default_service_tier_downgrade":"true"}}`
	for path, body := range map[string]string{
		"/create":  bad,
		"/batch":   `{"accounts":[{"name":"ok","platform":"openai","type":"apikey","credentials":{}},` + bad + `]}`,
		"/import":  `{"content":"mock","extra":{"openai_ignore_default_service_tier_downgrade":1}}`,
		"/oauth/1": `{"type":"oauth","credentials":{"access_token":"mock"},"extra":{"openai_ignore_default_service_tier_downgrade":true}}`,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		require.Equal(t, http.StatusBadRequest, rec.Code, path)
		require.Contains(t, rec.Body.String(), service.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey, path)
	}
	require.Empty(t, svc.createdAccounts)
	require.Empty(t, svc.updatedAccounts)
	require.Empty(t, svc.extraUpdates)
}
