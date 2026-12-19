package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWSPassthroughUsageMetaEffortInitMappedModelCandidate(t *testing.T) {
	body := []byte(`{"type":"response.create","model":"sol","reasoning":{"effort":"max"}}`)
	meta := newOpenAIWSPassthroughUsageMeta("sol", body)

	meta.initFromFirstFrame(body, "gpt-5.6-sol")

	got := meta.reasoningEffort.Load()
	require.NotNil(t, got)
	require.Equal(t, "max", *got)
}

func TestWSPassthroughUsageMetaEffortConfigurationUpdates(t *testing.T) {
	first := []byte(`{"type":"response.create","model":"public","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"max"}}]}`)
	meta := newOpenAIWSPassthroughUsageMeta("public", first)
	meta.initFromFirstFrame(first, "gpt-6.3-astra")
	require.NotNil(t, meta.reasoningEffort.Load())
	require.Equal(t, "max", *meta.reasoningEffort.Load())

	next := []byte(`{"type":"response.create","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`)
	meta.updateFromResponseCreate(next, "gpt-6.3-astra", "public")
	require.Nil(t, meta.reasoningEffort.Load())
}

func TestWSPassthroughUsageMetaEffortUpdateMappedModelCandidate(t *testing.T) {
	body := []byte(`{"type":"response.create","model":"sol","reasoning":{"effort":"max"}}`)
	meta := newOpenAIWSPassthroughUsageMeta("sol", body)

	meta.updateFromResponseCreate(body, "gpt-5.6-sol", "sol")

	got := meta.reasoningEffort.Load()
	require.NotNil(t, got)
	require.Equal(t, "max", *got)
}
