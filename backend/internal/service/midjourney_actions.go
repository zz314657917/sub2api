package service

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
)

const mjPrefix = "/v1/midjourney/generations/"

var mjActions = map[string]string{
	"imagine": "", "edits": "", "blend": "image_urls dimensions size", "describe": "image_urls", "video": "image_urls task_id index prompt end_url video_type animate_mode motion batch_size",
	"upscale": "task_id index custom_id", "variation": "task_id index custom_id", "high-variation": "task_id index custom_id", "low-variation": "task_id index custom_id", "reroll": "task_id custom_id", "zoom": "task_id custom_id index zoom_ratio", "pan": "task_id custom_id index direction", "inpaint": "task_id custom_id index", "modal": "task_id prompt mask_url", "remix-subtle": "task_id index", "remix-strong": "task_id index",
}
var mjAspect = regexp.MustCompile(`^[1-9][0-9]{0,5}:[1-9][0-9]{0,5}$`)
var mjButtonRef = regexp.MustCompile(`^b_[1-9][0-9]?$`)

type MidjourneyAction struct {
	Name                       string
	fields                     map[string]any
	parentID, id, digest, slot string
	owner                      MidjourneyOwner
	parent                     *MidjourneyTaskRecord
	store                      MidjourneyTaskStore
	buttons                    []mjButton
	existing                   bool
}

func IsMidjourneyActionPath(path string) bool    { _, ok := strings.CutPrefix(path, mjPrefix); return ok }
func mjString(f map[string]any, k string) string { v, _ := f[k].(string); return v }
func mjInt(f map[string]any, k string, min, max int) bool {
	v, ok := f[k].(float64)
	return ok && v == math.Trunc(v) && v >= float64(min) && v <= float64(max)
}
func mjURL(s string, pngOnly bool) bool {
	if strings.HasPrefix(s, "data:") {
		types := "png jpeg webp"
		if pngOnly {
			types = "png"
		}
		return (imageInput{perMB: 12, types: types}).validateRefs([]string{s})
	}
	return len(s) <= 8192 && strings.HasPrefix(s, "https://") && imPublicURL(s)
}
func parseMidjourneyRequest(path string, body []byte) (*OpenAIImagesRequest, error) {
	name := strings.TrimPrefix(path, mjPrefix)
	allowed, ok := mjActions[name]
	if !ok {
		return nil, fmt.Errorf("unknown Midjourney action")
	}
	var f map[string]any
	if err := json.Unmarshal(body, &f); err != nil || f == nil {
		return nil, fmt.Errorf("expected a JSON object")
	}
	if model, present := f["model"]; present && model != "midjourney" {
		return nil, fmt.Errorf("model must be midjourney")
	}
	delete(f, "model")
	a := &MidjourneyAction{Name: name, fields: f}
	r := &OpenAIImagesRequest{Model: "midjourney", ExplicitModel: true, Endpoint: path, ContentType: "application/json", N: 1, Body: body, MJAction: a, RequiredCapability: OpenAIImagesCapabilityNative}
	invalid := func(k string) (*OpenAIImagesRequest, error) { return nil, fmt.Errorf("invalid %s for %s", k, name) }
	if name != "imagine" && name != "edits" {
		names := strings.Fields(allowed + " speed nsfw_check metadata")
		if name == "video" {
			names = strings.Fields(allowed + " nsfw_check")
		}
		for k := range f {
			if !slices.Contains(names, k) {
				return invalid(k)
			}
		}
	}
	for _, p := range []string{"speed", "size", "dimensions", "task_id", "direction", "custom_id", "prompt", "mask_url", "end_url", "video_type", "motion", "animate_mode"} {
		if v, ok := f[p]; ok {
			if _, ok := v.(string); !ok {
				return invalid(p)
			}
		}
	}
	if v, ok := f["nsfw_check"]; ok {
		if _, ok := v.(bool); !ok {
			return invalid("nsfw_check")
		}
	}
	if v, ok := f["metadata"]; ok {
		if _, ok := v.(map[string]any); !ok {
			return invalid("metadata")
		}
	}
	if _, ok := f["image_urls"]; ok {
		urls, ok := f["image_urls"].([]any)
		if !ok {
			return invalid("image_urls")
		}
		for _, item := range urls {
			u, ok := item.(string)
			if !ok || !mjURL(u, false) {
				return invalid("image_urls")
			}
			r.InputImageURLs = append(r.InputImageURLs, u)
		}
	}
	r.Prompt = mjString(f, "prompt")
	r.Size = mjString(f, "size")
	r.SizeTier = normalizeOpenAIImageSizeTier(r.Size)
	r.MaskImageURL = mjString(f, "mask_url")
	if v, ok := f["mask_url"]; ok && !mjURL(v.(string), true) {
		return invalid("mask_url")
	}
	if v, ok := f["end_url"]; ok {
		if !mjURL(v.(string), false) {
			return invalid("end_url")
		}
		r.InputImageURLs = append(r.InputImageURLs, v.(string))
	}
	if v, ok := f["speed"]; ok && !slices.Contains([]string{"relax", "fast", "turbo"}, v.(string)) {
		return invalid("speed")
	}
	if _, ok := f["custom_id"]; ok && !mjButtonRef.MatchString(mjString(f, "custom_id")) {
		return invalid("custom_id")
	}
	if _, ok := f["index"]; ok {
		lo, hi := 1, 4
		if name == "video" {
			lo, hi = 0, 3
		}
		if !mjInt(f, "index", lo, hi) {
			return invalid("index")
		}
	}
	a.parentID = mjString(f, "task_id")
	if strings.Contains(allowed, "task_id") && (name != "video" || a.parentID != "") && !validMJID(a.parentID) {
		return invalid("task_id")
	}
	images := len(r.InputImageURLs)
	switch name {
	case "imagine", "edits":
		if strings.TrimSpace(r.Prompt) == "" {
			return invalid("prompt")
		}
		if _, ok := f["task_id"]; ok {
			return invalid("task_id")
		}
		if name == "edits" {
			if images == 0 {
				return invalid("image_urls")
			}
			v := strings.TrimPrefix(strings.ToLower(mjString(f, "version")), "v")
			if (v == "8.1" || v == "8.2" || v == "niji 8" || v == "8" && f["niji"] == true) && (images > 4 || f["draft"] != nil || strings.Contains(strings.ToLower(r.Prompt), "--draft")) {
				return invalid("instruction edit")
			}
		}
		spec, ok := LookupAPIMartImageSpec("midjourney")
		if !ok {
			return invalid("model")
		}
		var err error
		a.fields, err = spec.BuildPayload(f)
		if err != nil {
			return nil, err
		}
		if repeat, ok := a.fields["repeat"]; ok && repeat != nil {
			return invalid("repeat (one task required)")
		}
	case "blend":
		if images < 2 || images > 4 {
			return invalid("image_urls")
		}
		if v, ok := f["dimensions"]; ok && !slices.Contains([]string{"SQUARE", "LANDSCAPE", "PORTRAIT"}, v.(string)) {
			return invalid("dimensions")
		}
		if _, ok := f["size"]; ok && !mjAspect.MatchString(r.Size) {
			return invalid("size")
		}
	case "describe":
		if images != 1 {
			return invalid("image_urls")
		}
	case "video":
		source := len(r.InputImageURLs)
		if f["end_url"] != nil {
			source--
		}
		if a.parentID != "" && source != 0 || a.parentID == "" && (source != 1 || strings.TrimSpace(r.Prompt) == "") {
			return invalid("video source")
		}
		if _, ok := f["index"]; ok && a.parentID == "" {
			return invalid("index")
		}
		if v, ok := f["batch_size"]; ok && !(mjInt(f, "batch_size", 1, 4) && v != float64(3)) {
			return invalid("batch_size")
		}
		if v, ok := f["motion"]; ok && v != "high" && v != "low" {
			return invalid("motion")
		}
		if v, ok := f["animate_mode"]; ok && (v != "manual" && v != "auto" || v == "auto" && (a.parentID == "" || f["index"] == nil)) {
			return invalid("animate_mode")
		}
		if v, ok := f["video_type"]; ok && !slices.Contains([]string{"vid_1.1_i2v_480", "vid_1.1_i2v_720", "vid_1.1_i2v_start_end_480", "vid_1.1_i2v_start_end_720"}, v.(string)) {
			return invalid("video_type")
		}
	case "upscale", "variation", "low-variation", "high-variation", "remix-strong", "remix-subtle":
		if f["index"] == nil && f["custom_id"] == nil {
			return invalid("index or custom_id")
		}
	case "pan":
		if v, ok := f["direction"]; ok {
			if !slices.Contains([]string{"up", "down", "left", "right"}, v.(string)) {
				return invalid("direction")
			}
		} else if f["custom_id"] == nil {
			return invalid("direction")
		}
	case "zoom":
		if z, ok := f["zoom_ratio"]; ok {
			n, ok := z.(float64)
			if !ok || n <= 0 {
				return invalid("zoom_ratio")
			}
		}
	}
	return r, nil
}
func captureMidjourneyButtons(parsed *OpenAIImagesRequest, body []byte) {
	if parsed == nil || parsed.MJAction == nil {
		return
	}
	for _, path := range []string{"buttons", "data.buttons", "data.result.buttons"} {
		items := gjson.GetBytes(body, path)
		if !items.IsArray() {
			continue
		}
		for _, entry := range items.Array() {
			id := entry.Get("customId").String()
			label := entry.Get("label").String()
			if len(id) == 0 || len(id) > 512 || len(label) > 96 || len(parsed.MJAction.buttons) >= 64 {
				continue
			}
			parsed.MJAction.buttons = append(parsed.MJAction.buttons, mjButton{id, label})
		}
		break
	}
}
