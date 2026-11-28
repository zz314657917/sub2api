package handler

import (
	"context"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type groupMonitorAccess interface {
	GetAvailableGroups(context.Context, int64) ([]service.Group, error)
	GetUserGroupRates(context.Context, int64) (map[int64]float64, error)
}

func (h *ChannelMonitorUserHandler) ListGroups(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	asOf := time.Now().UTC()
	if !h.featureEnabled(c) {
		response.Success(c, service.GroupMonitorList{AsOf: asOf, BucketSeconds: 300, Items: []service.GroupMonitorView{}})
		return
	}
	groups, err := h.groupAccess.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	visible := make([]service.Group, 0, len(groups))
	for _, group := range groups {
		if !group.HideFromDashboardGroupStatus {
			visible = append(visible, group)
		}
	}
	if len(visible) == 0 {
		response.Success(c, service.GroupMonitorList{AsOf: asOf, BucketSeconds: service.GroupMonitorBucketSeconds, Items: []service.GroupMonitorView{}})
		return
	}
	rates, err := h.groupAccess.GetUserGroupRates(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result, err := h.monitorService.ListGroupUserView(c.Request.Context(), visible, rates, asOf)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *ChannelMonitorUserHandler) GetGroupMonitorStatus(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if !h.featureEnabled(c) {
		response.ErrorFrom(c, service.ErrChannelMonitorNotFound)
		return
	}
	groupID, err := strconv.ParseInt(c.Param("group_id"), 10, 64)
	monitorID, monitorErr := strconv.ParseInt(c.Param("monitor_id"), 10, 64)
	if err != nil || monitorErr != nil || groupID <= 0 || monitorID <= 0 {
		response.ErrorFrom(c, service.ErrChannelMonitorNotFound)
		return
	}
	groups, err := h.groupAccess.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	allowed := false
	for _, g := range groups {
		if g.ID == groupID {
			allowed = true
			break
		}
	}
	if !allowed {
		response.ErrorFrom(c, service.ErrChannelMonitorNotFound)
		return
	}
	bound, err := h.monitorService.IsGroupMonitorBound(c.Request.Context(), groupID, monitorID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !bound {
		response.ErrorFrom(c, service.ErrChannelMonitorNotFound)
		return
	}
	detail, err := h.monitorService.GetUserDetail(c.Request.Context(), monitorID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, userMonitorDetailToResponse(detail))
}
