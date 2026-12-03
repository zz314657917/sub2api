package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// The first writer commits 'submitting' before the POST. If the connection is
// lost before an upstream ID is durably recorded we cannot distinguish a lost
// acknowledgement from a lost submission: never retry that POST. After bind,
// all retries are read-only polls of precisely the original account/task.
func (s *OpenAIGatewayService) forwardMidjourneyAction(ctx context.Context, c *gin.Context, account *Account, r *OpenAIImagesRequest, mapped string) (*OpenAIForwardResult, error) {
	a := r.MJAction
	if a.store == nil || !a.owner.valid() {
		return nil, ErrImageTaskUnavailable
	}
	if account == nil || APIMartCredentialHash(account) == "" || !isAPIMartImagesHost(account) || !isAPIMartMidjourneyImageModel(account.GetMappedModel(firstNonEmptyString(mapped, r.Model))) || !mjAccountAllowed(ctx, account, a.owner.UserID) {
		return nil, ErrImageTaskNotFound
	}
	cred := APIMartCredentialHash(account)
	if a.parent != nil && (account.ID != a.parent.AccountID || cred != a.parent.CredentialHash) {
		return nil, ErrImageTaskNotFound
	}
	start := time.Now()
	base, err := s.validateUpstreamBaseURL(account.GetOpenAIBaseURL())
	if err != nil {
		return nil, ErrImageTaskUnavailable
	}
	token, _, err := s.GetAccessToken(ctx, account)
	if err != nil {
		return nil, ErrImageTaskUnavailable
	}
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	t, err := readMJ(ctx, a.store, a.id)
	if errors.Is(err, ErrImageTaskNotFound) {
		if a.existing {
			return nil, errMJConflict
		}
		if a.parent != nil && (a.parent.ExpiresAt <= start.Unix() || a.Name == "modal" && a.parent.ModalUntil <= start.Unix()) {
			return nil, errMJConflict
		}
		t = &MidjourneyTaskRecord{ID: a.id, Slot: a.slot, Action: a.Name, Owner: a.owner, AccountID: account.ID, CredentialHash: cred, Digest: a.digest, Status: "submitting", ExpiresAt: start.Add(mjTTL).Unix()}
		if err := mjCAS(ctx, a.store, t); err != nil {
			return nil, err
		}
		payload := maps.Clone(a.fields)
		if a.parent != nil {
			payload["task_id"] = a.parent.ProviderID
			if ref, ok := payload["custom_id"].(string); ok {
				wire, ok := a.parent.wireButton(ref)
				if !ok {
					return nil, errMJConflict
				}
				payload["custom_id"] = wire
			}
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, buildOpenAIEndpointURL(base, mjPrefix+a.Name), bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		raw, _, err := s.doAPIMartImagesRequest(req, proxy, account)
		if err != nil {
			return nil, mjSubmissionError(ctx, a, t, err)
		}
		rows := gjson.GetBytes(raw, "data")
		if rows.IsArray() && len(rows.Array()) != 1 {
			return nil, errMJConflict
		}
		id := extractAPIMartImageTaskID(raw)
		if !apimartIdentifier(id) {
			return nil, errMJConflict
		}
		t.ProviderID = id
		t.Status = "processing"
		if err := mjCAS(ctx, a.store, t); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if t.Owner != a.owner || t.CredentialHash != cred || t.AccountID != account.ID {
		return nil, ErrImageTaskNotFound
	} else if t.Digest != a.digest || t.Action != a.Name {
		return nil, errMJConflict
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Location", "/v1/midjourney/tasks/"+t.ID)
	switch t.Status {
	case "submitting":
		return nil, errMJConflict
	case "completed", "modal", "failed":
		return a.respond(c, t, start)
	case "processing":
	default:
		return nil, errMJConflict
	}
	imgs, pollErr := s.pollAPIMartImageTask(ctx, account, token, proxy, base, t.ProviderID, r, true)
	var public map[string]any
	switch {
	case errors.Is(pollErr, errMidjourneyModalReady) && a.Name == "inpaint":
		t.Status = "modal"
		t.ModalUntil = time.Unix(t.ExpiresAt, 0).Add(-mjTTL + 30*time.Minute).Unix()
		public = map[string]any{"expires_at": t.ModalUntil}
	case pollErr != nil:
		var terminal *apimartImageTerminalError
		if !errors.As(pollErr, &terminal) {
			return nil, infraerrors.New(502, "IMAGE_POLL_UNAVAILABLE", "could not read image task; retry with the same idempotency key")
		}
		t.Status = "failed"
		t.Credits = terminal.credits
		public = map[string]any{}
	default:
		t.Status = "completed"
		t.ImageCount = len(imgs)
		if n, ok := apimartImageResultsCreditsCost(imgs); ok {
			t.Credits = &n
		}
		out, err := buildAPIMartPublicImageResponse(imgs, r)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(out, &public); err != nil {
			return nil, err
		}
		if len(out) > 512<<10 {
			return nil, errors.New("image response exceeds task metadata limit")
		}
		t.Buttons = a.buttons
		if len(t.Buttons) > 0 {
			buttons := make([]map[string]string, 0, len(t.Buttons))
			for i, b := range t.Buttons {
				buttons = append(buttons, map[string]string{"custom_id": fmt.Sprintf("b_%d", i+1), "label": b.Label})
			}
			public["buttons"] = buttons
		}
	}
	public["task_id"] = t.ID
	public["status"] = t.Status
	t.Public, err = json.Marshal(public)
	if err != nil {
		return nil, err
	}
	if err = mjCAS(ctx, a.store, t); err != nil {
		return nil, err
	}
	return a.respond(c, t, start)
}
func mjAccountAllowed(ctx context.Context, account *Account, user int64) bool {
	return accountAllowedByAPIKeyPoolStrategy(ctx, account, user) || accountPoolStrategyIsPrivateFirst(ctx) && accountIsOwnedPrivatePoolAccount(account, user)
}
func mjSubmissionError(ctx context.Context, a *MidjourneyAction, t *MidjourneyTaskRecord, err error) error {
	var e *openAIImageStatusError
	if errors.As(err, &e) && e.StatusCode >= 400 && e.StatusCode < 500 {
		t.Status = "failed"
		t.Public, _ = json.Marshal(map[string]string{"status": "failed", "task_id": t.ID})
		if x := mjCAS(ctx, a.store, t); x != nil {
			return x
		}
		return infraerrors.New(e.StatusCode, "IMAGE_ACTION_REJECTED", "image action rejected")
	}
	return infraerrors.New(502, "IMAGE_ACTION_UNCONFIRMED", "submission acknowledgement unavailable; no automatic resubmission")
}
func (a *MidjourneyAction) respond(c *gin.Context, t *MidjourneyTaskRecord, start time.Time) (*OpenAIForwardResult, error) {
	// Completed tasks can be replayed after a crash between writing the result and
	// billing. The handler uses a stable, server-assigned billing request ID.
	var result *OpenAIForwardResult
	if t.Status == "completed" || (t.Status == "failed" && t.Credits != nil && *t.Credits > 0) {
		result = &OpenAIForwardResult{Model: "midjourney", UpstreamModel: "midjourney", RequestID: t.ID, APIMartTaskIDs: []string{t.ProviderID}, ImageCount: max(1, t.ImageCount), Duration: time.Since(start)}
		if t.Credits != nil {
			cost := *t.Credits / apimartCreditsPerCost
			result.APIMartTaskActualUSD = map[string]float64{t.ProviderID: cost}
			result.CostOverride = &CostBreakdown{TotalCost: cost, BillingMode: string(BillingModeImage)}
		}
	}
	c.Data(http.StatusOK, "application/json", t.Public)
	return result, nil
}
func (a *MidjourneyAction) BillingIdentity() (string, string) { return a.id, a.digest }
func (s *OpenAIGatewayService) CheckMidjourneyAccount(ctx context.Context, k *APIKey, t *MidjourneyTaskRecord) bool {
	if s == nil || s.accountRepo == nil || t == nil || !t.owned(k) {
		return false
	}
	a, err := s.accountRepo.GetByID(ctx, t.AccountID)
	return err == nil && a != nil && a.ID == t.AccountID && openAIStickyAccountMatchesGroup(a, k.GroupID) && mjAccountAllowed(ctx, a, k.UserID) && strings.TrimSpace(t.CredentialHash) != "" && APIMartCredentialHash(a) == t.CredentialHash
}
