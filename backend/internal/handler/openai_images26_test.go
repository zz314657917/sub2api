package handler

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestFeature20261108Image26HandlerNativeParametersAndNoReplay(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, endpoint := range []string{"generations", "edits"} {
			for _, asMultipart := range []bool{false, true} {
				for _, status := range []int{200, 404, 405} {
					t.Run(model+"/"+endpoint+fmt.Sprintf("/multipart=%t/status=%d", asMultipart, status), func(t *testing.T) {
						h, _, up := featureSizeHandler(t)
						captured := []byte(nil)
						up.respond = func(r *http.Request, _ int64, _ int) *http.Response {
							var err error
							captured, err = io.ReadAll(r.Body)
							require.NoError(t, err)
							response := `{"created":1,"data":[{"b64_json":"YQ=="}]}`
							if status != 200 {
								response = `{"error":{"message":"native missing"}}`
							}
							return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(response))}
						}
						ct := "application/json"
						body := []byte(`{"model":"` + model + `","prompt":"cat","size":"1024x1024","complexity":"high","frame_count":2,"frame_duration_ms":120,"svg":{"reasoning":{"effort":"high","future":true},"unknown":true},"unknown_native":true,"images":[{"image_url":"https://example.test/a.png"}]}`)
						if asMultipart {
							var b bytes.Buffer
							w := multipart.NewWriter(&b)
							for k, v := range map[string]string{"model": model, "prompt": "cat", "size": "1024x1024", "complexity": "high", "frame_count": "2", "frame_duration_ms": "120", "svg": `{"reasoning":{"effort":"high","future":true},"unknown":true}`} {
								require.NoError(t, w.WriteField(k, v))
							}
							if endpoint == "edits" {
								part, err := w.CreateFormFile("image", "a.png")
								require.NoError(t, err)
								_, err = part.Write([]byte("image"))
								require.NoError(t, err)
							}
							require.NoError(t, w.Close())
							body = b.Bytes()
							ct = w.FormDataContentType()
						}
						c, w := featureSizeHandlerContext("/v1/images/"+endpoint, ct, body)
						h.Images(c)
						require.Len(t, up.ids, 1)
						require.EqualValues(t, 1, up.ids[0])
						if status == 200 {
							require.Equal(t, http.StatusOK, w.Code, w.Body.String())
						} else {
							require.GreaterOrEqual(t, w.Code, 400, w.Body.String())
						}
						// JSON assertions cover actual forwarded payloads, not only helpers.
						// Multipart may be forwarded verbatim. JSON fields must preserve unknowns.
						if !asMultipart {
							require.Equal(t, "high", gjson.GetBytes(captured, "complexity").String())
							require.True(t, gjson.GetBytes(captured, "svg.reasoning.future").Bool())
							require.True(t, gjson.GetBytes(captured, "unknown_native").Bool())
						} else {
							require.NotEmpty(t, captured)
						}
					})
				}
			}
		}
	}
}
