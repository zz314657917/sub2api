package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminSeedancePricingPolicy(t *testing.T) {
	h, _ := newPartialPayloadSettingsHandler(map[string]string{})
	r := gin.New()
	const path = "/admin/globalaiopc-v2/seedance-pricing"
	r.GET(path, h.GetSeedancePricingPolicy)
	r.PATCH(path, h.UpdateSeedancePricingPolicy)
	call := func(method, body string, status int) map[string]string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		require.Equal(t, status, w.Code, w.Body.String())
		if status != http.StatusOK {
			return nil
		}
		var out struct {
			Data map[string]string `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return out.Data
	}
	defaultData := call("GET", "", 200)
	require.Equal(t, map[string]string{"official_multiplier": "", "special_multiplier": "", "default_multiplier": "1.15"}, defaultData)
	one := call("PATCH", `{"official_multiplier":"1.23000000"}`, 200)
	require.Equal(t, "1.23000000", one["official_multiplier"])
	both := call("PATCH", `{"special_multiplier":"2"}`, 200)
	require.Equal(t, one["official_multiplier"], both["official_multiplier"])
	require.Equal(t, "2", both["special_multiplier"])
	for _, body := range []string{`null`, `[]`, `{}`, `{"unknown":"1"}`, `{"special_multiplier":0.5}`, `{"special_multiplier":true}`, `{"official_multiplier":null,"special_multiplier":"0"}`, `{} {}`} {
		if body == `{}` {
			require.Equal(t, both, call("PATCH", body, 200))
			continue
		}
		call("PATCH", body, 400)
		require.Equal(t, both, call("GET", "", 200))
	}
	require.Equal(t, one, call("PATCH", `{"special_multiplier":null}`, 200))
	require.Equal(t, defaultData, call("PATCH", `{"official_multiplier":""}`, 200))
}
