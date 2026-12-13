package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type pelicanAccessStub struct {
	groups []service.Group
	err    error
}

type pelicanAPIStub struct {
	pelicanAPI
	auth service.PelicanAuthorization
	id   int64
}

type pelicanSettingsAPIStub struct{ pelicanAPI }

type pelicanModelsAPIStub struct{ pelicanAPI }

type pelicanAccountsAPIStub struct {
	pelicanAPI
	err error
}

func (s pelicanAccountsAPIStub) Accounts(context.Context, int64) ([]service.PelicanSelectableAccount, error) {
	return []service.PelicanSelectableAccount{{ID: 9, Name: "Account"}}, s.err
}

func TestPelicanSettingsPromptPoolBodyLimit(t *testing.T) {
	repo := &pelicanReferenceSettingsRepo{value: `{"display_name":"test","prompt":"old"}`}
	svc := service.NewPelicanTestService(nil, nil, nil, nil)
	svc.SetSettingsRepository(repo)
	h := &PelicanTestHandler{svc: svc}
	put := func(body string) int {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
		c.Request = httptest.NewRequest("PUT", "/api/v1/admin/pelican-test-settings", strings.NewReader(body))
		h.UpdateSettings(c)
		return w.Code
	}
	for _, tc := range []struct{ encoded, decoded string }{{"字", "字"}, {`\ud840\udc00`, "𠀀"}} {
		prompt := `"` + strings.Repeat(tc.encoded, 20000) + `"`
		body := `{"display_name":"test","prompt":` + prompt + `,"extra_prompts":[` + strings.Repeat(prompt+",", 18) + prompt + `]}`
		if status := put(body); status != 200 {
			t.Fatalf("full pool: HTTP %d", status)
		}
		saved, err := svc.GetSettings(context.Background())
		if err != nil || len(saved.ExtraPrompts) != 19 {
			t.Fatalf("read pool: %v, extras=%d", err, len(saved.ExtraPrompts))
		}
		want := strings.Repeat(tc.decoded, 20000)
		for _, got := range append([]string{saved.Prompt}, saved.ExtraPrompts...) {
			if got != want {
				t.Fatal("prompt changed on save")
			}
		}
	}
	if status := put(`{"padding":"` + strings.Repeat("x", 5<<20) + `","display_name":"test","prompt":"new"}`); status != 400 || repo.writes != 2 {
		t.Fatalf("oversized settings: HTTP %d, writes=%d", status, repo.writes)
	}
}

func TestPelicanAccountsAdminCatalogue(t *testing.T) {
	for _, tc := range []struct {
		name, role, query string
		err               error
		status            int
	}{
		{"admin", service.RoleAdmin, "?group_id=7", nil, 200},
		{"nonadmin", "user", "?group_id=7", nil, 403},
		{"missing", service.RoleAdmin, "", nil, 400},
		{"invalid", service.RoleAdmin, "?group_id=x", nil, 400},
		{"zero", service.RoleAdmin, "?group_id=0", nil, 400},
		{"negative", service.RoleAdmin, "?group_id=-1", nil, 400},
		{"unsupported", service.RoleAdmin, "?group_id=7", service.ErrPelicanInvalid, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &PelicanTestHandler{svc: pelicanAccountsAPIStub{err: tc.err}}
			c, w := pelicanContext(tc.role, true)
			c.Request = httptest.NewRequest("GET", "/admin/pelican-test-plans/accounts"+tc.query, nil)
			h.Accounts(c)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if tc.status == 200 && !strings.Contains(w.Body.String(), `"accounts":[{"id":9,"name":"Account"}]`) {
				t.Fatalf("body=%s", w.Body.String())
			}
		})
	}
}

type pelicanDisabledAPIStub struct{ pelicanAPI }

func (pelicanDisabledAPIStub) ListGallery(context.Context, service.PelicanAuthorization, int64, int64, int, int) (*service.PelicanListResponse, error) {
	return nil, service.ErrPelicanDisabled
}

func (pelicanSettingsAPIStub) Metadata(context.Context) (service.PelicanTestMetadata, error) {
	return service.PelicanTestMetadata{DisplayName: "自定义测试"}, nil
}

func (pelicanModelsAPIStub) Models(context.Context, int64) ([]string, error) {
	return []string{"gpt-5.2"}, nil
}

func (s *pelicanAPIStub) GetResult(_ context.Context, auth service.PelicanAuthorization, id int64) (*service.PelicanResult, error) {
	s.auth, s.id = auth, id
	return nil, service.ErrPelicanNotFound
}

func TestPelicanResultPassesAuthenticatedScope(t *testing.T) {
	stub := &pelicanAPIStub{}
	h := &PelicanTestHandler{svc: stub, groups: pelicanAccessStub{groups: []service.Group{{ID: 12}}}}
	c, w := pelicanContext("user", true)
	c.Params = gin.Params{{Key: "id", Value: "99"}}
	h.Result(c)
	if w.Code != 404 || stub.id != 99 || stub.auth.Admin || len(stub.auth.GroupIDs) != 1 || stub.auth.GroupIDs[0] != 12 {
		t.Fatalf("status=%d id=%d scope=%+v", w.Code, stub.id, stub.auth)
	}
}

func (s pelicanAccessStub) GetAvailableGroups(context.Context, int64) ([]service.Group, error) {
	return s.groups, s.err
}

func pelicanContext(role string, authenticated bool) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/pelican-tests", nil)
	if authenticated {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	}
	c.Set(string(middleware.ContextKeyUserRole), role)
	return c, w
}

func TestPelicanAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name, role string
		logged     bool
		groups     []service.Group
		err        error
		status     int
		admin      bool
		count      int
	}{
		{"anonymous", "", false, nil, nil, 401, false, 0},
		{"empty access", "user", true, nil, nil, 200, false, 0},
		{"allowed groups", "user", true, []service.Group{{ID: 12}}, nil, 200, false, 1},
		{"lookup fails closed", "user", true, nil, errors.New("private database details"), 500, false, 0},
		{"admin", service.RoleAdmin, true, nil, nil, 200, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, w := pelicanContext(tc.role, tc.logged)
			h := &PelicanTestHandler{groups: pelicanAccessStub{tc.groups, tc.err}}
			auth, ok := h.authorization(c)
			if w.Code != tc.status || ok != (tc.status == 200) || auth.Admin != tc.admin || len(auth.GroupIDs) != tc.count {
				t.Fatalf("status=%d ok=%v auth=%+v", w.Code, ok, auth)
			}
			if strings.Contains(w.Body.String(), "private database") {
				t.Fatal("private error leaked")
			}
			if w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("missing cache isolation")
			}
		})
	}
}

func TestPelicanErrorMappingRedactsDetails(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{
		{service.ErrPelicanNotFound, 404}, {service.ErrPelicanConflict, 409}, {service.ErrPelicanInvalid, 400}, {errors.New("secret-provider-key"), 500},
	} {
		c, w := pelicanContext("user", true)
		pelicanError(c, fmt.Errorf("secret-provider-key: %w", tc.err))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "secret-provider-key") {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
		}
	}
}

func TestPelicanAdminHandlersRejectOrdinaryUser(t *testing.T) {
	h := &PelicanTestHandler{}
	for _, run := range []func(*gin.Context){h.ListPlans, h.SavePlan, h.DeletePlan, h.RunPlan, h.ResumePlan, h.CleanupPlan, h.GetSettings, h.UpdateSettings} {
		c, w := pelicanContext("user", true)
		run(c)
		if w.Code != 403 {
			t.Fatalf("got %d", w.Code)
		}
	}
}

func TestPelicanMetadataRedactsPromptForOrdinaryUser(t *testing.T) {
	h := &PelicanTestHandler{svc: pelicanSettingsAPIStub{}, groups: pelicanAccessStub{}}
	c, w := pelicanContext("user", true)
	h.Metadata(c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "自定义测试") || strings.Contains(w.Body.String(), "prompt") {
		t.Fatalf("metadata response=%d %s", w.Code, w.Body.String())
	}
}

func TestPelicanDisabledGalleryRejectsOrdinaryUser(t *testing.T) {
	h := &PelicanTestHandler{svc: pelicanDisabledAPIStub{}, groups: pelicanAccessStub{groups: []service.Group{{ID: 12}}}}
	c, w := pelicanContext("user", true)
	h.List(c)
	if w.Code != 403 || !strings.Contains(w.Body.String(), "鹈鹕广场当前已关闭") {
		t.Fatalf("response=%d %s", w.Code, w.Body.String())
	}
}

func TestPelicanModelsRequiresAdminAndUsesStableDTO(t *testing.T) {
	h := &PelicanTestHandler{svc: pelicanModelsAPIStub{}}
	c, w := pelicanContext(service.RoleAdmin, true)
	c.Request = httptest.NewRequest("GET", "/admin/pelican-test-plans/models?group_id=9", nil)
	h.Models(c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"models":["gpt-5.2"]`) {
		t.Fatalf("response=%d %s", w.Code, w.Body.String())
	}
}
