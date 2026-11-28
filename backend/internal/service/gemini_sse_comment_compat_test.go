package service

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiClientRejectsSSEComments(t *testing.T) {
	for _, tc := range []struct {
		name string
		hint string
		want bool
	}{
		{"go-genai", "google-genai-sdk/1.71.0 gl-go/go1.28-20260721-RC03 cl/951519500 +3ebc191975 X:fieldtrack,boringcrypto", true},
		{"python-genai", "google-genai-sdk/1.20.0 gl-python/3.12.4", true},
		{"js-genai 0.x", "google-genai-sdk/0.35.0 gl-node/22.3.0", true},
		{"js-genai 1.9.0", "google-genai-sdk/1.9.0 gl-node/22.3.0", true},
		{"Gemini CLI SDK", "google-genai-sdk/1.30.0 gl-node/v24.22.3", true},
		{"last incompatible minor", "google-genai-sdk/1.31.99 gl-node/v24.22.3", true},
		{"first compatible minor", "google-genai-sdk/1.32.0 gl-node/v24.22.3", false},
		{"later minor", "google-genai-sdk/1.52.0 gl-node/v22.3.0", false},
		{"later major", "google-genai-sdk/3.6.0 gl-node/v24.22.3", false},
		{"unknown version", "google-genai-sdk/dev gl-node/v24.22.3", false},
		{"invalid minor", "google-genai-sdk/1.dev gl-node/v24.22.3", false},
		{"missing SDK marker", "gl-node/v24.22.3", false},
		{"missing runtime marker", "google-genai-sdk/1.30.0", false},
		{"Gemini CLI user agent alone", "GeminiCLI/0.60.0 (darwin; arm64)", false},
		{"curl", "curl/8.7.1", false},
		{"empty", "", false},
		{"case-insensitive", "  Google-GenAI-SDK/1.30.0 GL-Node/v24.22.3  ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, geminiClientRejectsSSEComments(tc.hint))
		})
	}
}

func TestDownstreamRejectsSSECommentsReadsBothHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := newAntigravityCompatContext(http.MethodPost, "/v1beta/models/gemini:streamGenerateContent", nil)
	const oldSDK = "google-genai-sdk/1.30.0 gl-node/v24.22.3"
	const newSDK = "google-genai-sdk/1.32.0 gl-node/v24.22.3"
	const cli = "GeminiCLI-tui/0.68.0/gemini-4-argon-high (linux; x64; terminal)"
	for _, tc := range []struct {
		name, ua, apiClient string
		want                bool
	}{
		{"no hints", "", "", false},
		{"user-agent", oldSDK, "", true},
		{"CLI SDK in X-Goog-Api-Client", cli, oldSDK, true},
		{"CLI using modern SDK", cli, newSDK, false},
		{"either header can match", oldSDK, newSDK, true},
		{"markers split between headers", "google-genai-sdk/1.30.0", "gl-node/v24.22.3", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.Request.Header.Set("User-Agent", tc.ua)
			c.Request.Header.Set("X-Goog-Api-Client", tc.apiClient)
			require.Equal(t, tc.want, downstreamRejectsSSEComments(c))
		})
	}
	require.False(t, downstreamRejectsSSEComments(nil))
	require.False(t, downstreamRejectsSSEComments(&gin.Context{}))
}
