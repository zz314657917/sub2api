package admin

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *PaymentHandler) GetManagedUSDT(c *gin.Context) { h.managedUSDT(c, nil) }
func (h *PaymentHandler) UpdateManagedUSDT(c *gin.Context) {
	var req service.ManagedUSDTRequest
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10))
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var fields map[string]json.RawMessage
	if err != nil || decoder.Decode(&req) != nil || json.Unmarshal(body, &fields) != nil || req.Enabled == nil || !*req.Enabled && len(fields) != 2 {
		response.BadRequest(c, "请提交完整的托管设置；停用时仅提交版本和开关")
		return
	}
	h.managedUSDT(c, &req)
}
func (h *PaymentHandler) managedUSDT(c *gin.Context, req *service.ManagedUSDTRequest) {
	c.Header("Cache-Control", "no-store")
	state, err := h.configService.ManagedUSDT(c.Request.Context(), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, state)
}
