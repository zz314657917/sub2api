package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/tidwall/gjson"
)

// The caller persists AssetID only in the private, owner-bound task record.
type grokActionOutcome struct {
	Public        map[string]any
	AssetID       string
	ObjectIndices []int
	ImageCount    int
	Credits       *float64
}
type grokMaskRLE struct {
	Size   []int  `json:"size"`
	Counts string `json:"counts"`
}
type grokSegmentObject struct {
	Index    *int         `json:"index"`
	Name     string       `json:"name,omitempty"`
	Box      []float64    `json:"box_xyxy,omitempty"`
	Score    *float64     `json:"score,omitempty"`
	MaskSize []int        `json:"mask_size,omitempty"`
	MaskURL  string       `json:"mask_url,omitempty"`
	Mask     *grokMaskRLE `json:"mask_rle,omitempty"`
}

func (s *OpenAIGatewayService) pollGrokAction(ctx context.Context, account *Account, token, proxy, base, taskID, operation string) (*grokActionOutcome, error) {
	if !apimartIdentifier(taskID) {
		return nil, ErrImageTaskNotFound
	}
	target := buildOpenAIEndpointURL(base, apimartImagesTaskEndpointPrefix+url.PathEscape(taskID)) + "?language=zh"
	body, err := s.pollImageTerminal(ctx, account, token, proxy, target, taskID, true, true)
	if err != nil {
		return nil, err
	}
	out, err := decodeGrokActionResult(body, operation)
	if err != nil {
		// Poll verified the task identity and terminal status. A malformed result
		// cannot be delivered, but its procurement receipt is still authoritative.
		return nil, &apimartImageTerminalError{status: "completed", message: "invalid image action result", credits: apimartTerminalTaskCredits(body)}
	}
	return out, nil
}
func decodeGrokActionResult(body []byte, operation string) (*grokActionOutcome, error) {
	root := gjson.GetBytes(body, "data.result")
	bad := errors.New("invalid image action result")
	out := &grokActionOutcome{Credits: apimartTerminalTaskCredits(body), Public: map[string]any{}}
	if operation == "segment" {
		var raw struct {
			Asset     string              `json:"image_id"`
			URL       string              `json:"image_url"`
			Cache     string              `json:"cache_status"`
			FromCache *bool               `json:"from_cache"`
			Objects   []grokSegmentObject `json:"objects"`
		}
		if json.Unmarshal([]byte(root.Raw), &raw) != nil || len(raw.Objects) > 1024 {
			return nil, bad
		}
		if raw.Cache != "" && raw.Cache != "hit" && raw.Cache != "miss" {
			return nil, bad
		}
		// Some receipts signal a cache-only miss with from_cache=false and no asset.
		miss := raw.Cache == "miss" || (raw.Cache == "" && raw.FromCache != nil && !*raw.FromCache && raw.Asset == "" && len(raw.Objects) == 0)
		if !miss && !apimartIdentifier(raw.Asset) {
			return nil, bad
		}
		if !miss {
			out.AssetID = raw.Asset
		}
		pub := map[string]any{}
		if u := assetHTTPURL(raw.URL); u != "" {
			pub["image_url"] = u
		}
		if raw.Cache != "" {
			pub["cache_status"] = raw.Cache
		}
		if raw.FromCache != nil {
			pub["from_cache"] = *raw.FromCache
		}
		seen := map[int]bool{}
		for i := range raw.Objects {
			o := &raw.Objects[i]
			if o.Index == nil || *o.Index < 0 || seen[*o.Index] {
				return nil, bad
			}
			seen[*o.Index] = true
			out.ObjectIndices = append(out.ObjectIndices, *o.Index)
			o.MaskURL = assetHTTPURL(o.MaskURL)
		}
		if raw.Objects == nil {
			raw.Objects = []grokSegmentObject{}
		}
		pub["objects"] = raw.Objects
		out.Public["result"] = pub
		return out, nil
	}
	images := root.Get("images").Array()
	if len(images) != 1 {
		return nil, bad
	}
	item := images[0]
	var asset, link string
	if entries := item.Get("items"); entries.Exists() {
		rows := entries.Array()
		if !entries.IsArray() || len(rows) != 1 {
			return nil, bad
		}
		asset = rows[0].Get("image_id").String()
		link = rows[0].Get("url").String()
	} else {
		urls := item.Get("url").Array()
		ids := item.Get("image_ids").Array()
		if len(urls) != 1 || (len(ids) != 0 && len(ids) != 1) {
			return nil, bad
		}
		link = urls[0].String()
		if len(ids) > 0 {
			asset = ids[0].String()
		}
	}
	if assetHTTPURL(link) == "" || (asset != "" && !apimartIdentifier(asset)) || (strings.EqualFold(operation, "region_edit") && asset == "") {
		return nil, bad
	}
	out.Public["data"] = []map[string]string{{"url": link}}
	out.AssetID = asset
	out.ImageCount = 1
	return out, nil
}
