package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *OpenAIGatewayHandler) videoRetailPrincipal(c *gin.Context) *service.APIKey {
	c.Header("Cache-Control", "no-store")
	key, _ := middleware.GetAPIKeyFromContext(c)
	subject, authenticated := middleware.GetAuthSubjectFromContext(c)
	if !authenticated || key == nil || key.ID <= 0 || key.User == nil || subject.UserID <= 0 || key.User.ID != subject.UserID || key.UserID != subject.UserID {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return nil
	}
	return key
}

func (h *OpenAIGatewayHandler) VideoRetailPrices(c *gin.Context) {
	key := h.videoRetailPrincipal(c)
	if key == nil {
		return
	}
	value, _ := c.Get(string(middleware.ContextKeySubscriptionService))
	subs, _ := value.(*service.SubscriptionService)
	prices, err := h.gatewayService.ReadVideoRetailPrices(c.Request.Context(), key, subs, h.v2Ledger, time.Now())
	if err != nil {
		h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Video retail data is temporarily unavailable")
		return
	}
	c.JSON(http.StatusOK, prices)
}

func (h *OpenAIGatewayHandler) VideoRetailReceipt(c *gin.Context) {
	key := h.videoRetailPrincipal(c)
	if key == nil {
		return
	}
	receipt, err := h.gatewayService.VideoRetailReceipt(c.Request.Context(), h.v2Ledger, key, c.Param("provider"), c.Param("id"))
	if errors.Is(err, service.ErrVideoRetailTaskNotFound) {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Task not found")
		return
	}
	if err != nil {
		h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Video retail data is temporarily unavailable")
		return
	}
	c.JSON(http.StatusOK, receipt)
}
