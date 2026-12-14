package admin

import (
	"context"
	"encoding/json"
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
func TestOfficialSeedanceAdminBatch(t *testing.T) {
	a := &service.Account{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true}, Credentials: map[string]any{"api_key": "local-secret", "base_url": "https://mock.test"}}
	ref := false
	sku := service.GlobalAIOPCV2SKU{SKU: "s", Revision: "rev1", ModelKey: "sd_2.5_discount_v1", ChildModelKey: "sd_2.5_discount_nvid", Configured: true, UnitPrice: "1.5", BillingUnit: "TIME_TOKEN_BASED", Resolution: "720p", HasReferenceVideo: &ref, InputTokenPrice: "44.1", OutputTokenPrice: "44.1"}
	for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(a, []service.GlobalAIOPCV2SKU{sku}) {
		a.Extra[k] = v
	}
	stub := &v2CatalogAdminStub{a: a}
	settings := service.NewSettingService(newTestSettingRepo(), nil)
	h := &AccountHandler{adminService: stub, v2PricingSettings: settings}
	r := gin.New()
	r.POST("/:id/preview", h.PreviewGlobalAIOPCV2Official)
	r.POST("/:id/confirm", h.ConfirmGlobalAIOPCV2Official)
	post := func(action, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/1/"+action, strings.NewReader(body)))
		require.Equal(t, status, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), "local-secret")
		return w.Body.String()
	}
	cat, err := service.ReadGlobalAIOPCV2Catalog(a, nil)
	require.NoError(t, err)
	body := `{"catalog_revision":"` + cat.CatalogRevision + `","items":[{"sku":"s","sku_revision":"rev1","max_credits":"20"}]}`
	auto := strings.Replace(body, `,"max_credits":"20"`, "", 1)
	result := post("preview", auto, http.StatusOK)
	require.Contains(t, result, `"reserve_credits_per_second":"1.5"`)
	require.Contains(t, result, `"max_duration_seconds":30`)
	post("preview", strings.Replace(body, `"20"`, `"5.99"`, 1), http.StatusBadRequest)
	post("confirm", body, http.StatusBadRequest)
	post("preview", body+`{}`, http.StatusBadRequest)
	post("preview", strings.Replace(body, `"sku":`, `"credit_rate":"2","sku":`, 1), http.StatusBadRequest)
	preview := func() string {
		var resp struct {
			Data service.GlobalAIOPCV2OfficialPreview `json:"data"`
		}
		require.NoError(t, json.Unmarshal([]byte(post("preview", body, http.StatusOK)), &resp))
		require.NotEmpty(t, resp.Data.PreviewVersion)
		return strings.Replace(body, `{`, `{"preview_version":"`+resp.Data.PreviewVersion+`",`, 1)
	}
	stale := preview()
	official := "1.20"
	require.NoError(t, settings.UpdateSeedancePricingPolicy(context.Background(), &official, nil))
	post("confirm", stale, http.StatusConflict)
	current := preview()
	post("confirm", strings.Replace(current, `"20"`, `"21"`, 1), http.StatusConflict)
	require.Zero(t, stub.writes)
	require.Contains(t, post("confirm", current, http.StatusOK), `"official_status":"confirmed"`)
	post("confirm", current, http.StatusConflict)
	require.Equal(t, 1, stub.writes)

	const model = "doubao-seedance-2-5-260628"
	enable := body
	body = `{"catalog_revision":"` + cat.CatalogRevision + `","items":[],"disable_skus":[{"sku":"s","sku_revision":"rev1"}]}`
	require.Contains(t, post("preview", body, http.StatusOK), `"disabled_skus":[{"sku":"s","sku_revision":"rev1"}]`)
	stop := preview()
	require.True(t, service.IsGlobalAIOPCV2OfficialSeedanceBound(a, model))
	post("confirm", stop, http.StatusOK)
	require.True(t, service.HasGlobalAIOPCV2OfficialSeedanceRule(a, model))
	require.False(t, service.IsGlobalAIOPCV2OfficialSeedanceBound(a, model))
	body = enable
	post("preview", strings.Replace(body, `"20"`, `"21"`, 1), http.StatusConflict)
	require.Contains(t, post("preview", body, http.StatusOK), `"estimated_unit_price":"52.92"`)
	post("confirm", preview(), http.StatusOK)
	require.True(t, service.IsGlobalAIOPCV2OfficialSeedanceBound(a, model))
	require.Equal(t, 3, stub.writes)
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
	// A form loaded before the policy changed cannot confirm at the old price.
	require.NotContains(t, got.Body.String(), `"auto_max_credits"`)
	sku.ModelKey = "sd_2.5_flash_special"
	sku.PriceDisplay = "3.00 积分/秒"
	for key, v := range service.NewGlobalAIOPCV2CatalogUpdate(a, []service.GlobalAIOPCV2SKU{sku}) {
		a.Extra[key] = v
	}
	settings := service.NewSettingService(newTestSettingRepo(), nil)
	h.SetGlobalAIOPCV2PricingSettings(settings)
	got = call("GET", "")
	require.Equal(t, http.StatusOK, got.Code)
	require.Contains(t, got.Body.String(), `"fixed_cost_multiplier":"1.15"`)
	stale := strings.NewReplacer(`"0.1"`, `"1"`, `"1.5"`, `"1.15"`).Replace(valid)
	override := "1.42"
	require.NoError(t, settings.UpdateSeedancePricingPolicy(context.Background(), nil, &override))
	require.Equal(t, http.StatusBadRequest, call("PUT", stale).Code)
	require.Equal(t, 1, stub.writes)
	require.Contains(t, call("GET", "").Body.String(), `"fixed_cost_multiplier":"1.42"`)
	current := strings.Replace(stale, "1.15", override, 1)
	require.Equal(t, http.StatusOK, call("PUT", current).Code)
	got = call("GET", "")
	require.Contains(t, got.Body.String(), `"auto_max_credits":"45"`)
	require.Contains(t, got.Body.String(), `"max_credits":"20"`)
	withoutCap := strings.Replace(current, `,"max_credits":"20"`, "", 1)
	require.Equal(t, http.StatusOK, call("PUT", withoutCap).Code)
	require.Contains(t, call("GET", "").Body.String(), `"max_credits":"45"`)
	h.SetGlobalAIOPCV2PricingSettings(nil)
	require.Equal(t, http.StatusServiceUnavailable, call("GET", "").Code)
	require.Equal(t, http.StatusServiceUnavailable, call("PUT", current).Code)
	require.Equal(t, 3, stub.writes)
	a.OwnerUserID = new(int64)
	require.Equal(t, http.StatusBadRequest, call("PUT", valid).Code)
	require.Equal(t, 3, stub.writes)
}
