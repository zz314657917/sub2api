package service

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	OpenAIUpstreamHTTP2StreamErrorCode = "upstream_http2_stream_error"
	OpenAIUpstreamStreamReadErrorCode  = "upstream_stream_read_error"
)

func openAIStreamUsageLimitReached(payload []byte) bool {
	for _, path := range []string{"response.error.code", "response.error.type", "error.code", "error.type", "code"} {
		if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(payload, path).String()), "usage_limit_reached") {
			return true
		}
	}
	return false
}

// Keep quota side effects on the existing HTTP 429 policy. The outer HTTP 200
// quota headers are not meaningful except for the independent Spark quota.
func (s *OpenAIGatewayService) applyOpenAIStreamUsageLimit(c *gin.Context, account *Account, model string, headers http.Header, payload []byte, message string) {
	if c == nil || c.Request == nil || c.Request.Context().Err() != nil || account == nil || !account.IsOpenAI() ||
		!openAIStreamUsageLimitReached(payload) || openAIStreamFailureStatus(payload, message) != http.StatusTooManyRequests ||
		(account.IsPoolMode() && !account.IsCustomErrorCodesEnabled()) || !account.ShouldHandleErrorCode(http.StatusTooManyRequests) {
		return
	}
	ctx := c.Request.Context()
	headers = openAIWSSemantic429Headers(account, model, headers)
	errObj := gjson.GetBytes(payload, "response.error")
	if !errObj.IsObject() {
		errObj = gjson.GetBytes(payload, "error")
	}
	// The existing reset parser accepts the HTTP shape. Keep the reset/plan
	// fields from the actual error object, not from response metadata.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal([]byte(errObj.Raw), &fields)
	if fields == nil {
		fields = make(map[string]json.RawMessage)
	}
	fields["type"] = json.RawMessage(`"usage_limit_reached"`)
	body, _ := json.Marshal(map[string]any{"error": fields})
	s.handleOpenAIAccountUpstreamError(ctx, account, http.StatusTooManyRequests, headers, body, model)
}

func openAIStreamReadFailure(c *gin.Context, err error) bool {
	return err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) &&
		!errors.Is(err, bufio.ErrTooLong) && !errors.Is(err, ErrUpstreamResponseBodyTooLarge) &&
		(c == nil || c.Request == nil || c.Request.Context().Err() == nil)
}

type openAICompatStreamReadError struct{ cause error }

type openAICompatTerminalError struct {
	payload []byte
	message string
}

func (e *openAICompatTerminalError) Error() string { return e.message }

func openAICompatTerminalShouldFailover(event string, payload []byte, message string) bool {
	if event == "error" {
		return openAIStreamErrorEventShouldFailover(payload, message)
	}
	return openAIStreamFailedEventShouldFailover(payload, message)
}

func openAICompatBufferedTerminalError(payload string) error {
	data := []byte(payload)
	typ := gjson.GetBytes(data, "type").String()
	if typ != "error" && typ != "response.failed" {
		return nil
	}
	message := extractOpenAISSEErrorMessage(data)
	// The typed Responses decoder drops quota error fields such as type and
	// resets_in_seconds. Keep those terminal frames intact for the 429 policy.
	if typ == "error" || openAIStreamUsageLimitReached(data) || openAIStreamClientError(data, message) || !gjson.GetBytes(data, "response").IsObject() {
		return &openAICompatTerminalError{payload: data, message: message}
	}
	return nil
}

func (s *OpenAIGatewayService) handleOpenAICompatBufferedFailure(c *gin.Context, account *Account, resp *http.Response, requestID, model string, anthropic bool, err error) error {
	var terminal *openAICompatTerminalError
	if !errors.As(err, &terminal) {
		return s.openAICompatBufferedReadFailover(c, account, resp.Header, requestID, model, err)
	}
	if openAIStreamClientError(terminal.payload, terminal.message) {
		return writeOpenAIStreamClientError(c, terminal.payload, terminal.message, anthropic)
	}
	if !openAIStreamClientOutputStarted(c, false) {
		if failover := s.nonStreamingTerminalFailureFailover(c, resp, account, false, gjson.GetBytes(terminal.payload, "type").String(), terminal.payload, terminal.message, model); failover != nil {
			return failover
		}
	}
	return s.writeOpenAINonStreamingProtocolError(resp, c, terminal.message)
}

func (e *openAICompatStreamReadError) Error() string { return e.cause.Error() }
func (e *openAICompatStreamReadError) Unwrap() error { return e.cause }

func (s *OpenAIGatewayService) newOpenAICompatTerminalFailover(c *gin.Context, account *Account, requestID, model string, payload []byte, message string, headers http.Header) *UpstreamFailoverError {
	s.applyOpenAIStreamUsageLimit(c, account, model, headers, payload, message)
	return s.newOpenAIStreamFailoverError(c, account, false, requestID, payload, message, headers)
}

func (s *OpenAIGatewayService) openAICompatBufferedReadFailover(c *gin.Context, account *Account, headers http.Header, requestID, model string, err error) error {
	var readErr *openAICompatStreamReadError
	if errors.As(err, &readErr) && openAIStreamReadFailure(c, readErr.cause) && !openAIStreamClientOutputStarted(c, false) {
		return s.newOpenAICompatStreamReadFailover(c, account, headers, requestID, model, readErr.cause)
	}
	return err
}

func (s *OpenAIGatewayService) newOpenAICompatStreamReadFailover(c *gin.Context, account *Account, headers http.Header, requestID, model string, cause error) *UpstreamFailoverError {
	code, message := OpenAIUpstreamStreamReadErrorCode, "上游响应流中断，请重试"
	lower := strings.ToLower(cause.Error())
	if strings.Contains(lower, "stream error: stream id ") || (strings.Contains(lower, "http2:") && strings.Contains(lower, "stream")) {
		code, message = OpenAIUpstreamHTTP2StreamErrorCode, "上游 HTTP/2 响应流中断，请重试"
	}
	body, _ := json.Marshal(gin.H{"error": gin.H{"type": "upstream_error", "code": code, "message": message}})
	failover := s.newOpenAIStreamFailoverError(c, account, false, requestID, body, message, headers)
	failover.ResponseBody = body
	s.applyOpenAICompatReadCooldown(c, account, model, body)
	return failover
}

// Only explicit operator rules apply; the default is scoped to the wire model.
func (s *OpenAIGatewayService) applyOpenAICompatReadCooldown(c *gin.Context, account *Account, model string, body []byte) {
	if c == nil || c.Request == nil || c.Request.Context().Err() != nil || s == nil || s.rateLimitService == nil ||
		s.rateLimitService.accountRepo == nil || account == nil || !account.IsOpenAI() || !account.IsTempUnschedulableEnabled() ||
		(account.IsPoolMode() && !account.IsCustomErrorCodesEnabled()) || !account.ShouldHandleErrorCode(http.StatusBadGateway) {
		return
	}
	rules, _ := account.Credentials["temp_unschedulable_rules"].([]any)
	lowerBody := strings.ToLower(string(body))
	for _, entry := range rules {
		rule, _ := entry.(map[string]any)
		minutes := parseTempUnschedInt(rule["duration_minutes"])
		if parseTempUnschedInt(rule["error_code"]) != http.StatusBadGateway || minutes <= 0 ||
			matchTempUnschedKeyword(lowerBody, parseTempUnschedStrings(rule["keywords"])) == "" {
			continue
		}
		ctx := c.Request.Context()
		if strings.EqualFold(parseTempUnschedString(rule["scope"]), "account") {
			s.rateLimitService.tryTempUnschedulable(ctx, account, http.StatusBadGateway, body)
		} else if model = normalizeModelRateLimitLookupKey(model); model != "" {
			until := time.Now().Add(time.Duration(minutes) * time.Minute)
			if err := s.rateLimitService.setModelRateLimitIfLater(ctx, account, model, until); err != nil {
				slog.Warn("openai_stream_model_cooldown_failed", "account_id", account.ID, "model", model, "error", err)
			}
		}
		return
	}
}

// OpenAIStreamReadFailoverDetails recognizes only the gateway's stable transport codes.
func OpenAIStreamReadFailoverDetails(f *UpstreamFailoverError) (code, message string, ok bool) {
	if f == nil || f.StatusCode != http.StatusBadGateway {
		return "", "", false
	}
	code = gjson.GetBytes(f.ResponseBody, "error.code").String()
	switch code {
	case OpenAIUpstreamHTTP2StreamErrorCode:
		return code, "上游 HTTP/2 响应流中断，请重试", true
	case OpenAIUpstreamStreamReadErrorCode:
		return code, "上游响应流中断，请重试", true
	default:
		return "", "", false
	}
}

func openAIStreamClientError(payload []byte, message string) bool {
	if !gjson.ValidBytes(payload) {
		return false
	}
	status := 0
	for _, key := range []string{"response.error.status_code", "error.status_code", "status_code", "response.error.status", "error.status", "status"} {
		if v := gjson.GetBytes(payload, key); v.Type == gjson.Number && v.Int() >= 400 && v.Int() < 600 {
			status = int(v.Int())
			break
		}
	}
	if status != 0 && status != http.StatusBadRequest || isOpenAITransientProcessingError(http.StatusBadRequest, message, payload) ||
		isOpenAIUpstreamAccessStateError(message, payload) || openAIStreamCredentialAuthFailure(payload) || isOpenAIModelCapacityError(message, payload) {
		return false
	}
	kind := openAIStreamErrorScalar(payload, "response.error.type", "error.type")
	code := openAIStreamErrorScalar(payload, "response.error.code", "error.code", "code")
	lower := strings.ToLower(message + " " + kind + " " + code)
	for _, marker := range []string{"quota", "rate_limit", "usage_limit", "billing_", "model_not_found", "model_not_available", "model_not_supported", "unsupported_model", "unknown model", "unknown provider", "model not found", "model is not supported", "authentication", "unauthorized", "invalid_api_key", "token_expired", "token expired", "token_revoked", "permission", "forbidden", "access denied", "temporary", "try again", "please retry", "overloaded", "unavailable"} {
		if strings.Contains(lower, marker) {
			return false
		}
	}
	if isOpenAIContextWindowError(message, payload) {
		return true
	}
	for _, field := range []string{strings.ToLower(kind), strings.ToLower(code)} {
		switch field {
		case "server_error", "internal_server_error", "internal_error", "upstream_error", "api_error":
			return false
		}
	}
	for _, field := range []string{strings.ToLower(kind), strings.ToLower(code)} {
		switch field {
		case "invalid_request", "invalid_request_error", "bad_request_error", "invalid_argument", "invalid_value", "invalid_type", "invalid_prompt", "invalid_json_schema", "invalid_encrypted_content", "invalid_image", "invalid_image_format", "invalid_image_url", "invalid_base64_image", "invalid_file", "missing_required_parameter", "unknown_parameter", "unsupported_value", "unsupported_parameter", "context_length_exceeded", "context_too_large", "string_above_max_length", "integer_below_min_value", "array_above_max_length", "previous_response_not_found", "thinking_signature_invalid", "content_policy_violation":
			return true
		}
	}
	return status == http.StatusBadRequest && kind == "" && code == ""
}

func openAIStreamErrorScalar(payload []byte, paths ...string) string {
	for _, path := range paths {
		if value := gjson.GetBytes(payload, path); value.Type == gjson.String {
			if text := sanitizeUpstreamErrorMessage(strings.TrimSpace(value.Str)); text != "" && len(text) <= 256 {
				return text
			}
		}
	}
	return ""
}

func markOpenAIStreamClientError(c *gin.Context, payload []byte, message string) {
	MarkOpsRequestScopedError(c, "invalid_request_error")
	setOpsUpstreamError(c, http.StatusBadRequest, message, "")
	if c != nil && c.Writer != nil && c.Writer.Written() {
		MarkOpsStreamError(c, "invalid_request_error", message, http.StatusBadRequest)
	}
}

func writeOpenAIStreamClientError(c *gin.Context, payload []byte, message string, anthropic bool) error {
	message = sanitizeUpstreamErrorMessage(strings.TrimSpace(message))
	if message == "" {
		message = "上游拒绝了请求参数，请检查输入后重试"
	}
	markOpenAIStreamClientError(c, payload, message)
	MarkResponseCommitted(c)
	fields := gin.H{"type": "invalid_request_error", "message": message}
	if code := openAIStreamErrorScalar(payload, "response.error.code", "error.code", "code"); code != "" {
		fields["code"] = code
	}
	if param := openAIStreamErrorScalar(payload, "response.error.param", "error.param", "param"); param != "" && !anthropic {
		fields["param"] = param
	}
	body := gin.H{"error": fields}
	if anthropic {
		body["type"] = "error"
	}
	if c.Writer.Written() && strings.Contains(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
		prefix := "data: "
		if anthropic {
			prefix = "event: error\ndata: "
		}
		raw, _ := json.Marshal(body)
		if _, err := c.Writer.WriteString(prefix + string(raw) + "\n\n"); err == nil {
			c.Writer.Flush()
		}
	} else {
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.JSON(http.StatusBadRequest, body)
	}
	return fmt.Errorf("upstream rejected request: %s", message)
}

func (s *OpenAIGatewayService) writeOpenAIResponsesClientStreamError(c *gin.Context, payload []byte, message string) error {
	if openAICompactClientWantsStream(c) && StopOpenAICompactSSEKeepaliveCommitted(c) {
		message = sanitizeUpstreamErrorMessage(strings.TrimSpace(message))
		code := openAIStreamErrorScalar(payload, "response.error.code", "error.code", "code")
		if code == "" {
			code = "invalid_request_error"
		}
		markOpenAIStreamClientError(c, payload, message)
		MarkResponseCommitted(c)
		writeOpenAICompactSSEFailureCode(c, http.StatusBadRequest, "invalid_request_error", code, message)
		return fmt.Errorf("upstream rejected request: %s", message)
	}
	return writeOpenAIStreamClientError(c, payload, message, false)
}

func (s *OpenAIGatewayService) recordOpenAIStreamReadAfterOutput(c *gin.Context, account *Account, passthrough bool, requestID string, cause error) {
	if openAIStreamReadFailure(c, cause) {
		s.recordOpenAIStreamUpstreamError(c, account, passthrough, requestID, "stream_failed_after_output", nil,
			fmt.Sprintf("OpenAI stream disconnected before completion: %v", cause))
	}
}
