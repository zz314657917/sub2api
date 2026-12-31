package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/stretchr/testify/require"
)

type responsesProbeVerdictAccountRepo struct {
	stubOpenAIAccountRepo
	updateExtraCalls []map[string]any
}

func (r *responsesProbeVerdictAccountRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	copied := make(map[string]any, len(updates))
	for key, value := range updates {
		copied[key] = value
	}
	r.updateExtraCalls = append(r.updateExtraCalls, copied)
	return nil
}

func TestProbeOpenAIAPIKeyResponsesSupport_InconclusiveResponseKeepsUnknown(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"failed":                    `{"status":"failed","output":[{"type":"function_call"}]}`,
		"max_output_tokens":         `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"function_call"}]}`,
		"max_output_tokens_no_call": `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := &responsesProbeVerdictAccountRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{{
				ID:       213,
				Platform: PlatformOpenAI,
				Type:     AccountTypeAPIKey,
				Credentials: map[string]any{
					"api_key": "sk-test",
				},
			}}}}
			svc := &AccountTestService{
				accountRepo: repo,
				cfg:         &config.Config{},
				httpUpstream: &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
				}},
			}

			svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), 213)

			require.Empty(t, repo.updateExtraCalls)
		})
	}
}

func TestResponsesProbeModelUnavailableIsInconclusive(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   string
	}{
		{404, `{"error":{"type":"model_not_found","message":"Model codex-auto-review is not supported by any configured account in this group"}}`},
		{404, `{"error":{"code":"model_not_available"}}`},
		{404, `{"error":{"message":"The model missing does not exist"}}`},
		{400, `{"response":{"error":{"code":"unsupported_model"}}}`},
		{400, `{"response":{"error":{"type":"invalid_model"}}}`},
	} {
		require.False(t, responsesProbeVerdictIsConclusive(tt.status, []byte(tt.body)), tt.body)
		require.True(t, decideResponsesProbeSupport(tt.status, []byte(tt.body)), tt.body)
		account := Account{ID: 96, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test"}}
		repo := &responsesProbeVerdictAccountRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{account}}}
		upstream := &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body)),
		}}
		svc := &AccountTestService{accountRepo: repo, cfg: &config.Config{}, httpUpstream: upstream}
		svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), account.ID)
		require.Len(t, upstream.requests, 1)
		require.Empty(t, repo.updateExtraCalls, tt.body)
	}
}

func TestSelectResponsesProbeModelPrefersGeneralTextModel(t *testing.T) {
	account := &Account{Credentials: map[string]any{"model_mapping": map[string]any{
		"codex-auto-review": "codex-auto-review", "gpt-image-2": "gpt-image-2", "gpt-5.5": "gpt-5.5",
	}}}
	require.Equal(t, "gpt-5.5", selectResponsesProbeModel(account))
}

func TestProbeOpenAIAPIKeyResponsesSupport_ConclusiveResponsesStillPersist(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status    int
		body      string
		supported bool
	}{
		"completed_with_function_call": {
			status:    http.StatusOK,
			body:      `{"status":"completed","output":[{"type":"function_call"}]}`,
			supported: true,
		},
		"completed_without_function_call": {
			status:    http.StatusOK,
			body:      `{"status":"completed","output":[]}`,
			supported: false,
		},
		"other_incomplete": {
			status:    http.StatusOK,
			body:      `{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"output":[]}`,
			supported: false,
		},
		"missing_status": {
			status:    http.StatusOK,
			body:      `{"output":[]}`,
			supported: false,
		},
		"malformed_status": {
			status:    http.StatusOK,
			body:      `{`,
			supported: false,
		},
		"not_found": {
			status:    http.StatusNotFound,
			body:      `{}`,
			supported: false,
		},
		"method_not_allowed": {
			status:    http.StatusMethodNotAllowed,
			body:      `{}`,
			supported: false,
		},
		"other_non_2xx": {
			status:    http.StatusBadRequest,
			body:      `{}`,
			supported: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := &responsesProbeVerdictAccountRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{{
				ID:       213,
				Platform: PlatformOpenAI,
				Type:     AccountTypeAPIKey,
				Credentials: map[string]any{
					"api_key": "sk-test",
				},
			}}}}
			svc := &AccountTestService{
				accountRepo: repo,
				cfg:         &config.Config{},
				httpUpstream: &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: tt.status,
					Body:       io.NopCloser(strings.NewReader(tt.body)),
				}},
			}

			svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), 213)

			require.Len(t, repo.updateExtraCalls, 1)
			require.Equal(t, tt.supported, repo.updateExtraCalls[0][openai_compat.ExtraKeyResponsesSupported])
		})
	}
}

func TestSevenProbeForceModesSkip(t *testing.T) {
	for _, mode := range []string{"force_responses", "force_chat_completions", "force_responses", "auto", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			repo := &responsesProbeVerdictAccountRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{{ID: 213, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test"}, Extra: map[string]any{openai_compat.ExtraKeyResponsesMode: mode, openai_compat.ExtraKeyResponsesSupported: false}}}}}
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call"}]}`))}}
			svc := &AccountTestService{accountRepo: repo, cfg: &config.Config{}, httpUpstream: upstream}
			svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), 213)
			if strings.Contains(strings.ToLower(mode), "force_") {
				require.Empty(t, upstream.requests)
				require.Empty(t, repo.updateExtraCalls)
			} else {
				require.Len(t, upstream.requests, 1)
				require.Len(t, repo.updateExtraCalls, 1)
			}
		})
	}
}

func TestResponsesProbeVerdictIsConclusive(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status     int
		body       string
		conclusive bool
	}{
		"failed": {
			status:     http.StatusOK,
			body:       `{"status":"failed"}`,
			conclusive: false,
		},
		"max_output_tokens": {
			status:     http.StatusCreated,
			body:       `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}`,
			conclusive: false,
		},
		"other_incomplete": {
			status:     http.StatusOK,
			body:       `{"status":"incomplete","incomplete_details":{"reason":"content_filter"}}`,
			conclusive: true,
		},
		"missing_status": {
			status:     http.StatusOK,
			body:       `{}`,
			conclusive: true,
		},
		"malformed_body": {
			status:     http.StatusOK,
			body:       `{`,
			conclusive: true,
		},
		"non_2xx": {
			status:     http.StatusInternalServerError,
			body:       `{"status":"failed"}`,
			conclusive: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.conclusive, responsesProbeVerdictIsConclusive(tt.status, []byte(tt.body)))
		})
	}
}
