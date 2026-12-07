package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type MembershipHandler struct {
	membershipService *service.MembershipService
	users             *service.UserService
	keys              *service.APIKeyService
}

func NewMembershipHandler(membershipService *service.MembershipService, users *service.UserService, keys *service.APIKeyService) *MembershipHandler {
	return &MembershipHandler{membershipService: membershipService, users: users, keys: keys}
}

func (h *MembershipHandler) status(c *gin.Context, id int64, admin bool) {
	ctx := c.Request.Context()
	user, err := h.users.GetByID(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	groups, err := h.keys.GetAvailableGroups(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	rates, err := h.keys.GetUserGroupRates(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	st, err := h.membershipService.GetVIPStatus(ctx, user, groups, rates, admin)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, st)
}

func (h *MembershipHandler) GetStatus(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	h.status(c, subject.UserID, false)
}

func vipRequestIDParam(c *gin.Context, key string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(key), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid "+key)
		return 0, false
	}
	return id, true
}

func (h *MembershipHandler) GetAdminUserStatus(c *gin.Context) {
	if id, ok := vipRequestIDParam(c, "id"); ok {
		h.status(c, id, true)
	}
}

func (h *MembershipHandler) CreateGrant(c *gin.Context) {
	user, ok := vipRequestIDParam(c, "id")
	if !ok {
		return
	}
	actor, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || actor.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	var req service.VIPGrantInput
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	id, err := h.membershipService.CreateVIPGrant(c.Request.Context(), user, actor.UserID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"grant_id": id})
}

func (h *MembershipHandler) RevokeGrant(c *gin.Context) {
	user, ok := vipRequestIDParam(c, "id")
	if !ok {
		return
	}
	id, ok := vipRequestIDParam(c, "grant_id")
	if !ok {
		return
	}
	actor, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || actor.UserID <= 0 {
		response.Unauthorized(c, "Administrator identity required")
		return
	}
	var req service.VIPGrantInput
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	if err := h.membershipService.RevokeVIPGrant(c.Request.Context(), user, id, actor.UserID, req); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"grant_id": id})
}

func (h *MembershipHandler) GetAdminSettings(c *gin.Context) {
	settings, err := h.membershipService.GetVIPSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *MembershipHandler) UpdateAdminSettings(c *gin.Context) {
	var req service.VIPSettings
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	settings, err := h.membershipService.UpdateVIPSettings(c.Request.Context(), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}
