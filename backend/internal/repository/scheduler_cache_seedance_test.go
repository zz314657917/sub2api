package repository

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGlobalAIOPCV2CatalogSchedulerProjection(t *testing.T) {
	a := service.Account{Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://mock.test"}, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true, service.GlobalAIOPCV2CatalogExtraKey: "not for scheduler"}}
	cached := buildSchedulerMetadataAccount(a)
	require.True(t, cached.IsGlobalAIOPCV2())
	require.NotContains(t, cached.Extra, service.GlobalAIOPCV2CatalogExtraKey)
	a.OwnerUserID = new(int64)
	cached = buildSchedulerMetadataAccount(a)
	require.False(t, cached.IsGlobalAIOPCV2())
}

func TestSeedanceSchedulerCacheCapabilityProjection(t *testing.T) {
	const base = "https://ark.example.test/api/v3"
	for _, tc := range []struct {
		name, platform, typ, baseURL string
		caps                         any
		want                         bool
	}{
		{"list", service.PlatformOpenAI, service.AccountTypeAPIKey, base, []string{"seedance"}, true},
		{"map", service.PlatformOpenAI, service.AccountTypeAPIKey, base, map[string]any{"seedance": true}, true},
		{"disabled", service.PlatformOpenAI, service.AccountTypeAPIKey, base, map[string]bool{"seedance": false}, false},
		{"legacy", service.PlatformOpenAI, service.AccountTypeAPIKey, base, nil, false},
		{"empty", service.PlatformOpenAI, service.AccountTypeAPIKey, base, []string{}, false},
		{"no_base", service.PlatformOpenAI, service.AccountTypeAPIKey, " ", []string{"seedance"}, false},
		{"oauth", service.PlatformOpenAI, service.AccountTypeOAuth, base, []string{"seedance"}, false},
		{"grok", service.PlatformGrok, service.AccountTypeAPIKey, base, []string{"seedance"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := service.Account{Platform: tc.platform, Type: tc.typ, Extra: map[string]any{"supported_capabilities": []string{"video"}}, Credentials: map[string]any{"base_url": tc.baseURL}}
			if tc.caps != nil {
				account.Credentials["openai_capabilities"] = tc.caps
			}
			encoded, err := json.Marshal(buildSchedulerMetadataAccount(account))
			require.NoError(t, err)
			var cached service.Account
			require.NoError(t, json.Unmarshal(encoded, &cached))
			require.Equal(t, tc.want, account.SupportsOpenAIEndpointCapability(service.OpenAIEndpointCapabilitySeedance))
			require.Equal(t, tc.want, cached.SupportsOpenAIEndpointCapability(service.OpenAIEndpointCapabilitySeedance))
			require.True(t, cached.SupportsCapability(service.AccountCapabilityVideo))
			require.False(t, cached.SupportsCapability(service.AccountCapabilityChat))
		})
	}
}
