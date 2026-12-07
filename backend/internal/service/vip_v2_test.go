package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestVIPV2QualificationAndLimits(t *testing.T) {
	c := DefaultVIPSettings()
	user := &User{Concurrency: 17, RPMLimit: 300}
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	st := vipStatusAt(c, VIPState{}, user, at, false)
	require.False(t, st.Enabled)
	require.Equal(t, 17, st.Concurrency)
	require.Equal(t, 300, st.RPM)
	require.Nil(t, st.RechargeLevel)
	require.Equal(t, 100., *st.Remaining)
	c.Enabled = true
	s := VIPState{Points: 250, Recharge: &VIPGrant{Level: 4, ExpiresAt: vipPtr(at.Add(time.Minute))}, Admin: []VIPGrant{{Level: 5, ExpiresAt: vipPtr(at.Add(time.Hour))}}}
	st = vipStatusAt(c, s, user, at, true)
	require.Equal(t, 5, st.EffectiveLevel)
	require.Equal(t, 3, st.UsageLevel)
	require.Equal(t, 17, st.Concurrency)
	require.Equal(t, 300, st.RPM)
	require.Equal(t, 4, *st.NextLevel)
	s.FollowConcurrency = true
	s.Admin = nil
	st = vipStatusAt(c, s, user, at, false)
	require.Equal(t, 4, st.EffectiveLevel)
	require.Equal(t, 400, st.Concurrency)
	checkStart, checkEnd := vipWindow(at)
	require.Equal(t, checkEnd.AddDate(0, 0, -7), checkStart)
}

func TestVIPV2PermanentGrantExpirationAndStatus(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	future := vipPtr(now.Add(time.Hour))
	require.False(t, (VIPGrantInput{}).validExpiration())
	require.False(t, (VIPGrantInput{ExpiresAt: vipPtr(time.Time{})}).validExpiration())
	require.False(t, (VIPGrantInput{Permanent: true, ExpiresAt: future}).validExpiration())
	require.True(t, (VIPGrantInput{ExpiresAt: future}).validExpiration())
	require.True(t, (VIPGrantInput{Permanent: true}).validExpiration())
	c := DefaultVIPSettings()
	c.Enabled = true
	permanent := VIPGrant{Level: 3, Permanent: true}
	timely := VIPGrant{Level: 5, ExpiresAt: future}
	state := VIPState{Admin: []VIPGrant{timely, permanent}}
	s := vipStatusAt(c, state, &User{}, now, true)
	require.Equal(t, 5, s.EffectiveLevel)
	require.False(t, s.AdminPermanent)
	state.Admin = state.Admin[1:]
	s = vipStatusAt(c, state, &User{}, *future, true)
	require.Equal(t, 3, s.EffectiveLevel)
	require.True(t, s.AdminPermanent)
	require.Nil(t, s.AdminExpiresAt)
	require.True(t, (*s.ActiveGrants)[0].Permanent)
	state.Admin = nil
	s = vipStatusAt(c, state, &User{}, *future, false)
	require.Equal(t, 1, s.EffectiveLevel)
	require.False(t, s.AdminPermanent)
	require.Nil(t, s.AdminLevel)
}

func TestVIPV2GroupTierMultipliers(t *testing.T) {
	c := DefaultVIPSettings()
	c.Enabled, c.RatePolicyEnabled = true, true
	c.GroupRules = []VIPGroupRule{{GroupID: 7, MinFactor: vipPtr(.88), MaxFactor: vipPtr(.97)}}
	group := Group{ID: 7, RateMultiplier: 4}
	assertRates := func(g VIPGroup, want ...float64) {
		t.Helper()
		require.Len(t, g.TierMultipliers, 5)
		for i, m := range g.TierMultipliers {
			require.Equal(t, i+1, m.Level)
			require.InDelta(t, want[i], m.EffectiveMultiplier, 1e-12)
		}
		require.Equal(t, g.TierMultipliers[3].EffectiveMultiplier, g.EffectiveMultiplier)
	}
	row := vipGroupStatus(c, group, 2, 4, false)
	assertRates(row, 1.94, 1.90, 1.80, 1.76, 1.76)
	require.True(t, row.Eligible)
	assertRates(vipGroupStatus(c, group, 0, 4, false), 0, 0, 0, 0, 0)
	noDiscount := func(settings VIPSettings, g Group, why string) {
		t.Helper()
		row := vipGroupStatus(settings, g, 2, 4, false)
		assertRates(row, 2, 2, 2, 2, 2)
		require.False(t, row.Eligible)
		require.Equal(t, why, row.ExclusionReason)
	}
	noDiscount(c, Group{ID: 7, RoutingScope: GroupRoutingScopeVideo}, "video")
	noDiscount(c, Group{ID: 8}, "not_participating")
	c.RatePolicyEnabled = false
	noDiscount(c, group, "rate_policy_disabled")
	c.GroupRules[0].Excluded = true
	noDiscount(c, group, "excluded_by_admin")
	c.Enabled = false
	noDiscount(c, group, "membership_disabled")
}

func TestVIPV2FinalPriceAgreement(t *testing.T) {
	settings := DefaultVIPSettings()
	settings.Enabled, settings.RatePolicyEnabled = true, true
	settings.GroupRules = []VIPGroupRule{{GroupID: 7, MinFactor: vipPtr(.5), MaxFactor: vipPtr(1.)}}
	group := &Group{ID: 7, RateMultiplier: 2}
	user := &User{ID: 42}
	key := &APIKey{UserID: user.ID, GroupID: &group.ID, Group: group}
	m := &MembershipService{}
	cache := &BillingCacheService{membershipResolver: m}
	keys := &APIKeyService{rateLimitCacheInvalid: cache}
	for _, tc := range []struct {
		name         string
		final        bool
		rates        map[int64]float64
		base, factor float64
	}{
		{"legacy", false, map[int64]float64{7: 3}, 3, .8}, {"custom", true, map[int64]float64{7: 3}, 3, 1},
		{"same as default", true, map[int64]float64{7: 2}, 2, 1}, {"explicit free", true, map[int64]float64{7: 0}, 0, 1},
		{"another group only", true, map[int64]float64{8: 3}, 2, .8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := vipPricingSnapshot{settings: settings, tier: settings.Tiers[4], userID: user.ID, state: VIPState{GroupOverrideFinalPrice: tc.final}, ratesLoaded: true, userRates: tc.rates, at: time.Now()}
			ctx := CopyVIPRequestSnapshot(context.WithValue(context.Background(), vipRequestKey{}, p), context.Background())
			base, factor, override, err := keys.CurrentKeyBillingRates(ctx, key)
			require.NoError(t, err)
			require.Equal(t, tc.base, base)
			require.Equal(t, tc.factor, factor)
			_, explicit := tc.rates[group.ID]
			require.Equal(t, explicit, override != nil)
			want := base * factor
			require.Equal(t, want, (&GatewayService{membershipService: m}).ResolveUserGroupRateMultiplier(ctx, user.ID, group.ID, 2))
			require.Equal(t, want, (&OpenAIGatewayService{membershipService: m}).ResolveUserGroupRateMultiplier(ctx, user.ID, group.ID, 2))
			key.TokenMultiplierCap = want + .001
			require.NoError(t, cache.checkTokenMultiplierCap(ctx, user, key, group))
			if want > 0 {
				key.TokenMultiplierCap = want - .001
				require.Error(t, cache.checkTokenMultiplierCap(ctx, user, key, group))
			}
			row := vipGroupStatus(settings, *group, base, 5, tc.final && explicit)
			require.Equal(t, want, row.EffectiveMultiplier)
			if tc.final && explicit {
				for _, tier := range row.TierMultipliers {
					require.Equal(t, base, tier.EffectiveMultiplier)
				}
			}
			require.NotNil(t, m.vipUsage(ctx, user, key, false))
			require.Nil(t, m.vipUsage(ctx, user, key, true))
		})
	}
}

func TestVIPV2SnapshotAndGroupFactors(t *testing.T) {
	c := DefaultVIPSettings()
	c.Enabled, c.RatePolicyEnabled = true, true
	c.GroupRules = []VIPGroupRule{{GroupID: 7, MinFactor: vipPtr(.88), MaxFactor: vipPtr(1.)}, {GroupID: 8, Excluded: true}}
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	source := context.WithValue(context.Background(), vipRequestKey{}, vipPricingSnapshot{settings: c, tier: c.Tiers[4], at: at, userID: 42})
	detached := CopyVIPRequestSnapshot(source, context.Background())
	service := &MembershipService{}
	require.Equal(t, .88, service.vipFactor(detached, 42, 7, false))
	require.Equal(t, 1., service.vipFactor(detached, 42, 7, true))
	require.Equal(t, 1., service.vipFactor(detached, 42, 8, false))
	require.Equal(t, 1., service.vipFactor(detached, 42, 99, false))
	require.Equal(t, at, vipPricingAt(detached))
	p := source.Value(vipRequestKey{}).(vipPricingSnapshot)
	p.userRates, p.ratesLoaded = map[int64]float64{7: 0, 8: 2.4}, true
	detached = CopyVIPRequestSnapshot(context.WithValue(source, vipRequestKey{}, p), context.Background())
	require.Zero(t, (&GatewayService{}).getUserGroupRateMultiplier(detached, 42, 7, 3))
	require.Equal(t, 2.4, (&OpenAIGatewayService{}).getUserGroupRateMultiplier(detached, 42, 8, 3))
	key := &APIKey{GroupID: vipPtr(int64(7))}
	c.RatePolicyEnabled = false
	detached = context.WithValue(context.Background(), vipRequestKey{}, vipPricingSnapshot{settings: c, tier: c.Tiers[4], at: at, userID: 42})
	require.Equal(t, 1., service.vipFactor(detached, 42, 7, false))
	require.NotNil(t, service.vipUsage(detached, &User{ID: 42}, key, false))
}
