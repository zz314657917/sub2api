package handler

import (
	"net/http"
	"strings"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const grokBoundContextKey = "image.grok.bound-ingress"

type grokBoundIngress struct {
	request  *service.OpenAIImagesRequest
	tasks    *service.ImageTaskService
	accepted func(*service.ImageTask)
}

func isGrokSingleAsyncBody(body []byte) bool {
	model := gjson.GetBytes(body, "model")
	n := gjson.GetBytes(body, "n")
	return model.String() == service.GrokActionModel && (!n.Exists() || n.Type == gjson.Number && n.Float() == 1)
}
func (h *AsyncImageHandler) GrokChild(c *gin.Context) {
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		if maxErr, ok := extractMaxBytesError(err); ok {
			imageTaskJSONError(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
			return
		}
		imageTaskJSONError(c, 400, "invalid_request_error", "could not read request")
		return
	}
	op := "segment"
	if strings.HasSuffix(c.Request.URL.Path, "/region_edit") {
		op = "region_edit"
	}
	h.submitGrok(c, body, op, c.Param("task_id"))
}

// Deliver acceptance only after all normal image gates and the durable provider
// bind. The detached worker keeps its user/account slots through polling and billing.
func (h *AsyncImageHandler) submitGrok(c *gin.Context, body []byte, op, parent string) {
	if h == nil || h.tasks == nil || !h.tasks.Enabled() || h.openAI == nil || h.engine == nil {
		imageTaskError(c, service.ErrImageTaskUnavailable)
		return
	}
	if op != "generate" && !service.IsGrokTaskID(parent) {
		imageTaskError(c, service.ErrImageTaskNotFound)
		return
	}
	r, err := service.ParseGrokBoundRequest(op, parent, body)
	if err != nil {
		imageTaskJSONError(c, 400, "invalid_request_error", err.Error())
		return
	}
	work, rec, cancel := newAsyncImageContext(c, h.engine, body, h.tasks.ExecutionTimeout())
	accepted := make(chan *service.ImageTask, 1)
	done := make(chan struct{})
	work.Set(grokBoundContextKey, &grokBoundIngress{r, h.tasks, func(t *service.ImageTask) { accepted <- t }})
	go func() { defer close(done); defer cancel(); h.openAI.Images(work) }()
	var task *service.ImageTask
	select {
	case task = <-accepted:
	case <-done:
		select {
		case task = <-accepted:
		default:
			if rec.Code < 400 {
				imageTaskError(c, service.ErrImageTaskUnavailable)
				return
			}
			c.Header("Cache-Control", "no-store")
			c.Data(rec.Code, "application/json", rec.Body.Bytes())
			return
		}
	case <-c.Request.Context().Done():
		return
	}
	poll := "/v1/images/tasks/" + task.ID
	c.Header("Location", poll)
	c.Header("Cache-Control", "no-store")
	c.Header("Retry-After", "3")
	c.JSON(202, gin.H{"id": task.ID, "task_id": task.ID, "object": task.Object, "status": task.Status, "created_at": task.CreatedAt, "expires_at": task.ExpiresAt, "poll_url": poll})
}
func (h *AsyncImageHandler) getBoundGrok(c *gin.Context, k *service.APIKey) {
	if h.openAI == nil {
		imageTaskError(c, service.ErrImageTaskUnavailable)
		return
	}
	k, ok := h.openAI.resolveAPIKeyForModelRequest(c, k, service.GrokActionModel, true)
	if !ok || !h.openAI.ensureImageGenerationAllowed(c, k) {
		return
	}
	t, err := h.tasks.GetGrokBound(c.Request.Context(), k, c.Param("task_id"), h.openAI.gatewayService)
	if err != nil {
		imageTaskError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	if t.Status == "processing" {
		c.Header("Retry-After", "3")
	}
	c.JSON(http.StatusOK, t)
}
