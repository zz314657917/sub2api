package handler

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type groupMonitorAccessStub struct {
	groups    []service.Group
	userID    int64
	rateCalls int
}

func (a *groupMonitorAccessStub) GetAvailableGroups(_ context.Context, id int64) ([]service.Group, error) {
	a.userID = id
	return a.groups, nil
}
func (a *groupMonitorAccessStub) GetUserGroupRates(context.Context, int64) (map[int64]float64, error) {
	a.rateCalls++
	return nil, nil
}
func TestGroupMonitorDetailRejectsOtherUsersGroupBeforeLookup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, id := range []string{"99", "-1", "invalid", "9223372036854775808"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
		c.Params = gin.Params{{Key: "group_id", Value: id}, {Key: "monitor_id", Value: "7"}}
		access := &groupMonitorAccessStub{groups: []service.Group{{ID: 17}}}
		h := &ChannelMonitorUserHandler{groupAccess: access}
		h.GetGroupMonitorStatus(c)
		require.Equal(t, 404, w.Code)
	}
}
func TestGroupMonitorListEmptyAuthorizedUniverse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/", nil)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})
	access := &groupMonitorAccessStub{groups: []service.Group{{ID: 17, HideFromDashboardGroupStatus: true}}}
	h := &ChannelMonitorUserHandler{groupAccess: access}
	h.ListGroups(c)
	require.Equal(t, 200, w.Code)
	require.Equal(t, int64(42), access.userID)
	require.Zero(t, access.rateCalls)
	require.Contains(t, w.Body.String(), `"items":[]`)
	require.NotContains(t, w.Body.String(), "api_key")
	require.NotContains(t, w.Body.String(), "account")
}
