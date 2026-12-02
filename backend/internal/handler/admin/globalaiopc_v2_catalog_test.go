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

type v2CatalogAdminStub struct {
	stubAdminService
	a      *service.Account
	writes int
}

func (s *v2CatalogAdminStub) GetAccount(context.Context, int64) (*service.Account, error) {
	return s.a, nil
}
func (s *v2CatalogAdminStub) UpdateAccountExtra(_ context.Context, _ int64, update map[string]any) error {
	s.writes++
	for k, v := range update {
		s.a.Extra[k] = v
	}
	return nil
}
func TestGlobalAIOPCV2CatalogAdminRule(t *testing.T) {
	a := &service.Account{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true}, Credentials: map[string]any{"api_key": "fake", "base_url": "https://mock.test"}}
	sku := service.GlobalAIOPCV2SKU{SKU: "s", Revision: "snapshot", ModelKey: "M", Configured: true, UnitPrice: "3", BillingUnit: "TIME_BASED"}
	for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(a, []service.GlobalAIOPCV2SKU{sku}) {
		a.Extra[k] = v
	}
	stub := &v2CatalogAdminStub{a: a}
	h := &AccountHandler{adminService: stub}
	r := gin.New()
	r.PUT("/:id", h.SaveGlobalAIOPCV2Rule)
	r.GET("/:id", h.GetGlobalAIOPCV2Catalog)
	call := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/1", strings.NewReader(body)))
		return w
	}
	valid := `{"sku":"s","sku_revision":"snapshot","mode":"cost_multiplier","credit_rate":"0.1","max_credits":"20","cost_multiplier":"1.5","confirmed":true}`
	for _, bad := range []string{strings.Replace(valid, `"snapshot"`, `"old"`, 1), strings.Replace(valid, `,"confirmed":true`, "", 1), strings.Replace(valid, `"0.1"`, `0.1`, 1), strings.Replace(valid, `"1.5"`, `"-1"`, 1), strings.Replace(valid, `"20"`, `"0"`, 1), strings.Replace(valid, `"confirmed":true`, `"confirmed":"true"`, 1)} {
		require.Equal(t, http.StatusBadRequest, call("PUT", bad).Code)
		require.Zero(t, stub.writes)
	}
	require.Equal(t, http.StatusOK, call("PUT", valid).Code)
	got := call("GET", "")
	require.Equal(t, http.StatusOK, got.Code)
	require.Contains(t, got.Body.String(), `"cost_multiplier":"1.5"`)
	require.Equal(t, 1, stub.writes)
	a.OwnerUserID = new(int64)
	require.Equal(t, http.StatusBadRequest, call("PUT", valid).Code)
	require.Equal(t, 1, stub.writes)
}
