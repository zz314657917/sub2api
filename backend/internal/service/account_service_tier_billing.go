package service

import (
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const OpenAIIgnoreDefaultServiceTierDowngradeExtraKey = "openai_ignore_default_service_tier_downgrade"

func (a *Account) IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled() bool {
	return a != nil && a.IsOpenAIApiKey() && a.Extra[OpenAIIgnoreDefaultServiceTierDowngradeExtraKey] == true &&
		isCustomOpenAITierEndpoint(a.GetOpenAIBaseURL())
}

func (a *Account) IgnoresOpenAIDefaultServiceTierDowngrade() bool {
	return a != nil && a.IsOpenAI() && (a.IsOAuth() || a.IsOpenAIIgnoreDefaultServiceTierDowngradeEnabled())
}

func isCustomOpenAITierEndpoint(baseURL string) bool {
	endpoint, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (endpoint.Scheme != "https" && endpoint.Scheme != "http") {
		return false
	}
	host := strings.TrimSuffix(endpoint.Hostname(), ".")
	return host != "" && !strings.EqualFold(host, "api.openai.com")
}

func validateOpenAITierEndpoint(credentials map[string]any) error {
	baseURL, _ := credentials["base_url"].(string)
	if !isCustomOpenAITierEndpoint(baseURL) {
		return infraerrors.BadRequest("OPENAI_TIER_CUSTOM_ENDPOINT_REQUIRED", "ignoring default service_tier downgrade requires a custom HTTP(S) base URL")
	}
	return nil
}

func ValidateOpenAIIgnoreDefaultServiceTierDowngradeExtra(platform string, extra map[string]any) error {
	if raw, exists := extra[OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]; platform == PlatformOpenAI && exists {
		if _, ok := raw.(bool); !ok {
			return infraerrors.BadRequest("OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_INVALID", OpenAIIgnoreDefaultServiceTierDowngradeExtraKey+" must be a boolean")
		}
	}
	return nil
}

// Incremental writes cannot strip the field as full account replacements can.
func ValidateOpenAIIgnoreDefaultServiceTierDowngradeAccountExtra(platform, accountType string, extra map[string]any) error {
	if err := ValidateOpenAIIgnoreDefaultServiceTierDowngradeExtra(platform, extra); err != nil {
		return err
	}
	if _, exists := extra[OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]; exists && platform == PlatformOpenAI && accountType != AccountTypeAPIKey {
		return infraerrors.BadRequest("OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_ACCOUNT_INVALID", OpenAIIgnoreDefaultServiceTierDowngradeExtraKey+" is only supported for OpenAI API-key accounts")
	}
	return nil
}

func normalizeOpenAIIgnoreDefaultServiceTierDowngradeExtra(platform, accountType string, extra map[string]any) (map[string]any, error) {
	raw, exists := extra[OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]
	if !exists || platform != PlatformOpenAI {
		return extra, nil
	}
	if err := ValidateOpenAIIgnoreDefaultServiceTierDowngradeExtra(platform, extra); err != nil {
		return nil, err
	}
	normalized := maps.Clone(extra)
	if accountType != AccountTypeAPIKey || raw != true {
		delete(normalized, OpenAIIgnoreDefaultServiceTierDowngradeExtraKey)
	}
	return normalized, nil
}

func validateBulkOpenAITierTargets(input *BulkUpdateAccountsInput, accounts map[int64]*Account) error {
	for _, id := range input.AccountIDs {
		account := accounts[id]
		if account == nil {
			return ErrAccountNotFound
		}
		invalid := func(message string) error {
			return infraerrors.BadRequest("OPENAI_BULK_TARGET_INVALID", fmt.Sprintf("account %d: %s", id, message)).
				WithMetadata(map[string]string{"account_id": strconv.FormatInt(id, 10)})
		}
		if !account.IsOpenAIApiKey() {
			return invalid("ignoring default service_tier downgrade requires an OpenAI API-key account")
		}
		if input.Extra[OpenAIIgnoreDefaultServiceTierDowngradeExtraKey] == true {
			credentials := account.Credentials
			if _, changed := input.Credentials["base_url"]; changed {
				credentials = input.Credentials
			}
			if err := validateOpenAITierEndpoint(credentials); err != nil {
				return invalid(err.Error())
			}
		}
	}
	return nil
}
