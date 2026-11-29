package ip

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUsageRiskSourceProof(t *testing.T) {
	for _, tc := range []struct {
		name, peer, xff, want string
		snapshot, raw, proxy  bool
	}{
		{"direct ignores forwarded header", "192.0.2.1:123", "192.0.2.2", "192.0.2.1", true, false, false},
		{"trusted proxy IPv6 prefix", "192.0.2.1:123", "2001:db8::3", "2001:db8::/64", true, false, true},
		{"mapped v4", "[::ffff:192.0.2.1]:123", "", "192.0.2.1", true, false, false},
		{"missing snapshot", "192.0.2.1:123", "", "", false, false, false},
		{"raw mode with header", "192.0.2.1:123", "192.0.2.2", "", true, true, false},
		{"raw mode fallback peer", "192.0.2.1:123", "", "", true, true, false},
		{"invalid peer", "invalid", "", "", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			var proxies []string
			if tc.proxy {
				proxies = []string{"192.0.2.1"}
			}
			require.NoError(t, router.SetTrustedProxies(proxies))
			router.GET("/", func(c *gin.Context) {
				if tc.snapshot {
					SetForwardedIPSettings(c, tc.raw, nil)
				}
				ctx := CopyUsageRiskSource(CaptureUsageRiskSource(c.Request.Context(), c), context.Background())
				key := UsageRiskSourceKey(ctx, GetClientIP(c))
				if tc.want == "" {
					require.Nil(t, key)
				} else {
					require.NotNil(t, key)
					require.Equal(t, tc.want, *key)
				}
				require.Nil(t, UsageRiskSourceKey(ctx, "other"))
			})
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Forwarded-For", tc.xff)
			router.ServeHTTP(httptest.NewRecorder(), req)
		})
	}
}
