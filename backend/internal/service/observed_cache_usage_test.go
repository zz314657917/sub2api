package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestObservedCacheUsageRawProviderCounters(t *testing.T) {
	for _, tc := range []struct {
		usage       string
		read, total int
	}{
		{`{"input_tokens":100,"input_tokens_details":{"cached_tokens":0}}`, 0, 100},
		{`{"input_tokens":100,"input_tokens_details":{"cached_tokens":40,"cache_write_tokens":10}}`, 40, 100},
		{`{"prompt_tokens":100,"prompt_cache_hit_tokens":90}`, 90, 100},
		{`{"input_tokens":100}`, 0, 0}, {`{"input_tokens":100,"input_tokens_details":{"cached_tokens":null}}`, 0, 0},
		{`{"input_tokens":100,"cached_tokens":"bad"}`, 0, 0}, {`{"input_tokens":2,"cached_tokens":3}`, 0, 0},
	} {
		u, ok := extractOpenAIUsageFromJSONBytes([]byte(`{"usage":` + tc.usage + `}`))
		require.True(t, ok)
		require.Equal(t, observedCacheUsage{tc.read, tc.total}, u.observedCache, tc.usage)
	}
	u := parseClaudeUsageFromResponseBody([]byte(`{"usage":{"input_tokens":20,"cache_creation_input_tokens":30,"cache_read_input_tokens":50}}`))
	require.Equal(t, observedCacheUsage{50, 100}, u.observedCache)
	u.CacheReadInputTokens += u.InputTokens // emulate forced cache billing
	var log UsageLog
	u.observedCache.attach(&log)
	require.Equal(t, 50, *log.ObservedCacheReadTokens)
	require.Equal(t, 100, *log.ObservedCacheInputTokens)
	var unknown UsageLog
	(&ClaudeUsage{CacheReadInputTokens: 100}).observedCache.attach(&unknown)
	require.Nil(t, unknown.ObservedCacheReadTokens)
	require.Nil(t, unknown.ObservedCacheInputTokens)
	var streaming ClaudeUsage
	svc := &GatewayService{}
	svc.parseSSEUsagePassthrough(`{"type":"message_start","message":{"usage":{"input_tokens":40,"cache_read_input_tokens":0}}}`, &streaming)
	svc.parseSSEUsagePassthrough(`{"type":"message_delta","usage":{"output_tokens":80}}`, &streaming)
	require.Equal(t, observedCacheUsage{0, 40}, streaming.observedCache)
	require.Equal(t, observedCacheUsage{5, 15}, extractGeminiUsage([]byte(`{"usageMetadata":{"promptTokenCount":15,"cachedContentTokenCount":5}}`)).observedCache)
}
