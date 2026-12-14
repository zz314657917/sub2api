package service

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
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

func TestOfficialSeedanceImageReferenceAndResolution(t *testing.T) {
	for _, tc := range []struct{ model, resolution, upstream string }{
		{"doubao-seedance-2-5-260628", "4k", "sd_2.5_discount_v1"},
		{"doubao-seedance-2-0-260128", "1080p", "sd_2.0_discount"},
		{"doubao-seedance-2-0-fast-260128", "720p", "sd_2.0_fast_discount"},
		{"doubao-seedance-2-0-mini-260615", "480p", "sd_2.0_mini_discount"},
	} {
		body := []byte(`{"model":"` + tc.model + `","resolution":"` + tc.resolution + `","content":[{"type":"text","text":"waves"},{"type":"image_url","role":"reference_image","image_url":{"url":"https://mock.invalid/waves.png"}}]}`)
		info, err := ParseSeedanceRequest(body)
		require.NoError(t, err)
		payload, spec, err := TranslateNativeSeedanceToOfficialV2(body, info)
		require.NoError(t, err)
		require.False(t, spec.HasReferenceVideo)
		wantSeconds := int64(5)
		if tc.model == "doubao-seedance-2-5-260628" {
			wantSeconds = 4
		}
		require.Equal(t, wantSeconds, spec.DurationSeconds)
		require.Equal(t, tc.resolution, spec.Resolution)
		var result map[string]any
		require.NoError(t, json.Unmarshal(payload, &result))
		require.Equal(t, tc.upstream, result["model"])
		require.Equal(t, []any{"https://mock.invalid/waves.png"}, result["reference_images"])
		require.NotContains(t, result, "reference_videos")
	}
}

func TestOfficialSeedanceSKURequiresVerifiedChildDimension(t *testing.T) {
	model, ok := officialModelByPublic("doubao-seedance-2-5-260628")
	require.True(t, ok)
	ref, noRef := true, false
	base := GlobalAIOPCV2SKU{SKU: "sku", Revision: "r1", ModelKey: model.upstream, Resolution: "720p", BillingUnit: globalAIOPCV2OfficialBillingUnit}
	for _, tc := range []struct {
		name  string
		child string
		flag  *bool
		want  bool
	}{
		{"missing child", "", &noRef, false},
		{"unrecognized child", "sd_2.5_discount_other", &noRef, false},
		{"conflicting child and flag", "sd_2.5_discount_vid", &noRef, false},
		{"verified no reference", "sd_2.5_discount_nvid", &noRef, true},
		{"verified reference", "sd_2.5_discount_vid", &ref, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sku := base
			sku.ChildModelKey, sku.HasReferenceVideo = tc.child, tc.flag
			_, got := model.matchSKU([]GlobalAIOPCV2SKU{sku}, "720p", tc.want && tc.name == "verified reference")
			require.Equal(t, tc.want, got)
		})
	}
}

func TestGlobalAIOPCV2TreePreservesSpecialRevisionAndChecksOfficialDimensions(t *testing.T) {
	row := v2TreeSKU{Configured: true, BillingType: "TIME_BASED", BillingSKUKey: "special.resolution_720p",
		Price: v2TreePrice{Status: 1, UnitPrice: "1.5", PriceRatio: "1", ExtraUnitPrice: "0"}}
	parent := v2TreeModel{ModelKey: "sd_2.5_flash_special", BillingSKUs: []v2TreeSKU{row}}
	var skus []GlobalAIOPCV2SKU
	require.NoError(t, v2WalkModel("local", parent, parent, nil, map[string]bool{}, &skus, 0))
	require.Len(t, skus, 1)
	legacy := GlobalAIOPCV2SKU{ModelKey: parent.ModelKey, ChildModelKey: parent.ModelKey, SKU: row.BillingSKUKey,
		BillingUnit: "TIME_BASED", UnitPrice: "1.5", Resolution: "720p", Configured: true}
	raw, err := json.Marshal([]any{"local", legacy, row})
	require.NoError(t, err)
	require.Equal(t, v2Digest(raw), skus[0].Revision)

	row.BillingType = "TIME_TOKEN_BASED"
	row.BillingSKUKey = "sd2_disc_nvid.resolution_1080p"
	row.Price.InputTokenPrice, row.Price.OutputTokenPrice = "10", "10"
	parent = v2TreeModel{ModelKey: "sd_2.0_discount"}
	child := v2TreeModel{ModelKey: "sd2_disc_nvid", ModelName: "sd2_disc_nvid", BillingSKUs: []v2TreeSKU{row}}
	skus = nil
	require.NoError(t, v2WalkModel("local", parent, child, nil, map[string]bool{}, &skus, 1))
	require.Len(t, skus, 1)
	require.Equal(t, "1080p", skus[0].Resolution)
	require.NotNil(t, skus[0].HasReferenceVideo)
	require.False(t, *skus[0].HasReferenceVideo)
	require.Equal(t, "1", skus[0].PriceRatio)
	require.Equal(t, "0", skus[0].ExtraUnitPrice)
	child.ModelName = "有参考视频"
	require.Error(t, v2WalkModel("local", parent, child, nil, map[string]bool{}, &skus, 1))
	child.ModelName = "无参考视频"
	child.BillingSKUs[0].ModelAlias = "720p"
	require.Error(t, v2WalkModel("local", parent, child, nil, map[string]bool{}, &skus, 1))
}

func TestOfficialSeedanceLocalCatalogToTerminalAmount(t *testing.T) {
	var posts, gets atomic.Int32
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-local" {
			http.Error(w, "auth", 401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST " + v2PriceTreePath:
			io.WriteString(w, `{"code":0,"data":{"current":1,"pages":1,"total":1,"records":[{
				"serviceType":"video_gen","models":[{"modelKey":"sd_2.5_discount_v1","children":[{
				"modelKey":"sd_2.5_discount_vid","modelName":"有参考视频","billingSkus":[{
				"billingSkuKey":"sd_2.5_discount_vid.resolution_720p","configured":true,
				"billingType":"TIME_TOKEN_BASED","priceDisplay":"6.3折","price":{
				"status":1,"unitPrice":3,"inputTokenPrice":26.46,"outputTokenPrice":26.46}}]}]}]}]}}`)
		case "POST " + v2TaskPath:
			posts.Add(1)
			var task map[string]any
			if json.NewDecoder(r.Body).Decode(&task) != nil || task["model"] != "sd_2.5_discount_v1" || task["prompt"] != "waves" ||
				task["resolution"] != "720p" || task["aspect_ratio"] != "9:16" || task["content"] != nil || task["duration"] != float64(5) {
				http.Error(w, "incorrect translation", 400)
				return
			}
			refs, ok := task["reference_videos"].([]any)
			if !ok || len(refs) != 1 || refs[0] != "https://mock.example/ref.mp4" {
				http.Error(w, "missing reference", 400)
				return
			}
			io.WriteString(w, `{"id":"local-job","status":"queued","amount":15}`)
		case "GET " + v2TaskPath + "/local-job":
			if gets.Add(1) == 1 {
				io.WriteString(w, `{"id":"local-job","status":"processing","amount":15}`)
				return
			}
			io.WriteString(w, `{"id":"local-job","task_id":"vendor-job","status":"completed","amount":"10","result_url":"https://mock.example/result.mp4"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()
	ctx := context.Background()
	a := v2CatalogTestAccount()
	a.Credentials["base_url"] = mock.URL + "/v2"
	transport := localV2HTTP{client: mock.Client()}
	tester := &AccountTestService{httpUpstream: transport, cfg: &config.Config{}}
	skus, err := tester.FetchGlobalAIOPCV2Catalog(ctx, a)
	require.NoError(t, err)
	require.Len(t, skus, 1)
	maps.Copy(a.Extra, NewGlobalAIOPCV2CatalogUpdate(a, skus))
	catalog, err := ReadGlobalAIOPCV2Catalog(a, defaultTestV2Multiplier)
	require.NoError(t, err)
	body := []byte(`{"model":"doubao-seedance-2-5-260628","ratio":"9:16","duration":5,"content":[{"type":"text","text":"waves"},{"type":"video_url","role":"reference_video","video_url":{"url":"https://mock.example/ref.mp4"}}]}`)
	info, err := ParseSeedanceRequest(body)
	require.NoError(t, err)
	translated, info, err := TranslateNativeSeedanceToOfficialV2(body, info)
	require.NoError(t, err)
	rate := "1.20"
	multiplier := func() (string, error) { return rate, nil }
	_, err = QuoteGlobalAIOPCV2OfficialSeedance(a, info, multiplier)
	require.ErrorIs(t, err, ErrGlobalAIOPCV2OfficialNotBound)
	req := GlobalAIOPCV2OfficialBatchRequest{CatalogRevision: catalog.CatalogRevision,
		Items: []GlobalAIOPCV2OfficialSelection{{SKU: skus[0].SKU, SKURevision: skus[0].Revision}}}
	preview, err := PreviewGlobalAIOPCV2Official(a, req, multiplier)
	require.NoError(t, err)
	require.Len(t, preview.Items, 1)
	require.Equal(t, "31.752", preview.Items[0].EstimatedUnitPrice)
	req.PreviewVersion = preview.PreviewVersion
	update, err := NewGlobalAIOPCV2OfficialConfirmUpdate(a, req, multiplier)
	require.NoError(t, err)
	maps.Copy(a.Extra, update)
	snapshot, err := QuoteGlobalAIOPCV2OfficialSeedance(a, info, multiplier)
	require.NoError(t, err)
	require.Equal(t, "15", snapshot.MaxCredits)
	require.EqualValues(t, 5, snapshot.DurationSeconds)
	reserved, err := snapshot.ReserveAmount()
	require.NoError(t, err)
	require.Equal(t, "18.00000000", reserved)
	s := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: transport}
	resp, err := s.CreateGlobalAIOPCV2Task(ctx, a, translated)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	id, err := GlobalAIOPCV2CreatedID(resp.Body)
	require.NoError(t, err)
	rate = "1.75"
	ledger := &v2LifecycleLedger{task: GlobalAIOPCV2Task{ID: 1, AccountID: a.ID, TaskID: id, Snapshot: snapshot, State: "polling", CreatedAt: time.Now()}}
	worker := &GlobalAIOPCV2Poller{ledger: ledger, query: func(ctx context.Context, task *GlobalAIOPCV2Task) error {
		_, err := s.QueryGlobalAIOPCV2Task(ctx, ledger, a, task)
		return err
	}}
	worker.pollOne(ctx)
	require.Empty(t, ledger.observations)
	worker.pollOne(ctx)
	require.Len(t, ledger.observations, 1)
	terminal := ledger.observations[0]
	require.Equal(t, "succeeded", terminal.Status)
	require.NotNil(t, terminal.Amount)
	charge, err := ledger.task.Snapshot.Charge(*terminal.Amount)
	require.NoError(t, err)
	require.Equal(t, "12.00000000", charge)
	require.EqualValues(t, 1, posts.Load())
	require.EqualValues(t, 2, gets.Load())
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
