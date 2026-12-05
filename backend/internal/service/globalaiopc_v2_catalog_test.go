package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func defaultTestV2Multiplier() (string, error) { return DefaultSeedanceMultiplier, nil }

func v2CatalogTestAccount() *Account {
	return &Account{ID: 21, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://mock.example/kyyReactApiServer/v2", "api_key": "fake-local"}, Extra: map[string]any{GlobalAIOPCV2EnabledExtraKey: true}}
}
func v2MockResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
}
func TestGlobalAIOPCV2CatalogPaginationMatchingAndRules(t *testing.T) {
	a := v2CatalogTestAccount()
	row := func(sku, alias, unit, display string) map[string]any {
		return map[string]any{"billingSkuKey": sku, "modelType": "VIDEO", "modelAlias": alias, "priceDisplay": display, "billingType": unit, "configured": true, "price": map[string]any{"status": 1, "unitPrice": 3, "inputTokenPrice": 59.5, "outputTokenPrice": 59.5}}
	}
	child := func(key, name string, rows ...map[string]any) map[string]any {
		return map[string]any{"modelKey": key, "modelName": name, "billingSkus": rows}
	}
	group := func(kind string, models ...map[string]any) map[string]any {
		return map[string]any{"serviceType": kind, "models": models}
	}
	page := func(n int, groups ...map[string]any) *http.Response {
		v, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]any{"current": n, "pages": 2, "total": 3, "records": groups}})
		return v2MockResponse(200, string(v))
	}
	responses := []*http.Response{page(1, group("video_gen", map[string]any{"modelKey": "Future-MixedCase", "children": []any{child("sub1", "无参考视频", row("s480", "480p", "TIME_TOKEN_BASED", "8.5折"), row("s720", "720p", "TIME_TOKEN_BASED", "8.5折")), child("sub2", "有参考视频", row("sref", "720p", "TIME_BASED", "3积分"))}})), page(2, group("voice_clone", child("Audio", "声音", row("no", "", "CALL_BASED", "1积分"))), group("video_gen", child("Future-Call", "按次", row("scall", "", "CALL_BASED", "3积分"))))}
	upstream := &queuedHTTPUpstreamStub{responses: responses, onCall: func(req *http.Request, s *queuedHTTPUpstreamStub) {
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "/kyyReactApiServer"+v2PriceTreePath, req.URL.Path)
		require.Equal(t, "Bearer fake-local", req.Header.Get("Authorization"))
		require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
		var params map[string]any
		require.NoError(t, json.Unmarshal(s.requestBodies[len(s.requestBodies)-1], &params))
		require.Equal(t, "video_gen", params["modelType"])
		require.Equal(t, float64(s.callCount), params["page"])
		require.Equal(t, float64(1), params["status"])
	}}
	svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
	skus, e := svc.FetchGlobalAIOPCV2Catalog(context.Background(), a)
	require.NoError(t, e)
	require.Len(t, skus, 4)
	require.Equal(t, 2, upstream.callCount)
	for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, skus) {
		a.Extra[k] = v
	}
	for _, s := range skus {
		r := GlobalAIOPCV2Rule{SKU: s.SKU, SKURevision: s.Revision, Mode: "cost_multiplier", CreditRate: "0.10000001", MaxCredits: "10", CostMultiplier: "2", Confirmed: true}
		if s.OfficialDiscountEligible {
			r.Mode = "official_discount"
			r.CostMultiplier = ""
			r.CustomerDiscount = "0.9"
			r.PurchaseDiscount = "0.85"
		}
		update, e := NewGlobalAIOPCV2RuleUpdate(a, r, defaultTestV2Multiplier)
		require.NoError(t, e)
		for k, v := range update {
			a.Extra[k] = v
		}
	}
	for _, tc := range []struct{ request, sku, amount string }{{`{"model":"Future-MixedCase","resolution":"720p"}`, "s720", "0.10588236"}, {`{"model":"Future-MixedCase","resolution":"720p","reference_images":["a"],"reference_videos":["b"]}`, "sref", "0.20000002"}, {`{"model":"Future-Call"}`, "scall", "0.20000002"}} {
		p, e := QuoteGlobalAIOPCV2(a, []byte(tc.request), defaultTestV2Multiplier)
		require.NoError(t, e)
		require.Equal(t, tc.sku, p.SKU)
		require.True(t, p.MatchesAccount(a))
		actual, e := p.Charge("1")
		require.NoError(t, e)
		require.Equal(t, tc.amount, actual)
		zero, e := p.Charge("0")
		require.NoError(t, e)
		require.Equal(t, "0.00000000", zero)
		_, e = p.Charge("10.01")
		require.Error(t, e)
	}
	for _, bad := range []string{`{"model":"Future-MixedCase"}`, `{"model":"Future-MixedCase","resolution":"4k"}`, `{"model":"future-mixedcase"}`, `{"model":"Audio"}`, `{"model":"Future-Call","model":"Future-Call"}`, `{"model":"Future-MixedCase","reference_videos":"bad"}`} {
		_, e := QuoteGlobalAIOPCV2(a, []byte(bad), defaultTestV2Multiplier)
		require.Error(t, e, bad)
	}
	p, e := QuoteGlobalAIOPCV2(a, []byte(`{"model":"Future-Call"}`), defaultTestV2Multiplier)
	require.NoError(t, e)
	skus[2].Revision = "updated"
	for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, skus) {
		a.Extra[k] = v
	}
	_, e = QuoteGlobalAIOPCV2(a, []byte(`{"model":"Future-Call"}`), defaultTestV2Multiplier)
	require.Error(t, e)
	a.Credentials["api_key"] = "fake-rotated"
	require.False(t, p.MatchesAccount(a))
	c, e := ReadGlobalAIOPCV2Catalog(a, defaultTestV2Multiplier)
	require.NoError(t, e)
	require.Empty(t, c.SKUs)
}
func TestGlobalAIOPCV2FastSpecialReferencePricing(t *testing.T) {
	const model = "sd_2.0_fast_special"
	const noRefSKU = "sku.mc.sd2_f_spec_nvid.resolution_720p"
	const refSKU = "sku.mc.sd2_f_spec_vid.resolution_720p"
	const raw = `{"modelKey":"sd_2.0_fast_special","children":[
		{"modelKey":"sd2_f_spec_nvid","modelName":"不包含参考视频","billingSkus":[{"billingSkuKey":"sku.mc.sd2_f_spec_nvid.resolution_720p","modelAlias":"720p","billingType":"TIME_BASED","price":{"unitPrice":0.2}}]},
		{"modelKey":"sd2_f_spec_vid","modelName":"包含参考视频","billingSkus":[{"billingSkuKey":"sku.mc.sd2_f_spec_vid.resolution_720p","modelAlias":"720p","billingType":"TIME_BASED","price":{"unitPrice":0.45}}]}]}`
	var tree v2TreeModel
	require.NoError(t, json.Unmarshal([]byte(raw), &tree))
	a := v2CatalogTestAccount()
	// Simulate sellable upstream rows; the redacted sample has no status fields.
	for _, child := range tree.Children {
		child.BillingSKUs[0].Configured = true
		child.BillingSKUs[0].Price.Status = 1
	}
	var rows []GlobalAIOPCV2SKU
	require.NoError(t, v2WalkModel(v2AccountIdentity(a), tree, tree, nil, map[string]bool{}, &rows, 0))
	require.Len(t, rows, 2)
	for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, rows) {
		a.Extra[k] = v
	}
	for _, row := range rows {
		require.Equal(t, "720p", row.Resolution)
		require.NotNil(t, row.HasReferenceVideo)
		rule := GlobalAIOPCV2Rule{SKU: row.SKU, SKURevision: row.Revision, Mode: "cost_multiplier", CreditRate: "1", MaxCredits: "10", CostMultiplier: DefaultSeedanceMultiplier, Confirmed: true}
		update, err := NewGlobalAIOPCV2RuleUpdate(a, rule, defaultTestV2Multiplier)
		require.NoError(t, err)
		for k, v := range update {
			a.Extra[k] = v
		}
	}
	for _, tc := range []struct {
		refs       []string
		sku, price string
	}{{nil, noRefSKU, "0.2"}, {[]string{"https://example.invalid/video.mp4"}, refSKU, "0.45"}} {
		fields := map[string]any{"model": model, "duration": 4, "resolution": "720p"}
		if tc.refs != nil {
			fields["reference_videos"] = tc.refs
		}
		body, err := json.Marshal(fields)
		require.NoError(t, err)
		p, err := QuoteGlobalAIOPCV2(a, body, defaultTestV2Multiplier)
		require.NoError(t, err)
		require.Equal(t, tc.sku, p.SKU)
		for _, row := range rows {
			if row.SKU == tc.sku {
				require.Equal(t, tc.price, row.UnitPrice)
			}
		}
	}
	// Unrecognized labels must not be inferred from child IDs or rates.
	for i := range tree.Children {
		tree.Children[i].ModelName = "未指定"
	}
	rows = nil
	require.NoError(t, v2WalkModel(v2AccountIdentity(a), tree, tree, nil, map[string]bool{}, &rows, 0))
	for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, rows) {
		a.Extra[k] = v
	}
	_, err := QuoteGlobalAIOPCV2(a, []byte(`{"model":"sd_2.0_fast_special","resolution":"720p"}`), defaultTestV2Multiplier)
	require.ErrorContains(t, err, "does not uniquely match")
}

func TestGlobalAIOPCV2SeedanceSpecialNewSnapshots(t *testing.T) {
	for _, model := range []string{"sd_2.0_special", "sd_2.0_fast_special", "sd_2.0_mini_special", "sd_2.5_flash_special", "sd_2.5_special_v1", "sd_2.5_ORelay_special"} {
		t.Run(model, func(t *testing.T) {
			a := v2CatalogTestAccount()
			sku := GlobalAIOPCV2SKU{SKU: "s", ModelKey: model, BillingUnit: "TIME_BASED", Resolution: "720p", UnitPrice: "9", Revision: "v1", Configured: true}
			for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{sku}) {
				a.Extra[k] = v
			}
			body, err := json.Marshal(map[string]string{"model": model, "resolution": "720p"})
			require.NoError(t, err)
			_, err = QuoteGlobalAIOPCV2(a, body, defaultTestV2Multiplier)
			require.Error(t, err, "newly synced SKU must not go on sale")
			legacy := GlobalAIOPCV2Rule{SKU: "s", SKURevision: "v1", Mode: "cost_multiplier", CreditRate: "1", CostMultiplier: "1.30", MaxCredits: "10", Confirmed: true}
			old, err := legacy.snapshot(a, sku)
			require.NoError(t, err)
			a.Extra[v2RuleKey(sku.SKU)] = legacy // stored before the policy change
			p, err := QuoteGlobalAIOPCV2(a, body, defaultTestV2Multiplier)
			require.NoError(t, err)
			catalog, err := ReadGlobalAIOPCV2Catalog(a, defaultTestV2Multiplier)
			require.NoError(t, err)
			rule := catalog.Rules[sku.SKU]
			require.Equal(t, "1.15", catalog.SKUs[0].FixedCostMultiplier)
			require.Equal(t, p.CostMultiplier, rule.CostMultiplier)
			_, err = NewGlobalAIOPCV2RuleUpdate(a, legacy, defaultTestV2Multiplier)
			require.Error(t, err, "admin writes must not appear to change fixed pricing")
			_, err = NewGlobalAIOPCV2RuleUpdate(a, rule, defaultTestV2Multiplier)
			require.NoError(t, err)
			for _, tc := range []struct {
				p             GlobalAIOPCV2PriceSnapshot
				credits, want string
			}{{old, "1.4", "1.82000000"}, {p, "1.4", "1.61000000"}, {p, "10", "11.50000000"}, {p, "0", "0.00000000"}} {
				got, err := tc.p.Charge(tc.credits)
				require.NoError(t, err)
				require.Equal(t, tc.want, got)
			}
			_, err = p.Charge("10.00000001")
			require.Error(t, err)
			for _, change := range []func(*GlobalAIOPCV2Rule){func(r *GlobalAIOPCV2Rule) { r.Confirmed = false }, func(r *GlobalAIOPCV2Rule) { r.SKURevision = "old" }, func(r *GlobalAIOPCV2Rule) { r.MaxCredits = "0" }} {
				r := legacy
				change(&r)
				a.Extra[v2RuleKey(sku.SKU)] = r
				_, err = QuoteGlobalAIOPCV2(a, body, defaultTestV2Multiplier)
				require.Error(t, err)
			}
		})
	}
}

func TestGlobalAIOPCV2PerSecondQuote(t *testing.T) {
	a := v2CatalogTestAccount()
	s := GlobalAIOPCV2SKU{SKU: "auto", ModelKey: "sd_2.0_fast_special", BillingUnit: "TIME_BASED", UnitPrice: "0.3500", PriceDisplay: "　0.35 \t积分 / 秒\n", Configured: true, Revision: "v1"}
	maps.Copy(a.Extra, NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{s}))
	r := GlobalAIOPCV2Rule{SKU: s.SKU, SKURevision: s.Revision, Mode: "cost_multiplier", CreditRate: "1", CostMultiplier: DefaultSeedanceMultiplier, Confirmed: true}
	quote := func(extraFields string) (GlobalAIOPCV2PriceSnapshot, error) {
		return QuoteGlobalAIOPCV2(a, []byte(`{"model":"sd_2.0_fast_special"`+extraFields+`}`), defaultTestV2Multiplier)
	}
	_, err := quote("")
	require.ErrorContains(t, err, "not confirmed")
	update, err := NewGlobalAIOPCV2RuleUpdate(a, r, defaultTestV2Multiplier)
	require.NoError(t, err)
	maps.Copy(a.Extra, update)
	p, err := quote(`,"duration":15`)
	require.NoError(t, err)
	require.Equal(t, "5.25", p.MaxCredits)
	for _, raw := range []string{"", `,"duration":null`, `,"duration":"4"`, `,"duration":true`, `,"duration":[]`, `,"duration":{}`, `,"duration":-1`, `,"duration":0`, `,"duration":16`, `,"duration":4.0`, `,"duration":4e0`, `,"duration":999999999999999999999`} {
		_, err := quote(raw)
		require.ErrorContains(t, err, "duration", raw)
	}
	_, err = quote(`,"duration":4,"dur\u0061tion":4`)
	require.ErrorContains(t, err, "duplicate")

	r.MaxCredits = "1.40000000"
	update, err = NewGlobalAIOPCV2RuleUpdate(a, r, defaultTestV2Multiplier)
	require.NoError(t, err)
	maps.Copy(a.Extra, update)
	p, err = quote(`,"duration":4`)
	require.NoError(t, err)
	require.Equal(t, "1.4", p.MaxCredits)
	amount, err := p.ReserveAmount()
	require.NoError(t, err)
	require.Equal(t, "1.61000000", amount)
	p, err = quote(`,"duration":1`)
	require.NoError(t, err)
	require.Equal(t, "0.35", p.MaxCredits)
	_, err = p.Charge("0.35000001")
	require.Error(t, err)
	_, err = quote(`,"duration":5`)
	require.ErrorContains(t, err, "cap")
	catalog, err := ReadGlobalAIOPCV2Catalog(a, defaultTestV2Multiplier)
	require.NoError(t, err)
	require.Equal(t, r, catalog.Rules[s.SKU])
	require.Equal(t, "5.25", catalog.SKUs[0].AutoMaxCredits)
	require.Equal(t, r, a.Extra[v2RuleKey(s.SKU)])

	s.Revision = "v2"
	maps.Copy(a.Extra, NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{s}))
	_, err = quote("")
	require.ErrorContains(t, err, "not confirmed")
	amount, err = p.ReserveAmount()
	require.NoError(t, err)
	require.Equal(t, "0.40250000", amount, "previously frozen quote is independent of refresh")
	other := s
	other.SKU = "other"
	maps.Copy(a.Extra, NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{s, other}))
	_, err = quote(`,"duration":1`)
	require.ErrorContains(t, err, "uniquely match")
}

func TestGlobalAIOPCV2PerSecondManualFallback(t *testing.T) {
	base := GlobalAIOPCV2SKU{SKU: "s", ModelKey: "sd_2.5_special_v1", BillingUnit: "TIME_BASED", UnitPrice: "0.45", PriceDisplay: "0.45积分/秒", Configured: true, Revision: "v1"}
	for _, tc := range []struct{ name, display, unit, model, billing string }{
		{"no display", "", "0.45", base.ModelKey, base.BillingUnit},
		{"no dimension", "0.45积分", "0.45", base.ModelKey, base.BillingUnit},
		{"extra terms", "0.45积分/秒 起", "0.45", base.ModelKey, base.BillingUnit},
		{"split decimal", "0.4 5积分/秒", "0.45", base.ModelKey, base.BillingUnit},
		{"zero rate", "0积分/秒", "0", base.ModelKey, base.BillingUnit},
		{"exponent", "45e-2积分/秒", "0.45", base.ModelKey, base.BillingUnit},
		{"precision", "0.450000001积分/秒", "0.45", base.ModelKey, base.BillingUnit},
		{"conflict", "0.44积分/秒", "0.45", base.ModelKey, base.BillingUnit},
		{"missing unit price", base.PriceDisplay, "", base.ModelKey, base.BillingUnit},
		{"invalid unit price", base.PriceDisplay, "-1", base.ModelKey, base.BillingUnit},
		{"other model", base.PriceDisplay, base.UnitPrice, "sd_future_special", base.BillingUnit},
		{"token settlement", base.PriceDisplay, base.UnitPrice, base.ModelKey, "TIME_TOKEN_BASED"},
		{"per call", base.PriceDisplay, base.UnitPrice, base.ModelKey, "CALL_BASED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := v2CatalogTestAccount()
			s := base
			s.PriceDisplay, s.UnitPrice, s.ModelKey, s.BillingUnit = tc.display, tc.unit, tc.model, tc.billing
			maps.Copy(a.Extra, NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{s}))
			catalog, err := ReadGlobalAIOPCV2Catalog(a, defaultTestV2Multiplier)
			require.NoError(t, err)
			require.Empty(t, catalog.SKUs[0].AutoMaxCredits)
			r := GlobalAIOPCV2Rule{SKU: s.SKU, SKURevision: s.Revision, Mode: "cost_multiplier", CreditRate: "1", CostMultiplier: DefaultSeedanceMultiplier, Confirmed: true}
			_, err = NewGlobalAIOPCV2RuleUpdate(a, r, defaultTestV2Multiplier)
			require.Error(t, err)
			r.MaxCredits = "12"
			update, err := NewGlobalAIOPCV2RuleUpdate(a, r, defaultTestV2Multiplier)
			require.NoError(t, err)
			maps.Copy(a.Extra, update)
			p, err := QuoteGlobalAIOPCV2(a, []byte(`{"model":"`+s.ModelKey+`"}`), defaultTestV2Multiplier)
			require.NoError(t, err)
			require.Equal(t, "12", p.MaxCredits)
		})
	}
	base.Configured = false
	require.Empty(t, base.suggestedMaxCredits())
}

func TestGlobalAIOPCV2PerSecondPrecision(t *testing.T) {
	a := v2CatalogTestAccount()
	s := GlobalAIOPCV2SKU{SKU: "s", ModelKey: "sd_2.0_special", BillingUnit: "TIME_BASED", Configured: true, Revision: "v"}
	r := GlobalAIOPCV2Rule{SKU: s.SKU, SKURevision: s.Revision, Mode: "cost_multiplier", CreditRate: "1", CostMultiplier: "1", Confirmed: true}
	policy := func() (string, error) { return "1", nil }
	for _, tc := range []struct{ rate, suggestion, manualCap, oneSecond string }{
		{"0.00000001", "0.00000015", "", "0.00000001"},
		{"66666666666.66666666", "999999999999.9999999", "", "66666666666.66666666"},
		{"66666666666.66666667", "", "999999999999.99999999", "66666666666.66666667"},
	} {
		s.UnitPrice, s.PriceDisplay = tc.rate, tc.rate+"积分/秒"
		maps.Copy(a.Extra, NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{s}))
		require.Equal(t, tc.suggestion, s.suggestedMaxCredits())
		r.MaxCredits = tc.manualCap
		update, err := NewGlobalAIOPCV2RuleUpdate(a, r, policy)
		require.NoError(t, err)
		maps.Copy(a.Extra, update)
		p, err := QuoteGlobalAIOPCV2(a, []byte(`{"model":"sd_2.0_special","duration":1}`), policy)
		require.NoError(t, err)
		require.Equal(t, tc.oneSecond, p.MaxCredits)
		p, err = QuoteGlobalAIOPCV2(a, []byte(`{"model":"sd_2.0_special","duration":15}`), policy)
		if tc.suggestion == "" {
			require.Error(t, err, "out-of-range cost is not rounded or sent to manual fallback")
		} else {
			require.NoError(t, err)
			require.Equal(t, tc.suggestion, p.MaxCredits)
		}
	}
}

func TestGlobalAIOPCV2CatalogTokenRateAndExplicitResolution(t *testing.T) {
	a := v2CatalogTestAccount()
	row := v2TreeSKU{Configured: true, BillingType: "TIME_TOKEN_BASED", BillingSKUKey: "token-rate", ModelAlias: "768p", Price: v2TreePrice{Status: 1, InputTokenPrice: "12.25", OutputTokenPrice: "25"}}
	model := v2TreeModel{ModelKey: "SingleSpec", BillingSKUs: []v2TreeSKU{row}}
	var skus []GlobalAIOPCV2SKU
	require.NoError(t, v2WalkModel(v2AccountIdentity(a), model, model, nil, map[string]bool{}, &skus, 0))
	require.Len(t, skus, 1)
	require.True(t, skus[0].Configured)
	require.Empty(t, skus[0].UnitPrice)
	for k, v := range NewGlobalAIOPCV2CatalogUpdate(a, skus) {
		a.Extra[k] = v
	}
	r := GlobalAIOPCV2Rule{SKU: row.BillingSKUKey, SKURevision: skus[0].Revision, Mode: "cost_multiplier", CreditRate: "1", MaxCredits: "10", CostMultiplier: "1", Confirmed: true}
	update, err := NewGlobalAIOPCV2RuleUpdate(a, r, defaultTestV2Multiplier)
	require.NoError(t, err)
	for k, v := range update {
		a.Extra[k] = v
	}
	_, err = QuoteGlobalAIOPCV2(a, []byte(`{"model":"SingleSpec"}`), defaultTestV2Multiplier)
	require.ErrorContains(t, err, "resolution required")
	_, err = QuoteGlobalAIOPCV2(a, []byte(`{"model":"SingleSpec","resolution":"768p"}`), defaultTestV2Multiplier)
	require.NoError(t, err)
	row.Price.UnitPrice = "3"
	row.Price.OutputTokenPrice = ""
	require.False(t, v2UsableTreePrice(row), "per-second precharge alone is not a final token price")
	row.Price.OutputTokenPrice = "-2"
	require.False(t, v2UsableTreePrice(row))
	row.Price.OutputTokenPrice = "3"
	row.Price.UnitPrice = "-1"
	require.False(t, v2UsableTreePrice(row))
}

func TestGlobalAIOPCV2CatalogRejectsIncompletePages(t *testing.T) {
	for _, body := range []string{`{"code":401}`, `{"code":0,"data":{"current":2,"pages":2,"records":[]}}`, `{"code":0,"data":{"current":1,"pages":2,"total":2,"records":[]}}`, `{"code":0,"data":{"current":1,"pages":1,"total":5,"records":[]}}`} {
		s := &AccountTestService{cfg: &config.Config{}, httpUpstream: &queuedHTTPUpstreamStub{responses: []*http.Response{v2MockResponse(200, body)}}}
		rows, e := s.FetchGlobalAIOPCV2Catalog(context.Background(), v2CatalogTestAccount())
		require.Error(t, e)
		require.Nil(t, rows)
	}
}
func TestGlobalAIOPCV2WireAndOptIn(t *testing.T) {
	a := v2CatalogTestAccount()
	up := &queuedHTTPUpstreamStub{responses: []*http.Response{v2MockResponse(201, `{"id":"x"}`), v2MockResponse(403, `{"error":"denied"}`)}, onCall: func(r *http.Request, s *queuedHTTPUpstreamStub) {
		if s.callCount == 1 {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/kyyReactApiServer"+v2TaskPath, r.URL.Path)
		} else {
			require.Equal(t, http.MethodGet, r.Method)
			require.Equal(t, "/kyyReactApiServer"+v2TaskPath+"/x", r.URL.Path)
		}
	}}
	s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}
	ctx := context.Background()
	body := []byte(`{ "model":"new-model", "future":1 }`)
	r, e := s.CreateGlobalAIOPCV2Task(ctx, a, body)
	require.NoError(t, e)
	require.Equal(t, 201, r.StatusCode)
	require.Equal(t, body, up.requestBodies[0])
	_, e = s.GetGlobalAIOPCV2Task(ctx, a, "../x")
	require.Error(t, e)
	r, e = s.GetGlobalAIOPCV2Task(ctx, a, "x")
	require.NoError(t, e)
	require.Equal(t, 403, r.StatusCode)
	require.JSONEq(t, `{"error":"denied"}`, string(r.Body))
	require.Equal(t, 2, up.callCount)
	for _, change := range []func(*Account){func(a *Account) { a.Extra = nil }, func(a *Account) { a.OwnerUserID = new(int64) }, func(a *Account) { a.Type = AccountTypeOAuth }, func(a *Account) { a.Extra[GlobalAIOPCV2EnabledExtraKey] = "true" }, func(a *Account) { a.Platform = PlatformGrok }} {
		a := v2CatalogTestAccount()
		change(a)
		require.False(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityGlobalAIOPCV2))
		_, e := s.CreateGlobalAIOPCV2Task(ctx, a, body)
		require.Error(t, e)
		_, e = ReadGlobalAIOPCV2Catalog(a, defaultTestV2Multiplier)
		require.Error(t, e)
	}
	require.Equal(t, 2, up.callCount)
	up.onCall = nil
	up.errors = []error{nil, nil, errors.New("transport")}
	_, e = s.CreateGlobalAIOPCV2Task(ctx, a, body)
	require.Error(t, e)
	require.Equal(t, 3, up.callCount)
}
func TestGlobalAIOPCV2RejectsInvalidPriceInputs(t *testing.T) {
	base := GlobalAIOPCV2PriceSnapshot{Mode: "cost_multiplier", CreditRate: "0.01", MaxCredits: "5", CostMultiplier: "1", Confirmed: true}
	for _, v := range []string{"", "-1", "1e1", "0.000000001", "5.1", "NaN", "1000000000000"} {
		_, e := base.Charge(v)
		require.Error(t, e)
	}
	for _, mutate := range []func(*GlobalAIOPCV2PriceSnapshot){func(p *GlobalAIOPCV2PriceSnapshot) { p.MaxCredits = "0" }, func(p *GlobalAIOPCV2PriceSnapshot) { p.CostMultiplier = "0" }, func(p *GlobalAIOPCV2PriceSnapshot) { p.CreditRate = "-1" }, func(p *GlobalAIOPCV2PriceSnapshot) { p.Confirmed = false }, func(p *GlobalAIOPCV2PriceSnapshot) {
		p.Mode = "official_discount"
		p.PurchaseDiscount = "0"
		p.CustomerDiscount = "1.1"
	}} {
		p := base
		mutate(&p)
		_, e := p.ReserveAmount()
		require.Error(t, e)
	}
	_, e := base.Charge("0.00000001")
	require.Error(t, e)
}
