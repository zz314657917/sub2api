package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	pkgip "github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type asyncImageMemoryStore struct {
	mu    sync.RWMutex
	tasks map[string]*service.ImageTaskRecord
}

type asyncImageResultStorage struct{}

func (asyncImageResultStorage) Save(_ context.Context, key, _ string, _ []byte) (string, error) {
	return "https://example.test/" + key, nil
}

func (s *asyncImageMemoryStore) Save(_ context.Context, task *service.ImageTaskRecord, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *task
	copy.Result = append(json.RawMessage(nil), task.Result...)
	copy.Error = append(json.RawMessage(nil), task.Error...)
	s.tasks[task.ID] = &copy
	return nil
}

func (s *asyncImageMemoryStore) Get(_ context.Context, id string) (*service.ImageTaskRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task := s.tasks[id]
	if task == nil {
		return nil, service.ErrImageTaskNotFound
	}
	copy := *task
	copy.Result = append(json.RawMessage(nil), task.Result...)
	copy.Error = append(json.RawMessage(nil), task.Error...)
	return &copy, nil
}

func TestAsyncImageHandlerSubmitAndPoll(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &asyncImageMemoryStore{tasks: make(map[string]*service.ImageTaskRecord)}
	uploader := service.NewImageResultUploader(asyncImageResultStorage{}, "images/", 1024, nil)
	tasks := service.NewImageTaskServiceWithUploader(store, uploader, time.Hour, time.Minute)
	release := make(chan struct{})
	h := &AsyncImageHandler{tasks: tasks}
	h.execute = func(_ string, c *gin.Context) {
		<-release
		c.JSON(http.StatusOK, gin.H{"created": 123, "data": []gin.H{{"b64_json": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9JYlUAAAAASUVORK5CYII="}}})
	}

	router := gin.New()
	h.BindEngine(router)
	router.Use(func(c *gin.Context) {
		groupID := int64(3)
		c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
			ID:      9,
			UserID:  7,
			GroupID: &groupID,
			Group:   &service.Group{ID: groupID, Platform: service.PlatformOpenAI, AllowImageGeneration: true},
		})
		c.Next()
	})
	router.POST("/v1/images/generations/async", h.Submit)
	router.GET("/v1/images/tasks/:task_id", h.Get)

	requestCtx, cancelRequest := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations/async", strings.NewReader(`{"model":"gpt-image-1","prompt":"cat"}`)).WithContext(requestCtx)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusAccepted, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.Equal(t, "3", w.Header().Get("Retry-After"))

	var accepted struct {
		TaskID  string `json:"task_id"`
		Status  string `json:"status"`
		PollURL string `json:"poll_url"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &accepted))
	require.Equal(t, service.ImageTaskStatusProcessing, accepted.Status)
	require.Equal(t, "/v1/images/tasks/"+accepted.TaskID, accepted.PollURL)
	require.Equal(t, accepted.PollURL, w.Header().Get("Location"))

	// The detached background request must survive completion of/cancellation
	// from the short submission request.
	cancelRequest()
	close(release)
	require.Eventually(t, func() bool {
		got, err := tasks.Get(context.Background(), service.ImageTaskOwner{UserID: 7, APIKeyID: 9}, accepted.TaskID)
		return err == nil && got.Status == service.ImageTaskStatusCompleted
	}, time.Second, 10*time.Millisecond)

	pollReq := httptest.NewRequest(http.MethodGet, accepted.PollURL, nil)
	pollWriter := httptest.NewRecorder()
	router.ServeHTTP(pollWriter, pollReq)
	require.Equal(t, http.StatusOK, pollWriter.Code)
	require.Equal(t, "no-store", pollWriter.Header().Get("Cache-Control"))
	require.Empty(t, pollWriter.Header().Get("Retry-After"))
	require.Contains(t, pollWriter.Body.String(), "https://example.test/images/")
}

func TestFeature20261108ImageSizeAsyncActualExecution(t *testing.T) {
	for _, endpoint := range []string{"generations", "edits"} {
		for _, multipartBody := range []bool{false, true} {
			for _, supported := range []bool{false, true} {
				t.Run(endpoint+fmt.Sprint("/multipart=", multipartBody, "/supported=", supported), func(t *testing.T) {
					h, _, up := featureSizeHandler(t)
					up.respond = func(*http.Request, int64, int) *http.Response {
						return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"created":123,"data":[{"b64_json":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9JYlUAAAAASUVORK5CYII="}]}`))}
					}
					store := &asyncImageMemoryStore{tasks: make(map[string]*service.ImageTaskRecord)}
					tasks := service.NewImageTaskServiceWithUploader(store, service.NewImageResultUploader(asyncImageResultStorage{}, "images/", 1024, nil), time.Hour, time.Minute)
					async := NewAsyncImageHandler(tasks, h)
					engine := gin.New()
					async.BindEngine(engine)
					size := "2048x1024"
					if supported {
						size = "1024x1024"
					}
					body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"cat","size":"` + size + `","images":[{"image_url":"https://example.test/image.png"}]}`)
					ct := "application/json"
					if multipartBody {
						var b bytes.Buffer
						w := multipart.NewWriter(&b)
						for k, v := range map[string]string{"model": "gpt-image-2.6-flare", "prompt": "cat", "size": size} {
							require.NoError(t, w.WriteField(k, v))
						}
						if endpoint == "edits" {
							p, err := w.CreateFormFile("image", "a.png")
							require.NoError(t, err)
							_, err = p.Write([]byte("image"))
							require.NoError(t, err)
						}
						require.NoError(t, w.Close())
						body = b.Bytes()
						ct = w.FormDataContentType()
					}
					// Execute through the exact engine that accepted the submission, without a
					// fixture execute replacement or bypass of the real gateway route resolver.
					engine.POST("/v1/images/"+endpoint+"/async", func(c *gin.Context) {
						source, _ := featureSizeHandlerContext(c.Request.URL.Path, ct, nil)
						for k, v := range source.Keys {
							c.Set(k, v)
						}
						async.Submit(c)
					})
					request := httptest.NewRequest(http.MethodPost, "/v1/images/"+endpoint+"/async", bytes.NewReader(body))
					request.Header.Set("Content-Type", ct)
					rec := httptest.NewRecorder()
					engine.ServeHTTP(rec, request)
					require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
					var accepted struct {
						TaskID string `json:"task_id"`
					}
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &accepted))
					var task *service.ImageTaskRecord
					status := service.ImageTaskStatusFailed
					if supported {
						status = service.ImageTaskStatusCompleted
					}
					require.Eventually(t, func() bool {
						var err error
						task, err = store.Get(context.Background(), accepted.TaskID)
						return err == nil && task.Status == status
					}, time.Second, 10*time.Millisecond)
					if !supported {
						require.Contains(t, string(task.Error), "2K tier")
						require.Empty(t, up.ids)
					} else {
						require.Equal(t, []int64{1}, up.ids)
						require.Contains(t, string(task.Result), "https://example.test/images/")
						poll, writer := featureSizeHandlerContext("/v1/images/tasks/"+accepted.TaskID, "", nil)
						poll.Params = gin.Params{{Key: "task_id", Value: accepted.TaskID}}
						async.Get(poll)
						require.Equal(t, http.StatusOK, writer.Code, writer.Body.String())
						require.Contains(t, writer.Body.String(), service.ImageTaskStatusCompleted)
					}
				})
			}
		}
	}
}

func TestImageTaskAdminToggle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &asyncImageMemoryStore{tasks: make(map[string]*service.ImageTaskRecord)}
	uploader := service.NewImageResultUploader(asyncImageResultStorage{}, "images/", 1024, nil)
	enabled := false
	tasks := service.NewImageTaskServiceWithResolver(store, func() (*service.ImageResultUploader, bool) {
		return uploader, enabled
	}, time.Hour, time.Minute)
	h := &AsyncImageHandler{tasks: tasks}
	h.execute = func(_ string, c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": []gin.H{{"b64_json": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9JYlUAAAAASUVORK5CYII="}}})
	}

	router := gin.New()
	h.BindEngine(router)
	router.Use(func(c *gin.Context) {
		groupID := int64(3)
		c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
			ID:      9,
			UserID:  7,
			GroupID: &groupID,
			Group:   &service.Group{ID: groupID, Platform: service.PlatformOpenAI, AllowImageGeneration: true},
		})
		c.Next()
	})
	router.POST("/v1/images/generations/async", h.Submit)

	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations/async", strings.NewReader(`{"model":"gpt-image-1","prompt":"cat"}`))
	req.Header.Set("Content-Type", "application/json")
	disabled := httptest.NewRecorder()
	router.ServeHTTP(disabled, req)
	require.Equal(t, http.StatusNotFound, disabled.Code)

	enabled = true
	enabledRequest := httptest.NewRequest(http.MethodPost, "/v1/images/generations/async", strings.NewReader(`{"model":"gpt-image-1","prompt":"cat"}`))
	enabledRequest.Header.Set("Content-Type", "application/json")
	enabledWriter := httptest.NewRecorder()
	router.ServeHTTP(enabledWriter, enabledRequest)
	require.Equal(t, http.StatusAccepted, enabledWriter.Code)
}

func TestFeature20261108AsyncImageEngineBinding(t *testing.T) {
	engine := gin.New()
	other := gin.New()
	h := &AsyncImageHandler{}
	require.Panics(t, func() { h.BindEngine(nil) })
	require.Nil(t, h.engine)
	h.BindEngine(engine)
	require.NotPanics(t, func() { h.BindEngine(engine) })
	require.Panics(t, func() { h.BindEngine(other) })
	require.Panics(t, func() { h.BindEngine(nil) })
	require.Same(t, engine, h.engine)
	store := &asyncImageMemoryStore{tasks: make(map[string]*service.ImageTaskRecord)}
	tasks := service.NewImageTaskServiceWithUploader(store, service.NewImageResultUploader(asyncImageResultStorage{}, "images/", 1024, nil), time.Hour, time.Minute)
	unbound := NewAsyncImageHandler(tasks, nil)
	executed := false
	unbound.execute = func(string, *gin.Context) { executed = true }
	c, w := featureSizeHandlerContext("/v1/images/generations/async", "application/json", []byte(`{"model":"gpt-image-2.6-flare","prompt":"cat"}`))
	unbound.Submit(c)
	require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
	require.Empty(t, store.tasks)
	require.False(t, executed)
}

func TestFeature20261108AsyncImageContextStateAndIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, remote        string
		proxies             []string
		headers             []string
		platform            string
		forwarded           bool
		wantGin, wantCompat string
	}{
		{name: "disabled", remote: "127.0.0.1:1234", wantGin: "127.0.0.1", wantCompat: "127.0.0.1"},
		{name: "trusted-loopback", remote: "127.0.0.1:1234", proxies: []string{"127.0.0.0/8"}, wantGin: "8.8.8.8", wantCompat: "8.8.8.8"},
		{name: "untrusted-spoof", remote: "203.0.113.42:1234", proxies: []string{"127.0.0.0/8"}, wantGin: "203.0.113.42", wantCompat: "203.0.113.42"},
		{name: "custom-header", remote: "127.0.0.1:1234", proxies: []string{"127.0.0.0/8"}, headers: []string{"X-Task-IP"}, wantGin: "1.1.1.1", wantCompat: "1.1.1.1"},
		{name: "trusted-platform", remote: "203.0.113.42:1234", platform: "X-Task-IP", wantGin: "1.1.1.1", wantCompat: "1.1.1.1"},
		{name: "legacy-snapshot", remote: "203.0.113.42:1234", forwarded: true, wantGin: "203.0.113.42", wantCompat: "1.1.1.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := gin.New()
			require.NoError(t, engine.SetTrustedProxies(tc.proxies))
			if tc.headers != nil {
				engine.RemoteIPHeaders = tc.headers
			}
			engine.TrustedPlatform = tc.platform
			original := gin.CreateTestContextOnly(httptest.NewRecorder(), engine)
			body := []byte(`{"prompt":"cat"}`)
			type contextKey string
			parent, cancelParent := context.WithCancel(context.WithValue(context.Background(), contextKey("request"), "retained"))
			defer cancelParent()
			original.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits/async?mode=exact", bytes.NewReader(body)).WithContext(parent)
			original.Request.RemoteAddr = tc.remote
			original.Request.Header.Set("X-Forwarded-For", "8.8.8.8")
			original.Request.Header.Set("X-Task-IP", "1.1.1.1")
			original.Request.Header.Set("Content-Type", "application/json")
			pkgip.SetForwardedIPSettings(original, tc.forwarded, []string{"X-Task-IP"})
			auth := &service.APIKey{ID: 19, UserID: 7, Group: &service.Group{ID: 100, Platform: service.PlatformOpenAI}}
			original.Set(string(middleware2.ContextKeyAPIKey), auth)
			original.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 7, Concurrency: 3})
			original.Set(securityAuditCompletedContextKey, true)
			for _, key := range []string{"request_id", "request_start", "pinned_account_id", "subscription", "api_key_route_state"} {
				original.Set(key, &struct{ Value string }{key})
			}
			original.Params = gin.Params{{Key: "id", Value: "one"}}
			beforeHeaders := original.Request.Header.Clone()
			beforeRemote := original.Request.RemoteAddr
			require.Equal(t, tc.wantGin, original.ClientIP())
			require.Equal(t, tc.wantCompat, pkgip.GetClientIP(original))
			original.Abort()
			original.JSON(http.StatusAccepted, gin.H{"submission": true})
			detached, rec, cancel := newAsyncImageContext(original, engine, body, time.Minute)
			defer cancel()
			require.False(t, detached.IsAborted())
			require.False(t, detached.Writer.Written())
			require.Empty(t, rec.Body.String())
			require.NotSame(t, original.Writer, detached.Writer)
			require.Equal(t, tc.wantGin, detached.ClientIP())
			require.Equal(t, tc.wantCompat, pkgip.GetClientIP(detached))
			require.Equal(t, tc.wantCompat, pkgip.GetSecurityClientIP(detached, false))
			require.Equal(t, beforeHeaders, detached.Request.Header)
			require.Equal(t, beforeRemote, detached.Request.RemoteAddr)
			require.Equal(t, "POST", detached.Request.Method)
			require.Equal(t, "mode=exact", detached.Request.URL.RawQuery)
			require.Equal(t, "/v1/images/edits", detached.Request.URL.Path)
			require.Equal(t, "/v1/images/edits/async", original.Request.URL.Path)
			require.Equal(t, int64(len(body)), detached.Request.ContentLength)
			got, err := io.ReadAll(detached.Request.Body)
			require.NoError(t, err)
			require.Equal(t, body, got)
			replay, err := detached.Request.GetBody()
			require.NoError(t, err)
			got, err = io.ReadAll(replay)
			require.NoError(t, err)
			require.NoError(t, replay.Close())
			require.Equal(t, body, got)
			require.Equal(t, "retained", detached.Request.Context().Value(contextKey("request")))
			for key, value := range original.Keys {
				require.Equal(t, value, detached.Keys[key], key)
			}
			require.Same(t, auth, detached.Keys[string(middleware2.ContextKeyAPIKey)])
			original.Set("only-original", true)
			detached.Set("only-task", true)
			require.NotContains(t, detached.Keys, "only-original")
			require.NotContains(t, original.Keys, "only-task")
			detached.Params[0].Value = "two"
			require.Equal(t, "one", original.Params[0].Value)
			detached.Request.Header.Set("X-Task-IP", "9.9.9.9")
			require.Equal(t, "1.1.1.1", original.Request.Header.Get("X-Task-IP"))
			cancelParent()
			require.NoError(t, detached.Request.Context().Err())
			cancel()
			require.ErrorIs(t, detached.Request.Context().Err(), context.Canceled)
		})
	}
}

func TestFeature20261108AsyncImageTimeoutAndTerminalGuards(t *testing.T) {
	engine := gin.New()
	c, _ := featureSizeHandlerContext("/v1/images/generations/async", "application/json", []byte(`{"prompt":"cat"}`))
	taskCtx, rec, cancel := newAsyncImageContext(c, engine, []byte(`{"prompt":"cat"}`), time.Millisecond)
	defer cancel()
	<-taskCtx.Request.Context().Done()
	require.ErrorIs(t, taskCtx.Request.Context().Err(), context.DeadlineExceeded)
	store := &asyncImageMemoryStore{tasks: make(map[string]*service.ImageTaskRecord)}
	tasks := service.NewImageTaskServiceWithUploader(store, service.NewImageResultUploader(asyncImageResultStorage{}, "images/", 1024, nil), time.Hour, time.Minute)
	task, err := tasks.Create(context.Background(), service.ImageTaskOwner{UserID: 7, APIKeyID: 1})
	require.NoError(t, err)
	h := &AsyncImageHandler{tasks: tasks, execute: func(string, *gin.Context) {}}
	h.run(task.ID, service.PlatformOpenAI, taskCtx, rec, cancel)
	got, err := store.Get(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, service.ImageTaskStatusFailed, got.Status)
	require.Contains(t, string(got.Error), "timed out")
	for _, terminal := range []string{"abort", "written", "canceled"} {
		t.Run(terminal, func(t *testing.T) {
			gateway, _, up := featureSizeHandler(t)
			source, _ := featureSizeHandlerContext("/v1/images/generations/async", "application/json", nil)
			detached, _, stop := newAsyncImageContext(source, engine, []byte(`{"model":"gpt-image-2.6-flare","prompt":"cat","size":"1024x1024"}`), time.Minute)
			defer stop()
			switch terminal {
			case "abort":
				detached.Abort()
			case "written":
				detached.JSON(409, gin.H{"stop": true})
			case "canceled":
				stop()
			}
			gateway.Images(detached)
			require.Empty(t, up.ids)
		})
	}
}
