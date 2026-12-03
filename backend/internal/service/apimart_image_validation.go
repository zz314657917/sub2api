package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// BuildPayload validates the customer JSON and returns a new provider body. No URLs
// are fetched here: remote file size, dimensions, transparency and reachability are
// verified by the provider, never by a gateway request to a caller-supplied URL.
func (s *APIMartImageSpec) BuildPayload(fields map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(fields)+1)
	if s.family != "mj" {
		out["model"] = s.UpstreamModel
	}
	rules := s.fields
	operation := ""
	if raw, present := fields["operation"]; present && s.family == "grokext" {
		operation = imText(raw)
		var ok bool
		rules, ok = grokEditFields[operation]
		if !ok {
			return nil, badImageField("operation")
		}
	}
	for k, v := range fields {
		if k == "model" {
			name, ok := v.(string)
			if !ok {
				return nil, badImageField(k)
			}
			other, ok := LookupAPIMartImageSpec(name)
			if !ok || other != s {
				return nil, badImageField(k)
			}
			continue
		}
		r, ok := rules[k]
		if !ok {
			return nil, fmt.Errorf("unsupported image parameter: %s", k)
		}
		val, ok := s.validateField(k, v, r, fields)
		if !ok {
			return nil, badImageField(k)
		}
		out[k] = val
	}
	var err error
	if operation != "" {
		err = validateGrokEdit(operation, out)
	} else {
		err = s.validateCombination(out)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}
func badImageField(k string) error { return fmt.Errorf("invalid image parameter: %s", k) }
func imText(v any) string          { x, _ := v.(string); return x }
func imTrue(v any) bool            { x, _ := v.(bool); return x }
func imNum(v any) (float64, bool) {
	var n float64
	switch x := v.(type) {
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case float64:
		n = x
	case json.Number:
		y, e := x.Float64()
		if e != nil {
			return 0, false
		}
		n = y
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0) && math.Abs(n) <= 1<<53-1
}
func imInt(v any, def int) int {
	x, ok := imNum(v)
	if !ok || x != math.Trunc(x) {
		return def
	}
	return int(x)
}
func imStrings(v any) ([]string, bool) {
	switch x := v.(type) {
	case []string:
		return x, true
	case []any:
		y := make([]string, len(x))
		for i, z := range x {
			var ok bool
			y[i], ok = z.(string)
			if !ok {
				return nil, false
			}
		}
		return y, true
	}
	return nil, false
}
func imChoice(v, options string) bool {
	for _, x := range strings.Fields(options) {
		if v == x {
			return true
		}
	}
	return false
}
func imPublicURL(v string) bool {
	u, e := url.ParseRequestURI(v)
	if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return false
	}
	if ip, e := netip.ParseAddr(host); e == nil {
		ip = ip.Unmap()
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast()
	}
	return strings.Contains(host, ".")
}
func (m imageInput) validateRefs(refs []string) bool {
	if m.max > 0 && len(refs) > m.max {
		return false
	}
	total := 0
	for _, r := range refs {
		if imPublicURL(r) {
			continue
		}
		if m.urlOnly || r == "" {
			return false
		}
		payload, mime := r, ""
		if strings.HasPrefix(r, "data:") {
			header, b, ok := strings.Cut(r, ",")
			if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") {
				return false
			}
			typ := strings.TrimSuffix(strings.TrimPrefix(header, "data:image/"), ";base64")
			if typ == "jpg" {
				typ = "jpeg"
			}
			if typ == "" || (m.types != "" && !imChoice(typ, m.types)) {
				return false
			}
			payload, mime = b, typ
		} else if !m.raw {
			return false
		}
		limit := base64.StdEncoding.DecodedLen(len(payload))
		if limit == 0 || m.perMB > 0 && limit > m.perMB<<20+2 || m.totalMB > 0 && total+limit > m.totalMB<<20+2 {
			return false
		}
		data, e := base64.StdEncoding.DecodeString(payload)
		if e != nil || len(data) == 0 || m.perMB > 0 && len(data) > m.perMB<<20 {
			return false
		}
		// Decode only the header, not the full bitmap. HEIF/HEIC are provider-decoded.
		if imChoice(mime, "jpeg png gif webp bmp tiff") {
			c, detected, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || detected != mime || !m.bounds.valid(c.Width, c.Height) {
				return false
			}
		}
		total += len(data)
	}
	return m.totalMB == 0 || total <= m.totalMB<<20
}

var imPairRE = regexp.MustCompile(`^([1-9][0-9]{0,8})([:xX*×])([1-9][0-9]{0,8})$`)

func imPair(str string) (a, b int, sep string) {
	m := imPairRE.FindStringSubmatch(str)
	if m == nil {
		return
	}
	a, _ = strconv.Atoi(m[1])
	b, _ = strconv.Atoi(m[3])
	return a, b, m[2]
}
func (p imagePixels) valid(a, b int) bool {
	if a <= 0 || b <= 0 || a > 100000000 || b > 100000000 {
		return false
	}
	area := int64(a) * int64(b)
	return a >= p.minEdge && b >= p.minEdge && (p.maxEdge == 0 || a <= p.maxEdge && b <= p.maxEdge) && area >= int64(p.minArea) && (p.maxArea == 0 || area <= int64(p.maxArea)) && (p.step == 0 || a%p.step == 0 && b%p.step == 0) && (p.ratio == 0 || max(a, b) <= p.ratio*min(a, b))
}
func (s *APIMartImageSpec) validateField(k string, v any, r imageField, f map[string]any) (any, bool) {
	switch r.kind {
	case "bool":
		_, ok := v.(bool)
		return v, ok
	case "text":
		str, ok := v.(string)
		n := utf8.RuneCountInString(str)
		return v, ok && float64(n) >= r.min && (r.max == 0 || float64(n) <= r.max)
	case "int", "number":
		x, ok := imNum(v)
		if !ok || r.kind == "int" && x != math.Trunc(x) {
			return nil, false
		}
		return v, (r.min == 0 && r.max == 0 || x >= r.min) && (r.max == 0 || x <= r.max)
	case "object":
		o, ok := v.(map[string]any)
		return v, ok && o != nil
	case "array":
		_, ok := v.([]any)
		return v, ok
	case "refs":
		a, ok := imStrings(v)
		return a, ok && s.media.validateRefs(a)
	case "stringsOrText":
		if _, ok := v.(string); ok {
			return v, true
		}
		a, ok := imStrings(v)
		return a, ok
	case "markup":
		if _, ok := v.(string); ok {
			return v, true
		}
		o, ok := v.(map[string]any)
		return v, ok && len(o) == 1 && imText(o["image_url"]) != ""
	case "enum":
		str, ok := v.(string)
		if !ok || str == "" {
			return nil, false
		}
		for _, x := range strings.Fields(r.choices) {
			if x != "ratio" && (str == x || ((k == "resolution" || k == "skill" || k == "size" && strings.HasSuffix(x, "K")) && strings.EqualFold(str, x))) {
				return x, true
			}
		}
		if k != "size" && k != "aspect_ratio" {
			return nil, false
		}
		a, b, sep := imPair(str)
		if sep == "" {
			return nil, false
		}
		ratio := fmt.Sprintf("%d:%d", a, b)
		if sep == ":" && imChoice("ratio", r.choices) {
			switch s.family {
			case "mai":
				return str, max(a, b) <= 4*min(a, b)
			case "minimax":
				return str, max(a, b) <= 300 && max(a, b) <= 3*min(a, b)
			case "mj":
				return str, true
			}
		}
		if sep == ":" {
			return nil, false
		}
		if sep == "x" && imChoice(ratio, r.choices) && (strings.HasPrefix(s.UpstreamModel, "gemini-nano-banana") || strings.HasPrefix(s.UpstreamModel, "flux-3") || s.family == "qwen" && strings.Contains(s.UpstreamModel, "3.0") || s.family == "seed" && (str == "1x2" || str == "2x1")) {
			return ratio, true
		}
		if k != "size" || s.pixels == (imagePixels{}) {
			return nil, false
		}
		if sep != "x" && s.family != "mai" && s.family != "minimax" && !(s.family == "wan" && sep == "*") && !(s.family == "seed" && (sep == "X" || sep == "×")) {
			return nil, false
		}
		if strings.Contains(s.UpstreamModel, "gpt-image-2.6-") && imText(f["output_format"]) == "gif" {
			return str, a%16 == 0 && b%16 == 0
		}
		return str, s.pixels.valid(a, b)
	}
	return nil, false
}
func imHas(f map[string]any, keys string) bool {
	for _, k := range strings.Fields(keys) {
		if _, ok := f[k]; ok {
			return true
		}
	}
	return false
}
func imKeys(o map[string]any, keys string) bool {
	for k := range o {
		if !imChoice(k, keys) {
			return false
		}
	}
	return true
}
func (s *APIMartImageSpec) validateCombination(f map[string]any) error {
	id := s.UpstreamModel
	size, res := imText(f["size"]), imText(f["resolution"])
	fmtOut := imText(f["output_format"])
	refs, _ := imStrings(f["image_urls"])
	n := imInt(f["n"], 1)
	a, b, sep := imPair(size)
	pixels := sep != "" && sep != ":"
	layer := imTrue(f["layer_decomposition"])
	seq := imText(f["sequential_image_generation"]) == "auto"
	prompt := strings.TrimSpace(imText(f["prompt"]))
	if prompt == "" && !(s.family == "wan" && len(refs) > 0 || s.family == "seed" && layer) {
		return badImageField("prompt")
	}
	if imHas(f, "width height") && !s.pixels.valid(imInt(f["width"], 0), imInt(f["height"], 0)) {
		return badImageField("width/height")
	}
	switch s.family {
	case "nano":
		if imTrue(f["google_image_search"]) && !imTrue(f["google_search"]) {
			return badImageField("google_image_search requires google_search")
		}
		if (id == "gemini-3.1-flash-image-preview" || id == "gemini-nano-banana-2.1-ext") && imChoice(size, longRatios) && res != "" && res != "1K" {
			return badImageField("resolution for long aspect ratio")
		}
	case "gpt":
		return s.validateGPT(f, refs, size, fmtOut, n)
	case "grokext":
		if len(refs) > 0 && (n != 1 || res != "") {
			return badImageField("image_urls with n/resolution")
		}
	case "grokofficial":
		if len(refs) > 0 && imHas(f, "quality") {
			return badImageField("quality with image_urls")
		}
	case "qwen":
		if mode := imText(f["prompt_extend_mode"]); mode != "" && (!imTrue(f["prompt_extend"]) || mode == "agent" && len(refs) > 0) {
			return badImageField("prompt_extend_mode")
		}
	case "flux":
		if strings.HasPrefix(id, "flux-3") && size != "" && imHas(f, "aspect_ratio") {
			return badImageField("choose size or aspect_ratio")
		}
	case "minimax":
		if pixels && res != "" {
			return badImageField("resolution with pixel size")
		}
		if v, ok := f["prompt_optimizer"].(bool); ok && !v && (len(refs) > 0 || size == "" || size == "auto") {
			return badImageField("prompt_optimizer")
		}
	case "kling", "klinglong":
		if imTrue(f["watermark"]) {
			return badImageField("watermark")
		}
		if s.family == "klinglong" {
			return validateLongImage(f, refs)
		}
		o, _ := f["sequential_image_generation_options"].(map[string]any)
		if seq {
			count := imInt(o["max_images"], 0)
			if n != 1 || !imKeys(o, "max_images") || count < 2 || count > 4 {
				return badImageField("series requires n=1 and max_images 2–4")
			}
		} else if o != nil {
			return badImageField("sequential_image_generation_options")
		}
	case "seed":
		if id == "seedream-5-5" && (!layer && res == "auto" || pixels && res != "") {
			return badImageField("resolution")
		}
		if layer && id != "seedream-5-5" && len(refs) == 1 && !imPublicURL(refs[0]) && !(imageInput{types: "jpeg png", bounds: imagePixels{minArea: 262144, maxArea: 36000000}, perMB: 30}).validateRefs(refs) {
			return badImageField("layer_decomposition reference size or format")
		}
		if imHas(f, "sequential_image_generation_options") || seq || strings.HasPrefix(id, "seedream-4") || strings.HasSuffix(id, "lite") {
			if len(refs) == 0 && (seq || size == "auto" || n > 1) && !strings.HasSuffix(id, "lite") {
				return badImageField("image_urls for series or auto size")
			}
			if size == "auto" && len(refs) == 0 {
				return badImageField("auto size requires image_urls")
			}
			count := n
			if o, ok := f["sequential_image_generation_options"].(map[string]any); ok {
				c := imInt(o["max_images"], 0)
				if !imKeys(o, "max_images") || !seq && n == 1 || c < 1 || c > 15 {
					return badImageField("sequential_image_generation_options")
				}
				count = max(count, c)
			}
			if count+len(refs) > 15 {
				return badImageField("input and output image count exceeds 15")
			}
		}
		if o, ok := f["optimize_prompt_options"].(map[string]any); ok {
			mode := imText(o["mode"])
			if !imKeys(o, "mode") || mode != "standard" && !(mode == "fast" && id == "seedream-4.5") {
				return badImageField("optimize_prompt_options.mode")
			}
		}
		if layer && (len(refs) != 1 || size != "" && !imChoice(size, "auto 1K 1.5K 2K") || id == "seedream-5-5" && imHas(f, "background")) {
			return badImageField("layer_decomposition")
		}
		if o, ok := f["layer_decomposition_options"].(map[string]any); ok {
			c := imInt(o["max_images"], 30)
			_, okBool := o["text_recognition"].(bool)
			if !layer || !imKeys(o, "max_images text_recognition") || imHas(o, "max_images") && imInt(o["max_images"], 0) == 0 || c < 2 || c > 100 || imHas(o, "text_recognition") && !okBool {
				return badImageField("layer_decomposition_options")
			}
		}
		format := fmtOut
		if format == "" {
			format = imText(f["response_format"])
		}
		if imText(f["background"]) == "transparent" && (format != "png" && !(id == "seedream-5-5" && format == "") || id != "seedream-5-5" && len(refs) != 1) {
			return badImageField("transparent background")
		}
	case "wan":
		series := imTrue(f["enable_sequential"])
		if !series && n > 4 {
			return badImageField("n")
		}
		if (id != "wan2.7-image-pro" || len(refs) > 0 || series) && (res == "4K" || size == "4K" || pixels && int64(a)*int64(b) > 2048*2048) {
			return badImageField("size/resolution")
		}
		return validateWanOptions(f, refs, series)
	case "mj":
		return validateImagine(f)
	}
	return nil
}
func validateLongImage(f map[string]any, refs []string) error {
	switch f["skill"] {
	case "ecommerce":
		if len(refs) == 0 || imHas(f, "image_with_roles") {
			return badImageField("ecommerce requires image_urls")
		}
	case "webpage":
		if imHas(f, "length image_urls") {
			return badImageField("webpage does not accept length or image_urls")
		}
		roles, _ := f["image_with_roles"].([]any)
		seen := map[string]bool{}
		for _, v := range roles {
			o, _ := v.(map[string]any)
			r := imText(o["role"])
			if !imKeys(o, "role url") || !imChoice(r, "style subject") || seen[r] || !imPublicURL(imText(o["url"])) {
				return badImageField("image_with_roles")
			}
			seen[r] = true
		}
	default:
		return badImageField("skill")
	}
	return nil
}
func validateImagine(f map[string]any) error {
	v := strings.ToLower(imText(f["version"]))
	niji := imTrue(f["niji"]) || strings.HasPrefix(v, "niji ")
	niji8 := niji && (v == "8" || v == "niji 8")
	if v != "" && !imChoice(v, "5 5.1 5.2 6 6.1 7 8 8.1 8.2") && v != "niji 5" && v != "niji 6" && v != "niji 7" && v != "niji 8" {
		return badImageField("version")
	}
	draft, hd := imTrue(f["draft"]), imTrue(f["hd"])
	if draft && !niji8 && (niji || v != "" && !imChoice(v, "7 8.1 8.2")) || hd && !niji8 && (niji || v != "" && !imChoice(v, "8.1 8.2")) || imHas(f, "stop") && (niji && v != "6" && v != "5" && v != "niji 6" && v != "niji 5" || !niji && imChoice(v, "7 8 8.1 8.2")) {
		return badImageField("version does not support requested draft, hd or stop")
	}
	iw, _ := imNum(f["iw"])
	if niji && iw > 2 || niji8 && imHas(f, "quality cw cref dref dw stop") || v == "8.2" && f["style"] == "raw" || imTrue(f["hd"]) && imTrue(f["draft"]) {
		return badImageField("incompatible Midjourney version or flags")
	}
	if a, b, _ := imPair(imText(f["size"])); niji8 && max(a, b) > 14*min(a, b) {
		return badImageField("size")
	}
	return nil
}
func (s *APIMartImageSpec) validateGPT(f map[string]any, refs []string, size, format string, n int) error {
	id := s.UpstreamModel
	ext := strings.HasSuffix(id, "-ext")
	if ar := imText(f["aspect_ratio"]); ar != "" && size != "" && ar != size {
		return badImageField("aspect_ratio conflicts with size")
	}
	if imHas(f, "mask_url markup markup_url") {
		if len(refs) == 0 || imHas(f, "mask_url") && imHas(f, "markup markup_url") || imHas(f, "markup") && imHas(f, "markup_url") || format == "gif" || format == "svg" {
			return badImageField("mask/markup with incompatible input")
		}
		for _, k := range []string{"mask_url", "markup", "markup_url"} {
			if v, ok := f[k]; ok {
				r := imText(v)
				if o, ok := v.(map[string]any); ok {
					r = imText(o["image_url"])
				}
				if k != "mask_url" && strings.HasPrefix(r, "http://") || !(imageInput{types: "png"}).validateRefs([]string{r}) {
					return badImageField(k)
				}
			}
		}
	}
	if imHas(f, "output_compression") && format != "jpeg" && format != "webp" {
		return badImageField("output_compression")
	}
	if imText(f["background"]) == "transparent" && (format == "jpeg" || format == "gif") {
		return badImageField("background")
	}
	if format != "gif" && imHas(f, "frame_count frame_duration_ms") {
		return badImageField("frame parameters require GIF")
	}
	if ext && strings.Contains(id, "2.6") && fmt.Sprint(f["resolution"]) != "1K" && imHas(f, "resolution") {
		for _, r := range refs {
			if strings.HasPrefix(r, "data:image/bmp;") || strings.HasPrefix(r, "data:image/gif;") {
				return badImageField("reference format for resolution")
			}
		}
	}
	if format == "gif" {
		if ext {
			if len(refs) > 0 || size != "" && size != "auto" || imHas(f, "aspect_ratio") && f["aspect_ratio"] != "auto" {
				return badImageField("GIF requires text-only and auto size")
			}
		} else {
			a, b := 512, 512
			if size != "" && size != "auto" {
				var sep string
				a, b, sep = imPair(size)
				if sep != "x" {
					return badImageField("GIF frame size")
				}
			}
			count := imInt(f["frame_count"], 9)
			cols, rows := 4, 2
			if count == 9 {
				cols, rows = 3, 3
			} else if count > 12 {
				cols, rows = 4, 4
			} else if count >= 10 {
				cols, rows = 4, 3
			}
			p := imagePixels{maxEdge: 3840, maxArea: 8294400, ratio: 3}
			if !p.valid(a*cols, b*rows) && !p.valid(a*rows, b*cols) {
				return badImageField("GIF frame sheet exceeds limit")
			}
		}
	}
	o, ok := f["svg"].(map[string]any)
	if format != "svg" {
		if ok {
			return badImageField("svg requires SVG output")
		}
		return nil
	}
	if n != 1 || !ok || !imKeys(o, "model reasoning") || strings.TrimSpace(imText(o["model"])) == "" {
		return badImageField("svg.model or n")
	}
	if v := o["reasoning"]; v != nil {
		r, ok := v.(map[string]any)
		if !ok || !imKeys(r, "effort") {
			return badImageField("svg.reasoning")
		}
		if v := r["effort"]; v != nil {
			eff := imText(v)
			if !imChoice(eff, "none minimal low medium high xhigh max") {
				return badImageField("svg.reasoning.effort")
			}
			switch imText(o["model"]) {
			case "gpt-5.4-mini":
				if eff == "minimal" || eff == "max" {
					return badImageField("svg.reasoning.effort")
				}
			case "gpt-5.6-sol", "gpt-6-luna":
				if eff == "minimal" {
					return badImageField("svg.reasoning.effort")
				}
			case "gpt-6.1-sol":
				if eff == "minimal" || eff == "none" {
					return badImageField("svg.reasoning.effort")
				}
			}
		}
	}
	return nil
}

var imColorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var imPercentRE = regexp.MustCompile(`^([0-9]{1,3})(?:\.([0-9]{1,2}))?%$`)

func validateWanOptions(f map[string]any, refs []string, series bool) error {
	if boxes, ok := f["bbox_list"].([]any); ok {
		if len(refs) == 0 || len(boxes) != len(refs) {
			return badImageField("bbox_list")
		}
		for _, v := range boxes {
			items, ok := v.([]any)
			if !ok || len(items) > 2 {
				return badImageField("bbox_list")
			}
			for _, v := range items {
				coords, ok := v.([]any)
				if !ok || len(coords) != 4 {
					return badImageField("bbox_list")
				}
				x, y, x2, y2 := imInt(coords[0], -1), imInt(coords[1], -1), imInt(coords[2], -1), imInt(coords[3], -1)
				if x < 0 || y < 0 || x2 <= x || y2 <= y {
					return badImageField("bbox_list")
				}
			}
		}
	}
	if colors, ok := f["color_palette"].([]any); ok {
		if series || len(colors) < 3 || len(colors) > 10 {
			return badImageField("color_palette")
		}
		sum := 0
		for _, v := range colors {
			o, _ := v.(map[string]any)
			match := imPercentRE.FindStringSubmatch(imText(o["ratio"]))
			if !imKeys(o, "hex ratio") || !imColorRE.MatchString(imText(o["hex"])) || match == nil {
				return badImageField("color_palette")
			}
			whole, _ := strconv.Atoi(match[1])
			frac, _ := strconv.Atoi((match[2] + "00")[:2])
			sum += whole*100 + frac
		}
		if sum != 10000 {
			return badImageField("color_palette ratios must sum to 100%")
		}
	}
	return nil
}
