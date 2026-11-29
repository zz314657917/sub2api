package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKeyRiskJSONPreferenceFields(t *testing.T) {
	for _, value := range []string{"", "false", "true"} {
		body := func(field string) []byte {
			if value == "" {
				return []byte(`{}`)
			}
			return []byte(`{"` + field + `":` + value + `}`)
		}
		var profile UpdateProfileRequest
		var create CreateAPIKeyRequest
		var edit UpdateAPIKeyRequest
		require.NoError(t, json.Unmarshal(body("key_risk_alerts_enabled"), &profile))
		require.NoError(t, json.Unmarshal(body("risk_alerts_muted"), &create))
		require.NoError(t, json.Unmarshal(body("risk_alerts_muted"), &edit))
		for _, p := range []*bool{profile.KeyRiskAlertsEnabled, create.RiskAlertsMuted, edit.RiskAlertsMuted} {
			if value == "" {
				require.Nil(t, p)
			} else {
				require.NotNil(t, p)
				require.Equal(t, value == "true", *p)
			}
		}
	}
}

type keyRiskTestReader struct{ acked bool }

func (r *keyRiskTestReader) List(_ context.Context, uid int64) ([]service.KeyRiskAlert, error) {
	if uid != 10 || r.acked {
		return []service.KeyRiskAlert{}, nil
	}
	return []service.KeyRiskAlert{{ID: 2, KeyName: "docs", APIKeyID: 11, DetectedAt: time.Unix(0, 0).UTC(), SourceCount: 2}}, nil
}
func (r *keyRiskTestReader) Ack(_ context.Context, uid, id int64) (bool, error) {
	if uid != 10 || id != 2 {
		return false, nil
	}
	r.acked = true
	return true, nil
}
func TestKeyRiskAPIAuthIsolationAndProjection(t *testing.T) {
	h := &APIKeyHandler{riskAlerts: &keyRiskTestReader{}}
	var uid int64
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if uid != 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: uid})
		}
	})
	r.GET("/keys/risk-alerts", h.ListRiskAlerts)
	r.POST("/keys/risk-alerts/:id/ack", h.AckRiskAlert)
	call := func(method, url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, url, nil))
		return w
	}
	const list = "/keys/risk-alerts?user_id=10"
	const ack = "/keys/risk-alerts/2/ack?user_id=10"
	require.Equal(t, 401, call("GET", list).Code)
	require.Equal(t, 401, call("POST", ack).Code)
	uid = 12
	require.Equal(t, 404, call("POST", ack).Code)
	require.Contains(t, call("GET", list).Body.String(), `"items":[]`)
	uid = 10
	body := call("GET", list).Body.String()
	require.Contains(t, body, `"items":[{"id":2,"key_name":"docs","api_key_id":11,"detected_at":"1970-01-01T00:00:00Z","source_count":2}]`)
	require.Equal(t, 200, call("POST", ack).Code)
	require.Equal(t, 200, call("POST", ack).Code)
	require.Contains(t, call("GET", list).Body.String(), `"items":[]`)
}
