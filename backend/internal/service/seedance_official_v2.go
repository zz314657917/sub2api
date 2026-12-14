package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
)

var errOfficialSeedanceTranslation = errors.New("request cannot be represented by the verified official Seedance contract")

// TranslateNativeSeedanceToOfficialV2 strictly maps the public native request to
// the verified V2 model-center contract. Unknown or lossy fields are rejected.
func TranslateNativeSeedanceToOfficialV2(body []byte, info SeedanceRequestInfo) ([]byte, SeedanceRequestInfo, error) {
	var invalid SeedanceRequestInfo
	if !unambiguousV2JSON(body, nil) {
		return nil, invalid, errOfficialSeedanceTranslation
	}
	upstream, ok := GlobalAIOPCV2OfficialSeedanceUpstreamModel(info.Model)
	if !ok {
		return nil, invalid, ErrGlobalAIOPCV2OfficialNotBound
	}
	model, _ := officialModelByPublic(info.Model)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, invalid, errOfficialSeedanceTranslation
	}
	allowed := map[string]bool{"model": true, "content": true, "resolution": true, "ratio": true, "duration": true, "seed": true, "generate_audio": true, "return_last_frame": true, "watermark": true}
	for key := range fields {
		if !allowed[key] {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	var requestedModel string
	if json.Unmarshal(fields["model"], &requestedModel) != nil || requestedModel != info.Model {
		return nil, invalid, errOfficialSeedanceTranslation
	}

	resolution := info.Resolution
	if raw, exists := fields["resolution"]; exists {
		if bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &resolution) != nil || resolution == "" {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	if resolution == "" {
		resolution = "720p"
	}
	if !model.allowsResolution(resolution) {
		return nil, invalid, ErrGlobalAIOPCV2OfficialNoMatchingSKU
	}
	ratio := "16:9"
	if raw, exists := fields["ratio"]; exists {
		if bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &ratio) != nil || ratio == "" {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	switch ratio {
	case "16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "adaptive":
	default:
		return nil, invalid, errOfficialSeedanceTranslation
	}

	duration, maxDuration := model.durations()
	if raw, exists := fields["duration"]; exists {
		if bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &duration) != nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	if duration < 4 || duration > maxDuration {
		return nil, invalid, errOfficialSeedanceTranslation
	}
	seed := int64(-1)
	if raw, exists := fields["seed"]; exists {
		if bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &seed) != nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	generateAudio := true
	if raw, exists := fields["generate_audio"]; exists {
		if bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &generateAudio) != nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}

	returnLastFrameSupported := model.standard || info.Model == "doubao-seedance-2-0-mini-260615"
	returnLastFrame := info.Model == "doubao-seedance-2-0-mini-260615"
	if raw, exists := fields["return_last_frame"]; exists {
		if !returnLastFrameSupported || bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &returnLastFrame) != nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	watermarkSupported := info.Model == "doubao-seedance-2-0-260128" || info.Model == "doubao-seedance-2-0-fast-260128"
	watermark := false
	if raw, exists := fields["watermark"]; exists {
		if !watermarkSupported || bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, &watermark) != nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}

	content, ok := rawArray(fields["content"])
	if !ok || len(content) == 0 {
		return nil, invalid, errOfficialSeedanceTranslation
	}
	var prompts []string
	var firstImages, lastImages, references, videos, audios []string
	mediaSeen := false
	for _, raw := range content {
		var item map[string]json.RawMessage
		if json.Unmarshal(raw, &item) != nil || item == nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
		for key := range item {
			if key != "type" && key != "role" && key != "text" && key != "image_url" && key != "video_url" && key != "audio_url" {
				return nil, invalid, errOfficialSeedanceTranslation
			}
		}
		var typ, role string
		if json.Unmarshal(item["type"], &typ) != nil {
			return nil, invalid, errOfficialSeedanceTranslation
		}
		if rawRole := item["role"]; len(rawRole) != 0 && (bytes.Equal(rawRole, []byte("null")) || json.Unmarshal(rawRole, &role) != nil) {
			return nil, invalid, errOfficialSeedanceTranslation
		}
		switch typ {
		case "text":
			if mediaSeen || len(item) != 2 || item["text"] == nil {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			var text string
			if bytes.Equal(item["text"], []byte("null")) || json.Unmarshal(item["text"], &text) != nil || role != "" {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			prompts = append(prompts, text)
		case "image_url":
			mediaSeen = true
			if len(item) != 2+boolCount(item["role"] != nil) || item["image_url"] == nil {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			value, err := rawMediaURL(item["image_url"])
			if err != nil {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			switch role {
			case "", "first_frame":
				firstImages = append(firstImages, value)
			case "last_frame":
				lastImages = append(lastImages, value)
			case "reference_image":
				references = append(references, value)
			default:
				return nil, invalid, errOfficialSeedanceTranslation
			}
		case "video_url":
			mediaSeen = true
			if len(item) != 2+boolCount(item["role"] != nil) || item["video_url"] == nil || role != "reference_video" {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			value, err := rawMediaURL(item["video_url"])
			if err != nil || !validSeedanceVideoReference(value) {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			videos = append(videos, value)
		case "audio_url":
			mediaSeen = true
			if len(item) != 2+boolCount(item["role"] != nil) || item["audio_url"] == nil || role != "reference_audio" {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			value, err := rawMediaURL(item["audio_url"])
			if err != nil {
				return nil, invalid, errOfficialSeedanceTranslation
			}
			audios = append(audios, value)
		default:
			return nil, invalid, errOfficialSeedanceTranslation
		}
	}
	prompt := strings.Join(prompts, "\n")
	imageCount := len(firstImages) + len(lastImages) + len(references)
	if strings.TrimSpace(prompt) == "" || len(firstImages) > 1 || len(lastImages) > 1 || imageCount > 9 || len(videos) > 3 || len(audios) > 3 ||
		(len(lastImages) > 0 && len(firstImages) == 0) ||
		((len(firstImages) != 0 || len(lastImages) != 0) && (len(references)+len(videos)+len(audios) != 0)) ||
		(len(audios) > 0 && len(references)+len(videos) == 0) {
		return nil, invalid, ErrGlobalAIOPCV2OfficialNoMatchingSKU
	}

	out := map[string]any{"model": upstream, "prompt": prompt, "duration": duration, "seed": seed, "generate_audio": generateAudio, "resolution": resolution, "aspect_ratio": ratio}
	if len(firstImages) > 0 {
		out["first_image"] = firstImages
	}
	if len(lastImages) > 0 {
		out["last_image"] = lastImages
	}
	if len(references) > 0 {
		out["reference_images"] = references
	}
	if len(videos) > 0 {
		out["reference_videos"] = videos
	}
	if len(audios) > 0 {
		out["reference_audios"] = audios
	}
	if _, exists := fields["watermark"]; exists {
		out["watermark"] = watermark
	}
	if _, exists := fields["return_last_frame"]; exists {
		out["return_last_frame"] = returnLastFrame
	}
	translated, err := json.Marshal(out)
	if err != nil {
		return nil, invalid, errOfficialSeedanceTranslation
	}
	info.DurationSeconds = duration
	info.Prompt, info.Resolution, info.HasReferenceVideo = prompt, resolution, len(videos) > 0
	return translated, info, nil
}

func boolCount(v bool) int {
	if v {
		return 1
	}
	return 0
}

// SelectOfficialSeedanceCreateAccount looks only at accounts with an explicit
// verified official-SKU binding. Once an eligible binding exists, callers must
// not continue into the native route when it is temporarily unschedulable.
func (s *OpenAIGatewayService) SelectOfficialSeedanceCreateAccount(ctx context.Context, groupID *int64, info SeedanceRequestInfo, userID int64, multiplier GlobalAIOPCV2Multiplier) (*AccountSelectionResult, bool, error) {
	publicModel := info.Model
	_, ok := GlobalAIOPCV2OfficialSeedanceUpstreamModel(publicModel)
	if !ok || s == nil || s.accountRepo == nil || groupID == nil || *groupID <= 0 || userID <= 0 {
		return nil, false, ErrNoAvailableAccounts
	}
	ctx = s.withOpenAIQuotaAutoPauseContext(withAccountPoolUserID(ctx, userID))
	pinnedID, pinned := pinnedAccountIDFromContext(ctx)
	var accounts []Account
	if pinned {
		a, err := s.accountRepo.GetByID(ctx, pinnedID)
		if err != nil {
			return nil, false, err
		}
		if a != nil {
			accounts = append(accounts, *a)
		}
	} else {
		var err error
		accounts, err = s.accountRepo.ListAllByGroup(ctx, *groupID)
		if err != nil {
			return nil, false, err
		}
		strategy, _ := accountPoolStrategyFromContext(ctx)
		pool := NormalizeAccountPoolStrategy(strategy)
		if pool != AccountPoolStrategySharedOnly {
			private, err := listPrivatePoolSchedulableAccounts(ctx, s.accountRepo, userID, []string{PlatformOpenAI})
			if err != nil {
				return nil, false, err
			}
			accounts = append(accounts, private...)
		}
	}
	seen := map[int64]bool{}
	hasBinding := false
	var quoteErr error
	for i := range accounts {
		a := &accounts[i]
		if a.ID <= 0 || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		if !HasGlobalAIOPCV2OfficialSeedanceRule(a, publicModel) {
			continue
		}
		private := !pinned && accountIsOwnedPrivatePoolAccount(a, userID) &&
			(accountPoolStrategyUsesPrivateOnly(ctx) || accountPoolStrategyIsPrivateFirst(ctx))
		if !private && !openAIStickyAccountMatchesGroup(a, groupID) {
			continue
		}
		if !pinned && !accountAllowedByAPIKeyPoolStrategy(ctx, a, userID) {
			continue
		}
		// An existing official SKU selection always suppresses native fallback,
		// even when it is stopped or stale. Only active, exact model mappings
		// enter the scheduler; all other cases fail closed here.
		hasBinding = true
		if !IsGlobalAIOPCV2OfficialSeedanceBound(a, publicModel) || !HasGlobalAIOPCV2OfficialSeedanceModelMapping(a, publicModel) {
			continue
		}
		// Different accounts may be approved for different resolutions or media.
		// Check before taking a slot; revalidate the selected account before reserve.
		if _, err := QuoteGlobalAIOPCV2OfficialSeedance(a, info, multiplier); err != nil {
			if quoteErr == nil || errors.Is(quoteErr, ErrGlobalAIOPCV2OfficialNoMatchingSKU) {
				quoteErr = err
			}
			continue
		}
		selection, err := s.SelectGlobalAIOPCV2TaskAccount(ctx, groupID, a.ID, publicModel, userID)
		if err == nil && selection != nil && selection.Account != nil {
			return selection, true, nil
		}
		if err != nil && !isAccountPoolNoAvailableError(err) {
			return nil, true, err
		}
	}
	if !hasBinding {
		return nil, false, nil
	}
	if quoteErr != nil {
		return nil, true, quoteErr
	}
	return nil, true, ErrNoAvailableAccounts
}

func rawArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	var values []json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, false
	}
	return values, true
}

func rawMediaURL(raw json.RawMessage) (string, error) {
	var item map[string]json.RawMessage
	if json.Unmarshal(raw, &item) != nil || item == nil || len(item) != 1 {
		return "", errOfficialSeedanceTranslation
	}
	var value string
	if json.Unmarshal(item["url"], &value) != nil || strings.TrimSpace(value) == "" {
		return "", errOfficialSeedanceTranslation
	}
	return value, nil
}
