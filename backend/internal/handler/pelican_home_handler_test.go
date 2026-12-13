package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type homeReaderFake struct {
	pelicanAPI
	m             service.PelicanHomeManifest
	reads, images int
	metadataOnly  bool
}

func (f *homeReaderFake) HomeManifest(context.Context) (service.PelicanHomeManifest, error) {
	f.reads++
	return f.m, nil
}
func (f *homeReaderFake) HomeImage(_ context.Context, _ string, meta bool) ([]byte, error) {
	f.images++
	f.metadataOnly = meta
	if !f.m.Enabled {
		return nil, service.ErrPelicanNotFound
	}
	return []byte("fixture"), nil
}
func TestPelicanHomeConditionalRoutes(t *testing.T) {
	f := &homeReaderFake{m: service.PelicanHomeManifest{Enabled: true, Groups: []service.PelicanHomeGroup{{Label: "A", Results: []service.PelicanHomeResult{}}, {Label: "B", Results: []service.PelicanHomeResult{}}}}}
	h := &PelicanTestHandler{svc: f}
	g := gin.New()
	g.GET("/m", h.HomeManifest)
	g.GET("/i/:name", h.HomeImage)
	get := func(path, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	w := get("/m", "")
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `{"code":0,"message":"success","data":{"enabled":true,"groups":[{"label":"A","results":[]},{"label":"B","results":[]}]}}`, w.Body.String())
	tag := w.Header().Get("ETag")
	require.NotEmpty(t, tag)
	require.Contains(t, w.Header().Get("Cache-Control"), "no-cache")
	w = get("/m", "W/"+tag)
	require.Equal(t, 304, w.Code)
	require.Empty(t, w.Body.String())
	require.Equal(t, 2, f.reads)
	for _, change := range []func(){func() { f.m.Groups[0], f.m.Groups[1] = f.m.Groups[1], f.m.Groups[0] }, func() { f.m.Groups[0].Label = "renamed" }, func() {
		f.m.Groups[0].Results = append(f.m.Groups[0].Results, service.PelicanHomeResult{ImageURL: "/first"})
	}, func() { f.m.Groups[0].Results[0].ImageURL = "/second" }} {
		change()
		w = get("/m", tag)
		require.Equal(t, 200, w.Code)
		require.NotEqual(t, tag, w.Header().Get("ETag"))
		tag = w.Header().Get("ETag")
	}
	path := "/i/" + strings.Repeat("a", 64) + ".png"
	w = get(path, "")
	require.Equal(t, 200, w.Code)
	require.Equal(t, "image/png", w.Header().Get("Content-Type"))
	require.False(t, f.metadataOnly)
	imageTag := w.Header().Get("ETag")
	w = get(path, imageTag)
	require.Equal(t, 304, w.Code)
	require.True(t, f.metadataOnly)
	f.m.Enabled = false
	f.m.Groups = []service.PelicanHomeGroup{}
	w = get(path, imageTag)
	require.Equal(t, 404, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	w = get(path, "*")
	require.Equal(t, 404, w.Code)
	require.Equal(t, 4, f.images)
	w = get("/m", tag)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"enabled":false`)
	w = get("/i/invalid.png", "*")
	require.Equal(t, 404, w.Code)
	require.Equal(t, 4, f.images)
}
