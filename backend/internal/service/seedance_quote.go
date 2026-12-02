package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tidwall/sjson"
)

const (
	seedanceSKUPrefix              = "ark-seedance-"
	seedanceQuoteVersion           = 1
	seedanceQuoteUnit              = "balance_units_per_completion_token"
	seedanceEndpointModelsExtraKey = "seedance_endpoint_models"
)

// ErrSeedanceUnsupportedSpec marks requests that cannot be assigned a priced Ark SKU.
var ErrSeedanceUnsupportedSpec = errors.New("unsupported Seedance specification")

// SeedanceQuote is internal billing metadata, not part of Ark's public API.
// All prices are site balance units per completion token, not per million tokens.
type SeedanceQuote struct {
	Version                 int     `json:"version"`
	SKU                     string  `json:"sku"`
	Family                  string  `json:"family"`
	Resolution              string  `json:"resolution"`
	HasReferenceVideo       bool    `json:"has_reference_video"`
	Unit                    string  `json:"unit"`
	PricingSource           string  `json:"pricing_source"`
	RequestedModel          string  `json:"requested_model"`
	UpstreamModel           string  `json:"upstream_model"`
	UserID                  int64   `json:"user_id"`
	APIKeyID                int64   `json:"api_key_id"`
	GroupID                 int64   `json:"group_id"`
	AccountID               int64   `json:"account_id"`
	BaseOutputPricePerToken float64 `json:"base_output_price_per_token"`
	RateMultiplier          float64 `json:"rate_multiplier"`
	OutputPricePerToken     float64 `json:"output_price_per_token"`
}

func (q *SeedanceQuote) validate() error {
	if q == nil || q.Version != seedanceQuoteVersion || q.Unit != seedanceQuoteUnit {
		return fmt.Errorf("missing or incompatible Seedance quote")
	}
	sku, err := seedanceSKU(q.Family, q.Resolution, q.HasReferenceVideo)
	if err != nil || sku != q.SKU {
		return fmt.Errorf("invalid Seedance quote specification")
	}
	if q.PricingSource != PricingSourceGroup && q.PricingSource != PricingSourceChannel {
		return fmt.Errorf("invalid Seedance quote pricing source")
	}
	family := seedanceModelFamily(q.UpstreamModel)
	if q.UserID <= 0 || q.APIKeyID <= 0 || q.GroupID <= 0 || q.AccountID <= 0 ||
		q.RequestedModel == "" || q.RequestedModel != strings.TrimSpace(q.RequestedModel) || isSeedancePricingKey(q.RequestedModel) ||
		(family != q.Family && !isSeedanceEndpointModel(q.UpstreamModel)) {
		return fmt.Errorf("invalid Seedance quote binding")
	}
	if !validSeedanceAmount(q.BaseOutputPricePerToken) || !validSeedanceAmount(q.RateMultiplier) ||
		!validSeedanceAmount(q.OutputPricePerToken) || q.OutputPricePerToken != q.BaseOutputPricePerToken*q.RateMultiplier {
		return fmt.Errorf("invalid Seedance quote pricing")
	}
	return nil
}

func validSeedanceAmount(amount float64) bool {
	return amount >= 0 && !math.IsInf(amount, 0)
}

func isSeedancePricingKey(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), seedanceSKUPrefix)
}

// Only documented Ark model IDs are recognized. Neither a display alias nor an
// unknown revision may silently inherit a family, even if its name looks similar.
func seedanceModelFamily(model string) string {
	switch model {
	case "doubao-seedance-2-0-260128":
		return "2.0-standard"
	case "doubao-seedance-2-0-fast-260128":
		return "2.0-fast"
	case "doubao-seedance-2-0-mini-260615":
		return "2.0-mini"
	case "doubao-seedance-2-5-260628":
		return "2.5-standard"
	default:
		return ""
	}
}

func isSeedanceEndpointModel(model string) bool {
	return strings.HasPrefix(model, "ep-") && len(model) > len("ep-") && isSafeUpstreamPathSegment(model)
}

// seedanceFamilyForAccount never infers a family from the client alias or from
// an ep-* prefix. Bindings are exact and scoped to the selected Ark account.
func seedanceFamilyForAccount(account *Account, upstreamModel string) (string, error) {
	if family := seedanceModelFamily(upstreamModel); family != "" {
		return family, nil
	}
	if isSeedanceEndpointModel(upstreamModel) {
		var model string
		switch bindings := account.Extra[seedanceEndpointModelsExtraKey].(type) {
		case map[string]any:
			model, _ = bindings[upstreamModel].(string)
		case map[string]string:
			model = bindings[upstreamModel]
		}
		if family := seedanceModelFamily(model); family != "" {
			return family, nil
		}
	}
	return "", ErrSeedanceUnsupportedSpec
}

func seedanceSKU(family, resolution string, hasReferenceVideo bool) (string, error) {
	switch family {
	case "2.0-standard", "2.5-standard", "2.0-fast", "2.0-mini":
	default:
		return "", ErrSeedanceUnsupportedSpec
	}
	switch resolution {
	case "480p", "720p":
	case "1080p", "4k":
		if family == "2.0-fast" || family == "2.0-mini" {
			return "", ErrSeedanceUnsupportedSpec
		}
	default:
		return "", ErrSeedanceUnsupportedSpec
	}
	ref := "no-refvideo"
	if hasReferenceVideo {
		ref = "refvideo"
	}
	return seedanceSKUPrefix + family + "-" + resolution + "-" + ref, nil
}

// SeedanceCreate holds the already-resolved body and its quote together so
// forwarding cannot parse or map a different model after prices are chosen.
type SeedanceCreate struct {
	body  []byte
	quote SeedanceQuote
}

// PrepareSeedanceCreate selects a SKU from the exact wire model and freezes the
// price and effective token multiplier at the original POST's pricing time.
func (s *OpenAIGatewayService) PrepareSeedanceCreate(ctx context.Context, account *Account, key *APIKey, body []byte, info SeedanceRequestInfo, mapping ChannelMappingResult, pricingAt time.Time) (*SeedanceCreate, error) {
	if account == nil || key == nil || key.User == nil || key.GroupID == nil || key.Group == nil || key.Group.ID != *key.GroupID || key.User.ID != key.UserID {
		return nil, fmt.Errorf("invalid Seedance create binding")
	}
	if isSeedancePricingKey(info.Model) || (mapping.Mapped && isSeedancePricingKey(mapping.MappedModel)) {
		return nil, ErrSeedanceUnsupportedSpec
	}
	model := info.Model
	if mapping.Mapped {
		model = mapping.MappedModel
	}
	upstreamModel := account.GetMappedModel(model)
	family, err := seedanceFamilyForAccount(account, upstreamModel)
	if err != nil {
		return nil, err
	}
	sku, err := seedanceSKU(family, info.Resolution, info.HasReferenceVideo)
	if err != nil {
		return nil, err
	}
	resolver := s.resolver
	if resolver == nil {
		resolver = &ModelPricingResolver{channelService: s.channelService}
	}
	base, source, err := resolver.resolveSeedancePricing(ctx, key.Group, sku)
	if err != nil {
		return nil, err
	}
	multiplier, _, _ := s.openAIUsageMultipliers(s.billingService.captureBillingPricingTime(ctx, pricingAt), key, key.User)
	quote := SeedanceQuote{
		Version: seedanceQuoteVersion, SKU: sku, Family: family, Resolution: info.Resolution,
		HasReferenceVideo: info.HasReferenceVideo, Unit: seedanceQuoteUnit, PricingSource: source,
		RequestedModel: info.Model, UpstreamModel: upstreamModel, UserID: key.UserID,
		APIKeyID: key.ID, GroupID: *key.GroupID, AccountID: account.ID,
		BaseOutputPricePerToken: base, RateMultiplier: multiplier, OutputPricePerToken: base * multiplier,
	}
	if err := quote.validate(); err != nil {
		return nil, err
	}
	body, err = sjson.SetBytes(body, "model", upstreamModel)
	if err != nil {
		return nil, err
	}
	// Send the canonical resolution, including the documented 720p default,
	// instead of relying on an endpoint's evolving implicit configuration.
	body, err = sjson.SetBytes(body, "resolution", info.Resolution)
	if err != nil {
		return nil, err
	}
	return &SeedanceCreate{body: body, quote: quote}, nil
}

func (r *SeedanceCreate) Quote() SeedanceQuote { return r.quote }
