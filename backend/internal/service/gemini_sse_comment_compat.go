package service

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Google GenAI's Go and Python clients, and js-genai before 1.32.0, cannot
// ignore SSE comment frames. Gemini CLI supplies the SDK hint separately from its User-Agent.
func geminiClientRejectsSSEComments(clientHint string) bool {
	hint := strings.ToLower(strings.TrimSpace(clientHint))
	_, version, ok := strings.Cut(hint, "google-genai-sdk/")
	if !ok {
		return false
	}
	if strings.Contains(hint, "gl-go/") || strings.Contains(hint, "gl-python/") {
		return true
	}
	if strings.Contains(hint, "gl-node/") {
		return jsGenAIVersionRejectsSSEComments(version)
	}
	return false
}

// Parse only the SDK major and minor; unrecognized Node versions retain normal heartbeats.
func jsGenAIVersionRejectsSSEComments(version string) bool {
	version, _, _ = strings.Cut(version, " ")
	majorStr, rest, ok := strings.Cut(version, ".")
	if !ok {
		return false
	}
	minorStr, _, _ := strings.Cut(rest, ".")
	major, err := strconv.Atoi(majorStr)
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(minorStr)
	if err != nil {
		return false
	}
	return major < 1 || (major == 1 && minor < 32)
}

func downstreamRejectsSSEComments(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	return geminiClientRejectsSSEComments(c.GetHeader("User-Agent")) ||
		geminiClientRejectsSSEComments(c.GetHeader("X-Goog-Api-Client"))
}
