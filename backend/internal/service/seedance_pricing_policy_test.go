package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSeedancePricingPolicy(t *testing.T) {
	ctx := context.Background()
	repo := &partialPayloadSettingRepoStub{values: map[string]string{}}
	s := &SettingService{settingRepo: repo}
	read := func(official, special string) {
		t.Helper()
		p, err := s.GetSeedancePricingPolicy(ctx)
		require.NoError(t, err)
		require.Equal(t, official, p.EffectiveOfficial())
		require.Equal(t, special, p.EffectiveSpecial())
	}
	read("1.15", "1.15")
	require.Equal(t, "1.15", (SeedancePricingPolicy{}).EffectiveOfficial())
	require.Equal(t, "1.15", (SeedancePricingPolicy{}).EffectiveSpecial())
	a, b := "0.00000001", "999999999999.99999999"
	require.NoError(t, s.UpdateSeedancePricingPolicy(ctx, &a, &b))
	read(a, b)
	for _, invalid := range []string{"0", "0.00000000", "-1", "1e1", "01", " 2", "1000000000000", "1.123456789"} {
		empty := ""
		require.ErrorIs(t, s.UpdateSeedancePricingPolicy(ctx, &empty, &invalid), ErrInvalidSeedanceMultiplier)
		read(a, b)
	}
	empty := ""
	require.NoError(t, s.UpdateSeedancePricingPolicy(ctx, nil, &empty))
	require.Equal(t, map[string]string{seedanceSpecialMultiplierKey: ""}, repo.updates)
	read(a, "1.15")
	repo.values[seedanceSpecialMultiplierKey] = "bad"
	_, err := s.GetSeedancePricingPolicy(ctx)
	require.Error(t, err)
	unavailable := errors.New("unavailable")
	repo.getMultiple = func(context.Context, []string) (map[string]string, error) { return nil, unavailable }
	_, err = s.GetSeedancePricingPolicy(ctx)
	require.ErrorIs(t, err, unavailable)
}
