package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func seedanceTestAccount() *Account {
	return &Account{ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Credentials: map[string]any{
		"api_key": "unit-test-key", "base_url": "https://ark.example.test/api/v3",
		"openai_capabilities": []string{"seedance"}, "model_mapping": map[string]any{"video": "ep-seedance"},
	}, Extra: map[string]any{"seedance_endpoint_models": map[string]any{"ep-seedance": "doubao-seedance-2-0-260128"}}}
}

func seedancePreparedForTest(t *testing.T, ctx context.Context, svc *OpenAIGatewayService, account *Account, body []byte) *SeedanceCreate {
	t.Helper()
	price := 0.0000221
	group := &Group{ID: 10, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 1, ModelPricing: []ChannelModelPricing{{Models: []string{"ark-seedance-2.0-standard-720p-no-refvideo"}, BillingMode: BillingModeToken, OutputPrice: &price}}}
	key := &APIKey{ID: 3, UserID: 2, User: &User{ID: 2}, GroupID: &group.ID, Group: group}
	info, err := ParseSeedanceRequest(body)
	require.NoError(t, err)
	create, err := svc.PrepareSeedanceCreate(ctx, account, key, body, info, ChannelMappingResult{}, time.Time{})
	require.NoError(t, err)
	return create
}

func TestSeedanceNativeForwarding(t *testing.T) {
	body := []byte(`{"model":"video","content":[{"type":"text","text":"waves"},{"type":"image_url","image_url":{"url":"https://example.com/first.png"},"role":"first_frame"},{"type":"text","text":"at dusk"}],"duration":-1,"generate_audio":true,"future_field":{"keep":true}}`)
	const raw = `{"id":"task-1","cost":1.23,"billing":{"base_rate":"private"}}`
	upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 201, Header: http.Header{"Content-Type": {"text/private"}, "X-Purchase-Cost": {"private"}}, Body: io.NopCloser(strings.NewReader(raw))}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	upstream.onCall = func(req *http.Request, _ *queuedHTTPUpstreamStub) {
		require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
		require.Equal(t, ctx.Done(), req.Context().Done())
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "https://ark.example.test/api/v3/contents/generations/tasks", req.URL.String())
		require.Equal(t, "Bearer unit-test-key", req.Header.Get("Authorization"))
		require.Empty(t, req.Header.Get("X-Api-Key"))
	}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", nil)
	c.Request.Header.Set("Authorization", "Bearer client-secret")
	c.Request.Header.Set("X-Api-Key", "client-secret")
	account := seedanceTestAccount()
	create := seedancePreparedForTest(t, ctx, svc, account, body)
	result, err := svc.ForwardSeedance(ctx, c, account, SeedanceEndpointCreate, "", create, func(r *OpenAIForwardResult) error {
		require.False(t, c.Writer.Written())
		require.Equal(t, raw, string(r.ResponseBody))
		require.Equal(t, "private", r.ResponseHeaders.Get("X-Purchase-Cost"))
		require.Equal(t, "seedance:task-1", r.ResponseID)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 201, w.Code)
	require.Empty(t, w.Header().Get("X-Purchase-Cost"))
	require.Contains(t, w.Header().Get("Content-Type"), "application/json")
	require.Equal(t, `{"id":"task-1"}`, w.Body.String())
	require.Equal(t, "seedance:task-1", result.ResponseID)
	require.Zero(t, result.Usage.OutputTokens)
	require.Equal(t, "video", result.BillingModel)
	require.Equal(t, "ep-seedance", result.UpstreamModel)
	require.Equal(t, "ep-seedance", gjson.GetBytes(upstream.requestBodies[0], "model").String())
	for _, field := range []string{"content", "duration", "generate_audio", "future_field"} {
		require.Equal(t, gjson.GetBytes(body, field).Raw, gjson.GetBytes(upstream.requestBodies[0], field).Raw)
	}
}

func TestSeedanceStatusAndDelete(t *testing.T) {
	for _, status := range []string{"queued", "running", "failed", "cancelled", "expired", "succeeded", "delete"} {
		t.Run(status, func(t *testing.T) {
			body := `{"id":"task-1","status":"` + status + `","model":"ep-seedance","error":{"code":"private-rate","message":"private cost 1.23"},"content":{"video_url":"https://cdn.example/video.mp4?sig=abc","last_frame_url":"https://cdn.example/last.png","nested":{"amount":1.23}},"usage":{"completion_tokens":12345,"cost":1.23},"bill":{"amount":1.23}}`
			code, method, endpoint := http.StatusOK, http.MethodGet, SeedanceEndpointStatus
			if status == "delete" {
				body, code, method, endpoint = `{"cost":1.23}`, http.StatusNoContent, http.MethodDelete, SeedanceEndpointDelete
			}
			upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}}, onCall: func(req *http.Request, _ *queuedHTTPUpstreamStub) {
				require.Equal(t, method, req.Method)
				require.Equal(t, "/api/v3/contents/generations/tasks/task-1", req.URL.Path)
			}}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			result, err := svc.ForwardSeedance(context.Background(), c, seedanceTestAccount(), endpoint, "seedance:task-1", nil, nil)
			require.NoError(t, err)
			require.Equal(t, code, w.Code)
			require.Equal(t, body, string(result.ResponseBody))
			switch status {
			case "delete":
				require.Empty(t, w.Body.String())
			case "failed":
				require.JSONEq(t, `{"id":"task-1","status":"failed","usage":{"completion_tokens":12345},"error":{"code":"task_failed","message":"Video generation failed"}}`, w.Body.String())
			case "succeeded":
				require.JSONEq(t, `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":12345},"content":{"video_url":"https://cdn.example/video.mp4?sig=abc","last_frame_url":"https://cdn.example/last.png"}}`, w.Body.String())
			default:
				require.JSONEq(t, fmt.Sprintf(`{"id":"task-1","status":%q,"usage":{"completion_tokens":12345}}`, status), w.Body.String())
			}
			if status == "succeeded" {
				require.Equal(t, 12345, result.Usage.OutputTokens)
				require.Equal(t, "seedance:task-1", result.ResponseID)
				require.Equal(t, "ep-seedance", result.UpstreamModel)
			} else {
				require.Zero(t, result.Usage.OutputTokens)
			}
		})
	}
}

func TestSeedancePublicStatusTypes(t *testing.T) {
	const good = `{"id":"task-1","status":"succeeded","model":"doubao-seedance-2-0-260128","usage":{"completion_tokens":0},"seed":0,"duration":5,"ratio":"16:9","generate_audio":false,"resolution":"720p"}`
	out, err := seedancePublicStatus([]byte(good), "seedance:task-1")
	require.NoError(t, err)
	require.Equal(t, gin.H{"id": "task-1", "status": "succeeded", "model": "doubao-seedance-2-0-260128", "usage": gin.H{"completion_tokens": 0}, "seed": int64(0), "duration": int64(5), "ratio": "16:9", "generate_audio": false, "resolution": "720p"}, out)
	malformedExtras := `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":0},"resolution":{"price":1},"ratio":"internal-rate","created_at":{"total":1},"content":{"video_url":{"url":"https://example.invalid/video","rate":1},"last_frame_url":"not a URL"}}`
	out, err = seedancePublicStatus([]byte(malformedExtras), "seedance:task-1")
	require.NoError(t, err)
	require.Equal(t, gin.H{"id": "task-1", "status": "succeeded", "usage": gin.H{"completion_tokens": 0}}, out)
	for _, raw := range []string{`{"id":"other-task","status":"running"}`, `{"id":"task-1","status":"private rate"}`, `{"id":"task-1","status":"running","status":"failed"}`, `{"id":"task-1","status":"succeeded","usage":{"completion_tokens":1,"completion_tokens":2}}`} {
		_, err := seedancePublicStatus([]byte(raw), "seedance:task-1")
		require.Error(t, err)
	}
}

func TestSeedanceQuoteAllSKUs(t *testing.T) {
	full := []string{"480p", "720p", "1080p", "4k"}
	short := full[:2]
	cases := []struct {
		model, family string
		resolutions   []string
	}{
		{"doubao-seedance-2-0-260128", "2.0-standard", full},
		{"doubao-seedance-2-5-260628", "2.5-standard", full},
		{"doubao-seedance-2-0-fast-260128", "2.0-fast", short},
		{"doubao-seedance-2-0-mini-260615", "2.0-mini", short},
	}
	var count int
	for _, tc := range cases {
		for _, resolution := range tc.resolutions {
			for _, ref := range []bool{false, true} {
				count++
				suffix := "no-refvideo"
				items := `{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.invalid/image.png"}}`
				if ref {
					suffix = "refvideo"
					items += `,{"type":"video_url","role":"reference_video","video_url":{"url":"asset://asset-test-1"}},{"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://example.invalid/audio.mp3"}}`
				}
				sku := fmt.Sprintf("ark-seedance-%s-%s-%s", tc.family, resolution, suffix)
				t.Run(sku, func(t *testing.T) {
					body := []byte(fmt.Sprintf(`{"model":"alias","content":[%s],"resolution":%q}`, items, strings.ToUpper(resolution)))
					info, err := ParseSeedanceRequest(body)
					require.NoError(t, err)
					require.Equal(t, ref, info.HasReferenceVideo)
					price := 22.1 / 1e6
					group := &Group{ID: 2, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 1, ModelPricing: []ChannelModelPricing{{Models: []string{sku}, OutputPrice: &price}}}
					key := &APIKey{ID: 3, UserID: 4, User: &User{ID: 4}, Group: group, GroupID: &group.ID}
					account := seedanceTestAccount()
					account.Credentials["model_mapping"] = map[string]any{"channel-alias": tc.model, "alias": "not-the-final-model"}
					mapping := ChannelMappingResult{Mapped: true, MappedModel: "channel-alias"}
					svc := &OpenAIGatewayService{}
					create, err := svc.PrepareSeedanceCreate(context.Background(), account, key, body, info, mapping, time.Time{})
					require.NoError(t, err)
					q := create.Quote()
					require.Equal(t, sku, q.SKU)
					require.Equal(t, "alias", q.RequestedModel)
					require.Equal(t, tc.model, q.UpstreamModel)
					require.Equal(t, tc.model, gjson.GetBytes(create.body, "model").String())
					require.Equal(t, resolution, gjson.GetBytes(create.body, "resolution").String())
					require.Equal(t, price, q.OutputPricePerToken)
				})
			}
		}
	}
	require.Equal(t, 24, count)
}

func TestSeedanceQuoteExactPricingPrecedence(t *testing.T) {
	const sku = "ark-seedance-2.0-standard-720p-no-refvideo"
	groupRate, channelRate, zero, invalid := 22.1/1e6, 13.6/1e6, 0.0, math.NaN()
	groupExact := ChannelModelPricing{Models: []string{sku}, BillingMode: BillingModeToken, OutputPrice: &groupRate}
	channelExact := ChannelModelPricing{Models: []string{sku}, BillingMode: BillingModeToken, Platform: PlatformOpenAI, OutputPrice: &channelRate}
	wildcard := ChannelModelPricing{Models: []string{"ark-seedance-*"}, BillingMode: BillingModeToken, Platform: PlatformOpenAI, OutputPrice: &groupRate}
	groupMissing, groupWrongMode, groupInterval, groupZero, groupNaN := groupExact, groupExact, groupExact, groupExact, groupExact
	groupMissing.OutputPrice = nil
	groupWrongMode.BillingMode = BillingModeVideo
	groupInterval.Intervals = []PricingInterval{{OutputPrice: &groupRate}}
	groupZero.OutputPrice = &zero
	groupNaN.OutputPrice = &invalid
	wrongPlatform := channelExact
	wrongPlatform.Platform = PlatformAnthropic
	for _, tc := range []struct {
		name                       string
		groups, channels           []ChannelModelPricing
		groupStatus, channelStatus string
		want                       float64
		source                     string
	}{
		{"group wins", []ChannelModelPricing{groupExact}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, groupRate, PricingSourceGroup},
		{"exact channel fallback", []ChannelModelPricing{wildcard}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, channelRate, PricingSourceChannel},
		{"explicit free group", []ChannelModelPricing{groupZero}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, 0, PricingSourceGroup},
		{"group missing output", []ChannelModelPricing{groupMissing}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, 0, ""},
		{"group wrong mode", []ChannelModelPricing{groupWrongMode}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, 0, ""},
		{"group interval", []ChannelModelPricing{groupInterval}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, 0, ""},
		{"group NaN", []ChannelModelPricing{groupNaN}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, 0, ""},
		{"group ambiguous", []ChannelModelPricing{groupExact, groupZero}, []ChannelModelPricing{channelExact}, StatusActive, StatusActive, 0, ""},
		{"channel ambiguous", nil, []ChannelModelPricing{channelExact, channelExact}, StatusActive, StatusActive, 0, ""},
		{"wildcards alone", []ChannelModelPricing{wildcard}, []ChannelModelPricing{wildcard}, StatusActive, StatusActive, 0, ""},
		{"wrong channel platform", nil, []ChannelModelPricing{wrongPlatform}, StatusActive, StatusActive, 0, ""},
		{"inactive channel", nil, []ChannelModelPricing{channelExact}, StatusActive, StatusDisabled, 0, ""},
		{"inactive group", []ChannelModelPricing{groupExact}, []ChannelModelPricing{channelExact}, StatusDisabled, StatusActive, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			group := &Group{ID: 2, Platform: PlatformOpenAI, Status: tc.groupStatus, ModelPricing: tc.groups}
			channel := Channel{ID: 4, Status: tc.channelStatus, GroupIDs: []int64{group.ID}, ModelPricing: tc.channels}
			channelService := &ChannelService{}
			channelService.cache.Store(populateChannelCache([]Channel{channel}, map[int64]string{group.ID: group.Platform}))
			price, source, err := (&ModelPricingResolver{channelService: channelService}).resolveSeedancePricing(context.Background(), group, sku)
			if tc.source == "" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.source, source)
			require.Equal(t, tc.want, price)
			require.Nil(t, channelService.GetChannelModelPricing(context.Background(), group.ID, sku))
			require.Empty(t, channel.SupportedModels())
		})
	}
	require.False(t, (&Account{}).IsModelSupported(sku))
}

func TestSeedanceQuoteBindingAndPOSTMultiplier(t *testing.T) {
	const sku = "ark-seedance-2.0-standard-720p-no-refvideo"
	account := seedanceTestAccount()
	other := seedanceTestAccount()
	other.ID++
	other.Extra[seedanceEndpointModelsExtraKey] = map[string]string{"ep-seedance": "doubao-seedance-2-5-260628"}
	for _, tc := range []struct {
		account *Account
		family  string
	}{{account, "2.0-standard"}, {other, "2.5-standard"}} {
		family, err := seedanceFamilyForAccount(tc.account, "ep-seedance")
		require.NoError(t, err)
		require.Equal(t, tc.family, family)
	}
	for _, model := range []string{"ep-seedance-fast", "ep-*", "doubao-seedance-2.0", "doubao-seedance-2-0-240000", "doubao-seedance-2-0-720p-input"} {
		_, err := seedanceFamilyForAccount(account, model)
		require.ErrorIs(t, err, ErrSeedanceUnsupportedSpec)
	}
	base, override := 22.1/1e6, 1.25
	group := &Group{ID: 2, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 4, PeakRateEnabled: true, PeakStart: "12:00", PeakEnd: "18:00", PeakRateMultiplier: 2, ModelPricing: []ChannelModelPricing{{Models: []string{sku}, OutputPrice: &base}}}
	key := &APIKey{ID: 3, UserID: 4, User: &User{ID: 4}, Group: group, GroupID: &group.ID}
	rateRepo := &openAIUserGroupRateRepoStub{rate: &override}
	svc := &OpenAIGatewayService{userGroupRateResolver: newUserGroupRateResolver(rateRepo, nil, time.Minute, nil, "seedance_test")}
	body := []byte(`{"model":"video","content":[{"type":"text","text":"waves"}]}`)
	info, err := ParseSeedanceRequest(body)
	require.NoError(t, err)
	require.Equal(t, "720p", info.Resolution)
	at := time.Date(2026, 11, 29, 17, 59, 59, 0, timezone.Location())
	create, err := svc.PrepareSeedanceCreate(context.Background(), account, key, body, info, ChannelMappingResult{}, at)
	require.NoError(t, err)
	q := create.Quote()
	require.Equal(t, 1, rateRepo.calls)
	require.Equal(t, 2.5, q.RateMultiplier)
	require.Equal(t, base*2.5, q.OutputPricePerToken)
	require.Equal(t, "720p", gjson.GetBytes(create.body, "resolution").String())
	group.PeakRateMultiplier = 9
	*group.ModelPricing[0].OutputPrice = 9
	account.Credentials["model_mapping"] = map[string]any{"video": "ep-new"}
	require.Equal(t, q, create.Quote())
	require.Equal(t, "ep-seedance", gjson.GetBytes(create.body, "model").String())
}

func TestOfficialSeedanceTranslationRejectsLossyAndNullFields(t *testing.T) {
	valid := `{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"waves"}]}`
	info, err := ParseSeedanceRequest([]byte(valid))
	require.NoError(t, err)
	translated, mapped, err := TranslateNativeSeedanceToOfficialV2([]byte(valid), info)
	require.NoError(t, err)
	require.Equal(t, "sd_2.5_discount_v1", gjson.GetBytes(translated, "model").String())
	require.Equal(t, "720p", mapped.Resolution)
	require.Equal(t, int64(4), gjson.GetBytes(translated, "duration").Int())
	for _, raw := range []string{
		`{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":null}]}`,
		`{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"waves","role":null}]}`,
		`{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"waves"}],"watermark":null}`,
		`{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"waves"}],"duration":null}`,
	} {
		_, _, err = TranslateNativeSeedanceToOfficialV2([]byte(raw), info)
		require.Error(t, err, raw)
	}
}

func TestSeedanceUnsupportedTaskSpecifications(t *testing.T) {
	for _, raw := range []string{
		`{"model":"x","content":[{"type":"text","text":"waves --RS 4k"}]}`,
		`{"model":"x","content":[{"type":"text","text":"waves"}],"Resolution":"4k"}`,
		`{"model":"x","content":[{"type":"text","text":"waves"}],"\u0072esolution":"4k"}`,
		`{"model":"x","content":[{"type":"text","text":"waves"}],"resolution":"720p","resolution":"4k"}`,
		`{"model":"x","content":[{"type":"text","text":"waves"}],"service_tier":"flex"}`,
		`{"model":"x","content":[{"type":"text","text":"waves"}],"draft":null}`,
		`{"model":"x","content":[{"type":"draft_task","draft_task":{"id":"old"}}]}`,
		`{"model":"x","content":[{"type":"text","text":"waves"}],"sku":"provided"}`,
		`{"model":"x","content":[{"type":"video_url","role":"reference_video","video_url":{"url":"file:///tmp/v.mp4"}}]}`,
		`{"model":"x","content":[{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.invalid/v.mp4","url":""}}]}`,
		`{"model":"x","content":[{"type":"video_url","role":"reference_video","video_url":{"url":"asset://"}}]}`,
		`{"model":"x","content":[{"type":"image_url","image_url":{"url":"https://example.invalid/a.png"},"role":"first_frame"},{"type":"video_url","role":"reference_video","video_url":{"url":"https://example.invalid/v.mp4"}}]}`,
	} {
		_, err := ParseSeedanceRequest([]byte(raw))
		require.Error(t, err, raw)
	}
	for _, family := range []string{"2.0-fast", "2.0-mini"} {
		for _, resolution := range []string{"1080p", "4k"} {
			_, err := seedanceSKU(family, resolution, false)
			require.ErrorIs(t, err, ErrSeedanceUnsupportedSpec)
		}
	}
}

func TestSeedanceAdminPreservesEndpointBindingOnUnrelatedUpdate(t *testing.T) {
	account := seedanceTestAccount()
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{account.ID: account}}
	svc := &adminServiceImpl{accountRepo: repo}
	updated, err := svc.UpdateAccount(context.Background(), account.ID, &UpdateAccountInput{Extra: map[string]any{"supported_capabilities": []string{"video"}}})
	require.NoError(t, err)
	family, err := seedanceFamilyForAccount(updated, "ep-seedance")
	require.NoError(t, err)
	require.Equal(t, "2.0-standard", family)
	updated, err = svc.UpdateAccount(context.Background(), account.ID, &UpdateAccountInput{Extra: map[string]any{seedanceEndpointModelsExtraKey: map[string]any{}}})
	require.NoError(t, err)
	_, err = seedanceFamilyForAccount(updated, "ep-seedance")
	require.ErrorIs(t, err, ErrSeedanceUnsupportedSpec)
}

func TestSeedanceNativeTaskPathRouting(t *testing.T) {
	for _, prefix := range []string{"/api/v3", "/v3", "/v1", ""} {
		for _, suffix := range []string{"", "/task-1", "/:task_id", "/task-1?poll=1"} {
			path := prefix + "/contents/generations/tasks" + suffix
			require.True(t, IsSeedanceTasksPath(path), path)
			require.True(t, IsVideoGenerationIntent(path, "ep-123456", nil), path)
			require.Equal(t, GroupRoutingScopeVideo, RoutingScopeForRequest(path, "ep-123456", false), path)
			require.Equal(t, []string{PlatformOpenAI}, preferredPlatformsForRequest(path, "", "claude-alias", true), path)
		}
	}
	for _, path := range []string{"/v1/tasks/task-1", "/v1/videos/generations", "/v1/contents/generations/tasks/task-1/content", "/proxy/contents/generations/tasks", "/contents/generations/tasks123"} {
		require.False(t, IsSeedanceTasksPath(path), path)
	}
}

func TestSeedanceValidation(t *testing.T) {
	for _, body := range []string{`{`, `[]`, `{}`, `{"model":12,"content":[{}]}`, `{"model":"x","content":[]}`} {
		_, err := ParseSeedanceRequest([]byte(body))
		require.Error(t, err)
	}
	info, err := ParseSeedanceRequest([]byte(`{"model":"x","content":[{"type":"text","text":"first"},{"type":"text","text":"second"},{"type":"image_url","image_url":{"url":"https://example.com/a.png"}}]}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"prompt":"first\nsecond","images":[{"image_url":"https://example.com/a.png"}]}`, string(info.ModerationBody()))
	for _, id := range []string{"", "..", "a/b", "a?b", "a#b", "%2e%2e"} {
		_, err := buildSeedanceURL("https://example.com", SeedanceEndpointStatus, id)
		require.Error(t, err, id)
	}
	for base, want := range map[string]string{"https://example.com": "/api/v3", "https://example.com/proxy/": "/proxy/api/v3", "https://example.com/api/v3/": "/api/v3", "https://example.com/v3": "/v3"} {
		url, err := buildSeedanceURL(base, SeedanceEndpointCreate, "")
		require.NoError(t, err)
		require.Equal(t, "https://example.com"+want+"/contents/generations/tasks", url)
	}
}

func TestSeedanceRedactsUpstreamErrorsWithoutRetry(t *testing.T) {
	for _, transportError := range []bool{false, true} {
		body := `{"error":{"code":"QuotaExceeded","message":"quota exhausted"}}`
		upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 429, Body: io.NopCloser(strings.NewReader(body))}}}
		if transportError {
			upstream.responses = nil
			upstream.errors = []error{errors.New("connection lost waiting for job acknowledgement")}
		}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		ctx, account := context.Background(), seedanceTestAccount()
		create := seedancePreparedForTest(t, ctx, svc, account, []byte(`{"model":"video","content":[{"type":"text","text":"waves"}]}`))
		_, err := svc.ForwardSeedance(ctx, c, account, SeedanceEndpointCreate, "", create, func(*OpenAIForwardResult) error {
			t.Fatal("must not record an unsuccessful create")
			return nil
		})
		require.Error(t, err)
		require.Equal(t, 1, upstream.callCount)
		if !transportError {
			require.Equal(t, 429, w.Code)
			require.JSONEq(t, `{"error":{"code":"upstream_error","message":"Failed to process Seedance task"}}`, w.Body.String())
		}
	}
}

func TestSeedanceFailedBindingWithholdsTaskID(t *testing.T) {
	upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: 201, Body: io.NopCloser(strings.NewReader(`{"id":"task-1"}`))}}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	bindErr := errors.New("binding failed")
	ctx, account := context.Background(), seedanceTestAccount()
	create := seedancePreparedForTest(t, ctx, svc, account, []byte(`{"model":"video","content":[{"type":"text","text":"waves"}]}`))
	result, err := svc.ForwardSeedance(ctx, c, account, SeedanceEndpointCreate, "", create, func(result *OpenAIForwardResult) error {
		require.Equal(t, `{"id":"task-1"}`, string(result.ResponseBody))
		return bindErr
	})
	require.ErrorIs(t, err, bindErr)
	require.Nil(t, result)
	require.False(t, c.Writer.Written())
	require.Empty(t, w.Body.String())
	require.Equal(t, 1, upstream.callCount)
}

func TestSeedanceSchedulerFiltersBeforeTopK(t *testing.T) {
	allowed, ordinary, wrongMedia := seedanceTestAccount(), seedanceTestAccount(), seedanceTestAccount()
	allowed.Extra = map[string]any{"supported_capabilities": []string{"video"}}
	allowed.Priority = 10
	ordinary.ID++
	delete(ordinary.Credentials, "openai_capabilities")
	wrongMedia.ID += 2
	wrongMedia.Extra = map[string]any{"supported_capabilities": []string{"chat"}}
	snapshot := &openAISnapshotCacheStub{snapshotAccounts: []*Account{ordinary, wrongMedia, allowed}, accountsByID: map[int64]*Account{allowed.ID: allowed, ordinary.ID: ordinary, wrongMedia.ID: wrongMedia}}
	repo := &upstreamFiveSchedulerRepo{schedulerTestOpenAIAccountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{*ordinary, *wrongMedia, *allowed}}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	concurrency := &upstreamFiveConcurrencyCache{}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: cfg, cache: &schedulerTestGatewayCache{}, rateLimitService: newOpenAIAdvancedSchedulerRateLimitService("true"), schedulerSnapshot: &SchedulerSnapshotService{cache: snapshot}, concurrencyService: NewConcurrencyService(concurrency)}
	selection, decision, err := svc.SelectAccountWithSchedulerForCapabilityForUser(context.Background(), nil, "", "", "video", nil, OpenAIUpstreamTransportHTTPSSE, OpenAIEndpointCapabilitySeedance, false, 77, PlatformOpenAI)
	require.NoError(t, err)
	t.Cleanup(selection.ReleaseFunc)
	require.Equal(t, allowed.ID, selection.Account.ID)
	require.Equal(t, 1, decision.CandidateCount)
	require.Equal(t, []int64{allowed.ID}, concurrency.attempts)
}

func TestSeedanceTaskAccountNeverEscapesBinding(t *testing.T) {
	account := seedanceTestAccount()
	group, user := int64(25), int64(77)
	account.GroupIDs = []int64{group}
	repo := &upstreamFiveSchedulerRepo{lookup: func(id int64, _ int) (*Account, error) { require.Equal(t, account.ID, id); return account, nil }}
	concurrency := &upstreamFiveConcurrencyCache{}
	svc := &OpenAIGatewayService{accountRepo: repo, concurrencyService: NewConcurrencyService(concurrency)}
	ctx := context.Background()
	selected, err := svc.SelectSeedanceTaskAccount(ctx, &group, account.ID, "video", user)
	require.NoError(t, err)
	require.Equal(t, account.ID, selected.Account.ID)
	selected.ReleaseFunc()
	other := int64(88)
	for _, tc := range []struct {
		ctx   context.Context
		group *int64
	}{{ctx, &other}, {context.WithValue(ctx, ctxkey.APIKeyPinnedAccountID, other), &group}} {
		_, err := svc.SelectSeedanceTaskAccount(tc.ctx, tc.group, account.ID, "video", user)
		require.ErrorIs(t, err, ErrNoAvailableAccounts)
	}
	delete(account.Credentials, "openai_capabilities")
	_, err = svc.SelectSeedanceTaskAccount(ctx, &group, account.ID, "video", user)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
	require.Equal(t, []int64{account.ID}, concurrency.attempts)
}
