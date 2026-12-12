//go:build unit

package service

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGPT63PricingUsageCacheTTL(t *testing.T) {
	svc := NewBillingService(nil, nil)
	for _, field := range []string{"input_tokens_details", "prompt_tokens_details"} {
		for _, tc := range []struct {
			details string
			want    float64
		}{
			{`{"ttl_30m_tokens":40,"ttl_12h_tokens":20}`, 0.0008},
			{`{"ttl_30m_tokens":40,"ttl_12h_tokens":21}`, 0.0006},
			{`{"ttl_12h_tokens":60}`, 0.0006},
			{`{"ttl_30m_tokens":-1,"ttl_12h_tokens":61}`, 0.0006},
		} {
			body := []byte(`{"usage":{"input_tokens":100,"` + field + `":{"cache_write_tokens":60,"cache_write_tokens_details":` + tc.details + `}}}`)
			usage, ok := extractOpenAIUsageFromJSONBytes(body)
			require.True(t, ok)
			var merged OpenAIUsage
			mergeOpenAIUsageNonZero(&merged, usage)
			tokens := UsageTokens{CacheCreationTokens: merged.CacheCreationInputTokens, CacheCreation30mTokens: merged.CacheCreation30mInputTokens, CacheCreation12hTokens: merged.CacheCreation12hInputTokens}
			for tier, rate := range map[string]float64{"": 1, "priority": 2} {
				cost, err := svc.CalculateCostWithServiceTier("gpt-6.3-astra", tokens, 1, tier)
				require.NoError(t, err)
				require.InDelta(t, tc.want*rate, cost.CacheCreationCost, 1e-12)
			}
		}
	}
}

func TestGPT63PricingRatesAndLongContext(t *testing.T) {
	const model = "gpt-6.3-astra"
	body, err := os.ReadFile("../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)
	catalog := &PricingService{}
	catalog.pricingData, err = catalog.parsePricingData(body)
	require.NoError(t, err)
	require.Contains(t, catalog.pricingData, model)

	for name, source := range map[string]*PricingService{
		"billing fallback": nil,
		"catalog fallback": {pricingData: map[string]*LiteLLMModelPricing{
			"gpt-6-astra": {InputCostPerToken: 10e-6},
			"gpt-6":       {InputCostPerToken: 11e-6},
			"gpt-6.3":     {InputCostPerToken: 12e-6},
		}},
		"embedded": catalog,
	} {
		t.Run(name, func(t *testing.T) {
			svc := NewBillingService(nil, source)
			for _, id := range []string{model, "openai/gpt-6.3-astra-2026-12-11", "gpt-6.3-astra-high"} {
				p, err := svc.GetModelPricing(id)
				require.NoError(t, err)
				require.True(t, p.StrictPriorityTier)
				require.True(t, p.InputPricePriorityExplicit && p.OutputPricePriorityExplicit)
				require.True(t, p.CacheCreationPriceExplicit && p.CacheCreationPricePriorityExplicit && p.CacheReadPricePriorityExplicit)
				require.True(t, p.LongContextMetadataPresent)
				require.Zero(t, p.UltrafastMultiplier)
				for _, resolver := range []*ModelPricingResolver{nil, NewModelPricingResolver(nil, svc)} {
					for tier, rate := range map[string]float64{"": 1, "priority": 2} {
						mixed, err := svc.CalculateCostUnified(CostInput{Model: id, Resolver: resolver, RateMultiplier: 1, ServiceTier: tier,
							Tokens: UsageTokens{CacheCreationTokens: 60, CacheCreation30mTokens: 40, CacheCreation12hTokens: 20}})
						require.NoError(t, err)
						require.InDelta(t, 0.0008*rate, mixed.CacheCreationCost, 1e-12)
						in := CostInput{Model: id, Resolver: resolver, RateMultiplier: 1, ServiceTier: tier,
							Tokens: UsageTokens{InputTokens: 270_000, OutputTokens: 500, CacheReadTokens: 1000, CacheCreationTokens: 1000}}
						at, err := svc.CalculateCostUnified(in)
						require.NoError(t, err)
						require.InDelta(t, 270_000*8e-6*rate, at.InputCost, 1e-12)
						require.InDelta(t, 500*40e-6*rate, at.OutputCost, 1e-12)
						require.InDelta(t, 1000*10e-6*rate, at.CacheCreationCost, 1e-12)
						require.InDelta(t, 1000*0.4e-6*rate, at.CacheReadCost, 1e-12)
						in.Tokens.InputTokens++
						over, err := svc.CalculateCostUnified(in)
						require.NoError(t, err)
						require.InDelta(t, 270_001*8e-6*rate*2, over.InputCost, 1e-12)
						require.InDelta(t, at.OutputCost*1.5, over.OutputCost, 1e-12)
						require.InDelta(t, at.CacheCreationCost*2, over.CacheCreationCost, 1e-12)
						require.InDelta(t, at.CacheReadCost*2, over.CacheReadCost, 1e-12)
					}
				}
			}
		})
	}
}

func TestGPT63PricingCacheTTLAdminOverrides(t *testing.T) {
	const model = "gpt-6.3-astra"
	svc := NewBillingService(nil, nil)
	resolver := NewModelPricingResolver(nil, svc)
	for _, price := range []float64{0, 7e-6, 10e-6} {
		for _, card := range []*ChannelModelPricing{
			{CacheWritePrice: &price},
			{Intervals: []PricingInterval{{CacheWritePrice: &price}}},
		} {
			base := *svc.fallbackPrices[model]
			resolved := &ResolvedPricing{Mode: BillingModeToken, BasePricing: &base, Source: PricingSourceChannel}
			resolver.applyTokenOverrides(card, resolved)
			for _, tier := range []string{"", "priority"} {
				cost, err := svc.CalculateCostUnified(CostInput{Model: model, Resolver: resolver, Resolved: resolved, RateMultiplier: 1, ServiceTier: tier,
					Tokens: UsageTokens{CacheCreationTokens: 60, CacheCreation30mTokens: 40, CacheCreation12hTokens: 20}})
				require.NoError(t, err)
				require.InDelta(t, 60*price, cost.CacheCreationCost, 1e-12)
			}
		}
	}
}

func TestGPT63PricingDynamicPrecedenceAndStrictPriority(t *testing.T) {
	catalog := &PricingService{}
	data, err := catalog.parsePricingData([]byte(`{
		"gpt-6-astra": {"input_cost_per_token": 10e-6},
		"gpt-6.3-astra": {"input_cost_per_token": 7e-6, "output_cost_per_token": 30e-6, "input_cost_per_token_priority": 99e-6},
		"gpt-6.3-astra-2026-12-11": {"input_cost_per_token": 6e-6},
		"openai/gpt-6.3-astra-2026-12-11": {
			"input_cost_per_token": 5e-6, "output_cost_per_token": 30e-6,
			"cache_creation_input_token_cost": 6e-6, "cache_read_input_token_cost": 0.3e-6,
			"input_cost_per_token_priority": 0, "output_cost_per_token_priority": 0,
			"cache_creation_input_token_cost_priority": 0, "cache_read_input_token_cost_priority": 0
		}
	}`))
	require.NoError(t, err)
	catalog.pricingData = data
	svc := NewBillingService(nil, catalog)
	for id, want := range map[string]float64{
		"gpt-6-astra":                     10e-6,
		"gpt-6.3-astra-high":              7e-6,
		"models/gpt-6.3-astra-2026-12-11": 6e-6,
		"openai/gpt-6.3-astra-2026-12-11": 5e-6,
	} {
		p, err := svc.GetModelPricing(id)
		require.NoError(t, err)
		require.Equal(t, want, p.InputPricePerToken, id)
	}
	tokens := UsageTokens{InputTokens: 100, OutputTokens: 50}
	partial, err := svc.CalculateCostWithServiceTier("gpt-6.3-astra", tokens, 1, "priority")
	require.NoError(t, err)
	require.InDelta(t, (100*7e-6+50*30e-6)*2, partial.TotalCost, 1e-12)
	tokens.CacheReadTokens, tokens.CacheCreationTokens = 10, 20
	free, err := svc.CalculateCostWithServiceTier("openai/gpt-6.3-astra-2026-12-11", tokens, 1, "priority")
	require.NoError(t, err)
	require.Zero(t, free.TotalCost)
}
