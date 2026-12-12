package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServiceTierBillingResolution(t *testing.T) {
	const key = OpenAIIgnoreDefaultServiceTierDowngradeExtraKey
	for _, tc := range []struct {
		kind, url string
		flag      any
		ignore    bool
	}{
		{AccountTypeAPIKey, "https://relay.test", true, true},
		{AccountTypeAPIKey, "http://relay.test:8000/v1", true, true},
		{AccountTypeAPIKey, "https://relay.test", "true", false},
		{AccountTypeAPIKey, "https://relay.test", false, false},
		{AccountTypeAPIKey, "", true, false},
		{AccountTypeAPIKey, "https://API.OPENAI.COM.:443/custom", true, false},
		{AccountTypeOAuth, "", nil, true},
		{AccountTypeSetupToken, "", nil, true},
	} {
		account := &Account{Platform: PlatformOpenAI, Type: tc.kind, Credentials: map[string]any{"base_url": tc.url}, Extra: map[string]any{key: tc.flag}}
		for _, requested := range []string{"priority", "ultrafast"} {
			resolution := ResolveOpenAIServiceTierBilling(account, requested, " DEFAULT ")
			require.Equal(t, !tc.ignore, resolution.Downgraded)
			require.Equal(t, "default", resolution.Observed)
			if tc.ignore {
				require.Equal(t, requested, resolution.Billing)
			} else {
				require.Equal(t, "default", resolution.Billing)
			}
			require.Equal(t, "flex", ResolveOpenAIServiceTierBilling(account, requested, "flex").Billing)
			require.Equal(t, requested, ResolveOpenAIServiceTierBilling(account, requested, "unknown").Billing)
		}
		require.Equal(t, "priority", ResolveOpenAIServiceTierBilling(account, "ultrafast", "priority").Billing)
		require.Equal(t, "flex", ResolveOpenAIServiceTierBilling(account, "flex", "priority").Billing)
	}
	require.Equal(t, "", ResolveOpenAIServiceTierBilling(nil, "", "priority").Billing)
}

func TestServiceTierBillingObservation(t *testing.T) {
	observer := &upstreamResponseModelObserver{}
	observer.ObserveOpenAI([]byte(`{"response":{"model":"m","service_tier":"default"}}`), "response.created")
	observer.ObserveOpenAI([]byte(`{"model":"m","service_tier":"auto"}`), "")
	observer.ObserveOpenAI([]byte(`{"model":"m","service_tier":"default"`), "")
	require.Empty(t, observer.ServiceTier())
	observer.ObserveOpenAI([]byte(`{"model":"m","service_tier":"fast"}`), "")
	require.Equal(t, "priority", observer.ServiceTier())
	observer.ObserveOpenAI([]byte(`{"model":"m","service_tier":"default"}`), "")
	require.Empty(t, observer.ServiceTier())
	observer.ObserveOpenAI([]byte(`{"response":{"model":"m","service_tier":"flex"}}`), "response.done")
	require.Equal(t, "flex", observer.ServiceTier())
}

func TestServiceTierBillingForwardPaths(t *testing.T) {
	jsonResult := runUpstreamResponseModelProductionPath(t, false, "application/json", `{"id":"resp_test","model":"gpt-5.2","service_tier":"flex","output":[],"usage":{"input_tokens":11,"output_tokens":7}}`)
	require.Equal(t, "flex", jsonResult.result.UpstreamResponseServiceTier)
	require.Equal(t, "flex", *jsonResult.log.ServiceTier)
	sse := `data: {"type":"response.created","response":{"model":"gpt-5.2","service_tier":"flex"}}

data: {"type":"response.completed","response":{"model":"gpt-5.2","service_tier":"default","usage":{"input_tokens":11,"output_tokens":7}}}

data: [DONE]

`
	stream := runUpstreamResponseModelProductionPath(t, true, "text/event-stream", sse)
	require.Equal(t, "default", stream.result.UpstreamResponseServiceTier)
	require.Nil(t, stream.log.ServiceTier)
	ws := runUpstreamResponseModelWSProductionPath(t, "gpt-5.2")
	require.Equal(t, "default", ws.result.UpstreamResponseServiceTier)
	require.Equal(t, "default", *ws.log.ServiceTier)
}

func TestServiceTierBillingRecordUsage(t *testing.T) {
	for _, tc := range []struct {
		enabled        bool
		observed, want string
		factor         float64
	}{
		{false, "default", "default", 1},
		{true, "default", "priority", 2},
		{true, "flex", "flex", 0.5},
	} {
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		svc := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
		requested := "priority"
		result := &OpenAIForwardResult{RequestID: "tier-test", ServiceTier: &requested, UpstreamResponseServiceTier: tc.observed, Model: "gpt-5.4", Usage: OpenAIUsage{InputTokens: 100, OutputTokens: 50}}
		account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.test"}, Extra: map[string]any{OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: tc.enabled}}
		err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, APIKey: &APIKey{ID: 2}, User: &User{ID: 3}, Account: account})
		require.NoError(t, err)
		require.Equal(t, tc.want, *logs.lastLog.ServiceTier)
		require.Equal(t, tc.observed, result.UpstreamResponseServiceTier)
		base, err := svc.billingService.CalculateCost(result.Model, UsageTokens{InputTokens: 100, OutputTokens: 50}, 1)
		require.NoError(t, err)
		require.InDelta(t, base.TotalCost*tc.factor, logs.lastLog.TotalCost, 1e-10)
	}
}
