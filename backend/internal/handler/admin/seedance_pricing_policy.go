package admin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetSeedancePricingPolicy(c *gin.Context) {
	p, err := h.settingService.GetSeedancePricingPolicy(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, struct {
		service.SeedancePricingPolicy
		DefaultMultiplier string `json:"default_multiplier"`
	}{p, service.DefaultSeedanceMultiplier})
}

func (h *SettingHandler) UpdateSeedancePricingPolicy(c *gin.Context) {
	// RawMessage distinguishes a missing key from an explicit null reset.
	var body *struct {
		Official json.RawMessage `json:"official_multiplier"`
		Special  json.RawMessage `json:"special_multiplier"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2048))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || body == nil || dec.Decode(new(any)) != io.EOF {
		response.BadRequest(c, "Expected a pricing policy object")
		return
	}
	parse := func(raw json.RawMessage) (*string, error) {
		if raw == nil {
			return nil, nil
		}
		var value string // JSON null resets to the empty override.
		err := json.Unmarshal(raw, &value)
		return &value, err
	}
	official, err1 := parse(body.Official)
	special, err2 := parse(body.Special)
	if err1 != nil || err2 != nil {
		response.BadRequest(c, "Multipliers must be decimal strings or null")
		return
	}
	if err := h.settingService.UpdateSeedancePricingPolicy(c.Request.Context(), official, special); err != nil {
		if errors.Is(err, service.ErrInvalidSeedanceMultiplier) {
			response.BadRequest(c, err.Error())
		} else {
			response.ErrorFrom(c, err)
		}
		return
	}
	h.GetSeedancePricingPolicy(c)
}
