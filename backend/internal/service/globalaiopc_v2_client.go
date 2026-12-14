package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

const v2TaskPath = "/v2/model-center/tasks"
const v2PriceTreePath = "/account/opc/user/model-price/trees"

type GlobalAIOPCV2Response struct {
	StatusCode int
	Body       []byte
}

type globalAIOPCV2Client struct {
	http     HTTPUpstream
	validate func(string) (string, error)
}

func (c globalAIOPCV2Client) call(ctx context.Context, a *Account, method, path string, body []byte) (*GlobalAIOPCV2Response, error) {
	if !a.IsGlobalAIOPCV2() || c.http == nil || c.validate == nil {
		return nil, errors.New("V2 account or transport not available")
	}
	token := strings.TrimSpace(a.GetCredential("api_key"))
	if token == "" {
		return nil, errors.New("V2 account missing API key")
	}
	if a.ProxyID != nil && a.Proxy == nil {
		return nil, errors.New("V2 account proxy unavailable")
	}
	base, e := c.validate(a.GetCredential("base_url"))
	if e != nil {
		return nil, errors.New("invalid upstream base URL")
	}
	u, e := url.Parse(base)
	if e != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("invalid upstream base URL")
	}
	base = strings.TrimSuffix(strings.TrimRight(base, "/"), "/v2")
	ctx, cancel := context.WithTimeout(WithHTTPUpstreamRedirectsDisabled(ctx), 45*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if e != nil {
		return nil, errors.New("invalid V2 request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := c.http.Do(req, resolveAccountProxyURL(a), a.ID, a.Concurrency)
	if e != nil {
		return nil, errors.New("upstream request failed")
	}
	defer resp.Body.Close()
	const max = 8 << 20
	data, e := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if e != nil || len(data) > max {
		return nil, errors.New("invalid or oversized upstream response")
	}
	return &GlobalAIOPCV2Response{resp.StatusCode, data}, nil
}
func (s *OpenAIGatewayService) CreateGlobalAIOPCV2Task(ctx context.Context, a *Account, body []byte) (*GlobalAIOPCV2Response, error) {
	return (globalAIOPCV2Client{s.httpUpstream, s.validateUpstreamBaseURL}).call(ctx, a, http.MethodPost, v2TaskPath, body)
}
func (s *OpenAIGatewayService) GetGlobalAIOPCV2Task(ctx context.Context, a *Account, id string) (*GlobalAIOPCV2Response, error) {
	if !isSafeUpstreamPathSegment(id) {
		return nil, errors.New("invalid task ID")
	}
	return (globalAIOPCV2Client{s.httpUpstream, s.validateUpstreamBaseURL}).call(ctx, a, http.MethodGet, v2TaskPath+"/"+id, nil)
}

type v2TreePrice struct {
	UnitPrice        json.Number
	InputTokenPrice  json.Number
	OutputTokenPrice json.Number
	PriceRatio       json.Number
	ExtraUnitPrice   json.Number
	Status           int
}
type v2TreeSKU struct {
	Configured                                                                                                  bool
	PriceDisplay, SystemModelID, ModelAlias, ModelType, BillingSKUKey, BillingType, BillingTypeLabel, ModelDesc string
	Price                                                                                                       v2TreePrice
}
type v2TreeModel struct {
	ModelKey, ModelName string
	Children            []v2TreeModel
	BillingSKUs         []v2TreeSKU
}
type v2TreeGroup struct {
	GroupKey, GroupName, ServiceType string
	Models                           []v2TreeModel
}
type v2TreePage struct {
	Code *int
	Data *struct {
		Pages, Current, Total int
		Records               []v2TreeGroup
	}
}

var v2ResolutionRE = regexp.MustCompile(`(?i)^([0-9]{3,4}p|[248]k)$`)
var v2DiscountRE = regexp.MustCompile(`^([1-9](\.[0-9]+)?|10)\s*折$`)

func v2ReferenceDimension(name string) *bool {
	switch strings.TrimSpace(strings.ToLower(name)) {
	case "无参考视频", "不含参考视频", "不包含参考视频", "without reference video", "no reference video":
		v := false
		return &v
	case "有参考视频", "含参考视频", "包含参考视频", "with reference video":
		v := true
		return &v
	}
	return nil
}

// TIME_TOKEN_BASED has its own settlement rates. unitPrice, if supplied,
// describes only the provider's precharge and cannot substitute for token prices.
func v2UsableTreePrice(row v2TreeSKU) bool {
	if !row.Configured || row.Price.Status != 1 {
		return false
	}
	if row.BillingType == "TIME_TOKEN_BASED" {
		in, e1 := v2Decimal(row.Price.InputTokenPrice.String(), true)
		out, e2 := v2Decimal(row.Price.OutputTokenPrice.String(), true)
		if e1 != nil || e2 != nil || (!in.IsPositive() && !out.IsPositive()) {
			return false
		}
		if precharge := row.Price.UnitPrice.String(); precharge != "" {
			_, err := v2Decimal(precharge, true)
			return err == nil
		}
		return true
	}
	_, err := v2Decimal(row.Price.UnitPrice.String(), false)
	return err == nil
}

func v2WalkModel(id string, parent, node v2TreeModel, ref *bool, seen map[string]bool, out *[]GlobalAIOPCV2SKU, depth int) error {
	if depth > 12 || node.ModelKey == "" || parent.ModelKey == "" {
		return errors.New("invalid price tree model")
	}
	labelRef := v2ReferenceDimension(node.ModelName)
	model, official := officialModelByUpstream(parent.ModelKey)
	if official {
		if childRef := model.childRef(node.ModelKey); childRef != nil {
			if labelRef != nil && *labelRef != *childRef {
				return errors.New("conflicting official Seedance reference-video dimensions")
			}
			labelRef = childRef
		}
		if ref != nil && labelRef != nil && *ref != *labelRef {
			return errors.New("conflicting official Seedance reference-video dimensions")
		}
	}
	if labelRef != nil {
		ref = labelRef
	}
	for _, row := range node.BillingSKUs {
		if row.ModelType != "" && !strings.EqualFold(row.ModelType, "video") && !strings.EqualFold(row.ModelType, "video_gen") {
			continue
		}
		if row.BillingSKUKey == "" || row.BillingType == "" || seen[row.BillingSKUKey] {
			return errors.New("missing or duplicate price tree SKU")
		}
		seen[row.BillingSKUKey] = true
		resolution := strings.TrimSpace(row.ModelAlias)
		_, dim, hasSuffix := strings.Cut(row.BillingSKUKey, ".resolution_")
		if !v2ResolutionRE.MatchString(resolution) {
			resolution = ""
			if hasSuffix && v2ResolutionRE.MatchString(dim) {
				resolution = dim
			}
		} else if official && hasSuffix && !strings.EqualFold(resolution, dim) {
			return errors.New("conflicting official Seedance resolutions")
		}
		s := GlobalAIOPCV2SKU{SKU: row.BillingSKUKey, ModelKey: parent.ModelKey, ChildModelKey: node.ModelKey, DisplayName: parent.ModelName, BillingUnit: row.BillingType, UnitPrice: row.Price.UnitPrice.String(), InputTokenPrice: row.Price.InputTokenPrice.String(), OutputTokenPrice: row.Price.OutputTokenPrice.String(), PriceDisplay: row.PriceDisplay, OfficialDiscountEligible: v2DiscountRE.MatchString(strings.TrimSpace(row.PriceDisplay)), Resolution: resolution, HasReferenceVideo: ref, Configured: v2UsableTreePrice(row)}
		// The raw row already includes both fee fields. Preserve the revision of existing rules on resync.
		rev, _ := json.Marshal([]any{id, s, row})
		s.Revision = v2Digest(rev)
		if official {
			s.PriceRatio, s.ExtraUnitPrice = row.Price.PriceRatio.String(), row.Price.ExtraUnitPrice.String()
		}
		*out = append(*out, s)
		if len(*out) > 20000 {
			return errors.New("too many video SKUs")
		}
	}
	for _, child := range node.Children {
		if e := v2WalkModel(id, parent, child, ref, seen, out, depth+1); e != nil {
			return e
		}
	}
	return nil
}
func (c globalAIOPCV2Client) catalog(ctx context.Context, a *Account) ([]GlobalAIOPCV2SKU, error) {
	if !a.IsGlobalAIOPCV2() {
		return nil, errors.New("V2 account not enabled")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out := []GlobalAIOPCV2SKU{}
	seen := map[string]bool{}
	id := v2AccountIdentity(a)
	pages, total := -1, -1
	records := 0
	for page := 1; page <= 256; page++ {
		body, _ := json.Marshal(map[string]any{"status": 1, "page": page, "pageSize": 50, "modelType": "video_gen"})
		resp, e := c.call(ctx, a, http.MethodPost, v2PriceTreePath, body)
		if e != nil {
			return nil, e
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("upstream price tree status %d", resp.StatusCode)
		}
		var p v2TreePage
		if e = json.Unmarshal(resp.Body, &p); e != nil || p.Code == nil || *p.Code != 0 || p.Data == nil {
			return nil, errors.New("invalid price tree response")
		}
		d := p.Data
		if d.Current != page || d.Records == nil || d.Pages < 0 || d.Pages > 256 || d.Total < 0 || (pages >= 0 && (d.Pages != pages || d.Total != total)) {
			return nil, errors.New("inconsistent price tree pagination")
		}
		pages, total = d.Pages, d.Total
		records += len(d.Records)
		if pages == 0 && (page != 1 || total != 0 || len(d.Records) != 0) || (page < pages && len(d.Records) == 0) {
			return nil, errors.New("incomplete price tree pagination")
		}
		for _, g := range d.Records {
			if g.ServiceType != "video_gen" {
				if g.ServiceType == "" {
					return nil, errors.New("price tree group missing service type")
				}
				continue
			}
			for _, model := range g.Models {
				if e := v2WalkModel(id, model, model, nil, seen, &out, 0); e != nil {
					return nil, e
				}
			}
		}
		if page >= pages {
			if records != total {
				return nil, errors.New("incomplete price tree records")
			}
			sort.Slice(out, func(i, j int) bool { return out[i].SKU < out[j].SKU })
			return out, nil
		}
	}
	return nil, errors.New("price tree page limit exceeded")
}
func (s *AccountTestService) FetchGlobalAIOPCV2Catalog(ctx context.Context, a *Account) ([]GlobalAIOPCV2SKU, error) {
	if s == nil {
		return nil, errors.New("price tree client unavailable")
	}
	return (globalAIOPCV2Client{s.httpUpstream, s.validateUpstreamBaseURL}).catalog(ctx, a)
}
