package service

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const GrokActionModel = "grok-imagine-2.0-ext"
const grokTaskPrefix = "imgtask_grok_"

func IsGrokTaskID(id string) bool {
	suffix, ok := strings.CutPrefix(id, grokTaskPrefix)
	if !ok || len(suffix) != 32 {
		return false
	}
	_, err := hex.DecodeString(suffix)
	return err == nil
}

type GrokBoundAction struct {
	operation, parentID, id, digest, slot string
	fields                                map[string]any
	owner                                 MidjourneyOwner
	parent                                *MidjourneyTaskRecord
	existing                              bool
	tasks                                 *ImageTaskService
	accepted                              func(*ImageTask)
}

func (a *GrokBoundAction) BillingIdentity() (string, string) { return a.id, a.digest }

func ParseGrokBoundRequest(operation, parentID string, body []byte) (*OpenAIImagesRequest, error) {
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, errors.New("expected JSON object")
	}
	if imHas(fields, "operation source_task_id image_id task_id account_id webhook") {
		return nil, errors.New("operation and private identifiers cannot be supplied")
	}
	if n, ok := fields["n"]; ok && imInt(n, 0) != 1 {
		return nil, errors.New("editable tasks require one image")
	}
	spec, ok := LookupAPIMartImageSpec(GrokActionModel)
	if !ok {
		return nil, ErrImageTaskUnavailable
	}
	probe := maps.Clone(fields)
	switch operation {
	case "generate":
		if parentID != "" || imText(fields["model"]) != GrokActionModel {
			return nil, errors.New("invalid generation model")
		}
	case "segment", "region_edit":
		if !IsGrokTaskID(parentID) {
			return nil, ErrImageTaskNotFound
		}
		probe["operation"] = operation
		if operation == "segment" {
			probe["source_task_id"] = "local-parent"
		} else {
			probe["image_id"] = "local-parent"
		}
	default:
		return nil, ErrImageTaskNotFound
	}
	if _, err := spec.BuildPayload(probe); err != nil {
		return nil, err
	}
	refs, _ := imStrings(fields["image_urls"])
	size := imText(fields["size"])
	return &OpenAIImagesRequest{Model: GrokActionModel, ExplicitModel: true, Body: body, Endpoint: openAIImagesGenerationsEndpoint, N: 1, Size: size, SizeTier: normalizeOpenAIImageSizeTier(size), Prompt: imText(fields["prompt"]), InputImageURLs: refs, ContentType: "application/json", RequiredCapability: openAIImagesCapabilityCatalog, GrokAction: &GrokBoundAction{operation: operation, parentID: parentID, fields: fields}}, nil
}
func readGrokBound(ctx context.Context, store MidjourneyTaskStore, id string) (*MidjourneyTaskRecord, error) {
	if !IsGrokTaskID(id) {
		return nil, ErrImageTaskNotFound
	}
	t, err := store.GetMJ(ctx, id)
	if err != nil {
		if errors.Is(err, ErrImageTaskNotFound) {
			return nil, err
		}
		return nil, ErrImageTaskUnavailable.WithCause(err)
	}
	if t == nil || t.ID != id || t.ExpiresAt <= time.Now().Unix() || t.Model != GrokActionModel {
		return nil, ErrImageTaskNotFound
	}
	return t, nil
}
func (s *ImageTaskService) GetGrokBound(ctx context.Context, key *APIKey, id string, gateway *OpenAIGatewayService) (*ImageTask, error) {
	store := s.midjourneyStore()
	if store == nil {
		return nil, ErrImageTaskUnavailable
	}
	t, err := readGrokBound(ctx, store, id)
	if err != nil {
		return nil, err
	}
	if !gateway.CheckMidjourneyAccount(ctx, key, t) {
		return nil, ErrImageTaskNotFound
	}
	return grokView(t), nil
}
func grokView(t *MidjourneyTaskRecord) *ImageTask {
	return &ImageTask{ID: t.ID, TaskID: t.ID, Object: "image.generation.task", Status: t.Status, Result: t.Public, ImageURL: firstImageTaskURL(t.Public), CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt}
}
func (s *ImageTaskService) PrepareGrokBound(ctx context.Context, k *APIKey, a *GrokBoundAction, idem string, accepted func(*ImageTask)) (context.Context, error) {
	store := s.midjourneyStore()
	if store == nil {
		return ctx, ErrImageTaskUnavailable
	}
	o := MidjourneyOwnerFromKey(k)
	if !o.valid() {
		return ctx, ErrImageTaskNotFound
	}
	if idem == "" && a.operation == "generate" {
		idem = uuid.NewString()
	}
	if len(idem) > 128 || !apimartIdentifier(idem) {
		return ctx, infraerrors.New(400, "INVALID_IDEMPOTENCY_KEY", "a valid Idempotency-Key is required")
	}
	a.tasks = s
	a.owner = o
	a.accepted = accepted
	a.slot = mjHash(fmt.Sprintf("grok:%d:%d:%d:%s", o.UserID, o.KeyID, o.GroupID, idem))
	body, _ := json.Marshal(a.fields)
	a.digest = mjHash(a.operation + "\x00" + a.parentID + "\x00" + string(body))
	id, err := store.LookupMJSlot(ctx, a.slot)
	if err != nil {
		return ctx, ErrImageTaskUnavailable.WithCause(err)
	}
	var pin int64
	if id != "" {
		a.existing = true
		a.id = id
		t, err := readGrokBound(ctx, store, id)
		if err != nil {
			return ctx, err
		}
		if !t.owned(k) {
			return ctx, ErrImageTaskNotFound
		}
		if t.Digest != a.digest {
			return ctx, errMJConflict
		}
		pin = t.AccountID
	} else {
		a.id = grokTaskPrefix + strings.ReplaceAll(uuid.NewString(), "-", "")
		if a.parentID != "" {
			p, err := readGrokBound(ctx, store, a.parentID)
			if err != nil {
				return ctx, err
			}
			if !p.owned(k) {
				return ctx, ErrImageTaskNotFound
			}
			if p.Status != "completed" {
				return ctx, errMJConflict
			}
			switch a.operation {
			case "segment":
				if p.Action != "generate" && p.Action != "region_edit" || !apimartIdentifier(p.ProviderID) {
					return ctx, errMJConflict
				}
			case "region_edit":
				if (p.Action != "segment" && p.Action != "region_edit") || !apimartIdentifier(p.AssetID) {
					return ctx, errMJConflict
				}
				indices, _ := a.fields["object_indices"].([]any)
				for _, idx := range indices {
					if !slices.Contains(p.ObjectIndices, imInt(idx, -1)) {
						return ctx, infraerrors.New(400, "INVALID_SELECTION", "object index not found in parent segment")
					}
				}
			}
			a.parent = p
			pin = p.AccountID
		}
	}
	if pin > 0 {
		if existing, ok := pinnedAccountIDFromContext(ctx); ok && existing != pin {
			return ctx, ErrImageTaskNotFound
		}
		ctx = context.WithValue(ctx, ctxkey.APIKeyPinnedAccountID, pin)
	}
	return ctx, nil
}
func (s *OpenAIGatewayService) forwardGrokBound(ctx context.Context, c *gin.Context, account *Account, r *OpenAIImagesRequest, mapped string) (*OpenAIForwardResult, error) {
	a := r.GrokAction
	store := a.tasks.midjourneyStore()
	if store == nil || !a.owner.valid() {
		return nil, ErrImageTaskUnavailable
	}
	credential := APIMartCredentialHash(account)
	if credential == "" || account.GetMappedModel(firstNonEmptyString(mapped, r.Model)) != GrokActionModel || !openAIStickyAccountMatchesGroup(account, &a.owner.GroupID) || !mjAccountAllowed(ctx, account, a.owner.UserID) {
		return nil, ErrImageTaskNotFound
	}
	p := a.parent
	if p != nil && (p.AccountID != account.ID || credential != p.CredentialHash || p.ExpiresAt <= time.Now().Unix()) {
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
	t, err := readGrokBound(ctx, store, a.id)
	if errors.Is(err, ErrImageTaskNotFound) && !a.existing {
		fields := maps.Clone(a.fields)
		if p != nil {
			fields["operation"] = a.operation
			if a.operation == "segment" {
				fields["source_task_id"] = p.ProviderID
			} else {
				fields["image_id"] = p.AssetID
			}
		}
		spec, _ := LookupAPIMartImageSpec(GrokActionModel)
		payload, err := spec.BuildPayload(fields)
		if err != nil {
			return nil, err
		}
		wire, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		t = &MidjourneyTaskRecord{ID: a.id, Slot: a.slot, Model: GrokActionModel, Action: a.operation, Owner: a.owner, AccountID: account.ID, CredentialHash: credential, Digest: a.digest, Status: "submitting", CreatedAt: start.Unix(), ExpiresAt: start.Add(mjTTL).Unix()}
		if err = mjCAS(ctx, store, t); err != nil {
			return nil, err
		}
		ids, _, err := s.submitAPIMartImageTask(ctx, account, token, proxy, base, GrokActionModel, wire, true)
		if err != nil {
			return nil, mjSubmissionError(ctx, &MidjourneyAction{store: store}, t, err)
		}
		if len(ids) != 1 {
			return nil, errMJConflict
		}
		t.ProviderID = ids[0]
		t.Status = "processing"
		if err = mjCAS(ctx, store, t); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if t.Owner != a.owner || t.AccountID != account.ID || t.CredentialHash != credential {
		return nil, ErrImageTaskNotFound
	} else if t.Digest != a.digest || t.Status == "submitting" {
		return nil, errMJConflict
	}
	if a.accepted != nil {
		a.accepted(grokView(t))
	}
	if t.Status == "processing" {
		out, err := s.pollGrokAction(ctx, account, token, proxy, base, t.ProviderID, a.operation)
		if err != nil {
			var term *apimartImageTerminalError
			if !errors.As(err, &term) {
				return nil, infraerrors.New(502, "IMAGE_POLL_UNAVAILABLE", "retry the same request to resume polling")
			}
			t.Status = "failed"
			t.Credits = term.credits
		} else {
			var projected any = out.Public
			if a.operation == "segment" {
				projected = out.Public["result"]
			}
			public, err := json.Marshal(projected)
			if err != nil || len(public) > 2<<20 {
				return nil, ErrImageTaskUnavailable
			}
			if a.operation != "segment" {
				u, enabled := a.tasks.current()
				if !enabled || u == nil {
					return nil, ErrImageTaskUnavailable
				}
				public, err = u.Rewrite(ctx, t.ID, public)
				if err != nil {
					return nil, ErrImageTaskUnavailable.WithCause(err)
				}
			}
			t.Status = "completed"
			t.AssetID = out.AssetID
			t.ObjectIndices = out.ObjectIndices
			t.ImageCount = out.ImageCount
			t.Credits = out.Credits
			t.Public = public
		}
		if err = mjCAS(ctx, store, t); err != nil {
			return nil, err
		}
	}
	c.JSON(http.StatusOK, grokView(t))
	if t.Status == "failed" && t.ProviderID == "" {
		return nil, nil
	}
	result := &OpenAIForwardResult{Model: GrokActionModel, UpstreamModel: GrokActionModel, RequestID: t.ID, ImageCount: max(1, t.ImageCount), APIMartTaskIDs: []string{t.ProviderID}, Duration: time.Since(start)}
	if t.Status == "failed" {
		result.ImageCount = 0
		result.ImageProcurementOnly = true
	}
	if t.Credits != nil {
		usd := *t.Credits / apimartCreditsPerCost
		result.APIMartTaskActualUSD = map[string]float64{t.ProviderID: usd}
		result.CostOverride = &CostBreakdown{TotalCost: usd, BillingMode: string(BillingModeImage)}
	}
	return result, nil
}
