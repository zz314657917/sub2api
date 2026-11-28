package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFeature20261108TerraSettlementMatrix(t *testing.T) {
	for _, credential := range []string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeAPIKey} {
		for _, resolver := range []bool{false, true} {
			for _, accountGate := range []bool{false, true} {
				for _, groupGate := range []bool{false, true} {
					for _, n := range []int{271999, 272000, 272001} {
						for _, tier := range []string{"", "priority"} {
							t.Run(fmt.Sprintf("%s/%t/%t/%t/%d/%s", credential, resolver, accountGate, groupGate, n, tier), func(t *testing.T) {
								f := newGPT61SubscriptionFixture(resolver)
								f.input.Result.Model = "gpt-6.1-terra"
								f.input.Account.Type = credential
								f.input.Account.Extra["openai_long_context_billing_enabled"] = accountGate
								f.input.APIKey.Group.LongContextPricingEnabled = groupGate
								f.input.Result.Usage = OpenAIUsage{InputTokens: n, OutputTokens: 1000, CacheCreationInputTokens: 2000, CacheReadInputTokens: 1000}
								f.input.Result.ServiceTier = &tier
								require.NoError(t, f.svc.RecordUsage(context.Background(), f.input))
								long := credential == AccountTypeAPIKey && n > 272000 && accountGate && (!resolver || groupGate)
								im, om, tm := 1.0, 1.0, 1.0
								if long {
									im, om = 2, 1.5
								}
								if tier == "priority" {
									tm = 2
								}
								want := (float64(n-3000)*1e-6+2000*1.25e-6+1000*.05e-6)*im*tm + .005*om*tm
								require.InDelta(t, want, f.usage.lastLog.TotalCost, 1e-10)
								require.InDelta(t, want*1.3, f.usage.lastLog.ActualCost, 1e-10)
								require.Equal(t, long, f.usage.lastLog.LongContextBillingApplied)
							})
						}
					}
				}
			}
		}
	}
}
