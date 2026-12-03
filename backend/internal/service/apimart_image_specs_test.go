package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAPIMartImageSpecModelIDs(t *testing.T) {
	// A new sibling is not automatically enabled by a family-prefix match.
	ids := `gemini-2.5-flash-image-preview gemini-2.5-flash-image-preview-official gemini-3.1-flash-image-preview gemini-3.1-flash-image-preview-official gemini-3-pro-image-preview gemini-3-pro-image-preview-official gemini-3.1-flash-lite-image gemini-3.1-flash-lite-image-ext gemini-nano-banana-2.1 gemini-nano-banana-2.1-ext
 gpt-image-2 gpt-image-2-official gpt-image-2.5-flare gpt-image-2.5-sunburst gpt-image-2.5-ext gpt-image-2.6-flare gpt-image-2.6-sunburst gpt-image-2.6-ext
 seedream-4.0 seedream-4.5 seedream-5-0-lite seedream-5-0-flash seedream-5-0-pro seedream-5-5 midjourney grok-imagine-1.5-ext grok-imagine-2.0-ext grok-imagine-image-2.0
 flux-kontext-pro flux-kontext-max flux-2-pro flux-2-max flux-2-flex flux-3-image flux-3-image-klein kling-v4-image kling-v4-long-image muse-image-ext mai-image-2.6 mai-image-2.6-flash mai-image-2.7 mai-image-2.7-flash minimax-h3-image minimax-h3-image-highspeed hy-image-v3.5-preview qwen-image-2.0 qwen-image-2.0-pro qwen-image-3.0 qwen-image-3.0-pro z-image-turbo wan2.7-image wan2.7-image-pro`
	for _, id := range strings.Fields(ids) {
		t.Run(id, func(t *testing.T) {
			s, ok := LookupAPIMartImageSpec(id)
			if !ok || s.PublicModel != id {
				t.Fatal("missing customer model")
			}
			fields := map[string]any{"model": id, "prompt": "a pear"}
			if id == "kling-v4-long-image" {
				fields["skill"] = "webpage"
			}
			out, e := s.BuildPayload(fields)
			if e != nil {
				t.Fatal(e)
			}
			want := id
			if id == "grok-imagine-1.5-ext" {
				want = "grok-imagine-1.5-apimart"
			}
			if id == "midjourney" {
				if s.Endpoint != "/v1/midjourney/generations/imagine" || out["model"] != nil {
					t.Fatal(s.Endpoint, out)
				}
			} else if s.Endpoint != "/v1/images/generations" || out["model"] != want {
				t.Fatal(s.Endpoint, out)
			}
			if fields["model"] != id {
				t.Fatal("mutated client body")
			}
		})
	}
	for _, id := range strings.Fields("flux-3-image-bogus gpt-image-2.6 gpt-image-2.5 grok-imagine-3.0 nano-banana-lite-official wan2.7-image-super") {
		if _, ok := LookupAPIMartImageSpec(id); ok {
			t.Fatal("accepted undocumented model", id)
		}
	}
}
func TestAPIMartImageSpecAliases(t *testing.T) {
	for alias, want := range map[string]string{
		"nano-banana": "gemini-2.5-flash-image-preview-official", "nano-banana-ext": "gemini-2.5-flash-image-preview", "nano-banana-pro": "gemini-3-pro-image-preview-official", "nano-banana-pro-ext": "gemini-3-pro-image-preview", "nano-banana-2": "gemini-3.1-flash-image-preview-official", "nano-banana-2-ext": "gemini-3.1-flash-image-preview", "nano-banana-2-lite": "gemini-3.1-flash-lite-image", "nano-banana-2-lite-ext": "gemini-3.1-flash-lite-image-ext", "gpt-image-2-ext": "gpt-image-2", "Seedream-4.0": "seedream-4.0", "seedream-4-5": "seedream-4.5", "Seedream-5.0-lite": "seedream-5-0-lite", "grok-imagine-1.5-apimart": "grok-imagine-1.5-apimart", "grok-imagine-1.5-ext": "grok-imagine-1.5-apimart"} {
		s, ok := LookupAPIMartImageSpec(alias)
		if !ok {
			t.Fatal(alias)
		}
		p, e := s.BuildPayload(map[string]any{"model": alias, "prompt": "flower"})
		if e != nil || p["model"] != want {
			t.Fatal(alias, p, e)
		}
		if strings.Contains(s.PublicModel, "apimart") {
			t.Fatal("supplier name in public ID", s.PublicModel)
		}
	}
}
func TestAPIMartImageSpecWireRules(t *testing.T) {
	for _, c := range []struct {
		id     string
		valid  bool
		fields string
	}{
		{"nano-banana", false, `{"resolution":"4K"}`}, {"nano-banana", false, `{"official_fallback":true}`}, {"nano-banana-2-ext", false, `{"size":"4:1","resolution":"2k"}`}, {"nano-banana-2", true, `{"size":"4:1","resolution":"4K"}`}, {"nano-banana-2-ext", false, `{"google_image_search":true}`}, {"nano-banana-2-lite", true, `{"n":4}`}, {"nano-banana-2-lite", false, `{"google_search":true}`}, {"gemini-nano-banana-2.1-ext", false, `{"n":2}`}, {"gemini-nano-banana-2.1", true, `{"n":4,"size":"16x9"}`},
		{"gpt-image-2.5-flare", true, `{"size":"3840x2160","background":"transparent","output_format":"png"}`}, {"gpt-image-2.5-sunburst", false, `{"size":"3840x2161"}`}, {"gpt-image-2.5-sunburst", false, `{"mask_url":"https://cdn.example/m.png"}`}, {"gpt-image-2.5-ext", true, `{"version":"sunburst","n":4,"resolution":"4k"}`}, {"gpt-image-2.6-ext", false, `{"n":2}`}, {"gpt-image-2.6-ext", false, `{"output_format":"svg"}`}, {"gpt-image-2.6-ext", false, `{"size":"1024x1024"}`}, {"gpt-image-2.6-ext", false, `{"size":"16:9","aspect_ratio":"1:1"}`}, {"gpt-image-2.6-flare", true, `{"output_format":"gif","size":"768x768","frame_count":12}`}, {"gpt-image-2.6-flare", false, `{"output_format":"gif","size":"768x768","frame_count":13}`}, {"gpt-image-2.6-flare", false, `{"output_format":"gif","frame_count":2,"size":"1:1"}`}, {"gpt-image-2.6-flare", true, `{"output_format":"svg","svg":{"model":"gpt-5.4-mini","reasoning":{"effort":"low"}}}`}, {"gpt-image-2.6-flare", false, `{"output_format":"svg","svg":{"model":"gpt-5.4-mini","reasoning":{"effort":"max"}}}`}, {"gpt-image-2.6-sunburst", true, `{"markup":{"image_url":"https://cdn.example/overlay.png"},"image_urls":["https://cdn.example/base.png"]}`},
		{"seedream-4.5", false, `{"resolution":"1K"}`}, {"seedream-4.0", false, `{"n":2}`}, {"seedream-4.0", true, `{"image_urls":["https://cdn.example/in.png"],"n":14}`}, {"seedream-4.0", false, `{"image_urls":["https://cdn.example/in.png"],"n":15}`}, {"seedream-5-0-lite", false, `{"size":"9:21"}`}, {"seedream-5-0-pro", false, `{"background":"transparent","output_format":"png"}`}, {"seedream-5-0-flash", true, `{"resolution":"1.5k","n":1}`}, {"seedream-5-5", true, `{"prompt":"","layer_decomposition":true,"image_urls":["https://cdn.example/in.png"],"layer_decomposition_options":{"max_images":100,"text_recognition":true}}`}, {"seedream-5-5", false, `{"layer_decomposition_options":{"max_images":4}}`},
		{"grok-imagine-1.5-ext", false, `{"size":"3:4"}`}, {"grok-imagine-1.5-ext", false, `{"image_urls":["data:image/png;base64,YQ=="]}`}, {"grok-imagine-2.0-ext", true, `{"n":12,"resolution":"quality"}`}, {"grok-imagine-2.0-ext", false, `{"resolution":"quality","image_urls":["https://cdn.example/in.png"]}`}, {"grok-imagine-image-2.0", false, `{"quality":"medium","image_urls":["https://cdn.example/in.png"]}`},
		{"flux-kontext-max", true, `{"size":"1024x1536","output_format":"png"}`}, {"flux-kontext-pro", false, `{"width":1024}`}, {"flux-2-flex", true, `{"width":64,"height":65536,"guidance":1.5,"steps":50,"resolution":"4MP"}`}, {"flux-2-pro", false, `{"guidance":2}`}, {"flux-2-max", false, `{"width":2048,"height":2049}`}, {"flux-3-image", true, `{"grounding":false,"resolution":"768sq","aspect_ratio":"16x9"}`}, {"flux-3-image", false, `{"output_format":"png"}`}, {"flux-3-image-klein", true, `{"steps":16,"seed":4294967295,"output_format":"jpeg"}`}, {"flux-3-image-klein", false, `{"output_format":"webp"}`},
		{"kling-v4-image", true, `{"resolution":"8K","sequential_image_generation":"auto","sequential_image_generation_options":{"max_images":4}}`}, {"kling-v4-image", false, `{"sequential_image_generation":"auto"}`}, {"kling-v4-long-image", false, `{"skill":"ecommerce"}`}, {"kling-v4-long-image", true, `{"skill":"webpage","image_with_roles":[{"role":"style","url":"https://cdn.example/style.png"}]}`}, {"kling-v4-long-image", false, `{"skill":"webpage","length":"long"}`},
		{"muse-image-ext", false, `{"resolution":"1K"}`}, {"muse-image-ext", true, `{"size":"auto","image_urls":["YQ=="]}`}, {"muse-image-ext", false, `{"aspect_ratio":"auto"}`}, {"hy-image-v3.5-preview", false, `{"width":8192}`}, {"hy-image-v3.5-preview", true, `{"size":"2000x1104"}`}, {"mai-image-2.6", true, `{"width":1536,"height":1536,"web_grounding":true}`}, {"mai-image-2.7-flash", false, `{"size":"auto"}`}, {"mai-image-2.7", true, `{"size":"2560×1536"}`}, {"minimax-h3-image", false, `{"size":"2048x1152","resolution":"4K"}`}, {"minimax-h3-image-highspeed", false, `{"prompt_optimizer":false,"size":"auto"}`}, {"minimax-h3-image", true, `{"size":"3:1","prompt_optimizer":false,"output_compression":100}`},
		{"qwen-image-2.0-pro", false, `{"image_urls":["data:image/png;base64,YQ=="]}`}, {"qwen-image-3.0-pro", false, `{"image_urls":["https://cdn.example/in.png"],"prompt_extend_mode":"agent","prompt_extend":true}`}, {"qwen-image-3.0", true, `{"size":"1600x900","n":6}`}, {"z-image-turbo", false, `{"image_urls":[]}`}, {"z-image-turbo", true, `{"size":"4:3","prompt_extend":true}`}, {"wan2.7-image", false, `{"n":5}`}, {"wan2.7-image-pro", true, `{"enable_sequential":true,"n":12,"resolution":"2K"}`}, {"wan2.7-image-pro", false, `{"enable_sequential":true,"resolution":"4K"}`}, {"wan2.7-image", true, `{"prompt":"","image_urls":["https://cdn.example/in.png"],"bbox_list":[[[0,0,1,1]]]}`},
		{"midjourney", false, `{"draft":true,"hd":true}`}, {"midjourney", true, `{"version":"8.2","speed":"fast","raw":true,"sref":["random"]}`}, {"midjourney", false, `{"version":"niji 8","size":"15:1"}`},
	} {
		t.Run(c.id+"/"+c.fields, func(t *testing.T) {
			f := map[string]any{"prompt": "pear"}
			if e := json.Unmarshal([]byte(c.fields), &f); e != nil {
				t.Fatal(e)
			}
			s, ok := LookupAPIMartImageSpec(c.id)
			if !ok {
				t.Fatal("no spec")
			}
			_, e := s.BuildPayload(f)
			if c.valid != (e == nil) {
				t.Fatal(c.fields, e)
			}
		})
	}
}
func TestAPIMartImageSpecGrokOperations(t *testing.T) {
	s, _ := LookupAPIMartImageSpec("grok-imagine-2.0-ext")
	for _, c := range []struct {
		op, body string
		valid    bool
	}{
		{"segment", `{"source_task_id":"source","include_mask_rle":true}`, true}, {"segment", `{"image_urls":["https://cdn.example/x"],"cache_only":true}`, true},
		{"segment", `{}`, false}, {"segment", `{"image_urls":["https://cdn.example/x"]}`, false}, {"segment", `{"image_urls":["https://cdn.example/x"],"cache_only":true,"refresh":false}`, false}, {"segment", `{"source_task_id":"source","image_urls":[]}`, false}, {"segment", `{"source_task_id":"source","n":1}`, false},
		{"region_edit", `{"boxes":[[0,0,1,1]],"n":1,"response_format":"url"}`, true}, {"region_edit", `{"boxes":[[40,689.6,945.9,1064.4]],"mask_size":[1792,1008]}`, true}, {"region_edit", `{"boxes":[[40,689.6,945.9,1064.4]],"mask_size":[1008,1792]}`, false}, {"region_edit", `{"boxes":[[0,0,15,15]]}`, false},
		{"region_edit", `{"selection_regions":[{"outer":{"points":[[0,0],[1,0],[1,1],[0,1]]},"holes":[{"points":[0.2,0.2,0.5,0.2,0.2,0.5]}]}],"object_indices":[0]}`, true}, {"region_edit", `{"selection_regions":[{"outer":{"points":[0,0,0.5,0.5,1,1]}}]}`, false}, {"region_edit", `{"selection_regions":[{"outer":{"points":[0,0,1,1,1,0,0,1]}}]}`, false}, {"region_edit", `{"selection_regions":[{"outer":{"points":[0,0,1,0,1,2]}}]}`, false},
		{"region_edit", `{"object_indices":[0,3]}`, true}, {"region_edit", `{"object_indices":[-1]}`, false}, {"region_edit", `{"object_indices":[0.5]}`, false}, {"region_edit", `{"object_indices":[]}`, false}, {"region_edit", `{"object_indices":[0],"claim_asset":true}`, false}, {"region_edit", `{"object_indices":[0],"billing_model_name":"x"}`, false}, {"unknown", `{}`, false},
	} {
		t.Run(c.op+"/"+c.body, func(t *testing.T) {
			f := map[string]any{"operation": c.op}
			if c.op == "region_edit" {
				f["image_id"] = "asset"
				f["prompt"] = "make it blue"
			}
			if e := json.Unmarshal([]byte(c.body), &f); e != nil {
				t.Fatal(e)
			}
			out, e := s.BuildPayload(f)
			if (e == nil) != c.valid {
				t.Fatal(out, e)
			}
			if c.valid && (out["model"] != s.UpstreamModel || out["operation"] != c.op) {
				t.Fatal(out)
			}
		})
	}
}
func TestAPIMartImageSpecRejectsUnownedFields(t *testing.T) {
	s, _ := LookupAPIMartImageSpec("muse-image-ext")
	for _, f := range []map[string]any{{"prompt": " "}, {"prompt": "p", "model": "flux-2-flex"}, {"prompt": "p", "n": "1"}, {"prompt": "p", "n": 1.5}, {"prompt": "p", "webhook": "https://client.example"}, {"prompt": "p", "image_urls": []string{"file:///reference.png"}}, {"prompt": "p", "image_urls": []string{"http://127.0.0.1/r.png"}}, {"prompt": "p", "image_urls": []string{"data:image/png;base64,invalid?"}}, {"prompt": "p", "image_urls": strings.Fields(strings.Repeat("https://cdn.example/r.png ", 10))}} {
		if _, err := s.BuildPayload(f); err == nil {
			t.Fatal("unexpected accept", f)
		}
	}
}
