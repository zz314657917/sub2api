package handler

import (
	"context"
	"errors"
	"net/http"
)

const statusClientClosedRequest = 499

func concurrencyErrorResponse(err error, slotType string) (int, string, string) {
	var concurrencyErr *ConcurrencyError
	if errors.As(err, &concurrencyErr) {
		if concurrencyErr.SlotType != "" {
			slotType = concurrencyErr.SlotType
		}
		message := "并发请求已达上限，请等待已有请求完成后再试"
		if slotType == "user" {
			message = "您的并发请求已达上限，请等待已有请求完成后再试"
		} else if slotType == "account" {
			message = "服务账号并发请求已达上限，请稍后重试"
		}
		return http.StatusTooManyRequests, "rate_limit_error", message
	}

	if errors.Is(err, context.Canceled) {
		return statusClientClosedRequest, "api_error", "请求已取消，如需继续请重新发送"
	}

	return http.StatusServiceUnavailable, "api_error", serviceUnavailableMessage
}
