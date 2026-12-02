package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const apimartVideoMultiplierKey = "apimart_video_cost_multiplier"

// The retail multiplier is explicitly set by an admin and is not the account statistics multiplier.
func normalizeAPIMartVideoMultiplier(a *Account) error {
	raw, exists := a.Credentials[apimartVideoMultiplierKey]
	if !exists {
		return nil
	}
	if raw == nil {
		delete(a.Credentials, apimartVideoMultiplierKey)
		return nil
	}
	n, ok := raw.(float64)
	if !ok || n <= 0 || !validAPIMartMoney(n) || !IsAPIMartBillingAccount(a) || a.Platform != PlatformOpenAI || a.OwnerUserID != nil || a.IsGlobalAIOPCV2() {
		return infraerrors.BadRequest("INVALID_APIMART_VIDEO_MULTIPLIER", "APIMart video multiplier must be a positive number on an admin-owned APIMart API key account")
	}
	return nil
}

const apimartBillingOrigin = "https://api.apimart.ai"

// Classify the actual account, never the requested or advertised model.
func IsAPIMartBillingAccount(a *Account) bool {
	if a == nil || a.Type != AccountTypeAPIKey {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(a.GetCredential("base_url")))
	return err == nil && u.Scheme == "https" && u.User == nil && (strings.EqualFold(u.Host, "api.apimart.ai") || strings.EqualFold(u.Host, "api.apimart.ai:443")) && (strings.TrimSuffix(u.EscapedPath(), "/") == "" || strings.TrimSuffix(u.EscapedPath(), "/") == "/v1") && !u.ForceQuery && u.RawQuery == "" && u.Fragment == ""
}

type APIMartBillingClient struct{ upstream HTTPUpstream }

func NewAPIMartBillingClient(upstream HTTPUpstream) *APIMartBillingClient {
	return &APIMartBillingClient{upstream: upstream}
}

// Every method is read-only. No caller-supplied URLs, raw bodies, headers or keys leave this adapter.
func (c *APIMartBillingClient) get(ctx context.Context, a *Account, path string, q url.Values, out any) error {
	if c == nil || c.upstream == nil || !IsAPIMartBillingAccount(a) || a.ID <= 0 || strings.TrimSpace(a.GetCredential("api_key")) == "" {
		return errors.New("APIMart billing unavailable for this account")
	}
	proxy := ""
	if a.ProxyID != nil {
		if a.Proxy == nil || a.Proxy.ID != *a.ProxyID {
			return errors.New("APIMart billing proxy unavailable")
		}
		proxy = a.Proxy.URL()
	}
	ctx, cancel := context.WithTimeout(WithHTTPUpstreamRedirectsDisabled(ctx), upstreamBillingProbeRequestTimeout)
	defer cancel()
	target := apimartBillingOrigin + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return errors.New("invalid APIMart billing request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.GetCredential("api_key"))
	resp, err := c.upstream.Do(req, proxy, a.ID, a.Concurrency)
	if err != nil || resp == nil || resp.Body == nil {
		return errors.New("APIMart billing transport failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("APIMart billing HTTP %d", resp.StatusCode)
	}
	if !upstreamBillingProbeResponseIsJSON(resp.Header.Get("Content-Type")) {
		return errors.New("invalid APIMart billing response type")
	}
	const maxBody = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody || json.Unmarshal(body, out) != nil {
		return errors.New("invalid APIMart billing response")
	}
	return nil
}

type APIMartActualQuery struct {
	AccountID                int64
	Model, TaskID, RequestID string
	CreatedAt                time.Time
}
type APIMartActualEvidence struct {
	RecordID         string
	Credits, CostUSD float64
}
type APIMartLogRecord struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Model       string   `json:"model"`
	CostUSD     *float64 `json:"cost_usd"`
	CostCredits *float64 `json:"cost_credits"`
}
type APIMartLogListQuery struct {
	Start, End time.Time
	Cursor     string
	PageSize   int
}
type APIMartLogPage struct {
	Records    []APIMartLogRecord
	HasMore    bool
	NextCursor string
	Watermark  int64
}

func (c *APIMartBillingClient) ListRequests(ctx context.Context, a *Account, q APIMartLogListQuery) (*APIMartLogPage, error) {
	if q.Start.IsZero() || q.End.Before(q.Start) || q.End.Sub(q.Start) > 31*24*time.Hour || q.PageSize < 1 || q.PageSize > 1000 || len(q.Cursor) > 4096 {
		return nil, errors.New("invalid APIMart log window")
	}
	params := url.Values{"start_timestamp": {strconv.FormatInt(q.Start.Unix(), 10)}, "end_timestamp": {strconv.FormatInt(q.End.Unix(), 10)}, "limit": {strconv.Itoa(q.PageSize)}}
	if q.Cursor != "" {
		params.Set("cursor", q.Cursor)
	}
	var envelope struct {
		Data       []APIMartLogRecord `json:"data"`
		HasMore    *bool              `json:"has_more"`
		NextCursor string             `json:"next_cursor"`
		Watermark  int64              `json:"watermark"`
		Success    *bool              `json:"success"`
	}
	if err := c.get(ctx, a, "/v1/logs/requests", params, &envelope); err != nil {
		return nil, err
	}
	if envelope.Success != nil && !*envelope.Success || envelope.Data == nil || envelope.HasMore == nil || *envelope.HasMore && (envelope.NextCursor == "" || envelope.NextCursor == q.Cursor) {
		return nil, errors.New("invalid APIMart log page")
	}
	seen := make(map[[2]string]int)
	records := make([]APIMartLogRecord, 0, len(envelope.Data))
	for _, r := range envelope.Data {
		key := [2]string{r.ID, r.Type}
		if idx, ok := seen[key]; ok {
			prev := records[idx]
			if prev.Model != r.Model || !equalAPIMartAmounts(prev.CostUSD, r.CostUSD) || !equalAPIMartAmounts(prev.CostCredits, r.CostCredits) {
				return nil, errors.New("conflicting APIMart log page")
			}
			continue
		}
		seen[key] = len(records)
		records = append(records, r)
	}
	return &APIMartLogPage{Records: records, HasMore: *envelope.HasMore, NextCursor: envelope.NextCursor, Watermark: envelope.Watermark}, nil
}

type APIMartPriceQuery struct {
	Model, Resolution, Size, Quality string
	Duration, N                      int
}
type APIMartModelPrice struct {
	Model        string             `json:"model"`
	Unit         string             `json:"unit"`
	UnitPriceUSD *float64           `json:"unit_price_usd"`
	TotalUSD     *float64           `json:"total_usd"`
	UnitPrices   map[string]float64 `json:"unit_prices"`
	Estimated    bool               `json:"estimated"`
}

func (c *APIMartBillingClient) ModelPrice(ctx context.Context, a *Account, q APIMartPriceQuery) (*APIMartModelPrice, error) {
	if strings.TrimSpace(q.Model) == "" || q.Duration < 0 || q.Duration > 3600 || q.N < 0 || q.N > 100 {
		return nil, errors.New("invalid APIMart quote parameters")
	}
	params := url.Values{"model": {q.Model}}
	for k, v := range map[string]string{"resolution": q.Resolution, "size": q.Size, "quality": q.Quality} {
		if v != "" {
			params.Set(k, v)
		}
	}
	if q.Duration > 0 {
		params.Set("duration", strconv.Itoa(q.Duration))
	}
	if q.N > 0 {
		params.Set("n", strconv.Itoa(q.N))
	}
	var envelope struct {
		Data    *APIMartModelPrice `json:"data"`
		Success *bool              `json:"success"`
	}
	if err := c.get(ctx, a, "/v1/pricing/model", params, &envelope); err != nil {
		return nil, err
	}
	p := envelope.Data
	if envelope.Success != nil && !*envelope.Success || p == nil {
		return nil, errors.New("unavailable APIMart quote")
	}
	switch p.Unit {
	case "per_million_tokens":
		if len(p.UnitPrices) == 0 {
			return nil, errors.New("missing APIMart token prices")
		}
		for _, v := range p.UnitPrices {
			if v < 0 {
				return nil, errors.New("invalid APIMart token price")
			}
		}
	case "per_second", "per_image", "per_call":
		if p.UnitPriceUSD == nil || *p.UnitPriceUSD < 0 {
			return nil, errors.New("invalid APIMart unit price")
		}
	default:
		return nil, errors.New("unknown APIMart price unit")
	}
	if p.TotalUSD != nil && *p.TotalUSD < 0 {
		return nil, errors.New("invalid APIMart total price")
	}
	return p, nil
}

func equalAPIMartAmounts(a, b *float64) bool { return a == b || a != nil && b != nil && *a == *b }

// Callers must obtain the record from the original account's authenticated response.
func APIMartEvidenceFromLog(r APIMartLogRecord, q APIMartActualQuery) (*APIMartActualEvidence, error) {
	id := q.TaskID
	if id == "" {
		id = q.RequestID
	}
	if q.AccountID <= 0 || q.Model == "" || !apimartIdentifier(id) || r.ID != id || r.Type != "consume" || r.Model != q.Model || r.CostUSD == nil || *r.CostUSD < 0 {
		return nil, errors.New("APIMart consume record has no verifiable cost or binding")
	}
	usd := *r.CostUSD
	credits := usd * 10
	if math.IsNaN(credits) || math.IsInf(credits, 0) || r.CostCredits != nil && (math.IsNaN(*r.CostCredits) || *r.CostCredits < 0 || math.Abs(*r.CostCredits-credits) > 1e-8) {
		return nil, errors.New("inconsistent APIMart consume amount")
	}
	return &APIMartActualEvidence{RecordID: id, CostUSD: usd, Credits: credits}, nil
}

func apimartIdentifier(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for _, ch := range s {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_' || ch == '-' || ch == ':' || ch == '.') {
			return false
		}
	}
	return s != "." && s != ".."
}

func (c *APIMartBillingClient) APIMartActualLookup(ctx context.Context, a *Account, q APIMartActualQuery) (*APIMartActualEvidence, error) {
	id := q.TaskID
	if id == "" {
		id = q.RequestID
	}
	if a == nil || a.ID != q.AccountID || q.Model == "" || !apimartIdentifier(id) {
		return nil, errors.New("APIMart log has no verifiable binding")
	}
	var response struct {
		Data    []APIMartLogRecord `json:"data"`
		Success *bool              `json:"success"`
	}
	if err := c.get(ctx, a, "/v1/logs/requests/"+url.PathEscape(id), nil, &response); err != nil {
		return nil, err
	}
	if response.Success != nil && !*response.Success {
		return nil, errors.New("APIMart log lookup unsuccessful")
	}
	var result *APIMartActualEvidence
	for _, r := range response.Data {
		if r.ID != id || r.Type != "consume" {
			continue
		}
		e, err := APIMartEvidenceFromLog(r, q)
		if err != nil {
			return nil, err
		}
		if result != nil && result.CostUSD != e.CostUSD {
			return nil, errors.New("conflicting APIMart consume records")
		}
		result = e
	}
	if result == nil {
		return nil, errors.New("APIMart consume record not available")
	}
	return result, nil
}
