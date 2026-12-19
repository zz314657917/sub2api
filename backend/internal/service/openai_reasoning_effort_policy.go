package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	ReasoningEffortOverLimitDowngrade = "downgrade"
	ReasoningEffortOverLimitDeny      = "deny"
)

var reasoningEffortRanks = map[string]int{"minimal": 1, "low": 2, "medium": 3, "high": 4, "xhigh": 5, "max": 6}
var effortSeparators = strings.NewReplacer("-", "", "_", "", " ", "")

func NormalizeMaxReasoningEffort(raw string) string {
	value := effortSeparators.Replace(strings.ToLower(strings.TrimSpace(raw)))
	if value == "extrahigh" {
		return "xhigh"
	}
	if reasoningEffortRanks[value] == 0 {
		return ""
	}
	return value
}

func NormalizeMaxReasoningEffortOverLimit(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), ReasoningEffortOverLimitDeny) {
		return ReasoningEffortOverLimitDeny
	}
	return ReasoningEffortOverLimitDowngrade
}

type ReasoningEffortOverLimitError struct {
	Requested string
	Max       string
}

func (e *ReasoningEffortOverLimitError) Error() string {
	return fmt.Sprintf("reasoning effort %q exceeds this group's limit of %q", e.Requested, e.Max)
}

func IsReasoningEffortPolicyDenied(err error) bool {
	var denied *ReasoningEffortOverLimitError
	return errors.As(err, &denied)
}

func reasoningEffortGroup(ctx context.Context) *Group {
	if ctx == nil {
		return nil
	}
	group, _ := ctx.Value(ctxkey.Group).(*Group)
	if !IsGroupContextValid(group) || group.MaxReasoningEffort == "" {
		return nil
	}
	// Composite dispatch may copy the group and change its platform to MiniMax.
	switch group.Platform {
	case PlatformOpenAI, PlatformComposite, PlatformAnthropic, PlatformMiniMax:
		return group
	}
	return nil
}

func applyOpenAIGroupEffort(ctx context.Context, model string, body []byte) ([]byte, bool, error) {
	group := reasoningEffortGroup(ctx)
	if group == nil {
		return body, false, nil
	}
	return applyReasoningEffortPolicy(body, model, group.MaxReasoningEffort, group.MaxReasoningEffortOverLimit)
}

// Enforce before the Anthropic adapters discard Responses-only fields.
func applyAnthropicBridgeGroupEffort(ctx context.Context, c *gin.Context, account *Account, body []byte, defaultMappedModel string, native, messages bool) ([]byte, error) {
	group := reasoningEffortGroup(ctx)
	if group == nil {
		return body, nil
	}
	model := gjson.GetBytes(body, "model").String()
	if native {
		model = normalizeOpenAIModelForUpstream(account, resolveOpenAIForwardModel(account, model, defaultMappedModel))
	} else if account != nil && (account.Type == AccountTypeAPIKey || account.Type == AccountTypeServiceAccount) {
		model = account.GetMappedModel(model)
	}
	adjusted, _, err := applyReasoningEffortPolicy(body, model, group.MaxReasoningEffort, group.MaxReasoningEffortOverLimit)
	if IsReasoningEffortPolicyDenied(err) {
		if messages {
			MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalPolicyDenied)
			MarkResponseCommitted(c)
			writeAnthropicError(c, http.StatusForbidden, "permission_error", err.Error())
		} else {
			writeOpenAIReasoningEffortPolicyDeniedResponse(c, err)
		}
	}
	return adjusted, err
}

func applyReasoningEffortPolicy(body []byte, model, maxEffort, overLimit string) ([]byte, bool, error) {
	limit := NormalizeMaxReasoningEffort(maxEffort)
	if limit == "" || len(body) == 0 {
		return body, false, nil
	}
	deny := NormalizeMaxReasoningEffortOverLimit(overLimit) == ReasoningEffortOverLimitDeny
	if model == "" {
		model = gjson.GetBytes(body, "model").String()
	}
	astra := openai.GPT63ModelID(model) != ""
	persistent := func(value string) bool { return astra && strings.EqualFold(value, "disabled") }
	result, changed := body, false
	apply := func(path, raw string) error {
		value := strings.TrimSpace(raw)
		effort := NormalizeMaxReasoningEffort(value)
		if persistent(value) || reasoningEffortRanks[effort] > reasoningEffortRanks[limit] {
			if deny {
				return &ReasoningEffortOverLimitError{Requested: strings.ToLower(value), Max: limit}
			}
			effort = limit
		}
		if effort == "" || effort == value {
			return nil
		}
		var err error
		result, err = sjson.SetBytes(result, path, effort)
		changed = true
		return err
	}
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		if err := apply(path, gjson.GetBytes(result, path).Str); err != nil {
			return body, false, err
		}
	}
	const publicPersistent = "reasoning.experimental.persistent"
	if astra && gjson.GetBytes(result, publicPersistent).IsObject() {
		if deny {
			return body, false, &ReasoningEffortOverLimitError{Requested: "persistent", Max: limit}
		}
		path := publicPersistent
		if len(gjson.GetBytes(result, "reasoning.experimental").Map()) == 1 {
			path = "reasoning.experimental"
		}
		updated, err := sjson.DeleteBytes(result, path)
		if err != nil {
			return body, false, err
		}
		result, err = sjson.SetBytes(updated, "reasoning.effort", limit)
		if err != nil {
			return body, false, err
		}
		changed = true
	}
	// Rewriting superseded updates would invalidate the cached prompt prefix.
	if last, active := lastOpenAIReasoningUpdate(gjson.GetBytes(result, "input"), astra); last >= 0 {
		if err := apply(fmt.Sprintf("input.%d.reasoning.effort", last), active); err != nil {
			return body, false, err
		}
	}
	return result, changed, nil
}

// Codex appends updates across turns. Policy and usage must select the same
// last recognized update, even when its normalized usage value is empty.
func lastOpenAIReasoningUpdate(input any, astra bool) (last int, active string) {
	last = -1
	consider := func(idx int, raw string) {
		value := strings.TrimSpace(raw)
		if NormalizeMaxReasoningEffort(value) != "" || strings.EqualFold(value, "none") || (astra && strings.EqualFold(value, "disabled")) {
			last, active = idx, value
		}
	}
	switch items := input.(type) {
	case gjson.Result:
		if items.IsArray() {
			idx := 0
			items.ForEach(func(_, item gjson.Result) bool {
				if item.Get("type").Str == "configuration_update" {
					consider(idx, item.Get("reasoning.effort").Str)
				}
				idx++
				return true
			})
		}
	case []any:
		for idx, raw := range items {
			item, _ := raw.(map[string]any)
			if item["type"] == "configuration_update" {
				reasoning, _ := item["reasoning"].(map[string]any)
				effort, _ := reasoning["effort"].(string)
				consider(idx, effort)
			}
		}
	}
	return last, active
}

func writeOpenAIReasoningEffortPolicyDeniedResponse(c *gin.Context, err error) {
	if c == nil || !IsReasoningEffortPolicyDenied(err) {
		return
	}
	MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalPolicyDenied)
	MarkResponseCommitted(c)
	if StopOpenAICompactSSEKeepaliveCommitted(c) || (c.Writer != nil && c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream")) {
		writeOpenAICompactSSEFailureMessage(c, http.StatusForbidden, "permission_error", err.Error())
		return
	}
	if c.Writer != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": gin.H{"type": "permission_error", "message": err.Error()}})
	}
}
