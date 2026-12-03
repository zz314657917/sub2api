package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

// Share one durable task and one outbox lease between many independent pollers.
type seedanceLedgerStore struct {
	OpenAIVideoTaskRepository
	mu        sync.Mutex
	task      OpenAIVideoTask
	leases    map[string]bool
	commands  []UsageBillingCommand
	logs      []UsageLog
	markerErr error // inject a crash after the outbox applied but before the video row advanced
}

func (r *seedanceLedgerStore) UpsertSubmitted(_ context.Context, in *OpenAIVideoTaskUpsertInput) (*OpenAIVideoTask, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.task.TaskID != "" {
		return nil, ErrSeedanceTaskConflict
	}
	r.task = OpenAIVideoTask{TaskID: in.TaskID, Provider: in.Provider, UserID: in.UserID, APIKeyID: in.APIKeyID, GroupID: in.GroupID, AccountID: in.AccountID, Model: in.Model, BillingModel: in.BillingModel, UpstreamModel: in.UpstreamModel, ChannelID: in.ChannelID, OriginalModel: in.OriginalModel, ChannelMappedModel: in.ChannelMappedModel, BillingModelSource: in.BillingModelSource, ModelMappingChain: in.ModelMappingChain, RequestPayloadHash: in.RequestPayloadHash, SubmitResponse: in.SubmitResponse, Status: in.Status, CreatedAt: time.Now(), BillingStatus: OpenAIVideoTaskBillingPending}
	t := r.task
	return &t, nil
}

func (r *seedanceLedgerStore) GetByTaskID(context.Context, string, string) (*OpenAIVideoTask, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.task
	return &t, nil
}
func (r *seedanceLedgerStore) UpdateStatus(_ context.Context, in *OpenAIVideoTaskStatusUpdate) (*OpenAIVideoTask, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if in.SettlementRequestID != "" {
		if r.markerErr != nil {
			return nil, r.markerErr
		}
		if r.leases[in.SettlementRequestID] {
			r.task.BillingStatus = OpenAIVideoTaskBillingCharged
			logID := int64(1)
			r.task.UsageLogID = &logID
		}
	} else if r.task.CompletedAt == nil {
		now := time.Now()
		r.task.CompletedAt = &now
		r.task.Status = in.Status
		r.task.LastStatusResponse = in.LastStatusResponse
		r.task.BillingStatus = in.BillingStatus
	}
	t := r.task
	return &t, nil
}

type seedanceLedgerLogs struct {
	gatewayTrialSettlementLogRepo
	store *seedanceLedgerStore
}

func (r *seedanceLedgerLogs) CreatePendingPayloadWithOwnership(_ context.Context, log *UsageLog, _ *UsageBillingSettlementPayload) (bool, bool, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	log.ID = 1
	if applied, ok := r.store.leases[log.RequestID]; ok {
		return false, applied, nil
	}
	r.store.leases[log.RequestID] = false
	r.store.logs = append(r.store.logs, *log)
	return true, false, nil
}

type seedanceLedgerBilling struct{ store *seedanceLedgerStore }

func (r seedanceLedgerBilling) Apply(_ context.Context, cmd *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	r.store.commands = append(r.store.commands, *cmd)
	r.store.leases[cmd.RequestID] = true
	return &UsageBillingApplyResult{Applied: true}, nil
}

func seedanceLedgerSetup() (*OpenAIGatewayService, *seedanceLedgerStore, *OpenAIVideoTaskSettleInput) {
	groupID := int64(5)
	price := 0.002
	r := &seedanceLedgerStore{leases: map[string]bool{}, task: OpenAIVideoTask{TaskID: "seedance:task-1", Provider: OpenAIVideoTaskProviderArk, UserID: 2, APIKeyID: 3, GroupID: &groupID, AccountID: 9, Model: "video-alias", OriginalModel: "video-alias", ChannelMappedModel: "video-priced", BillingModelSource: BillingModelSourceChannelMapped, UpstreamModel: "ep-private", RequestPayloadHash: "creation-hash", BillingStatus: OpenAIVideoTaskBillingPending, CreatedAt: time.Now()}}
	s := newOpenAITrialSettlementService(&seedanceLedgerLogs{store: r}, seedanceLedgerBilling{r})
	s.openaiVideoTaskRepo = r
	key := &APIKey{ID: 3, UserID: 2, GroupID: &groupID, Group: &Group{ID: groupID, RateMultiplier: 1, ModelPricing: []ChannelModelPricing{{Models: []string{"video-priced"}, BillingMode: BillingModeToken, OutputPrice: &price}}}}
	in := &OpenAIVideoTaskSettleInput{TaskID: r.task.TaskID, User: &User{ID: 2}, APIKey: key, Account: seedanceTestAccount()}
	return s, r, in
}

func TestSeedanceLedgerOwnership(t *testing.T) {
	s, r, in := seedanceLedgerSetup()
	ctx := context.Background()
	_, err := s.GetOwnedSeedanceTask(ctx, in.TaskID, in.APIKey, in.User)
	require.NoError(t, err)
	other := int64(6)
	for _, key := range []*APIKey{{ID: 3, UserID: 7, GroupID: r.task.GroupID}, {ID: 4, UserID: 2, GroupID: r.task.GroupID}, {ID: 3, UserID: 2, GroupID: &other}, {ID: 3, UserID: 2}} {
		_, err := s.GetOwnedSeedanceTask(ctx, in.TaskID, key, &User{ID: key.UserID})
		require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	}
	for _, id := range []string{"task-1", "seedance:task-2", "seedance:.."} {
		_, err := s.GetOwnedSeedanceTask(ctx, id, in.APIKey, in.User)
		require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	}
	in.Account = &Account{ID: 10}
	require.ErrorIs(t, s.SettleSeedanceTask(ctx, in), ErrSeedanceTaskNotFound)
	r.task.Provider = OpenAIVideoTaskProviderOpenAI
	_, err = s.GetOwnedSeedanceTask(ctx, in.TaskID, in.APIKey, in.User)
	require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	r.task.Provider = OpenAIVideoTaskProviderArk
	r.task.GroupID = nil
	in.APIKey.GroupID = nil
	in.APIKey.Group = nil
	_, err = s.GetOwnedSeedanceTask(ctx, in.TaskID, in.APIKey, in.User)
	require.NoError(t, err)
}

func TestSeedanceLedgerResolveBoundDefault(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*APIKey, *OpenAIVideoTask)
		allow  bool
	}{
		{"unlisted default", nil, true},
		{"enabled default", func(k *APIKey, _ *OpenAIVideoTask) {
			k.MultiGroupRoutes = append(k.MultiGroupRoutes, domain.APIKeyMultiGroupRoute{GroupID: k.Group.ID, Enabled: true})
		}, true},
		{"disabled default route", func(k *APIKey, _ *OpenAIVideoTask) {
			k.MultiGroupRoutes = append(k.MultiGroupRoutes, domain.APIKeyMultiGroupRoute{GroupID: k.Group.ID})
		}, false},
		{"text only default route", func(k *APIKey, _ *OpenAIVideoTask) {
			k.MultiGroupRoutes = append(k.MultiGroupRoutes, domain.APIKeyMultiGroupRoute{GroupID: k.Group.ID, Enabled: true, TextOnly: true})
		}, false},
		{"unavailable", func(k *APIKey, _ *OpenAIVideoTask) { k.UnavailableRouteGroupIDs = map[int64]struct{}{k.Group.ID: {}} }, false},
		{"inactive", func(k *APIKey, _ *OpenAIVideoTask) { k.Group.Status = StatusDisabled }, false},
		{"model revoked", func(k *APIKey, _ *OpenAIVideoTask) { k.Group.ModelMatchPatterns = []string{"new-model"} }, false},
		{"empty model policy", func(k *APIKey, _ *OpenAIVideoTask) { k.Group.ModelMatchPatterns = nil }, false},
		{"wrong scope", func(k *APIKey, _ *OpenAIVideoTask) { k.Group.RoutingScope = GroupRoutingScopeInference }, false},
		{"wrong platform", func(k *APIKey, _ *OpenAIVideoTask) { k.Group.Platform = PlatformAnthropic }, false},
		{"membership revoked", func(k *APIKey, _ *OpenAIVideoTask) { k.Group.IsExclusive = true }, false},
		{"different owner", func(_ *APIKey, task *OpenAIVideoTask) { task.UserID++ }, false},
		{"different key", func(_ *APIKey, task *OpenAIVideoTask) { task.APIKeyID++ }, false},
		{"missing binding", func(_ *APIKey, task *OpenAIVideoTask) { task.GroupID = nil }, false},
		{"legacy empty model policy", func(k *APIKey, _ *OpenAIVideoTask) { k.MultiGroupRoutes, k.Group.ModelMatchPatterns = nil, nil }, true},
		{"legacy model revoked", func(k *APIKey, _ *OpenAIVideoTask) {
			k.MultiGroupRoutes, k.Group.ModelMatchPatterns = nil, []string{"new-model"}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, in := seedanceLedgerSetup()
			k := in.APIKey
			g := k.Group
			g.Hydrated, g.Platform, g.Status, g.RoutingScope = true, PlatformOpenAI, StatusActive, GroupRoutingScopeVideo
			g.ModelMatchPatterns = []string{"video-*"}
			k.MultiGroupRoutes = []domain.APIKeyMultiGroupRoute{{GroupID: 12, Enabled: true}}
			if tc.change != nil {
				tc.change(k, &r.task)
			}
			bound, effective, err := s.ResolveOwnedSeedanceTask(context.Background(), in.TaskID, k, in.User)
			if !tc.allow {
				require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
				require.Nil(t, effective)
				require.Nil(t, bound)
				return
			}
			require.NoError(t, err)
			require.Same(t, k, effective)
			require.Equal(t, r.task.AccountID, bound.AccountID)
		})
	}
}

func TestSeedanceLedgerResolveOnlyAuthorizedBoundRoute(t *testing.T) {
	s, _, in := seedanceLedgerSetup()
	g := in.APIKey.Group
	g.Hydrated, g.Platform, g.Status, g.RoutingScope = true, PlatformOpenAI, StatusActive, GroupRoutingScopeVideo
	g.ModelMatchPatterns = []string{"video-*"}
	key := *in.APIKey
	key.Group = &Group{ID: 12, Hydrated: true, Platform: PlatformOpenAI, Status: StatusActive}
	key.GroupID = &key.Group.ID
	key.MultiGroupRoutes = []domain.APIKeyMultiGroupRoute{{GroupID: g.ID, Enabled: true}}
	key.MultiGroupRouteGroups = []*Group{g}
	lookup := func() (*APIKey, error) {
		_, k, err := s.ResolveOwnedSeedanceTask(context.Background(), in.TaskID, &key, in.User)
		return k, err
	}
	k, err := lookup()
	require.NoError(t, err)
	require.Equal(t, g.ID, *k.GroupID)
	require.EqualValues(t, 12, *key.GroupID)
	g.IsExclusive = true
	_, err = lookup()
	require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	in.User.AllowedGroups = []int64{g.ID}
	_, err = lookup()
	require.NoError(t, err)
	key.MultiGroupRoutes[0].Enabled = false
	_, err = lookup()
	require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	key.MultiGroupRoutes[0].Enabled = true
	key.MultiGroupRoutes[0].TextOnly = true
	_, err = lookup()
	require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	key.MultiGroupRoutes[0].TextOnly = false
	g.ModelMatchPatterns = []string{"no-match"}
	_, err = lookup()
	require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
	g.ModelMatchPatterns = []string{"*"}
	key.UnavailableRouteGroupIDs = map[int64]struct{}{g.ID: {}}
	_, err = lookup()
	require.ErrorIs(t, err, ErrSeedanceTaskNotFound)
}

func TestSeedanceLedgerConcurrentSuccess(t *testing.T) {
	r, in, _ := seedanceLockedFixture(t, true, 0.002, 2)
	in.APIKey.Group.ModelPricing = nil
	in.APIKey.Group.RateMultiplier = 71
	const n = 32
	errs := make(chan error, n)
	barrier := make(chan struct{})
	for i := 0; i < n; i++ {
		go func(i int) {
			<-barrier
			input := *in
			input.StatusBody = []byte(fmt.Sprintf(`{"id":"task-1","status":"succeeded","model":"not-a-billing-model","content":{"video_url":"secret"},"usage":{"completion_tokens":%d}}`, 400+i))
			ctx := context.WithValue(context.Background(), ctxkey.ClientRequestID, fmt.Sprintf("poll-%d", i))
			errs <- seedanceLedgerInstance(r).SettleSeedanceTask(ctx, &input)
		}(i)
	}
	close(barrier)
	delivered := 0
	for i := 0; i < n; i++ {
		if err := <-errs; err == nil {
			delivered++
		} else {
			require.ErrorIs(t, err, ErrSeedanceSettlementPending)
		}
	}
	require.Positive(t, delivered)
	require.Len(t, r.commands, 1)
	cmd := r.commands[0]
	o, err := readSeedanceObservation(r.task.LastStatusResponse, in.TaskID)
	require.NoError(t, err)
	require.Equal(t, *o.Usage.CompletionTokens, cmd.OutputTokens)
	require.Zero(t, cmd.InputTokens)
	require.Equal(t, "seedance:task-1", cmd.RequestID)
	require.Equal(t, "creation-hash", cmd.RequestPayloadHash)
	require.Equal(t, "video", cmd.MediaType)
	require.InDelta(t, float64(cmd.OutputTokens)*0.004, cmd.BalanceCost, 1e-9)
	require.Len(t, r.logs, 1)
	require.Equal(t, cmd.BalanceCost, r.logs[0].ActualCost)
	require.Equal(t, 2.0, r.logs[0].RateMultiplier)
	require.Equal(t, "charged", r.task.BillingStatus)
	require.NotContains(t, string(r.task.LastStatusResponse), "secret")
}

func TestSeedanceLedgerNonSuccessAndInvalidUsage(t *testing.T) {
	for _, status := range []string{"queued", "running", "failed", "cancelled", "expired"} {
		t.Run(status, func(t *testing.T) {
			s, r, in := seedanceLedgerSetup()
			in.StatusBody = []byte(fmt.Sprintf(`{"id":"task-1","status":%q,"usage":{"completion_tokens":99}}`, status))
			require.NoError(t, s.SettleSeedanceTask(context.Background(), in))
			require.Empty(t, r.commands)
			if status == "failed" || status == "cancelled" || status == "expired" {
				require.Equal(t, OpenAIVideoTaskBillingFailedNoCost, r.task.BillingStatus)
				in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":99}}`)
				require.Error(t, s.SettleSeedanceTask(context.Background(), in))
				require.Empty(t, r.commands)
			}
		})
	}
	for _, body := range []string{`{"id":"task-1","status":"succeeded"}`, `{"id":"other","status":"succeeded","usage":{"completion_tokens":1}}`, `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":-3}}`, `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":1.5}}`, `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":"3"}}`} {
		s, r, in := seedanceLedgerSetup()
		in.StatusBody = []byte(body)
		require.Error(t, s.SettleSeedanceTask(context.Background(), in))
		require.Nil(t, r.task.CompletedAt)
		require.Empty(t, r.commands)
	}
}

func TestSeedanceLedgerRejectMissingOrVideoRateThenAllowExplicitFree(t *testing.T) {
	s, r, in := seedanceLedgerSetup()
	p := &in.APIKey.Group.ModelPricing[0]
	p.OutputPrice = nil
	in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":125}}`)
	ctx := context.Background()
	for _, mode := range []BillingMode{BillingModeToken, BillingModeVideo, BillingModePerRequest} {
		p.BillingMode = mode
		err := s.SettleSeedanceTask(ctx, in)
		require.True(t, errors.Is(err, ErrModelPricingUnavailable))
		require.Empty(t, r.commands)
		require.Equal(t, OpenAIVideoTaskBillingPending, r.task.BillingStatus)
	}
	free := float64(0)
	p.BillingMode = BillingModeToken
	p.OutputPrice = &free
	in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":999}}`)
	require.NoError(t, s.SettleSeedanceTask(ctx, in))
	require.Len(t, r.commands, 1)
	require.Zero(t, r.commands[0].BalanceCost)
	require.Equal(t, 125, r.commands[0].OutputTokens)
}

func seedanceLockedFixture(t *testing.T, ref bool, price, multiplier float64) (*seedanceLedgerStore, *OpenAIVideoTaskSettleInput, *OpenAIVideoTaskRecordInput) {
	t.Helper()
	creator, store, in := seedanceLedgerSetup()
	store.task = OpenAIVideoTask{}
	sku := "ark-seedance-2.0-standard-4k-no-refvideo"
	if ref {
		sku = "ark-seedance-2.0-standard-4k-refvideo"
	}
	q := &SeedanceQuote{Version: 1, SKU: sku, Family: "2.0-standard", Resolution: "4k", HasReferenceVideo: ref, Unit: "balance_units_per_completion_token", PricingSource: PricingSourceGroup, RequestedModel: "video-alias", UpstreamModel: "ep-private", UserID: 2, APIKeyID: 3, GroupID: 5, AccountID: 9, BaseOutputPricePerToken: price, RateMultiplier: multiplier, OutputPricePerToken: price * multiplier}
	record := &OpenAIVideoTaskRecordInput{Quote: q, Result: &OpenAIForwardResult{Model: "mapped-alias", UpstreamModel: "ep-private", ResponseID: in.TaskID, ResponseBody: []byte(`{"media":"https://secret.invalid/cdn"}`)}, User: in.User, APIKey: in.APIKey, Account: in.Account, RequestPayloadHash: "creation-hash", ChannelUsageFields: ChannelUsageFields{ChannelID: 7, OriginalModel: "video-alias", ChannelMappedModel: "mapped-alias"}}
	require.NoError(t, creator.RecordSeedanceTask(context.Background(), record))
	require.NotContains(t, string(store.task.SubmitResponse), "secret.invalid")
	return store, in, record
}

func seedanceLedgerInstance(store *seedanceLedgerStore) *OpenAIGatewayService {
	s := newOpenAITrialSettlementService(&seedanceLedgerLogs{store: store}, seedanceLedgerBilling{store})
	s.openaiVideoTaskRepo = store
	return s
}

func TestSeedanceLockedReconciliationAfterRestart(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ref         bool
		price, rate float64
		tokens      int
		want        float64
	}{
		{"no reference", false, 22.1 / 1e6, 1, 100000, 2.21}, {"reference", true, 13.6 / 1e6, 1, 100000, 1.36}, {"single multiplier", true, 13.6 / 1e6, 1.5, 100000, 2.04}, {"zero tokens", false, 22.1 / 1e6, 1, 0, 0},
		{"round extended charge once", false, 0.0000000043, 1, 4, 0.00000002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store, in, record := seedanceLockedFixture(t, tc.ref, tc.price, tc.rate)
			original := string(store.task.SubmitResponse)
			record.Quote.BaseOutputPricePerToken = 50
			record.Quote.OutputPricePerToken = 50 * tc.rate
			require.ErrorIs(t, seedanceLedgerInstance(store).RecordSeedanceTask(ctx, record), ErrSeedanceTaskConflict)
			require.Equal(t, original, string(store.task.SubmitResponse))
			in.APIKey.Group.ModelPricing = nil
			in.APIKey.Group.RateMultiplier = 99
			in.StatusBody = []byte(fmt.Sprintf(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":%d}}`, tc.tokens))
			store.markerErr = errors.New("injected marker outage")
			require.ErrorIs(t, seedanceLedgerInstance(store).SettleSeedanceTask(ctx, in), store.markerErr)
			require.Equal(t, OpenAIVideoTaskBillingPending, store.task.BillingStatus)
			// No additional successful status or price lookup is necessary on retry.
			in.StatusBody = []byte(`{"id":"task-1","status":"running"}`)
			store.markerErr = nil
			require.NoError(t, seedanceLedgerInstance(store).SettleSeedanceTask(ctx, in))
			require.Equal(t, OpenAIVideoTaskBillingCharged, store.task.BillingStatus)
			require.Len(t, store.commands, 1)
			require.Len(t, store.logs, 1)
			log := store.logs[0]
			require.Equal(t, record.Quote.SKU, *log.BillingTier)
			require.LessOrEqual(t, len(*log.BillingTier), 50)
			require.Equal(t, tc.rate, log.RateMultiplier)
			require.Equal(t, tc.tokens, log.OutputTokens)
			require.Equal(t, float64(tc.tokens)*tc.price, log.OutputCost)
			require.Equal(t, log.OutputCost, log.TotalCost)
			require.InDelta(t, tc.want, log.ActualCost, 1e-12)
			require.Equal(t, log.ActualCost, store.commands[0].BalanceCost)
		})
	}
}

func TestSeedancePendingLeaseWithholdsSuccess(t *testing.T) {
	s, store, in := seedanceLedgerSetup()
	store.leases[seedanceBillingID(in.TaskID)] = false
	in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":125}}`)
	require.ErrorIs(t, s.SettleSeedanceTask(context.Background(), in), ErrSeedanceSettlementPending)
	require.Empty(t, store.commands)
	store.leases[seedanceBillingID(in.TaskID)] = true
	require.NoError(t, s.SettleSeedanceTask(context.Background(), in))
	require.Empty(t, store.commands)
	store.task.UsageLogID = nil
	require.ErrorIs(t, s.SettleSeedanceTask(context.Background(), in), ErrSeedanceSettlementPending)
}

func TestSeedanceLockedQuoteSurvivesDeletedChannel(t *testing.T) {
	store, in, _ := seedanceLockedFixture(t, false, 0.002, 2)
	store.task.ChannelID = 0 // ON DELETE SET NULL
	in.APIKey.Group.ModelPricing = nil
	in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":1000}}`)
	require.NoError(t, seedanceLedgerInstance(store).SettleSeedanceTask(context.Background(), in))
	require.Len(t, store.commands, 1)
	require.Equal(t, 4.0, store.commands[0].BalanceCost)
}

func TestSeedanceLockedRejectCorruptQuotes(t *testing.T) {
	for name, value := range map[string]any{"version": 404, "sku": "generic-video", "task_id": "seedance:other", "channel_id": 8, "user_id": 22, "api_key_id": 30, "group_id": 55, "account_id": 90, "requested_model": "wrong", "upstream_model": "ep-other", "output_price_per_token": 77, "family": "2.0-fast", "resolution": "720p", "has_reference_video": true, "base_output_price_per_token": nil, "rate_multiplier": nil, "__missing_price": nil, "__empty": nil, "__json_null": nil, "__truncated": nil} {
		t.Run(name, func(t *testing.T) {
			store, in, _ := seedanceLockedFixture(t, false, 0.002, 2)
			var fields map[string]any
			require.NoError(t, json.Unmarshal(store.task.SubmitResponse, &fields))
			fields[name] = value
			switch name {
			case "__json_null":
				store.task.SubmitResponse = []byte(`null`)
			case "__empty":
				store.task.SubmitResponse = []byte{}
			case "__truncated":
				store.task.SubmitResponse = []byte(`{`)
			default:
				if name == "__missing_price" {
					delete(fields, name)
					delete(fields, "output_price_per_token")
				}
				b, err := json.Marshal(fields)
				require.NoError(t, err)
				store.task.SubmitResponse = b
			}
			in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":123}}`)
			require.Error(t, seedanceLedgerInstance(store).SettleSeedanceTask(context.Background(), in))
			require.Empty(t, store.commands)
			require.Empty(t, store.logs)
			require.Equal(t, OpenAIVideoTaskBillingPending, store.task.BillingStatus)
		})
	}
}

func TestSeedanceLockedIndependentAccountStats(t *testing.T) {
	store, in, _ := seedanceLockedFixture(t, false, 0.002, 2)
	s := seedanceLedgerInstance(store)
	statsPrice := 0.007
	cache := newEmptyChannelCache()
	cache.loadedAt = time.Now()
	cache.groupPlatform[5] = PlatformOpenAI
	cache.channelByGroupID[5] = &Channel{ID: 7, Status: StatusActive, AccountStatsPricingRules: []AccountStatsPricingRule{{GroupIDs: []int64{5}, Pricing: []ChannelModelPricing{{Platform: PlatformOpenAI, Models: []string{"ep-private"}, OutputPrice: &statsPrice}}}}}
	s.channelService = &ChannelService{}
	s.channelService.cache.Store(cache)
	in.StatusBody = []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":1000}}`)
	require.NoError(t, s.SettleSeedanceTask(context.Background(), in))
	require.Len(t, store.logs, 1)
	require.NotNil(t, store.logs[0].AccountStatsCost)
	require.Equal(t, 7.0, *store.logs[0].AccountStatsCost)
	require.Equal(t, 4.0, store.logs[0].ActualCost)
	require.Equal(t, 4.0, store.commands[0].BalanceCost)
}

func TestSeedanceLockedRecordRequiresQuoteBoundToCreate(t *testing.T) {
	store, _, record := seedanceLockedFixture(t, false, 0.01, 1)
	s := seedanceLedgerInstance(store)
	ctx := context.Background()
	store.task = OpenAIVideoTask{}
	record.Quote.RequestedModel = "wrong"
	require.Error(t, s.RecordSeedanceTask(ctx, record))
	record.Quote.RequestedModel = record.OriginalModel
	record.Quote.UpstreamModel = "wrong"
	require.Error(t, s.RecordSeedanceTask(ctx, record))
	record.Quote = nil
	require.Error(t, s.RecordSeedanceTask(ctx, record))
	require.Empty(t, store.task.TaskID)
	_, err := frozenSeedanceCost(&SeedanceQuote{BaseOutputPricePerToken: math.MaxFloat64, OutputPricePerToken: math.MaxFloat64}, 2)
	require.Error(t, err)
}

func TestSeedanceBillingIDFitsLegacyColumn(t *testing.T) {
	key := SeedanceTaskKey(strings.Repeat("a", 128))
	id := seedanceBillingID(key)
	require.LessOrEqual(t, len(id), 64)
	require.Equal(t, id, seedanceBillingID(key))
	require.False(t, validSeedanceTaskKey(id))
	require.NotEqual(t, id, seedanceBillingID(key+"b"))
}
