//go:build unit

package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/stretchr/testify/require"
)

func TestGrokAPIKeyURLPolicyFollowsGlobalSecurityConfig(t *testing.T) {
	account := &Account{
		Platform: PlatformGrok,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url": "http://grok.example.test/v1",
		},
	}

	cfg := &config.Config{}
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	responsesURL, err := buildGrokResponsesURL(account, cfg)
	require.NoError(t, err)
	require.Equal(t, "http://grok.example.test/v1/responses", responsesURL)

	cfg.Security.URLAllowlist.AllowInsecureHTTP = false
	_, err = buildGrokResponsesURL(account, cfg)
	require.EqualError(t, err, "invalid base url: base URL rejected by URL security policy")

	cfg.Security.URLAllowlist.Enabled = true
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	cfg.Security.URLAllowlist.UpstreamHosts = []string{"grok.example.test"}
	_, err = buildGrokResponsesURL(account, cfg)
	require.EqualError(t, err, "invalid base url: base URL rejected by URL security policy")

	account.Credentials["base_url"] = "https://grok.example.test/v1"
	target, err := buildGrokResponsesURL(account, cfg)
	require.NoError(t, err)
	require.Equal(t, "https://grok.example.test/v1/responses", target)

	cfg.Security.URLAllowlist.UpstreamHosts = []string{"other.example.test"}
	_, err = buildGrokResponsesURL(account, cfg)
	require.Error(t, err)
}

func TestGrokAPIKeyURLPolicyAllowsThirdPartyPrefixes(t *testing.T) {
	cfg := &config.Config{}
	account := &Account{
		Platform: PlatformGrok,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url": "https://grok.example.test/relay/v1/",
		},
	}

	target, err := buildGrokResponsesURL(account, cfg)
	require.NoError(t, err)
	require.Equal(t, "https://grok.example.test/relay/v1/responses", target)
}

func TestGrokOAuthCustomHostUsesOperatorPolicyEvenWhenUnsafeOverrideIsEnabled(t *testing.T) {
	t.Setenv(xai.EnvAllowUnsafeURLOverrides, "true")
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = true
	cfg.Security.URLAllowlist.UpstreamHosts = []string{"grok.example.test"}
	account := &Account{
		Platform: PlatformGrok,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"base_url": "https://grok.example.test/relay/v1",
		},
	}

	target, err := buildGrokResponsesURL(account, cfg)
	require.NoError(t, err)
	require.Equal(t, "https://grok.example.test/relay/v1/responses", target)

	cfg.Security.URLAllowlist.UpstreamHosts = []string{"other.example.test"}
	_, err = buildGrokResponsesURL(account, cfg)
	require.Error(t, err)
}

func TestGrokOAuthOfficialHostsRemainTrusted(t *testing.T) {
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = true
	cfg.Security.URLAllowlist.UpstreamHosts = []string{"other.example.test"}
	for _, baseURL := range []string{
		"https://api.x.ai/v1",
		"https://region.api.x.ai/v1",
		"https://cli-chat-proxy.grok.com/v1",
	} {
		account := &Account{Platform: PlatformGrok, Type: AccountTypeOAuth, Credentials: map[string]any{"base_url": baseURL}}
		target, err := buildGrokResponsesURL(account, cfg)
		require.NoError(t, err)
		require.Contains(t, target, "/responses")
	}
}

func TestGrokBaseURLPolicyRedactsSensitiveURLParts(t *testing.T) {
	cfg := &config.Config{}
	account := &Account{
		Platform: PlatformGrok,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"base_url": "https://user:secret@grok.example.test/v1?token=secret",
		},
	}

	_, err := buildGrokResponsesURL(account, cfg)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret")
}
