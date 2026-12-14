package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminSeedancePricingPolicyRouteBoundary(t *testing.T) {
	router := gin.New()
	RegisterAdminRoutes(router.Group("/api/v1"), &handler.Handlers{Admin: &handler.AdminHandlers{}},
		func(c *gin.Context) { c.AbortWithStatus(http.StatusForbidden) },
		func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() })
	for _, action := range []string{"preview", "confirm"} {
		path := "/accounts/42/globalaiopc-v2/official/" + action
		for prefix, status := range map[string]int{"/api/v1/admin": http.StatusForbidden, "/api/v1": http.StatusNotFound} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, prefix+path, nil))
			require.Equal(t, status, rec.Code, prefix+path)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		for path, status := range map[string]int{
			"/api/v1/admin/globalaiopc-v2/seedance-pricing": http.StatusForbidden,
			"/api/v1/globalaiopc-v2/seedance-pricing":       http.StatusNotFound,
		} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			require.Equal(t, status, rec.Code, method+" "+path)
		}
	}
}
