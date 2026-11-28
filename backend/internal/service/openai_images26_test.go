package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"mime/multipart"
	"net/textproto"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

func TestFeature20261108Image26ParametersAndNoFallback(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, credential := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
			for _, endpoint := range []string{openAIImagesGenerationsEndpoint, openAIImagesEditsEndpoint} {
				for _, asMultipart := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/%s/%t", model, credential, endpoint, asMultipart), func(t *testing.T) {
						body := []byte(`{"model":"` + model + `","prompt":"cat","complexity":"high","frame_count":2,"frame_duration_ms":120,"svg":{"model":"svg-author","unknown":{"ok":true}},"unknown_native":{"retain":true}}`)
						if endpoint == openAIImagesEditsEndpoint {
							body = []byte(strings.TrimSuffix(string(body), "}") + `,"images":[{"image_url":"data:image/png;base64,` + nativeTestPNG + `"}],"markup":{"image_url":"data:image/png;base64,` + nativeTestPNG + `"}}`)
						}
						ct := "application/json"
						if asMultipart {
							var b bytes.Buffer
							w := multipart.NewWriter(&b)
							for k, v := range map[string]string{"model": model, "prompt": "cat", "complexity": "high", "frame_count": "2", "frame_duration_ms": "120", "svg": `{"model":"svg-author","unknown":{"ok":true}}`} {
								require.NoError(t, w.WriteField(k, v))
							}
							if endpoint == openAIImagesEditsEndpoint {
								for _, name := range []string{"image", "markup"} {
									p, e := w.CreateFormFile(name, "a.png")
									require.NoError(t, e)
									_, e = p.Write([]byte("fake"))
									require.NoError(t, e)
								}
							}
							require.NoError(t, w.Close())
							body = b.Bytes()
							ct = w.FormDataContentType()
						}
						rec := httptest.NewRecorder()
						c, _ := gin.CreateTestContext(rec)
						c.Request = httptest.NewRequest("POST", endpoint, bytes.NewReader(body))
						c.Request.Header.Set("Content-Type", ct)
						svc := &OpenAIGatewayService{cfg: &config.Config{}}
						parsed, err := svc.ParseOpenAIImagesRequest(c, body)
						require.NoError(t, err)
						payload, _, err := buildOpenAIImagesOAuthPayload(parsed, model)
						require.NoError(t, err)
						require.Equal(t, "high", gjson.GetBytes(payload, "complexity").String())
						require.EqualValues(t, 2, gjson.GetBytes(payload, "frame_count").Int())
						require.True(t, gjson.GetBytes(payload, "svg.unknown.ok").Bool())
						if !asMultipart {
							require.True(t, gjson.GetBytes(payload, "unknown_native.retain").Bool())
						}
						if endpoint == openAIImagesEditsEndpoint {
							require.NotEmpty(t, gjson.GetBytes(payload, "markup.image_url").String())
							require.NotEmpty(t, parsed.ModerationBody())
						}
						_, err = buildOpenAIImagesResponsesRequest(parsed, model)
						require.ErrorContains(t, err, "native Images")
						for _, status := range []int{404, 405} {
							up := &httpUpstreamRecorder{resp: &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"missing"}}`))}}
							svc.httpUpstream = up
							account := &Account{ID: 1, Platform: PlatformOpenAI, Type: credential, Credentials: map[string]any{"access_token": "fake-feature-token"}}
							_, err = svc.ForwardImages(context.Background(), c, account, body, parsed, "")
							require.Error(t, err)
							require.Equal(t, credential, account.Type)
							require.EqualValues(t, 1, account.ID)
							require.Equal(t, "fake-feature-token", account.Credentials["access_token"])
							require.Len(t, up.requests, 1)
							require.Contains(t, up.requests[0].URL.Path, "/images/")
						}
					})
				}
			}
		}
	}
}

func TestFeature20261108Image26JSONStreamOutputBarrier(t *testing.T) {
	for _, failWrite := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		if failWrite {
			c.Writer = &nativeImagesPartialFailWriter{ResponseWriter: c.Writer, err: io.ErrClosedPipe}
		}
		parsed := &OpenAIImagesRequest{Endpoint: openAIImagesEditsEndpoint, Model: "gpt-image-2.6-flare", ResponseFormat: "url", OutputFormat: "svg"}
		resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"created":1,"output_format":"svg","data":[{"b64_json":"YQ==","metadata":{"keep":true}},{"b64_json":"Yg=="}],"usage":{"input_tokens":7,"output_tokens":3}}`))}
		svc := &OpenAIGatewayService{cfg: &config.Config{}}
		usage, count, _, _, err := svc.handleCodexDirectImagesStreamingResponse(resp, c, time.Now(), parsed)
		require.Equal(t, 2, count)
		require.Equal(t, 7, usage.InputTokens)
		if failWrite {
			require.NotEmpty(t, rec.Body.String())
			var barrier *codexDirectImagesOutputWrittenError
			require.ErrorAs(t, err, &barrier)
			var replay *UpstreamFailoverError
			require.False(t, errors.As(err, &replay))
		} else {
			require.NoError(t, err)
			require.Contains(t, rec.Body.String(), "image_edit.completed")
			require.Contains(t, rec.Body.String(), `"metadata":{"keep":true}`)
			require.Equal(t, 1, strings.Count(rec.Body.String(), `"usage"`))
			require.Contains(t, rec.Body.String(), "data:image/svg+xml;base64,")
		}
	}
}

func TestFeature20261108Image26MarkupTransportAndMIME(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, credential := range []string{AccountTypeAPIKey, AccountTypeOAuth, AccountTypeSetupToken} {
			for _, endpoint := range []string{openAIImagesGenerationsEndpoint, openAIImagesEditsEndpoint} {
				for _, multipartBody := range []bool{false, true} {
					body := []byte(`{"model":"` + model + `","prompt":"cat","complexity":"high","svg":{"unknown":true},"unknown":{"retain":true}}`)
					if endpoint == openAIImagesEditsEndpoint {
						body = []byte(strings.TrimSuffix(string(body), "}") + `,"images":[{"image_url":"data:image/png;base64,QUJD"}],"markup":{"image_url":"data:image/png;base64,REVG","unknown":true}}`)
					}
					ct := "application/json"
					if multipartBody {
						var b bytes.Buffer
						w := multipart.NewWriter(&b)
						for k, v := range map[string]string{"model": model, "prompt": "cat", "complexity": "high", "svg": `{"unknown":true}`} {
							require.NoError(t, w.WriteField(k, v))
						}
						if endpoint == openAIImagesEditsEndpoint {
							for _, name := range []string{"image", "markup"} {
								h := textproto.MIMEHeader{}
								h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="a.png"`, name))
								h.Set("Content-Type", "image/png")
								p, e := w.CreatePart(h)
								require.NoError(t, e)
								png, e := base64.StdEncoding.DecodeString(nativeTestPNG)
								require.NoError(t, e)
								_, e = p.Write(png)
								require.NoError(t, e)
							}
						}
						require.NoError(t, w.Close())
						body = b.Bytes()
						ct = w.FormDataContentType()
					}
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest("POST", endpoint, bytes.NewReader(body))
					c.Request.Header.Set("Content-Type", ct)
					store := newFakeOpenAIImageInputObjectStore()
					up := &httpUpstreamRecorder{resp: newOpenAIImagesJSONResponse(200, `{"data":[{"b64_json":"YQ=="}]}`)}
					svc := &OpenAIGatewayService{cfg: openAIImageInputObjectStoreTestConfig(), httpUpstream: up}
					svc.SetImageInputObjectStoreFactory(func(context.Context, *BackupS3Config) (BackupObjectStore, error) { return store, nil })
					parsed, err := svc.ParseOpenAIImagesRequest(c, body)
					require.NoError(t, err)
					if endpoint == openAIImagesEditsEndpoint {
						require.Contains(t, string(parsed.ModerationBody()), "data:image/png;base64,")
					}
					account := &Account{ID: 23, Platform: PlatformOpenAI, Type: credential, Credentials: map[string]any{"api_key": "fake-image-key", "access_token": "fake-image-token", "base_url": "https://image-upstream.example/v1"}, Extra: map[string]any{openAIImageInputTransportExtraKey: "object_url", openAIImageURLFieldsSupportedExtraKey: true}}
					result, err := svc.ForwardImages(context.Background(), c, account, body, parsed, "")
					require.NoError(t, err)
					require.Equal(t, credential, account.Type)
					require.EqualValues(t, 23, account.ID)
					require.Equal(t, "fake-image-token", account.Credentials["access_token"])
					require.Equal(t, "fake-image-key", account.Credentials["api_key"])
					if credential == AccountTypeSetupToken {
						_, tokenType, tokenErr := svc.GetAccessToken(context.Background(), account)
						require.Error(t, tokenErr)
						require.Empty(t, tokenType)
					}
					require.Equal(t, 1, result.ImageCount)
					require.Len(t, up.requests, 1)
					require.Equal(t, model, gjson.GetBytes(up.lastBody, "model").String())
					require.True(t, gjson.GetBytes(up.lastBody, "svg.unknown").Bool())
					if !multipartBody {
						require.True(t, gjson.GetBytes(up.lastBody, "unknown.retain").Bool())
					}
					if endpoint == openAIImagesEditsEndpoint {
						require.Len(t, store.uploaded, 2)
						require.Len(t, store.deleted, 2)
						require.Empty(t, store.objects)
						require.Contains(t, gjson.GetBytes(up.lastBody, "markup.image_url").String(), "https://objects.example/")
						if !multipartBody {
							require.True(t, gjson.GetBytes(up.lastBody, "markup.unknown").Bool())
						}
					}
				}
			}
		}
	}
	var b bytes.Buffer
	require.NoError(t, gif.Encode(&b, image.NewPaletted(image.Rect(0, 0, 7, 11), []color.Color{color.Black}), nil))
	require.Equal(t, "7x11", detectOpenAIImageResultSize(base64.StdEncoding.EncodeToString(b.Bytes())))
	require.Equal(t, "image/gif", openAIImageOutputMIMEType("gif"))
	require.Equal(t, "image/svg+xml", openAIImageOutputMIMEType("svg"))
}

func TestFeature20261108Image26SVGKnownTypesAndUnknownPreservation(t *testing.T) {
	for _, multipartBody := range []bool{false, true} {
		for _, tc := range []struct {
			svg     string
			invalid bool
		}{
			{`{"model":3}`, true}, {`{"reasoning":"high"}`, true}, {`{"reasoning":{"effort":3}}`, true},
			{`{"model":"svg-author","reasoning":{"effort":"high","future":{"keep":true}},"unknown":{"keep":true}}`, false},
		} {
			t.Run(fmt.Sprintf("multipart=%t/%s", multipartBody, tc.svg), func(t *testing.T) {
				ct := "application/json"
				body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"cat","svg":` + tc.svg + `}`)
				if multipartBody {
					var b bytes.Buffer
					w := multipart.NewWriter(&b)
					require.NoError(t, w.WriteField("model", "gpt-image-2.6-flare"))
					require.NoError(t, w.WriteField("prompt", "cat"))
					require.NoError(t, w.WriteField("svg", tc.svg))
					require.NoError(t, w.Close())
					body = b.Bytes()
					ct = w.FormDataContentType()
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", openAIImagesGenerationsEndpoint, bytes.NewReader(body))
				c.Request.Header.Set("Content-Type", ct)
				parsed, err := (&OpenAIGatewayService{cfg: &config.Config{}}).ParseOpenAIImagesRequest(c, body)
				if tc.invalid {
					require.ErrorContains(t, err, "svg")
					return
				}
				require.NoError(t, err)
				payload, _, err := buildOpenAIImagesOAuthPayload(parsed, parsed.Model)
				require.NoError(t, err)
				require.True(t, gjson.GetBytes(payload, "svg.unknown.keep").Bool())
				require.True(t, gjson.GetBytes(payload, "svg.reasoning.future.keep").Bool())
				require.Equal(t, "high", gjson.GetBytes(payload, "svg.reasoning.effort").String())
			})
		}
	}
}

func TestFeature20261108Image26CachedPricing(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		pricing := (&BillingService{}).getFallbackPricing(model)
		require.InDelta(t, 5e-6, pricing.InputPricePerToken, 1e-12)
		require.InDelta(t, 1.25e-6, pricing.CacheReadPricePerToken, 1e-12)
		require.InDelta(t, 8e-6, pricing.ImageInputPricePerToken, 1e-12)
		require.InDelta(t, 2e-6, pricing.ImageCacheReadPricePerToken, 1e-12)
		require.InDelta(t, 30e-6, pricing.ImageOutputPricePerToken, 1e-12)
		usage, ok := codexDirectImagesUsage([]byte(`{"usage":{"input_tokens":100,"output_tokens":10,"input_tokens_details":{"image_tokens":60,"cached_tokens_details":{"image_tokens":30,"text_tokens":20}},"output_tokens_details":{"image_tokens":10}}}`))
		require.True(t, ok)
		require.Equal(t, 50, usage.CacheReadInputTokens)
		require.Equal(t, 30, usage.ImageCacheReadTokens)
		require.Equal(t, 60, usage.ImageInputTokens)
		require.Equal(t, 10, usage.ImageOutputTokens)
	}
}

func TestFeature20261108Image26ConnectionMappedNoFallback(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, credential := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
			for _, status := range []int{404, 405} {
				up := &httpUpstreamRecorder{resp: &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"missing"}}`))}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: credential, Credentials: map[string]any{"access_token": "fake-feature-token", "model_mapping": map[string]any{"public-image": model}}}
				err := (&AccountTestService{httpUpstream: up}).testOpenAIImageOAuth(c, withOpenAIImagesForceResponses(context.Background()), account, "public-image", "cat")
				require.Error(t, err)
				require.Len(t, up.requests, 1)
				require.Contains(t, up.requests[0].URL.Path, "/images/generations")
				body, err := io.ReadAll(up.requests[0].Body)
				require.NoError(t, err)
				require.Equal(t, model, gjson.GetBytes(body, "model").String())
			}
		}
	}
}

func TestFeature20261108Image26StreamFailureBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, body         string
		limit              int64
		cancelled, written bool
		count              int
	}{
		{name: "malformed", body: `{"data":[`},
		{name: "oversized-line", body: strings.Repeat("x", 9000), limit: 64},
		{name: "oversized-lines", body: strings.Repeat(" \n", 100), limit: 64},
		{name: "cancelled", body: `{"data":[{"b64_json":"YQ=="}]}`, cancelled: true},
		{name: "preview-only", body: "data: {\"type\":\"image_generation.partial_image\",\"b64_json\":\"YQ==\"}\n\n", written: true},
		{name: "preview-malformed", body: "data: {\"type\":\"image_generation.partial_image\",\"b64_json\":\"YQ==\"}\n\ndata: invalid\n\n", written: true},
		{name: "completed-malformed", body: "data: {\"type\":\"image_generation.completed\",\"b64_json\":\"YQ==\"}\n\ndata: invalid\n\n", written: true, count: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancelled {
				cancel()
			}
			c.Request = httptest.NewRequest("POST", "/images/generations", nil).WithContext(ctx)
			cfg := &config.Config{}
			cfg.Gateway.UpstreamResponseReadMaxBytes = tc.limit
			resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}
			_, count, _, _, err := (&OpenAIGatewayService{cfg: cfg}).handleCodexDirectImagesStreamingResponse(resp, c, time.Now(), &OpenAIImagesRequest{Model: "gpt-image-2.6-flare", ResponseFormat: "b64_json"})
			require.Error(t, err)
			require.Equal(t, tc.count, count)
			var barrier *codexDirectImagesOutputWrittenError
			require.Equal(t, tc.written, errors.As(err, &barrier))
			var replay *UpstreamFailoverError
			require.False(t, errors.As(err, &replay))
			if tc.limit > 0 {
				require.ErrorIs(t, err, ErrUpstreamResponseBodyTooLarge)
			}
			if tc.cancelled {
				require.ErrorIs(t, err, context.Canceled)
			}
		})
	}
}

// Uses only the existing native driver interfaces for an executable baseline RED.
func TestFeature20261108Image26LegacyInterfaces(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		if !usesCodexDirectImages(model) {
			t.Errorf("%s not native", model)
		}
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	parsed := &OpenAIImagesRequest{Endpoint: openAIImagesGenerationsEndpoint, Model: "gpt-image-2.6-flare", Stream: true, ResponseFormat: "b64_json"}
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"created":1,"data":[{"b64_json":"YQ=="},{"b64_json":"Yg=="}],"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}`))}
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	usage, count, _, _, err := svc.handleCodexDirectImagesStreamingResponse(resp, c, time.Now(), parsed)
	if err != nil || count != 2 || usage.InputTokens != 7 || usage.OutputTokens != 3 {
		t.Errorf("JSON-on-stream count=%d usage=%+v err=%v", count, usage, err)
	}
}
