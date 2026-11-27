//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type desktopModelRepoStub struct {
	authRepoStub
	bound    *APIKey
	err      error
	ordinary *APIKey
	calls    int
}

func (r *desktopModelRepoStub) EnsureDesktopModelKey(ctx context.Context, userID int64, client string, build func(context.Context) (*APIKey, *APIKey, error)) (*APIKey, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}
	if r.bound != nil {
		return r.bound, nil
	}
	a, b, err := build(ctx)
	if err != nil {
		return nil, err
	}
	r.ordinary = a
	r.bound = b
	return b, nil
}

func TestDesktopModelKeyInitialAdminRouting(t *testing.T) {
	for _, settings := range []StudioBridgeAppSettings{
		{DefaultAPIRoutes: []StudioBridgeDefaultAPIRoute{{GroupID: "71", Enabled: true, Priority: 3, Weight: 2}}},
		{DefaultChatGroup: "71"},
		{DefaultFallbackGroup: "71"},
	} {
		repo := &desktopModelRepoStub{}
		svc := NewAPIKeyService(repo, nil, &groupRepoStubForStudioBridgeGateway{groups: map[int64]*Group{71: {ID: 71, Status: StatusActive}}}, nil, nil, nil, &config.Config{})
		raw, err := marshalStudioBridgeAppSettings(settings)
		require.NoError(t, err)
		svc.SetStudioBridgeDefaultRouteSettingsReader(NewSettingService(&studioBridgeSettingRepoStub{values: map[string]string{SettingKeyStudioBridgeLuoyeAI: raw}}, &config.Config{}))
		key, err := svc.EnsureDesktopModelKey(context.Background(), 9)
		require.NoError(t, err)
		require.EqualValues(t, 9, key.UserID)
		require.NotEqual(t, repo.ordinary.Key, key.Key)
		require.Equal(t, DefaultAPIKeyName, repo.ordinary.Name)
		require.Equal(t, repo.ordinary.GroupID, key.GroupID)
		require.Equal(t, repo.ordinary.MultiGroupRoutes, key.MultiGroupRoutes)
		require.Equal(t, AccountPoolStrategySharedOnly, key.AccountPoolStrategy)
		// Once bound, changed or unavailable admin settings must not alter the key.
		svc.studioBridgeDefaults = nil
		repeated, err := svc.EnsureDesktopModelKey(context.Background(), 9)
		require.NoError(t, err)
		require.Same(t, key, repeated)
	}
}

func TestDesktopModelKeyInvalidTemplateRefusesIssuance(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings StudioBridgeAppSettings
		status   string
	}{
		{"empty", StudioBridgeAppSettings{}, StatusActive},
		{"disabled-route", StudioBridgeAppSettings{DefaultAPIRoutes: []StudioBridgeDefaultAPIRoute{{GroupID: "71", Enabled: false}}}, StatusActive},
		{"inactive-route", StudioBridgeAppSettings{DefaultChatGroup: "71"}, StatusDisabled},
		{"inactive-fallback", StudioBridgeAppSettings{DefaultFallbackGroup: "71"}, StatusDisabled},
		{"missing-route", StudioBridgeAppSettings{DefaultChatGroup: "999"}, StatusActive},
		{"conflicting-type", StudioBridgeAppSettings{DefaultAPIRoutes: []StudioBridgeDefaultAPIRoute{{GroupID: "71", Enabled: true, ImageOnly: true, TextOnly: true}}}, StatusActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &desktopModelRepoStub{}
			svc := NewAPIKeyService(repo, nil, &groupRepoStubForStudioBridgeGateway{groups: map[int64]*Group{71: {ID: 71, Status: tc.status}}}, nil, nil, nil, &config.Config{})
			raw, err := marshalStudioBridgeAppSettings(tc.settings)
			require.NoError(t, err)
			svc.SetStudioBridgeDefaultRouteSettingsReader(NewSettingService(&studioBridgeSettingRepoStub{values: map[string]string{SettingKeyStudioBridgeLuoyeAI: raw}}, &config.Config{}))
			key, err := svc.EnsureDesktopModelKey(context.Background(), 9)
			require.ErrorIs(t, err, ErrDesktopModelKeyTemplate)
			require.Nil(t, key)
			require.Nil(t, repo.ordinary)
			require.Nil(t, repo.bound)
		})
	}
}

func TestDesktopModelKeyNeverReturnsInvalidBoundKey(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	for _, key := range []*APIKey{
		{UserID: 9, Key: "secret", Status: StatusDisabled},
		{UserID: 9, Key: "secret", Status: StatusActive, ExpiresAt: &past},
		{UserID: 9, Key: "secret", Status: StatusActive, Quota: 1, QuotaUsed: 1},
		{UserID: 99, Key: "secret", Status: StatusActive},
	} {
		svc := NewAPIKeyService(&desktopModelRepoStub{bound: key}, nil, nil, nil, nil, nil, &config.Config{})
		got, err := svc.EnsureDesktopModelKey(context.Background(), 9)
		require.ErrorIs(t, err, ErrDesktopModelKeyUnavailable)
		require.Nil(t, got)
	}
}

func TestDesktopModelKeySanitizesPersistenceErrors(t *testing.T) {
	svc := NewAPIKeyService(&desktopModelRepoStub{err: errors.New("duplicate insert sk-PLAINTEXT-SECRET")}, nil, nil, nil, nil, nil, &config.Config{})
	key, err := svc.EnsureDesktopModelKey(context.Background(), 9)
	require.Nil(t, key)
	require.ErrorIs(t, err, ErrServiceUnavailable)
	require.NotContains(t, err.Error(), "PLAINTEXT")
}
