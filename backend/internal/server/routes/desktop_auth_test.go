package routes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type desktopUsers struct{ service.UserRepository }

func (desktopUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	return &service.User{ID: id, Status: "active", Email: "fixture@example.invalid", Username: "Test", Balance: 4.25, Concurrency: 5}, nil
}
func (desktopUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}

type desktopAnnouncements struct {
	service.AnnouncementRepository
	items []service.Announcement
}

func (a desktopAnnouncements) ListActive(context.Context, time.Time) ([]service.Announcement, error) {
	return a.items, nil
}
func (a desktopAnnouncements) GetByID(_ context.Context, id int64) (*service.Announcement, error) {
	for _, ann := range a.items {
		if ann.ID == id {
			return &ann, nil
		}
	}
	return nil, service.ErrAnnouncementNotFound
}

type desktopSubs struct {
	service.UserSubscriptionRepository
}

func (desktopSubs) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

type desktopReads struct {
	service.AnnouncementReadRepository
	reads map[int64]map[int64]time.Time
}

func (r desktopReads) MarkRead(_ context.Context, a, u int64, now time.Time) error {
	if r.reads[u] == nil {
		r.reads[u] = map[int64]time.Time{}
	}
	r.reads[u][a] = now
	return nil
}
func (r desktopReads) GetReadMapByUser(_ context.Context, u int64, _ []int64) (map[int64]time.Time, error) {
	return r.reads[u], nil
}

type desktopSlots struct {
	service.ConcurrencyCache
	user  int64
	value int
	err   error
}

func (s *desktopSlots) GetUserConcurrency(_ context.Context, id int64) (int, error) {
	s.user = id
	return s.value, s.err
}

type desktopUsage struct {
	service.UsageLogRepository
	user       int64
	start, end time.Time
	stats      usagestats.UsageStats
	err        error
}

func (s *desktopUsage) GetUserStatsAggregated(_ context.Context, id int64, start, end time.Time) (*usagestats.UsageStats, error) {
	s.user, s.start, s.end = id, start, end
	return &s.stats, s.err
}

type desktopKeys struct {
	calls []int64
	err   error
}

func (s *desktopKeys) EnsureDesktopModelKey(_ context.Context, userID int64) (*service.APIKey, error) {
	s.calls = append(s.calls, userID)
	return &service.APIKey{UserID: userID, Key: "fixture-only", Name: "must not return metadata"}, s.err
}

func TestDesktopRoutesConsentToScopedRead(t *testing.T) {
	mr := miniredis.RunT(t)
	db := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = db.Close() })
	users := desktopUsers{}
	reads := desktopReads{reads: map[int64]map[int64]time.Time{}}
	anns := desktopAnnouncements{items: []service.Announcement{{ID: 1, Status: "active", Title: "Visible"}, {ID: 2, Status: "active", Title: "Hidden", Targeting: service.AnnouncementTargeting{AnyOf: []service.AnnouncementConditionGroup{{AllOf: []service.AnnouncementCondition{{Type: "balance", Operator: "gt", Value: 50}}}}}}}}
	slots, usage := &desktopSlots{value: 2}, &desktopUsage{stats: usagestats.UsageStats{TotalTokens: 57, TotalRequests: 3}}
	keys := &desktopKeys{}
	h := &handler.Handlers{Auth: &handler.AuthHandler{}, Setting: &handler.SettingHandler{}, Desktop: handler.NewDesktopHandler(service.NewDesktopSessions(db, service.NewUserService(users, nil, nil, nil)), slots, service.NewUsageService(usage, users, nil, nil), keys), Announcement: handler.NewAnnouncementHandler(service.NewAnnouncementService(anns, reads, users, desktopSubs{}))}
	r := gin.New()
	jwt := middleware.JWTAuthMiddleware(func(c *gin.Context) {
		var id int64
		switch c.GetHeader("Authorization") {
		case "Bearer website-fixture":
			id = 12
		case "Bearer other-website-fixture":
			id = 99
		default:
			c.AbortWithStatus(401)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		c.Next()
	})
	RegisterAuthRoutes(r.Group("/api/v1"), h, jwt, middleware.OptionalJWTAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, db, nil, &config.Config{})
	call := func(method, path, token, origin string, body any, status int) json.RawMessage {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/api/v1/desktop"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, "%s", path)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		if path != "/model-key" || status != 200 {
			require.NotContains(t, w.Body.String(), "fixture-only")
		}
		var env struct{ Data json.RawMessage }
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		return env.Data
	}
	probe := httptest.NewRecorder()
	r.ServeHTTP(probe, httptest.NewRequest("GET", "/api/v1/desktop/me", nil))
	require.Equal(t, 401, probe.Code)
	require.Contains(t, probe.Header().Get("Content-Type"), "application/json")
	require.JSONEq(t, `{"code":401,"message":"Desktop access token required","reason":"desktop_unauthorized"}`, probe.Body.String())
	verifier := strings.Repeat("v", 48)
	digest := sha256.Sum256([]byte(verifier))
	req := service.DesktopConsent{Client: service.DesktopClient, Redirect: "http://127.0.0.1:53220/luoyeai/callback", Method: "S256", ResponseType: "code", Challenge: base64.RawURLEncoding.EncodeToString(digest[:]), State: strings.Repeat("s", 32)}
	const origin = "https://ai.3zapi.com"
	call("POST", "/authorize", "", origin, req, 401)
	call("POST", "/authorize", "website-fixture", "https://other.invalid", req, 403)
	raw := call("POST", "/authorize", "website-fixture", origin, req, 200)
	var grant struct{ Code, State string }
	require.NoError(t, json.Unmarshal(raw, &grant))
	require.Equal(t, req.State, grant.State)
	body := gin.H{"code": grant.Code, "redirect_uri": req.Redirect, "code_verifier": verifier, "grant_type": "authorization_code", "client_id": service.DesktopClient}
	var pair service.DesktopPair
	require.NoError(t, json.Unmarshal(call("POST", "/token", "", "", body, 200), &pair))
	require.NotEmpty(t, pair.Access)
	call("GET", "/me", "website-fixture", "", nil, 401)
	require.JSONEq(t, `{"user":{"id":12,"email":"fixture@example.invalid","username":"Test"}}`, string(call("GET", "/me", pair.Access, "", nil, 200)))
	call("POST", "/authorize", pair.Access, origin, req, 401)
	list := string(call("GET", "/announcements", pair.Access, "", nil, 200))
	require.Contains(t, list, "Visible")
	require.NotContains(t, list, "Hidden")
	call("POST", "/announcements/2/read", pair.Access, "", nil, 404)
	call("POST", "/announcements/1/read", pair.Access, "", gin.H{"user_id": 99}, 200)
	require.Contains(t, reads.reads[int64(12)], int64(1))
	require.Nil(t, reads.reads[99])
	require.JSONEq(t, "[]", string(call("GET", "/announcements?unread_only=true", pair.Access, "", nil, 200)))
	refresh := func(token string) service.DesktopPair {
		var next service.DesktopPair
		require.NoError(t, json.Unmarshal(call("POST", "/token", "", "", gin.H{"client_id": service.DesktopClient, "grant_type": "refresh_token", "refresh_token": token, "scope": service.DesktopSummaryScope + " " + service.DesktopModelKeyScope}, 200), &next))
		return next
	}
	call("GET", "/summary", "", "", nil, 401)
	require.Equal(t, service.DesktopScope, pair.Scope)
	call("GET", "/summary", pair.Access, "", nil, 403)
	pair = refresh(pair.Refresh)
	require.Equal(t, service.DesktopScope, pair.Scope)
	call("GET", "/summary", pair.Access, "", nil, 403)
	call("GET", "/me", pair.Access, "", nil, 200)
	call("POST", "/model-key", "", "", nil, 401)
	call("POST", "/model-key", "website-fixture", "", nil, 401)
	call("POST", "/model-key", pair.Refresh, "", nil, 401)
	call("POST", "/model-key", pair.Access, "", nil, 403)
	require.Zero(t, slots.user)
	require.Zero(t, usage.user)
	req.Scope = service.DesktopSummaryScope
	require.NoError(t, json.Unmarshal(call("POST", "/authorize", "website-fixture", origin, req, 200), &grant))
	body["code"] = grant.Code
	require.NoError(t, json.Unmarshal(call("POST", "/token", "", "", body, 200), &pair))
	const fullScope = "profile announcements:read announcements:read-state account-summary:read"
	require.Equal(t, fullScope, pair.Scope)
	const populated = `{"user_id":12,"points":4.25,"concurrency_current":2,"concurrency_limit":5,"today_tokens":57,"today_requests":3}`
	call("GET", "/summary?user_id=99", pair.Access, "", nil, 400)
	require.JSONEq(t, populated, string(call("GET", "/summary", pair.Access, "", nil, 200)))
	require.EqualValues(t, 12, slots.user)
	require.EqualValues(t, 12, usage.user)
	require.Equal(t, timezone.Today(), usage.start)
	require.Equal(t, usage.start.AddDate(0, 0, 1), usage.end)
	pair = refresh(pair.Refresh)
	require.Equal(t, fullScope, pair.Scope)
	require.JSONEq(t, populated, string(call("GET", "/summary", pair.Access, "", nil, 200)))
	slots.err = context.DeadlineExceeded
	usage.stats = usagestats.UsageStats{}
	require.JSONEq(t, `{"user_id":12,"points":4.25,"concurrency_current":null,"concurrency_limit":5,"today_tokens":0,"today_requests":0}`, string(call("GET", "/summary", pair.Access, "", nil, 200)))
	slots.err, slots.value, usage.err = nil, 0, context.DeadlineExceeded
	require.JSONEq(t, `{"user_id":12,"points":4.25,"concurrency_current":0,"concurrency_limit":5,"today_tokens":null,"today_requests":null}`, string(call("GET", "/summary", pair.Access, "", nil, 200)))
	call("POST", "/model-key", pair.Access, "", nil, 403)
	require.Empty(t, keys.calls)
	for _, scope := range []string{service.DesktopModelKeyScope, service.DesktopModelKeyScope + " " + service.DesktopSummaryScope} {
		req.Scope = scope
		require.NoError(t, json.Unmarshal(call("POST", "/authorize", "website-fixture", origin, req, 200), &grant))
		body["code"] = grant.Code
		require.NoError(t, json.Unmarshal(call("POST", "/token", "", "", body, 200), &pair))
		wantScope := service.DesktopScope + " " + service.DesktopModelKeyScope
		if scope != service.DesktopModelKeyScope {
			wantScope = fullScope + " " + service.DesktopModelKeyScope
		}
		require.Equal(t, wantScope, pair.Scope)
		if scope == service.DesktopModelKeyScope {
			call("GET", "/summary", pair.Access, "", nil, 403)
		}
		n := len(keys.calls)
		call("POST", "/model-key?user_id=99", pair.Access, "", nil, 400)
		call("POST", "/model-key", pair.Access, "", gin.H{"group_id": 99}, 400)
		call("POST", "/model-key", pair.Access, "", gin.H{}, 400)
		require.Len(t, keys.calls, n)
		claim := func() {
			require.JSONEq(t, `{"key":"fixture-only"}`, string(call("POST", "/model-key", pair.Access, "", nil, 200)))
		}
		claim()
		before := pair.Access
		pair = refresh(pair.Refresh)
		require.Equal(t, wantScope, pair.Scope)
		call("POST", "/model-key", before, "", nil, 401)
		claim()
		require.Equal(t, []int64{12, 12}, keys.calls[n:])
	}
	var other service.DesktopPair
	require.NoError(t, json.Unmarshal(call("POST", "/authorize", "other-website-fixture", origin, req, 200), &grant))
	body["code"] = grant.Code
	require.NoError(t, json.Unmarshal(call("POST", "/token", "", "", body, 200), &other))
	call("POST", "/model-key", other.Access, "", nil, 200)
	require.EqualValues(t, 99, keys.calls[len(keys.calls)-1])
	keys.err = service.ErrDesktopModelKeyUnavailable
	call("POST", "/model-key", pair.Access, "", nil, 409)
	keys.err = service.ErrDesktopModelKeyTemplate
	call("POST", "/model-key", pair.Access, "", nil, 503)
	call("GET", "/me", pair.Access, "", nil, 200)
	call("POST", "/revoke", "", "", gin.H{"client_id": service.DesktopClient, "token": pair.Refresh}, 200)
	call("GET", "/me", pair.Access, "", nil, 401)
	call("POST", "/model-key", pair.Access, "", nil, 401)
}
