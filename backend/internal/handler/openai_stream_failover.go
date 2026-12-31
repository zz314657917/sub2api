package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func gatewayStreamCommitted(c *gin.Context) bool {
	return c != nil && c.Writer != nil && c.Writer.Written() && strings.Contains(c.Writer.Header().Get("Content-Type"), "text/event-stream")
}

func gatewayCanReplay(c *gin.Context, before int) bool {
	return c != nil && (c.Request == nil || c.Request.Context().Err() == nil) &&
		before < 0 && service.OpenAIStreamWrittenSize(c) < 0 && !service.IsResponseCommitted(c)
}

func gatewayTerminalWritten(c *gin.Context) bool {
	if service.IsResponseCommitted(c) {
		return true
	}
	w, ok := c.Writer.(*opsCaptureWriter)
	return ok && w.completeTerminalFailure()
}

func writeGatewayStreamFailure(c *gin.Context, status int, errType, code, message string, messages, namedChat bool) {
	if c == nil || c.Writer == nil || (c.Request != nil && c.Request.Context().Err() != nil) || gatewayTerminalWritten(c) {
		return
	}
	service.MarkOpsStreamError(c, errType, message, status)
	var frame string
	if inboundIsResponses(c) {
		if code == "" {
			code = mapResponsesErrorCode(errType)
		}
		payload, _ := json.Marshal(responsesFailedEvent{Type: "response.failed", Response: responsesFailedBody{
			ID: synthesizeResponseID(c), Object: "response", Model: requestModel(c), Status: "failed", Output: []any{}, Error: responsesFailedError{Code: code, Message: message},
		}})
		frame = "event: response.failed\ndata: " + string(payload) + "\n\n"
	} else {
		errorObject := gin.H{"type": errType, "message": message}
		if code != "" {
			errorObject["code"] = code
		}
		body := gin.H{"error": errorObject}
		if messages || !namedChat {
			body["type"] = "error"
		}
		payload, _ := json.Marshal(body)
		prefix := "data: "
		if messages || namedChat {
			prefix = "event: error\ndata: "
		}
		frame = prefix + string(payload) + "\n\n"
	}
	if n, err := c.Writer.WriteString(frame); n == len(frame) {
		service.MarkResponseCommitted(c)
		if err == nil {
			c.Writer.Flush()
		}
	}
}

func writeGatewayReadFailover(c *gin.Context, f *service.UpstreamFailoverError, stream, messages, namedChat bool) bool {
	code, message, ok := service.OpenAIStreamReadFailoverDetails(f)
	if !ok {
		return false
	}
	service.SetOpsUpstreamError(c, http.StatusBadGateway, message, "")
	if stream || gatewayStreamCommitted(c) {
		writeGatewayStreamFailure(c, http.StatusBadGateway, "upstream_error", code, message, messages, namedChat)
		return true
	}
	body := gin.H{"error": gin.H{"type": "upstream_error", "code": code, "message": message}}
	if messages {
		body["type"] = "error"
	}
	c.JSON(http.StatusBadGateway, body)
	return true
}

func allowOpenAIHTTPAccountFailure(c *gin.Context) bool {
	return c != nil && !c.GetBool(service.OpsRequestScopedErrorKey) && (c.Request == nil || c.Request.Context().Err() == nil)
}
