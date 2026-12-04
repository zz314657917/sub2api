package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	ModelMarketCategoryChat  = "chat"
	ModelMarketCategoryImage = "image"
	ModelMarketCategoryVideo = "video"

	modelMarketCatalogVersion = 30
	seedance20SaleRate        = 0.85

	// Public catalog display only: APIMart original USD price multiplied by 7.
	modelMarketVideoPriceMultiplier = 7
)

type ModelMarketCatalog struct {
	Version   int                `json:"version"`
	UpdatedAt string             `json:"updated_at,omitempty"`
	Groups    []ModelMarketGroup `json:"groups"`
}

type ModelMarketGroup struct {
	ID                string                    `json:"id"`
	Title             string                    `json:"title"`
	Category          string                    `json:"category"`
	Platform          string                    `json:"platform,omitempty"`
	Description       string                    `json:"description,omitempty"`
	HideOfficialPrice bool                      `json:"hide_official_price,omitempty"`
	HideSaving        bool                      `json:"hide_saving,omitempty"`
	PriceMultiplier   float64                   `json:"price_multiplier,omitempty"`
	SupportedGroupIDs []int64                   `json:"supported_group_ids,omitempty"`
	SupportedGroups   []ModelMarketAccountGroup `json:"supported_groups,omitempty"`
	SortOrder         int                       `json:"sort_order"`
	Enabled           bool                      `json:"enabled"`
	Rows              []ModelMarketPriceRow     `json:"rows"`
}

type ModelMarketAccountGroup struct {
	ID                      int64   `json:"id"`
	Name                    string  `json:"name"`
	Platform                string  `json:"platform"`
	RateMultiplier          float64 `json:"rate_multiplier"`
	ImageRateIndependent    bool    `json:"image_rate_independent"`
	ImageRateMultiplier     float64 `json:"image_rate_multiplier"`
	EffectiveRateMultiplier float64 `json:"effective_rate_multiplier"`
	Exclusive               bool    `json:"-"`
}

type ModelMarketPriceRow struct {
	ID            string `json:"id"`
	Model         string `json:"model,omitempty"`
	Spec          string `json:"spec,omitempty"`
	InputPrice    string `json:"input_price,omitempty"`
	OutputPrice   string `json:"output_price,omitempty"`
	OurPrice      string `json:"our_price"`
	OfficialPrice string `json:"official_price,omitempty"`
	Saving        string `json:"saving,omitempty"`
	Note          string `json:"note,omitempty"`
	SortOrder     int    `json:"sort_order"`
	Enabled       bool   `json:"enabled"`
}

func (s *SettingService) GetModelMarketCatalog(ctx context.Context) (*ModelMarketCatalog, error) {
	var catalog *ModelMarketCatalog
	if s == nil || s.settingRepo == nil {
		catalog = DefaultModelMarketCatalog()
		return s.hydrateModelMarketSupportedGroups(ctx, catalog)
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyModelMarketCatalog)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			catalog = DefaultModelMarketCatalog()
			return s.hydrateModelMarketSupportedGroups(ctx, catalog)
		}
		return nil, fmt.Errorf("get model market catalog: %w", err)
	}
	catalog, err = ParseModelMarketCatalog(raw)
	if err != nil {
		return nil, err
	}
	return s.hydrateModelMarketSupportedGroups(ctx, catalog)
}

// GetPublicModelMarketCatalog projects the live policy onto a freshly loaded catalog.
// Never save this projection: admin catalog edits use the canonical default quotes.
func (s *SettingService) GetPublicModelMarketCatalog(ctx context.Context) (*ModelMarketCatalog, error) {
	catalog, err := s.GetModelMarketCatalog(ctx)
	if err != nil {
		return nil, err
	}
	policy, err := s.GetSeedancePricingPolicy(ctx)
	if err != nil {
		return nil, err
	}
	official := decimal.RequireFromString(policy.EffectiveOfficial())
	applySeedanceRetailTokenQuotes(catalog, official, false)
	applySeedanceSpecialQuotes(catalog, policy.EffectiveSpecial(), false)
	for i := range catalog.Groups {
		g := &catalog.Groups[i]
		if g.Category == ModelMarketCategoryVideo && (g.ID == "seedance-2-5" || strings.EqualFold(g.Title, "Doubao Seedance 2.5")) {
			g.Description = strings.TrimSpace(g.Description + "\n" + fmt.Sprintf("官方版参考报价：标准版、Flash 为官方价的 %s%%；官转版（ORelay）为 %s%%。不含按秒特价版。", official.Mul(decimal.RequireFromString(seedance25MarketRate)).Shift(2), official.Mul(decimal.RequireFromString(seedance25RelayMarketRate)).Shift(2)))
		}
	}
	return catalog, nil
}

func (s *SettingService) SetModelMarketCatalog(ctx context.Context, catalog *ModelMarketCatalog) (*ModelMarketCatalog, error) {
	normalized, err := NormalizeModelMarketCatalog(catalog)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("marshal model market catalog: %w", err)
	}
	if s == nil || s.settingRepo == nil {
		return nil, fmt.Errorf("setting repository is unavailable")
	}
	if err := s.settingRepo.Set(ctx, SettingKeyModelMarketCatalog, string(data)); err != nil {
		return nil, fmt.Errorf("set model market catalog: %w", err)
	}
	s.notifyUpdate()
	return normalized, nil
}

func (s *SettingService) ResetModelMarketCatalog(ctx context.Context) (*ModelMarketCatalog, error) {
	return s.SetModelMarketCatalog(ctx, DefaultModelMarketCatalog())
}

func (s *SettingService) hydrateModelMarketSupportedGroups(ctx context.Context, catalog *ModelMarketCatalog) (*ModelMarketCatalog, error) {
	if catalog == nil {
		return catalog, nil
	}
	if s == nil || s.modelMarketGroupReader == nil {
		return catalog, nil
	}

	for i := range catalog.Groups {
		group := &catalog.Groups[i]
		group.SupportedGroups = nil
		if len(group.SupportedGroupIDs) == 0 {
			continue
		}

		supported := make([]ModelMarketAccountGroup, 0, len(group.SupportedGroupIDs))
		for _, groupID := range group.SupportedGroupIDs {
			accountGroup, err := s.modelMarketGroupReader.GetByIDLite(ctx, groupID)
			if err != nil {
				if errors.Is(err, ErrGroupNotFound) {
					continue
				}
				return nil, fmt.Errorf("get model market supported group %d: %w", groupID, err)
			}
			if accountGroup == nil || !accountGroup.IsActive() {
				continue
			}
			supported = append(supported, modelMarketAccountGroupFromGroup(accountGroup, group.Category))
		}
		group.SupportedGroups = supported
	}
	return catalog, nil
}

func modelMarketAccountGroupFromGroup(group *Group, category string) ModelMarketAccountGroup {
	effectiveRate := group.RateMultiplier
	if category == ModelMarketCategoryImage && group.ImageRateIndependent {
		effectiveRate = group.ImageRateMultiplier
	}
	if effectiveRate < 0 {
		effectiveRate = 0
	}
	return ModelMarketAccountGroup{
		ID:                      group.ID,
		Name:                    strings.TrimSpace(group.Name),
		Platform:                strings.TrimSpace(group.Platform),
		RateMultiplier:          group.RateMultiplier,
		ImageRateIndependent:    group.ImageRateIndependent,
		ImageRateMultiplier:     group.ImageRateMultiplier,
		EffectiveRateMultiplier: effectiveRate,
		Exclusive:               group.IsExclusive,
	}
}

func ParseModelMarketCatalog(raw string) (*ModelMarketCatalog, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultModelMarketCatalog(), nil
	}
	var catalog ModelMarketCatalog
	if err := json.Unmarshal([]byte(raw), &catalog); err != nil {
		return nil, infraerrors.BadRequest("MODEL_MARKET_CATALOG_INVALID_JSON", "model market catalog JSON is invalid")
	}
	return NormalizeModelMarketCatalog(&catalog)
}

func NormalizeModelMarketCatalog(catalog *ModelMarketCatalog) (*ModelMarketCatalog, error) {
	if catalog == nil {
		return nil, infraerrors.BadRequest("MODEL_MARKET_CATALOG_EMPTY", "model market catalog is required")
	}
	out := *catalog
	if out.Version <= 0 {
		out.Version = modelMarketCatalogVersion
	}
	if len(out.Groups) > 80 {
		return nil, infraerrors.BadRequest("MODEL_MARKET_CATALOG_TOO_LARGE", "model market catalog can contain at most 80 groups")
	}
	groups := make([]ModelMarketGroup, 0, len(out.Groups))
	groupIDs := make(map[string]struct{}, len(out.Groups))
	for i, group := range out.Groups {
		normalized, err := normalizeModelMarketGroup(group, i)
		if err != nil {
			return nil, err
		}
		if _, exists := groupIDs[normalized.ID]; exists {
			return nil, infraerrors.BadRequest("MODEL_MARKET_GROUP_DUPLICATE", "model market group id must be unique")
		}
		groupIDs[normalized.ID] = struct{}{}
		groups = append(groups, normalized)
	}
	sortModelMarketGroups(groups)
	out.Groups = groups
	migrateModelMarketCatalog(&out)
	sortModelMarketGroups(out.Groups)
	return &out, nil
}

func normalizeModelMarketGroup(group ModelMarketGroup, index int) (ModelMarketGroup, error) {
	group.ID = normalizeModelMarketID(group.ID)
	group.Title = strings.TrimSpace(group.Title)
	group.Category = normalizeModelMarketCategory(group.Category)
	group.Platform = strings.TrimSpace(strings.ToLower(group.Platform))
	group.Description = strings.TrimSpace(group.Description)
	group.SupportedGroupIDs = normalizeModelMarketSupportedGroupIDs(group.SupportedGroupIDs)
	group.SupportedGroups = nil
	if group.PriceMultiplier < 0 {
		return group, infraerrors.BadRequest("MODEL_MARKET_GROUP_PRICE_MULTIPLIER_INVALID", "model market group price multiplier must be >= 0")
	}
	if group.PriceMultiplier == 0 {
		group.PriceMultiplier = 1
	}
	if group.ID == "" {
		group.ID = normalizeModelMarketID(group.Title)
	}
	if group.ID == "" {
		return group, infraerrors.BadRequest("MODEL_MARKET_GROUP_ID_REQUIRED", "model market group id is required")
	}
	if group.Title == "" {
		return group, infraerrors.BadRequest("MODEL_MARKET_GROUP_TITLE_REQUIRED", "model market group title is required")
	}
	if group.Category == "" {
		return group, infraerrors.BadRequest("MODEL_MARKET_GROUP_CATEGORY_INVALID", "model market group category must be chat, image, or video")
	}
	if group.SortOrder == 0 {
		group.SortOrder = (index + 1) * 100
	}
	if len(group.Rows) > 400 {
		return group, infraerrors.BadRequest("MODEL_MARKET_ROWS_TOO_LARGE", "model market group can contain at most 400 rows")
	}
	rows := make([]ModelMarketPriceRow, 0, len(group.Rows))
	rowIDs := make(map[string]struct{}, len(group.Rows))
	for i, row := range group.Rows {
		normalized, err := normalizeModelMarketRow(row, group.Category, i)
		if err != nil {
			return group, err
		}
		if _, exists := rowIDs[normalized.ID]; exists {
			return group, infraerrors.BadRequest("MODEL_MARKET_ROW_DUPLICATE", "model market row id must be unique within a group")
		}
		rowIDs[normalized.ID] = struct{}{}
		rows = append(rows, normalized)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].SortOrder == rows[j].SortOrder {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].SortOrder < rows[j].SortOrder
	})
	group.Rows = rows
	return group, nil
}

func normalizeModelMarketRow(row ModelMarketPriceRow, category string, index int) (ModelMarketPriceRow, error) {
	row.ID = normalizeModelMarketID(row.ID)
	row.Model = strings.TrimSpace(row.Model)
	row.Spec = strings.TrimSpace(row.Spec)
	row.InputPrice = strings.TrimSpace(row.InputPrice)
	row.OutputPrice = strings.TrimSpace(row.OutputPrice)
	row.OurPrice = normalizeModelMarketOurPriceCurrency(strings.TrimSpace(row.OurPrice))
	row.OfficialPrice = strings.TrimSpace(row.OfficialPrice)
	row.Saving = strings.TrimSpace(row.Saving)
	row.Note = strings.TrimSpace(row.Note)
	if row.ID == "" {
		switch category {
		case ModelMarketCategoryChat:
			row.ID = normalizeModelMarketID(row.Model)
		default:
			row.ID = normalizeModelMarketID(row.Spec)
		}
	}
	if row.ID == "" {
		return row, infraerrors.BadRequest("MODEL_MARKET_ROW_ID_REQUIRED", "model market row id is required")
	}
	if category == ModelMarketCategoryChat && row.Model == "" {
		return row, infraerrors.BadRequest("MODEL_MARKET_ROW_MODEL_REQUIRED", "chat model market row model is required")
	}
	if category != ModelMarketCategoryChat && row.Spec == "" {
		return row, infraerrors.BadRequest("MODEL_MARKET_ROW_SPEC_REQUIRED", "image/video model market row spec is required")
	}
	if row.OurPrice == "" {
		return row, infraerrors.BadRequest("MODEL_MARKET_ROW_PRICE_REQUIRED", "model market row our_price is required")
	}
	if row.SortOrder == 0 {
		row.SortOrder = (index + 1) * 100
	}
	return row, nil
}

func normalizeModelMarketCategory(category string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case ModelMarketCategoryChat, "text", "llm":
		return ModelMarketCategoryChat
	case ModelMarketCategoryImage:
		return ModelMarketCategoryImage
	case ModelMarketCategoryVideo:
		return ModelMarketCategoryVideo
	default:
		return ""
	}
}

func normalizeModelMarketSupportedGroupIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeModelMarketOurPriceCurrency(price string) string {
	return strings.ReplaceAll(price, "$", "¥")
}

func normalizeModelMarketID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	var builder strings.Builder
	lastDash := false
	for _, r := range value {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			builder.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

func migrateModelMarketCatalog(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	if catalog.Version < 2 {
		for i := range catalog.Groups {
			group := &catalog.Groups[i]
			if isAPIMartGPTImage2OfficialModel(group.ID) || isAPIMartGPTImage2OfficialModel(group.Title) {
				group.Rows = gptImage2OfficialModelMarketRows()
			}
		}
	}
	if catalog.Version < 3 {
		ensureGPTImage2ModelMarketGroup(catalog)
	}
	if catalog.Version < 5 {
		applyModelMarketHiddenPriceColumnMigration(catalog)
	}
	if catalog.Version < 7 {
		ensureDoubaoSeedanceModelMarketGroups(catalog)
	}
	if catalog.Version < 8 {
		applyOfficialVideoModelMarketPricingMigration(catalog)
	}
	if catalog.Version < 9 {
		refreshModelMarketGroup(catalog, doubaoSeedanceVideoModelMarketGroup())
	}
	if catalog.Version < 11 {
		refreshModelMarketGroup(catalog, gptImage2OfficialModelMarketGroup())
	}
	if catalog.Version < 16 {
		applyOfficialVideoModelMarketPricingX7Migration(catalog)
	}
	if catalog.Version < 19 {
		applySeedanceTokenModelMarketPricingMigration(catalog)
	}
	if catalog.Version < 20 {
		removeLegacySeedanceMarketPrices(catalog)
	}
	if catalog.Version < 21 {
		ensureSeedance4KPrices(catalog)
	}
	if catalog.Version >= 19 && catalog.Version < 22 {
		updateSeedance20MarketDiscount(catalog)
	}
	if catalog.Version < 23 {
		ensureModelMarketGroup(catalog, seedance25SpecialMarketGroup())
	}
	if catalog.Version < 24 {
		for _, group := range seedanceSpecialEditions() {
			ensureModelMarketGroup(catalog, group)
		}
	}
	if catalog.Version < 25 {
		for i := range catalog.Groups {
			g := &catalog.Groups[i]
			if g.Category != ModelMarketCategoryVideo || (g.ID != "doubao-seedance-video" && !strings.EqualFold(g.Title, "Doubao Seedance 视频")) {
				continue
			}
			g.Description = strings.ReplaceAll(g.Description, "两版均按官方价八五折计费", "标准版 4K 按官方价九折，其余规格八五折")
			for j := range g.Rows {
				r := &g.Rows[j]
				switch {
				case r.ID == "doubao-seedance-2-0-4k" || strings.EqualFold(r.Spec, "doubao-seedance-2.0 · 4K"):
					r.OurPrice, r.Saving = modelMarketOurPrice(26*0.9)+"/M token", "10%"
				case r.ID == "doubao-seedance-2-0-4k-input" || strings.EqualFold(r.Spec, "doubao-seedance-2.0 · 4K-input"):
					r.OurPrice, r.Saving = modelMarketOurPrice(16*0.9)+"/M token", "10%"
				}
			}
		}
	}
	if catalog.Version < 27 {
		applySeedanceFastMiniDiscounts(catalog, catalog.Version < 26)
	}
	if catalog.Version < 28 {
		applySeedance25MarketDiscount(catalog)
	}
	if catalog.Version < 30 {
		applySeedanceRetailTokenQuotes(catalog, decimal.RequireFromString(DefaultSeedanceMultiplier), true)
		applySeedanceSpecialQuotes(catalog, DefaultSeedanceMultiplier, true)
	}
	applyModelMarketPriceMultiplierDefaults(catalog)
	applyModelMarketOurPriceCurrency(catalog)
	if catalog.Version < modelMarketCatalogVersion {
		catalog.Version = modelMarketCatalogVersion
	}
}

func sortModelMarketGroups(groups []ModelMarketGroup) {
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].SortOrder == groups[j].SortOrder {
			return groups[i].Title < groups[j].Title
		}
		return groups[i].SortOrder < groups[j].SortOrder
	})
}

func ensureGPTImage2ModelMarketGroup(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	for i := range catalog.Groups {
		group := &catalog.Groups[i]
		if normalizeModelMarketID(group.ID) == "gpt-image-2" || strings.EqualFold(strings.TrimSpace(group.Title), "gpt-image-2") {
			if len(group.Rows) == 0 {
				group.Rows = gptImage2ModelMarketRows()
			}
			if group.SortOrder == 0 {
				group.SortOrder = 390
			}
			return
		}
	}
	catalog.Groups = append(catalog.Groups, gptImage2ModelMarketGroup())
}

func ensureDoubaoSeedanceModelMarketGroups(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	ensureModelMarketGroup(catalog, doubaoSeedanceImageModelMarketGroup())
	ensureModelMarketGroup(catalog, doubaoSeedanceVideoModelMarketGroup())
}

func applyOfficialVideoModelMarketPricingMigration(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	refreshModelMarketGroup(catalog, klingV3OmniModelMarketGroup())
	refreshModelMarketGroup(catalog, klingV26ModelMarketGroup())
	refreshModelMarketGroup(catalog, wan27ModelMarketGroup())
	refreshModelMarketGroup(catalog, veo31FastModelMarketGroup())
	refreshModelMarketGroup(catalog, doubaoSeedanceVideoModelMarketGroup())
}

func applyOfficialVideoModelMarketPricingX7Migration(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	candidates := []ModelMarketGroup{
		klingV3OmniModelMarketGroup(),
		klingV26ModelMarketGroup(),
		wan27ModelMarketGroup(),
		veo31FastModelMarketGroup(),
		doubaoSeedanceVideoModelMarketGroup(),
		doubaoSeedanceMiniModelMarketGroup(),
		doubaoSeedance25ModelMarketGroup(),
	}
	for _, candidate := range candidates {
		found := false
		for i := range catalog.Groups {
			group := &catalog.Groups[i]
			if group.Category != ModelMarketCategoryVideo {
				continue
			}
			if normalizeModelMarketID(group.ID) != candidate.ID &&
				normalizeModelMarketID(group.Title) != candidate.ID &&
				!strings.EqualFold(strings.TrimSpace(group.Title), candidate.Title) {
				continue
			}
			group.PriceMultiplier = modelMarketVideoPriceMultiplier
			for j := range group.Rows {
				row := &group.Rows[j]
				for _, price := range candidate.Rows {
					if row.ID == price.ID || strings.EqualFold(row.Spec, price.Spec) {
						row.OurPrice = price.OurPrice
						break
					}
				}
			}
			found = true
			break
		}
		if !found {
			catalog.Groups = append(catalog.Groups, candidate)
		}
	}
}

// CNY per million video tokens, from Volcengine's official video pricing table.
// https://docs.volcengine.com/docs/82379/1544106
var seedanceOfficialVideoTokenPrices = map[string]float64{
	"doubao-seedance-2-0-fast-480p-input": 22,
	"doubao-seedance-2-0-fast-480p":       37,
	"doubao-seedance-2-0-fast-720p-input": 22,
	"doubao-seedance-2-0-fast-720p":       37,
	"doubao-seedance-2-0-480p-input":      28,
	"doubao-seedance-2-0-480p":            46,
	"doubao-seedance-2-0-720p-input":      28,
	"doubao-seedance-2-0-720p":            46,
	"doubao-seedance-2-0-1080p-input":     31,
	"doubao-seedance-2-0-1080p":           51,
	"row-1786974751659":                   42,
	"row-1786974751489":                   70,
	"row-1786974751152":                   42,
	"row-1786974750959":                   70,
	"row-1786974750779":                   46,
	"row-1786974745545":                   77,
}

// Reprice only catalog-owned 2.5 standard rows, not custom or per-second editions.
func applySeedance25MarketDiscount(catalog *ModelMarketCatalog) {
	for i := range catalog.Groups {
		g := &catalog.Groups[i]
		if g.Category != ModelMarketCategoryVideo || (g.ID != "seedance-2-5" && !strings.EqualFold(g.Title, "Doubao Seedance 2.5")) {
			continue
		}
		for j := range g.Rows {
			r := &g.Rows[j]
			var official float64
			switch r.ID {
			case "row-1786974751659", "row-1786974751489", "row-1786974751152", "row-1786974750959", "row-1786974750779", "row-1786974745545":
				official = seedanceOfficialVideoTokenPrices[r.ID]
			case "seedance-2-5-4k":
				official = 31
			case "seedance-2-5-4k-input":
				official = 19
			default:
				continue
			}
			r.OurPrice = modelMarketOurPrice(official*0.85) + "/M token"
			r.Saving = "15%"
		}
		g.Description = strings.ReplaceAll(g.Description, "Seedance 2.5 按官方视频 token 单价九折", "Seedance 2.5 按官方视频 token 单价八五折")
	}
}

// Seedance's native price is CNY per million video tokens. Keep the historical
// APIMart constructors intact because older catalog migrations still use them.
func applySeedanceTokenModelMarketPricingMigration(catalog *ModelMarketCatalog) {
	for i := range catalog.Groups {
		group := &catalog.Groups[i]
		if group.Category != ModelMarketCategoryVideo {
			continue
		}
		isSeedance25 := group.ID == "seedance-2-5" || strings.EqualFold(group.Title, "Doubao Seedance 2.5")
		isSeedance20 := group.ID == "doubao-seedance-video" || strings.EqualFold(group.Title, "Doubao Seedance 视频")
		if !isSeedance25 && !isSeedance20 {
			continue
		}
		multiplier := group.PriceMultiplier
		if multiplier == 0 {
			multiplier = 1
		}
		var prices []ModelMarketPriceRow
		discount := seedance20SaleRate
		if isSeedance25 {
			prices = doubaoSeedance25ModelMarketGroup().Rows
			discount = 0.9
		} else {
			prices = doubaoSeedanceVideoModelMarketRows()
			// Remove the superseded catalog copy while keeping any administrator notes.
			group.Description = strings.TrimSpace(strings.NewReplacer(
				"豆包 Seedance 1.x/2.0，按模型变体和分辨率计费", "",
				"豆包 Seedance 2.0，按模型变体和分辨率计费", "",
				"，带-input就是有输入参考图或视频。", "",
				"doubao-seedance-2.0 - 标准版，支持文生视频、图生视频、首尾帧视频、参考视频、参考音频、有声视频", "",
				"doubao-seedance-2.0-fast - 快速版，功能与标准版一致，生成速度更快", "",
			).Replace(group.Description))
		}
		for j := range group.Rows {
			row := &group.Rows[j]
			// Materialize the previous multiplier so mixed 1.x/face/custom rows
			// retain their displayed prices when the group multiplier becomes 1.
			row.OurPrice = scaleModelMarketPriceText(row.OurPrice, multiplier)
			for _, price := range prices {
				if row.ID != price.ID && !strings.EqualFold(row.Spec, price.Spec) {
					continue
				}
				official, ok := seedanceOfficialVideoTokenPrices[price.ID]
				if !ok {
					if strings.HasPrefix(price.ID, "doubao-seedance-1-") {
						row.Enabled = false
					}
					break
				}
				row.OurPrice = modelMarketOurPrice(official*discount) + "/M token"
				row.OfficialPrice = modelMarketOurPrice(official) + "/M token"
				group.HideOfficialPrice = false
				group.HideSaving = false
				row.Saving = strconv.FormatFloat((1-discount)*100, 'f', 0, 64) + "%"
				note := "无参考视频"
				if strings.HasSuffix(price.Spec, "-input") {
					note = "有参考视频，输入与输出视频用量合计计费"
				}
				if row.Note != "" {
					row.Note += "；"
				}
				row.Note += note
				break
			}
		}
		group.PriceMultiplier = 1
		if group.Description != "" {
			group.Description += "\n"
		}
		if isSeedance25 {
			group.Description += "Seedance 2.5 按官方视频 token 单价九折，表内单位为 /M token（每百万视频 token）。这些 token 报价中，-input 表示有参考视频，参考图片按无参考视频档计费。"
		} else {
			group.Description += "标准版支持文生视频、图生视频和首尾帧控制，也支持视频、音频参考及有声视频输出。快速版功能相同，生成更快。\n" +
				"标准版 4K 按官方价九折，其余规格八五折，/M token 表示每百万视频 token 的单价。\n" +
				"有参考视频时，查看带 -input 的规格。仅用参考图或纯文本时，查看同分辨率下不带 -input 的规格。"
		}
	}
}

// Keep the historical provider constructors for old migrations and gateway model IDs.
// Remove only their known legacy quotes from the Seedance market cards.
func removeLegacySeedanceMarketPrices(catalog *ModelMarketCatalog) {
	mini := doubaoSeedanceMiniModelMarketGroup()
	for i := range catalog.Groups {
		g := &catalog.Groups[i]
		if g.Category != ModelMarketCategoryVideo {
			continue
		}
		switch {
		case g.ID == "doubao-seedance-video" || strings.EqualFold(g.Title, "Doubao Seedance 视频"):
			kept := g.Rows[:0]
			legacy := doubaoSeedanceVideoModelMarketRows()
			for _, row := range g.Rows {
				remove := false
				for _, old := range legacy {
					if (strings.Contains(old.ID, "-face-") || strings.HasPrefix(old.ID, "doubao-seedance-1-")) && (row.ID == old.ID || strings.EqualFold(row.Spec, old.Spec)) {
						remove = true
						break
					}
				}
				if !remove {
					kept = append(kept, row)
				}
			}
			g.Rows = kept
		case g.ID == mini.ID || strings.EqualFold(g.Title, mini.Title):
			for j := range g.Rows {
				r := &g.Rows[j]
				if g.PriceMultiplier > 0 {
					r.OurPrice = scaleModelMarketPriceText(r.OurPrice, g.PriceMultiplier)
				}
				for _, old := range mini.Rows {
					if r.ID != old.ID && !strings.EqualFold(r.Spec, old.Spec) {
						continue
					}
					official, note := 23.0, "无参考视频"
					if strings.HasSuffix(old.Spec, "-input") {
						official, note = 14, "有参考视频，输入与输出视频用量合计计费"
					}
					r.OurPrice = modelMarketOurPrice(official*seedance20SaleRate) + "/M token"
					r.OfficialPrice = modelMarketOurPrice(official) + "/M token"
					r.Saving = "15%"
					if r.Note != "" {
						r.Note += "；"
					}
					r.Note += note
					break
				}
			}
			g.PriceMultiplier = 1
			g.HideOfficialPrice, g.HideSaving = false, false
		}
	}
}

// Build the shipped token rows without consulting the current retail catalog.
// The v22 migration also needs these references and must not depend on future discounts.
func seedanceTokenQuoteReferences() *ModelMarketCatalog {
	refs := &ModelMarketCatalog{Groups: []ModelMarketGroup{
		doubaoSeedanceVideoModelMarketGroup(), doubaoSeedanceMiniModelMarketGroup(), doubaoSeedance25ModelMarketGroup(),
	}}
	applySeedanceTokenModelMarketPricingMigration(refs)
	removeLegacySeedanceMarketPrices(refs)
	ensureSeedance4KPrices(refs)
	return refs
}

// Administrators can rename shipped rows. Prefer their stable IDs; only use
// a spec as a fallback where older migrations supported it and it is unique.
func seedanceQuoteRow(rows []ModelMarketPriceRow, ref ModelMarketPriceRow, allowSpec bool) *ModelMarketPriceRow {
	var bySpec *ModelMarketPriceRow
	for i := range rows {
		if rows[i].ID == ref.ID {
			return &rows[i]
		}
		if allowSpec && strings.EqualFold(rows[i].Spec, ref.Spec) {
			if bySpec != nil {
				allowSpec = false
				bySpec = nil
			} else {
				bySpec = &rows[i]
			}
		}
	}
	return bySpec
}

const (
	seedance25MarketRate      = "0.63"
	seedance25RelayMarketRate = "0.72"
)

// The previous release stored retail quotes, not ownership markers. Match the
// shipped row, list price and retail value before replacing it; an edited price
// or a custom row is not an input to a new markup calculation.
func seedanceMarketRates(groupID, rowID string) (measured, previous string) {
	switch {
	case groupID == "seedance-2-5":
		return seedance25MarketRate, "0.85"
	case groupID == "group-1783505248249":
		return "0.26", "0.5"
	case strings.Contains(rowID, "-fast-"):
		return "0.36", "0.6"
	case strings.Contains(rowID, "-4k"):
		return "0.75", "0.9"
	default:
		return "0.62", "0.85"
	}
}

func seedanceTokenMarketPrice(list, rate decimal.Decimal) string {
	return "¥" + list.Mul(rate).String() + "/M token"
}

func applySeedanceRetailTokenQuotes(catalog *ModelMarketCatalog, multiplier decimal.Decimal, migrate bool) {
	defaultMultiplier := decimal.RequireFromString(DefaultSeedanceMultiplier)
	for _, ref := range seedanceTokenQuoteReferences().Groups {
		for i := range catalog.Groups {
			g := &catalog.Groups[i]
			if g.Category != ModelMarketCategoryVideo || (g.ID != ref.ID && !strings.EqualFold(g.Title, ref.Title)) {
				continue
			}
			if migrate {
				switch ref.ID {
				case "doubao-seedance-video":
					g.Description = strings.ReplaceAll(g.Description, "标准版 4K 九折，其他标准规格八五折，Fast 六折，Mini 五折", "标准版和快速版按规格报价")
				case "seedance-2-5":
					g.Description = strings.ReplaceAll(g.Description, "Seedance 2.5 按官方视频 token 单价八五折", "Seedance 2.5 按视频 token 报价")
				}
			}
			for _, price := range ref.Rows {
				row := seedanceQuoteRow(g.Rows, price, ref.ID != "seedance-2-5")
				// A renamed 2.0 row must still be an official token quote, not
				// a replacement per-second/custom row sharing its old spec.
				if row == nil || row.OfficialPrice != price.OfficialPrice {
					continue
				}
				list := decimal.RequireFromString(strings.TrimSuffix(strings.TrimPrefix(price.OfficialPrice, "¥"), "/M token"))
				measured, previous := seedanceMarketRates(ref.ID, price.ID)
				rate := decimal.RequireFromString(measured)
				if row.OurPrice != seedanceTokenMarketPrice(list, rate.Mul(defaultMultiplier)) &&
					!(migrate && row.OurPrice == seedanceTokenMarketPrice(list, decimal.RequireFromString(previous))) {
					continue
				}
				retailRate := rate.Mul(multiplier)
				row.OurPrice = seedanceTokenMarketPrice(list, retailRate)
				row.Saving = decimal.Max(decimal.Zero, decimal.NewFromInt(1).Sub(retailRate)).Shift(2).String() + "%"
			}
		}
	}
}

// Update only known Seedance 2.0 price fields; retain administrator metadata and custom rows.
func updateSeedance20MarketDiscount(catalog *ModelMarketCatalog) {
	defaults := seedanceTokenQuoteReferences()
	for _, reference := range defaults.Groups {
		if reference.ID != "doubao-seedance-video" && reference.ID != "group-1783505248249" {
			continue
		}
		for i := range catalog.Groups {
			g := &catalog.Groups[i]
			if g.Category != ModelMarketCategoryVideo || (g.ID != reference.ID && !strings.EqualFold(g.Title, reference.Title)) {
				continue
			}
			g.Description = strings.ReplaceAll(g.Description, "两版均按官方价八折计费", "两版均按官方价八五折计费")
			for _, price := range reference.Rows {
				if row := seedanceQuoteRow(g.Rows, price, true); row != nil {
					row.OurPrice, row.OfficialPrice, row.Saving = price.OurPrice, price.OfficialPrice, price.Saving
				}
			}
		}
	}
}

func applySeedanceFastMiniDiscounts(catalog *ModelMarketCatalog, includeMini bool) {
	fast, mini := doubaoSeedanceVideoModelMarketGroup(), doubaoSeedanceMiniModelMarketGroup()
	for i := range catalog.Groups {
		g := &catalog.Groups[i]
		if g.Category != ModelMarketCategoryVideo {
			continue
		}
		var rows []ModelMarketPriceRow
		var base, input, rate float64
		switch {
		case g.ID == fast.ID || strings.EqualFold(g.Title, fast.Title):
			for _, row := range fast.Rows {
				if strings.HasPrefix(row.ID, "doubao-seedance-2-0-fast-") {
					rows = append(rows, row)
				}
			}
			base, input, rate = 37, 22, 0.6
			g.Description = strings.NewReplacer("标准版 4K 按官方价九折，其余规格八五折", "标准版 4K 九折，其他标准规格八五折，Fast 六折，Mini 五折", "Fast 和 Mini 五折", "Fast 六折，Mini 五折").Replace(g.Description)
		case includeMini && (g.ID == mini.ID || strings.EqualFold(g.Title, mini.Title)):
			rows, base, input, rate = mini.Rows, 23, 14, 0.5
		default:
			continue
		}
		for j := range g.Rows {
			r := &g.Rows[j]
			for _, ref := range rows {
				if r.ID != ref.ID && !strings.EqualFold(r.Spec, ref.Spec) {
					continue
				}
				official := base
				if strings.HasSuffix(ref.Spec, "-input") {
					official = input
				}
				r.OurPrice = modelMarketOurPrice(official*rate) + "/M token"
				r.Saving = strconv.FormatFloat((1-rate)*100, 'f', 0, 64) + "%"
				break
			}
		}
	}
}

func ensureSeedance4KPrices(catalog *ModelMarketCatalog) {
	for i := range catalog.Groups {
		g := &catalog.Groups[i]
		if g.Category != ModelMarketCategoryVideo {
			continue
		}
		var id, spec, saving string
		var base, input, discount float64
		switch {
		case g.ID == "doubao-seedance-video" || strings.EqualFold(g.Title, "Doubao Seedance 视频"):
			id, spec, saving = "doubao-seedance-2-0-4k", "doubao-seedance-2.0 · 4K", "10%"
			base, input, discount = 26, 16, 0.9
		case g.ID == "seedance-2-5" || strings.EqualFold(g.Title, "Doubao Seedance 2.5"):
			id, spec, saving = "seedance-2-5-4k", "4K", "10%"
			base, input, discount = 31, 19, 0.9
		default:
			continue
		}
		for _, tier := range []struct {
			suffix, note string
			official     float64
		}{
			{"-input", "有参考视频，输入与输出视频用量合计计费", input},
			{"", "无参考视频", base},
		} {
			exists, last := false, 0
			for _, row := range g.Rows {
				if row.ID == id+tier.suffix || strings.EqualFold(row.Spec, spec+tier.suffix) {
					exists = true
					break
				}
				last = max(last, row.SortOrder)
			}
			if !exists {
				g.Rows = append(g.Rows, ModelMarketPriceRow{
					ID: id + tier.suffix, Spec: spec + tier.suffix, Note: tier.note,
					OfficialPrice: modelMarketOurPrice(tier.official) + "/M token",
					OurPrice:      modelMarketOurPrice(tier.official*discount) + "/M token",
					Saving:        saving, SortOrder: last + 100, Enabled: true,
				})
			}
		}
	}
}

var modelMarketPriceAmountPattern = regexp.MustCompile(`([✪¥￥$])\s*(-?\d+(?:\.\d+)?)(?:\s*-\s*([✪¥￥$])?\s*(\d+(?:\.\d+)?))?`)

func scaleModelMarketPriceText(price string, multiplier float64) string {
	if multiplier == 1 {
		return price
	}
	return modelMarketPriceAmountPattern.ReplaceAllStringFunc(price, func(match string) string {
		parts := modelMarketPriceAmountPattern.FindStringSubmatch(match)
		scaled := parts[1] + scaleModelMarketDisplayAmount(parts[2], multiplier)
		if parts[4] != "" {
			scaled += "-" + parts[3] + scaleModelMarketDisplayAmount(parts[4], multiplier)
		}
		return scaled
	})
}

// Match ModelPlazaView's display precision when materializing an old multiplier.
func scaleModelMarketDisplayAmount(raw string, multiplier float64) string {
	amount, _ := strconv.ParseFloat(raw, 64)
	amount *= multiplier
	decimals := 0
	if _, fraction, ok := strings.Cut(raw, "."); ok {
		decimals = len(fraction)
	}
	minimumDecimals := 2
	if amount < 1 {
		minimumDecimals = 4
	}
	formatted := strconv.FormatFloat(amount, 'f', min(8, max(decimals, minimumDecimals)), 64)
	return strings.TrimRight(strings.TrimRight(formatted, "0"), ".")
}

func ensureModelMarketGroup(catalog *ModelMarketCatalog, candidate ModelMarketGroup) {
	for i := range catalog.Groups {
		group := &catalog.Groups[i]
		if normalizeModelMarketID(group.ID) == candidate.ID || normalizeModelMarketID(group.Title) == candidate.ID {
			if len(group.Rows) == 0 {
				group.Rows = candidate.Rows
			}
			if group.Category == "" {
				group.Category = candidate.Category
			}
			if group.Platform == "" {
				group.Platform = candidate.Platform
			}
			if group.Description == "" {
				group.Description = candidate.Description
			}
			if group.SortOrder == 0 {
				group.SortOrder = candidate.SortOrder
			}
			if candidate.HideOfficialPrice {
				group.HideOfficialPrice = true
			}
			if candidate.HideSaving {
				group.HideSaving = true
			}
			if group.PriceMultiplier == 0 {
				group.PriceMultiplier = candidate.PriceMultiplier
			}
			return
		}
	}
	catalog.Groups = append(catalog.Groups, candidate)
}

func refreshModelMarketGroup(catalog *ModelMarketCatalog, candidate ModelMarketGroup) {
	for i := range catalog.Groups {
		group := &catalog.Groups[i]
		if normalizeModelMarketID(group.ID) != candidate.ID && normalizeModelMarketID(group.Title) != candidate.ID {
			continue
		}
		group.Category = candidate.Category
		group.Platform = candidate.Platform
		group.Description = candidate.Description
		group.HideOfficialPrice = candidate.HideOfficialPrice
		group.HideSaving = candidate.HideSaving
		if group.PriceMultiplier == 0 {
			group.PriceMultiplier = candidate.PriceMultiplier
		}
		if group.SortOrder == 0 {
			group.SortOrder = candidate.SortOrder
		}
		group.Rows = candidate.Rows
		return
	}
	catalog.Groups = append(catalog.Groups, candidate)
}

func applyModelMarketPriceMultiplierDefaults(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	for i := range catalog.Groups {
		if catalog.Groups[i].PriceMultiplier == 0 {
			catalog.Groups[i].PriceMultiplier = 1
		}
	}
}

func applyModelMarketOurPriceCurrency(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	for i := range catalog.Groups {
		for j := range catalog.Groups[i].Rows {
			catalog.Groups[i].Rows[j].OurPrice = normalizeModelMarketOurPriceCurrency(catalog.Groups[i].Rows[j].OurPrice)
		}
	}
}

func applyModelMarketHiddenPriceColumnMigration(catalog *ModelMarketCatalog) {
	if catalog == nil {
		return
	}
	for i := range catalog.Groups {
		group := &catalog.Groups[i]
		if isAPIMartGPTImage2OfficialModel(group.ID) || isAPIMartGPTImage2OfficialModel(group.Title) {
			group.HideOfficialPrice = true
			group.HideSaving = true
			for j := range group.Rows {
				row := &group.Rows[j]
				if row.OfficialPrice != "" {
					row.OurPrice = row.OfficialPrice
				}
				row.OfficialPrice = ""
				row.Saving = ""
			}
			continue
		}
		if group.Category == ModelMarketCategoryVideo {
			group.HideOfficialPrice = true
			group.HideSaving = true
			for j := range group.Rows {
				group.Rows[j].OfficialPrice = ""
				group.Rows[j].Saving = ""
			}
			continue
		}
		if group.Category != ModelMarketCategoryChat {
			if modelMarketRowsAllOfficialPriceEmpty(group.Rows) {
				group.HideOfficialPrice = true
			}
			if modelMarketRowsAllSavingEmpty(group.Rows) {
				group.HideSaving = true
			}
		}
	}
}

func modelMarketRowsAllOfficialPriceEmpty(rows []ModelMarketPriceRow) bool {
	for _, row := range rows {
		if strings.TrimSpace(row.OfficialPrice) != "" {
			return false
		}
	}
	return true
}

func modelMarketRowsAllSavingEmpty(rows []ModelMarketPriceRow) bool {
	for _, row := range rows {
		if strings.TrimSpace(row.Saving) != "" {
			return false
		}
	}
	return true
}

func gptImage2ModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "gpt-image-2",
		Title:             "gpt-image-2",
		Category:          ModelMarketCategoryImage,
		Platform:          "openai",
		Description:       "按输出分辨率计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   1,
		SortOrder:         390,
		Enabled:           true,
		Rows:              gptImage2ModelMarketRows(),
	}
}

func gptImage2ModelMarketRows() []ModelMarketPriceRow {
	return []ModelMarketPriceRow{
		{ID: "1k", Spec: "1K", OurPrice: "¥0.04", SortOrder: 100, Enabled: true},
		{ID: "2k", Spec: "2K", OurPrice: "¥0.06", SortOrder: 200, Enabled: true},
		{ID: "4k", Spec: "4K", OurPrice: "¥0.1", SortOrder: 300, Enabled: true},
	}
}

func gptImage2OfficialModelMarketRows() []ModelMarketPriceRow {
	rows := make([]ModelMarketPriceRow, 0, len(apimartGPTImage2OfficialPriceRows)+1)
	rows = append(rows, ModelMarketPriceRow{
		ID:        "default",
		Spec:      "默认",
		OurPrice:  modelMarketOurPrice(apimartGPTImage2OfficialDefaultPrice),
		SortOrder: 100,
		Enabled:   true,
	})
	for i, row := range apimartGPTImage2OfficialPriceRows {
		rows = append(rows, ModelMarketPriceRow{
			ID:        apimartImagePriceKey(row.Size, row.Quality),
			Spec:      row.Size + " · " + modelMarketQualityLabel(row.Quality),
			OurPrice:  modelMarketOurPrice(row.Official),
			SortOrder: (i + 2) * 100,
			Enabled:   true,
		})
	}
	return rows
}

func gptImage2OfficialModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "gpt-image-2-official",
		Title:             "gpt-image-2-official",
		Category:          ModelMarketCategoryImage,
		Platform:          "openai",
		Description:       "按规格和质量档计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   1,
		SortOrder:         400,
		Enabled:           true,
		Rows:              gptImage2OfficialModelMarketRows(),
	}
}

func doubaoSeedanceImageModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "doubao-seedance-image",
		Title:             "Doubao Seedance 图像",
		Category:          ModelMarketCategoryImage,
		Platform:          "bytedance",
		Description:       "豆包 Seedance 4.x，按默认规格单次计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   1,
		SortOrder:         450,
		Enabled:           true,
		Rows:              doubaoSeedanceImageModelMarketRows(),
	}
}

func doubaoSeedanceImageModelMarketRows() []ModelMarketPriceRow {
	return []ModelMarketPriceRow{
		{ID: "doubao-seedance-4-0-default", Spec: "doubao-seedance-4-0 · 默认", OurPrice: modelMarketOurPrice(0.028), SortOrder: 100, Enabled: true},
		{ID: "doubao-seedance-4-5-default", Spec: "doubao-seedance-4-5 · 默认", OurPrice: modelMarketOurPrice(0.035), SortOrder: 200, Enabled: true},
	}
}

func doubaoSeedanceVideoModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "doubao-seedance-video",
		Title:             "Doubao Seedance 视频",
		Category:          ModelMarketCategoryVideo,
		Platform:          "bytedance",
		Description:       "豆包 Seedance 1.x/2.0，按模型变体和分辨率计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         900,
		Enabled:           true,
		Rows:              doubaoSeedanceVideoModelMarketRows(),
	}
}

func doubaoSeedanceVideoModelMarketRows() []ModelMarketPriceRow {
	return []ModelMarketPriceRow{
		{ID: "doubao-seedance-2-0-fast-480p-input", Spec: "doubao-seedance-2.0-fast · 480P-input", OurPrice: modelMarketOurPrice(0.0296) + "/秒", SortOrder: 100, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-480p", Spec: "doubao-seedance-2.0-fast · 480P", OurPrice: modelMarketOurPrice(0.0498) + "/秒", SortOrder: 200, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-720p-input", Spec: "doubao-seedance-2.0-fast · 720P-input", OurPrice: modelMarketOurPrice(0.0641) + "/秒", SortOrder: 300, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-720p", Spec: "doubao-seedance-2.0-fast · 720P", OurPrice: modelMarketOurPrice(0.107) + "/秒", SortOrder: 400, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-face-480p-input", Spec: "doubao-seedance-2.0-fast-face · 480P-input", OurPrice: modelMarketOurPrice(0.06) + "/秒", SortOrder: 500, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-face-480p", Spec: "doubao-seedance-2.0-fast-face · 480P", OurPrice: modelMarketOurPrice(0.1) + "/秒", SortOrder: 600, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-face-720p-input", Spec: "doubao-seedance-2.0-fast-face · 720P-input", OurPrice: modelMarketOurPrice(0.129) + "/秒", SortOrder: 700, Enabled: true},
		{ID: "doubao-seedance-2-0-fast-face-720p", Spec: "doubao-seedance-2.0-fast-face · 720P", OurPrice: modelMarketOurPrice(0.215) + "/秒", SortOrder: 800, Enabled: true},
		{ID: "doubao-seedance-2-0-480p-input", Spec: "doubao-seedance-2.0 · 480P-input", OurPrice: modelMarketOurPrice(0.05) + "/秒", SortOrder: 900, Enabled: true},
		{ID: "doubao-seedance-2-0-480p", Spec: "doubao-seedance-2.0 · 480P", OurPrice: modelMarketOurPrice(0.0825) + "/秒", SortOrder: 1000, Enabled: true},
		{ID: "doubao-seedance-2-0-720p-input", Spec: "doubao-seedance-2.0 · 720P-input", OurPrice: modelMarketOurPrice(0.1073) + "/秒", SortOrder: 1100, Enabled: true},
		{ID: "doubao-seedance-2-0-720p", Spec: "doubao-seedance-2.0 · 720P", OurPrice: modelMarketOurPrice(0.1775) + "/秒", SortOrder: 1200, Enabled: true},
		{ID: "doubao-seedance-2-0-1080p-input", Spec: "doubao-seedance-2.0 · 1080P-input", OurPrice: modelMarketOurPrice(0.2696) + "/秒", SortOrder: 1300, Enabled: true},
		{ID: "doubao-seedance-2-0-1080p", Spec: "doubao-seedance-2.0 · 1080P", OurPrice: modelMarketOurPrice(0.443) + "/秒", SortOrder: 1400, Enabled: true},
		{ID: "doubao-seedance-2-0-face-480p-input", Spec: "doubao-seedance-2.0-face · 480P-input", OurPrice: modelMarketOurPrice(0.075) + "/秒", SortOrder: 1500, Enabled: true},
		{ID: "doubao-seedance-2-0-face-480p", Spec: "doubao-seedance-2.0-face · 480P", OurPrice: modelMarketOurPrice(0.124) + "/秒", SortOrder: 1600, Enabled: true},
		{ID: "doubao-seedance-2-0-face-720p-input", Spec: "doubao-seedance-2.0-face · 720P-input", OurPrice: modelMarketOurPrice(0.161) + "/秒", SortOrder: 1700, Enabled: true},
		{ID: "doubao-seedance-2-0-face-720p", Spec: "doubao-seedance-2.0-face · 720P", OurPrice: modelMarketOurPrice(0.267) + "/秒", SortOrder: 1800, Enabled: true},
		{ID: "doubao-seedance-2-0-face-1080p-input", Spec: "doubao-seedance-2.0-face · 1080P-input", OurPrice: modelMarketOurPrice(0.375) + "/秒", SortOrder: 1900, Enabled: true},
		{ID: "doubao-seedance-2-0-face-1080p", Spec: "doubao-seedance-2.0-face · 1080P", OurPrice: modelMarketOurPrice(0.625) + "/秒", SortOrder: 2000, Enabled: true},
		{ID: "doubao-seedance-1-5-pro-480p", Spec: "doubao-seedance-1.5-pro · 480P", OurPrice: modelMarketOurPrice(0.0255) + "/秒", SortOrder: 2100, Enabled: true},
		{ID: "doubao-seedance-1-5-pro-720p", Spec: "doubao-seedance-1.5-pro · 720P", OurPrice: modelMarketOurPrice(0.055) + "/秒", SortOrder: 2200, Enabled: true},
		{ID: "doubao-seedance-1-5-pro-1080p", Spec: "doubao-seedance-1.5-pro · 1080P", OurPrice: modelMarketOurPrice(0.135) + "/秒", SortOrder: 2300, Enabled: true},
		{ID: "doubao-seedance-1-0-pro-fast-480p", Spec: "doubao-seedance-1.0-pro-fast · 480P", OurPrice: modelMarketOurPrice(0.011) + "/秒", SortOrder: 2400, Enabled: true},
		{ID: "doubao-seedance-1-0-pro-fast-720p", Spec: "doubao-seedance-1.0-pro-fast · 720P", OurPrice: modelMarketOurPrice(0.025) + "/秒", SortOrder: 2500, Enabled: true},
		{ID: "doubao-seedance-1-0-pro-fast-1080p", Spec: "doubao-seedance-1.0-pro-fast · 1080P", OurPrice: modelMarketOurPrice(0.052) + "/秒", SortOrder: 2600, Enabled: true},
		{ID: "doubao-seedance-1-0-pro-quality-480p", Spec: "doubao-seedance-1.0-pro-quality · 480P", OurPrice: modelMarketOurPrice(0.0255) + "/秒", SortOrder: 2700, Enabled: true},
		{ID: "doubao-seedance-1-0-pro-quality-720p", Spec: "doubao-seedance-1.0-pro-quality · 720P", OurPrice: modelMarketOurPrice(0.055) + "/秒", SortOrder: 2800, Enabled: true},
		{ID: "doubao-seedance-1-0-pro-quality-1080p", Spec: "doubao-seedance-1.0-pro-quality · 1080P", OurPrice: modelMarketOurPrice(0.13) + "/秒", SortOrder: 2900, Enabled: true},
	}
}

func DefaultVideoModelMarketModelIDs() []string {
	candidates := []ModelMarketGroup{
		klingV3OmniModelMarketGroup(),
		klingV26ModelMarketGroup(),
		wan27ModelMarketGroup(),
		veo31FastModelMarketGroup(),
		doubaoSeedanceVideoModelMarketGroup(),
	}
	ids := make([]string, 0, 64)
	seen := make(map[string]struct{})
	for _, group := range candidates {
		baseModel := strings.TrimSpace(group.Title)
		for _, row := range group.Rows {
			model := strings.TrimSpace(row.Model)
			if model == "" {
				model = strings.TrimSpace(row.ID)
			}
			if group.ID != "doubao-seedance-video" && baseModel != "" {
				model = baseModel
			}
			if model == "" {
				continue
			}
			if _, ok := seen[model]; ok {
				continue
			}
			seen[model] = struct{}{}
			ids = append(ids, model)
		}
	}
	sort.Strings(ids)
	return ids
}

func klingV3OmniModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "kling-v3-omni",
		Title:             "kling-v3-omni",
		Category:          ModelMarketCategoryVideo,
		Platform:          "video",
		Description:       "可灵 3.0 Omni，按能力规格计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         500,
		Enabled:           true,
		Rows: []ModelMarketPriceRow{
			{ID: "default", Spec: "默认", OurPrice: modelMarketOurPrice(0.084) + "/秒", SortOrder: 100, Enabled: true},
			{ID: "pro", Spec: "pro", OurPrice: modelMarketOurPrice(0.112) + "/秒", SortOrder: 200, Enabled: true},
			{ID: "sound", Spec: "sound", OurPrice: modelMarketOurPrice(0.112) + "/秒", SortOrder: 300, Enabled: true},
			{ID: "video", Spec: "video", OurPrice: modelMarketOurPrice(0.126) + "/秒", SortOrder: 400, Enabled: true},
			{ID: "pro-sound", Spec: "pro-sound", OurPrice: modelMarketOurPrice(0.14) + "/秒", SortOrder: 500, Enabled: true},
			{ID: "pro-video", Spec: "pro-video", OurPrice: modelMarketOurPrice(0.168) + "/秒", SortOrder: 600, Enabled: true},
			{ID: "4k", Spec: "4k", OurPrice: modelMarketOurPrice(0.5357) + "/秒", SortOrder: 700, Enabled: true},
			{ID: "4k-sound", Spec: "4k-sound", OurPrice: modelMarketOurPrice(0.5357) + "/秒", SortOrder: 800, Enabled: true},
		},
	}
}

func klingV26ModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "kling-v2-6",
		Title:             "kling-v2-6",
		Category:          ModelMarketCategoryVideo,
		Platform:          "video",
		Description:       "可灵 2.6，按默认和专业档计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         600,
		Enabled:           true,
		Rows: []ModelMarketPriceRow{
			{ID: "default", Spec: "默认", OurPrice: modelMarketOurPrice(0.046) + "/秒", SortOrder: 100, Enabled: true},
			{ID: "pro", Spec: "pro", OurPrice: modelMarketOurPrice(0.078125) + "/秒", SortOrder: 200, Enabled: true},
			{ID: "pro-sound", Spec: "pro-sound", OurPrice: modelMarketOurPrice(0.15625) + "/秒", SortOrder: 300, Enabled: true},
			{ID: "pro-sound-voice", Spec: "pro-sound-voice", OurPrice: modelMarketOurPrice(0.1875) + "/秒", SortOrder: 400, Enabled: true},
		},
	}
}

func wan27ModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "wan2-7",
		Title:             "wan2.7",
		Category:          ModelMarketCategoryVideo,
		Platform:          "video",
		Description:       "Wan 视频模型，按分辨率档计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         700,
		Enabled:           true,
		Rows: []ModelMarketPriceRow{
			{ID: "default", Spec: "默认", OurPrice: modelMarketOurPrice(0.083) + "/秒", SortOrder: 100, Enabled: true},
			{ID: "1080p", Spec: "1080P", OurPrice: modelMarketOurPrice(0.137) + "/秒", SortOrder: 200, Enabled: true},
		},
	}
}

func veo31FastModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "veo3-1-fast",
		Title:             "veo3.1-fast",
		Category:          ModelMarketCategoryVideo,
		Platform:          "video",
		Description:       "Google Veo fast 档，按视频规格计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         800,
		Enabled:           true,
		Rows: []ModelMarketPriceRow{
			{ID: "default", Spec: "默认", OurPrice: modelMarketOurPrice(0.175) + "/次", SortOrder: 100, Enabled: true},
			{ID: "extend", Spec: "extend", OurPrice: modelMarketOurPrice(0.175) + "/次", SortOrder: 200, Enabled: true},
			{ID: "4k", Spec: "4K", OurPrice: modelMarketOurPrice(0.8) + "/次", SortOrder: 300, Enabled: true},
			{ID: "extend-4k", Spec: "EXTEND-4K", OurPrice: modelMarketOurPrice(0.8) + "/次", SortOrder: 400, Enabled: true},
		},
	}
}

func doubaoSeedanceMiniModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "group-1783505248249",
		Title:             "Doubao-Seedance-2.0-mini",
		Category:          ModelMarketCategoryVideo,
		Platform:          "bytedance",
		Description:       "豆包 Seedance 2.0 Mini，按分辨率和输入规格计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         950,
		Enabled:           true,
		Rows: []ModelMarketPriceRow{
			{ID: "row-1783505313753", Spec: "480P-input", OurPrice: modelMarketOurPrice(0.01381) + "/秒", SortOrder: 100, Enabled: true},
			{ID: "row-1783505307724", Spec: "480P", OurPrice: modelMarketOurPrice(0.022689) + "/秒", SortOrder: 200, Enabled: true},
			{ID: "row-1783505307543", Spec: "720P-input", OurPrice: modelMarketOurPrice(0.0297) + "/秒", SortOrder: 300, Enabled: true},
			{ID: "row-1783505306521", Spec: "720P", OurPrice: modelMarketOurPrice(0.048793) + "/秒", SortOrder: 400, Enabled: true},
		},
	}
}

const (
	seedanceSpecialReferenceDescription = "表内价格为每秒参考价（积分/秒），不代表最终扣费。"
	seedance25SpecialFeatures           = " · 支持素材引用 · 不返回官方结果链接"
)

func seedanceSpecialMarketPrice(cost, multiplier string) string {
	return decimal.RequireFromString(cost).Mul(decimal.RequireFromString(multiplier)).String() + " 积分/秒"
}

func applySeedanceSpecialQuotes(catalog *ModelMarketCatalog, multiplier string, migrate bool) {
	for _, reference := range append(seedanceSpecialEditions(), seedance25SpecialMarketGroup()) {
		legacyDescription := "按秒计费"
		if reference.ID == "seedance-2-5-special" {
			legacyDescription += seedance25SpecialFeatures
		}
		for i := range catalog.Groups {
			group := &catalog.Groups[i]
			if group.ID != reference.ID || group.Category != reference.Category {
				continue
			}
			if migrate && group.Description == legacyDescription {
				group.Description = reference.Description
			}
			for _, shipped := range reference.Rows {
				row := seedanceQuoteRow(group.Rows, shipped, false)
				if row == nil || row.OfficialPrice != shipped.OfficialPrice {
					continue
				}
				cost := strings.TrimSuffix(shipped.OfficialPrice, " 积分/秒")
				// v29 materialized the old 1.3 quote; v28 stored placeholders.
				if row.OurPrice == shipped.OurPrice || (migrate && (row.OurPrice == seedanceSpecialMarketPrice(cost, "1.3") || (catalog.Version < 29 && row.OurPrice == "待定"))) {
					row.OurPrice = seedanceSpecialMarketPrice(cost, multiplier)
				}
			}
		}
	}
}

func seedance25SpecialMarketGroup() ModelMarketGroup {
	group := ModelMarketGroup{
		ID: "seedance-2-5-special", Title: "Doubao Seedance 2.5 特价版", Category: ModelMarketCategoryVideo,
		Platform: "bytedance", Description: seedanceSpecialReferenceDescription + seedance25SpecialFeatures, HideSaving: true,
		PriceMultiplier: 1, SortOrder: 910, Enabled: true,
	}
	for i, spec := range []struct{ id, label, model, credits string }{
		{"flash-720p", "Flash · 720p · 无参考视频", "sd_2_5_flash_special", "0.35"},
		{"flash-720p-ref", "Flash · 720p · 有参考视频", "sd_2_5_flash_special", "1.4"},
		{"v1-720p", "V1 · 720p · 无参考视频", "sd_2_5_special_v1", "0.6"},
		{"v1-720p-ref", "V1 · 720p · 有参考视频", "sd_2_5_special_v1", "2.4"},
		{"v1-1080p", "V1 · 1080p · 无参考视频", "sd_2_5_special_v1", "0.7"},
		{"v1-1080p-ref", "V1 · 1080p · 有参考视频", "sd_2_5_special_v1", "2.6"},
	} {
		group.Rows = append(group.Rows, ModelMarketPriceRow{ID: spec.id, Spec: spec.label, Note: spec.model,
			OfficialPrice: spec.credits + " 积分/秒", OurPrice: seedanceSpecialMarketPrice(spec.credits, DefaultSeedanceMultiplier), SortOrder: (i + 1) * 100, Enabled: true})
	}
	return group
}

func seedanceSpecialEditions() []ModelMarketGroup {
	group := func(id, title string, order int) ModelMarketGroup {
		return ModelMarketGroup{ID: id, Title: title, Category: ModelMarketCategoryVideo, Platform: "bytedance", Description: seedanceSpecialReferenceDescription, HideOfficialPrice: true, HideSaving: true, PriceMultiplier: 1, SortOrder: order, Enabled: true}
	}
	relay := group("seedance-2-5-relay-special", "Doubao Seedance 2.5 官转特价版", 920)
	v20 := group("seedance-2-0-special", "Doubao Seedance 2.0 特价版", 930)
	addPair := func(g *ModelMarketGroup, variant, model, resolution, without, with string) {
		for i, credits := range []string{without, with} {
			ref := []string{"无参考视频", "有参考视频"}[i]
			id := model + "-" + resolution
			if i == 1 {
				id += "-ref"
			}
			g.Rows = append(g.Rows, ModelMarketPriceRow{ID: normalizeModelMarketID(id), Spec: variant + " · " + resolution + " · " + ref, Note: model, OfficialPrice: credits + " 积分/秒", OurPrice: seedanceSpecialMarketPrice(credits, DefaultSeedanceMultiplier), SortOrder: (len(g.Rows) + 1) * 100, Enabled: true})
		}
	}
	addPair(&relay, "官转", "sd_2.5_ORelay_special", "720p", "0.6", "2.4")
	addPair(&relay, "官转", "sd_2.5_ORelay_special", "1080p", "0.7", "2.6")
	addPair(&v20, "标准", "sd_2.0_special", "720p", "0.4", "1.17")
	addPair(&v20, "标准", "sd_2.0_special", "1080p", "0.5", "1.2")
	addPair(&v20, "标准", "sd_2.0_special", "2K", "0.6", "1.23")
	addPair(&v20, "标准", "sd_2.0_special", "4K", "0.6", "1.25")
	addPair(&v20, "Fast", "sd_2.0_fast_special", "720p", "0.2", "0.45")
	addPair(&v20, "Mini", "sd_2.0_mini_special", "720p", "0.1", "0.25")
	return []ModelMarketGroup{relay, v20}
}

func doubaoSeedance25ModelMarketGroup() ModelMarketGroup {
	return ModelMarketGroup{
		ID:                "seedance-2-5",
		Title:             "Doubao Seedance 2.5",
		Category:          ModelMarketCategoryVideo,
		Platform:          "bytedance",
		Description:       "豆包 Seedance 2.5，按分辨率和输入规格计费",
		HideOfficialPrice: true,
		HideSaving:        true,
		PriceMultiplier:   modelMarketVideoPriceMultiplier,
		SortOrder:         1000,
		Enabled:           true,
		Rows: []ModelMarketPriceRow{
			{ID: "row-1786974751659", Spec: "480P-input", OurPrice: modelMarketOurPrice(0.072) + "/秒", SortOrder: 100, Enabled: true},
			{ID: "row-1786974751489", Spec: "480P", OurPrice: modelMarketOurPrice(0.1201) + "/秒", SortOrder: 200, Enabled: true},
			{ID: "row-1786974751152", Spec: "720P-input", OurPrice: modelMarketOurPrice(0.162) + "/秒", SortOrder: 300, Enabled: true},
			{ID: "row-1786974750959", Spec: "720P", OurPrice: modelMarketOurPrice(0.27) + "/秒", SortOrder: 400, Enabled: true},
			{ID: "row-1786974750779", Spec: "1080P-input", OurPrice: modelMarketOurPrice(0.399) + "/秒", SortOrder: 500, Enabled: true},
			{ID: "row-1786974745545", Spec: "1080P", OurPrice: modelMarketOurPrice(0.66825) + "/秒", SortOrder: 600, Enabled: true},
		},
	}
}

func modelMarketQualityLabel(quality string) string {
	switch normalizeAPIMartImageQuality(quality) {
	case "low":
		return "低"
	case "medium":
		return "中"
	case "high":
		return "高"
	default:
		return "自动"
	}
}

func modelMarketOurPrice(value float64) string {
	formatted := strconv.FormatFloat(value, 'f', 8, 64)
	formatted = strings.TrimRight(strings.TrimRight(formatted, "0"), ".")
	return "¥" + formatted
}

func DefaultModelMarketCatalog() *ModelMarketCatalog {
	catalog := &ModelMarketCatalog{
		Version: modelMarketCatalogVersion,
		Groups: []ModelMarketGroup{
			{
				ID:              "chatgpt",
				Title:           "ChatGPT",
				Category:        ModelMarketCategoryChat,
				Platform:        "openai",
				Description:     "OpenAI 推理与编码模型",
				PriceMultiplier: 1,
				SortOrder:       100,
				Enabled:         true,
				Rows: []ModelMarketPriceRow{
					{ID: "gpt-5-5", Model: "gpt-5.5", InputPrice: "$2.5/M tokens", OutputPrice: "$15/M tokens", OurPrice: "¥5/M 输入 · ¥30/M 输出", SortOrder: 100, Enabled: true},
					{ID: "gpt-5-4", Model: "gpt-5.4", InputPrice: "$2.5/M tokens", OutputPrice: "$15/M tokens", OurPrice: "¥2.5/M 输入 · ¥15/M 输出", SortOrder: 200, Enabled: true},
					{ID: "gpt-5-4-mini", Model: "gpt-5.4-mini", InputPrice: "$0.75/M tokens", OutputPrice: "$4.5/M tokens", OurPrice: "¥0.75/M 输入 · ¥4.5/M 输出", SortOrder: 300, Enabled: true},
				},
			},
			{
				ID:              "gemini",
				Title:           "Gemini",
				Category:        ModelMarketCategoryChat,
				Platform:        "gemini",
				Description:     "Gemini 多模态与长上下文模型",
				PriceMultiplier: 1,
				SortOrder:       200,
				Enabled:         true,
				Rows: []ModelMarketPriceRow{
					{ID: "gemini-3-1-pro", Model: "gemini-3.1-pro", InputPrice: "$2/M tokens", OutputPrice: "$12/M tokens", OurPrice: "¥2/M 输入 · ¥12/M 输出", SortOrder: 100, Enabled: true},
					{ID: "gemini-3-1-flash", Model: "gemini-3.1-flash", InputPrice: "$0.5/M tokens", OutputPrice: "$3/M tokens", OurPrice: "¥0.5/M 输入 · ¥3/M 输出", SortOrder: 200, Enabled: true},
					{ID: "gemini-3-1-flash-lite", Model: "gemini-3.1-flash-lite", InputPrice: "$0.1/M tokens", OutputPrice: "$0.4/M tokens", OurPrice: "¥0.1/M 输入 · ¥0.4/M 输出", SortOrder: 300, Enabled: true},
				},
			},
			{
				ID:              "claude",
				Title:           "Claude",
				Category:        ModelMarketCategoryChat,
				Platform:        "anthropic",
				Description:     "Claude 长上下文与编码模型",
				PriceMultiplier: 1,
				SortOrder:       300,
				Enabled:         true,
				Rows: []ModelMarketPriceRow{
					{ID: "claude-opus-4-8", Model: "claude-opus-4.8", InputPrice: "$5/M tokens", OutputPrice: "$25/M tokens", OurPrice: "¥5/M 输入 · ¥25/M 输出", SortOrder: 100, Enabled: true},
					{ID: "claude-sonnet-4-6", Model: "claude-sonnet-4.6", InputPrice: "$3/M tokens", OutputPrice: "$15/M tokens", OurPrice: "¥3/M 输入 · ¥15/M 输出", SortOrder: 200, Enabled: true},
					{ID: "claude-haiku-4-5", Model: "claude-haiku-4.5", InputPrice: "$1/M tokens", OutputPrice: "$5/M tokens", OurPrice: "¥1/M 输入 · ¥5/M 输出", SortOrder: 300, Enabled: true},
				},
			},
			{
				ID:                "gpt-image-2",
				Title:             "gpt-image-2",
				Category:          ModelMarketCategoryImage,
				Platform:          "openai",
				Description:       "按输出分辨率计费",
				HideOfficialPrice: true,
				HideSaving:        true,
				PriceMultiplier:   1,
				SortOrder:         390,
				Enabled:           true,
				Rows:              gptImage2ModelMarketRows(),
			},
			gptImage2OfficialModelMarketGroup(),
			doubaoSeedanceImageModelMarketGroup(),
			klingV3OmniModelMarketGroup(),
			klingV26ModelMarketGroup(),
			wan27ModelMarketGroup(),
			veo31FastModelMarketGroup(),
			doubaoSeedanceVideoModelMarketGroup(),
			seedance25SpecialMarketGroup(),
			doubaoSeedanceMiniModelMarketGroup(),
			doubaoSeedance25ModelMarketGroup(),
		},
	}
	catalog.Groups = append(catalog.Groups, seedanceSpecialEditions()...)
	sortModelMarketGroups(catalog.Groups)
	applySeedanceTokenModelMarketPricingMigration(catalog)
	removeLegacySeedanceMarketPrices(catalog)
	ensureSeedance4KPrices(catalog)
	applySeedanceFastMiniDiscounts(catalog, true)
	applySeedance25MarketDiscount(catalog)
	applySeedanceRetailTokenQuotes(catalog, decimal.RequireFromString(DefaultSeedanceMultiplier), true)
	return catalog
}
