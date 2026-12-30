package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type annualReportHandlerUsageRepo struct {
	service.UsageLogRepository
	requestedRollupIDs []int64
	rows               []service.UserAnnualUsageDailyStat
}

func (r *annualReportHandlerUsageRepo) GetUserAnnualUsageDailyStats(_ context.Context, id int64, _, _ time.Time) ([]service.UserAnnualUsageDailyStat, time.Time, error) {
	r.requestedRollupIDs = append(r.requestedRollupIDs, id)
	if len(r.rows) == 0 {
		return nil, time.Time{}, nil
	}
	return r.rows, r.rows[0].Date, nil
}

type annualReportHandlerUserRepo struct {
	service.UserRepository
	requestedIDs []int64
}

func (s *annualReportHandlerUserRepo) GetByID(_ context.Context, id int64) (*service.User, error) {
	s.requestedIDs = append(s.requestedIDs, id)
	return &service.User{ID: id, Username: "private@example.test", Email: "do-not-expose@example.test", Notes: "not in the annual report"}, nil
}

type annualReportHandlerHighlightsRepo struct {
	annualReportHandlerUsageRepo
	requestedIDs []int64
}

func (r *annualReportHandlerHighlightsRepo) GetUserAnnualUsageHighlights(_ context.Context, id int64, _, _, _ time.Time) ([]service.UserAnnualReportModelStat, time.Time, error) {
	r.requestedIDs = append(r.requestedIDs, id)
	return []service.UserAnnualReportModelStat{
		{Model: "client-alias", Requests: 25, Tokens: 8_000_000_000},
		{Model: "other-alias", Requests: 1234, Tokens: 4567},
	}, time.Time{}, nil
}

func TestAnnualReportHTTPTopModelsForAuthenticatedUser(t *testing.T) {
	repo := &annualReportHandlerHighlightsRepo{
		annualReportHandlerUsageRepo: annualReportHandlerUsageRepo{rows: []service.UserAnnualUsageDailyStat{
			{Date: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC), Requests: 1234, Tokens: 4567, ActualCost: 89.01},
			{Date: time.Date(2026, time.January, 3, 0, 0, 0, 0, time.UTC), ActualCost: 0.12},
		}},
	}
	h := NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/usage/annual-report?year=2026&user_id=999", nil)
	c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 42})
	h.AnnualReport(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, []int64{42}, repo.requestedIDs)
	require.Equal(t, []int64{42}, repo.requestedRollupIDs)

	var envelope struct {
		Data struct {
			DailyUsage    json.RawMessage `json:"daily_usage"`
			TopModels     json.RawMessage `json:"top_models"`
			FavoriteModel string          `json:"favorite_model"`
			LastCallAt    *string         `json:"last_call_at"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
	require.JSONEq(t, `[{"date":"2026-01-01","requests":1234,"tokens":4567},{"date":"2026-01-03","requests":0,"tokens":0}]`, string(envelope.Data.DailyUsage))
	require.JSONEq(t, `[{"model":"client-alias","requests":25,"tokens":8000000000},{"model":"other-alias","requests":1234,"tokens":4567}]`, string(envelope.Data.TopModels))
	require.Equal(t, "client-alias", envelope.Data.FavoriteModel)
	require.Nil(t, envelope.Data.LastCallAt)
}

func TestAnnualReportHTTPAuthenticationAndNullableFields(t *testing.T) {
	userRepo := &annualReportHandlerUserRepo{}
	usageRepo := &annualReportHandlerUsageRepo{}
	h := NewUsageHandler(service.NewUsageService(usageRepo, userRepo, nil, nil), nil, nil, nil)
	for _, tc := range []struct {
		name, query   string
		authenticated bool
		status        int
	}{
		{"anonymous", "?year=2026&user_id=999", false, http.StatusUnauthorized},
		{"wrong year", "?year=2027", true, http.StatusBadRequest},
		{"wrong timezone", "?timezone=not-the-site-timezone", true, http.StatusBadRequest},
		{"own report", "?year=2026&user_id=999", true, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/usage/annual-report"+tc.query, nil)
			if tc.authenticated {
				c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 42})
			}
			h.AnnualReport(c)
			require.Equal(t, tc.status, recorder.Code)
			if tc.status != http.StatusOK {
				return
			}
			var envelope struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
			for _, name := range []string{"masked_username", "days_since_registration", "favorite_model", "last_call_at"} {
				require.Contains(t, envelope.Data, name)
				require.Nil(t, envelope.Data[name])
			}
			require.Equal(t, []any{}, envelope.Data["daily_usage"])
			require.Equal(t, []any{}, envelope.Data["top_models"])
			for _, secret := range []string{"private@example.test", "do-not-expose@example.test", "not in the annual report", "upstream_model", "request_id"} {
				require.NotContains(t, recorder.Body.String(), secret)
			}
		})
	}
	require.Equal(t, []int64{42}, userRepo.requestedIDs)
	require.Equal(t, []int64{42}, usageRepo.requestedRollupIDs)
}
