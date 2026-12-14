package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/shopspring/decimal"
)

const (
	OpenAIEndpointCapabilityGlobalAIOPCV2 OpenAIEndpointCapability = "globalaiopc_v2"
	GlobalAIOPCV2EnabledExtraKey                                   = "globalaiopc_v2_enabled"
	GlobalAIOPCV2CatalogExtraKey                                   = "globalaiopc_v2_catalog"
	GlobalAIOPCV2RulePrefix                                        = "globalaiopc_v2_rule_"
)

// A request-scoped lookup, shared across candidate accounts. Only exact
// TIME_BASED Seedance matches need settings; bound tasks never need a lookup.
type GlobalAIOPCV2Multiplier func() (string, error)

var ErrGlobalAIOPCV2PricingUnavailable = errors.New("video pricing policy unavailable")

func NewGlobalAIOPCV2Multiplier(ctx context.Context, settings *SettingService) GlobalAIOPCV2Multiplier {
	return newGlobalAIOPCV2Multiplier(ctx, settings, false)
}

func NewGlobalAIOPCV2OfficialMultiplier(ctx context.Context, settings *SettingService) GlobalAIOPCV2Multiplier {
	return newGlobalAIOPCV2Multiplier(ctx, settings, true)
}

func newGlobalAIOPCV2Multiplier(ctx context.Context, settings *SettingService, official bool) GlobalAIOPCV2Multiplier {
	return sync.OnceValues(func() (string, error) {
		if settings == nil {
			return "", ErrGlobalAIOPCV2PricingUnavailable
		}
		policy, err := settings.GetSeedancePricingPolicy(ctx)
		if err != nil {
			return "", ErrGlobalAIOPCV2PricingUnavailable
		}
		if official {
			return policy.EffectiveOfficial(), nil
		}
		return policy.EffectiveSpecial(), nil
	})
}

func (a *Account) IsGlobalAIOPCV2() bool {
	if a == nil || a.OwnerUserID != nil || a.Platform != PlatformOpenAI || a.Type != AccountTypeAPIKey || strings.TrimSpace(a.GetCredential("base_url")) == "" {
		return false
	}
	enabled, _ := a.Extra[GlobalAIOPCV2EnabledExtraKey].(bool)
	return enabled
}

type GlobalAIOPCV2SKU struct {
	SKU                      string `json:"sku"`
	ModelKey                 string `json:"model_key"`
	ChildModelKey            string `json:"child_model_key,omitempty"`
	DisplayName              string `json:"display_name"`
	BillingUnit              string `json:"billing_unit"`
	UnitPrice                string `json:"unit_price"`
	InputTokenPrice          string `json:"input_token_price,omitempty"`
	OutputTokenPrice         string `json:"output_token_price,omitempty"`
	PriceRatio               string `json:"price_ratio,omitempty"`
	ExtraUnitPrice           string `json:"extra_unit_price,omitempty"`
	PriceDisplay             string `json:"price_display"`
	OfficialDiscountEligible bool   `json:"official_discount_eligible"`
	Resolution               string `json:"resolution"`
	HasReferenceVideo        *bool  `json:"has_reference_video,omitempty"`
	Configured               bool   `json:"configured"`
	Revision                 string `json:"revision"`
	FixedCostMultiplier      string `json:"fixed_cost_multiplier,omitempty"` // Admin catalog only; applied after SKU revision resolution.
	AutoMaxCredits           string `json:"auto_max_credits,omitempty"`      // Admin suggestion, not evidence for a quote.
	OfficialPublicModel      string `json:"official_public_model,omitempty"`
	OfficialStatus           string `json:"official_status,omitempty"`
	OfficialStatusReason     string `json:"official_status_reason,omitempty"`
	OfficialMaxCredits       string `json:"official_max_credits,omitempty"`
	OfficialRuleRevision     string `json:"official_rule_revision,omitempty"`
	OfficialEnabled          bool   `json:"official_enabled,omitempty"`
	OfficialCanReenable      bool   `json:"official_can_reenable,omitempty"`
}
type GlobalAIOPCV2Rule struct {
	SKU              string `json:"sku"`
	SKURevision      string `json:"sku_revision"`
	Mode             string `json:"mode"`
	CreditRate       string `json:"credit_rate"`
	MaxCredits       string `json:"max_credits"`
	CostMultiplier   string `json:"cost_multiplier,omitempty"`
	PurchaseDiscount string `json:"purchase_discount,omitempty"`
	CustomerDiscount string `json:"customer_discount,omitempty"`
	Confirmed        bool   `json:"confirmed"`
}
type GlobalAIOPCV2PriceSnapshot struct {
	AccountID        int64  `json:"account_id"`
	AccountIdentity  string `json:"account_identity"`
	SKU              string `json:"sku"`
	ModelKey         string `json:"model_key"`
	PublicModel      string `json:"public_model,omitempty"`
	OfficialSeedance bool   `json:"official_seedance,omitempty"`
	DurationSeconds  int64  `json:"duration_seconds,omitempty"`
	RuleMaxCredits   string `json:"rule_max_credits,omitempty"`
	Mode             string `json:"mode"`
	CreditRate       string `json:"credit_rate"`
	MaxCredits       string `json:"max_credits"`
	CostMultiplier   string `json:"cost_multiplier,omitempty"`
	PurchaseDiscount string `json:"purchase_discount,omitempty"`
	CustomerDiscount string `json:"customer_discount,omitempty"`
	UnitPrice        string `json:"unit_price"`
	BillingUnit      string `json:"billing_unit"`
	SKURevision      string `json:"sku_revision,omitempty"`
	Confirmed        bool   `json:"confirmed"`
}

var v2DecimalRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,8})?$`)

func v2Decimal(s string, allowZero bool) (decimal.Decimal, error) {
	if !v2DecimalRE.MatchString(s) {
		return decimal.Zero, errors.New("expected a nonnegative decimal (up to 12 integer and 8 fractional digits)")
	}
	v, err := decimal.NewFromString(s)
	if err != nil || (!allowZero && !v.IsPositive()) {
		return decimal.Zero, errors.New("expected a positive decimal")
	}
	return v, nil
}

const v2AutoMaxSeconds = 15

// UnitPrice alone doesn't establish the billing dimension. Require the entire
// display to specify credits/second and compare the two decimals exactly.
func (s GlobalAIOPCV2SKU) perSecondCredits() (decimal.Decimal, bool) {
	if !isRetailV2Seedance(s) || !s.Configured || s.OfficialDiscountEligible {
		return decimal.Zero, false
	}
	amount, unit, ok := strings.Cut(s.PriceDisplay, "积分")
	per, okSlash := strings.CutPrefix(strings.TrimSpace(unit), "/")
	if !ok || !okSlash || strings.TrimSpace(per) != "秒" {
		return decimal.Zero, false
	}
	rate, err := v2Decimal(strings.TrimSpace(amount), false)
	unitPrice, priceErr := v2Decimal(s.UnitPrice, false)
	return rate, err == nil && priceErr == nil && unitPrice.Equal(rate)
}

func (s GlobalAIOPCV2SKU) suggestedMaxCredits() string {
	if rate, ok := s.perSecondCredits(); ok {
		max := rate.Mul(decimal.NewFromInt(v2AutoMaxSeconds)).String()
		if _, err := v2Decimal(max, false); err == nil {
			return max
		}
	}
	return ""
}

func (p GlobalAIOPCV2PriceSnapshot) Charge(credits string) (string, error) {
	if !p.Confirmed {
		return "", errors.New("price not confirmed")
	}
	amt, e := v2Decimal(credits, true)
	if e != nil {
		return "", e
	}
	maxCredits, e := v2Decimal(p.MaxCredits, false)
	if e != nil || amt.GreaterThan(maxCredits) {
		return "", errors.New("invalid or exceeded credit cap")
	}
	rate, e := v2Decimal(p.CreditRate, false)
	if e != nil {
		return "", fmt.Errorf("invalid credit rate: %w", e)
	}
	if p.OfficialSeedance && (p.Mode != "cost_multiplier" || !rate.Equal(decimal.NewFromInt(1)) || p.BillingUnit != "TIME_TOKEN_BASED") {
		return "", errors.New("invalid official Seedance price snapshot")
	}
	value := amt.Mul(rate)
	switch p.Mode {
	case "cost_multiplier":
		multiplier, e := v2Decimal(p.CostMultiplier, false)
		if e != nil || p.PurchaseDiscount != "" || p.CustomerDiscount != "" {
			return "", errors.New("invalid cost multiplier rule")
		}
		value = value.Mul(multiplier).Round(8)
	case "official_discount":
		purchase, e1 := v2Decimal(p.PurchaseDiscount, false)
		customer, e2 := v2Decimal(p.CustomerDiscount, false)
		one := decimal.NewFromInt(1)
		if e1 != nil || e2 != nil || purchase.GreaterThan(one) || customer.GreaterThan(one) || p.CostMultiplier != "" {
			return "", errors.New("invalid official discount rule")
		}
		value = value.Mul(customer).DivRound(purchase, 8)
	default:
		return "", errors.New("unknown price mode")
	}
	if amt.IsPositive() && value.IsZero() {
		return "", errors.New("charge is below balance precision")
	}
	result := value.StringFixed(8)
	if !v2DecimalRE.MatchString(result) {
		return "", errors.New("charge outside balance precision")
	}
	return result, nil
}
func (p GlobalAIOPCV2PriceSnapshot) ReserveAmount() (string, error) { return p.Charge(p.MaxCredits) }

type GlobalAIOPCV2Catalog struct {
	SKUs            []GlobalAIOPCV2SKU           `json:"skus"`
	Rules           map[string]GlobalAIOPCV2Rule `json:"rules"`
	CatalogRevision string                       `json:"catalog_revision,omitempty"`
}
type globalAIOPCV2StoredCatalog struct {
	Identity string             `json:"identity"`
	SKUs     []GlobalAIOPCV2SKU `json:"skus"`
}

func v2Digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func v2AccountIdentity(a *Account) string {
	v, _ := json.Marshal([]any{a.ID, a.GetCredential("base_url"), a.GetCredential("api_key"), a.ProxyID})
	return v2Digest(v)
}
func (p GlobalAIOPCV2PriceSnapshot) MatchesAccount(a *Account) bool {
	return a.IsGlobalAIOPCV2() && a.ID == p.AccountID && p.AccountIdentity == v2AccountIdentity(a)
}
func v2RuleKey(sku string) string { return GlobalAIOPCV2RulePrefix + v2Digest([]byte(sku)) }

// Generic account forms, imports and bulk patches never own price data. Typed
// values produced by the validated catalog endpoints cannot originate in JSON maps.
func WithoutGlobalAIOPCV2PricingExtra(extra map[string]any) map[string]any {
	out := make(map[string]any, len(extra))
	for k, v := range extra {
		if k != GlobalAIOPCV2CatalogExtraKey && !strings.HasPrefix(k, GlobalAIOPCV2RulePrefix) {
			out[k] = v
		}
	}
	return out
}
func validatedV2PricingExtra(updates map[string]any) map[string]any {
	out := WithoutGlobalAIOPCV2PricingExtra(updates)
	for k, v := range updates {
		switch typed := v.(type) {
		case globalAIOPCV2StoredCatalog:
			if k == GlobalAIOPCV2CatalogExtraKey {
				out[k] = typed
			}
		case GlobalAIOPCV2Rule:
			if k == v2RuleKey(typed.SKU) {
				out[k] = typed
			}
		case GlobalAIOPCV2OfficialConfirmUpdate:
			if k == GlobalAIOPCV2OfficialExtraKey && typed.ExpectedAccount != nil && typed.ExpectedAccount.ID > 0 {
				out[k] = typed
			}
		}
	}
	return out
}
func decodeV2Extra(value any, out any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}
func ReadGlobalAIOPCV2Catalog(a *Account, multiplier GlobalAIOPCV2Multiplier) (GlobalAIOPCV2Catalog, error) {
	catalog, err := readStoredV2Catalog(a)
	if err != nil {
		return catalog, err
	}
	for i, sku := range catalog.SKUs {
		catalog.SKUs[i].AutoMaxCredits = sku.suggestedMaxCredits()
		if !isRetailV2Seedance(sku) {
			continue
		}
		m, err := multiplier.value()
		if err != nil {
			return GlobalAIOPCV2Catalog{}, err
		}
		catalog.SKUs[i].FixedCostMultiplier = m
		if r, exists := catalog.Rules[sku.SKU]; exists {
			catalog.Rules[sku.SKU] = effectiveV2SaleRule(r, m)
		}
	}
	return catalog, annotateOfficialSeedanceCatalog(a, &catalog)
}

func (f GlobalAIOPCV2Multiplier) value() (string, error) {
	if f == nil {
		return "", ErrGlobalAIOPCV2PricingUnavailable
	}
	return f()
}

func readStoredV2Catalog(a *Account) (GlobalAIOPCV2Catalog, error) {
	catalog := GlobalAIOPCV2Catalog{SKUs: []GlobalAIOPCV2SKU{}, Rules: map[string]GlobalAIOPCV2Rule{}}
	if !a.IsGlobalAIOPCV2() {
		return catalog, errors.New("GlobalAIOPC V2 is not enabled on this account")
	}
	raw := a.Extra[GlobalAIOPCV2CatalogExtraKey]
	if raw == nil {
		return catalog, nil
	}
	var stored globalAIOPCV2StoredCatalog
	if err := decodeV2Extra(raw, &stored); err != nil {
		return catalog, errors.New("invalid stored catalog")
	}
	if stored.Identity != v2AccountIdentity(a) {
		return catalog, nil
	}
	version, err := json.Marshal(stored)
	if err != nil {
		return catalog, errors.New("invalid stored catalog version")
	}
	catalog.CatalogRevision = v2Digest(version)
	catalog.SKUs = stored.SKUs
	for _, sku := range stored.SKUs {
		raw := a.Extra[v2RuleKey(sku.SKU)]
		if raw == nil {
			continue
		}
		var rule GlobalAIOPCV2Rule
		if err := decodeV2Extra(raw, &rule); err != nil {
			return catalog, errors.New("invalid stored rule")
		}
		if rule.SKU != sku.SKU {
			continue
		}
		if rule.SKURevision != sku.Revision {
			rule.Confirmed = false
		}
		catalog.Rules[sku.SKU] = rule
	}
	return catalog, nil
}

// Only current rules are projected onto the new policy. Ledger snapshots remain immutable.
func effectiveV2SaleRule(r GlobalAIOPCV2Rule, multiplier string) GlobalAIOPCV2Rule {
	r.Mode, r.CreditRate, r.CostMultiplier = "cost_multiplier", "1", multiplier
	r.PurchaseDiscount, r.CustomerDiscount = "", ""
	return r
}

func NewGlobalAIOPCV2CatalogUpdate(a *Account, skus []GlobalAIOPCV2SKU) map[string]any {
	return map[string]any{GlobalAIOPCV2CatalogExtraKey: globalAIOPCV2StoredCatalog{v2AccountIdentity(a), skus}}
}
func (r GlobalAIOPCV2Rule) snapshot(a *Account, s GlobalAIOPCV2SKU) (GlobalAIOPCV2PriceSnapshot, error) {
	p := GlobalAIOPCV2PriceSnapshot{AccountID: a.ID, AccountIdentity: v2AccountIdentity(a), SKU: s.SKU, SKURevision: s.Revision, ModelKey: s.ModelKey, BillingUnit: s.BillingUnit, UnitPrice: s.UnitPrice, Mode: r.Mode, CreditRate: r.CreditRate, MaxCredits: r.MaxCredits, CostMultiplier: r.CostMultiplier, PurchaseDiscount: r.PurchaseDiscount, CustomerDiscount: r.CustomerDiscount, Confirmed: r.Confirmed}
	if s.Revision == "" || r.SKURevision != s.Revision || r.SKU != s.SKU {
		return p, errors.New("catalog changed; reload and review SKU")
	}
	if r.Confirmed && !s.Configured {
		return p, errors.New("upstream SKU not configured or unit price invalid")
	}
	if r.Mode == "official_discount" && !s.OfficialDiscountEligible {
		return p, errors.New("no official discount on account price tree")
	}
	unchecked := p
	unchecked.Confirmed = true
	_, err := unchecked.ReserveAmount()
	return p, err
}
func NewGlobalAIOPCV2RuleUpdate(a *Account, r GlobalAIOPCV2Rule, multiplier GlobalAIOPCV2Multiplier) (map[string]any, error) {
	c, e := readStoredV2Catalog(a)
	if e != nil {
		return nil, e
	}
	for _, s := range c.SKUs {
		if s.SKU == r.SKU {
			if isRetailV2Seedance(s) {
				m, err := multiplier.value()
				if err != nil {
					return nil, err
				}
				if effectiveV2SaleRule(r, m) != r {
					return nil, errors.New("this SKU uses the fixed Seedance per-second sale policy; reload the catalog")
				}
			}
			if r.MaxCredits == "" {
				r.MaxCredits = s.suggestedMaxCredits()
			}
			if _, e := r.snapshot(a, s); e != nil {
				return nil, e
			}
			return map[string]any{v2RuleKey(s.SKU): r}, nil
		}
	}
	return nil, errors.New("unknown SKU")
}

// Resolve against every matching catalog entry, including unpriced/disabled ones.
// A sale rule must never turn an ambiguous provider request into a unique SKU.
func QuoteGlobalAIOPCV2(a *Account, body []byte, multiplier GlobalAIOPCV2Multiplier) (GlobalAIOPCV2PriceSnapshot, error) {
	var zero GlobalAIOPCV2PriceSnapshot
	catalog, err := readStoredV2Catalog(a)
	if err != nil {
		return zero, err
	}
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(body))
	if !json.Valid(body) {
		return zero, errors.New("invalid request JSON")
	}
	t, e := dec.Token()
	if e != nil || t != json.Delim('{') {
		return zero, errors.New("expected a JSON object")
	}
	fields = make(map[string]json.RawMessage)
	for dec.More() {
		k, e := dec.Token()
		if e != nil {
			return zero, e
		}
		name := k.(string)
		if _, ok := fields[name]; ok {
			return zero, errors.New("duplicate request field")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return zero, err
		}
		fields[name] = raw
	}
	var model, resolution string
	if err := json.Unmarshal(fields["model"], &model); err != nil || model == "" {
		return zero, errors.New("model required")
	}
	if raw, ok := fields["resolution"]; ok {
		if err := json.Unmarshal(raw, &resolution); err != nil || resolution == "" {
			return zero, errors.New("invalid resolution")
		}
	}
	var refs []string
	if raw, ok := fields["reference_videos"]; ok {
		if err := json.Unmarshal(raw, &refs); err != nil || refs == nil {
			return zero, errors.New("invalid reference_videos")
		}
		for _, v := range refs {
			if strings.TrimSpace(v) == "" {
				return zero, errors.New("empty video reference")
			}
		}
	}
	var match *GlobalAIOPCV2SKU
	for i := range catalog.SKUs {
		s := &catalog.SKUs[i]
		if s.ModelKey != model || (s.HasReferenceVideo != nil && *s.HasReferenceVideo != (len(refs) > 0)) {
			continue
		}
		if s.Resolution != "" && resolution == "" {
			return zero, errors.New("resolution required by account SKU; provider default not verified")
		}
		if s.Resolution != "" && !strings.EqualFold(s.Resolution, resolution) {
			continue
		}
		if match != nil {
			return zero, errors.New("request does not uniquely match a video SKU; specify its billing dimensions")
		}
		match = s
	}
	if match == nil {
		return zero, errors.New("no matching video SKU")
	}
	r, ok := catalog.Rules[match.SKU]
	if !ok || !r.Confirmed {
		return zero, errors.New("SKU price not confirmed")
	}
	if isRetailV2Seedance(*match) {
		m, err := multiplier.value()
		if err != nil {
			return zero, err
		}
		r = effectiveV2SaleRule(r, m)
	}
	p, err := r.snapshot(a, *match)
	if err != nil {
		return zero, err
	}
	if rate, auto := match.perSecondCredits(); auto {
		var duration int64
		if err := json.Unmarshal(fields["duration"], &duration); err != nil || duration < 1 || duration > v2AutoMaxSeconds {
			return zero, fmt.Errorf("duration must be a JSON integer from 1 to %d seconds", v2AutoMaxSeconds)
		}
		cost := rate.Mul(decimal.NewFromInt(duration)).String()
		// Validate precision and the confirmed rule's cap before narrowing only
		// this order's snapshot. Never fall back to the manual cap on failure.
		if _, err := p.Charge(cost); err != nil {
			return zero, err
		}
		p.MaxCredits = cost
	}
	return p, nil
}
