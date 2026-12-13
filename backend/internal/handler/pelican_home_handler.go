package handler

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

var homePNGName = regexp.MustCompile(`^[0-9a-f]{64}\.png$`)

func homeETagMatches(header, etag string) bool {
	for _, v := range strings.Split(header, ",") {
		v = strings.TrimSpace(v)
		if v == "*" || strings.TrimPrefix(v, "W/") == etag {
			return true
		}
	}
	return false
}
func writeHomeHeaders(c *gin.Context, etag string) {
	c.Header("Cache-Control", "public, no-cache, must-revalidate")
	c.Header("ETag", etag)
	c.Header("X-Content-Type-Options", "nosniff")
}
func (h *PelicanTestHandler) HomeManifest(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	r, ok := h.svc.(service.PelicanHomeReader)
	if !ok {
		response.InternalError(c, "Public gallery unavailable")
		return
	}
	manifest, err := r.HomeManifest(c.Request.Context())
	if err != nil {
		pelicanError(c, err)
		return
	}
	body, err := json.Marshal(response.Response{Code: 0, Message: "success", Data: manifest})
	if err != nil {
		response.InternalError(c, "Public gallery unavailable")
		return
	}
	etag := fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	writeHomeHeaders(c, etag)
	if homeETagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}
func (h *PelicanTestHandler) HomeImage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	name := c.Param("name")
	if !homePNGName.MatchString(name) {
		response.NotFound(c, "Image not found")
		return
	}
	digest := strings.TrimSuffix(name, ".png")
	etag := `"` + digest + `"`
	matched := homeETagMatches(c.GetHeader("If-None-Match"), etag)
	r, ok := h.svc.(service.PelicanHomeReader)
	if !ok {
		response.InternalError(c, "Public gallery unavailable")
		return
	}
	b, err := r.HomeImage(c.Request.Context(), digest, matched)
	if err != nil {
		pelicanError(c, err)
		return
	}
	writeHomeHeaders(c, etag)
	if matched {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "image/png", b)
}
