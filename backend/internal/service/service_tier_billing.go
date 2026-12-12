package service

import (
	"log/slog"
	"strings"
)

// ServiceTierBillingResolution keeps the final outbound tier separate from what
// the upstream reported. A response may lower the bill but never raise it.
type ServiceTierBillingResolution struct {
	Requested  string
	Observed   string
	Billing    string
	Downgraded bool
}

func ResolveBillingServiceTier(requested, observed string) ServiceTierBillingResolution {
	requested = normalizeBillingServiceTier(requested)
	observed = normalizeBillingServiceTier(observed)
	resolution := ServiceTierBillingResolution{Requested: requested, Observed: observed, Billing: requested}
	if observed == "" || observed == requested {
		return resolution
	}
	observedRank, known := serviceTierCostRank(observed)
	requestedRank, _ := serviceTierCostRank(requested)
	if known && observedRank < requestedRank {
		resolution.Billing = observed
		resolution.Downgraded = true
	}
	return resolution
}

func serviceTierCostRank(tier string) (int, bool) {
	switch normalizeBillingServiceTier(tier) {
	case "flex":
		return 0, true
	case "", "default", "standard", "auto", "scale":
		return 1, true
	case "priority", "fast":
		return 2, true
	case "ultrafast":
		return 3, true
	default:
		return 1, false
	}
}

func ResolveOpenAIServiceTierBilling(account *Account, requested, observed string) ServiceTierBillingResolution {
	resolution := ResolveBillingServiceTier(requested, observed)
	// Private Codex backends may echo default even on effective Fast turns.
	if resolution.Observed == "default" && account.IgnoresOpenAIDefaultServiceTierDowngrade() {
		resolution.Billing = resolution.Requested
		resolution.Downgraded = false
	}
	return resolution
}

func ApplyOpenAIServiceTierBillingResolution(account *Account, result *OpenAIForwardResult) ServiceTierBillingResolution {
	if result == nil {
		return ServiceTierBillingResolution{}
	}
	var requested string
	if result.ServiceTier != nil {
		requested = *result.ServiceTier
	}
	resolution := ResolveOpenAIServiceTierBilling(account, requested, result.UpstreamResponseServiceTier)
	if resolution.Downgraded {
		billing := resolution.Billing
		result.ServiceTier = &billing
	}
	return resolution
}

func logServiceTierBillingDowngrade(component string, account *Account, requestID string, resolution ServiceTierBillingResolution) {
	if !resolution.Downgraded {
		return
	}
	attrs := []any{
		"component", component, "request_id", strings.TrimSpace(requestID),
		"requested_tier", resolution.Requested, "response_tier", resolution.Observed, "billed_tier", resolution.Billing,
	}
	if account != nil {
		attrs = append(attrs, "platform", account.Platform, "account_id", account.ID)
	}
	slog.Info("billing.service_tier_downgraded", attrs...)
}
