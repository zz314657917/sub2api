//go:build unit

package routes

import (
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestManagedUSDTAdminOnly(t *testing.T) {
	db, err := sql.Open("sqlite", "file:usdt_managed_admin?mode=memory&cache=shared")
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	defer client.Close()
	router := gin.New()
	audit := 0
	h := admin.NewPaymentHandler(nil, service.NewPaymentConfigService(client, nil, nil))
	RegisterPaymentRoutes(router.Group("/api/v1"), nil, nil, h, func(c *gin.Context) { c.Next() }, func(c *gin.Context) {
		if c.GetHeader("Test-Admin") == "" {
			c.AbortWithStatus(403)
		}
	}, func(c *gin.Context) { audit++; c.Next() }, nil)
	for _, tc := range []struct {
		method, body string
		admin        bool
		code         int
	}{
		{"GET", "", false, 403}, {"PUT", "{}", false, 403}, {"GET", "", true, 200}, {"PUT", `{"revision":"0","enabled":false}`, true, 200}, {"PUT", `{"revision":"0","enabled":false,"address":"anything"}`, true, 400}, {"PUT", `{"revision":"0","enabled":true,"apiToken":"forbidden"}`, true, 400},
	} {
		req := httptest.NewRequest(tc.method, "/api/v1/admin/payment/usdt-managed", strings.NewReader(tc.body))
		if tc.admin {
			req.Header.Set("Test-Admin", "yes")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, tc.code, w.Code)
		require.NotContains(t, w.Body.String(), "forbidden")
	}
	require.Equal(t, 4, audit)
}
