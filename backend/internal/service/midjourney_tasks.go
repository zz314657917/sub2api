package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

// A separate Redis namespace prevents the ordinary /images/tasks projection
// (which has different ownership semantics) from exposing an action task.
type MidjourneyTaskStore interface {
	GetMJ(context.Context, string) (*MidjourneyTaskRecord, error)
	LookupMJSlot(context.Context, string) (string, error)
	// CAS creates on revision 0 and never changes the original expiration.
	CompareAndSwapMJ(context.Context, *MidjourneyTaskRecord, int64) (bool, error)
}

type MidjourneyOwner struct{ UserID, KeyID, GroupID int64 }

func MidjourneyOwnerFromKey(k *APIKey) MidjourneyOwner {
	if k == nil || k.GroupID == nil {
		return MidjourneyOwner{}
	}
	return MidjourneyOwner{k.UserID, k.ID, *k.GroupID}
}
func (o MidjourneyOwner) valid() bool { return o.UserID > 0 && o.KeyID > 0 && o.GroupID > 0 }

type mjButton struct{ CustomID, Label string }
type MidjourneyTaskRecord struct {
	Model                              string `json:",omitempty"`
	AssetID                            string `json:",omitempty"`
	ObjectIndices                      []int  `json:",omitempty"`
	CreatedAt                          int64  `json:",omitempty"`
	ID, Slot, Action, Digest           string
	Owner                              MidjourneyOwner
	AccountID                          int64
	CredentialHash, ProviderID, Status string
	Revision, ExpiresAt, ModalUntil    int64
	Buttons                            []mjButton      `json:",omitempty"`
	Public                             json.RawMessage `json:",omitempty"`
	Credits                            *float64        `json:",omitempty"`
	ImageCount                         int             `json:",omitempty"`
}

const mjTTL = 24 * time.Hour

var errMJConflict = infraerrors.New(http.StatusConflict, "IMAGE_ACTION_CONFLICT", "task state or idempotency key conflicts with this action")
var errMidjourneyModalReady = errors.New("image task requires modal input")

func (s *ImageTaskService) midjourneyStore() MidjourneyTaskStore {
	if s == nil {
		return nil
	}
	store, _ := s.store.(MidjourneyTaskStore)
	return store
}
func mjHash(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}
func mjModalSlot(o MidjourneyOwner, id string) string {
	return mjHash(fmt.Sprintf("%d:%d:%d:modal:%s", o.UserID, o.KeyID, o.GroupID, id))
}
func validMJID(id string) bool {
	if len(id) != 67 || !strings.HasPrefix(id, "mj_") {
		return false
	}
	_, err := hex.DecodeString(id[3:])
	return err == nil
}
func readMJ(ctx context.Context, store MidjourneyTaskStore, id string) (*MidjourneyTaskRecord, error) {
	if !validMJID(id) {
		return nil, ErrImageTaskNotFound
	}
	t, err := store.GetMJ(ctx, id)
	if errors.Is(err, ErrImageTaskNotFound) {
		return nil, err
	}
	if err != nil {
		return nil, ErrImageTaskUnavailable.WithCause(err)
	}
	if t == nil || t.ID != id || t.ExpiresAt <= time.Now().Unix() {
		return nil, ErrImageTaskNotFound
	}
	return t, nil
}
func (s *ImageTaskService) GetMidjourney(ctx context.Context, key *APIKey, id string, gateway *OpenAIGatewayService) (json.RawMessage, error) {
	store := s.midjourneyStore()
	if store == nil {
		return nil, ErrImageTaskUnavailable
	}
	t, err := readMJ(ctx, store, id)
	if err != nil {
		return nil, err
	}
	if !t.owned(key) || !gateway.CheckMidjourneyAccount(ctx, key, t) {
		return nil, ErrImageTaskNotFound
	}
	if t.Status == "modal" {
		// Do not advertise a consumed or expired modal as available for input.
		childID, err := store.LookupMJSlot(ctx, mjModalSlot(t.Owner, t.ID))
		if err != nil {
			return nil, ErrImageTaskUnavailable.WithCause(err)
		}
		if childID != "" {
			return json.Marshal(map[string]string{"status": "consumed", "task_id": t.ID, "child_task_id": childID})
		}
		if time.Now().Unix() >= t.ModalUntil {
			return json.Marshal(map[string]string{"status": "expired", "task_id": t.ID})
		}
	}
	if len(t.Public) > 0 {
		return t.Public, nil
	}
	return json.Marshal(map[string]string{"task_id": t.ID, "status": t.Status})
}
func (t *MidjourneyTaskRecord) owned(k *APIKey) bool {
	o := MidjourneyOwnerFromKey(k)
	return o.valid() && o == t.Owner && t.AccountID > 0 && (k.PinnedAccountID == 0 || k.PinnedAccountID == t.AccountID)
}

// Prepare resolves only application-generated IDs; neither a customer-supplied
// provider ID nor an account override can enter scheduling or the wire payload.
func (s *ImageTaskService) PrepareMidjourney(ctx context.Context, k *APIKey, a *MidjourneyAction, idem string) (context.Context, error) {
	store := s.midjourneyStore()
	if store == nil {
		return ctx, ErrImageTaskUnavailable
	}
	o := MidjourneyOwnerFromKey(k)
	if !o.valid() {
		return ctx, ErrImageTaskNotFound
	}
	if len(idem) > 128 || !apimartIdentifier(idem) {
		return ctx, infraerrors.New(400, "INVALID_IDEMPOTENCY_KEY", "a valid Idempotency-Key header (1–128 characters) is required")
	}
	a.store = store
	a.owner = o
	scope := fmt.Sprintf("%d:%d:%d:", o.UserID, o.KeyID, o.GroupID)
	a.slot = mjHash(scope + "key:" + idem)
	// A new task after expiry must not reuse a prior billing request ID.
	// The slot and the fresh public ID are committed together in the first CAS.
	if a.Name == "modal" {
		a.slot = mjModalSlot(o, a.parentID)
	}
	id, err := store.LookupMJSlot(ctx, a.slot)
	if err != nil {
		return ctx, ErrImageTaskUnavailable.WithCause(err)
	}
	a.existing = id != ""
	if !a.existing {
		id = "mj_" + mjHash(uuid.NewString())
	}
	a.id = id
	fields, _ := json.Marshal(a.fields)
	a.digest = mjHash(a.Name + "\x00" + string(fields))
	prior, err := readMJ(ctx, store, a.id)
	if err != nil && !errors.Is(err, ErrImageTaskNotFound) {
		return ctx, err
	}
	var accountID int64
	if prior != nil {
		if !prior.owned(k) {
			return ctx, ErrImageTaskNotFound
		}
		if prior.Digest != a.digest || prior.Action != a.Name {
			return ctx, errMJConflict
		}
		accountID = prior.AccountID
	}
	// A bound child is self-contained, even after its older parent has expired.
	if a.parentID != "" && prior == nil {
		p, err := readMJ(ctx, store, a.parentID)
		if err != nil {
			return ctx, err
		}
		if !p.owned(k) {
			return ctx, ErrImageTaskNotFound
		}
		if err := a.checkParent(p); err != nil {
			return ctx, err
		}
		accountID = p.AccountID
		a.parent = p
	}
	if accountID > 0 {
		if p, ok := pinnedAccountIDFromContext(ctx); ok && p != accountID {
			return ctx, ErrImageTaskNotFound
		}
		ctx = context.WithValue(ctx, ctxkey.APIKeyPinnedAccountID, accountID)
	}
	return ctx, nil
}
func (a *MidjourneyAction) checkParent(p *MidjourneyTaskRecord) error {
	if !apimartIdentifier(p.ProviderID) {
		return errMJConflict
	}
	if a.Name == "modal" {
		if p.Action != "inpaint" || p.Status != "modal" || p.ModalUntil <= time.Now().Unix() {
			return errMJConflict
		}
		return nil
	}
	if p.Status != "completed" {
		return errMJConflict
	}
	switch a.Name {
	case "pan", "zoom", "inpaint":
		if p.Action != "upscale" {
			return errMJConflict
		}
	case "reroll":
		if p.Action != "imagine" && p.Action != "reroll" {
			return errMJConflict
		}
	case "remix-subtle", "remix-strong":
		if p.Action != "imagine" {
			return errMJConflict
		}
	}
	if ref, ok := a.fields["custom_id"].(string); ok {
		if _, ok := p.wireButton(ref); !ok {
			return errMJConflict
		}
	}
	return nil
}
func (p *MidjourneyTaskRecord) wireButton(ref string) (string, bool) {
	for i, b := range p.Buttons {
		if fmt.Sprintf("b_%d", i+1) == ref {
			return b.CustomID, true
		}
	}
	return "", false
}
func mjCAS(ctx context.Context, store MidjourneyTaskStore, r *MidjourneyTaskRecord) error {
	rev := r.Revision
	r.Revision++
	ok, err := store.CompareAndSwapMJ(ctx, r, rev)
	if err != nil {
		return ErrImageTaskUnavailable.WithCause(err)
	}
	if !ok {
		return errMJConflict
	}
	return nil
}
