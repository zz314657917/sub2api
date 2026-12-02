package middleware

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestVideoRetailReadOnlyAuthHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(3)
	repo := &upstreamFiveAuthRepository{lookup: func(_ context.Context, key string) (*service.APIKey, error) {
		switch key {
		case "storage-failure":
			return nil, errors.New("private database error")
		case "missing", "studio-secret":
			return nil, service.ErrAPIKeyNotFound
		}
		status := service.StatusAPIKeyQuotaExhausted
		if key == "disabled" {
			status = "disabled"
		}
		u := &service.User{ID: 7, Status: service.StatusActive, Balance: 0}
		if key == "inactive-user" {
			u.Status = "disabled"
		}
		k := &service.APIKey{ID: 8, UserID: 7, User: u, GroupID: &groupID, Status: status}
		if key == "ip-denied" {
			k.IPWhitelist = []string{"192.0.2.20"}
		}
		return k, nil
	}}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	auth := apiKeyAuthWithSubscription(service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg), nil, cfg)
	r := gin.New()
	for _, path := range []string{VideoRetailPricesPath, VideoRetailReceiptPath} {
		r.GET(path, auth, func(c *gin.Context) {
			k, ok := GetAPIKeyFromContext(c)
			require.True(t, ok)
			require.EqualValues(t, 8, k.ID)
			require.Nil(t, k.Group)
			c.Status(200)
		})
	}
	for _, tc := range []struct {
		path, method, bearer, alternative string
		code                              int
	}{
		{VideoRetailPricesPath, "GET", "original-key", "", 200},
		{"/v1/sub2api/video/3zapi/tasks/task-1/receipt", "GET", "original-key", "", 200},
		{"/v1/sub2api/video/3zapi_v2/tasks/mcp-1/receipt", "GET", "original-key", "", 200},
		{"/v1/sub2api/video/3zapi/tasks/task-1/receipt", "GET", "", "original-key", 401},
		{"/v1/sub2api/video/3zapi_v2/tasks/mcp-1/receipt", "GET", "disabled", "", 401},
		{VideoRetailPricesPath, "GET", "", "original-key", 401},
		{VideoRetailPricesPath, "GET", "studio-secret", "", 401},
		{VideoRetailPricesPath + "?key=original-key", "GET", "original-key", "", 400},
		{VideoRetailPricesPath, "GET", "disabled", "", 401},
		{VideoRetailPricesPath, "GET", "inactive-user", "", 401},
		{VideoRetailPricesPath, "GET", "ip-denied", "", 403},
		{VideoRetailPricesPath, "GET", "storage-failure", "", 503},
		{VideoRetailPricesPath, "POST", "original-key", "", 404},
		{"/v1/sub2api/video/ark/tasks/task-1/receipt/extra", "GET", "original-key", "", 404},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+tc.bearer)
		}
		if tc.alternative != "" {
			req.Header.Set("x-api-key", tc.alternative)
		}
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)
		require.Equal(t, tc.code, resp.Code, "%s %s: %s", tc.bearer, tc.path, resp.Body.String())
		if tc.code != 404 {
			require.Equal(t, "no-store", resp.Header().Get("Cache-Control"))
		}
		require.NotContains(t, resp.Body.String(), "private database error")
	}
}
