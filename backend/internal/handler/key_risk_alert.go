package handler

import (
	"context"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type keyRiskAlertReader interface {
	List(context.Context, int64) ([]service.KeyRiskAlert, error)
	Ack(context.Context, int64, int64) (bool, error)
}

func ProvideAPIKeyHandler(keys *service.APIKeyService, alerts *service.KeyRiskAlertService) *APIKeyHandler {
	h := NewAPIKeyHandler(keys)
	h.riskAlerts = alerts
	return h
}
func (h *APIKeyHandler) ListRiskAlerts(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.riskAlerts == nil {
		response.InternalError(c, "risk alerts unavailable")
		return
	}
	items, err := h.riskAlerts.List(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}
func (h *APIKeyHandler) AckRiskAlert(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid alert ID")
		return
	}
	if h.riskAlerts == nil {
		response.InternalError(c, "risk alerts unavailable")
		return
	}
	found, err := h.riskAlerts.Ack(c.Request.Context(), subject.UserID, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !found {
		response.NotFound(c, "Risk alert not found")
		return
	}
	response.Success(c, gin.H{"acknowledged": true})
}
