package service

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type actualAccountFixture struct{ a *Account }

func (f actualAccountFixture) GetByID(context.Context, int64) (*Account, error) { return f.a, nil }

type actualWorkerFixture struct {
	APIMartSettlementStore
	pages    []APIMartLogListQuery
	consumed []APIMartActualEvidence
	direct   bool
	queried  []string
}

func (f *actualWorkerFixture) APIMartActualLookup(ctx context.Context, a *Account, q APIMartActualQuery) (*APIMartActualEvidence, error) {
	f.queried = append(f.queried, firstNonEmptyString(q.TaskID, q.RequestID))
	if !f.direct {
		return nil, errors.New("missing")
	}
	return &APIMartActualEvidence{RecordID: q.RequestID, CostUSD: 0}, nil
}
func (f *actualWorkerFixture) ListRequests(ctx context.Context, a *Account, q APIMartLogListQuery) (*APIMartLogPage, error) {
	f.pages = append(f.pages, q)
	if q.Cursor == "" {
		return &APIMartLogPage{HasMore: true, NextCursor: "opaque+cursor=="}, nil
	}
	usd := 0.25
	return &APIMartLogPage{Records: []APIMartLogRecord{{ID: "other-request", Type: "consume", Model: "wire", CostUSD: &usd}}, Watermark: q.End.Unix() - 300}, nil
}
func (f *actualWorkerFixture) ApplyAPIMart(ctx context.Context, j *APIMartSettlementJob, e []APIMartActualEvidence) error {
	f.consumed = append(f.consumed, e...)
	return nil
}
func TestAPIMartActualWorkerSettlementAndCursor(t *testing.T) {
	ctx := context.Background()
	a := &Account{ID: 1, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.apimart.ai/v1", "api_key": "only-a-fixture"}}
	f := &actualWorkerFixture{}
	w := apimartActualWorker{client: f, store: f, accounts: actualAccountFixture{a}}
	j := &APIMartSettlementJob{AccountID: a.ID, CreatedAt: time.Now(), Intent: APIMartSettlementIntent{Version: 1, Kind: "chat", Model: "wire", Policy: "fixed", CredentialHash: APIMartCredentialHash(a)}}
	require.Equal(t, "missing_upstream_identity", w.process(ctx, j))
	j.Intent.RequestID = "oneapi-id"
	require.Equal(t, "scanning", w.process(ctx, j))
	require.Equal(t, "opaque+cursor==", j.Cursor)
	require.Equal(t, "consume_not_found", w.process(ctx, j))
	require.Empty(t, j.Cursor)
	require.Equal(t, f.pages[0].Start, f.pages[1].Start)
	require.Equal(t, f.pages[0].End, f.pages[1].End)
	require.Positive(t, j.Watermark)
	require.Empty(t, f.consumed)
	a.Credentials["api_key"] = "rotated"
	f.direct = true
	require.Equal(t, "account_credentials_changed", w.process(ctx, j))
	require.Empty(t, f.consumed)
	a.Credentials["api_key"] = "only-a-fixture"
	require.Empty(t, w.process(ctx, j))
	require.Len(t, f.consumed, 1)
	require.Zero(t, f.consumed[0].CostUSD)
	f.direct = false
	j.Intent.RequestID = "other-request"
	require.Equal(t, "scanning", w.process(ctx, j))
	require.Empty(t, w.process(ctx, j))
	require.Len(t, f.consumed, 2)
	require.Equal(t, 0.25, f.consumed[1].CostUSD)
}
func TestAPIMartWorkerPartialImageEvidence(t *testing.T) {
	a := &Account{ID: 2, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.apimart.ai", "api_key": "fixture"}}
	f := &actualWorkerFixture{}
	w := apimartActualWorker{client: f, store: f, accounts: actualAccountFixture{a}}
	j := &APIMartSettlementJob{AccountID: 2, CreatedAt: time.Now(), Intent: APIMartSettlementIntent{Version: 1, Kind: "image", Model: "wire", Policy: "cost_multiplier", Multiplier: 2, TaskIDs: []string{"from-terminal", "other-request"}, TaskActualUSD: map[string]float64{"from-terminal": 1.5}, CredentialHash: APIMartCredentialHash(a)}}
	ctx := context.Background()
	require.Equal(t, "scanning", w.process(ctx, j))
	require.Empty(t, f.consumed)
	require.Empty(t, w.process(ctx, j))
	require.Equal(t, []string{"other-request", "other-request"}, f.queried)
	require.Len(t, f.consumed, 2)
	require.Equal(t, 1.5, f.consumed[0].CostUSD)
	require.Equal(t, .25, f.consumed[1].CostUSD)
	unverified := 1.5
	j.Intent.ActualUSD = &unverified
	require.False(t, j.Intent.Valid())
	j.Intent.ActualUSD = nil
	j.Intent.TaskActualUSD["stranger"] = 0
	require.False(t, j.Intent.Valid())
}
