package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/dgraph-io/ristretto"
)

const apiKeyAuthSnapshotVersion = 25 // v25: include group reasoning effort ceilings and over-limit actions

type apiKeyAuthCacheConfig struct {
	l1Size        int
	l1TTL         time.Duration
	l2TTL         time.Duration
	negativeTTL   time.Duration
	jitterPercent int
	singleflight  bool
}

func newAPIKeyAuthCacheConfig(cfg *config.Config) apiKeyAuthCacheConfig {
	if cfg == nil {
		return apiKeyAuthCacheConfig{}
	}
	auth := cfg.APIKeyAuth
	return apiKeyAuthCacheConfig{
		l1Size:        auth.L1Size,
		l1TTL:         time.Duration(auth.L1TTLSeconds) * time.Second,
		l2TTL:         time.Duration(auth.L2TTLSeconds) * time.Second,
		negativeTTL:   time.Duration(auth.NegativeTTLSeconds) * time.Second,
		jitterPercent: auth.JitterPercent,
		singleflight:  auth.Singleflight,
	}
}

func (c apiKeyAuthCacheConfig) l1Enabled() bool {
	return c.l1Size > 0 && c.l1TTL > 0
}

func (c apiKeyAuthCacheConfig) l2Enabled() bool {
	return c.l2TTL > 0
}

func (c apiKeyAuthCacheConfig) negativeEnabled() bool {
	return c.negativeTTL > 0
}

// jitterTTL 为缓存 TTL 添加抖动，避免多个请求在同一时刻同时过期触发集中回源。
// 这里直接使用 rand/v2 的顶层函数：并发安全，无需全局互斥锁。
func (c apiKeyAuthCacheConfig) jitterTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return ttl
	}
	if c.jitterPercent <= 0 {
		return ttl
	}
	percent := c.jitterPercent
	if percent > 100 {
		percent = 100
	}
	delta := float64(percent) / 100
	randVal := rand.Float64()
	factor := 1 - delta + randVal*(2*delta)
	if factor <= 0 {
		return ttl
	}
	return time.Duration(float64(ttl) * factor)
}

func (s *APIKeyService) initAuthCache(cfg *config.Config) {
	s.authCfg = newAPIKeyAuthCacheConfig(cfg)
	if !s.authCfg.l1Enabled() {
		return
	}
	cache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: int64(s.authCfg.l1Size) * 10,
		MaxCost:     int64(s.authCfg.l1Size),
		BufferItems: 64,
	})
	if err != nil {
		return
	}
	s.authCacheL1 = cache
}

// StartAuthCacheInvalidationSubscriber starts the Pub/Sub subscriber for L1 cache invalidation.
// This should be called after the service is fully initialized.
func (s *APIKeyService) StartAuthCacheInvalidationSubscriber(ctx context.Context) {
	if s.cache == nil || s.authCacheL1 == nil {
		return
	}
	if err := s.cache.SubscribeAuthCacheInvalidation(ctx, func(cacheKey string) {
		s.authCacheL1.Del(cacheKey)
	}); err != nil {
		// Log but don't fail - L1 cache will still work, just without cross-instance invalidation
		slog.Warn("failed to start auth cache invalidation subscriber", "error", err)
	}
}

func (s *APIKeyService) authCacheKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *APIKeyService) getAuthCacheEntry(ctx context.Context, cacheKey string) (*APIKeyAuthCacheEntry, bool) {
	if s.authCacheL1 != nil {
		if val, ok := s.authCacheL1.Get(cacheKey); ok {
			if entry, ok := val.(*APIKeyAuthCacheEntry); ok {
				if authCacheEntryExpired(entry, time.Now()) {
					s.authCacheL1.Del(cacheKey)
				} else {
					return entry, true
				}
			}
		}
	}
	if s.cache == nil || !s.authCfg.l2Enabled() {
		return nil, false
	}
	entry, err := s.cache.GetAuthCache(ctx, cacheKey)
	if err != nil {
		return nil, false
	}
	// Do not promote an obsolete snapshot into L1 while a fresh repository
	// snapshot is being loaded. Ristretto admission is asynchronous.
	if entry != nil && entry.Snapshot != nil && entry.Snapshot.Version != apiKeyAuthSnapshotVersion {
		return nil, false
	}
	if authCacheEntryExpired(entry, time.Now()) {
		_ = s.cache.DeleteAuthCache(ctx, cacheKey)
		return nil, false
	}
	s.setAuthCacheL1(cacheKey, entry)
	return entry, true
}

func authCacheEntryExpired(entry *APIKeyAuthCacheEntry, now time.Time) bool {
	if entry == nil || entry.NotFound || entry.Snapshot == nil {
		return false
	}
	snapshot := entry.Snapshot
	if (snapshot.ManagedSourceType == APIKeyManagedSourceCafeRoomSeat || snapshot.ManagedSourceType == APIKeyManagedSourceCafeRoomMembership) && snapshot.PinnedAccountID > 0 &&
		(snapshot.ManagedBindingID <= 0 || snapshot.ManagedBindingExpiresAt == nil) {
		return true
	}
	return snapshot.ManagedBindingExpiresAt != nil && !now.Before(*snapshot.ManagedBindingExpiresAt)
}

func authCacheTTLUntilBindingExpiry(entry *APIKeyAuthCacheEntry, ttl time.Duration, now time.Time) time.Duration {
	if ttl <= 0 || entry == nil || entry.NotFound || entry.Snapshot == nil || entry.Snapshot.ManagedBindingExpiresAt == nil {
		return ttl
	}
	if now.IsZero() {
		now = time.Now()
	}
	remaining := entry.Snapshot.ManagedBindingExpiresAt.Sub(now)
	if remaining <= 0 {
		return 0
	}
	if remaining < ttl {
		return remaining
	}
	return ttl
}

func (s *APIKeyService) authCacheTTL(entry *APIKeyAuthCacheEntry, ttl time.Duration) time.Duration {
	ttl = authCacheTTLUntilBindingExpiry(entry, ttl, time.Now())
	if ttl <= 0 {
		return ttl
	}
	ttl = s.authCfg.jitterTTL(ttl)
	// Jitter must never extend a Cafe Binding beyond its authoritative expiry.
	return authCacheTTLUntilBindingExpiry(entry, ttl, time.Now())
}

func (s *APIKeyService) setAuthCacheL1(cacheKey string, entry *APIKeyAuthCacheEntry) {
	if s.authCacheL1 == nil || entry == nil {
		return
	}
	ttl := s.authCfg.l1TTL
	if entry.NotFound && s.authCfg.negativeTTL > 0 && s.authCfg.negativeTTL < ttl {
		ttl = s.authCfg.negativeTTL
	}
	ttl = s.authCacheTTL(entry, ttl)
	if ttl <= 0 {
		return
	}
	_ = s.authCacheL1.SetWithTTL(cacheKey, entry, 1, ttl)
}

func (s *APIKeyService) setAuthCacheEntry(ctx context.Context, cacheKey string, entry *APIKeyAuthCacheEntry, ttl time.Duration) {
	if entry == nil {
		return
	}
	s.setAuthCacheL1(cacheKey, entry)
	if s.cache == nil || !s.authCfg.l2Enabled() {
		return
	}
	ttl = s.authCacheTTL(entry, ttl)
	if ttl <= 0 {
		return
	}
	_ = s.cache.SetAuthCache(ctx, cacheKey, entry, ttl)
}

func (s *APIKeyService) deleteAuthCache(ctx context.Context, cacheKey string) {
	if s.authCacheL1 != nil {
		s.authCacheL1.Del(cacheKey)
	}
	if s.cache == nil {
		return
	}
	_ = s.cache.DeleteAuthCache(ctx, cacheKey)
	// Publish invalidation message to other instances
	_ = s.cache.PublishAuthCacheInvalidation(ctx, cacheKey)
}

func (s *APIKeyService) loadAuthCacheEntry(ctx context.Context, key, cacheKey string) (*APIKeyAuthCacheEntry, error) {
	apiKey, err := s.apiKeyRepo.GetByKeyForAuth(ctx, key)
	if err != nil {
		if errors.Is(err, ErrAPIKeyNotFound) {
			entry := &APIKeyAuthCacheEntry{NotFound: true}
			if s.authCfg.negativeEnabled() {
				s.setAuthCacheEntry(ctx, cacheKey, entry, s.authCfg.negativeTTL)
			}
			return entry, nil
		}
		return nil, fmt.Errorf("get api key: %w", err)
	}
	apiKey.Key = key
	snapshot := s.snapshotFromAPIKey(ctx, apiKey)
	if snapshot == nil {
		return nil, fmt.Errorf("get api key: %w", ErrAPIKeyNotFound)
	}
	entry := &APIKeyAuthCacheEntry{Snapshot: snapshot}
	s.setAuthCacheEntry(ctx, cacheKey, entry, s.authCfg.l2TTL)
	return entry, nil
}

func (s *APIKeyService) applyAuthCacheEntry(key string, entry *APIKeyAuthCacheEntry) (*APIKey, bool, error) {
	if entry == nil {
		return nil, false, nil
	}
	if entry.NotFound {
		return nil, true, ErrAPIKeyNotFound
	}
	if entry.Snapshot == nil {
		return nil, false, nil
	}
	if authCacheEntryExpired(entry, time.Now()) {
		return nil, false, nil
	}
	if entry.Snapshot.Version != apiKeyAuthSnapshotVersion {
		return nil, false, nil
	}
	return s.snapshotToAPIKey(key, entry.Snapshot), true, nil
}

func (s *APIKeyService) snapshotFromAPIKey(ctx context.Context, apiKey *APIKey) *APIKeyAuthSnapshot {
	if apiKey == nil || apiKey.User == nil {
		return nil
	}
	snapshot := &APIKeyAuthSnapshot{
		Version:                 apiKeyAuthSnapshotVersion,
		APIKeyID:                apiKey.ID,
		UserID:                  apiKey.UserID,
		PinnedAccountID:         apiKey.PinnedAccountID,
		ManagedBindingID:        apiKey.ManagedBindingID,
		ManagedBindingExpiresAt: apiKey.ManagedBindingExpiresAt,
		ManagedSourceType:       apiKey.ManagedSourceType,
		ManagedSourceID:         apiKey.ManagedSourceID,
		GroupID:                 apiKey.GroupID,
		MultiGroupRoutes:        apiKey.MultiGroupRoutes,
		AccountPoolStrategy:     NormalizeAccountPoolStrategy(apiKey.AccountPoolStrategy),
		RiskAlertsMuted:         apiKey.RiskAlertsMuted,
		OpenAIFastPolicy:        NormalizeAPIKeyOpenAIFastPolicy(apiKey.OpenAIFastPolicy),
		Name:                    apiKey.Name,
		Status:                  apiKey.Status,
		IPWhitelist:             apiKey.IPWhitelist,
		IPBlacklist:             apiKey.IPBlacklist,
		Quota:                   apiKey.Quota,
		QuotaUsed:               apiKey.QuotaUsed,
		ExpiresAt:               apiKey.ExpiresAt,
		RateLimit5h:             apiKey.RateLimit5h,
		RateLimit1d:             apiKey.RateLimit1d,
		RateLimit7d:             apiKey.RateLimit7d,
		TokenMultiplierCap:      apiKey.TokenMultiplierCap,
		User: APIKeyAuthUserSnapshot{
			ID:                         apiKey.User.ID,
			Status:                     apiKey.User.Status,
			Role:                       apiKey.User.Role,
			Balance:                    apiKey.User.Balance,
			Concurrency:                apiKey.User.Concurrency,
			AllowedGroups:              apiKey.User.AllowedGroups,
			Email:                      apiKey.User.Email,
			Username:                   apiKey.User.Username,
			KeyRiskAlertsEnabled:       apiKey.User.KeyRiskAlertsEnabled,
			BalanceNotifyEnabled:       apiKey.User.BalanceNotifyEnabled,
			BalanceNotifyThresholdType: apiKey.User.BalanceNotifyThresholdType,
			BalanceNotifyThreshold:     apiKey.User.BalanceNotifyThreshold,
			BalanceNotifyExtraEmails:   apiKey.User.BalanceNotifyExtraEmails,
			TotalRecharged:             apiKey.User.TotalRecharged,
			RPMLimit:                   apiKey.User.RPMLimit,
		},
	}

	// 填充 (user, group) RPM override —— snapshot 构建时查一次 DB，后续请求零 DB 往返。
	if apiKey.GroupID != nil && *apiKey.GroupID > 0 && s.userGroupRateRepo != nil {
		override, err := s.userGroupRateRepo.GetRPMOverrideByUserAndGroup(ctx, apiKey.UserID, *apiKey.GroupID)
		if err == nil {
			snapshot.User.UserGroupRPMOverrideGroupID = *apiKey.GroupID
			snapshot.User.UserGroupRPMOverride = override
		}
	}
	if apiKey.Group != nil {
		snapshot.Group = apiKeyAuthGroupSnapshotFromGroup(apiKey.Group)
	}
	if len(apiKey.MultiGroupRouteGroups) > 0 {
		snapshot.RouteGroups = make([]APIKeyAuthGroupSnapshot, 0, len(apiKey.MultiGroupRouteGroups))
		for _, group := range apiKey.MultiGroupRouteGroups {
			if group == nil {
				continue
			}
			if groupSnapshot := apiKeyAuthGroupSnapshotFromGroup(group); groupSnapshot != nil {
				snapshot.RouteGroups = append(snapshot.RouteGroups, *groupSnapshot)
			}
		}
	}
	return snapshot
}

func apiKeyAuthGroupSnapshotFromGroup(group *Group) *APIKeyAuthGroupSnapshot {
	if group == nil {
		return nil
	}
	return &APIKeyAuthGroupSnapshot{
		ID:                              group.ID,
		Name:                            group.Name,
		Platform:                        group.Platform,
		AccessMode:                      group.AccessMode,
		IsExclusive:                     group.IsExclusive,
		Status:                          group.Status,
		SubscriptionType:                group.SubscriptionType,
		RoutingScope:                    group.EffectiveRoutingScope(),
		RateMultiplier:                  group.RateMultiplier,
		DailyLimitUSD:                   group.DailyLimitUSD,
		WeeklyLimitUSD:                  group.WeeklyLimitUSD,
		MonthlyLimitUSD:                 group.MonthlyLimitUSD,
		AllowImageGeneration:            group.AllowImageGeneration,
		ImageRateIndependent:            group.ImageRateIndependent,
		ImageRateMultiplier:             group.ImageRateMultiplier,
		ImagePrice1K:                    group.ImagePrice1K,
		ImagePrice2K:                    group.ImagePrice2K,
		ImagePrice4K:                    group.ImagePrice4K,
		ClaudeCodeOnly:                  group.ClaudeCodeOnly,
		FallbackGroupID:                 group.FallbackGroupID,
		FallbackGroupIDOnInvalidRequest: group.FallbackGroupIDOnInvalidRequest,
		ModelRouting:                    group.ModelRouting,
		ModelRoutingEnabled:             group.ModelRoutingEnabled,
		ModelMatchPatterns:              NormalizeGroupModelMatchPatterns(group.ModelMatchPatterns),
		MCPXMLInject:                    group.MCPXMLInject,
		SupportedModelScopes:            group.SupportedModelScopes,
		ForceOpenAIFast:                 group.ForceOpenAIFast,
		ForceOpenAIUltrafast:            group.ForceOpenAIUltrafast,
		MaxReasoningEffort:              group.MaxReasoningEffort,
		MaxReasoningEffortOverLimit:     group.MaxReasoningEffortOverLimit,
		AllowMessagesDispatch:           group.AllowMessagesDispatch,
		AllowLive:                       group.AllowLive,
		DefaultMappedModel:              group.DefaultMappedModel,
		MessagesDispatchModelConfig:     group.MessagesDispatchModelConfig,
		ModelsListConfig:                group.ModelsListConfig,
		RPMLimit:                        group.RPMLimit,
		PeakRateEnabled:                 group.PeakRateEnabled,
		PeakStart:                       group.PeakStart,
		PeakEnd:                         group.PeakEnd,
		PeakRateMultiplier:              group.PeakRateMultiplier,
		LongContextPricingEnabled:       group.LongContextPricingEnabled,
	}
}

func (s *APIKeyService) snapshotToAPIKey(key string, snapshot *APIKeyAuthSnapshot) *APIKey {
	if snapshot == nil {
		return nil
	}
	apiKey := &APIKey{
		ID:                      snapshot.APIKeyID,
		UserID:                  snapshot.UserID,
		PinnedAccountID:         snapshot.PinnedAccountID,
		ManagedBindingID:        snapshot.ManagedBindingID,
		ManagedBindingExpiresAt: snapshot.ManagedBindingExpiresAt,
		ManagedSourceType:       snapshot.ManagedSourceType,
		ManagedSourceID:         snapshot.ManagedSourceID,
		GroupID:                 snapshot.GroupID,
		MultiGroupRoutes:        snapshot.MultiGroupRoutes,
		AccountPoolStrategy:     NormalizeAccountPoolStrategy(snapshot.AccountPoolStrategy),
		RiskAlertsMuted:         snapshot.RiskAlertsMuted,
		OpenAIFastPolicy:        NormalizeAPIKeyOpenAIFastPolicy(snapshot.OpenAIFastPolicy),
		Key:                     key,
		Name:                    snapshot.Name,
		Status:                  snapshot.Status,
		IPWhitelist:             snapshot.IPWhitelist,
		IPBlacklist:             snapshot.IPBlacklist,
		Quota:                   snapshot.Quota,
		QuotaUsed:               snapshot.QuotaUsed,
		ExpiresAt:               snapshot.ExpiresAt,
		RateLimit5h:             snapshot.RateLimit5h,
		RateLimit1d:             snapshot.RateLimit1d,
		RateLimit7d:             snapshot.RateLimit7d,
		TokenMultiplierCap:      snapshot.TokenMultiplierCap,
		User: &User{
			ID:                          snapshot.User.ID,
			Status:                      snapshot.User.Status,
			Role:                        snapshot.User.Role,
			Balance:                     snapshot.User.Balance,
			Concurrency:                 snapshot.User.Concurrency,
			AllowedGroups:               snapshot.User.AllowedGroups,
			Email:                       snapshot.User.Email,
			Username:                    snapshot.User.Username,
			KeyRiskAlertsEnabled:        snapshot.User.KeyRiskAlertsEnabled,
			BalanceNotifyEnabled:        snapshot.User.BalanceNotifyEnabled,
			BalanceNotifyThresholdType:  snapshot.User.BalanceNotifyThresholdType,
			BalanceNotifyThreshold:      snapshot.User.BalanceNotifyThreshold,
			BalanceNotifyExtraEmails:    snapshot.User.BalanceNotifyExtraEmails,
			TotalRecharged:              snapshot.User.TotalRecharged,
			RPMLimit:                    snapshot.User.RPMLimit,
			UserGroupRPMOverrideGroupID: snapshot.User.UserGroupRPMOverrideGroupID,
			UserGroupRPMOverride:        snapshot.User.UserGroupRPMOverride,
		},
	}
	if snapshot.Group != nil {
		apiKey.Group = groupFromAPIKeyAuthSnapshot(snapshot.Group)
	}
	if len(snapshot.RouteGroups) > 0 {
		apiKey.MultiGroupRouteGroups = make([]*Group, 0, len(snapshot.RouteGroups))
		for i := range snapshot.RouteGroups {
			apiKey.MultiGroupRouteGroups = append(apiKey.MultiGroupRouteGroups, groupFromAPIKeyAuthSnapshot(&snapshot.RouteGroups[i]))
		}
	}
	s.compileAPIKeyIPRules(apiKey)
	return apiKey
}

func groupFromAPIKeyAuthSnapshot(snapshot *APIKeyAuthGroupSnapshot) *Group {
	if snapshot == nil {
		return nil
	}
	return &Group{
		ID:                              snapshot.ID,
		Name:                            snapshot.Name,
		Platform:                        snapshot.Platform,
		AccessMode:                      snapshot.AccessMode,
		IsExclusive:                     snapshot.IsExclusive,
		Status:                          snapshot.Status,
		Hydrated:                        true,
		SubscriptionType:                snapshot.SubscriptionType,
		RoutingScope:                    NormalizeGroupRoutingScope(snapshot.RoutingScope, snapshot.AllowImageGeneration),
		RateMultiplier:                  snapshot.RateMultiplier,
		DailyLimitUSD:                   snapshot.DailyLimitUSD,
		WeeklyLimitUSD:                  snapshot.WeeklyLimitUSD,
		MonthlyLimitUSD:                 snapshot.MonthlyLimitUSD,
		AllowImageGeneration:            snapshot.AllowImageGeneration,
		ImageRateIndependent:            snapshot.ImageRateIndependent,
		ImageRateMultiplier:             snapshot.ImageRateMultiplier,
		ImagePrice1K:                    snapshot.ImagePrice1K,
		ImagePrice2K:                    snapshot.ImagePrice2K,
		ImagePrice4K:                    snapshot.ImagePrice4K,
		ClaudeCodeOnly:                  snapshot.ClaudeCodeOnly,
		FallbackGroupID:                 snapshot.FallbackGroupID,
		FallbackGroupIDOnInvalidRequest: snapshot.FallbackGroupIDOnInvalidRequest,
		ModelRouting:                    snapshot.ModelRouting,
		ModelRoutingEnabled:             snapshot.ModelRoutingEnabled,
		ModelMatchPatterns:              NormalizeGroupModelMatchPatterns(snapshot.ModelMatchPatterns),
		MCPXMLInject:                    snapshot.MCPXMLInject,
		SupportedModelScopes:            snapshot.SupportedModelScopes,
		ForceOpenAIFast:                 snapshot.ForceOpenAIFast,
		ForceOpenAIUltrafast:            snapshot.ForceOpenAIUltrafast,
		MaxReasoningEffort:              snapshot.MaxReasoningEffort,
		MaxReasoningEffortOverLimit:     snapshot.MaxReasoningEffortOverLimit,
		AllowMessagesDispatch:           snapshot.AllowMessagesDispatch,
		AllowLive:                       snapshot.AllowLive,
		DefaultMappedModel:              snapshot.DefaultMappedModel,
		MessagesDispatchModelConfig:     snapshot.MessagesDispatchModelConfig,
		ModelsListConfig:                snapshot.ModelsListConfig,
		RPMLimit:                        snapshot.RPMLimit,
		PeakRateEnabled:                 snapshot.PeakRateEnabled,
		PeakStart:                       snapshot.PeakStart,
		PeakEnd:                         snapshot.PeakEnd,
		PeakRateMultiplier:              snapshot.PeakRateMultiplier,
		LongContextPricingEnabled:       snapshot.LongContextPricingEnabled,
	}
}
