package admin

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) SetGlobalAIOPCV2PricingSettings(settings *service.SettingService) {
	h.v2PricingSettings = settings
}

func (h *AccountHandler) globalAIOPCV2Account(c *gin.Context) *service.Account {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return nil
	}
	a, err := h.adminService.GetAccount(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return nil
	}
	if !a.IsGlobalAIOPCV2() {
		response.BadRequest(c, "GlobalAIOPC V2 requires an enabled platform-owned OpenAI API key account")
		return nil
	}
	return a
}
func (h *AccountHandler) GetGlobalAIOPCV2Catalog(c *gin.Context) {
	a := h.globalAIOPCV2Account(c)
	if a == nil {
		return
	}
	cat, ok := h.readGlobalAIOPCV2Catalog(c, a)
	if ok {
		response.Success(c, cat)
	}
}

func (h *AccountHandler) readGlobalAIOPCV2Catalog(c *gin.Context, a *service.Account) (service.GlobalAIOPCV2Catalog, bool) {
	cat, err := service.ReadGlobalAIOPCV2Catalog(a, service.NewGlobalAIOPCV2Multiplier(c.Request.Context(), h.v2PricingSettings))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, service.ErrGlobalAIOPCV2PricingUnavailable) {
			status = http.StatusServiceUnavailable
		}
		response.Error(c, status, err.Error())
	}
	return cat, err == nil
}
func (h *AccountHandler) SyncGlobalAIOPCV2Catalog(c *gin.Context) {
	a := h.globalAIOPCV2Account(c)
	if a == nil {
		return
	}
	rows, err := h.accountTestService.FetchGlobalAIOPCV2Catalog(c.Request.Context(), a)
	if err != nil {
		response.Error(c, http.StatusBadGateway, err.Error())
		return
	}
	update := service.NewGlobalAIOPCV2CatalogUpdate(a, rows)
	// Check the incoming tree before persisting: a policy outage must not
	// leave a successful catalog write behind a failed sync response.
	candidate := *a
	candidate.Extra = maps.Clone(a.Extra)
	maps.Copy(candidate.Extra, update)
	cat, ok := h.readGlobalAIOPCV2Catalog(c, &candidate)
	if !ok {
		return
	}
	if err := h.adminService.UpdateAccountExtra(c.Request.Context(), a.ID, update); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cat)
}
func (h *AccountHandler) SaveGlobalAIOPCV2Rule(c *gin.Context) {
	a := h.globalAIOPCV2Account(c)
	if a == nil {
		return
	}
	var payload struct {
		service.GlobalAIOPCV2Rule
		Confirmed *bool `json:"confirmed"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil || payload.Confirmed == nil || decoder.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "Invalid rule: decimal strings and an explicit boolean confirmed are required")
		return
	}
	r := payload.GlobalAIOPCV2Rule
	r.Confirmed = *payload.Confirmed
	update, err := service.NewGlobalAIOPCV2RuleUpdate(a, r, service.NewGlobalAIOPCV2Multiplier(c.Request.Context(), h.v2PricingSettings))
	if errors.Is(err, service.ErrGlobalAIOPCV2PricingUnavailable) {
		response.Error(c, http.StatusServiceUnavailable, err.Error())
		return
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if err := h.adminService.UpdateAccountExtra(c.Request.Context(), a.ID, update); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, r)
}
