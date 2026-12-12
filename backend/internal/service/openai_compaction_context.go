package service

import "context"

type openAIForwardModelContextKey struct{}

type openAIForwardModel struct {
	model                  string
	useCompactModelMapping bool
}

// WithOpenAIForwardModel records the post-channel-mapping model and whether
// the legacy compact-only model mapping applies to this forwarded request.
func WithOpenAIForwardModel(ctx context.Context, forwardModel string, useCompactModelMapping bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, openAIForwardModelContextKey{}, openAIForwardModel{
		model:                  forwardModel,
		useCompactModelMapping: useCompactModelMapping,
	})
}

// Scheduler callers without an HTTP channel mapping still need the compact
// target for cooldown checks, even during the initial capability-neutral pass.
func withOpenAISchedulingModel(ctx context.Context, model string, compact bool) context.Context {
	if compact {
		if _, ok := openAIForwardModelFromContext(ctx); !ok {
			return WithOpenAIForwardModel(ctx, model, true)
		}
	}
	return ctx
}

func openAIForwardModelFromContext(ctx context.Context) (openAIForwardModel, bool) {
	if ctx == nil {
		return openAIForwardModel{}, false
	}
	forwardModel, ok := ctx.Value(openAIForwardModelContextKey{}).(openAIForwardModel)
	return forwardModel, ok
}
