package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const PelicanHomeImagePrefix = "/api/v1/public/model-observatory/images/"
const pelicanRenderVersion = "svg-png-960x540-v1"
const maxPelicanPNG = 2 << 20

// ErrPelicanHomeRenderBusy means another replica owns the transaction lock.
var ErrPelicanHomeRenderBusy = errors.New("pelican home render lock busy")

type PelicanHomeManifest struct {
	Enabled bool               `json:"enabled"`
	Groups  []PelicanHomeGroup `json:"groups"`
}
type PelicanHomeGroup struct {
	Label   string              `json:"label"`
	Results []PelicanHomeResult `json:"results"`
}
type PelicanHomeResult struct {
	Failed    bool      `json:"failed,omitempty"`
	Model     string    `json:"model"`
	Round     int64     `json:"round"`
	TestedAt  time.Time `json:"tested_at"`
	LatencyMS int64     `json:"latency_ms"`
	ImageURL  string    `json:"image_url"`
}

// Public reads are deliberately separate from the private gallery and rendering interfaces.
type PelicanHomeReader interface {
	HomeManifest(context.Context) (PelicanHomeManifest, error)
	HomeImage(context.Context, string, bool) ([]byte, error)
}
type PelicanHomeJob struct {
	GrantID, ResultID int64
	Model             string
}
type PelicanHomeRender func(context.Context, string) ([]byte, error)
type PelicanHomeWorkerRepository interface {
	PendingHomeJobs(context.Context, string) ([]PelicanHomeJob, error)
	RenderHomeJob(context.Context, PelicanHomeJob, string, PelicanHomeRender) error
}

func (s *PelicanTestService) HomeManifest(ctx context.Context) (PelicanHomeManifest, error) {
	r, ok := s.repo.(PelicanHomeReader)
	if !ok {
		return PelicanHomeManifest{}, errors.New("public gallery unavailable")
	}
	return r.HomeManifest(ctx)
}
func (s *PelicanTestService) HomeImage(ctx context.Context, digest string, metadataOnly bool) ([]byte, error) {
	r, ok := s.repo.(PelicanHomeReader)
	if !ok {
		return nil, errors.New("public gallery unavailable")
	}
	return r.HomeImage(ctx, digest, metadataOnly)
}
func (s *PelicanTestService) notifyHomeWorker() {
	select {
	case s.homeWake <- struct{}{}:
	default:
	}
}
func (s *PelicanTestService) startHomeWorker(ctx context.Context) {
	endpoint := strings.TrimSpace(os.Getenv("PELICAN_RENDERER_URL"))
	if endpoint == "" {
		return
	}
	r, ok := s.repo.(PelicanHomeWorkerRepository)
	if !ok {
		return
	}
	render, err := newHomeRenderer(endpoint)
	if err != nil {
		log.Print("pelican home: invalid renderer configuration")
		return
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.runHomeWorker(ctx, r, render) }()
}
func (s *PelicanTestService) runHomeWorker(ctx context.Context, r PelicanHomeWorkerRepository, render PelicanHomeRender) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	retry := map[PelicanHomeJob]time.Time{}
	var lockBackoff time.Duration
	for ctx.Err() == nil {
		jobs, err := r.PendingHomeJobs(ctx, pelicanRenderVersion)
		if err != nil {
			if ctx.Err() == nil {
				log.Print("pelican home: pending result lookup failed")
			}
		} else {
			// Preserve cooldowns for the entire pending batch, including jobs
			// we may not visit if the global advisory lock is busy.
			next := make(map[PelicanHomeJob]time.Time)
			now := time.Now()
			for _, job := range jobs {
				if after := retry[job]; now.Before(after) {
					next[job] = after
				}
			}
			contended := false
			for _, job := range jobs {
				if ctx.Err() != nil {
					return
				}
				if time.Now().Before(next[job]) {
					continue
				}
				delete(next, job)
				jobCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
				err := r.RenderHomeJob(jobCtx, job, pelicanRenderVersion, render)
				cancel()
				if errors.Is(err, ErrPelicanHomeRenderBusy) {
					contended = true
					break
				}
				if err != nil && ctx.Err() == nil {
					log.Printf("pelican home: render not published (result %d)", job.ResultID)
					next[job] = time.Now().Add(time.Minute)
				}
			}
			retry = next
			if contended {
				if lockBackoff == 0 {
					lockBackoff = time.Second
				} else if lockBackoff < 4*time.Second {
					lockBackoff *= 2
				}
				timer := time.NewTimer(lockBackoff + rand.N(lockBackoff)) // at most 8s, stagger replicas
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
				// Wakes cannot bypass backoff. Any queued notification is
				// covered by the new pending-job snapshot before we retry.
				select {
				case <-s.homeWake:
				default:
				}
				continue
			}
			lockBackoff = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.homeWake:
		}
	}
}
func newHomeRenderer(endpoint string) (PelicanHomeRender, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "/render" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid renderer endpoint")
	}
	// No proxy, cookies, credentials, redirects or user-controlled destination.
	client := &http.Client{Timeout: 16 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 1, IdleConnTimeout: time.Minute}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, html string) ([]byte, error) {
		if len(html) == 0 || len(html) > 256<<10 {
			return nil, errors.New("invalid renderer input length")
		}
		var body bytes.Buffer
		enc := json.NewEncoder(&body)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(struct {
			HTML string `json:"html"`
		}{html}); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
			return nil, fmt.Errorf("renderer did not return PNG (HTTP %d)", resp.StatusCode)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxPelicanPNG+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxPelicanPNG {
			return nil, errors.New("oversized renderer output")
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != 960 || cfg.Height != 540 {
			return nil, errors.New("invalid renderer PNG geometry")
		}
		if _, err = png.Decode(bytes.NewReader(b)); err != nil {
			return nil, errors.New("invalid renderer PNG")
		}
		return b, nil
	}, nil
}
