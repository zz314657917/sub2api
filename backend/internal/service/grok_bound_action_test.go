package service

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Two independent workers prepare the same slot before either has written it.
// The loser must fail its reservation without touching the upstream transport.
type grokLockedStore struct {
	*mjLocalStore
	mu sync.Mutex
}

func (s *grokLockedStore) GetMJ(ctx context.Context, id string) (*MidjourneyTaskRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mjLocalStore.GetMJ(ctx, id)
}
func (s *grokLockedStore) LookupMJSlot(ctx context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mjLocalStore.LookupMJSlot(ctx, key)
}
func (s *grokLockedStore) CompareAndSwapMJ(ctx context.Context, r *MidjourneyTaskRecord, rev int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mjLocalStore.CompareAndSwapMJ(ctx, r, rev)
}
func TestGrokBoundConcurrentClaimSubmitsOnce(t *testing.T) {
	sim := simulateMJ()
	tasks := NewImageTaskServiceWithUploader(&grokLockedStore{mjLocalStore: sim.store}, &ImageResultUploader{}, time.Hour, time.Minute)
	body := []byte(`{"model":"grok-imagine-2.0-ext","prompt":"sample"}`)
	sim.queue(acceptedMJ("single"), `{"data":{"id":"single","status":"completed","result":{"images":[{"url":["https://local.example/result"]}]}}}`)
	start := make(chan struct{})
	errs := make(chan error, 2)
	for range 2 {
		r, err := ParseGrokBoundRequest("generate", "", body)
		require.NoError(t, err)
		ctx, err := tasks.PrepareGrokBound(context.Background(), &sim.key, r.GrokAction, "single", nil)
		require.NoError(t, err)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		go func() { <-start; _, err := sim.gateway.ForwardImages(ctx, c, &sim.account, body, r, ""); errs <- err }()
	}
	close(start)
	first, second := <-errs, <-errs
	require.True(t, first == nil && errors.Is(second, errMJConflict) || second == nil && errors.Is(first, errMJConflict))
	require.Len(t, sim.up.requests, 2)
	require.Equal(t, "POST", sim.up.requests[0].Method)
	require.Equal(t, "GET", sim.up.requests[1].Method)
}

func TestGrokBoundGenerationSegmentRegionAndResume(t *testing.T) {
	s := simulateMJ()
	ctx := context.Background()
	tasks := NewImageTaskServiceWithUploader(s.store, &ImageResultUploader{}, time.Hour, time.Minute)
	call := func(op, parent, body, idem string, k *APIKey, a *Account) (string, *OpenAIForwardResult, error) {
		r, err := ParseGrokBoundRequest(op, parent, []byte(body))
		if err != nil {
			return "", nil, err
		}
		c, err := tasks.PrepareGrokBound(ctx, k, r.GrokAction, idem, nil)
		if err != nil {
			return "", nil, err
		}
		w, _ := gin.CreateTestContext(httptest.NewRecorder())
		out, err := s.gateway.ForwardImages(c, w, a, r.Body, r, "")
		return r.GrokAction.id, out, err
	}
	image := func(id, asset string) string {
		return fmt.Sprintf(`{"data":{"id":%q,"status":"completed","credits_cost":1,"result":{"images":[{"items":[{"image_id":%q,"url":"https://local.example/result"}]}]}}}`, id, asset)
	}
	rootBody := `{"model":"grok-imagine-2.0-ext","prompt":"a red bicycle"}`
	s.queue(acceptedMJ("gen-private"), image("gen-private", "asset-private"))
	root, result, err := call("generate", "", rootBody, "k1", &s.key, &s.account)
	require.NoError(t, err)
	require.Equal(t, []string{"gen-private"}, result.APIMartTaskIDs)
	require.True(t, IsGrokTaskID(root))
	rootView, err := tasks.GetGrokBound(ctx, &s.key, root, s.gateway)
	require.NoError(t, err)
	require.Equal(t, "https://local.example/result", rootView.ImageURL)
	require.NotContains(t, string(rootView.Result), "private")
	for _, change := range []func(k *APIKey){func(k *APIKey) { k.ID++ }, func(k *APIKey) { k.UserID++ }, func(k *APIKey) { g := int64(25); k.GroupID = &g }, func(k *APIKey) { k.PinnedAccountID = 101 }} {
		k := s.key
		change(&k)
		_, _, err := call("segment", root, "{}", "k2", &k, &s.account)
		require.ErrorIs(t, err, ErrImageTaskNotFound)
		_, err = tasks.GetGrokBound(ctx, &k, root, s.gateway)
		require.ErrorIs(t, err, ErrImageTaskNotFound)
	}
	wrong := s.account
	wrong.ID++
	_, _, err = call("segment", root, "{}", "k2", &s.key, &wrong)
	require.ErrorIs(t, err, ErrImageTaskNotFound)
	require.Len(t, s.up.requests, 2)
	s.queue(acceptedMJ("seg-private"))
	s.up.responses = append(s.up.responses, newOpenAIImagesJSONResponse(503, `{}`))
	seg, _, err := call("segment", root, "{}", "k2", &s.key, &s.account)
	require.Error(t, err)
	require.Equal(t, "gen-private", gjson.GetBytes(s.up.bodies[1], "source_task_id").String())
	s.queue(`{"data":{"id":"seg-private","status":"completed","result":{"image_id":"seg-asset","objects":[{"index":4,"name":"wheel"}]}}}`)
	seg2, _, err := call("segment", root, "{}", "k2", &s.key, &s.account)
	require.NoError(t, err)
	require.Equal(t, seg, seg2)
	require.Equal(t, "GET", s.up.lastReq.Method)
	view, err := tasks.GetGrokBound(ctx, &s.key, seg, s.gateway)
	require.NoError(t, err)
	require.Equal(t, int64(4), gjson.GetBytes(view.Result, "objects.0.index").Int())
	require.NotContains(t, string(view.Result), "seg-asset")
	_, _, err = call("region_edit", seg, `{"prompt":"blue","object_indices":[5]}`, "k3", &s.key, &s.account)
	require.Error(t, err)
	require.Len(t, s.up.requests, 5)
	editBody := `{"prompt":"blue","object_indices":[4]}`
	s.queue(acceptedMJ("edit-private"), image("edit-private", "edited-asset"))
	edit, receipt, err := call("region_edit", seg, editBody, "k3", &s.key, &s.account)
	require.NoError(t, err)
	require.Equal(t, "seg-asset", gjson.GetBytes(s.up.bodies[2], "image_id").String())
	again, replayed, err := call("region_edit", seg, editBody, "k3", &s.key, &s.account)
	require.NoError(t, err)
	require.Equal(t, edit, again)
	require.Equal(t, receipt.RequestID, replayed.RequestID)
	require.Len(t, s.up.requests, 7)
	_, _, err = call("segment", root, "{}", "", &s.key, &s.account)
	require.Error(t, err)
	_, _, err = call("segment", root, `{"source_task_id":"gen-private"}`, "k4", &s.key, &s.account)
	require.Error(t, err)
	s.up.responses = append(s.up.responses, newOpenAIImagesJSONResponse(502, `{}`))
	_, _, err = call("segment", root, "{}", "ambiguous", &s.key, &s.account)
	require.Error(t, err)
	_, _, err = call("segment", root, "{}", "ambiguous", &s.key, &s.account)
	require.ErrorIs(t, err, errMJConflict)
	require.Len(t, s.up.requests, 8)
	s.queue(acceptedMJ("failed"), `{"data":{"id":"failed","status":"failed","credits_cost":1}}`)
	_, failed, err := call("region_edit", seg, editBody, "failed", &s.key, &s.account)
	require.NoError(t, err)
	require.True(t, failed.ImageProcurementOnly)
	require.Zero(t, failed.ImageCount)
	require.Equal(t, []string{"failed"}, failed.APIMartTaskIDs)
	_, _, err = call("region_edit", edit, editBody, "next", &s.key, &s.account)
	require.Error(t, err)
	s.queue(acceptedMJ("next"), image("next", "next-asset"))
	_, _, err = call("region_edit", edit, `{"prompt":"green","boxes":[[0.1,0.2,0.5,0.6]]}`, "next", &s.key, &s.account)
	require.NoError(t, err)
	require.Equal(t, "edited-asset", gjson.GetBytes(s.up.bodies[len(s.up.bodies)-1], "image_id").String())
}
