package service

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/shopspring/decimal"
)

type VideoRetailPrices struct {
	ObservedAt time.Time          `json:"observed_at"`
	AmountUnit string             `json:"amount_unit"`
	Items      []VideoRetailPrice `json:"items"`
}

type VideoRetailSpecification struct {
	Provider          string `json:"provider"`
	Model             string `json:"model"`
	Resolution        string `json:"resolution"`
	HasReferenceVideo bool   `json:"has_reference_video"`
}

type VideoRetailPrice struct {
	VideoRetailSpecification
	BillingUnit *string `json:"billing_unit"`
	UnitPrice   *string `json:"unit_price"`
	PricingMode string  `json:"pricing_mode,omitempty"`
	QuoteStatus string  `json:"quote_status"`
}

type v2VideoRetailAdmission interface {
	AllowsVideoRetailV2(ctx context.Context, userID, keyID, groupID, accountID int64) (bool, error)
}

const retailArkPath = "/api/v3/contents/generations/tasks"

func (s *OpenAIGatewayService) ReadVideoRetailPrices(ctx context.Context, key *APIKey, subs *SubscriptionService, ledger GlobalAIOPCV2Ledger, at time.Time) (VideoRetailPrices, error) {
	out := VideoRetailPrices{ObservedAt: at.UTC(), AmountUnit: VideoRetailAmountUnit, Items: []VideoRetailPrice{}}
	if key == nil || key.User == nil || !key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() || (key.IsCafeRoomManaged() && key.PinnedAccountID <= 0) {
		return out, nil
	}
	if s == nil || s.accountRepo == nil {
		return out, errors.New("video account storage unavailable")
	}
	simple := s.cfg != nil && s.cfg.RunMode == config.RunModeSimple
	if !simple && key.HasRateLimits() {
		if s.billingCacheService == nil || s.billingCacheService.apiKeyRateLimitLoader == nil {
			return out, ErrBillingServiceUnavailable
		}
		limits, err := s.billingCacheService.apiKeyRateLimitLoader.GetRateLimitData(ctx, key.ID)
		if err != nil {
			return out, err
		}
		if limits == nil {
			return out, ErrBillingServiceUnavailable
		}
		if (key.RateLimit5h > 0 && limits.EffectiveUsage5h() >= key.RateLimit5h) ||
			(key.RateLimit1d > 0 && limits.EffectiveUsage1d() >= key.RateLimit1d) ||
			(key.RateLimit7d > 0 && limits.EffectiveUsage7d() >= key.RateLimit7d) {
			return out, nil
		}
	}
	groups := key.routeGroupsByID()
	prices := map[VideoRetailSpecification]VideoRetailPrice{}
	v2Multiplier := s.GlobalAIOPCV2Multiplier(ctx)
	officialMultiplier := NewGlobalAIOPCV2OfficialMultiplier(ctx, s.settingService)
	pool := NormalizeAccountPoolStrategy(key.AccountPoolStrategy)
	for id, group := range groups {
		if group.Platform != PlatformOpenAI || !group.IsActive() || !GroupAllowsImageGeneration(group) {
			continue
		}
		if !group.IsSubscriptionType() {
			if !key.User.CanBindGroup(id, group.IsExclusive) {
				continue
			}
		} else if !simple {
			if subs == nil {
				continue
			}
			sub, err := subs.GetActiveSubscription(ctx, key.UserID, id)
			if errors.Is(err, ErrSubscriptionNotFound) || errors.Is(err, ErrSubscriptionExpired) || errors.Is(err, ErrSubscriptionSuspended) {
				continue
			}
			if err != nil {
				return out, err
			}
			if sub == nil {
				continue
			}
			copy := *sub // Validation adjusts expired usage windows in memory.
			if _, err = subs.ValidateAndCheckLimits(&copy, group); err != nil {
				continue
			}
		}
		routed := *key
		routed.GroupID, routed.Group = &id, group
		if key.GroupID == nil || *key.GroupID != id {
			u := *key.User
			u.UserGroupRPMOverrideGroupID, u.UserGroupRPMOverride = 0, nil
			routed.User = &u
		}
		if key.TokenMultiplierCap > 0 {
			if s.billingCacheService == nil {
				return out, ErrBillingServiceUnavailable
			}
			if err := s.billingCacheService.checkTokenMultiplierCap(ctx, routed.User, &routed, group); err != nil {
				if errors.Is(err, ErrBillingServiceUnavailable) {
					return out, err
				}
				continue
			}
		}
		var accounts []Account
		if key.PinnedAccountID > 0 {
			a, err := s.accountRepo.GetByID(ctx, key.PinnedAccountID)
			if errors.Is(err, ErrAccountNotFound) {
				continue
			}
			if err != nil {
				return out, err
			}
			if a != nil && openAIStickyAccountMatchesGroup(a, &id) {
				accounts = []Account{*a}
			}
		} else {
			var err error
			accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, id, PlatformOpenAI)
			if err != nil {
				return out, err
			}
			if pool != AccountPoolStrategySharedOnly {
				private, err := listPrivatePoolSchedulableAccounts(ctx, s.accountRepo, key.UserID, []string{PlatformOpenAI})
				if err != nil {
					return out, err
				}
				if pool == AccountPoolStrategyPrivateOnly {
					accounts = private
				} else {
					accounts = append(accounts, private...)
				}
			}
		}
		models, err := s.arkRetailModels(ctx, id, accounts)
		if err != nil {
			return out, err
		}
		// Official binding owns the public alias for eligible accounts in this
		// route, even if the binding is stopped, stale, or unschedulable. Match
		// the create selector's pool and pinned-account boundaries so unrelated
		// accounts cannot suppress native Ark quotes.
		boundOfficialModels := make(map[string]bool)
		bindingAccounts := accounts
		if key.PinnedAccountID == 0 && pool != AccountPoolStrategyPrivateOnly {
			groupAccounts, err := s.accountRepo.ListAllByGroup(ctx, id)
			if err != nil {
				return out, err
			}
			bindingAccounts = append(append([]Account(nil), groupAccounts...), bindingAccounts...)
		}
		poolCtx := withAccountPoolStrategy(withAccountPoolUserID(ctx, key.UserID), pool)
		seenBindingAccounts := make(map[int64]bool, len(bindingAccounts))
		for i := range bindingAccounts {
			a := &bindingAccounts[i]
			if a.ID <= 0 || seenBindingAccounts[a.ID] {
				continue
			}
			seenBindingAccounts[a.ID] = true
			private := key.PinnedAccountID == 0 && accountIsOwnedPrivatePoolAccount(a, key.UserID) && pool != AccountPoolStrategySharedOnly
			if !private && !openAIStickyAccountMatchesGroup(a, &id) {
				continue
			}
			if key.PinnedAccountID == 0 && !private && !accountAllowedByAPIKeyPoolStrategy(poolCtx, a, key.UserID) {
				continue
			}
			for _, model := range officialSeedanceModels {
				if HasGlobalAIOPCV2OfficialSeedanceRule(a, model.public) {
					boundOfficialModels[model.public] = true
				}
			}
		}
		var arkQuoteCtx context.Context
		for i := range accounts {
			a := &accounts[i]
			if key.PinnedAccountID == 0 && !accountIsSharedPoolAccount(a) && !(pool != AccountPoolStrategySharedOnly && accountIsOwnedPrivatePoolAccount(a, key.UserID)) {
				continue
			}
			if a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilitySeedance) {
				priceable := !simple && !group.IsSubscriptionType() && !ShouldSkipBillingForSelfOwnedPrivateAccount(key.UserID, a)
				if _, trial := NewUserTrialSessionFromContext(ctx); trial {
					priceable = false
				}
				for model := range models {
					if boundOfficialModels[model] || HasGlobalAIOPCV2OfficialSeedanceRule(a, model) || !key.videoRetailGroupMatches(group, retailArkPath, model) || !s.videoRetailAccountMatches(ctx, &routed, a, model, OpenAIEndpointCapabilitySeedance) {
						continue
					}
					mapping, _ := s.ResolveChannelMappingAndRestrict(ctx, &id, model)
					mapped := model
					if mapping.Mapped {
						mapped = mapping.MappedModel
					}
					family, err := seedanceFamilyForAccount(a, a.GetMappedModel(mapped))
					if err != nil {
						continue
					}
					for _, res := range []string{"480p", "720p", "1080p", "4k"} {
						for _, ref := range []bool{false, true} {
							if _, err := seedanceSKU(family, res, ref); err != nil {
								continue
							}
							spec := VideoRetailSpecification{videoRetailProviderArk, model, res, ref}
							unit := "million_completion_tokens"
							item := VideoRetailPrice{VideoRetailSpecification: spec, BillingUnit: &unit, QuoteStatus: "unquotable"}
							if priceable {
								if arkQuoteCtx == nil {
									channels := s.channelService
									if s.resolver != nil {
										channels = s.resolver.channelService
									}
									current, err := loadSeedancePricingGroup(ctx, channels, group)
									if err != nil {
										return out, err
									}
									arkQuoteCtx = context.WithValue(ctx, seedancePricingGroupKey{}, current)
								}
								info := SeedanceRequestInfo{Model: model, Resolution: res, HasReferenceVideo: ref}
								q, err := s.PrepareSeedanceCreate(arkQuoteCtx, a, &routed, []byte(`{}`), info, mapping, at)
								if err == nil {
									quote := q.Quote()
									amount := decimal.NewFromFloat(quote.BaseOutputPricePerToken).Mul(decimal.NewFromFloat(quote.RateMultiplier)).Shift(6).String()
									item.UnitPrice, item.QuoteStatus = &amount, "quoted"
								}
							}
							mergeVideoRetailPrice(prices, item)
						}
					}
				}
			}
			if !a.IsGlobalAIOPCV2() || group.SubscriptionType != "standard" || group.EffectiveRoutingScope() != GroupRoutingScopeVideo {
				continue
			}
			admission, ok := ledger.(v2VideoRetailAdmission)
			if !ok {
				return out, errors.New("V2 eligibility storage unavailable")
			}
			allowed, err := admission.AllowsVideoRetailV2(ctx, key.UserID, key.ID, id, a.ID)
			if err != nil {
				return out, err
			}
			if !allowed {
				continue
			}
			catalog, err := readStoredV2Catalog(a)
			if err != nil {
				continue
			}
			for _, sku := range catalog.SKUs {
				if isRetailV2Seedance(sku) && key.videoRetailGroupMatches(group, GlobalAIOPCV2TasksPath, sku.ModelKey) && s.videoRetailAccountMatches(ctx, &routed, a, sku.ModelKey, OpenAIEndpointCapabilityGlobalAIOPCV2) {
					for _, ref := range []bool{false, true} {
						if sku.HasReferenceVideo != nil && *sku.HasReferenceVideo != ref {
							continue
						}
						// Probe one billing second locally; this request is never submitted upstream.
						body := map[string]any{"model": sku.ModelKey, "prompt": "price check", "duration": 1}
						if sku.Resolution != "" {
							body["resolution"] = sku.Resolution
						}
						if ref {
							body["reference_videos"] = []string{"https://example.invalid/video.mp4"}
						}
						payload, _ := json.Marshal(body)
						if _, err := ParseGlobalAIOPCV2Request(payload); err != nil {
							continue
						}
						q, err := QuoteGlobalAIOPCV2(a, payload, v2Multiplier)
						if errors.Is(err, ErrGlobalAIOPCV2PricingUnavailable) {
							return out, err
						}
						if err != nil || q.SKU != sku.SKU {
							continue
						}
						// This stored catalog does not contain revision-bound evidence that the
						// numeric UnitPrice is credits for one second, rather than precharge.
						spec := VideoRetailSpecification{videoRetailProviderV2, sku.ModelKey, strings.ToLower(sku.Resolution), ref}
						mergeVideoRetailPrice(prices, VideoRetailPrice{VideoRetailSpecification: spec, QuoteStatus: "unquotable"})
					}
				}

				model, isOfficial := officialModelByUpstream(sku.ModelKey)
				if !isOfficial || !key.videoRetailGroupMatches(group, retailArkPath, model.public) || !s.videoRetailAccountMatches(ctx, &routed, a, model.public, OpenAIEndpointCapabilityGlobalAIOPCV2) || !HasGlobalAIOPCV2OfficialSeedanceRule(a, model.public) {
					continue
				}
				for _, ref := range []bool{false, true} {
					childRef := model.childRef(sku.ChildModelKey)
					if childRef == nil || *childRef != ref || sku.HasReferenceVideo == nil || *sku.HasReferenceVideo != ref {
						continue
					}
					spec := VideoRetailSpecification{videoRetailProviderArk, model.public, strings.ToLower(sku.Resolution), ref}
					item := VideoRetailPrice{VideoRetailSpecification: spec, QuoteStatus: "unquotable"}
					if !simple && !group.IsSubscriptionType() && !ShouldSkipBillingForSelfOwnedPrivateAccount(key.UserID, a) {
						if _, trial := NewUserTrialSessionFromContext(ctx); !trial {
							// Probe the shortest supported order without submitting a task.
							info := SeedanceRequestInfo{Model: model.public, Resolution: strings.ToLower(sku.Resolution), HasReferenceVideo: ref, DurationSeconds: 4}
							snapshot, quoteErr := QuoteGlobalAIOPCV2OfficialSeedance(a, info, officialMultiplier)
							if errors.Is(quoteErr, ErrGlobalAIOPCV2PricingUnavailable) {
								return out, quoteErr
							}
							// An unsold SKU is not a route and cannot invalidate a quote
							// from another account approved for this exact specification.
							if quoteErr != nil || snapshot.SKU != sku.SKU {
								continue
							}
							price, unit := officialSeedanceUnitEstimate(sku, snapshot.CostMultiplier)
							if price != "" && unit == "million_total_tokens" {
								item.BillingUnit, item.UnitPrice, item.PricingMode, item.QuoteStatus = &unit, &price, "actual_credits", "quoted"
							}
						}
					}
					mergeVideoRetailPrice(prices, item)
				}
			}
		}
	}
	for _, item := range prices {
		out.Items = append(out.Items, item)
	}
	sort.Slice(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		if a.Resolution != b.Resolution {
			return a.Resolution < b.Resolution
		}
		return !a.HasReferenceVideo && b.HasReferenceVideo
	})
	return out, nil
}

func isRetailV2Seedance(sku GlobalAIOPCV2SKU) bool {
	if sku.BillingUnit != "TIME_BASED" {
		return false
	}
	switch sku.ModelKey {
	case "sd_2.0_special", "sd_2.0_fast_special", "sd_2.0_mini_special", "sd_2.5_flash_special", "sd_2.5_special_v1", "sd_2.5_ORelay_special":
		return true
	}
	return false
}

func (k *APIKey) videoRetailGroupMatches(g *Group, path, model string) bool {
	if k.IsRouteGroupUnavailable(g.ID) {
		return false
	}
	for _, route := range k.MultiGroupRoutes {
		if route.Enabled && route.GroupID == g.ID && apiKeyRouteMatchesGroupScope(g, RoutingScopeForRequest(path, model, false)) && apiKeyRouteMatchesModelRequest(route, g, model, false) {
			return true
		}
	}
	return k.GroupID != nil && *k.GroupID == g.ID && k.canFallbackToDefaultGroup(path, "", model, false)
}

func (s *OpenAIGatewayService) videoRetailAccountMatches(ctx context.Context, key *APIKey, a *Account, model string, capability OpenAIEndpointCapability) bool {
	return a.Platform == PlatformOpenAI && a.CanBeUsedByUser(key.UserID) &&
		isOpenAIAccountEligibleForRequest(ctx, a, model, false, capability, "") &&
		!s.isOpenAIAccountRequestRuntimeBlocked(a, model) && s.isOpenAIAccountTransportCompatible(a, OpenAIUpstreamTransportHTTPSSE) &&
		!s.checkChannelPricingRestriction(ctx, key.GroupID, model) &&
		(!s.needsUpstreamChannelRestrictionCheck(ctx, key.GroupID) || !s.isUpstreamModelRestrictedByChannel(ctx, *key.GroupID, a, model, false))
}

func (s *OpenAIGatewayService) arkRetailModels(ctx context.Context, id int64, accounts []Account) (map[string]struct{}, error) {
	models := map[string]struct{}{}
	add := func(model string) {
		if model != "" && model == strings.TrimSpace(model) && !strings.Contains(model, "*") && !isSeedancePricingKey(model) && !isSeedanceEndpointModel(model) {
			models[model] = struct{}{}
		}
	}
	for _, m := range []string{"doubao-seedance-2-0-260128", "doubao-seedance-2-0-fast-260128", "doubao-seedance-2-0-mini-260615", "doubao-seedance-2-5-260628"} {
		add(m)
	}
	for i := range accounts {
		for alias := range accounts[i].GetModelMapping() {
			add(alias)
		}
	}
	if s.channelService != nil {
		ch, err := s.channelService.GetChannelForGroup(ctx, id)
		if err != nil {
			return nil, err
		}
		if ch != nil {
			for alias := range ch.ModelMapping[PlatformOpenAI] {
				add(alias)
			}
		}
	}
	return models, nil
}

func mergeVideoRetailPrice(prices map[VideoRetailSpecification]VideoRetailPrice, item VideoRetailPrice) {
	prev, exists := prices[item.VideoRetailSpecification]
	if exists {
		if prev.BillingUnit == nil || item.BillingUnit == nil || *prev.BillingUnit != *item.BillingUnit {
			item.BillingUnit = nil
		}
		if item.BillingUnit == nil || prev.UnitPrice == nil || item.UnitPrice == nil || *prev.UnitPrice != *item.UnitPrice {
			item.UnitPrice, item.QuoteStatus = nil, "unquotable"
		}
	}
	prices[item.VideoRetailSpecification] = item
}
