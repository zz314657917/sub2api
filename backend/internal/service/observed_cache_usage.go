package service

import (
	"math"

	"github.com/tidwall/gjson"
)

// Raw upstream observation, separate from billable counters that force-cache
// and other policies may subsequently rewrite. A zero denominator means unknown.
type observedCacheUsage struct{ read, input int }

func (p observedCacheUsage) attach(log *UsageLog) {
	if p.input > 0 {
		log.ObservedCacheReadTokens, log.ObservedCacheInputTokens = &p.read, &p.input
	}
}

func observedPair(read, total int) observedCacheUsage {
	if total <= 0 || total > math.MaxInt32 || read < 0 || read > total {
		return observedCacheUsage{}
	}
	return observedCacheUsage{read, total}
}

// Read the first present field (including explicit zero). A malformed or null
// authoritative field is missing evidence, not a reason to trust a fallback.
func observedCounter(u gjson.Result, paths ...string) (int, bool) {
	for _, path := range paths {
		if v := u.Get(path); v.Exists() {
			n, ok := boundedJSONNonNegativeInt(v)
			return n, ok && n <= math.MaxInt32
		}
	}
	return 0, false
}

// OpenAI and Gemini already report the inclusive prompt total.
func observedInclusiveUsage(u gjson.Result, total, read []string) observedCacheUsage {
	r, ok := observedCounter(u, read...)
	if !ok {
		return observedCacheUsage{}
	}
	t, ok := observedCounter(u, total...)
	if !ok {
		return observedCacheUsage{}
	}
	return observedPair(r, t)
}

func observedOpenAIUsage(u gjson.Result) observedCacheUsage {
	return observedInclusiveUsage(u, []string{"input_tokens", "prompt_tokens"}, []string{"input_tokens_details.cached_tokens", "prompt_tokens_details.cached_tokens", "cache_read_input_tokens", "cache_read_tokens", "cached_tokens", "prompt_cache_hit_tokens"})
}

// A message_delta often carries only output_tokens; preserve the preceding
// message_start observation. Never infer a missing cache-read field from 0.
func (p *observedCacheUsage) observeClaude(u gjson.Result) {
	if !u.IsObject() {
		return
	}
	if u.Get("prompt_tokens").Exists() {
		*p = observedInclusiveUsage(u, []string{"prompt_tokens"}, []string{"cache_read_input_tokens", "cached_tokens", "prompt_tokens_details.cached_tokens", "prompt_cache_hit_tokens"})
		return
	}
	if !u.Get("input_tokens").Exists() && !u.Get("cache_read_input_tokens").Exists() && !u.Get("cached_tokens").Exists() && !u.Get("cache_creation_input_tokens").Exists() && !u.Get("cache_creation").Exists() {
		return
	}
	*p = observedCacheUsage{}
	r, ok := observedCounter(u, "cache_read_input_tokens", "cached_tokens")
	if !ok {
		return
	}
	i, ok := observedCounter(u, "input_tokens")
	if !ok {
		return
	}
	// Anthropic counts uncached input, cache writes and reads separately.
	var writes int
	// Kimi-compatible payloads can expose zero placeholders alongside real
	// alias/tier counters. Match the gateway's mutually exclusive buckets.
	if r == 0 && u.Get("cached_tokens").Exists() {
		r, ok = observedCounter(u, "cached_tokens")
		if !ok {
			return
		}
	}
	if u.Get("cache_creation_input_tokens").Exists() {
		writes, ok = observedCounter(u, "cache_creation_input_tokens")
		if !ok {
			return
		}
	}
	if writes == 0 {
		for _, key := range []string{"cache_creation.ephemeral_5m_input_tokens", "cache_creation.ephemeral_1h_input_tokens"} {
			if u.Get(key).Exists() {
				n, ok := observedCounter(u, key)
				if !ok {
					return
				}
				writes += n
			}
		}
	}
	if int64(i)+int64(r)+int64(writes) > math.MaxInt32 {
		return
	}
	*p = observedPair(r, i+r+writes)
}

func (p *observedCacheUsage) observeClaudeEvent(raw string) {
	event := gjson.Parse(raw)
	switch event.Get("type").String() {
	case "message_start":
		p.observeClaude(event.Get("message.usage"))
	case "message_delta":
		p.observeClaude(event.Get("usage"))
	}
}
