package handler

import (
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const keyBillingInfoSchemaVersion = 1

type keyBillingInfoResponse struct {
	Object                   string    `json:"object"`
	SchemaVersion            int       `json:"schema_version"`
	BillingScope             string    `json:"billing_scope"`
	GroupRateMultiplier      float64   `json:"group_rate_multiplier"`
	UserRateMultiplier       *float64  `json:"user_rate_multiplier,omitempty"`
	ResolvedRateMultiplier   float64   `json:"resolved_rate_multiplier"`
	MembershipDiscountFactor *float64  `json:"membership_discount_factor,omitempty"`
	PeakRateEnabled          bool      `json:"peak_rate_enabled"`
	PeakStart                *string   `json:"peak_start,omitempty"`
	PeakEnd                  *string   `json:"peak_end,omitempty"`
	PeakRateMultiplier       *float64  `json:"peak_rate_multiplier,omitempty"`
	AppliedPeakMultiplier    *float64  `json:"applied_peak_multiplier,omitempty"`
	EffectiveRateMultiplier  float64   `json:"effective_rate_multiplier"`
	Timezone                 *string   `json:"timezone,omitempty"`
	ObservedAt               time.Time `json:"observed_at"`
}

// KeyBillingInfo returns the token billing multiplier effective for the authenticated API key.
// GET /v1/sub2api/billing
func (h *GatewayHandler) KeyBillingInfo(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	if h.cfg != nil && h.cfg.RunMode == config.RunModeSimple {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Billing information is not supported in simple mode")
		return
	}
	if hasAmbiguousKeyBillingGroups(apiKey) {
		h.errorResponse(c, http.StatusConflict, "conflict_error", "Billing information is unavailable for API keys with multiple routing groups")
		return
	}
	if apiKey.GroupID == nil {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "API key is not assigned to a group")
		return
	}
	if apiKey.Group == nil {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
		return
	}

	var info keyBillingInfoResponse
	if h.apiKeyService != nil {
		base, factor, override, err := h.apiKeyService.CurrentKeyBillingRates(c.Request.Context(), apiKey)
		if err != nil {
			h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
			return
		}
		info = buildKeyBillingInfoWithVIP(apiKey, base, factor, override, timezone.Now())
	} else {
		resolvedRate, ok := h.resolveKeyBillingRate(c, apiKey)
		if !ok {
			h.errorResponse(c, http.StatusInternalServerError, "api_error", "Billing information is unavailable")
			return
		}
		info = buildKeyBillingInfo(apiKey, resolvedRate, timezone.Now())
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, info)
}

func hasAmbiguousKeyBillingGroups(apiKey *service.APIKey) bool {
	if apiKey == nil {
		return false
	}
	groupIDs := make(map[int64]struct{}, 2)
	if apiKey.GroupID != nil && *apiKey.GroupID > 0 {
		groupIDs[*apiKey.GroupID] = struct{}{}
	}
	for _, route := range apiKey.MultiGroupRoutes {
		if !route.Enabled || route.GroupID <= 0 {
			continue
		}
		groupIDs[route.GroupID] = struct{}{}
		if len(groupIDs) > 1 {
			return true
		}
	}
	return false
}

func (h *GatewayHandler) resolveKeyBillingRate(c *gin.Context, apiKey *service.APIKey) (float64, bool) {
	groupRate := apiKey.Group.RateMultiplier
	switch apiKey.Group.Platform {
	case service.PlatformOpenAI, service.PlatformGrok:
		if h.openAIGatewayService == nil {
			return 0, false
		}
		return h.openAIGatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, groupRate), true
	default:
		if h.gatewayService == nil {
			return 0, false
		}
		return h.gatewayService.ResolveUserGroupRateMultiplier(c.Request.Context(), apiKey.UserID, *apiKey.GroupID, groupRate), true
	}
}

func buildKeyBillingInfo(apiKey *service.APIKey, resolvedRate float64, now time.Time) keyBillingInfoResponse {
	groupRate := apiKey.Group.RateMultiplier
	var userRate *float64
	if resolvedRate != groupRate {
		userRate = &resolvedRate
	}
	return buildKeyBillingInfoWithVIP(apiKey, resolvedRate, 1, userRate, now)
}

func buildKeyBillingInfoWithVIP(apiKey *service.APIKey, resolvedRate, factor float64, userRate *float64, now time.Time) keyBillingInfoResponse {
	appliedPeak := apiKey.Group.PeakMultiplierAt(now)
	var membershipFactor *float64
	if factor != 1 {
		membershipFactor = &factor
	}
	response := keyBillingInfoResponse{
		Object:                   "sub2api.key_billing",
		SchemaVersion:            keyBillingInfoSchemaVersion,
		BillingScope:             "token",
		GroupRateMultiplier:      apiKey.Group.RateMultiplier,
		UserRateMultiplier:       userRate,
		ResolvedRateMultiplier:   resolvedRate,
		MembershipDiscountFactor: membershipFactor,
		PeakRateEnabled:          apiKey.Group.PeakRateEnabled,
		EffectiveRateMultiplier:  resolvedRate * appliedPeak * factor,
		ObservedAt:               now.UTC(),
	}
	if apiKey.Group.PeakRateEnabled {
		response.PeakStart = &apiKey.Group.PeakStart
		response.PeakEnd = &apiKey.Group.PeakEnd
		response.PeakRateMultiplier = &apiKey.Group.PeakRateMultiplier
		response.AppliedPeakMultiplier = &appliedPeak
		tz := timezone.Location().String()
		response.Timezone = &tz
	}
	return response
}
