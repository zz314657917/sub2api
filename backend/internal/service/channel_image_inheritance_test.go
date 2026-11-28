package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// These fixtures exercise the real resolver/cache and billing functions without
// a database, provider, remote catalog, or build-tag-specific test helpers.
type channelImageCatalogRepository struct {
	ChannelRepository
	pricing ChannelModelPricing
}

func (r *channelImageCatalogRepository) ListAll(context.Context) ([]Channel, error) {
	return []Channel{{
		ID: 1, Status: StatusActive, GroupIDs: []int64{100},
		ModelPricing: []ChannelModelPricing{r.pricing},
	}}, nil
}

func (*channelImageCatalogRepository) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{100: PlatformAnthropic}, nil
}

func channelImageFloat(v float64) *float64 { return &v }

func channelImageCatalog() *ModelPricing {
	return &ModelPricing{
		InputPricePerToken: .001, OutputPricePerToken: .002,
		InputPricePerTokenPriority: .003, OutputPricePerTokenPriority: .004,
		CacheCreationPricePerToken: .005, CacheCreationPricePerTokenPriority: .006,
		CacheReadPricePerToken: .007, CacheReadPricePerTokenPriority: .008,
		ImageInputPricePerToken: .01, ImageOutputPricePerToken: .02,
		ImageCacheReadPricePerToken: .009,
		LongContextInputThreshold:   1000, LongContextInputMultiplier: 2,
		LongContextOutputMultiplier: 3,
	}
}

func channelImageFixture(card *ModelPricing, configured ChannelModelPricing, dynamic bool) (*BillingService, *ModelPricingResolver) {
	bs := &BillingService{fallbackPrices: map[string]*ModelPricing{"claude-sonnet-4": card}}
	if dynamic {
		bs.pricingService = &PricingService{pricingData: map[string]*LiteLLMModelPricing{
			"claude-sonnet-4": {
				InputCostPerToken: card.InputPricePerToken, OutputCostPerToken: card.OutputPricePerToken,
				InputCostPerTokenPriority: card.InputPricePerTokenPriority, OutputCostPerTokenPriority: card.OutputPricePerTokenPriority,
				CacheCreationInputTokenCost:         card.CacheCreationPricePerToken,
				CacheCreationInputTokenCostPriority: card.CacheCreationPricePerTokenPriority,
				CacheReadInputTokenCost:             card.CacheReadPricePerToken, CacheReadInputTokenCostPriority: card.CacheReadPricePerTokenPriority,
				InputCostPerImageToken: card.ImageInputPricePerToken, OutputCostPerImageToken: card.ImageOutputPricePerToken,
				CacheReadInputImageTokenCost: card.ImageCacheReadPricePerToken,
			},
		}}
	}
	configured.Platform = PlatformAnthropic
	configured.Models = []string{"claude-sonnet-4"}
	configured.BillingMode = BillingModeToken
	cs := NewChannelService(&channelImageCatalogRepository{pricing: configured}, nil, nil, nil)
	return bs, NewModelPricingResolver(cs, bs)
}

func TestChannelImageCatalogInheritanceEntrypoints(t *testing.T) {
	for _, catalog := range []string{"fallback", "dynamic", "no_image_price"} {
		for _, path := range []string{"direct", "flat", "interval_hit", "interval_miss", "group"} {
			for _, image := range []string{"nil", "zero", "nonzero", "input_zero_only", "output_zero_only"} {
				t.Run(catalog+"/"+path+"/"+image, func(t *testing.T) {
					card := channelImageCatalog()
					if catalog == "no_image_price" {
						card.ImageInputPricePerToken = 0
						card.ImageOutputPricePerToken = 0
					}
					original := *card
					configured := ChannelModelPricing{}
					wantInput, wantOutput := card.ImageInputPricePerToken, card.ImageOutputPricePerToken
					if wantInput == 0 {
						wantInput = .001
					}
					if wantOutput == 0 {
						wantOutput = .002
					}
					switch image {
					case "zero":
						configured.ImageInputPrice, configured.ImageOutputPrice = channelImageFloat(0), channelImageFloat(0)
						wantInput, wantOutput = 0, 0
					case "nonzero":
						configured.ImageInputPrice, configured.ImageOutputPrice = channelImageFloat(.03), channelImageFloat(.04)
						wantInput, wantOutput = .03, .04
					case "input_zero_only":
						configured.ImageInputPrice = channelImageFloat(0)
						wantInput = 0
					case "output_zero_only":
						configured.ImageOutputPrice = channelImageFloat(0)
						wantOutput = 0
					}
					if path == "interval_hit" || path == "interval_miss" {
						min, max := 0, 1000
						if path == "interval_miss" {
							min = 500
						}
						configured.Intervals = []PricingInterval{{
							MinTokens: min, MaxTokens: &max, InputPrice: channelImageFloat(.011),
							// Nil text/cache fields must keep existing interval zero semantics.
						}}
						if path == "interval_hit" && catalog == "no_image_price" {
							if image != "zero" && image != "nonzero" && image != "input_zero_only" {
								wantInput = .011
							}
							if image != "zero" && image != "nonzero" && image != "output_zero_only" {
								wantOutput = 0
							}
						}
					}
					bs, resolver := channelImageFixture(card, configured, catalog == "dynamic")
					var pricing *ModelPricing
					if path == "direct" {
						var err error
						pricing, err = bs.GetModelPricingWithChannel("claude-sonnet-4", &configured)
						require.NoError(t, err)
					} else {
						gid := int64(100)
						input := PricingInput{Model: "claude-sonnet-4", GroupID: &gid}
						if path == "group" {
							configured.Models = []string{"claude-sonnet-4"}
							input.Group = &Group{ID: gid, ModelPricing: []ChannelModelPricing{configured}}
						}
						resolved := resolver.Resolve(context.Background(), input)
						require.Equal(t, map[bool]string{true: PricingSourceGroup, false: PricingSourceChannel}[path == "group"], resolved.Source)
						pricing = resolver.GetIntervalPricing(resolved, 100)
					}
					require.NotNil(t, pricing)
					// A value copy must retain explicit free image input as well.
					copied := *pricing
					cost := bs.computeTokenBreakdown(&copied, UsageTokens{
						InputTokens: 100, ImageInputTokens: 20, OutputTokens: 50, ImageOutputTokens: 10,
					}, 1, "", false)
					require.InDelta(t, 20*wantInput, cost.ImageInputCost, 1e-12)
					require.InDelta(t, 10*wantOutput, cost.ImageOutputCost, 1e-12)
					require.Equal(t, original, *card, "request pricing must not mutate shared fallback")
				})
			}
		}
	}
}

func TestChannelImageCatalogIntervalOnlyCopiesImageMetadata(t *testing.T) {
	card := channelImageCatalog()
	max := 1000
	configured := ChannelModelPricing{Intervals: []PricingInterval{{
		MinTokens: 0, MaxTokens: &max, InputPrice: channelImageFloat(.011),
	}}}
	bs, resolver := channelImageFixture(card, configured, false)
	gid := int64(100)
	resolved := resolver.Resolve(context.Background(), PricingInput{Model: "claude-sonnet-4", GroupID: &gid})
	pricing := resolver.GetIntervalPricing(resolved, 100)
	require.InDelta(t, .011, pricing.InputPricePerToken, 1e-12)
	require.InDelta(t, .011, pricing.InputPricePerTokenPriority, 1e-12)
	require.Zero(t, pricing.OutputPricePerToken)
	require.Zero(t, pricing.CacheReadPricePerToken)
	require.Zero(t, pricing.CacheCreationPricePerToken)
	require.Zero(t, pricing.ImageCacheReadPricePerToken, "interval cache semantics stay unchanged")
	require.Zero(t, pricing.LongContextInputThreshold)
	cost := bs.computeTokenBreakdown(pricing, UsageTokens{
		InputTokens: 100, ImageInputTokens: 20, OutputTokens: 50, ImageOutputTokens: 10,
		CacheReadTokens: 30, ImageCacheReadTokens: 10, CacheCreationTokens: 40,
	}, 1, "", true)
	require.InDelta(t, .88, cost.InputCost, 1e-12)
	require.Zero(t, cost.OutputCost)
	require.Zero(t, cost.CacheCreationCost)
	require.Zero(t, cost.CacheReadCost)
	require.False(t, cost.LongContextBillingApplied)
}

func TestChannelImageCatalogGroupOverChannelAndNonImageControls(t *testing.T) {
	card := channelImageCatalog()
	original := *card
	bs, resolver := channelImageFixture(card, ChannelModelPricing{
		InputPrice: channelImageFloat(.5), ImageInputPrice: channelImageFloat(.6), ImageOutputPrice: channelImageFloat(.7),
	}, false)
	gid := int64(100)
	for _, free := range []bool{false, true} {
		groupPrice := ChannelModelPricing{Models: []string{"claude-sonnet-*"}, InputPrice: channelImageFloat(.011)}
		if free {
			groupPrice.ImageInputPrice = channelImageFloat(0)
			groupPrice.ImageOutputPrice = channelImageFloat(0)
		}
		resolved := resolver.Resolve(context.Background(), PricingInput{
			Model: "claude-sonnet-4", GroupID: &gid,
			Group: &Group{ID: gid, ModelPricing: []ChannelModelPricing{groupPrice}},
		})
		require.Equal(t, PricingSourceGroup, resolved.Source)
		cost, err := bs.CalculateCostUnified(CostInput{
			Model: "claude-sonnet-4", Resolver: resolver, Resolved: resolved, RateMultiplier: 2, ServiceTier: "priority",
			Tokens: UsageTokens{InputTokens: 100, OutputTokens: 50, CacheCreationTokens: 40, CacheReadTokens: 30},
		})
		require.NoError(t, err)
		require.InDelta(t, 1.1, cost.InputCost, 1e-12)
		require.InDelta(t, .2, cost.OutputCost, 1e-12)
		require.InDelta(t, .24, cost.CacheCreationCost, 1e-12)
		require.InDelta(t, .24, cost.CacheReadCost, 1e-12)
		require.InDelta(t, 3.56, cost.ActualCost, 1e-12)
		require.Equal(t, original, *card)
	}
}

func TestChannelImageCatalogExplicitZeroSurvivesPolicyCopies(t *testing.T) {
	card := channelImageCatalog()
	bs, _ := channelImageFixture(card, ChannelModelPricing{}, false)
	pricing, err := bs.GetModelPricingWithChannel("claude-sonnet-4", &ChannelModelPricing{
		ImageInputPrice: channelImageFloat(0), ImageOutputPrice: channelImageFloat(0),
	})
	require.NoError(t, err)
	// Model policy makes its own value copy to fill default long-context/cache
	// metadata. It must carry both explicit image zeroes to billing.
	pricing.LongContextInputThreshold = 0
	pricing.LongContextInputMultiplier = 0
	pricing.LongContextOutputMultiplier = 0
	adjusted := bs.applyModelSpecificPricingPolicy("gpt-5.4", pricing)
	require.NotSame(t, pricing, adjusted)
	cost := bs.computeTokenBreakdown(adjusted, UsageTokens{
		InputTokens: 100, ImageInputTokens: 20, OutputTokens: 50, ImageOutputTokens: 10,
	}, 1, "priority", true)
	require.Zero(t, cost.ImageInputCost)
	require.Zero(t, cost.ImageOutputCost)
}

func TestChannelImageCatalogExplicitZeroSurvivesResolverCopies(t *testing.T) {
	for _, path := range []string{"flat", "interval_hit", "interval_miss"} {
		t.Run(path, func(t *testing.T) {
			bs, _ := channelImageFixture(channelImageCatalog(), ChannelModelPricing{}, false)
			free, err := bs.GetModelPricingWithChannel("claude-sonnet-4", &ChannelModelPricing{
				ImageInputPrice: channelImageFloat(0), ImageOutputPrice: channelImageFloat(0),
			})
			require.NoError(t, err)
			before := *free
			// Simulate already configured base pricing being copied into another
			// resolver path whose image fields are nil.
			resolved := &ResolvedPricing{Mode: BillingModeToken, BasePricing: free}
			configured := &ChannelModelPricing{InputPrice: channelImageFloat(.011)}
			if path != "flat" {
				min, max := 0, 1000
				if path == "interval_miss" {
					min = 500
				}
				configured.Intervals = []PricingInterval{{
					MinTokens: min, MaxTokens: &max, InputPrice: channelImageFloat(.011),
				}}
			}
			resolver := NewModelPricingResolver(nil, bs)
			resolved.channelPricing = configured
			resolver.applyTokenOverrides(configured, resolved)
			pricing := resolver.GetIntervalPricing(resolved, 100)
			cost := bs.computeTokenBreakdown(pricing, UsageTokens{
				InputTokens: 100, ImageInputTokens: 20, OutputTokens: 50, ImageOutputTokens: 10,
			}, 1, "", false)
			require.Zero(t, cost.ImageInputCost)
			require.Zero(t, cost.ImageOutputCost)
			require.Equal(t, before, *free)
		})
	}
}

func TestChannelImageWithoutCatalogUsesConfiguredTextFallback(t *testing.T) {
	for _, path := range []string{"flat", "interval_hit", "interval_miss"} {
		t.Run(path, func(t *testing.T) {
			bs := &BillingService{fallbackPrices: map[string]*ModelPricing{}}
			resolver := NewModelPricingResolver(nil, bs)
			configured := &ChannelModelPricing{
				InputPrice: channelImageFloat(.001), OutputPrice: channelImageFloat(.002),
			}
			if path != "flat" {
				min, max := 0, 1000
				if path == "interval_miss" {
					min = 500
				}
				configured.Intervals = []PricingInterval{{
					MinTokens: min, MaxTokens: &max,
					InputPrice: channelImageFloat(.003), OutputPrice: channelImageFloat(.004),
				}}
			}
			resolved := resolver.resolveConfiguredPricing(configured, "no-catalog-image-model", PricingSourceChannel)
			// Existing interval-miss semantics use the empty base, not flat text
			// overrides, when no catalog exists.
			wantInput, wantOutput := .001, .002
			if path == "interval_hit" {
				wantInput, wantOutput = .003, .004
			} else if path == "interval_miss" {
				wantInput, wantOutput = 0, 0
			}
			cost, err := bs.CalculateCostUnified(CostInput{
				Model: "no-catalog-image-model", Resolver: resolver, Resolved: resolved, RateMultiplier: 1,
				Tokens: UsageTokens{InputTokens: 100, ImageInputTokens: 20, OutputTokens: 50, ImageOutputTokens: 10},
			})
			require.NoError(t, err)
			require.InDelta(t, 20*wantInput, cost.ImageInputCost, 1e-12)
			require.InDelta(t, 10*wantOutput, cost.ImageOutputCost, 1e-12)
		})
	}
}
