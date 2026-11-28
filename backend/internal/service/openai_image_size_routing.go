package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/tidwall/gjson"
)

const AccountExtraOpenAIImageSizeTiers = "openai_image_size_tiers"
const openAIImageSizeTierUnsupportedReason = "image_size_tier_unsupported"

var openAIImageSizeTierOrder = []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K}

func (a *Account) OpenAIImageSizeTiers() []string {
	if a == nil {
		return nil
	}
	var values []string
	switch raw := a.Extra[AccountExtraOpenAIImageSizeTiers].(type) {
	case []string:
		values = raw
	case []any:
		for _, v := range raw {
			if s, ok := v.(string); ok {
				values = append(values, s)
			}
		}
	}
	var tiers []string
	for _, tier := range openAIImageSizeTierOrder {
		for _, value := range values {
			if strings.EqualFold(strings.TrimSpace(value), tier) {
				tiers = append(tiers, tier)
				break
			}
		}
	}
	if len(tiers) == 3 {
		return nil
	}
	return tiers
}
func (a *Account) SupportsOpenAIImageSizeTier(tier string) bool {
	tiers := a.OpenAIImageSizeTiers()
	return len(tiers) == 0 || slices.Contains(tiers, tier)
}
func (a *Account) OpenAIImageTestSize() string {
	tiers := a.OpenAIImageSizeTiers()
	if len(tiers) == 0 {
		return ""
	}
	switch tiers[0] {
	case ImageBillingSize1K:
		return "1024x1024"
	case ImageBillingSize2K:
		return "1536x1024"
	default:
		return "3840x2160"
	}
}

type openAIImageSizeRoutingCtxKey struct{}
type openAIImageSizePassCtxKey struct{}
type openAIImageSizeStickyAccountsCtxKey struct{}

// Store all explicit tool sizes, not merely the first image_generation tool.
func WithOpenAIImageSizeRouting(ctx context.Context, size string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, openAIImageSizeRoutingCtxKey{}, []string{strings.TrimSpace(size)})
}
func WithOpenAIResponsesImageSizeRouting(ctx context.Context, body []byte) context.Context {
	var sizes []string
	for _, tool := range gjson.GetBytes(body, "tools").Array() {
		if tool.Get("type").String() == "image_generation" {
			size := tool.Get("size").String()
			if size == "" {
				size = gjson.GetBytes(body, "size").String()
			}
			sizes = append(sizes, size)
		}
	}
	if len(sizes) == 0 {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, openAIImageSizeRoutingCtxKey{}, sizes)
}
func OpenAIResponsesImageRequestSize(body []byte) string {
	for _, tool := range gjson.GetBytes(body, "tools").Array() {
		if tool.Get("type").String() == "image_generation" {
			if s := tool.Get("size").String(); s != "" {
				return s
			}
			return gjson.GetBytes(body, "size").String()
		}
	}
	return ""
}
func openAIImageSizeRoutingFromContext(ctx context.Context) ([]string, bool) {
	if ctx == nil {
		return nil, false
	}
	v, ok := ctx.Value(openAIImageSizeRoutingCtxKey{}).([]string)
	return v, ok
}
func openAIImageSizeRoutingUsesPreference(ctx context.Context) bool {
	sizes, ok := openAIImageSizeRoutingFromContext(ctx)
	if !ok {
		return false
	}
	for _, s := range sizes {
		if _, explicit := ClassifyImageBillingTier(s); explicit {
			return false
		}
	}
	return true
}

type openAIImageSizePass struct {
	tiers     []string
	rank      int
	queuedIDs map[int64]struct{}
	nextRank  atomic.Int32
}

func openAIImageSizePreferenceRank(tiers []string) int {
	switch {
	case len(tiers) == 0:
		return 0
	case slices.Contains(tiers, ImageBillingSize4K):
		return 1
	case slices.Contains(tiers, ImageBillingSize2K):
		return 2
	default:
		return 3
	}
}
func withOpenAIImageSizeStickyAccount(ctx context.Context, id int64) context.Context {
	if ctx == nil || id <= 0 {
		return ctx
	}
	pass, _ := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass)
	if pass == nil || len(pass.tiers) > 0 {
		return ctx
	}
	ids, _ := ctx.Value(openAIImageSizeStickyAccountsCtxKey{}).([]int64)
	if slices.Contains(ids, id) {
		return ctx
	}
	return context.WithValue(ctx, openAIImageSizeStickyAccountsCtxKey{}, append(append([]int64(nil), ids...), id))
}
func openAIImageSizeVetoReason(ctx context.Context, a *Account) (bool, string) {
	if ctx == nil || a == nil {
		return false, ""
	}
	// Explicit sizes remain hard constraints even outside preference passes (pins
	// and already-owned WS connections included).
	sizes, active := openAIImageSizeRoutingFromContext(ctx)
	if active {
		for _, size := range sizes {
			if tier, ok := ClassifyImageBillingTier(size); ok && !a.SupportsOpenAIImageSizeTier(tier) {
				return true, openAIImageSizeTierUnsupportedReason
			}
		}
	}
	pass, _ := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass)
	if pass == nil || len(pass.tiers) > 0 {
		return false, ""
	}
	if _, queued := pass.queuedIDs[a.ID]; queued {
		return true, openAIImageSizeTierUnsupportedReason
	}
	ids, _ := ctx.Value(openAIImageSizeStickyAccountsCtxKey{}).([]int64)
	if slices.Contains(ids, a.ID) {
		return false, ""
	}
	rank := openAIImageSizePreferenceRank(a.OpenAIImageSizeTiers())
	if rank == pass.rank {
		return false, ""
	}
	if rank > pass.rank {
		for {
			v := pass.nextRank.Load()
			if int32(rank) >= v || pass.nextRank.CompareAndSwap(v, int32(rank)) {
				break
			}
		}
	}
	return true, openAIImageSizeTierUnsupportedReason
}
func openAIImageSizeSpilloverPass(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	p, _ := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass)
	return p != nil && len(p.queuedIDs) > 0
}

type openAIAccountSelectFunc func(context.Context) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error)

func selectOpenAIAccountByImageSizePasses(ctx context.Context, selectFn openAIAccountSelectFunc) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	sizes, ok := openAIImageSizeRoutingFromContext(ctx)
	if !ok {
		return selectFn(ctx)
	}
	var tiers []string
	for _, size := range sizes {
		if tier, ok := ClassifyImageBillingTier(size); ok && !slices.Contains(tiers, tier) {
			tiers = append(tiers, tier)
		}
	}
	if len(tiers) > 0 {
		return selectFn(context.WithValue(ctx, openAIImageSizePassCtxKey{}, &openAIImageSizePass{tiers: tiers}))
	}
	start := time.Now()
	var waiting *AccountSelectionResult
	var waitingDecision, lastDecision OpenAIAccountScheduleDecision
	var lastErr error
	queued := map[int64]struct{}{}
	finish := func(s *AccountSelectionResult, d OpenAIAccountScheduleDecision, e error) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
		d.LatencyMs = time.Since(start).Milliseconds()
		return s, d, e
	}
	for rank := 0; rank < 4; {
		p := &openAIImageSizePass{rank: rank, queuedIDs: queued}
		p.nextRank.Store(4)
		selection, decision, err := selectFn(context.WithValue(ctx, openAIImageSizePassCtxKey{}, p))
		switch {
		case err == nil && selection != nil && selection.Account != nil:
			if selection.Acquired || selection.WaitPlan == nil {
				return finish(selection, decision, nil)
			}
			if waiting == nil {
				waiting, waitingDecision = selection, decision
			}
			queued[selection.Account.ID] = struct{}{}
		case err != nil && !errors.Is(err, ErrNoAvailableAccounts) && !errors.Is(err, ErrNoAvailableCompactAccounts):
			if waiting != nil {
				return finish(waiting, waitingDecision, nil)
			}
			return finish(selection, decision, err)
		default:
			lastDecision, lastErr = decision, err
		}
		next := int(p.nextRank.Load())
		if selection != nil && selection.WaitPlan != nil && next == 4 {
			next = rank + 1
		}
		rank = next
	}
	if waiting != nil {
		return finish(waiting, waitingDecision, nil)
	}
	return finish(nil, lastDecision, lastErr)
}

// Persistent diagnosis intentionally bypasses scheduler snapshots and transient
// cooldowns. Existing group/platform queries retain the local repository API.
func (s *OpenAIGatewayService) OpenAIImageSizeTierUnsupported(ctx context.Context, groupID *int64, model, size string, capability OpenAIEndpointCapability, imageCapability OpenAIImagesCapability) (string, bool) {
	tier, ok := ClassifyImageBillingTier(size)
	if !ok || s == nil || s.accountRepo == nil {
		return "", false
	}
	var accounts []Account
	var err error
	strategy, configured := accountPoolStrategyFromContext(ctx)
	privateOnly := configured && strategy == AccountPoolStrategyPrivateOnly
	privateFirst := configured && strategy == AccountPoolStrategyPrivateFirst
	simpleMode := s.cfg != nil && s.cfg.RunMode == config.RunModeSimple
	pinned, pinnedOnly := pinnedAccountIDFromContext(ctx)
	if pinnedOnly {
		var account *Account
		account, err = s.accountRepo.GetByID(ctx, pinned)
		if account != nil {
			accounts = []Account{*account}
		}
	} else if privateOnly || privateFirst || simpleMode {
		accounts, err = s.accountRepo.ListByPlatform(ctx, PlatformOpenAI)
	} else if groupID != nil {
		accounts, err = s.accountRepo.ListAllByGroup(ctx, *groupID)
	} else {
		accounts, err = s.accountRepo.ListByPlatform(ctx, PlatformOpenAI)
	}
	if err != nil {
		return "", false
	}
	found := false
	for i := range accounts {
		a := &accounts[i]
		if !a.IsOpenAI() || a.Status != StatusActive || !a.Schedulable {
			continue
		}
		if pinnedOnly && a.ID != pinned {
			continue
		}
		if pinnedOnly {
			// Fixed accounts bypass ordinary pool strategy, but never their
			// persistent group boundary, including simple/private modes.
			if !openAIStickyAccountMatchesGroup(a, groupID) {
				continue
			}
		} else {
			ownedPrivate := accountIsOwnedPrivatePoolAccount(a, accountPoolUserIDFromContext(ctx, 0))
			if privateFirst {
				if !ownedPrivate && !accountIsSharedPoolAccount(a) {
					continue
				}
			} else if !accountAllowedByAPIKeyPoolStrategy(ctx, a, accountPoolUserIDFromContext(ctx, 0)) {
				continue
			}
			if !privateOnly && !(privateFirst && ownedPrivate) && !simpleMode && !openAIStickyAccountMatchesGroup(a, groupID) {
				continue
			}
		}
		if a.AutoPauseOnExpired && a.ExpiresAt != nil && !time.Now().Before(*a.ExpiresAt) {
			continue
		}
		if model != "" && !a.IsModelSupported(model) {
			continue
		}
		if !accountSupportsOpenAICapabilities(a, capability, imageCapability, AccountCapabilityImage) {
			continue
		}
		found = true
		if a.SupportsOpenAIImageSizeTier(tier) {
			return "", false
		}
	}
	return tier, found
}
func OpenAIImageSizeTierUnsupportedMessage(size, tier string) string {
	return fmt.Sprintf("Image size %q (%s tier) is not supported by any account in this group", strings.TrimSpace(size), tier)
}
