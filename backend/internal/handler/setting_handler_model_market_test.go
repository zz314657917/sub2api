package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type modelMarketSettingRepoStub struct {
	values map[string]string
}

func (s *modelMarketSettingRepoStub) Get(context.Context, string) (*service.Setting, error) {
	return nil, service.ErrSettingNotFound
}

func (s *modelMarketSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	value, ok := s.values[key]
	if !ok {
		return "", service.ErrSettingNotFound
	}
	return value, nil
}

func (s *modelMarketSettingRepoStub) Set(context.Context, string, string) error { return nil }

func (s *modelMarketSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := s.values[key]; ok {
			values[key] = value
		}
	}
	return values, nil
}

func (s *modelMarketSettingRepoStub) SetMultiple(context.Context, map[string]string) error {
	return nil
}

func (s *modelMarketSettingRepoStub) GetAll(context.Context) (map[string]string, error) {
	return s.values, nil
}

func (s *modelMarketSettingRepoStub) Delete(context.Context, string) error { return nil }

func TestModelMarketCatalogRequiresEnabledFeature(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSettingHandler(service.NewSettingService(&modelMarketSettingRepoStub{}, &config.Config{}), "test-version")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-market/catalog", nil)
	h.GetModelMarketCatalog(c)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestModelMarketCatalogRequiresAuthenticationWhenConfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSettingHandler(service.NewSettingService(&modelMarketSettingRepoStub{values: map[string]string{
		service.SettingKeyModelPlazaEnabled:     "true",
		service.SettingKeyModelPlazaRequireAuth: "true",
	}}, &config.Config{}), "test-version")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-market/catalog", nil)
	h.GetModelMarketCatalog(c)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestPublicSettingsExposeModelPlazaPolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewSettingHandler(service.NewSettingService(&modelMarketSettingRepoStub{values: map[string]string{
		service.SettingKeyModelPlazaEnabled:     "true",
		service.SettingKeyModelPlazaRequireAuth: "true",
	}}, &config.Config{}), "test-version")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/settings/public", nil)
	h.GetPublicSettings(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Data struct {
			Enabled     bool `json:"model_plaza_enabled"`
			RequireAuth bool `json:"model_plaza_require_auth"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Data.Enabled)
	require.True(t, response.Data.RequireAuth)
}

func TestModelPlazaDescriptionRejectsMoreThan4000Characters(t *testing.T) {
	svc := service.NewSettingService(&modelMarketSettingRepoStub{}, &config.Config{})
	err := svc.UpdateSettings(context.Background(), &service.SystemSettings{
		ModelPlazaDescription: strings.Repeat("a", 4001),
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "model plaza description must not exceed 4000 characters")
}

func TestFilterModelMarketCatalogHidesUnauthorizedExclusiveGroups(t *testing.T) {
	catalog := &service.ModelMarketCatalog{Groups: []service.ModelMarketGroup{
		{ID: "disabled-card", Rows: []service.ModelMarketPriceRow{{ID: "unpublished", Enabled: true}}},
		{ID: "empty-card", Enabled: true, Rows: []service.ModelMarketPriceRow{{ID: "disabled"}}},
		{ID: "general", Title: "General", Enabled: true, Rows: []service.ModelMarketPriceRow{{ID: "general-row", Enabled: true}, {ID: "disabled-tier", Note: "internal note"}}},
		{
			ID:                "scoped",
			Title:             "Scoped",
			Enabled:           true,
			SupportedGroupIDs: []int64{10, 20, 30},
			SupportedGroups: []service.ModelMarketAccountGroup{
				{ID: 10, Name: "Public"},
				{ID: 20, Name: "Allowed", Exclusive: true},
				{ID: 30, Name: "Hidden", Exclusive: true},
			},
			Rows: []service.ModelMarketPriceRow{{ID: "scoped-row", Enabled: true}},
		},
		{
			ID:                "private-only",
			Title:             "Private only",
			Enabled:           true,
			SupportedGroupIDs: []int64{30},
			SupportedGroups:   []service.ModelMarketAccountGroup{{ID: 30, Name: "Hidden", Exclusive: true}},
			Rows:              []service.ModelMarketPriceRow{{ID: "private-row", Enabled: true}},
		},
	}}

	anonymous := filterModelMarketCatalog(catalog, nil)
	require.Len(t, anonymous.Groups, 2)
	require.Equal(t, []int64{10}, anonymous.Groups[1].SupportedGroupIDs)
	require.Equal(t, []service.ModelMarketAccountGroup{{ID: 10, Name: "Public"}}, anonymous.Groups[1].SupportedGroups)

	authorized := filterModelMarketCatalog(catalog, map[int64]struct{}{20: struct{}{}})
	require.Len(t, authorized.Groups, 2)
	require.Equal(t, []int64{10, 20}, authorized.Groups[1].SupportedGroupIDs)
	require.Equal(t, []int64{10, 20}, []int64{
		authorized.Groups[1].SupportedGroups[0].ID,
		authorized.Groups[1].SupportedGroups[1].ID,
	})

	// Mutating either kind of public card must not mutate an admin/cache view.
	authorized.Groups[0].Rows[0].ID = "changed"
	authorized.Groups[1].Rows[0].ID = "changed"
	authorized.Groups[1].SupportedGroupIDs[0] = -1
	authorized.Groups[1].SupportedGroups[0].Name = "changed"
	require.Len(t, anonymous.Groups[0].Rows, 1)
	require.Equal(t, "general-row", catalog.Groups[2].Rows[0].ID)
	require.Equal(t, "internal note", catalog.Groups[2].Rows[1].Note)
	require.Equal(t, "scoped-row", catalog.Groups[3].Rows[0].ID)
	require.Equal(t, int64(10), catalog.Groups[3].SupportedGroupIDs[0])
	require.Equal(t, "Public", catalog.Groups[3].SupportedGroups[0].Name)
}

func TestFilterModelMarketCatalogFinalRetailPreview(t *testing.T) {
	for _, id := range []string{"seedance-2-5-special", "seedance-2-5-relay-special", "seedance-2-0-special", "seedance-2-5", "doubao-seedance-video", "group-1783505248249"} {
		t.Run(id, func(t *testing.T) {
			const retail = "✪0.1475/秒"
			catalog := &service.ModelMarketCatalog{Groups: []service.ModelMarketGroup{{
				ID: id, Enabled: true, PriceMultiplier: 1.75, SupportedGroupIDs: []int64{42},
				SupportedGroups: []service.ModelMarketAccountGroup{{
					ID: 42, Exclusive: true, RateMultiplier: 3, ImageRateMultiplier: 4, EffectiveRateMultiplier: 3,
				}},
				Rows: []service.ModelMarketPriceRow{{Enabled: true, OurPrice: retail, OfficialPrice: "supplier", Saving: "discount"}},
			}}}
			private, err := json.Marshal(catalog)
			require.NoError(t, err)
			require.Empty(t, filterModelMarketCatalog(catalog, nil).Groups)
			public := filterModelMarketCatalog(catalog, map[int64]struct{}{42: {}})
			require.Len(t, public.Groups, 1)
			wire, err := json.Marshal(public.Groups[0])
			require.NoError(t, err)
			var card map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(wire, &card))
			require.JSONEq(t, `[42]`, string(card["supported_group_ids"]))
			require.Equal(t, retail, public.Groups[0].Rows[0].OurPrice)
			require.NotContains(t, card, "price_multiplier")
			require.NotContains(t, card, "supported_groups")
			if !strings.HasSuffix(id, "-special") {
				require.Equal(t, catalog.Groups[0].Rows, public.Groups[0].Rows)
			} else {
				require.NotContains(t, string(wire), "supplier")
				require.NotContains(t, string(wire), "discount")
			}
			require.JSONEq(t, string(private), mustMarshalCatalogForTest(t, catalog))
		})
	}
}

func mustMarshalCatalogForTest(t *testing.T, catalog *service.ModelMarketCatalog) string {
	t.Helper()
	raw, err := json.Marshal(catalog)
	require.NoError(t, err)
	return string(raw)
}

type catalogUserRepo struct{ service.UserRepository }

func (catalogUserRepo) GetByID(_ context.Context, id int64) (*service.User, error) {
	return &service.User{ID: id, AllowedGroups: []int64{42}}, nil
}

type catalogGroupRepo struct{ service.GroupRepository }

func (catalogGroupRepo) GetByIDLite(_ context.Context, id int64) (*service.Group, error) {
	return &service.Group{ID: id, Name: "Exclusive", Status: service.StatusActive, IsExclusive: true}, nil
}

func TestModelMarketCatalogHTTPUsesOnlyRetailPolicyValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := service.NewSettingService(&modelMarketSettingRepoStub{values: map[string]string{
		service.SettingKeyModelPlazaEnabled:           "true",
		"globalaiopc_v2_seedance_official_multiplier": "1.21",
		"globalaiopc_v2_seedance_special_multiplier":  "1.12345678",
	}}, &config.Config{})
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-market/catalog", nil)
	NewSettingHandler(svc, "test").GetModelMarketCatalog(c)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "不代表已开通")
	require.Contains(t, body, "¥53.361/M token")
	require.Contains(t, body, "23.77%")
	require.NotContains(t, body, "sd_2.5_discount_v1")
	require.Contains(t, body, "0.393209873 积分/秒")
	for _, private := range []string{"official_multiplier", "special_multiplier", "1.12345678", "0.35 积分/秒"} {
		require.NotContains(t, body, private)
	}
}

func TestModelMarketCatalogHTTPPricePrivacy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	catalog := &service.ModelMarketCatalog{}
	add := func(id, price, saving string, hidePrice, hideSaving bool, supported ...int64) {
		catalog.Groups = append(catalog.Groups, service.ModelMarketGroup{
			ID: id, Title: id, Category: service.ModelMarketCategoryVideo, Enabled: true,
			HideOfficialPrice: hidePrice, HideSaving: hideSaving, SupportedGroupIDs: supported,
			Rows: []service.ModelMarketPriceRow{{ID: "tier", Spec: "720p", OurPrice: "售 17", OfficialPrice: price, Saving: saving, Enabled: true}},
		})
	}
	for _, id := range []string{"seedance-2-5-special", "seedance-2-5-relay-special", "seedance-2-0-special"} {
		add(id, "private-credit", "private-saving", false, false)
	}
	add("hidden-price", "private-credit", "private-saving", true, false, 42)
	add("hidden-saving", "official-list", "private-saving", false, true)
	add("regular", "official-list", "public-saving", false, false)
	raw, err := json.Marshal(catalog)
	require.NoError(t, err)
	cfg := &config.Config{}
	svc := service.NewSettingService(&modelMarketSettingRepoStub{values: map[string]string{
		service.SettingKeyModelPlazaEnabled: "true", service.SettingKeyModelMarketCatalog: string(raw),
	}}, cfg)
	svc.SetModelMarketGroupReader(catalogGroupRepo{})
	public := NewSettingHandler(svc, "test-version")
	public.SetAPIKeyService(service.NewAPIKeyService(nil, catalogUserRepo{}, nil, nil, nil, nil, cfg))
	backoffice := admin.NewSettingHandler(svc, nil, nil, nil, nil, nil)
	for _, tc := range []struct {
		name, role string
		adminPath  bool
	}{
		{"anonymous", "", false}, {"member", service.RoleUser, false},
		{"admin on public route", service.RoleAdmin, false}, {"admin settings route", service.RoleAdmin, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			if tc.role != "" {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
				c.Set(string(middleware.ContextKeyUserRole), tc.role)
			}
			if tc.adminPath {
				c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/model-market/catalog", nil)
				backoffice.GetModelMarketCatalog(c)
			} else {
				c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-market/catalog", nil)
				public.GetModelMarketCatalog(c)
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var resp struct {
				Data struct {
					Groups []struct {
						ID   string           `json:"id"`
						Rows []map[string]any `json:"rows"`
					} `json:"groups"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
			rows := map[string]map[string]any{}
			for _, g := range resp.Data.Groups {
				require.Len(t, g.Rows, 1)
				rows[g.ID] = g.Rows[0]
				require.Equal(t, "售 17", g.Rows[0]["our_price"])
			}
			require.Equal(t, "official-list", rows["regular"]["official_price"])
			require.Equal(t, "public-saving", rows["regular"]["saving"])
			require.Equal(t, "official-list", rows["hidden-saving"]["official_price"])
			if tc.role == "" {
				require.NotContains(t, rows, "hidden-price")
			} else {
				require.Contains(t, rows, "hidden-price")
			}
			for _, g := range catalog.Groups {
				if tc.role == "" && g.ID == "hidden-price" {
					continue
				}
				r := rows[g.ID]
				require.NotNil(t, r, g.ID)
				if tc.adminPath {
					require.Equal(t, g.Rows[0].OfficialPrice, r["official_price"], g.ID)
					require.Equal(t, g.Rows[0].Saving, r["saving"], g.ID)
				} else if g.ID != "regular" {
					require.NotContains(t, r, "saving", g.ID)
					if g.ID != "hidden-saving" {
						require.NotContains(t, r, "official_price", g.ID)
					}
				}
			}
			if !tc.adminPath {
				require.NotContains(t, rec.Body.String(), "private-")
			}
		})
	}
}
