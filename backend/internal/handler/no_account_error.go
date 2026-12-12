package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type noAccountErrorClassification struct {
	Status        int
	ErrType       string
	Message       string
	ModelNotFound bool
}

func classifyNoAccountError(
	ctx context.Context,
	diag service.ModelAvailabilityDiagnoser,
	apiKey *service.APIKey,
	routingModel string,
	displayModel string,
	platform string,
) noAccountErrorClassification {
	fallback := noAccountErrorClassification{
		Status:  http.StatusServiceUnavailable,
		ErrType: "api_error",
		Message: noAccountMessage,
	}

	routingModel = strings.TrimSpace(routingModel)
	displayModel = strings.TrimSpace(displayModel)
	if displayModel == "" {
		displayModel = routingModel
	}
	if diag != nil && apiKey != nil && apiKey.GroupID != nil && routingModel != "" {
		result := diag.DiagnoseModelAvailabilityForPlatform(ctx, apiKey.GroupID, routingModel, platform)
		if result.HasAccountsInPool && !result.HasModelSupport {
			return noAccountErrorClassification{
				Status:        http.StatusNotFound,
				ErrType:       "model_not_found",
				Message:       fmt.Sprintf("当前分组不支持模型 %q，请检查模型名称或切换分组", displayModel),
				ModelNotFound: true,
			}
		}
	}
	if apiKey != nil && apiKey.IsCafeRoomManaged() {
		return noAccountErrorClassification{
			Status:  http.StatusForbidden,
			ErrType: "CAFE_ACCOUNT_UNAVAILABLE",
			Message: middleware2.CafeUnavailableMessage,
		}
	}
	return fallback
}

func classifyNoAccountErrorFromGin(
	c *gin.Context,
	diag service.ModelAvailabilityDiagnoser,
	apiKey *service.APIKey,
	routingModel string,
	displayModel string,
	platform string,
) noAccountErrorClassification {
	var ctx context.Context = context.Background()
	if c != nil && c.Request != nil {
		ctx = c.Request.Context()
	}
	return classifyNoAccountError(ctx, diag, apiKey, routingModel, displayModel, platform)
}

func openAICompatibleSelectionErrorForLog(err error, platform string) error {
	if err == nil || platform != service.PlatformGrok {
		return err
	}
	message := strings.ReplaceAll(err.Error(), "OpenAI accounts", "Grok accounts")
	if message == err.Error() {
		return err
	}
	return fmt.Errorf("%s", message)
}
