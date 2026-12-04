package handler

import (
	"encoding/json"
	"regexp"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type WelfareHandler struct {
	welfareService *service.WelfareService
}

func NewWelfareHandler(welfareService *service.WelfareService) *WelfareHandler {
	return &WelfareHandler{welfareService: welfareService}
}

func (h *WelfareHandler) GetOverview(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	result, err := h.welfareService.GetOverview(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *WelfareHandler) JoinRechargeDrawRound(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	roundID, err := strconv.ParseInt(c.Param("round_id"), 10, 64)
	if err != nil || roundID <= 0 {
		response.ErrorFrom(c, service.ErrWelfareDrawInvalid)
		return
	}
	entry, err := h.welfareService.JoinRechargeDrawRound(c.Request.Context(), subject.UserID, roundID)
	if !response.ErrorFrom(c, err) {
		response.Success(c, entry)
	}
}

func (h *WelfareHandler) ListRechargeDrawRounds(c *gin.Context) {
	rounds, err := h.welfareService.ListRechargeDrawRounds(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, rounds)
	}
}

func (h *WelfareHandler) CancelRechargeDrawRound(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	roundID, err := strconv.ParseInt(c.Param("round_id"), 10, 64)
	if err != nil || roundID <= 0 {
		response.ErrorFrom(c, service.ErrWelfareDrawInvalid)
		return
	}
	round, err := h.welfareService.CancelRechargeDrawRound(c.Request.Context(), subject.UserID, roundID)
	if !response.ErrorFrom(c, err) {
		response.Success(c, round)
	}
}

func (h *WelfareHandler) OpenRechargeDrawRound(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	var req struct {
		service.WelfareRechargeDrawParams
		Minimum   json.RawMessage `json:"minimum_net_recharge"`
		Yesterday json.RawMessage `json:"minimum_yesterday_spend"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorFrom(c, service.ErrWelfareDrawInvalid)
		return
	}
	minimum, err := parseRechargeDrawMinimum(req.Minimum)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	params := req.WelfareRechargeDrawParams
	params.MinimumNetRecharge = minimum
	if len(req.Yesterday) != 0 && string(req.Yesterday) != "null" {
		amount, err := parseRechargeDrawMinimum(req.Yesterday)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		params.MinimumYesterdaySpend = &amount
	}
	round, err := h.welfareService.OpenRechargeDrawRound(c.Request.Context(), subject.UserID, params)
	if !response.ErrorFrom(c, err) {
		response.Success(c, round)
	}
}

// Match the decimal precision before converting to float so JSON values with
// excess precision cannot round to a valid threshold during decoding.
var rechargeDrawMinimumPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,9})(\.[0-9]{1,2})?$`)

func parseRechargeDrawMinimum(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 {
		return service.WelfareRechargeDrawMinimum, nil
	}
	if !rechargeDrawMinimumPattern.Match(raw) {
		return 0, service.ErrWelfareDrawInvalid
	}
	minimum, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || minimum <= 0 || minimum > service.WelfareRechargeDrawMaximum {
		return 0, service.ErrWelfareDrawInvalid
	}
	return minimum, nil
}

func (h *WelfareHandler) GetDailyCheckin(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	result, err := h.welfareService.GetDailyCheckin(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *WelfareHandler) ClaimDailyCheckin(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	result, err := h.welfareService.ClaimDailyCheckin(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *WelfareHandler) ClaimNewUserTrialSuccessReward(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	result, err := h.welfareService.ClaimNewUserTrialSuccessReward(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *WelfareHandler) ClaimFirstRechargeBonus(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	result, err := h.welfareService.ClaimFirstRechargeBonus(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}

func (h *WelfareHandler) ClaimDailyCheckinMilestone(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	day, err := strconv.Atoi(c.Param("day"))
	if err != nil {
		response.BadRequest(c, "invalid milestone day")
		return
	}
	result, err := h.welfareService.ClaimDailyCheckinMilestone(c.Request.Context(), subject.UserID, day)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
