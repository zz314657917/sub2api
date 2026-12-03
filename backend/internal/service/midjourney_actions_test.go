package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type mjLocalStore struct {
	imageTaskMemoryStore
	tasks map[string][]byte
	slots map[string]string
}

func (s *mjLocalStore) GetMJ(_ context.Context, id string) (*MidjourneyTaskRecord, error) {
	b := s.tasks[id]
	if b == nil {
		return nil, ErrImageTaskNotFound
	}
	var t MidjourneyTaskRecord
	err := json.Unmarshal(b, &t)
	return &t, err
}
func (s *mjLocalStore) LookupMJSlot(_ context.Context, key string) (string, error) {
	return s.slots[key], nil
}
func (s *mjLocalStore) CompareAndSwapMJ(ctx context.Context, t *MidjourneyTaskRecord, rev int64) (bool, error) {
	old, _ := s.GetMJ(ctx, t.ID)
	if (old == nil && rev != 0) || (old != nil && rev != old.Revision) || (s.slots[t.Slot] != "" && s.slots[t.Slot] != t.ID) {
		return false, nil
	}
	s.slots[t.Slot] = t.ID
	s.tasks[t.ID], _ = json.Marshal(t)
	return true, nil
}

type mjSimulation struct {
	store   *mjLocalStore
	account Account
	key     APIKey
	up      *httpUpstreamRecorder
	gateway *OpenAIGatewayService
}

func simulateMJ() *mjSimulation {
	g := int64(5)
	s := &mjSimulation{store: &mjLocalStore{tasks: map[string][]byte{}, slots: map[string]string{}}, account: Account{ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.apimart.ai/v1", "api_key": "simulation-only"}, GroupIDs: []int64{g}}, key: APIKey{ID: 3, UserID: 2, GroupID: &g}, up: &httpUpstreamRecorder{}}
	s.gateway = &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: s.up, accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{s.account}}}
	return s
}
func (s *mjSimulation) run(t *testing.T, key *APIKey, account *Account, action, payload, idem string) (string, *OpenAIForwardResult, error) {
	t.Helper()
	r, err := parseMidjourneyRequest(mjPrefix+action, []byte(payload))
	if err != nil {
		return "", nil, err
	}
	ctx, err := NewImageTaskService(s.store).PrepareMidjourney(context.Background(), key, r.MJAction, idem)
	if err != nil {
		return "", nil, err
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", mjPrefix+action, strings.NewReader(payload))
	result, err := s.gateway.ForwardImages(ctx, c, account, []byte(payload), r, "")
	return r.MJAction.id, result, err
}
func (s *mjSimulation) queue(body ...string) {
	for _, b := range body {
		s.up.responses = append(s.up.responses, newOpenAIImagesJSONResponse(200, b))
	}
}
func acceptedMJ(id string) string {
	return fmt.Sprintf(`{"data":[{"task_id":%q,"status":"submitted"}]}`, id)
}
func finishedMJ(id string) string {
	return fmt.Sprintf(`{"id":%q,"status":"SUCCESS","credits_cost":5,"image_urls":["https://assets.example/image.png"],"buttons":[{"label":"U1","customId":"private-button"}]}`, id)
}
func TestMidjourneyLocalActionChainAndReplay(t *testing.T) {
	s := simulateMJ()
	s.queue(acceptedMJ("root"), finishedMJ("root"))
	id, receipt, err := s.run(t, &s.key, &s.account, "imagine", `{"prompt":"daylight"}`, "request-1")
	require.NoError(t, err)
	require.Equal(t, []string{"root"}, receipt.APIMartTaskIDs)
	require.Equal(t, mjPrefix+"imagine", s.up.requests[0].URL.Path)
	require.False(t, gjson.GetBytes(s.up.bodies[0], "model").Exists())
	tasks := NewImageTaskService(s.store)
	published, err := tasks.GetMidjourney(context.Background(), &s.key, id, s.gateway)
	require.NoError(t, err)
	require.NotContains(t, string(published), "private-button")
	require.Equal(t, "b_1", gjson.GetBytes(published, "buttons.0.custom_id").String())
	require.Equal(t, "completed", gjson.GetBytes(published, "status").String())
	args := fmt.Sprintf(`{"task_id":%q,"custom_id":"b_1"}`, id)
	for _, mutate := range []func(*APIKey){func(k *APIKey) { k.UserID++ }, func(k *APIKey) { k.ID++ }, func(k *APIKey) { g := int64(99); k.GroupID = &g }, func(k *APIKey) { k.PinnedAccountID = 77 }} {
		k := s.key
		mutate(&k)
		_, _, err := s.run(t, &k, &s.account, "upscale", args, "request-2")
		require.ErrorIs(t, err, ErrImageTaskNotFound)
		_, err = tasks.GetMidjourney(context.Background(), &k, id, s.gateway)
		require.ErrorIs(t, err, ErrImageTaskNotFound)
	}
	for _, bad := range []Account{{ID: 50, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: s.account.Credentials}, {ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.apimart.ai/v1", "api_key": "rotated"}}} {
		_, _, err = s.run(t, &s.key, &bad, "upscale", args, "request-2")
		require.ErrorIs(t, err, ErrImageTaskNotFound)
	}
	require.Len(t, s.up.requests, 2)
	s.queue(acceptedMJ("up1"), finishedMJ("up1"))
	single, _, err := s.run(t, &s.key, &s.account, "upscale", args, "request-2")
	require.NoError(t, err)
	require.Equal(t, "root", gjson.GetBytes(s.up.bodies[1], "task_id").String())
	require.Equal(t, "private-button", gjson.GetBytes(s.up.bodies[1], "custom_id").String())
	s.queue(acceptedMJ("region"), `{"id":"region","status":"MODAL"}`)
	region, result, err := s.run(t, &s.key, &s.account, "inpaint", fmt.Sprintf(`{"task_id":%q}`, single), "request-3")
	require.NoError(t, err)
	require.Nil(t, result)
	mask := fmt.Sprintf(`{"task_id":%q,"prompt":"red","mask_url":"https://assets.example/mask.png"}`, region)
	s.queue(acceptedMJ("region"), finishedMJ("region"))
	modal, result, err := s.run(t, &s.key, &s.account, "modal", mask, "request-4")
	require.NoError(t, err)
	require.NotEqual(t, region, modal)
	state, err := tasks.GetMidjourney(context.Background(), &s.key, region, s.gateway)
	require.NoError(t, err)
	require.Equal(t, "consumed", gjson.GetBytes(state, "status").String())
	require.Equal(t, modal, gjson.GetBytes(state, "child_task_id").String())
	require.Equal(t, []string{"region"}, result.APIMartTaskIDs)
	replayed, r2, err := s.run(t, &s.key, &s.account, "modal", mask, "new-key-does-not-resubmit")
	require.NoError(t, err)
	require.Equal(t, modal, replayed)
	require.Equal(t, result.RequestID, r2.RequestID)
	_, _, err = s.run(t, &s.key, &s.account, "modal", strings.ReplaceAll(mask, "red", "green"), "different-key")
	require.ErrorIs(t, err, errMJConflict)
	require.Len(t, s.up.requests, 8)
}
func TestMidjourneyLocalRecoveryNeverReposts(t *testing.T) {
	s := simulateMJ()
	payload := `{"image_urls":["https://a.example/1","https://a.example/2"]}`
	s.queue(acceptedMJ("blend1"))
	s.up.responses = append(s.up.responses, newOpenAIImagesJSONResponse(503, `{}`))
	id, _, err := s.run(t, &s.key, &s.account, "blend", payload, "retry-1")
	require.Error(t, err)
	record, err := s.store.GetMJ(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "processing", record.Status)
	require.Equal(t, "blend1", record.ProviderID)
	s.queue(finishedMJ("blend1"))
	again, result, err := s.run(t, &s.key, &s.account, "blend", payload, "retry-1")
	require.NoError(t, err)
	require.Equal(t, id, again)
	require.Equal(t, id, result.RequestID)
	require.Len(t, s.up.requests, 3)
	require.Equal(t, http.MethodGet, s.up.requests[2].Method)
	require.Equal(t, "/v1/midjourney/blend1", s.up.requests[2].URL.Path)
	_, _, err = s.run(t, &s.key, &s.account, "blend", strings.ReplaceAll(payload, "example/2", "example/3"), "retry-1")
	require.ErrorIs(t, err, errMJConflict)
	s.up.responses = append(s.up.responses, newOpenAIImagesJSONResponse(502, `{}`))
	unknown, _, err := s.run(t, &s.key, &s.account, "blend", payload, "ambiguous")
	require.Error(t, err)
	require.NotEqual(t, id, unknown)
	_, _, err = s.run(t, &s.key, &s.account, "blend", payload, "ambiguous")
	require.ErrorIs(t, err, errMJConflict)
	require.Len(t, s.up.requests, 4)
}
func TestMidjourneyActionValidation(t *testing.T) {
	id := "mj_" + strings.Repeat("a", 64)
	for _, c := range []struct {
		op, body string
		valid    bool
	}{{"blend", `{"image_urls":["https://example.org/p"]}`, false}, {"blend", `{"image_urls":["https://example.org/1","https://example.org/2"],"dimensions":"PORTRAIT"}`, true}, {"edits", `{"prompt":"edit"}`, false}, {"edits", `{"prompt":"edit","image_urls":["https://example.org/1"]}`, true}, {"edits", `{"version":"8.2","prompt":"edit --draft","image_urls":["https://example.org/1"]}`, false}, {"variation", `{"task_id":"provider"}`, false}, {"variation", `{"task_id":"ID","index":2}`, true}, {"upscale", `{"task_id":"ID","index":1.5}`, false}, {"high-variation", `{"task_id":"ID","custom_id":"provider-button"}`, false}, {"low-variation", `{"task_id":"ID","index":4}`, true}, {"remix-strong", `{"task_id":"ID","index":3,"prompt":"ignored"}`, false}, {"pan", `{"task_id":"ID","direction":"left"}`, true}, {"pan", `{"task_id":"ID","direction":"north"}`, false}, {"zoom", `{"task_id":"ID","zoom_ratio":1.5}`, true}, {"reroll", `{"task_id":"ID","index":2}`, false}, {"modal", `{"task_id":"ID","mask_url":"http://localhost/a"}`, false}, {"modal", `{"task_id":"ID","account_id":9}`, false}, {"video", `{"task_id":"ID","index":0,"animate_mode":"auto"}`, true}, {"describe", `{"image_urls":["https://example.org/1"]}`, true}, {"unknown", `{}`, false}} {
		_, err := parseMidjourneyRequest(mjPrefix+c.op, []byte(strings.ReplaceAll(c.body, "ID", id)))
		require.Equalf(t, c.valid, err == nil, "%s %s: %v", c.op, c.body, err)
	}
	past := time.Now().Add(-time.Minute).Unix()
	a := &MidjourneyAction{Name: "modal"}
	require.ErrorIs(t, a.checkParent(&MidjourneyTaskRecord{Action: "inpaint", Status: "modal", ProviderID: "step", ModalUntil: past}), errMJConflict)
}
