package service

import (
	"context"
	"math"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	apptimezone "github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

type VIPTier struct {
	Level             int      `json:"level"`
	UsageThreshold    float64  `json:"usage_threshold"`
	RechargeThreshold *float64 `json:"recharge_threshold"`
	Concurrency       int      `json:"concurrency"`
	RPM               int      `json:"rpm"`
	DiscountFactor    float64  `json:"discount_factor"`
}

type VIPGroupRule struct {
	GroupID   int64    `json:"group_id"`
	Excluded  bool     `json:"excluded"`
	MinFactor *float64 `json:"min_factor"`
	MaxFactor *float64 `json:"max_factor"`
}

type VIPSettings struct {
	Version           int64          `json:"version"`
	Enabled           bool           `json:"enabled"`
	RatePolicyEnabled bool           `json:"rate_policy_enabled"`
	Tiers             []VIPTier      `json:"tiers"`
	GroupRules        []VIPGroupRule `json:"group_rules"`
}

type VIPGrant struct {
	ID        int64      `json:"grant_id"`
	Level     int        `json:"level"`
	ExpiresAt *time.Time `json:"expires_at"`
	Permanent bool       `json:"permanent"`
	Reason    string     `json:"reason"`
}

type VIPGrantInput struct {
	Level     int        `json:"level"`
	ExpiresAt *time.Time `json:"expires_at"`
	Permanent bool       `json:"permanent"`
	Reason    string     `json:"reason"`
	RequestID string     `json:"request_id"`
}

func (in VIPGrantInput) validExpiration() bool {
	if in.Permanent {
		return in.ExpiresAt == nil
	}
	return in.ExpiresAt != nil && !in.ExpiresAt.IsZero()
}

type VIPGroup struct {
	ID                  int64               `json:"group_id"`
	Name                string              `json:"name"`
	BaseMultiplier      float64             `json:"base_multiplier"`
	EffectiveMultiplier float64             `json:"effective_multiplier"`
	Eligible            bool                `json:"discount_eligible"`
	ExclusionReason     string              `json:"exclusion_reason"`
	TierMultipliers     []VIPTierMultiplier `json:"tier_multipliers"`
}

type VIPTierMultiplier struct {
	Level               int     `json:"level"`
	EffectiveMultiplier float64 `json:"effective_multiplier"`
}

type VIPStatus struct {
	Enabled           bool        `json:"enabled"`
	EffectiveLevel    int         `json:"effective_level"`
	UsageLevel        int         `json:"usage_level"`
	RechargeLevel     *int        `json:"recharge_level"`
	AdminLevel        *int        `json:"admin_level"`
	AdminPermanent    bool        `json:"admin_permanent"`
	RechargeExpiresAt *time.Time  `json:"recharge_expires_at"`
	AdminExpiresAt    *time.Time  `json:"admin_expires_at"`
	Timezone          string      `json:"timezone"`
	WindowStart       time.Time   `json:"window_start"`
	WindowEnd         time.Time   `json:"window_end"`
	Points            float64     `json:"usage_points_7d"`
	NextLevel         *int        `json:"next_usage_level"`
	NextThreshold     *float64    `json:"next_usage_threshold"`
	Remaining         *float64    `json:"remaining_usage_points"`
	Concurrency       int         `json:"effective_concurrency"`
	RPM               int         `json:"effective_rpm"`
	RatePolicyEnabled bool        `json:"rate_policy_enabled"`
	Tiers             []VIPTier   `json:"tiers"`
	Groups            []VIPGroup  `json:"groups"`
	ActiveGrants      *[]VIPGrant `json:"active_grants,omitempty"`
}

type vipRequestKey struct{}

func CopyVIPRequestSnapshot(from, to context.Context) context.Context {
	if from != nil {
		if p, ok := from.Value(vipRequestKey{}).(vipPricingSnapshot); ok {
			return context.WithValue(to, vipRequestKey{}, p)
		}
	}
	return to
}

func vipPricingAt(ctx context.Context) time.Time {
	if p, ok := ctx.Value(vipRequestKey{}).(vipPricingSnapshot); ok {
		return p.at
	}
	if at := requestPricingTime(ctx); !at.IsZero() {
		return at
	}
	return apptimezone.Now()
}

type vipPricingSnapshot struct {
	userID      int64
	userRates   map[int64]float64
	ratesLoaded bool
	settings    VIPSettings
	tier        VIPTier
	state       VIPState
	at          time.Time
}

// CaptureVIPRequest freezes configuration and membership before forwarding, including for detached settlement contexts.
func (s *MembershipService) CaptureVIPRequest(ctx context.Context, user *User) (context.Context, int, error) {
	if user == nil { return ctx, 0, ErrVIPUnavailable }
	if s == nil { return ctx, user.Concurrency, nil }
	p, err := s.vipPricing(ctx, user.ID)
	if err != nil { return ctx, user.Concurrency, err }
	ctx = context.WithValue(ctx, vipRequestKey{}, p)
	ctx = context.WithValue(ctx, billingPricingTimeKey{}, p.at)
	if p.settings.Enabled && p.state.FollowConcurrency {
		return ctx, p.tier.Concurrency, nil
	}
	return ctx, user.Concurrency, nil
}

func (s *MembershipService) vipPricing(ctx context.Context, userID int64) (vipPricingSnapshot, error) {
	if p, ok := ctx.Value(vipRequestKey{}).(vipPricingSnapshot); ok && p.userID == userID {
		return p, nil
	}
	now := vipPricingAt(ctx)
	c, err := s.GetVIPSettings(ctx)
	if err != nil {
		return vipPricingSnapshot{}, err
	}
	p := vipPricingSnapshot{userID: userID, settings: c, tier: c.Tiers[0], at: now}
	if !c.Enabled {
		return p, nil
	}
	state, err := s.VIPState(ctx, userID, now)
	if err != nil {
		return vipPricingSnapshot{}, err
	}
	st := vipStatusAt(c, state, &User{}, now, false)
	p.state, p.tier = state, c.Tiers[st.EffectiveLevel-1]
	p.userRates, p.ratesLoaded = state.GroupRates, state.GroupRates != nil
	return p, nil
}

func (s *MembershipService) vipFactor(ctx context.Context, userID, groupID int64, video bool) float64 {
	if s == nil || groupID <= 0 || video {
		return 1
	}
	p, err := s.vipPricing(ctx, userID)
	if err != nil {
		return 1
	}
	_, explicit := p.userRates[groupID]
	f, _ := vipGroupFactor(p.settings, p.tier, groupID, false, p.state.GroupOverrideFinalPrice && explicit)
	return f
}

func vipFrozenBaseRate(ctx context.Context, userID, groupID int64, defaultRate float64) (float64, bool) {
	p, ok := ctx.Value(vipRequestKey{}).(vipPricingSnapshot)
	if !ok || p.userID != userID || !p.ratesLoaded {
		return 0, false
	}
	if rate, exists := p.userRates[groupID]; exists {
		return rate, true
	}
	return defaultRate, true
}

func vipIsVideoGroup(g *Group) bool {
	return g != nil && g.EffectiveRoutingScope() == GroupRoutingScopeVideo
}

// VIPUsageSnapshot is persisted in the billing outbox, not derived from the debit.
type VIPUsageSnapshot struct {
	BusinessDay   string
	Points        float64
	BeforeVIPRate float64
}

func (s *MembershipService) vipUsage(ctx context.Context, user *User, key *APIKey, video bool) *VIPUsageSnapshot {
	if s == nil || user == nil || key == nil || key.GroupID == nil || video || vipIsVideoGroup(key.Group) {
		return nil
	}
	p, err := s.vipPricing(ctx, user.ID)
	if err != nil || !p.settings.Enabled {
		return nil
	}
	for _, r := range p.settings.GroupRules {
		if r.GroupID == *key.GroupID && !r.Excluded {
			return &VIPUsageSnapshot{BusinessDay: apptimezone.StartOfDay(p.at).Format(time.DateOnly)}
		}
	}
	return nil
}

type VIPState struct {
	Points            float64
	Recharge          *VIPGrant
	Admin             []VIPGrant
	FollowConcurrency bool
	GroupOverrideFinalPrice bool
	GroupRates map[int64]float64 // non-nil when read alongside the policy from the same DB snapshot
}

type vipRepository interface {
	LoadVIPSettings(context.Context) (VIPSettings, error)
	SaveVIPSettings(context.Context, VIPSettings) (VIPSettings, error)
	LoadVIPState(context.Context, int64, time.Time, time.Time, time.Time) (VIPState, error)
	CreateVIPGrant(context.Context, int64, int64, time.Time, VIPGrantInput) (int64, error)
	RevokeVIPGrant(context.Context, int64, int64, int64, time.Time, VIPGrantInput) error
	RecalculateVIPRecharge(context.Context, int64, int64, time.Time, VIPSettings) error
}

var ErrVIPVersion = infraerrors.Conflict("VIP_VERSION_CONFLICT", "VIP settings changed; reload before saving")
var ErrVIPGrantConflict = infraerrors.Conflict("VIP_GRANT_CONFLICT", "Conflicting grant request")
var ErrVIPGrantNotFound = infraerrors.NotFound("VIP_GRANT_NOT_FOUND", "Active grant not found")
var ErrVIPUnavailable = infraerrors.ServiceUnavailable("VIP_UNAVAILABLE", "Membership is unavailable")

func vipPtr[T any](v T) *T { return &v }

func DefaultVIPSettings() VIPSettings {
	usage := [...]float64{0, 100, 250, 500, 1000}
	recharge := [...]float64{0, 200, 500, 1000, 2000}
	factors := [...]float64{1, .95, .90, .85, .80}
	s := VIPSettings{Version: 1, Tiers: make([]VIPTier, 5), GroupRules: []VIPGroupRule{}}
	for i := range s.Tiers {
		s.Tiers[i] = VIPTier{Level: i + 1, UsageThreshold: usage[i], Concurrency: 50 << i, RPM: 120 << i, DiscountFactor: factors[i]}
		if i > 0 {
			s.Tiers[i].RechargeThreshold = &recharge[i]
		}
	}
	return s
}

func (s *MembershipService) GetVIPSettings(ctx context.Context) (VIPSettings, error) {
	if r, ok := s.repo.(vipRepository); ok {
		return r.LoadVIPSettings(ctx)
	}
	return DefaultVIPSettings(), nil
}

func (s *MembershipService) UpdateVIPSettings(ctx context.Context, c VIPSettings) (VIPSettings, error) {
	bad := infraerrors.BadRequest("VIP_INVALID_SETTINGS", "Invalid membership tier or group rules")
	if c.Version < 1 || len(c.Tiers) != 5 {
		return VIPSettings{}, bad
	}
	valid := func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
	for i, t := range c.Tiers {
		if t.Level != i+1 || !valid(t.UsageThreshold) || t.Concurrency <= 0 || t.RPM <= 0 || !valid(t.DiscountFactor) || t.DiscountFactor <= 0 || t.DiscountFactor > 1 {
			return VIPSettings{}, bad
		}
		if i == 0 {
			if t.UsageThreshold != 0 || t.RechargeThreshold != nil || t.DiscountFactor != 1 {
				return VIPSettings{}, bad
			}
			continue
		}
		if t.UsageThreshold <= c.Tiers[i-1].UsageThreshold || t.DiscountFactor > c.Tiers[i-1].DiscountFactor || t.RechargeThreshold == nil || !valid(*t.RechargeThreshold) || *t.RechargeThreshold <= 0 || (i > 1 && *t.RechargeThreshold <= *c.Tiers[i-1].RechargeThreshold) {
			return VIPSettings{}, bad
		}
	}
	if c.GroupRules == nil {
		c.GroupRules = []VIPGroupRule{}
	}
	seen := make(map[int64]bool, len(c.GroupRules))
	for i := range c.GroupRules {
		r := &c.GroupRules[i]
		if r.GroupID <= 0 || seen[r.GroupID] {
			return VIPSettings{}, bad
		}
		seen[r.GroupID] = true
		if r.MinFactor == nil {
			r.MinFactor = vipPtr(.80)
		}
		if r.MaxFactor == nil {
			r.MaxFactor = vipPtr(1.0)
		}
		if !valid(*r.MinFactor) || !valid(*r.MaxFactor) || *r.MinFactor <= 0 || *r.MinFactor > *r.MaxFactor || *r.MaxFactor > 1 {
			return VIPSettings{}, bad
		}
	}
	if r, ok := s.repo.(vipRepository); ok {
		return r.SaveVIPSettings(ctx, c)
	}
	return VIPSettings{}, ErrVIPUnavailable
}

func vipWindow(now time.Time) (time.Time, time.Time) {
	end := apptimezone.StartOfDay(now)
	return end.AddDate(0, 0, -7), end
}

func vipStatusAt(c VIPSettings, state VIPState, user *User, now time.Time, admin bool) VIPStatus {
	start, end := vipWindow(now)
	st := VIPStatus{Enabled: c.Enabled, EffectiveLevel: 1, UsageLevel: 1, Timezone: end.Location().String(), WindowStart: start, WindowEnd: end, Points: state.Points, Concurrency: user.Concurrency, RPM: user.RPMLimit, RatePolicyEnabled: c.RatePolicyEnabled, Tiers: c.Tiers, Groups: []VIPGroup{}}
	for _, t := range c.Tiers {
		if state.Points >= t.UsageThreshold {
			st.UsageLevel = t.Level
		} else {
			st.NextLevel, st.NextThreshold, st.Remaining = vipPtr(t.Level), vipPtr(t.UsageThreshold), vipPtr(t.UsageThreshold-state.Points)
			break
		}
	}
	if state.Recharge != nil {
		st.RechargeLevel, st.RechargeExpiresAt = vipPtr(state.Recharge.Level), state.Recharge.ExpiresAt
	}
	if len(state.Admin) > 0 {
		st.AdminLevel, st.AdminExpiresAt = vipPtr(state.Admin[0].Level), state.Admin[0].ExpiresAt
		st.AdminPermanent = state.Admin[0].Permanent
	}
	if admin {
		if state.Admin == nil {
			state.Admin = []VIPGrant{}
		}
		st.ActiveGrants = &state.Admin
	}
	if c.Enabled {
		st.EffectiveLevel = max(st.UsageLevel, max(derefVIPInt(st.RechargeLevel), derefVIPInt(st.AdminLevel)))
		tier := c.Tiers[st.EffectiveLevel-1]
		if state.FollowConcurrency {
			st.Concurrency = tier.Concurrency
		}
		if st.RPM <= 0 || tier.RPM < st.RPM {
			st.RPM = tier.RPM
		}
	}
	return st
}

func derefVIPInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func vipGroupFactor(c VIPSettings, tier VIPTier, groupID int64, video, finalOverride bool) (float64, string) {
	if video {
		return 1, "video"
	}
	if !c.Enabled {
		return 1, "membership_disabled"
	}
	for _, r := range c.GroupRules {
		if r.GroupID != groupID {
			continue
		}
		if r.Excluded {
			return 1, "excluded_by_admin"
		}
		if !c.RatePolicyEnabled {
			return 1, "rate_policy_disabled"
		}
		if finalOverride { return 1, "group_override_final_price" }
		return math.Max(*r.MinFactor, math.Min(*r.MaxFactor, tier.DiscountFactor)), ""
	}
	return 1, "not_participating"
}

func (s *MembershipService) VIPState(ctx context.Context, userID int64, at time.Time) (VIPState, error) {
	start, end := vipWindow(at)
	if r, ok := s.repo.(vipRepository); ok {
		return r.LoadVIPState(ctx, userID, at, start, end)
	}
	return VIPState{}, nil
}

func (s *MembershipService) GetVIPStatus(ctx context.Context, user *User, groups []Group, rates map[int64]float64, admin bool) (VIPStatus, error) {
	c, err := s.GetVIPSettings(ctx)
	if err != nil {
		return VIPStatus{}, err
	}
	now := apptimezone.Now()
	state, err := s.VIPState(ctx, user.ID, now)
	if err != nil {
		return VIPStatus{}, err
	}
	st := vipStatusAt(c, state, user, now, admin)
	if state.GroupRates != nil { rates = state.GroupRates }
	for _, g := range groups {
		base := g.RateMultiplier
		r, explicit := rates[g.ID]
		if explicit { base = r }
		st.Groups = append(st.Groups, vipGroupStatus(c, g, base, st.EffectiveLevel, state.GroupOverrideFinalPrice && explicit))
	}
	return st, nil
}

func vipGroupStatus(c VIPSettings, g Group, base float64, effectiveLevel int, finalOverride bool) VIPGroup {
	out := VIPGroup{ID: g.ID, Name: g.Name, BaseMultiplier: base, TierMultipliers: make([]VIPTierMultiplier, 0, len(c.Tiers))}
	video := vipIsVideoGroup(&g)
	for _, tier := range c.Tiers {
		factor, reason := vipGroupFactor(c, tier, g.ID, video, finalOverride)
		rate := base * factor
		out.TierMultipliers = append(out.TierMultipliers, VIPTierMultiplier{Level: tier.Level, EffectiveMultiplier: rate})
		if tier.Level == effectiveLevel {
			out.EffectiveMultiplier, out.Eligible, out.ExclusionReason = rate, reason == "", reason
		}
	}
	return out
}

func (s *MembershipService) CreateVIPGrant(ctx context.Context, userID, actorID int64, in VIPGrantInput) (int64, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.RequestID = strings.TrimSpace(in.RequestID)
	now := apptimezone.Now()
	if actorID <= 0 || userID <= 0 || in.Level < 1 || in.Level > 5 || !in.validExpiration() || len(in.Reason) == 0 || len(in.Reason) > 1000 || len(in.RequestID) == 0 || len(in.RequestID) > 128 {
		return 0, infraerrors.BadRequest("VIP_INVALID_GRANT", "Invalid membership grant")
	}
	if r, ok := s.repo.(vipRepository); ok {
		return r.CreateVIPGrant(ctx, userID, actorID, now, in)
	}
	return 0, ErrVIPUnavailable
}

func (s *MembershipService) RevokeVIPGrant(ctx context.Context, userID, grantID, actorID int64, in VIPGrantInput) error {
	in.Reason = strings.TrimSpace(in.Reason)
	in.RequestID = strings.TrimSpace(in.RequestID)
	if actorID <= 0 || userID <= 0 || grantID <= 0 || len(in.Reason) == 0 || len(in.Reason) > 1000 || len(in.RequestID) == 0 || len(in.RequestID) > 128 {
		return infraerrors.BadRequest("VIP_INVALID_GRANT", "Invalid membership revocation")
	}
	if r, ok := s.repo.(vipRepository); ok {
		return r.RevokeVIPGrant(ctx, userID, grantID, actorID, apptimezone.Now(), in)
	}
	return ErrVIPUnavailable
}

func (s *MembershipService) reconcileVIPRecharge(ctx context.Context) error {
	r, ok := s.repo.(interface {
		ReconcileVIPRecharge(context.Context, VIPSettings) error
	})
	if !ok {
		return nil
	}
	c, err := s.GetVIPSettings(ctx)
	if err != nil {
		return err
	}
	return r.ReconcileVIPRecharge(ctx, c)
}

func (s *MembershipService) RecalculateVIPRecharge(ctx context.Context, userID, orderID int64, at time.Time) error {
	r, ok := s.repo.(vipRepository)
	if !ok {
		return nil
	}
	c, err := s.GetVIPSettings(ctx)
	if err != nil {
		return err
	}
	return r.RecalculateVIPRecharge(ctx, userID, orderID, at, c)
}
