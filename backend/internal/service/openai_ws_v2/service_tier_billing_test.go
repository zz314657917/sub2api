package openai_ws_v2

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestServiceTierBillingPassthroughPerTerminal(t *testing.T) {
	state := &relayState{}
	var turns []RelayTurnResult
	observe := func(payload string) {
		event := observeUpstreamMessage(state, []byte(payload), time.Now(), time.Now, nil)
		emitTurnComplete(func(turn RelayTurnResult) { turns = append(turns, turn) }, state, event)
	}
	observe(`{"type":"response.created","response":{"id":"a","service_tier":"flex"}}`)
	observe(`{"type":"response.completed","response":{"id":"a","service_tier":"default"}}`)
	var result RelayResult
	enrichResult(&result, state, time.Second)
	require.Equal(t, "default", result.ResponseServiceTier)
	observe(`{"type":"response.created","response":{"id":"b","service_tier":"default"}}`)
	observe(`{"type":"response.completed","response":{"id":"b"}}`)
	observe(`{"type":"response.completed","response":{"id":"c"},"service_tier":"flex"}`)
	require.Len(t, turns, 3)
	require.Equal(t, "default", turns[0].ResponseServiceTier)
	require.Empty(t, turns[1].ResponseServiceTier)
	require.Equal(t, "flex", turns[2].ResponseServiceTier)
}
