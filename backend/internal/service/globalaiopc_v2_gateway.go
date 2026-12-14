package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

const GlobalAIOPCV2TasksPath = "/v2/model-center/tasks"

func IsGlobalAIOPCV2TaskID(id string) bool { return isSafeUpstreamPathSegment(id) }

func IsGlobalAIOPCV2TasksPath(path string) bool {
	path, _, _ = strings.Cut(path, "?")
	if path == GlobalAIOPCV2TasksPath {
		return true
	}
	id, ok := strings.CutPrefix(path, GlobalAIOPCV2TasksPath+"/")
	return ok && (isSafeUpstreamPathSegment(id) || id == ":task_id")
}

// Forward original bytes, but reject duplicate keys before interpreting routing,
// moderation or accounting fields (JSON parsers disagree on first/last wins).
func unambiguousV2JSON(body []byte, visitKey func(string)) bool {
	if !utf8.Valid(body) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	var value func(int) bool
	value = func(depth int) bool {
		if depth > 64 {
			return false
		}
		t, e := d.Token()
		if e != nil {
			return false
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return true
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				s, ok := k.(string)
				if e != nil || !ok || seen[s] {
					return false
				}
				seen[s] = true
				if visitKey != nil {
					visitKey(s)
				}
				if !value(depth + 1) {
					return false
				}
			}
		case '[':
			for d.More() {
				if !value(depth + 1) {
					return false
				}
			}
		default:
			return false
		}
		_, e = d.Token()
		return e == nil
	}
	if !value(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

var v2CallbackKeyNormalizer = strings.NewReplacer("_", "", "-", "")

func ParseGlobalAIOPCV2Request(body []byte) (SeedanceRequestInfo, error) {
	var info SeedanceRequestInfo
	var fields map[string]json.RawMessage
	// Requests are sent as original bytes, including vendor-specific options.
	// Reject callback destinations even inside an options object: a delivery
	// from the vendor would bypass the gateway's public response projection.
	callback := false
	inspect := func(key string) {
		if callback {
			return
		}
		switch v2CallbackKeyNormalizer.Replace(strings.ToLower(key)) {
		case "callback", "callbackurl", "callbackuri", "webhook", "webhookurl", "webhookuri", "notifyurl", "notificationurl":
			callback = true
		}
	}
	if !unambiguousV2JSON(body, inspect) || json.Unmarshal(body, &fields) != nil || fields == nil {
		return info, errors.New("body must be an unambiguous JSON object")
	}
	if callback {
		return info, errors.New("Direct task callbacks are not supported; query the task using its id")
	}
	if json.Unmarshal(fields["model"], &info.Model) != nil || strings.TrimSpace(info.Model) != info.Model || info.Model == "" {
		return info, errors.New("model is required")
	}
	if in, ok := fields["prompt"]; ok && (string(in) == "null" || json.Unmarshal(in, &info.Prompt) != nil) {
		return info, errors.New("prompt must be a string")
	}
	for _, key := range []string{"reference_images", "first_image", "last_image", "image", "image_url", "images"} {
		if in, ok := fields[key]; ok && string(in) != "null" {
			var s string
			var ss []string
			if json.Unmarshal(in, &s) == nil {
				ss = []string{s}
			} else if json.Unmarshal(in, &ss) != nil {
				return info, errors.New("invalid reference image format")
			}
			info.InputImageURLs = append(info.InputImageURLs, ss...)
		}
	}
	return info, nil
}

func GlobalAIOPCV2CreatedID(body []byte) (string, error) {
	var r map[string]json.RawMessage
	var id string
	if !unambiguousV2JSON(body, nil) || json.Unmarshal(body, &r) != nil || json.Unmarshal(r["id"], &id) != nil || !isSafeUpstreamPathSegment(id) {
		return "", errors.New("invalid upstream task ID")
	}
	return id, nil
}

// V2's `task_id` may name the underlying vendor job; only `id` is the public
// resource. The published V2 contract does not attest to a failed-job refund.
func observeGlobalAIOPCV2(ctx context.Context, ledger GlobalAIOPCV2Ledger, task *GlobalAIOPCV2Task, body []byte) error {
	id, e := GlobalAIOPCV2CreatedID(body)
	if e != nil || id != task.TaskID {
		return errors.New("upstream task identity mismatch")
	}
	var r map[string]json.RawMessage
	_ = json.Unmarshal(body, &r)
	var status string
	_ = json.Unmarshal(r["status"], &status)
	var terminal GlobalAIOPCV2Terminal
	switch status {
	case "processing", "queued":
		return nil
	case "completed":
		terminal.Status = "succeeded"
	case "failed":
		terminal.Status = "failed"
	default:
		return errors.New("unrecognized upstream task status")
	}
	if raw := r["amount"]; len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		v := string(raw)
		if raw[0] == '"' {
			_ = json.Unmarshal(raw, &v)
		}
		terminal.Amount = &v
	}
	_, err := ledger.Observe(ctx, task.ID, task.AccountID, id, terminal)
	return err
}

func ResolveGlobalAIOPCV2BoundKey(key *APIKey, t *GlobalAIOPCV2Task) (*APIKey, bool) {
	if key == nil || !seedancePrincipal(key, key.User) || t == nil || t.UserID != key.UserID || t.APIKeyID != key.ID || t.AccountID <= 0 || t.GroupID <= 0 || (key.PinnedAccountID > 0 && key.PinnedAccountID != t.AccountID) {
		return nil, false
	}
	g := key.routeGroupsByID()[t.GroupID]
	if g == nil || !g.IsActive() || g.Platform != PlatformOpenAI || g.EffectiveRoutingScope() != GroupRoutingScopeVideo || key.IsRouteGroupUnavailable(t.GroupID) || !key.User.CanBindGroup(t.GroupID, g.IsExclusive) {
		return nil, false
	}
	if len(key.MultiGroupRoutes) == 0 {
		model := t.Snapshot.ModelKey
		if t.Snapshot.OfficialSeedance {
			model = t.Snapshot.PublicModel
		}
		if key.GroupID == nil || *key.GroupID != t.GroupID || (len(NormalizeGroupModelMatchPatterns(g.ModelMatchPatterns)) > 0 && !g.MatchesModel(model)) {
			return nil, false
		}
		return key, true
	}
	model := t.Snapshot.ModelKey
	if t.Snapshot.OfficialSeedance {
		model = t.Snapshot.PublicModel
	}
	for _, r := range key.MultiGroupRoutes {
		if r.Enabled && r.GroupID == t.GroupID && apiKeyRouteMatchesModelRequest(r, g, model, false) {
			k := *key
			k.GroupID, k.Group = &t.GroupID, g
			if key.GroupID == nil || *key.GroupID != t.GroupID {
				u := *key.User
				u.UserGroupRPMOverride, u.UserGroupRPMOverrideGroupID = nil, 0
				k.User = &u
			}
			return &k, true
		}
	}
	return nil, false
}

func (s *OpenAIGatewayService) GlobalAIOPCV2Multiplier(ctx context.Context) GlobalAIOPCV2Multiplier {
	return NewGlobalAIOPCV2Multiplier(ctx, s.settingService)
}

func (s *OpenAIGatewayService) GlobalAIOPCV2OfficialMultiplier(ctx context.Context) GlobalAIOPCV2Multiplier {
	return NewGlobalAIOPCV2OfficialMultiplier(ctx, s.settingService)
}

func (s *OpenAIGatewayService) LoadGlobalAIOPCV2BoundAccount(ctx context.Context, id, groupID int64) (*Account, error) {
	a, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil || a.ID != id || !a.IsGlobalAIOPCV2() || !openAIStickyAccountMatchesGroup(a, &groupID) {
		return nil, ErrNoAvailableAccounts
	}
	return a, nil
}

func (s *OpenAIGatewayService) QueryGlobalAIOPCV2Task(ctx context.Context, ledger GlobalAIOPCV2Ledger, account *Account, task *GlobalAIOPCV2Task) (*GlobalAIOPCV2Response, error) {
	if task == nil || account == nil || account.ID != task.AccountID || !task.Snapshot.MatchesAccount(account) {
		return nil, ErrNoAvailableAccounts
	}
	resp, err := s.GetGlobalAIOPCV2Task(ctx, account, task.TaskID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := observeGlobalAIOPCV2(ctx, ledger, task, resp.Body); err != nil {
			return nil, err
		}
	}
	return resp, nil
}
