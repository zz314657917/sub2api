package service

import "strings"

// Source: https://docs.apimart.ai/_llms/en/api-manual.txt (Image Series).
// This is a provider-scoped catalog, not an account capability or price list.
// Do not apply it to native OAuth, Studio, or arbitrary OpenAI-compatible accounts.
type APIMartImageSpec struct {
	PublicModel, UpstreamModel, Endpoint string
	fields                               map[string]imageField
	media                                imageInput
	pixels                               imagePixels
	family                               string
}
type imageField struct {
	kind, choices string
	min, max      float64
}
type imagePixels struct{ minEdge, maxEdge, minArea, maxArea, step, ratio int }
type imageInput struct {
	max, perMB, totalMB int
	types               string
	urlOnly, raw        bool
	bounds              imagePixels // checked locally when reference dimensions are available
}

const (
	basicRatios   = "1:1 3:4 4:3 2:3 3:2 16:9 9:16"
	nanoRatios    = basicRatios + " auto 4:5 5:4 21:9"
	longRatios    = " 1:4 4:1 1:8 8:1"
	gptRatios     = nanoRatios + " 9:21 2:1 1:2 3:1 1:3"
	seedRatios    = basicRatios + " auto 2:1 1:2 21:9"
	flux3Ratios   = basicRatios + " auto 21:9 2:1 7:5 5:4 4:5 5:7 1:2 9:21"
	tiers         = "1K 2K 4K"
	qualityLevels = "auto low medium high xhigh max"
	photo         = "jpeg png webp"
)

func (s *APIMartImageSpec) field(k, kind string) { s.fields[k] = imageField{kind: kind} }
func (s *APIMartImageSpec) fieldsOf(kind, keys string) {
	for _, k := range strings.Fields(keys) {
		s.field(k, kind)
	}
}
func (s *APIMartImageSpec) enum(k, choices string) {
	s.fields[k] = imageField{kind: "enum", choices: choices}
}
func (s *APIMartImageSpec) rng(k, kind string, min, max float64) {
	s.fields[k] = imageField{kind: kind, min: min, max: max}
}
func (s *APIMartImageSpec) shape(ratios, tiers string, n int) {
	if ratios != "" {
		s.enum("size", ratios)
	}
	if tiers != "" {
		s.enum("resolution", tiers)
	}
	if n > 0 {
		s.rng("n", "int", 1, float64(n))
	}
}
func (s *APIMartImageSpec) refs(m imageInput) { s.field("image_urls", "refs"); s.media = m }
func (s *APIMartImageSpec) dims(p imagePixels, pair bool) {
	s.pixels = p
	if pair {
		s.fieldsOf("int", "width height")
	}
}

var apimartImageSpecs = buildAPIMartImageSpecs()

func LookupAPIMartImageSpec(model string) (*APIMartImageSpec, bool) {
	s, ok := apimartImageSpecs[strings.ToLower(strings.TrimSpace(model))]
	return s, ok
}
func buildAPIMartImageSpecs() map[string]*APIMartImageSpec {
	all := map[string]*APIMartImageSpec{}
	add := func(family, model string, aliases ...string) *APIMartImageSpec {
		s := &APIMartImageSpec{PublicModel: model, UpstreamModel: model, Endpoint: "/v1/images/generations", family: family, fields: map[string]imageField{}}
		s.field("prompt", "text")
		s.field("nsfw_check", "bool")
		for _, a := range append([]string{model}, aliases...) {
			if _, ok := all[a]; ok {
				panic("duplicate image spec: " + a)
			}
			all[a] = s
		}
		return s
	}
	for _, v := range []struct {
		id, alias        string
		n, mb            int
		res, ratio       string
		fallback, search bool
	}{
		{"gemini-2.5-flash-image-preview", "nano-banana-ext", 1, 10, "1K", nanoRatios, true, false}, {"gemini-2.5-flash-image-preview-official", "nano-banana", 1, 10, "1K", nanoRatios, false, false},
		{"gemini-3-pro-image-preview", "nano-banana-pro-ext", 1, 30, tiers, nanoRatios, true, false}, {"gemini-3-pro-image-preview-official", "nano-banana-pro", 1, 30, tiers, nanoRatios, false, false},
		{"gemini-3.1-flash-image-preview", "nano-banana-2-ext", 1, 10, "0.5K " + tiers, nanoRatios + longRatios, true, true}, {"gemini-3.1-flash-image-preview-official", "nano-banana-2", 1, 10, "0.5K " + tiers, nanoRatios + longRatios, false, true},
		{"gemini-3.1-flash-lite-image", "nano-banana-2-lite", 4, 10, "1K", nanoRatios, false, false}, {"gemini-3.1-flash-lite-image-ext", "nano-banana-2-lite-ext", 4, 10, "1K", nanoRatios, false, false},
		{"gemini-nano-banana-2.1", "nano-banana-2.1", 4, 20, tiers, nanoRatios + longRatios, false, false}, {"gemini-nano-banana-2.1-ext", "nano-banana-2.1-ext", 1, 40, tiers, nanoRatios + longRatios, true, false}} {
		s := add("nano", v.id, v.alias)
		s.shape(v.ratio, v.res, v.n)
		m := imageInput{max: 14, types: photo, perMB: v.mb}
		if strings.Contains(v.id, "2.1") {
			m.max = 0
			if v.fallback {
				m.totalMB = 60
			}
		}
		s.refs(m)
		if v.fallback {
			s.field("official_fallback", "bool")
		}
		if v.search {
			s.fieldsOf("bool", "google_search google_image_search")
		}
		if strings.Contains(v.id, "2.5") {
			s.rng("prompt", "text", 1, 1000)
		}
	}
	for _, id := range []string{"gpt-image-2", "gpt-image-2-official", "gpt-image-2.5-flare", "gpt-image-2.5-sunburst", "gpt-image-2.6-flare", "gpt-image-2.6-sunburst", "gpt-image-2.5-ext", "gpt-image-2.6-ext"} {
		s := add("gpt", id)
		s.shape(gptRatios, tiers, 4)
		s.refs(imageInput{max: 16, perMB: 20, types: photo})
		if id == "gpt-image-2" {
			all["gpt-image-2-ext"] = s
			s.shape(gptRatios, tiers, 1)
			s.media.max = 15
			s.media.totalMB = 256
			s.field("official_fallback", "bool")
			s.dims(imagePixels{minEdge: 1}, false)
			continue
		}
		if strings.HasSuffix(id, "-ext") {
			s.enum("size", nanoRatios)
			s.enum("version", "flare sunburst")
			if strings.Contains(id, "2.6") {
				s.enum("aspect_ratio", nanoRatios)
				s.rng("n", "int", 1, 1)
				s.enum("quality", qualityLevels)
				s.enum("complexity", "low medium high")
				s.enum("output_format", "png jpeg jpg webp gif")
				s.media.types = photo + " gif bmp"
			}
			continue
		}
		s.enum("quality", qualityLevels)
		s.enum("moderation", "auto low")
		s.enum("output_format", photo)
		s.rng("output_compression", "int", 0, 100)
		s.enum("background", "auto opaque transparent")
		s.field("mask_url", "text")
		s.dims(imagePixels{maxEdge: 3840, minArea: 655360, maxArea: 8294400, step: 16, ratio: 3}, false)
		if id == "gpt-image-2-official" {
			s.enum("quality", "auto low medium high")
			s.enum("background", "auto opaque")
			s.media.urlOnly = true
			s.dims(imagePixels{minEdge: 1}, false)
		} else if strings.Contains(id, "2.5") {
			s.media.urlOnly = true
		} else {
			s.rng("prompt", "text", 1, 32000)
			s.enum("output_format", photo+" gif svg")
			s.enum("complexity", "low medium high")
			s.rng("safety_identifier", "text", 1, 128)
			s.fieldsOf("text", "markup_url")
			s.field("markup", "markup")
			s.field("svg", "object")
			s.rng("frame_count", "int", 2, 16)
			s.rng("frame_duration_ms", "int", 20, 0)
		}
	}
	for _, id := range []string{"seedream-4.0", "seedream-4.5", "seedream-5-0-lite", "seedream-5-0-pro", "seedream-5-0-flash", "seedream-5-5"} {
		s := add("seed", id)
		s.field("watermark", "bool")
		if strings.HasPrefix(id, "seedream-4") || strings.HasSuffix(id, "lite") {
			s.shape(seedRatios+" 9:21", "2K 4K", 15)
			s.refs(imageInput{max: 14, perMB: 10, types: "jpeg png", bounds: imagePixels{minEdge: 15, maxArea: 36000000, ratio: 3}})
			s.enum("sequential_image_generation", "disabled auto")
			s.field("sequential_image_generation_options", "object")
			switch id {
			case "seedream-4.0":
				all["seedream-4-0"] = s
				s.enum("resolution", tiers)
				s.rng("prompt", "text", 1, 1000)
				s.enum("optimize_prompt_options", "fast standard")
			case "seedream-4.5":
				all["seedream-4-5"] = s
				s.field("optimize_prompt_options", "object")
			default:
				all["seedream-5.0-lite"] = s
				s.enum("size", seedRatios)
				s.enum("resolution", "2K 3K 4K")
				s.enum("output_format", "jpeg png")
			}
		} else {
			s.shape(seedRatios+" 1K 1.5K 2K", "1K 1.5K 2K", 1)
			s.dims(imagePixels{minArea: 921600, maxArea: 4624220, ratio: 16}, false)
			s.refs(imageInput{max: 10, perMB: 30, types: "jpeg png webp bmp tiff gif heic heif", bounds: imagePixels{minEdge: 15, maxArea: 36000000, ratio: 16}})
			s.enum("output_format", "jpeg png")
			s.enum("background", "opaque transparent")
			s.field("layer_decomposition", "bool")
			s.field("optimize_prompt_options", "object")
			if id == "seedream-5-5" {
				s.media.bounds = imagePixels{maxArea: 36000000}
				s.enum("resolution", "1K 1.5K 2K auto")
				s.enum("background", "auto opaque transparent")
				s.field("layer_decomposition_options", "object")
			} else {
				s.enum("response_format", "jpeg png")
			}
		}
	}
	for _, id := range []string{"flux-kontext-pro", "flux-kontext-max", "flux-2-flex", "flux-2-pro", "flux-2-max", "flux-3-image", "flux-3-image-klein"} {
		s := add("flux", id)
		s.shape(basicRatios+" auto 9:21 21:9", "", 1)
		switch {
		case strings.HasPrefix(id, "flux-3"):
			s.shape(flux3Ratios, "768sq 768 1k 1.5k 2k 4k", 1)
			s.enum("aspect_ratio", flux3Ratios)
			s.refs(imageInput{max: 10})
			s.rng("safety_tolerance", "int", 0, 4)
			if strings.HasSuffix(id, "klein") {
				s.rng("seed", "int", 0, 4294967295)
				s.rng("steps", "int", 1, 16)
				s.enum("output_format", "jpeg jpg png")
			} else {
				s.field("grounding", "bool")
			}
		default:
			s.enum("output_format", photo)
			s.field("prompt_upsampling", "bool")
			s.field("seed", "int")
			if strings.HasPrefix(id, "flux-2") {
				s.refs(imageInput{max: 8})
				s.enum("resolution", "1MP 2MP 3MP 4MP 512 512P 1M 1K 1024 2K 2048 4K")
				s.dims(imagePixels{minEdge: 64, maxArea: 4194304}, true)
				s.rng("safety_tolerance", "int", 0, 5)
				if id == "flux-2-flex" {
					s.rng("steps", "int", 1, 50)
					s.rng("guidance", "number", 1.5, 10)
				}
			} else {
				s.refs(imageInput{max: 4})
				s.rng("safety_tolerance", "int", 0, 6)
				s.enum("response_format", "url b64_json")
				s.dims(imagePixels{minEdge: 1}, false)
			}
		}
	}
	for _, id := range []string{"qwen-image-2.0", "qwen-image-2.0-pro", "qwen-image-3.0", "qwen-image-3.0-pro"} {
		s := add("qwen", id)
		s.shape(basicRatios, "1K 2K", 6)
		s.field("negative_prompt", "text")
		if strings.Contains(id, "3.0") {
			s.refs(imageInput{max: 3, perMB: 10, types: "jpeg png bmp tiff webp gif"})
			s.dims(imagePixels{minEdge: 512, maxEdge: 2048, ratio: 8}, false)
			s.field("prompt_extend", "bool")
			s.enum("prompt_extend_mode", "direct agent")
		} else {
			s.refs(imageInput{urlOnly: true})
			s.rng("prompt", "text", 1, 800)
			s.rng("negative_prompt", "text", 0, 500)
		}
	}
	s := add("z", "z-image-turbo")
	s.shape(basicRatios, "1K 2K", 0)
	s.rng("prompt", "text", 1, 800)
	s.field("prompt_extend", "bool")
	s = add("grok15", "grok-imagine-1.5-ext", "grok-imagine-1.5-apimart")
	s.UpstreamModel = "grok-imagine-1.5-apimart"
	s.shape("1:1 16:9 9:16 3:2 2:3", "", 10)
	s.refs(imageInput{max: 5, urlOnly: true})
	s = add("grokext", "grok-imagine-2.0-ext")
	s.shape(basicRatios+" 1024x1024 1024x1792 1792x1024 720x1280 1280x720", "quality", 12)
	s.refs(imageInput{max: 5, urlOnly: true})
	s.enum("response_format", "url")
	s = add("grokofficial", "grok-imagine-image-2.0")
	s.shape("", "1k 2k", 10)
	s.enum("aspect_ratio", basicRatios+" auto 9:19.5 19.5:9 9:20 20:9 1:2 2:1")
	s.enum("quality", "low medium")
	s.refs(imageInput{max: 3, urlOnly: true})
	s.rng("prompt", "text", 1, 8000)
	s = add("muse", "muse-image-ext")
	s.shape(basicRatios+" auto", "", 1)
	s.enum("aspect_ratio", basicRatios)
	s.refs(imageInput{max: 9, totalMB: 11, raw: true})
	s = add("hy", "hy-image-v3.5-preview")
	s.shape(nanoRatios, tiers, 1)
	s.refs(imageInput{max: 5, urlOnly: true})
	s.field("negative_prompt", "text")
	s.rng("seed", "int", 0, 1<<53-1)
	s.dims(imagePixels{minEdge: 256, maxEdge: 8192, maxArea: 8294400}, true)
	for _, id := range []string{"mai-image-2.6", "mai-image-2.6-flash", "mai-image-2.7", "mai-image-2.7-flash"} {
		s = add("mai", id)
		s.shape("ratio", "1K 2K", 1)
		s.refs(imageInput{max: 5, types: photo + " gif"})
		if strings.Contains(id, "2.6") {
			s.enum("size", "ratio auto")
			s.fieldsOf("bool", "auto_aspect_ratio web_grounding")
			s.dims(imagePixels{minEdge: 768, maxArea: 2359296}, true)
		} else {
			s.rng("prompt", "text", 1, 20000)
			s.enum("background", "auto opaque")
			s.dims(imagePixels{minEdge: 768, maxArea: 4194304}, true)
		}
	}
	for _, id := range []string{"minimax-h3-image", "minimax-h3-image-highspeed"} {
		s = add("minimax", id)
		s.shape("ratio auto", tiers, 10)
		s.rng("prompt", "text", 1, 32000)
		s.refs(imageInput{max: 16, perMB: 64, types: photo + " heic heif", bounds: imagePixels{minEdge: 128, maxEdge: 8192, ratio: 4}})
		s.dims(imagePixels{minArea: 655360, maxArea: 20000000, ratio: 3}, false)
		s.fieldsOf("bool", "prompt_optimizer watermark")
		s.enum("output_format", photo+" jpg")
		s.rng("output_compression", "int", 0, 100)
	}
	s = add("kling", "kling-v4-image")
	s.shape(basicRatios+" auto 21:9", "2K 4K 8K", 9)
	s.enum("aspect_ratio", basicRatios+" auto 21:9")
	s.refs(imageInput{max: 10, urlOnly: true})
	s.enum("sequential_image_generation", "disabled auto")
	s.field("sequential_image_generation_options", "object")
	s.field("watermark", "bool")
	s = add("klinglong", "kling-v4-long-image")
	s.shape("", "1K 2K", 1)
	s.refs(imageInput{max: 3, urlOnly: true})
	s.enum("skill", "ecommerce webpage")
	s.enum("length", "short medium long")
	s.field("image_with_roles", "array")
	s.field("watermark", "bool")
	for _, id := range []string{"wan2.7-image", "wan2.7-image-pro"} {
		s = add("wan", id)
		s.shape(basicRatios+" 1K 2K", "1K 2K", 12)
		if strings.HasSuffix(id, "pro") {
			s.shape(basicRatios+" 1K 2K 4K", tiers, 12)
		}
		s.dims(imagePixels{minArea: 768 * 768, maxArea: 4096 * 4096}, false)
		s.rng("prompt", "text", 0, 5000)
		s.refs(imageInput{max: 9, perMB: 20, types: photo + " bmp", bounds: imagePixels{minEdge: 240, maxEdge: 8000, ratio: 8}})
		s.fieldsOf("bool", "watermark thinking_mode enable_sequential")
		s.rng("seed", "int", 0, 2147483647)
		s.field("negative_prompt", "text")
		s.fieldsOf("array", "bbox_list color_palette")
	}
	s = add("mj", "midjourney")
	s.Endpoint = "/v1/midjourney/generations/imagine"
	s.shape("ratio", "", 0)
	s.refs(imageInput{perMB: 12})
	s.enum("speed", "relax fast turbo")
	s.enum("quality", "0.25 0.5 1 2")
	s.field("version", "text")
	s.fieldsOf("text", "style negative_prompt cref personalize dref extra")
	s.field("sref", "stringsOrText")
	s.field("metadata", "object")
	s.fieldsOf("bool", "niji raw draft hd tile")
	s.field("seed", "int")
	s.rng("stylize", "int", 0, 1000)
	s.rng("chaos", "int", 0, 100)
	s.rng("weird", "int", 0, 3000)
	s.rng("cw", "int", 0, 100)
	s.rng("sw", "int", 0, 1000)
	s.rng("iw", "number", 0, 3)
	s.rng("dw", "number", 0, 100)
	s.rng("repeat", "int", 2, 40)
	s.rng("stop", "int", 10, 100)
	return all
}
