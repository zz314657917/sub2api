package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"io"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFeature20261108ImageSizeSchedulers(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, batch := range []bool{false, true} {
			for _, tc := range []struct {
				size string
				want int64
			}{{"auto", 3}, {"unknown", 3}, {"1024x1024", 3}, {"2048x1024", 2}, {"2049x1024", 1}} {
				t.Run(fmt.Sprintf("%t/%t/%s", advanced, batch, tc.size), func(t *testing.T) {
					group := int64(42)
					accounts := []Account{}
					for i, tier := range []string{"4K", "2K", "1K"} {
						accounts = append(accounts, Account{ID: int64(i + 1), Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: i, GroupIDs: []int64{group}, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{tier}}})
					}
					// Auto prefers unrestricted over restricted independently of priority.
					if tc.size == "auto" || tc.size == "unknown" {
						accounts[2].Extra = nil
					}
					cfg := &config.Config{}
					cfg.Gateway.Scheduling.LoadBatchEnabled = batch
					svc := &OpenAIGatewayService{cfg: cfg, accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cache: &schedulerTestGatewayCache{}, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{})}
					if advanced {
						svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
					} else {
						svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("false")
					}
					selection, _, err := svc.SelectAccountWithSchedulerForImages(WithOpenAIImageSizeRouting(context.Background(), tc.size), &group, "", "gpt-image-2", nil, OpenAIImagesCapabilityNative)
					require.NoError(t, err)
					require.Equal(t, tc.want, selection.Account.ID)
					if selection.ReleaseFunc != nil {
						selection.ReleaseFunc()
					}
				})
			}
		}
	}
}

func TestFeature20261108ImageSizeSpilloverBinding(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, batch := range []bool{false, true} {
			for _, initial := range []int64{0, 1, 99} {
				for _, allBusy := range []bool{false, true} {
					t.Run(fmt.Sprintf("%t/%t/%d/%t", advanced, batch, initial, allBusy), func(t *testing.T) {
						group := int64(42)
						accounts := []Account{{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{group}}, {ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{group}, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{"4K"}}}}
						cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{}}
						if initial > 0 {
							cache.sessionBindings[(&OpenAIGatewayService{}).openAISessionCacheKey("size-session")] = initial
						}
						cfg := &config.Config{}
						cfg.Gateway.Scheduling.LoadBatchEnabled = batch
						cfg.Gateway.Scheduling.StickySessionMaxWaiting = 3
						cfg.Gateway.Scheduling.FallbackMaxWaiting = 3
						svc := &OpenAIGatewayService{cfg: cfg, accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cache: cache, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: map[int64]bool{1: false, 2: !allBusy}})}
						if advanced {
							svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
						} else {
							svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("false")
						}
						selection, _, err := svc.SelectAccountWithSchedulerForImages(WithOpenAIImageSizeRouting(context.Background(), "auto"), &group, "size-session", "gpt-image-2", nil, OpenAIImagesCapabilityNative)
						require.NoError(t, err)
						if allBusy {
							require.EqualValues(t, 1, selection.Account.ID)
							require.False(t, selection.Acquired)
						} else {
							require.EqualValues(t, 2, selection.Account.ID)
							require.True(t, selection.Acquired)
							want := int64(2)
							if initial == 1 {
								want = 1
							}
							bound, e := svc.getStickySessionAccountID(context.Background(), &group, "size-session")
							require.NoError(t, e)
							require.Equal(t, want, bound)
						}
						if selection.ReleaseFunc != nil {
							selection.ReleaseFunc()
						}
					})
				}
			}
		}
	}
}

type featureSizeBindingMutationConcurrency struct {
	schedulerTestConcurrencyCache
	cache       *schedulerTestGatewayCache
	key         string
	replacement int64
}

func (c featureSizeBindingMutationConcurrency) AcquireAccountSlot(ctx context.Context, id int64, limit int, request string) (bool, error) {
	if id == 2 {
		if c.replacement == 0 {
			delete(c.cache.sessionBindings, c.key)
		} else {
			c.cache.sessionBindings[c.key] = c.replacement
		}
	}
	return c.schedulerTestConcurrencyCache.AcquireAccountSlot(ctx, id, limit, request)
}
func TestFeature20261108ImageSizeChangedBindingDuringOverflow(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		for _, batch := range []bool{false, true} {
			for _, replacement := range []int64{0, 99} {
				t.Run(fmt.Sprintf("advanced=%t/batch=%t/replacement=%d", advanced, batch, replacement), func(t *testing.T) {
					group := int64(42)
					key := (&OpenAIGatewayService{}).openAISessionCacheKey("size-mutation")
					cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{key: 1}}
					accounts := []Account{{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{group}}, {ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{group}, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{"4K"}}}}
					cfg := &config.Config{}
					cfg.Gateway.Scheduling.LoadBatchEnabled = batch
					cfg.Gateway.Scheduling.StickySessionMaxWaiting = 3
					cfg.Gateway.Scheduling.FallbackMaxWaiting = 3
					concurrency := featureSizeBindingMutationConcurrency{schedulerTestConcurrencyCache: schedulerTestConcurrencyCache{acquireResults: map[int64]bool{1: false, 2: true}}, cache: cache, key: key, replacement: replacement}
					svc := &OpenAIGatewayService{cfg: cfg, accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cache: cache, concurrencyService: NewConcurrencyService(concurrency), rateLimitService: newOpenAIAdvancedSchedulerRateLimitService(fmt.Sprint(advanced))}
					selection, _, err := svc.SelectAccountWithSchedulerForImages(WithOpenAIImageSizeRouting(context.Background(), "auto"), &group, "size-mutation", "gpt-image-2", nil, OpenAIImagesCapabilityNative)
					require.NoError(t, err)
					require.EqualValues(t, 2, selection.Account.ID)
					require.True(t, selection.Acquired)
					if selection.ReleaseFunc != nil {
						defer selection.ReleaseFunc()
					}
					bound, err := svc.getStickySessionAccountID(context.Background(), &group, "size-mutation")
					require.NoError(t, err)
					require.EqualValues(t, 2, bound)
				})
			}
		}
	}
}

// Exercise deterministic wait preference without coupling to one scheduler's
// candidate ordering. All capacity waits remain eligible as fallback only.
func TestFeature20261108ImageSizeEarliestWaitAndQueueExclusion(t *testing.T) {
	ids := []int64{}
	selection, _, err := selectOpenAIAccountByImageSizePasses(WithOpenAIImageSizeRouting(context.Background(), "auto"), func(ctx context.Context) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
		pass := ctx.Value(openAIImageSizePassCtxKey{}).(*openAIImageSizePass)
		id := int64(pass.rank + 1)
		for _, queued := range ids {
			_, exists := pass.queuedIDs[queued]
			require.True(t, exists)
		}
		ids = append(ids, id)
		return &AccountSelectionResult{Account: &Account{ID: id}, WaitPlan: &AccountWaitPlan{}}, OpenAIAccountScheduleDecision{}, nil
	})
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2, 3, 4}, ids)
	require.EqualValues(t, 1, selection.Account.ID)
}

type featureSizePersistentRepo struct {
	AccountRepository
	accounts []Account
	err      error
}

func (r featureSizePersistentRepo) ListAllByGroup(context.Context, int64) ([]Account, error) {
	return r.accounts, r.err
}
func (r featureSizePersistentRepo) ListByPlatform(context.Context, string) ([]Account, error) {
	return r.accounts, r.err
}
func (r featureSizePersistentRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	if r.err != nil {
		return nil, r.err
	}
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			return &r.accounts[i], nil
		}
	}
	return nil, errors.New("not found")
}

func TestFeature20261108ImageSizePersistentDiagnosis(t *testing.T) {
	group := int64(42)
	owner := int64(7)
	otherOwner := int64(8)
	future := time.Now().Add(time.Hour)
	restricted := Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, GroupIDs: []int64{group}, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{"1K"}}}
	allowed := restricted
	allowed.ID = 2
	allowed.Extra = nil
	allowed.RateLimitResetAt = &future
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		accounts []Account
		queryErr error
		want     bool
	}{
		{name: "permanent", accounts: []Account{restricted}, want: true},
		{name: "temporary-cooldown-support", accounts: []Account{restricted, allowed}},
		{name: "query-error", accounts: []Account{restricted}, queryErr: errors.New("fixture query error")},
		{name: "empty"},
		{name: "pinned-restricted", ctx: context.WithValue(context.Background(), ctxkey.APIKeyPinnedAccountID, int64(1)), accounts: []Account{restricted, allowed}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tc.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			svc := &OpenAIGatewayService{accountRepo: featureSizePersistentRepo{accounts: tc.accounts, err: tc.queryErr}}
			_, unsupported := svc.OpenAIImageSizeTierUnsupported(ctx, &group, "gpt-image-2", "2048x1024", "", OpenAIImagesCapabilityNative)
			require.Equal(t, tc.want, unsupported)
		})
	}
	private := restricted
	private.OwnerUserID = &owner
	private.ShareMode = AccountShareModePrivate
	private.GroupIDs = nil
	foreign := allowed
	foreign.OwnerUserID = &otherOwner
	foreign.ShareMode = AccountShareModePrivate
	foreign.GroupIDs = nil
	ctx := withAccountPoolUserID(withAccountPoolStrategy(context.Background(), AccountPoolStrategyPrivateOnly), owner)
	svc := &OpenAIGatewayService{accountRepo: featureSizePersistentRepo{accounts: []Account{private, foreign, allowed}}}
	_, unsupported := svc.OpenAIImageSizeTierUnsupported(ctx, &group, "gpt-image-2", "2048x1024", "", OpenAIImagesCapabilityNative)
	require.True(t, unsupported)
}

func TestFeature20261108ImageSizePinnedPersistentPoolBoundary(t *testing.T) {
	group := int64(42)
	owner := int64(7)
	foreignOwner := int64(8)
	future := time.Now().Add(time.Hour)
	for _, strategy := range []string{AccountPoolStrategyPrivateOnly, AccountPoolStrategyPrivateFirst} {
		for _, simple := range []bool{false, true} {
			for _, sameGroup := range []bool{false, true} {
				for _, supports := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/simple=%t/group=%t/support=%t", strategy, simple, sameGroup, supports), func(t *testing.T) {
						// The pinned account is foreign-private, so ordinary private-first/only
						// filtering would exclude it, but fixed routing deliberately bypasses that.
						a := Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, OwnerUserID: &foreignOwner, ShareMode: AccountShareModePrivate, GroupIDs: []int64{99}, RateLimitResetAt: &future, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{"1K"}}}
						if sameGroup {
							a.GroupIDs = []int64{group}
						}
						if supports {
							a.Extra = nil
						}
						ctx := context.WithValue(withAccountPoolUserID(withAccountPoolStrategy(context.Background(), strategy), owner), ctxkey.APIKeyPinnedAccountID, int64(1))
						cfg := &config.Config{}
						if simple {
							cfg.RunMode = config.RunModeSimple
						}
						svc := &OpenAIGatewayService{cfg: cfg, accountRepo: featureSizePersistentRepo{accounts: []Account{a}}}
						_, unsupported := svc.OpenAIImageSizeTierUnsupported(ctx, &group, "gpt-image-2", "2048x1024", "", OpenAIImagesCapabilityNative)
						require.Equal(t, sameGroup && !supports, unsupported)
					})
				}
			}
		}
	}
}

func TestFeature20261108ImageSizeMultipleToolsAndUnknown(t *testing.T) {
	a := &Account{ID: 1, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{"1K"}}}
	for _, tc := range []struct {
		body string
		veto bool
	}{
		{`{"tools":[{"type":"image_generation","size":"1024x1024"},{"type":"image_generation","size":"2048x1024"}]}`, true},
		{`{"tools":[{"type":"image_generation","size":"auto"},{"type":"image_generation","size":"2049x1024"}]}`, true},
		{`{"tools":[{"type":"function","name":"image_generation","size":"4096x4096"}]}`, false},
		{`{"tools":[{"type":"image_generation_namespace","size":"4096x4096"}]}`, false},
		{`{"tools":[{"type":"image_generation","size":"unknown"}]}`, false},
	} {
		ctx := WithOpenAIResponsesImageSizeRouting(context.Background(), []byte(tc.body))
		veto, _ := openAIImageSizeVetoReason(ctx, a)
		require.Equal(t, tc.veto, veto)
	}
	for _, size := range []string{"1024x1024", "1025x1024", "2048x2048", "2049x100"} {
		tier, ok := ClassifyImageBillingTier(size)
		require.True(t, ok)
		require.Equal(t, a.SupportsOpenAIImageSizeTier(tier), !func() bool {
			v, _ := openAIImageSizeVetoReason(WithOpenAIImageSizeRouting(context.Background(), size), a)
			return v
		}())
	}
}

// Uses existing account connection interfaces so old product compiles and fails
// on the missing tier-aware request size, not on a newly introduced symbol.
func TestFeature20261108ImageSizeAPIKeyConnection(t *testing.T) {
	for _, tc := range []struct{ tier, size string }{{"1K", "1024x1024"}, {"2K", "1536x1024"}, {"4K", "3840x2160"}} {
		t.Run(tc.tier, func(t *testing.T) {
			up := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(200, `{"data":[{"b64_json":"YQ=="}]}`)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fake-size-key", "base_url": "https://image-upstream.example/v1"}, Extra: map[string]any{AccountExtraOpenAIImageSizeTiers: []string{tc.tier}}}
			require.NoError(t, (&AccountTestService{httpUpstream: up, cfg: &config.Config{}}).testOpenAIImageAPIKey(c, context.Background(), a, "gpt-image-2.6-flare", "cat"))
			require.Len(t, up.requests, 1)
			require.Equal(t, tc.size, gjson.GetBytes(up.lastBody, "size").String())
		})
	}
}

func TestFeature20261108ImageSizeLegacyConnection(t *testing.T) {
	for _, tc := range []struct{ tier, size string }{{"1K", "1024x1024"}, {"2K", "1536x1024"}, {"4K", "3840x2160"}} {
		t.Run(tc.tier, func(t *testing.T) {
			up := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(200, `{"data":[{"b64_json":"YQ=="}]}`)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "fake-size-token"}, Extra: map[string]any{"openai_image_size_tiers": []any{tc.tier}}}
			require.NoError(t, (&AccountTestService{httpUpstream: up}).testOpenAIImageOAuth(c, context.Background(), a, "gpt-image-2", "cat"))
			require.Len(t, up.requests, 1)
			body, err := io.ReadAll(up.requests[0].Body)
			require.NoError(t, err)
			require.Equal(t, tc.size, gjson.GetBytes(body, "size").String())
		})
	}
}
