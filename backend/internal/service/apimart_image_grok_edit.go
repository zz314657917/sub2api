package service

import "strings"

// Grok 2.0 Ext layer-region-edit: mutually distinct request bodies on the generation endpoint.
// IDs are opaque here. Parent task / asset access must be authorized by the gateway.
var grokEditFields = map[string]map[string]imageField{
	"segment":     {"operation": {kind: "text"}, "nsfw_check": {kind: "bool"}, "source_task_id": {kind: "text"}, "image_urls": {kind: "refs"}, "include_mask_rle": {kind: "bool"}, "cache_only": {kind: "bool"}, "cached_only": {kind: "bool"}, "refresh": {kind: "bool"}},
	"region_edit": {"operation": {kind: "text"}, "nsfw_check": {kind: "bool"}, "image_id": {kind: "text"}, "prompt": {kind: "text"}, "selection_regions": {kind: "array"}, "boxes": {kind: "array"}, "object_indices": {kind: "array"}, "mask_size": {kind: "array"}, "n": {kind: "int", min: 1, max: 1}, "claim_asset": {kind: "bool"}, "stream": {kind: "bool"}, "response_format": {kind: "enum", choices: "url"}},
}

func validateGrokEdit(op string, f map[string]any) error {
	if op == "segment" {
		source, uploaded := imHas(f, "source_task_id"), imHas(f, "image_urls")
		if source == uploaded {
			return badImageField("choose exactly one of source_task_id and image_urls")
		}
		if source && strings.TrimSpace(imText(f["source_task_id"])) == "" {
			return badImageField("source_task_id")
		}
		if uploaded {
			urls, _ := imStrings(f["image_urls"])
			if len(urls) != 1 || !imTrue(f["cache_only"]) || imHas(f, "cached_only refresh") {
				return badImageField("one image_url with cache_only=true; omit cached_only and refresh")
			}
		}
		return nil
	}
	if strings.TrimSpace(imText(f["image_id"])) == "" || strings.TrimSpace(imText(f["prompt"])) == "" {
		return badImageField("region_edit requires image_id and prompt")
	}
	if imTrue(f["claim_asset"]) || imTrue(f["stream"]) {
		return badImageField("claim_asset or stream")
	}
	height, width := 0, 0
	if dims, ok := f["mask_size"].([]any); ok {
		if len(dims) != 2 {
			return badImageField("mask_size")
		}
		height, width = imInt(dims[0], 0), imInt(dims[1], 0)
		if height <= 0 || width <= 0 {
			return badImageField("mask_size must be [height,width]")
		}
	}
	boxes, _ := f["boxes"].([]any)
	indices, _ := f["object_indices"].([]any)
	regions, _ := f["selection_regions"].([]any)
	if len(boxes)+len(indices)+len(regions) == 0 {
		return badImageField("region_edit requires a non-empty selection")
	}
	for _, v := range indices {
		if imInt(v, -1) < 0 {
			return badImageField("object_indices")
		}
	}
	for _, v := range boxes {
		a, ok := v.([]any)
		if !ok || len(a) != 4 {
			return badImageField("boxes")
		}
		var xy [4]float64
		for i, v := range a {
			xy[i], ok = imNum(v)
			if !ok || xy[i] < 0 {
				return badImageField("boxes")
			}
		}
		if xy[0] >= xy[2] || xy[1] >= xy[3] {
			return badImageField("boxes")
		}
		if (xy[2] > 1 || xy[3] > 1) && (width == 0 || xy[2] > float64(width) || xy[3] > float64(height)) {
			return badImageField("pixel boxes require matching mask_size")
		}
	}
	if len(regions) > 16 {
		return badImageField("selection_regions")
	}
	for _, r := range regions {
		o, ok := r.(map[string]any)
		if !ok || !imKeys(o, "outer holes") || !validGrokRing(o["outer"]) {
			return badImageField("selection_regions.outer")
		}
		if v, found := o["holes"]; found {
			holes, ok := v.([]any)
			if !ok {
				return badImageField("selection_regions.holes")
			}
			for _, h := range holes {
				if !validGrokRing(h) {
					return badImageField("selection_regions.holes")
				}
			}
		}
	}
	return nil
}

type grokPoint struct{ x, y float64 }

func validGrokRing(v any) bool {
	o, ok := v.(map[string]any)
	if !ok || !imKeys(o, "points") {
		return false
	}
	a, ok := o["points"].([]any)
	if !ok || len(a) < 3 || len(a) > 800 {
		return false
	}
	ring := make([]grokPoint, 0, len(a)/2)
	_, nested := a[0].([]any)
	for i := 0; i < len(a); {
		var x, y any
		if nested {
			p, ok := a[i].([]any)
			if !ok || len(p) != 2 {
				return false
			}
			x, y = p[0], p[1]
			i++
		} else {
			if i+1 >= len(a) {
				return false
			}
			x, y = a[i], a[i+1]
			i += 2
		}
		xx, okX := imNum(x)
		yy, okY := imNum(y)
		if !okX || !okY || xx < 0 || xx > 1 || yy < 0 || yy > 1 {
			return false
		}
		ring = append(ring, grokPoint{xx, yy})
	}
	if len(ring) > 1 && ring[0] == ring[len(ring)-1] {
		ring = ring[:len(ring)-1]
	}
	if len(ring) < 3 || len(ring) > 400 {
		return false
	}
	var area float64
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		if p == q {
			return false
		}
		area += p.x*q.y - q.x*p.y
		for j := i + 2; j < len(ring); j++ {
			if i == 0 && j == len(ring)-1 {
				continue
			}
			if grokEdgesIntersect(p, q, ring[j], ring[(j+1)%len(ring)]) {
				return false
			}
		}
	}
	return area != 0
}
func grokEdgesIntersect(a, b, c, d grokPoint) bool {
	orient := func(a, b, c grokPoint) float64 { return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x) }
	on := func(a, b, p grokPoint) bool {
		return (a.x <= p.x && p.x <= b.x || b.x <= p.x && p.x <= a.x) && (a.y <= p.y && p.y <= b.y || b.y <= p.y && p.y <= a.y)
	}
	o1, o2, o3, o4 := orient(a, b, c), orient(a, b, d), orient(c, d, a), orient(c, d, b)
	return (o1 < 0 && o2 > 0 || o1 > 0 && o2 < 0) && (o3 < 0 && o4 > 0 || o3 > 0 && o4 < 0) || o1 == 0 && on(a, b, c) || o2 == 0 && on(a, b, d) || o3 == 0 && on(c, d, a) || o4 == 0 && on(c, d, b)
}
