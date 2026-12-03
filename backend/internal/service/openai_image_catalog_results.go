package service

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// Decode optional layer metadata through explicit DTOs: nested supplier fields
// (including billing, asset identifiers and debug data) never reach customers.
type catalogBoundingBox struct {
	Absolute   []float64 `json:"absolute,omitempty"`
	Normalized []float64 `json:"normalized,omitempty"`
}
type catalogOCRStyle struct {
	Font        string `json:"similar_font_family,omitempty"`
	Color       string `json:"foreground_color,omitempty"`
	Bold        bool   `json:"bold,omitempty"`
	Italic      bool   `json:"italic,omitempty"`
	Underline   bool   `json:"underline,omitempty"`
	Strike      bool   `json:"strikethrough,omitempty"`
	Shadow      bool   `json:"shadow,omitempty"`
	Translucent bool   `json:"translucent,omitempty"`
}
type catalogImageLayer struct {
	Z            int                 `json:"z_index"`
	Size         string              `json:"size,omitempty"`
	OutputFormat string              `json:"output_format,omitempty"`
	Background   string              `json:"background,omitempty"`
	Name         string              `json:"name,omitempty"`
	Description  string              `json:"description,omitempty"`
	Box          *catalogBoundingBox `json:"bounding_box,omitempty"`
	OCR          *struct {
		Text  string `json:"text,omitempty"`
		Lines []struct {
			Box  *catalogBoundingBox `json:"bounding_box,omitempty"`
			Runs []struct {
				Text  string           `json:"text,omitempty"`
				Style *catalogOCRStyle `json:"style,omitempty"`
			} `json:"runs,omitempty"`
		} `json:"lines,omitempty"`
	} `json:"text_recognition,omitempty"`
}

func enrichCatalogImageResult(r *apimartImageResult, item gjson.Result, i int) {
	idx := strconv.Itoa(i)
	if size := normalizeAPIMartImageSize(item.Get("sizes." + idx).String()); size != "" {
		r.Size = size
	}
	f := strings.ToLower(item.Get("output_formats." + idx).String())
	switch f {
	case "jpeg", "png", "webp", "gif", "svg":
		r.Format = f
	}
	if v := item.Get("layers." + idx); v.IsObject() {
		var l catalogImageLayer
		if json.Unmarshal([]byte(v.Raw), &l) == nil {
			r.Layer = &l
		}
	}
}
func assetHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return raw
}
func extractMidjourneyPublicResults(body []byte, action string) []apimartImageResult {
	root := gjson.ParseBytes(body)
	if d := root.Get("data"); d.IsObject() {
		root = d
	}
	if v := root.Get("result"); v.IsObject() {
		root = v
	}
	var out []apimartImageResult
	switch action {
	case "describe":
		if text := firstNonEmptyString(root.Get("description").String(), root.Get("prompt").String()); text != "" {
			out = append(out, apimartImageResult{Text: text})
		}
	case "video":
		urls := root.Get("video_urls").Array()
		if len(urls) == 0 {
			urls = []gjson.Result{root.Get("video_url")}
		}
		for _, u := range urls {
			if v := assetHTTPURL(u.String()); v != "" {
				out = append(out, apimartImageResult{VideoURL: v})
			}
		}
	default:
		if u := assetHTTPURL(root.Get("grid_image_url").String()); u != "" {
			out = append(out, apimartImageResult{URL: u, Role: "grid"})
		}
		for _, u := range root.Get("image_urls").Array() {
			if v := assetHTTPURL(u.String()); v != "" {
				out = append(out, apimartImageResult{URL: v})
			}
		}
	}
	return out
}
func buildAPIMartPublicImageResponse(images []apimartImageResult, parsed *OpenAIImagesRequest) ([]byte, error) {
	data := make([]map[string]any, 0, len(images))
	for _, im := range images {
		item := make(map[string]any)
		switch {
		case im.Text != "":
			item["text"] = im.Text
		case im.VideoURL != "":
			item["video_url"] = im.VideoURL
		default:
			item["url"] = im.URL
			if parsed != nil && strings.TrimSpace(parsed.Prompt) != "" {
				item["revised_prompt"] = strings.TrimSpace(parsed.Prompt)
			}
		}
		if im.Layer != nil {
			item["layer"] = im.Layer
		}
		if im.Format != "" {
			item["output_format"] = im.Format
		}
		if im.Role != "" {
			item["role"] = im.Role
		}
		data = append(data, item)
	}
	return json.Marshal(map[string]any{"created": time.Now().Unix(), "data": data})
}
