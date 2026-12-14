package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type retailBilling struct {
	UsageBillingRepository // Any accidental Apply panics.
	read                   func(*int64, int64, int64, int64, string) (string, int, error)
}

func (r retailBilling) ReadArkVideoDebit(_ context.Context, usage *int64, u, k, a int64, id string) (string, int, error) {
	return r.read(usage, u, k, a, id)
}

type retailV2 struct {
	GlobalAIOPCV2Ledger // Any accidental write or upstream reconciliation panics.
	task                *GlobalAIOPCV2Task
	allowed             bool
}

func (r retailV2) GetByPrincipal(_ context.Context, u, k int64, id string) (*GlobalAIOPCV2Task, error) {
	if r.task == nil || r.task.UserID != u || r.task.APIKeyID != k || r.task.TaskID != id {
		return nil, sql.ErrNoRows
	}
	return r.task, nil
}
func (r retailV2) GetOfficialSeedanceByPrincipal(_ context.Context, u, k int64, id string) (*GlobalAIOPCV2Task, error) {
	if r.task == nil || r.task.UserID != u || r.task.APIKeyID != k || GlobalAIOPCV2OfficialSeedancePublicID(r.task) != id {
		return nil, sql.ErrNoRows
	}
	return r.task, nil
}
func (r retailV2) AllowsVideoRetailV2(_ context.Context, _, _, _, _ int64) (bool, error) {
	return r.allowed, nil
}

func TestVideoRetailReceiptCanonicalProvidersOnly(t *testing.T) {
	ctx := context.Background()
	s, store, in := seedanceLedgerSetup()
	key := in.APIKey
	key.User = in.User
	cost := "1.25"
	v2 := retailV2{task: &GlobalAIOPCV2Task{TaskID: "mcp-1", UserID: key.UserID, APIKeyID: key.ID, State: "settled", ChargedCost: &cost}}
	for _, tc := range []struct {
		legacy string
		want   VideoRetailReceipt
	}{
		{"ark", VideoRetailReceipt{ID: "task-1", Provider: "3zapi", AmountUnit: VideoRetailAmountUnit, BillingStatus: "pending"}},
		{"globalaiopc_v2", VideoRetailReceipt{ID: "mcp-1", Provider: "3zapi_v2", AmountUnit: VideoRetailAmountUnit, BillingStatus: "settled", ActualCost: &cost}},
	} {
		r, err := s.VideoRetailReceipt(ctx, v2, key, tc.want.Provider, tc.want.ID)
		require.NoError(t, err)
		require.Equal(t, tc.want, r)

		otherKey, otherUser := *key, *key
		otherKey.ID++
		otherUser.UserID++
		otherUser.User = &User{ID: otherUser.UserID}
		for _, principal := range []*APIKey{&otherKey, &otherUser} {
			_, err := s.VideoRetailReceipt(ctx, v2, principal, tc.want.Provider, tc.want.ID)
			require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
		}
		for _, provider := range []string{tc.legacy, "unknown", strings.ToUpper(tc.legacy), strings.ToUpper(tc.want.Provider), tc.legacy + " ", " " + tc.want.Provider} {
			_, err := s.VideoRetailReceipt(ctx, v2, key, provider, tc.want.ID)
			require.ErrorIs(t, err, ErrVideoRetailTaskNotFound, provider)
		}
	}
	require.Empty(t, store.commands)
}

func TestVideoRetailArkOriginalKeyAndDebitEvidence(t *testing.T) {
	s, store, in := seedanceLedgerSetup()
	key := in.APIKey
	key.User = in.User
	key.GroupID = nil
	key.Group = nil
	key.Status = StatusAPIKeyQuotaExhausted
	s.cfg = &config.Config{RunMode: config.RunModeSimple} // Current Simple never erases a historical debit.
	rec, err := s.VideoRetailReceipt(context.Background(), nil, key, "3zapi", "task-1")
	require.NoError(t, err)
	require.Equal(t, "pending", rec.BillingStatus)
	require.Nil(t, rec.ActualCost)
	uid := int64(81)
	store.task.UsageLogID = &uid
	store.task.BillingStatus = OpenAIVideoTaskBillingCharged
	store.task.LastStatusResponse = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":100}}`)
	for _, tc := range []struct {
		name, price, status string
		tokens              int
		err                 error
	}{
		{"real historical debit", "2.34000000", "settled", 100, nil},
		{"only applied log", "", "unavailable", 0, sql.ErrNoRows},
		{"observed usage mismatch", "2.34", "unavailable", 99, nil},
		{"storage fault", "", "unavailable", 0, errors.New("database")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.usageBillingRepo = retailBilling{read: func(log *int64, user, k, account int64, id string) (string, int, error) {
				require.NotNil(t, log)
				require.Equal(t, []int64{81, 2, 3, 9}, []int64{*log, user, k, account})
				require.Equal(t, "seedance:task-1", id)
				return tc.price, tc.tokens, tc.err
			}}
			for i := 0; i < 2; i++ {
				rec, err := s.VideoRetailReceipt(context.Background(), nil, key, "3zapi", "task-1")
				if tc.err != nil && !errors.Is(tc.err, sql.ErrNoRows) {
					require.ErrorIs(t, err, tc.err)
				} else {
					require.NoError(t, err)
				}
				require.Equal(t, tc.status, rec.BillingStatus)
				if tc.status == "settled" {
					require.Equal(t, "2.34", *rec.ActualCost)
					require.Equal(t, 100, rec.Usage.CompletionTokens)
				} else {
					require.Nil(t, rec.ActualCost)
					require.Nil(t, rec.Usage)
				}
			}
		})
	}
	wrong := *key
	wrong.ID++
	_, err = s.VideoRetailReceipt(context.Background(), nil, &wrong, "3zapi", "task-1")
	require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
	wrong = *key
	wrong.UserID++
	wrong.User = &User{ID: wrong.UserID}
	_, err = s.VideoRetailReceipt(context.Background(), nil, &wrong, "3zapi", "task-1")
	require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
	_, err = s.VideoRetailReceipt(context.Background(), retailV2{}, key, "3zapi_v2", "task-1")
	require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
	_, err = s.VideoRetailReceipt(context.Background(), nil, key, "3zapi", " task-1")
	require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
	require.Empty(t, store.commands)
}

func TestVideoRetailArkPendingReceipt(t *testing.T) {
	const success = `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":100}}`
	zeroID := int64(0)
	for _, tc := range []struct {
		name, billing, state, observation string
		usageID                           *int64
		lookup                            bool
		amount                            string
		tokens                            int
		err                               error
		want                              string
	}{
		{"applied but unlinked", "pending", "succeeded", success, nil, true, "2.34000000", 100, nil, "settled"},
		{"proven zero", "pending", "succeeded", success, nil, true, "0", 100, nil, "no_charge"},
		{"missing evidence", "pending", "succeeded", success, nil, true, "", 0, sql.ErrNoRows, "pending"},
		{"different terminal tokens", "pending", "succeeded", success, nil, true, "2.34", 99, nil, "pending"},
		{"still running", "pending", "running", success, nil, false, "", 0, nil, "pending"},
		{"reserved", "reserved", "succeeded", success, nil, false, "", 0, nil, "pending"},
		{"missing terminal tokens", "pending", "succeeded", `{"id":"task-1","status":"succeeded"}`, nil, false, "", 0, nil, "pending"},
		{"charged without link", "charged", "succeeded", success, nil, false, "", 0, nil, "unavailable"},
		{"charged invalid link", "charged", "succeeded", success, &zeroID, false, "", 0, nil, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, store, in := seedanceLedgerSetup()
			in.APIKey.User = in.User
			store.task.Status, store.task.BillingStatus, store.task.UsageLogID = tc.state, tc.billing, tc.usageID
			store.task.LastStatusResponse = []byte(tc.observation)
			before := store.task
			calls := 0
			s.usageBillingRepo = retailBilling{read: func(log *int64, user, key, account int64, id string) (string, int, error) {
				require.True(t, tc.lookup)
				require.Nil(t, log)
				require.Equal(t, []int64{2, 3, 9}, []int64{user, key, account})
				require.Equal(t, "seedance:task-1", id)
				calls++
				return tc.amount, tc.tokens, tc.err
			}}
			for i := 0; i < 2; i++ {
				r, err := s.VideoRetailReceipt(context.Background(), nil, in.APIKey, "3zapi", "task-1")
				require.NoError(t, err)
				require.Equal(t, tc.want, r.BillingStatus)
				switch tc.want {
				case "settled", "no_charge":
					wantAmount := "2.34"
					if tc.want == "no_charge" {
						wantAmount = "0"
					}
					require.Equal(t, &wantAmount, r.ActualCost)
					require.Equal(t, &VideoRetailUsage{CompletionTokens: 100}, r.Usage)
				default:
					require.Nil(t, r.ActualCost)
					require.Nil(t, r.Usage)
				}
			}
			if tc.lookup {
				require.Equal(t, 2, calls)
			}
			require.Equal(t, before, store.task)
			require.Empty(t, store.commands)
		})
	}
}

func TestVideoRetailOfficialSeedanceReceiptIsPrincipalBound(t *testing.T) {
	key := &APIKey{ID: 3, UserID: 2, User: &User{ID: 2}}
	charged := "1.25000000"
	row := &GlobalAIOPCV2Task{ID: 7, UserID: 2, APIKeyID: 3, TaskID: "vendor-id", IdempotencyHash: strings.Repeat("a", 64), Snapshot: GlobalAIOPCV2PriceSnapshot{OfficialSeedance: true, PublicModel: "doubao-seedance-2-5-260628"}, State: "settled", ChargedCost: &charged}
	id := GlobalAIOPCV2OfficialSeedancePublicID(row)
	require.True(t, IsGlobalAIOPCV2OfficialSeedancePublicID(id))
	ledger := retailV2{task: row}
	svc := (*OpenAIGatewayService)(nil)
	receipt, err := svc.VideoRetailReceipt(context.Background(), ledger, key, "3zapi", id)
	require.NoError(t, err)
	require.Equal(t, id, receipt.ID)
	require.Equal(t, "settled", receipt.BillingStatus)
	require.Equal(t, "1.25", *receipt.ActualCost)
	require.Nil(t, receipt.Usage)
	for _, tc := range []struct {
		key      *APIKey
		provider string
		id       string
	}{
		{&APIKey{ID: 4, UserID: 2, User: &User{ID: 2}}, "3zapi", id},
		{&APIKey{ID: 3, UserID: 9, User: &User{ID: 9}}, "3zapi", id},
		{key, "3zapi_v2", id},
		{key, "3zapi_v2", row.TaskID},
	} {
		_, err := svc.VideoRetailReceipt(context.Background(), ledger, tc.key, tc.provider, tc.id)
		require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
	}
	// The native V2 provider must not expose an adapter task even if a ledger
	// implementation returns it for the native vendor ID.
	_, err = svc.VideoRetailReceipt(context.Background(), retailV2{task: row}, key, "3zapi_v2", row.TaskID)
	require.ErrorIs(t, err, ErrVideoRetailTaskNotFound)
}

func TestVideoRetailV2OnlyFinalCharge(t *testing.T) {
	key := &APIKey{ID: 3, UserID: 2, User: &User{ID: 2}}
	rawCredits, price := "38", "1.25000000"
	row := &GlobalAIOPCV2Task{APIKeyID: 3, UserID: 2, TaskID: "mcp-1", ReservedCost: "4.11", Amount: &rawCredits, ChargedCost: &price}
	for _, state := range []string{"polling", "review", "settled", "refunded"} {
		row.State = state
		if state == "refunded" {
			zero := "0.00000000"
			row.ChargedCost = &zero
		}
		r, err := (*OpenAIGatewayService)(nil).VideoRetailReceipt(context.Background(), retailV2{task: row}, key, "3zapi_v2", row.TaskID)
		require.NoError(t, err)
		require.Nil(t, r.Usage)
		switch state {
		case "settled":
			require.Equal(t, "settled", r.BillingStatus)
			require.Equal(t, "1.25", *r.ActualCost)
		case "refunded":
			require.Equal(t, "refunded", r.BillingStatus)
			require.Equal(t, "0", *r.ActualCost)
		default:
			require.Equal(t, "pending", r.BillingStatus)
			require.Nil(t, r.ActualCost)
		}
	}
}

type retailAccounts struct {
	AccountRepository
	rows []Account
}

func (r retailAccounts) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]Account, error) {
	return r.rows, nil
}
func (r retailAccounts) ListAllByGroup(context.Context, int64) ([]Account, error) {
	return r.rows, nil
}

func TestVideoRetailPricesUsesArkNativePriceAndChecksAccess(t *testing.T) {
	a := seedanceTestAccount()
	price, zero := 0.0000144, 0.0
	g := &Group{ID: 7, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, AllowImageGeneration: true, RateMultiplier: 1.5, ModelPricing: []ChannelModelPricing{
		{Models: []string{"ark-seedance-2.0-standard-720p-refvideo"}, OutputPrice: &price},
		{Models: []string{"ark-seedance-2.0-standard-720p-no-refvideo"}, OutputPrice: &zero},
	}}
	key := &APIKey{ID: 9, UserID: 5, User: &User{ID: 5}, Status: StatusActive, Group: g, GroupID: &g.ID}
	s := &OpenAIGatewayService{accountRepo: retailAccounts{rows: []Account{*a}}}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	r, err := s.ReadVideoRetailPrices(context.Background(), key, nil, nil, at)
	require.NoError(t, err)
	require.Equal(t, at, r.ObservedAt)
	require.Len(t, r.Items, 8)
	for _, item := range r.Items {
		require.Equal(t, "3zapi", item.Provider)
		require.Equal(t, "million_completion_tokens", *item.BillingUnit)
		require.Equal(t, "video", item.Model)
		if item.Resolution != "720p" {
			require.Equal(t, "unquotable", item.QuoteStatus)
			require.Nil(t, item.UnitPrice)
			continue
		}
		require.Equal(t, "quoted", item.QuoteStatus)
		if item.HasReferenceVideo {
			require.Equal(t, "21.6", *item.UnitPrice)
		} else {
			require.Equal(t, "0", *item.UnitPrice)
		}
	}
	g.AllowImageGeneration = false
	r, err = s.ReadVideoRetailPrices(context.Background(), key, nil, nil, at)
	require.NoError(t, err)
	require.Empty(t, r.Items)
	g.AllowImageGeneration = true
	g.IsExclusive = true
	r, err = s.ReadVideoRetailPrices(context.Background(), key, nil, nil, at)
	require.NoError(t, err)
	require.Empty(t, r.Items)
}

func TestVideoRetailV2AdmittedButMissingSecondEvidence(t *testing.T) {
	a := v2CatalogTestAccount()
	a.Status, a.Schedulable = StatusActive, true
	skus := []GlobalAIOPCV2SKU{
		{SKU: "time", ModelKey: "sd_2.5_flash_special", ChildModelKey: "not-public-child", BillingUnit: "TIME_BASED", UnitPrice: "3", PriceDisplay: "3/秒", Resolution: "720p", Configured: true, Revision: "v1"},
		{SKU: "verified", ModelKey: "sd_2.5_flash_special", BillingUnit: "TIME_BASED", UnitPrice: "0.2", PriceDisplay: "0.2积分/秒", Resolution: "480p", Configured: true, Revision: "v1"},
		{SKU: "token", ModelKey: "sd_2.0_special", BillingUnit: "TIME_TOKEN_BASED", UnitPrice: "4", Resolution: "720p", Configured: true, Revision: "v1"},
		{SKU: "unrelated", ModelKey: "other-video", BillingUnit: "TIME_BASED", UnitPrice: "5", Resolution: "720p", Configured: true, Revision: "v1"},
	}
	for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, skus) {
		a.Extra[k] = v
	}
	for _, sku := range skus {
		rule := GlobalAIOPCV2Rule{SKU: sku.SKU, SKURevision: sku.Revision, Mode: "cost_multiplier", CreditRate: "0.2", MaxCredits: "10", CostMultiplier: "2", Confirmed: true}
		if isRetailV2Seedance(sku) {
			rule = effectiveV2SaleRule(rule, DefaultSeedanceMultiplier)
		}
		update, err := NewGlobalAIOPCV2RuleUpdate(a, rule, defaultTestV2Multiplier)
		require.NoError(t, err)
		for k, v := range update {
			a.Extra[k] = v
		}
	}
	g := &Group{ID: 7, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, AllowImageGeneration: true, RoutingScope: GroupRoutingScopeVideo, SubscriptionType: "standard"}
	key := &APIKey{ID: 9, UserID: 5, User: &User{ID: 5}, Status: StatusActive, Group: g, GroupID: &g.ID}
	s := &OpenAIGatewayService{accountRepo: retailAccounts{rows: []Account{*a}}, settingService: NewSettingService(&partialPayloadSettingRepoStub{}, nil)}
	for _, allowed := range []bool{false, true} {
		r, err := s.ReadVideoRetailPrices(context.Background(), key, nil, retailV2{allowed: allowed}, time.Now())
		require.NoError(t, err)
		if !allowed {
			require.Empty(t, r.Items)
			continue
		}
		require.Len(t, r.Items, 4) // Both reservation modes remain discoverable, with and without reference video.
		for _, item := range r.Items {
			require.Equal(t, "3zapi_v2", item.Provider)
			require.Equal(t, "sd_2.5_flash_special", item.Model)
			require.Equal(t, "unquotable", item.QuoteStatus)
			require.Nil(t, item.UnitPrice)
			require.Nil(t, item.BillingUnit)
		}
	}
}

type videoRetailAuthoritativeGroup struct {
	GroupRepository
	group *Group
	calls int
	err   error
}

func (r *videoRetailAuthoritativeGroup) GetByIDLite(_ context.Context, id int64) (*Group, error) {
	r.calls++
	if id != r.group.ID {
		return nil, errors.New("wrong group")
	}
	return r.group, r.err
}

func TestVideoRetailArkUsesAuthoritativeGroupForQuoteAndFreeze(t *testing.T) {
	ctx := context.Background()
	const ref = "ark-seedance-2.0-standard-720p-refvideo"
	const noRef = "ark-seedance-2.0-standard-720p-no-refvideo"
	const fallback = "ark-seedance-2.0-standard-1080p-refvideo"
	row := func(sku string, price float64) ChannelModelPricing {
		return ChannelModelPricing{Platform: PlatformOpenAI, Models: []string{sku}, OutputPrice: &price}
	}
	a := seedanceTestAccount()
	auth := &Group{ID: 7, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, AllowImageGeneration: true, RateMultiplier: 1.5}
	authoritative := *auth
	authoritative.ModelPricing = []ChannelModelPricing{row(ref, 0.0000144), row(noRef, 0)}
	groups := &videoRetailAuthoritativeGroup{group: &authoritative}
	ch := &ChannelService{groupRepo: groups}
	ch.cache.Store(populateChannelCache([]Channel{{Status: StatusActive, GroupIDs: []int64{7}, ModelPricing: []ChannelModelPricing{row(ref, 0.00005), row(noRef, 0.00006), row(fallback, 0.000005)}}}, map[int64]string{7: PlatformOpenAI}))
	s := &OpenAIGatewayService{accountRepo: retailAccounts{rows: []Account{*a}}, channelService: ch}
	key := &APIKey{ID: 9, UserID: 5, User: &User{ID: 5}, Status: StatusActive, Group: auth, GroupID: &auth.ID}
	at := time.Now()
	r, err := s.ReadVideoRetailPrices(ctx, key, nil, nil, at)
	require.NoError(t, err)
	require.Equal(t, 1, groups.calls)
	expected := map[VideoRetailSpecification]string{{"3zapi", "video", "720p", true}: "21.6", {"3zapi", "video", "720p", false}: "0", {"3zapi", "video", "1080p", true}: "7.5"}
	for _, item := range r.Items {
		want, ok := expected[item.VideoRetailSpecification]
		if !ok {
			require.Nil(t, item.UnitPrice)
			continue
		}
		require.NotNil(t, item.UnitPrice)
		require.Equal(t, want, *item.UnitPrice)
		q, err := s.PrepareSeedanceCreate(ctx, a, key, []byte(`{}`), SeedanceRequestInfo{Model: item.Model, Resolution: item.Resolution, HasReferenceVideo: item.HasReferenceVideo}, ChannelMappingResult{}, at)
		require.NoError(t, err)
		price := map[string]float64{"21.6": 21.6, "0": 0, "7.5": 7.5}[want]
		require.InDelta(t, price, q.Quote().OutputPricePerToken*1e6, 1e-12)
		delete(expected, item.VideoRetailSpecification)
	}
	require.Empty(t, expected)
	groups.err = errors.New("group store down")
	_, err = s.ReadVideoRetailPrices(ctx, key, nil, nil, at)
	require.ErrorIs(t, err, groups.err)
	_, err = s.PrepareSeedanceCreate(ctx, a, key, []byte(`{}`), SeedanceRequestInfo{Model: "video", Resolution: "1080p", HasReferenceVideo: true}, ChannelMappingResult{}, at)
	require.ErrorIs(t, err, groups.err)
}

func TestVideoRetailPriceConflictAndV2Target(t *testing.T) {
	prices := map[VideoRetailSpecification]VideoRetailPrice{}
	unit, one, two := "million_completion_tokens", "1", "2"
	x := VideoRetailPrice{VideoRetailSpecification: VideoRetailSpecification{"3zapi", "video", "720p", false}, BillingUnit: &unit, UnitPrice: &one, QuoteStatus: "quoted"}
	mergeVideoRetailPrice(prices, x)
	mergeVideoRetailPrice(prices, x)
	require.Equal(t, "quoted", prices[x.VideoRetailSpecification].QuoteStatus)
	x.UnitPrice = &two
	mergeVideoRetailPrice(prices, x)
	mergeVideoRetailPrice(prices, x)
	require.Nil(t, prices[x.VideoRetailSpecification].UnitPrice)
	require.Equal(t, "unquotable", prices[x.VideoRetailSpecification].QuoteStatus)
	require.True(t, isRetailV2Seedance(GlobalAIOPCV2SKU{ModelKey: "sd_2.5_flash_special", BillingUnit: "TIME_BASED"}))
	require.False(t, isRetailV2Seedance(GlobalAIOPCV2SKU{ModelKey: "sd_2.5_flash_special", BillingUnit: "TIME_TOKEN_BASED"}))
	require.False(t, isRetailV2Seedance(GlobalAIOPCV2SKU{ModelKey: "another-provider-video", BillingUnit: "TIME_BASED"}))
}
