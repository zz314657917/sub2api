package service

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/tidwall/gjson"
)

// Existing native GPT Image accounts accept OpenAI multipart, streaming and opaque
// native options. Don't impose the asynchronous supplier contract on that route.
func catalogOnlyImageModel(model string) bool {
	if _, ok := LookupAPIMartImageSpec(model); !ok {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(model))
	return !isLegacyAPIMartImagesAsyncModel(name) && (!strings.HasPrefix(name, "gpt-image-") || strings.HasSuffix(name, "-ext"))
}

func catalogImagePayload(parsed *OpenAIImagesRequest, spec *APIMartImageSpec, imageURLs []string, maskURL string) ([]byte, error) {
	if parsed.Multipart {
		return nil, errors.New("this image model requires JSON input")
	}
	var fields map[string]any
	if err := json.Unmarshal(parsed.Body, &fields); err != nil || fields == nil {
		return nil, errors.New("image request must be a JSON object")
	}
	// The scheduler and account control the actual model, never an extra body key.
	fields["model"] = spec.UpstreamModel
	if len(imageURLs) > 0 {
		fields["image_urls"] = imageURLs
	}
	if maskURL != "" {
		fields["mask_url"] = maskURL
	}
	if _, present := fields["webhook"]; present {
		return nil, errors.New("webhook delivery is unavailable; use task polling")
	}
	payload, err := spec.BuildPayload(fields)
	if err != nil {
		return nil, err
	}
	return json.Marshal(payload)
}

// Compatibility clients already use several pre-catalog adapters, including
// multipart uploads. Keep those builders except when a new documented option
// actually requires the catalog adapter.
func useImageCatalogPayload(parsed *OpenAIImagesRequest, model string) bool {
	if parsed == nil || strings.EqualFold(model, "gpt-image-2") || strings.EqualFold(model, "gpt-image-2-official") {
		return false
	}
	if _, ok := LookupAPIMartImageSpec(model); !ok {
		return false
	}
	if !isLegacyAPIMartImagesAsyncModel(model) {
		return true
	}
	if parsed.Multipart {
		return false
	}
	if isAPIMartGrokImagine20ExtModel(model) && len(parsed.InputImageURLs) > 0 {
		return true
	}
	for _, k := range []string{"layer_decomposition", "layer_decomposition_options", "official_fallback", "optimize_prompt_options", "draft"} {
		if gjson.GetBytes(parsed.Body, k).Exists() {
			return true
		}
	}
	return false
}
