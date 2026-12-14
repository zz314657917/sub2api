package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	GlobalAIOPCV2OfficialExtraKey    = GlobalAIOPCV2RulePrefix + "official_seedance"
	globalAIOPCV2OfficialBillingUnit = "TIME_TOKEN_BASED"
)

var (
	ErrGlobalAIOPCV2OfficialNotBound           = errors.New("official Seedance not enabled for this route")
	ErrGlobalAIOPCV2OfficialNoMatchingSKU      = errors.New("no unique official Seedance SKU for this specification")
	ErrGlobalAIOPCV2OfficialPricingUnconfirmed = errors.New("official Seedance pricing not configured for this specification")
	ErrGlobalAIOPCV2OfficialPreviewStale       = errors.New("账号、价格目录、开售规则或倍率已变化，请重新预览")
	ErrGlobalAIOPCV2OfficialRuleExists         = errors.New("已有计费规则，未覆盖原规则")
)

// These are the exact models documented by the provider, not names inferred
// from a discount label. Children are used only to establish reference-video
// dimensions for the matching parent; they are never submitted as task models.
type officialSeedanceModel struct {
	public, upstream, childPrefix string
	standard                      bool
}

var officialSeedanceModels = [...]officialSeedanceModel{
	{"doubao-seedance-2-5-260628", "sd_2.5_discount_v1", "sd_2.5_discount", true},
	{"doubao-seedance-2-0-260128", "sd_2.0_discount", "sd2_disc", true},
	{"doubao-seedance-2-0-fast-260128", "sd_2.0_fast_discount", "sd2_f_disc", false},
	{"doubao-seedance-2-0-mini-260615", "sd_2.0_mini_discount", "sd2_m_disc", false},
}

func officialModelByPublic(model string) (officialSeedanceModel, bool) {
	for _, m := range officialSeedanceModels {
		if m.public == model {
			return m, true
		}
	}
	return officialSeedanceModel{}, false
}

func officialModelByUpstream(model string) (officialSeedanceModel, bool) {
	for _, m := range officialSeedanceModels {
		if m.upstream == model {
			return m, true
		}
	}
	return officialSeedanceModel{}, false
}

func GlobalAIOPCV2OfficialSeedanceUpstreamModel(publicModel string) (string, bool) {
	model, ok := officialModelByPublic(publicModel)
	return model.upstream, ok
}

func IsGlobalAIOPCV2OfficialSeedanceModel(model string) bool {
	_, ok := officialModelByPublic(model)
	return ok
}

func (m officialSeedanceModel) durations() (defaultSeconds, maxSeconds int64) {
	if m.public == "doubao-seedance-2-5-260628" {
		return 4, 30
	}
	return 5, 15
}

func (m officialSeedanceModel) allowsResolution(r string) bool {
	return r == "480p" || r == "720p" || (m.standard && (r == "1080p" || r == "4k"))
}

func (m officialSeedanceModel) childRef(child string) *bool {
	var ref bool
	switch child {
	case m.childPrefix + "_nvid":
	case m.childPrefix + "_vid":
		ref = true
	default:
		return nil
	}
	return &ref
}

// Resolve against every row of the exact parent, including unconfigured rows.
// An unresolved dimension may overlap, but may never qualify on its own.
// Never treat a missing resolution or missing reference-video flag as a wildcard sale.
func (m officialSeedanceModel) matchSKU(skus []GlobalAIOPCV2SKU, resolution string, ref bool) (GlobalAIOPCV2SKU, bool) {
	if !m.allowsResolution(resolution) {
		return GlobalAIOPCV2SKU{}, false
	}
	var match GlobalAIOPCV2SKU
	found := false
	for _, s := range skus {
		childRef := m.childRef(s.ChildModelKey)
		if s.ModelKey != m.upstream || childRef == nil || *childRef != ref || (s.Resolution != "" && !strings.EqualFold(s.Resolution, resolution)) || (s.HasReferenceVideo != nil && *s.HasReferenceVideo != ref) {
			continue
		}
		if found || s.SKU == "" || s.Revision == "" || s.Resolution == "" || s.HasReferenceVideo == nil || s.BillingUnit != globalAIOPCV2OfficialBillingUnit {
			return GlobalAIOPCV2SKU{}, false
		}
		match, found = s, true
	}
	return match, found
}

type officialSeedanceRule struct {
	PublicModel string            `json:"public_model"`
	Identity    string            `json:"identity"`
	Enabled     bool              `json:"enabled"`
	Rule        GlobalAIOPCV2Rule `json:"rule"`
}

type officialSeedanceRules struct {
	Rules map[string]officialSeedanceRule `json:"rules"`
}

// These guards are consumed by an atomic repository update and never stored.
type GlobalAIOPCV2OfficialConfirmUpdate struct {
	ExpectedAccount     *Account              `json:"-"`
	ExpectedCredentials json.RawMessage       `json:"-"`
	ExpectedCatalog     json.RawMessage       `json:"-"`
	ExpectedRules       json.RawMessage       `json:"-"`
	Rules               officialSeedanceRules `json:"-"`
}

func (u GlobalAIOPCV2OfficialConfirmUpdate) MarshalJSON() ([]byte, error) {
	return json.Marshal(u.Rules)
}

func readOfficialSeedanceRules(a *Account) (officialSeedanceRules, error) {
	var rules officialSeedanceRules
	if a == nil || a.Extra[GlobalAIOPCV2OfficialExtraKey] == nil {
		return rules, nil
	}
	if err := decodeV2Extra(a.Extra[GlobalAIOPCV2OfficialExtraKey], &rules); err != nil {
		return rules, errors.New("invalid official Seedance rules")
	}
	if rules.Rules == nil {
		rules.Rules = map[string]officialSeedanceRule{}
	}
	return rules, nil
}

// Keep the binding selected across account identity, price tree and enabled
// state changes. The quote then fails closed instead of routing to native Ark.
func HasGlobalAIOPCV2OfficialSeedanceRule(a *Account, model string) bool {
	if !IsGlobalAIOPCV2OfficialSeedanceModel(model) {
		return false
	}
	rules, err := readOfficialSeedanceRules(a)
	if err != nil {
		return true
	} // malformed managed state must not fall back
	for _, r := range rules.Rules {
		if r.PublicModel == model {
			return true
		}
	}
	return false
}

// HasGlobalAIOPCV2OfficialSeedanceModelMapping reports the explicit public alias
// to verified upstream model mapping. This is the scheduler eligibility name;
// the upstream model is still the model written into the translated request.
func HasGlobalAIOPCV2OfficialSeedanceModelMapping(a *Account, publicModel string) bool {
	if a == nil || !a.IsGlobalAIOPCV2() || !IsGlobalAIOPCV2OfficialSeedanceModel(publicModel) {
		return false
	}
	upstream, ok := GlobalAIOPCV2OfficialSeedanceUpstreamModel(publicModel)
	if !ok {
		return false
	}
	if !a.IsModelSupported(publicModel) {
		return false
	}
	publicMapped, publicHit := a.ResolveMappedModel(publicModel)
	if !publicHit {
		return len(a.GetModelMapping()) == 0
	}
	return publicMapped == publicModel || publicMapped == upstream
}

func IsGlobalAIOPCV2OfficialSeedanceBound(a *Account, model string) bool {
	if !HasGlobalAIOPCV2OfficialSeedanceRule(a, model) {
		return false
	}
	rules, err := readOfficialSeedanceRules(a)
	if err != nil {
		return true
	}
	for _, r := range rules.Rules {
		if r.PublicModel == model && r.Rule.Confirmed && r.Enabled {
			return true
		}
	}
	return false
}

func QuoteGlobalAIOPCV2OfficialSeedance(a *Account, info SeedanceRequestInfo, multiplier GlobalAIOPCV2Multiplier) (GlobalAIOPCV2PriceSnapshot, error) {
	p, _, err := quoteGlobalAIOPCV2OfficialSeedance(a, info, multiplier)
	return p, err
}

func quoteGlobalAIOPCV2OfficialSeedance(a *Account, info SeedanceRequestInfo, multiplier GlobalAIOPCV2Multiplier) (GlobalAIOPCV2PriceSnapshot, GlobalAIOPCV2SKU, error) {
	var empty GlobalAIOPCV2PriceSnapshot
	model, ok := officialModelByPublic(info.Model)
	if !ok || !IsGlobalAIOPCV2OfficialSeedanceBound(a, info.Model) || !HasGlobalAIOPCV2OfficialSeedanceModelMapping(a, info.Model) {
		return empty, GlobalAIOPCV2SKU{}, ErrGlobalAIOPCV2OfficialNotBound
	}
	catalog, err := readStoredV2Catalog(a)
	if err != nil || catalog.CatalogRevision == "" {
		return empty, GlobalAIOPCV2SKU{}, ErrGlobalAIOPCV2OfficialPricingUnconfirmed
	}
	sku, ok := model.matchSKU(catalog.SKUs, info.Resolution, info.HasReferenceVideo)
	if !ok {
		return empty, sku, ErrGlobalAIOPCV2OfficialNoMatchingSKU
	}
	rules, err := readOfficialSeedanceRules(a)
	r, exists := rules.Rules[sku.SKU]
	if err != nil || !exists || !r.Rule.Confirmed || !r.Enabled || r.Rule.SKURevision != sku.Revision || r.PublicModel != info.Model || r.Identity != v2AccountIdentity(a) || !sku.Configured {
		return empty, sku, ErrGlobalAIOPCV2OfficialPricingUnconfirmed
	}
	m, err := multiplier.value()
	if err != nil {
		return empty, sku, err
	}
	p, err := officialSeedanceSnapshot(a, sku, r, m, info.DurationSeconds)
	if errors.Is(err, ErrGlobalAIOPCV2OfficialNoMatchingSKU) {
		return empty, sku, err
	}
	if err != nil {
		return empty, sku, ErrGlobalAIOPCV2OfficialPricingUnconfirmed
	}
	return p, sku, nil
}

func officialSeedanceSnapshot(a *Account, sku GlobalAIOPCV2SKU, r officialSeedanceRule, multiplier string, seconds int64) (GlobalAIOPCV2PriceSnapshot, error) {
	model, ok := officialModelByPublic(r.PublicModel)
	_, maxSeconds := model.durations()
	if !ok || seconds < 4 || seconds > maxSeconds {
		return GlobalAIOPCV2PriceSnapshot{}, ErrGlobalAIOPCV2OfficialNoMatchingSKU
	}
	rate, err := v2Decimal(sku.UnitPrice, false)
	if err != nil {
		return GlobalAIOPCV2PriceSnapshot{}, err
	}
	// TIME_TOKEN_BASED unitPrice is a hold per second, not a settlement rate.
	credits := rate.Mul(decimal.NewFromInt(seconds))
	if r.Rule.MaxCredits != "" {
		limit, err := v2Decimal(r.Rule.MaxCredits, false)
		if err != nil {
			return GlobalAIOPCV2PriceSnapshot{}, err
		}
		if credits.GreaterThan(limit) {
			return GlobalAIOPCV2PriceSnapshot{}, ErrGlobalAIOPCV2OfficialNoMatchingSKU
		}
	}
	fixed := effectiveV2SaleRule(r.Rule, multiplier)
	fixed.MaxCredits = credits.String()
	p, err := fixed.snapshot(a, sku)
	p.DurationSeconds, p.RuleMaxCredits = seconds, r.Rule.MaxCredits
	if err != nil {
		return p, err
	}
	p.OfficialSeedance, p.PublicModel = true, r.PublicModel
	_, err = p.ReserveAmount()
	return p, err
}

type GlobalAIOPCV2OfficialSelection struct {
	SKU         string `json:"sku"`
	SKURevision string `json:"sku_revision"`
	MaxCredits  string `json:"max_credits"`
}

type GlobalAIOPCV2OfficialDisableSelection struct {
	SKU         string `json:"sku"`
	SKURevision string `json:"sku_revision"`
}

type GlobalAIOPCV2OfficialBatchRequest struct {
	CatalogRevision string                                  `json:"catalog_revision"`
	PreviewVersion  string                                  `json:"preview_version,omitempty"`
	Items           []GlobalAIOPCV2OfficialSelection        `json:"items"`
	DisableSKUs     []GlobalAIOPCV2OfficialDisableSelection `json:"disable_skus,omitempty"`
}

type GlobalAIOPCV2OfficialPreviewItem struct {
	GlobalAIOPCV2OfficialSelection
	PublicModel             string `json:"public_model"`
	Resolution              string `json:"resolution"`
	HasReferenceVideo       bool   `json:"has_reference_video"`
	AccountPriceDisplay     string `json:"account_price_display"`
	AccountInputTokenPrice  string `json:"account_input_token_price,omitempty"`
	AccountOutputTokenPrice string `json:"account_output_token_price,omitempty"`
	EstimatedUnitPrice      string `json:"estimated_unit_price,omitempty"`
	EstimatedBillingUnit    string `json:"estimated_billing_unit,omitempty"`
	ReserveCreditsPerSecond string `json:"reserve_credits_per_second"`
	MaxDurationSeconds      int64  `json:"max_duration_seconds"`
	EstimatedMaxCharge      string `json:"estimated_max_charge"`
	CostMultiplier          string `json:"cost_multiplier"`
}

type GlobalAIOPCV2OfficialPreview struct {
	CatalogRevision string                                  `json:"catalog_revision"`
	PreviewVersion  string                                  `json:"preview_version"`
	Items           []GlobalAIOPCV2OfficialPreviewItem      `json:"items"`
	DisabledSKUs    []GlobalAIOPCV2OfficialDisableSelection `json:"disabled_skus,omitempty"`
}

func officialSKUBlocked(cat GlobalAIOPCV2Catalog, sku GlobalAIOPCV2SKU, model officialSeedanceModel) string {
	if sku.BillingUnit != globalAIOPCV2OfficialBillingUnit {
		return "上游计费单位不是 TIME_TOKEN_BASED"
	}
	if !sku.Configured {
		return "账号未开通此规格或缺少有效价格"
	}
	if _, err := v2Decimal(sku.UnitPrice, false); err != nil {
		return "缺少有效的每秒预扣积分，请重新同步目录"
	}
	if sku.HasReferenceVideo == nil || sku.Resolution == "" {
		return "未识别分辨率或参考视频维度"
	}
	resolved, ok := model.matchSKU(cat.SKUs, strings.ToLower(sku.Resolution), *sku.HasReferenceVideo)
	if !ok || resolved.SKU != sku.SKU {
		return "官方规格无法唯一匹配"
	}
	if ratio, err := officialOptionalDecimal(sku.PriceRatio); err != nil || (!ratio.IsZero() && !ratio.Equal(decimal.NewFromInt(1))) {
		return "费率含额外比例，无法可靠估价"
	}
	if extra, err := officialOptionalDecimal(sku.ExtraUnitPrice); err != nil || !extra.IsZero() {
		return "存在未经验证的附加费用，无法可靠估价"
	}
	for _, candidate := range cat.SKUs {
		if candidate.ModelKey == sku.ModelKey && candidate.Resolution == sku.Resolution && candidate.HasReferenceVideo != nil && *candidate.HasReferenceVideo == *sku.HasReferenceVideo && candidate.BillingUnit == globalAIOPCV2OfficialBillingUnit {
			if candidate.PriceRatio != sku.PriceRatio || candidate.ExtraUnitPrice != sku.ExtraUnitPrice || candidate.InputTokenPrice != sku.InputTokenPrice || candidate.OutputTokenPrice != sku.OutputTokenPrice {
				return "令牌费率含附加费用或不一致，无法可靠估价"
			}
		}
	}
	return ""
}

func officialOptionalDecimal(raw string) (decimal.Decimal, error) {
	if strings.TrimSpace(raw) == "" {
		return decimal.Zero, nil
	}
	return v2Decimal(raw, true)
}

func annotateOfficialSeedanceCatalog(a *Account, cat *GlobalAIOPCV2Catalog) error {
	rules, err := readOfficialSeedanceRules(a)
	if err != nil {
		return err
	}
	for i, sku := range cat.SKUs {
		model, ok := officialModelByUpstream(sku.ModelKey)
		if !ok {
			continue
		}
		item := &cat.SKUs[i]
		item.OfficialPublicModel, item.OfficialStatus = model.public, "available"
		if old, exists := rules.Rules[sku.SKU]; exists && old.Rule.Confirmed {
			item.OfficialRuleRevision = old.Rule.SKURevision
			item.OfficialEnabled = old.Enabled
		}
		if why := officialSKUBlocked(*cat, sku, model); why != "" {
			item.OfficialStatus, item.OfficialStatusReason = "blocked", why
		} else if cat.Rules[sku.SKU].Confirmed {
			item.OfficialStatus, item.OfficialStatusReason = "blocked", "已有手工计费规则，请先核对并停用原规则"
		} else if !HasGlobalAIOPCV2OfficialSeedanceModelMapping(a, model.public) {
			item.OfficialStatus, item.OfficialStatusReason = "blocked", "请先在账号模型白名单中允许此公开模型 ID，并检查模型映射"
		} else if old, exists := rules.Rules[sku.SKU]; exists && old.Rule.Confirmed {
			current := old.Identity == v2AccountIdentity(a) && old.Rule.SKURevision == sku.Revision && old.PublicModel == model.public
			switch {
			case current && old.Enabled:
				item.OfficialMaxCredits = old.Rule.MaxCredits
				item.OfficialStatus, item.OfficialStatusReason = "confirmed", "已确认开售"
			case old.Enabled:
				item.OfficialStatus, item.OfficialStatusReason = "blocked", "旧规格仍在开售，请先停售再确认当前修订"
			case current:
				item.OfficialCanReenable = true
				item.OfficialMaxCredits = old.Rule.MaxCredits
				item.OfficialStatusReason = "已停售，可重新确认"
			default:
				item.OfficialStatusReason = "旧修订已停售，请按当前修订重新确认自动预留"
			}
		}
	}
	return nil
}

func PreviewGlobalAIOPCV2Official(a *Account, req GlobalAIOPCV2OfficialBatchRequest, multiplier GlobalAIOPCV2Multiplier) (GlobalAIOPCV2OfficialPreview, error) {
	p, _, err := buildGlobalAIOPCV2OfficialPreview(a, req, multiplier)
	return p, err
}

func NewGlobalAIOPCV2OfficialConfirmUpdate(a *Account, req GlobalAIOPCV2OfficialBatchRequest, multiplier GlobalAIOPCV2Multiplier) (map[string]any, error) {
	p, update, err := buildGlobalAIOPCV2OfficialPreview(a, req, multiplier)
	if err != nil {
		return nil, err
	}
	if req.PreviewVersion != p.PreviewVersion {
		return nil, ErrGlobalAIOPCV2OfficialPreviewStale
	}
	return map[string]any{GlobalAIOPCV2OfficialExtraKey: update}, nil
}

func buildGlobalAIOPCV2OfficialPreview(a *Account, req GlobalAIOPCV2OfficialBatchRequest, multiplier GlobalAIOPCV2Multiplier) (GlobalAIOPCV2OfficialPreview, GlobalAIOPCV2OfficialConfirmUpdate, error) {
	var p GlobalAIOPCV2OfficialPreview
	var update GlobalAIOPCV2OfficialConfirmUpdate
	cat, err := readStoredV2Catalog(a)
	if err != nil {
		return p, update, err
	}
	if req.CatalogRevision == "" || req.CatalogRevision != cat.CatalogRevision {
		return p, update, ErrGlobalAIOPCV2OfficialPreviewStale
	}
	if len(req.Items)+len(req.DisableSKUs) > 24 || (len(req.Items) == 0 && len(req.DisableSKUs) == 0) {
		return p, update, errors.New("请选择 1 至 24 个启用或停售操作")
	}
	m, err := multiplier.value()
	if err != nil {
		return p, update, err
	}
	rules, err := readOfficialSeedanceRules(a)
	if err != nil {
		return p, update, err
	}
	previousRules, _ := json.Marshal(rules)
	identity := v2AccountIdentity(a)
	if rules.Rules == nil {
		rules.Rules = map[string]officialSeedanceRule{}
	}
	bySKU := make(map[string]GlobalAIOPCV2SKU, len(cat.SKUs))
	for _, sku := range cat.SKUs {
		bySKU[sku.SKU] = sku
	}
	seen := map[string]bool{}
	p.CatalogRevision = cat.CatalogRevision
	for _, disabled := range req.DisableSKUs {
		if disabled.SKU == "" || disabled.SKURevision == "" || seen[disabled.SKU] {
			return p, update, errors.New("同一规格只能提交一次")
		}
		seen[disabled.SKU] = true
		old, exists := rules.Rules[disabled.SKU]
		if !exists || !old.Rule.Confirmed || !old.Enabled || old.Rule.SKURevision != disabled.SKURevision {
			return p, update, ErrGlobalAIOPCV2OfficialPreviewStale
		}
		old.Enabled = false
		rules.Rules[disabled.SKU] = old
		p.DisabledSKUs = append(p.DisabledSKUs, disabled)
	}
	sort.Slice(p.DisabledSKUs, func(i, j int) bool { return p.DisabledSKUs[i].SKU < p.DisabledSKUs[j].SKU })
	for _, item := range req.Items {
		if item.SKU == "" || seen[item.SKU] {
			return p, update, errors.New("同一规格只能提交一次")
		}
		seen[item.SKU] = true
		sku, exists := bySKU[item.SKU]
		if !exists || sku.Revision != item.SKURevision {
			return p, update, ErrGlobalAIOPCV2OfficialPreviewStale
		}
		model, ok := officialModelByUpstream(sku.ModelKey)
		if !ok {
			return p, update, ErrGlobalAIOPCV2OfficialNoMatchingSKU
		}
		if !HasGlobalAIOPCV2OfficialSeedanceModelMapping(a, model.public) {
			return p, update, errors.New("请先在账号模型白名单中允许此公开模型 ID，并检查模型映射")
		}
		if why := officialSKUBlocked(cat, sku, model); why != "" {
			return p, update, fmt.Errorf("%s: %s", sku.SKU, why)
		}
		if manual, exists := cat.Rules[sku.SKU]; exists && manual.Confirmed {
			return p, update, ErrGlobalAIOPCV2OfficialRuleExists
		}
		if old, exists := rules.Rules[sku.SKU]; exists && old.Rule.Confirmed {
			if old.Enabled {
				return p, update, ErrGlobalAIOPCV2OfficialRuleExists
			}
			if old.Rule.SKURevision == sku.Revision && old.Identity == identity && old.PublicModel == model.public {
				if item.MaxCredits != "" && item.MaxCredits != old.Rule.MaxCredits {
					return p, update, ErrGlobalAIOPCV2OfficialPreviewStale
				}
				item.MaxCredits = old.Rule.MaxCredits
			}
			// A stale or identity-bound rule may be replaced only after it has been
			// explicitly stopped; the new preview supplies the current revision/cap.
		}
		rule := officialSeedanceRule{PublicModel: model.public, Identity: identity, Enabled: true, Rule: GlobalAIOPCV2Rule{SKU: sku.SKU, SKURevision: sku.Revision, MaxCredits: item.MaxCredits, Confirmed: true}}
		_, maxSeconds := model.durations()
		rate, err := v2Decimal(sku.UnitPrice, false)
		if err != nil {
			return p, update, fmt.Errorf("%s: 缺少有效的每秒预扣积分，请重新同步目录", sku.SKU)
		}
		if item.MaxCredits != "" {
			limit, err := v2Decimal(item.MaxCredits, false)
			if err != nil || limit.LessThan(rate.Mul(decimal.NewFromInt(4))) {
				return p, update, fmt.Errorf("%s: 可选上限须至少覆盖 4 秒预扣积分", sku.SKU)
			}
			seconds, _ := limit.QuoRem(rate, 0)
			if seconds.LessThan(decimal.NewFromInt(maxSeconds)) {
				maxSeconds = seconds.IntPart()
			}
		}
		snapshot, err := officialSeedanceSnapshot(a, sku, rule, m, maxSeconds)
		if err != nil {
			return p, update, fmt.Errorf("%s: 自动预留金额无效或超出余额精度", sku.SKU)
		}
		max, _ := snapshot.ReserveAmount()
		row := GlobalAIOPCV2OfficialPreviewItem{GlobalAIOPCV2OfficialSelection: item, PublicModel: model.public, Resolution: strings.ToLower(sku.Resolution), HasReferenceVideo: *sku.HasReferenceVideo, AccountPriceDisplay: sku.PriceDisplay, AccountInputTokenPrice: sku.InputTokenPrice, AccountOutputTokenPrice: sku.OutputTokenPrice, EstimatedMaxCharge: max, CostMultiplier: m}
		row.ReserveCreditsPerSecond, row.MaxDurationSeconds = rate.String(), maxSeconds
		row.EstimatedUnitPrice, row.EstimatedBillingUnit = officialSeedanceUnitEstimate(sku, m)
		p.Items = append(p.Items, row)
		rules.Rules[sku.SKU] = rule
	}
	sort.Slice(p.Items, func(i, j int) bool { return p.Items[i].SKU < p.Items[j].SKU })
	version, _ := json.Marshal([]any{p.CatalogRevision, identity, m, json.RawMessage(previousRules), p.Items, p.DisabledSKUs})
	p.PreviewVersion = v2Digest(version)
	catalogRaw, _ := json.Marshal(a.Extra[GlobalAIOPCV2CatalogExtraKey])
	rulesRaw, _ := json.Marshal(a.Extra[GlobalAIOPCV2OfficialExtraKey])
	credentialsRaw, _ := json.Marshal(a.Credentials)
	update.ExpectedAccount = a
	update.ExpectedCredentials = credentialsRaw
	update.ExpectedCatalog = catalogRaw
	update.ExpectedRules = rulesRaw
	update.Rules = rules
	return p, update, nil
}

// Token price is an estimate only. The provider documents per-million input
// and output rates; only equal positive rates make a combined-token unit price
// meaningful. UnitPrice is precharge and is never used as settlement evidence.
func officialSeedanceUnitEstimate(sku GlobalAIOPCV2SKU, multiplier string) (price, unit string) {
	input, ein := v2Decimal(sku.InputTokenPrice, false)
	output, eout := v2Decimal(sku.OutputTokenPrice, false)
	m, em := v2Decimal(multiplier, false)
	if sku.BillingUnit != globalAIOPCV2OfficialBillingUnit || ein != nil || eout != nil || !input.Equal(output) || em != nil {
		return "", ""
	}
	value := input.Mul(m).Round(8)
	if !value.IsPositive() || value.GreaterThan(decimal.RequireFromString("999999999999.99999999")) {
		return "", ""
	}
	return value.String(), "million_total_tokens"
}
