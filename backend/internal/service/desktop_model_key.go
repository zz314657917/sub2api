package service

import (
	"context"
	"errors"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrDesktopModelKeyUnavailable = infraerrors.Conflict("DESKTOP_MODEL_KEY_UNAVAILABLE", "Desktop model key is no longer available; manage it on the website")
	ErrDesktopModelKeyTemplate    = infraerrors.ServiceUnavailable("DESKTOP_MODEL_KEY_TEMPLATE_UNAVAILABLE", "Administrator model routing is not configured")
)

// The repository invokes build only if no permanent user/client binding exists.
// It serializes claims and commits both initial keys and the binding atomically.
type DesktopModelKeyRepository interface {
	EnsureDesktopModelKey(context.Context, int64, string, func(context.Context) (*APIKey, *APIKey, error)) (*APIKey, error)
}

func (s *APIKeyService) EnsureDesktopModelKey(ctx context.Context, userID int64) (*APIKey, error) {
	if s == nil || s.apiKeyRepo == nil || userID <= 0 {
		return nil, ErrServiceUnavailable
	}
	repo, ok := s.apiKeyRepo.(DesktopModelKeyRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	key, err := repo.EnsureDesktopModelKey(ctx, userID, DesktopClient, func(ctx context.Context) (*APIKey, *APIKey, error) {
		fallback, routes := s.buildInitialDefaultAPIKeyRouting(ctx)
		// The shared initializer accepts inactive route groups for historical reasons;
		// desktop provisioning must have at least one actually usable admin route.
		valid := false
		if fallback != nil && s.groupRepo != nil {
			group, err := s.groupRepo.GetByID(ctx, *fallback)
			if err != nil || validateOrdinaryAPIKeyGroup(group) != nil || !group.IsActive() {
				return nil, nil, ErrDesktopModelKeyTemplate
			}
			valid = true
		}
		for _, route := range routes {
			if route.ImageOnly && route.TextOnly {
				return nil, nil, ErrDesktopModelKeyTemplate
			}
			if s.groupRepo != nil {
				group, err := s.groupRepo.GetByID(ctx, route.GroupID)
				if err != nil || validateOrdinaryAPIKeyGroup(group) != nil {
					return nil, nil, ErrDesktopModelKeyTemplate
				}
				if route.Enabled && group.IsActive() {
					valid = true
				}
			}
		}
		if !valid {
			return nil, nil, ErrDesktopModelKeyTemplate
		}
		if s.cfg == nil {
			return nil, nil, ErrServiceUnavailable
		}
		newKey := func(name string) (*APIKey, error) {
			secret, err := s.GenerateKey()
			if err != nil {
				return nil, ErrServiceUnavailable
			}
			return &APIKey{UserID: userID, Key: secret, Name: name, GroupID: fallback,
				MultiGroupRoutes: routes, AccountPoolStrategy: AccountPoolStrategySharedOnly,
				OpenAIFastPolicy: APIKeyOpenAIFastPolicyPassthrough, Status: StatusAPIKeyActive}, nil
		}
		ordinary, err := newKey(DefaultAPIKeyName)
		if err != nil {
			return nil, nil, err
		}
		desktop, err := newKey("落叶 AI 桌面模型专用 Key")
		return ordinary, desktop, err
	})
	if err != nil {
		// Do not wrap persistence errors: drivers can include inserted secrets.
		for _, safe := range []error{ErrDesktopModelKeyUnavailable, ErrDesktopModelKeyTemplate, ErrUserNotFound, ErrUserNotActive} {
			if errors.Is(err, safe) {
				return nil, safe
			}
		}
		return nil, ErrServiceUnavailable
	}
	if key == nil || key.UserID != userID || key.Key == "" || !key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() {
		return nil, ErrDesktopModelKeyUnavailable
	}
	return key, nil
}
