package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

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
	cat, err := service.ReadGlobalAIOPCV2Catalog(a)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(c, cat)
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
	if err := h.adminService.UpdateAccountExtra(c.Request.Context(), a.ID, service.NewGlobalAIOPCV2CatalogUpdate(a, rows)); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.GetGlobalAIOPCV2Catalog(c)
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
	update, err := service.NewGlobalAIOPCV2RuleUpdate(a, r)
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
