package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

type homePlanRepoFake struct{ PelicanTestRepository }

func (homePlanRepoFake) ListPlans(context.Context) ([]PelicanPlan, error) {
	return []PelicanPlan{{ID: 12, GroupID: 9}, {ID: 13, GroupID: 3}}, nil
}
func TestPelicanHomeSettings(t *testing.T) {
	ctx := context.Background()
	s := NewPelicanTestService(homePlanRepoFake{}, nil, nil, nil)
	r := &pelicanSettingsRepoStub{value: `{"display_name":"P","prompt":"x"}`}
	s.SetSettingsRepository(r)
	m, e := s.GetSettings(ctx)
	require.NoError(t, e)
	require.False(t, m.HomePublicEnabled)
	require.NotNil(t, m.HomePublicGroupIDs)
	on := true
	ids := []int64{9, 3}
	in := PelicanTestSettingsUpdate{DisplayName: "P", Prompt: "x", HomePublicGroupIDs: &ids, HomePublicEnabled: &on}
	m, e = s.UpdateSettings(ctx, in)
	require.NoError(t, e)
	require.True(t, m.HomePublicEnabled)
	require.Equal(t, ids, m.HomePublicGroupIDs)
	r.value = r.set
	legacy := PelicanTestSettingsUpdate{DisplayName: "P", Prompt: "new"}
	m, e = s.UpdateSettings(ctx, legacy)
	require.NoError(t, e)
	require.Equal(t, ids, m.HomePublicGroupIDs)
	require.True(t, m.HomePublicEnabled)
	for _, v := range [][]int64{{1, 2, 3, 4, 5, 6}, {9, 9}, {0}, {-1}, {12}} {
		in.HomePublicGroupIDs = &v
		count := r.sets
		_, e = s.UpdateSettings(ctx, in)
		require.ErrorIs(t, e, ErrPelicanInvalid)
		require.Equal(t, count, r.sets)
	}
	empty := []int64{}
	in.HomePublicGroupIDs = &empty
	m, e = s.UpdateSettings(ctx, in)
	require.NoError(t, e)
	require.Empty(t, m.HomePublicGroupIDs)
}
func TestPelicanHomeRenderer(t *testing.T) {
	var valid bytes.Buffer
	require.NoError(t, png.Encode(&valid, image.NewRGBA(image.Rect(0, 0, 960, 540))))
	var wrong bytes.Buffer
	require.NoError(t, png.Encode(&wrong, image.NewRGBA(image.Rect(0, 0, 64, 64))))
	for _, c := range []struct {
		name   string
		status int
		mime   string
		data   []byte
		ok     bool
	}{{"valid", 200, "image/png", valid.Bytes(), true}, {"invalid", 200, "image/png", []byte("not PNG"), false}, {"truncated", 200, "image/png", valid.Bytes()[:40], false}, {"geometry", 200, "image/png", wrong.Bytes(), false}, {"busy", 429, "text/plain", nil, false}, {"mime", 200, "text/html", valid.Bytes(), false}, {"large", 200, "image/png", make([]byte, maxPelicanPNG+1), false}} {
		t.Run(c.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var v map[string]string
				require.Equal(t, "POST", r.Method)
				require.Equal(t, "/render", r.URL.Path)
				require.NoError(t, json.NewDecoder(r.Body).Decode(&v))
				require.Equal(t, map[string]string{"html": "<svg/>"}, v)
				w.Header().Set("Content-Type", c.mime)
				w.WriteHeader(c.status)
				_, _ = w.Write(c.data)
			}))
			defer s.Close()
			render, e := newHomeRenderer(s.URL + "/render")
			require.NoError(t, e)
			b, e := render(context.Background(), "<svg/>")
			if c.ok {
				require.NoError(t, e)
				require.Equal(t, c.data, b)
			} else {
				require.Error(t, e)
			}
		})
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/render" {
			t.Errorf("followed redirect")
		}
		http.Redirect(w, r, "/redirect-target", 307)
	}))
	defer redirect.Close()
	render, e := newHomeRenderer(redirect.URL + "/render")
	require.NoError(t, e)
	_, e = render(context.Background(), "x")
	require.Error(t, e)
	_, e = render(context.Background(), strings.Repeat("x", (256<<10)+1))
	require.Error(t, e)
	_, e = newHomeRenderer("https://user:secret@renderer/render")
	require.Error(t, e)
}

type homeWorkerFake struct{ polls chan struct{} }

func (f homeWorkerFake) PendingHomeJobs(ctx context.Context, _ string) ([]PelicanHomeJob, error) {
	select {
	case f.polls <- struct{}{}:
	case <-ctx.Done():
	}
	return nil, nil
}
func (homeWorkerFake) RenderHomeJob(context.Context, PelicanHomeJob, string, PelicanHomeRender) error {
	panic("no jobs")
}
func TestPelicanHomeWorkerStartsAndCoalescesWake(t *testing.T) {
	s := NewPelicanTestService(nil, nil, nil, nil)
	f := homeWorkerFake{make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); s.runHomeWorker(ctx, f, nil) }()
	select {
	case <-f.polls:
	case <-time.After(time.Second):
		t.Fatal("missing startup fill")
	}
	for range 10 {
		s.notifyHomeWorker()
	}
	select {
	case <-f.polls:
	case <-time.After(time.Second):
		t.Fatal("missing increment")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
}

type homeWorkerScript struct {
	pending func() []PelicanHomeJob
	attempt func(PelicanHomeJob) error
}

func (f homeWorkerScript) PendingHomeJobs(context.Context, string) ([]PelicanHomeJob, error) {
	return f.pending(), nil
}

func (f homeWorkerScript) RenderHomeJob(_ context.Context, job PelicanHomeJob, _ string, _ PelicanHomeRender) error {
	return f.attempt(job)
}

func TestPelicanHomeWorkerContentionBacksOffWithoutLosingJobsOrRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewPelicanTestService(nil, nil, nil, nil)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		first := PelicanHomeJob{GrantID: 1, ResultID: 10, Model: "astra"}
		failed := PelicanHomeJob{GrantID: 2, ResultID: 20, Model: "sol"}
		last := PelicanHomeJob{GrantID: 3, ResultID: 30, Model: "sol"}
		locksBusy := true
		var polls int
		var attempts []PelicanHomeJob
		f := homeWorkerScript{
			pending: func() []PelicanHomeJob {
				polls++
				if polls == 1 {
					return []PelicanHomeJob{failed}
				}
				return []PelicanHomeJob{first, failed, last}
			},
			attempt: func(job PelicanHomeJob) error {
				attempts = append(attempts, job)
				if job == failed && len(attempts) == 1 {
					return errors.New("renderer failed")
				}
				if locksBusy {
					return fmt.Errorf("replica: %w", ErrPelicanHomeRenderBusy)
				}
				return nil
			},
		}
		go s.runHomeWorker(ctx, f, nil)
		synctest.Wait()
		s.notifyHomeWorker()
		synctest.Wait()
		require.Equal(t, []PelicanHomeJob{failed, first}, attempts, "skip the rest of a contended batch")
		for range 10 {
			s.notifyHomeWorker()
			synctest.Wait()
		}
		require.Equal(t, 2, polls, "queued wakes cannot bypass contention backoff")
		locksBusy = false
		time.Sleep(10 * time.Second)
		synctest.Wait()
		require.Equal(t, 3, polls, "refresh pending jobs automatically after contention")
		require.Equal(t, []PelicanHomeJob{failed, first, first, last}, attempts, "unvisited jobs survive; do not reset the failed job's cooldown")

		time.Sleep(time.Minute)
		synctest.Wait()
		require.Contains(t, attempts[4:], failed, "failed job remains eligible after its cooldown")
	})
}
