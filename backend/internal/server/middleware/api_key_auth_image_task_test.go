package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIsAsyncImageTaskRead(t *testing.T) {
	require.True(t, isAsyncImageTaskRead(http.MethodGet, "/v1/images/tasks/imgtask_123"))
	require.True(t, isAsyncImageTaskRead(http.MethodGet, "/images/tasks/imgtask_123"))
	require.False(t, isAsyncImageTaskRead(http.MethodPost, "/v1/images/tasks/imgtask_123"))
	require.False(t, isAsyncImageTaskRead(http.MethodGet, "/v1/images/generations"))
}

func TestOfficialSeedanceEmptyBalanceOnlyPermitsBoundReads(t *testing.T) {
	key := &service.APIKey{User: &service.User{ID: 1}}
	for _, tc := range []struct {
		method, path string
		allow        bool
	}{
		{http.MethodGet, service.SeedanceTasksPath + "/sdv2-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", true},
		{http.MethodGet, service.SeedanceTasksPath + "/native", false},
		{http.MethodPost, service.SeedanceTasksPath, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(tc.method, tc.path, nil)
		require.Equal(t, tc.allow, enforceGroupBilling(c, key, nil, nil, false))
		require.Equal(t, !tc.allow, c.IsAborted())
	}
}

func TestIsOfficialSeedanceTaskRead(t *testing.T) {
	id := "/api/v3/contents/generations/tasks/sdv2-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	require.True(t, isOfficialSeedanceTaskRead(http.MethodGet, id))
	require.False(t, isOfficialSeedanceTaskRead(http.MethodPost, id))
	require.False(t, isOfficialSeedanceTaskRead(http.MethodGet, "/api/v3/contents/generations/tasks/not-official"))
	require.False(t, isOfficialSeedanceTaskRead(http.MethodGet, "/api/v3/contents/generations/tasks"))
	require.False(t, isOfficialSeedanceTaskRead(http.MethodGet, "/api/v3/contents/generations/tasks/sdv2-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef/extra"))
}
