package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type localV2HTTP struct {
	HTTPUpstream
	client *http.Client
}

func (u localV2HTTP) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.client.Do(req)
}

type v2LifecycleLedger struct {
	GlobalAIOPCV2Ledger
	task         GlobalAIOPCV2Task
	observations []GlobalAIOPCV2Terminal
	releases     int
	reviews      int
}

func (l *v2LifecycleLedger) ClaimPoll(context.Context, int, time.Duration) ([]GlobalAIOPCV2Task, error) {
	if l.task.State != "polling" {
		return nil, nil
	}
	return []GlobalAIOPCV2Task{l.task}, nil
}
func (l *v2LifecycleLedger) ReleasePoll(context.Context, int64, string, time.Duration) error {
	l.releases++
	return nil
}
func (l *v2LifecycleLedger) MarkPollReview(context.Context, int64, string) error {
	l.reviews++
	return nil
}
func (l *v2LifecycleLedger) Observe(_ context.Context, _ int64, _ int64, _ string, o GlobalAIOPCV2Terminal) (*GlobalAIOPCV2Task, error) {
	l.observations = append(l.observations, o)
	l.task.State = "settled"
	return &l.task, nil
}

func TestGlobalAIOPCV2LocalMockRestartPoll(t *testing.T) {
	var posts, gets atomic.Int32
	// Same model as the APIMart video regression: the native GlobalAIOPC ledger
	// must still consume exactly its own terminal amount after a worker restart.
	const model = "kling-v3-omni"
	body := `{"model":"` + model + `","prompt":"synthetic"}`
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-local" {
			http.Error(w, "auth", 401)
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == GlobalAIOPCV2TasksPath:
			posts.Add(1)
			got, _ := io.ReadAll(r.Body)
			if string(got) != body {
				http.Error(w, "body", 400)
				return
			}
			io.WriteString(w, `{"id":"mcp-1","status":"queued"}`)
		case r.Method == "GET" && r.URL.Path == GlobalAIOPCV2TasksPath+"/mcp-1":
			if gets.Add(1) == 1 {
				io.WriteString(w, `{"id":"mcp-1","status":"processing"}`)
			} else {
				io.WriteString(w, `{"id":"mcp-1","task_id":"inner-id","status":"completed","amount":0.12345678,"result_url":"local-artifact"}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()
	ctx := context.Background()
	a := v2CatalogTestAccount()
	a.Credentials["base_url"] = mock.URL
	s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: localV2HTTP{client: mock.Client()}}
	require.Nil(t, apimartVideoIntent(ctx, &OpenAIVideoTaskRecordInput{Account: a, Result: &OpenAIForwardResult{Model: model, UpstreamModel: model, VideoTaskID: "mcp-1"}}, .56))
	resp, e := s.CreateGlobalAIOPCV2Task(ctx, a, []byte(body))
	require.NoError(t, e)
	id, e := GlobalAIOPCV2CreatedID(resp.Body)
	require.NoError(t, e)
	l := &v2LifecycleLedger{task: GlobalAIOPCV2Task{ID: 1, TaskID: id, AccountID: a.ID, State: "polling", LeaseToken: "lease", CreatedAt: time.Now(), Snapshot: GlobalAIOPCV2PriceSnapshot{AccountID: a.ID, AccountIdentity: v2AccountIdentity(a)}}}
	query := func(ctx context.Context, task *GlobalAIOPCV2Task) error {
		_, e := s.QueryGlobalAIOPCV2Task(ctx, l, a, task)
		return e
	}
	// A fresh worker with no process-local task registry resumes the same job.
	(&GlobalAIOPCV2Poller{ledger: l, query: query}).pollOne(ctx)
	require.Empty(t, l.observations)
	(&GlobalAIOPCV2Poller{ledger: l, query: query}).pollOne(ctx)
	require.Len(t, l.observations, 1)
	require.Equal(t, "0.12345678", *l.observations[0].Amount)
	require.Equal(t, "succeeded", l.observations[0].Status)
	require.EqualValues(t, 1, posts.Load())
	require.EqualValues(t, 2, gets.Load())
	require.Equal(t, 2, l.releases)
	a.Credentials["api_key"] = "rotated-local"
	_, e = s.QueryGlobalAIOPCV2Task(ctx, l, a, &l.task)
	require.Error(t, e)
	require.EqualValues(t, 2, gets.Load())
	NewGlobalAIOPCV2Poller(l, s).Stop()
}
func TestGlobalAIOPCV2EvidenceAndOwnership(t *testing.T) {
	l := &v2LifecycleLedger{task: GlobalAIOPCV2Task{TaskID: "native", AccountID: 1, UserID: 2, APIKeyID: 3, GroupID: 4}}
	ctx := context.Background()
	for _, body := range []string{`{"task_id":"native","status":"completed","amount":1}`, `{"id":"foreign","status":"completed","amount":1}`, `{"id":"native","amount":1,"amount":10,"status":"completed"}`} {
		require.Error(t, observeGlobalAIOPCV2(ctx, l, &l.task, []byte(body)))
	}
	require.Empty(t, l.observations)
	for _, body := range []string{`{"id":"native","status":"completed"}`, `{"id":"native","status":"completed","amount":0}`, `{"id":"native","status":"failed","amount":0,"refundReceipt":"untrusted"}`} {
		require.NoError(t, observeGlobalAIOPCV2(ctx, l, &l.task, []byte(body)))
	}
	require.Nil(t, l.observations[0].Amount)
	require.Equal(t, "0", *l.observations[1].Amount)
	require.Empty(t, l.observations[2].RefundReceipt)
	groupID := int64(4)
	g := &Group{ID: groupID, Hydrated: true, Platform: PlatformOpenAI, Status: StatusActive, RoutingScope: GroupRoutingScopeVideo}
	k := &APIKey{ID: 3, UserID: 2, User: &User{ID: 2}, Group: g, GroupID: &groupID}
	_, ok := ResolveGlobalAIOPCV2BoundKey(k, &l.task)
	require.True(t, ok)
	for _, change := range []func(*APIKey){func(k *APIKey) { k.ID++ }, func(k *APIKey) { k.UserID++ }, func(k *APIKey) { k.PinnedAccountID = 77 }, func(k *APIKey) { k.GroupID = new(int64) }} {
		clone := *k
		change(&clone)
		_, ok = ResolveGlobalAIOPCV2BoundKey(&clone, &l.task)
		require.False(t, ok)
	}
}
