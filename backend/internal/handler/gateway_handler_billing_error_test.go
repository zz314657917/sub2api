package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBillingResponseOnlyBalanceHasPurchaseLink(t *testing.T) {
	for _, tc := range []struct {
		err error
		status int
		want string
	}{
		{service.ErrInsufficientBalance, 403, "账户余额不足，充值请前往：https://ai.3zapi.com/purchase"},
		{service.ErrBillingServiceUnavailable, 503, "计费服务暂不可用"},
		{service.ErrSubscriptionInvalid, 403, "订阅无效"},
		{service.ErrDailyLimitExceeded, 403, "订阅每日额度"},
		{service.ErrAPIKeyQuotaExhausted, 403, "密钥额度"},
		{service.ErrGroupRPMExceeded, 429, "分组每分钟请求数"},
		{errors.New("insufficient account balance"), 403, "计费校验失败"},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		status, code, message, _ := billingErrorDetails(fmt.Errorf("internal: %w", tc.err))
		new(OpenAIGatewayHandler).errorResponse(c, status, code, message)
		require.Equal(t, tc.status, w.Code)
		require.Contains(t, w.Body.String(), tc.want)
		require.NotContains(t, w.Body.String(), "internal")
		if tc.err != service.ErrInsufficientBalance {
			require.NotContains(t, w.Body.String(), "充值")
			require.NotContains(t, w.Body.String(), "/purchase")
		}
	}
}

func TestBillingErrorDetails_MapsGroupRPMExceededToTooManyRequests(t *testing.T) {
	status, code, msg, retryAfter := billingErrorDetails(service.ErrGroupRPMExceeded)
	require.Equal(t, http.StatusTooManyRequests, status)
	require.Equal(t, "rate_limit_exceeded", code)
	require.NotEmpty(t, msg)
	require.Greater(t, retryAfter, 0, "RPM exceeded should return positive Retry-After")
	require.LessOrEqual(t, retryAfter, 60)
}

func TestBillingErrorDetails_MapsUserRPMExceededToTooManyRequests(t *testing.T) {
	status, code, msg, retryAfter := billingErrorDetails(service.ErrUserRPMExceeded)
	require.Equal(t, http.StatusTooManyRequests, status)
	require.Equal(t, "rate_limit_exceeded", code)
	require.NotEmpty(t, msg)
	require.Greater(t, retryAfter, 0, "RPM exceeded should return positive Retry-After")
	require.LessOrEqual(t, retryAfter, 60)
}

func TestBillingErrorDetails_APIKeyRateLimitStillMaps(t *testing.T) {
	// 回归保护：加 RPM 分支后不应影响已有 APIKey rate limit 的映射。
	for _, err := range []error{
		service.ErrAPIKeyRateLimit5hExceeded,
		service.ErrAPIKeyRateLimit1dExceeded,
		service.ErrAPIKeyRateLimit7dExceeded,
	} {
		status, code, _, _ := billingErrorDetails(err)
		require.Equal(t, http.StatusTooManyRequests, status, "status for %v", err)
		require.Equal(t, "rate_limit_exceeded", code)
	}
}

func TestBillingErrorDetails_BillingServiceUnavailableMapsTo503(t *testing.T) {
	status, code, _, retryAfter := billingErrorDetails(service.ErrBillingServiceUnavailable)
	require.Equal(t, http.StatusServiceUnavailable, status)
	require.Equal(t, "billing_service_error", code)
	require.Equal(t, 0, retryAfter, "non-RPM errors should not set Retry-After")
}

func TestCloneAPIKeyWithGroupKeepsRPMOverrideScoped(t *testing.T) {
	groupID := int64(3)
	zero := 0
	key := &service.APIKey{GroupID: &groupID, User: &service.User{
		RPMLimit: 60, UserGroupRPMOverride: &zero, UserGroupRPMOverrideGroupID: groupID,
	}}
	same := cloneAPIKeyWithGroup(key, &service.Group{ID: groupID})
	require.Same(t, key.User, same.User)

	fallback := cloneAPIKeyWithGroup(key, &service.Group{ID: 4})
	require.Equal(t, int64(4), *fallback.GroupID)
	require.NotSame(t, key.User, fallback.User)
	require.Nil(t, fallback.User.UserGroupRPMOverride)
	require.Zero(t, fallback.User.UserGroupRPMOverrideGroupID)
	require.Equal(t, 60, fallback.User.RPMLimit)
	require.Equal(t, groupID, key.User.UserGroupRPMOverrideGroupID)
	require.Equal(t, &zero, key.User.UserGroupRPMOverride)
}

func TestBillingErrorDetails_InsufficientBalanceIncludesRechargeURL(t *testing.T) {
	status, code, msg, _ := billingErrorDetails(service.ErrInsufficientBalance)
	require.Equal(t, http.StatusForbidden, status)
	require.Equal(t, "billing_error", code)
	require.Equal(t, "账户余额不足，充值请前往：https://ai.3zapi.com/purchase", msg)
}
