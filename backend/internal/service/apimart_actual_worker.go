package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type apimartEvidenceSource interface {
	APIMartActualLookup(context.Context, *Account, APIMartActualQuery) (*APIMartActualEvidence, error)
	ListRequests(context.Context, *Account, APIMartLogListQuery) (*APIMartLogPage, error)
}
type apimartAccountSource interface {
	GetByID(context.Context, int64) (*Account, error)
}
type apimartActualWorker struct {
	store    APIMartSettlementStore
	client   apimartEvidenceSource
	accounts apimartAccountSource
	cache    *BillingCacheService
	auth     APIKeyAuthCacheInvalidator
}

// Provider reads never block the existing local-only outbox replay worker.
func (w *apimartActualWorker) run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		for n := 0; n < 8 && ctx.Err() == nil; n++ {
			j, err := w.store.ClaimAPIMart(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("failed to claim APIMart settlement")
				}
				break
			}
			if j == nil {
				break
			}
			work, cancel := context.WithTimeout(ctx, 45*time.Second)
			reason := w.process(work, j)
			cancel()
			if reason != "" && ctx.Err() == nil {
				if err := w.store.RetryAPIMart(ctx, j, reason); err != nil {
					slog.Warn("failed to reschedule APIMart settlement", "id", j.ID)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (w *apimartActualWorker) process(ctx context.Context, j *APIMartSettlementJob) string {
	i := j.Intent
	if !i.Valid() {
		return "invalid_snapshot"
	}
	ids := i.TaskIDs
	if i.RequestID != "" {
		ids = []string{i.RequestID}
	}
	if len(ids) == 0 {
		return "missing_upstream_identity"
	}
	a, err := w.accounts.GetByID(ctx, j.AccountID)
	if err != nil || a == nil || a.ID != j.AccountID || APIMartCredentialHash(a) != i.CredentialHash {
		return "account_credentials_changed"
	}
	if j.Partial == nil {
		j.Partial = make(map[string]APIMartActualEvidence)
	}
	for id, usd := range i.TaskActualUSD {
		if old, ok := j.Partial[id]; ok && old.CostUSD != usd {
			return "conflicting_list_evidence"
		}
		j.Partial[id] = APIMartActualEvidence{RecordID: id, CostUSD: usd, Credits: usd * 10}
	}
	list := j.Evidence
	if len(list) == 0 {
		for _, id := range ids {
			if _, known := i.TaskActualUSD[id]; known {
				list = append(list, j.Partial[id])
				continue
			}
			q := APIMartActualQuery{AccountID: j.AccountID, Model: i.Model, CreatedAt: j.CreatedAt}
			if i.RequestID != "" {
				q.RequestID = id
			} else {
				q.TaskID = id
			}
			e, err := w.client.APIMartActualLookup(ctx, a, q)
			if err != nil || e == nil || e.RecordID != id {
				return w.scan(ctx, a, j, ids)
			}
			if old, ok := j.Partial[id]; ok && old.CostUSD != e.CostUSD {
				return "conflicting_list_evidence"
			}
			j.Partial[id] = *e
			list = append(list, *e)
		}
	}
	return w.apply(ctx, j, list)
}
func (w *apimartActualWorker) apply(ctx context.Context, j *APIMartSettlementJob, list []APIMartActualEvidence) string {
	if err := w.store.ApplyAPIMart(ctx, j, list); err != nil {
		switch {
		case errors.Is(err, ErrInsufficientBalance):
			return "insufficient_funds"
		case errors.Is(err, ErrUsageBillingRequestConflict):
			return "identity_conflict"
		default:
			return "local_settlement_pending"
		}
	}
	if w.cache != nil {
		_ = w.cache.InvalidateUserBalance(ctx, j.UserID)
		_ = w.cache.InvalidateAPIKeyRateLimit(ctx, j.APIKeyID)
		if j.GroupID > 0 {
			_ = w.cache.InvalidateSubscription(ctx, j.UserID, j.GroupID)
		}
	}
	if w.auth != nil {
		w.auth.InvalidateAuthCacheByUserID(ctx, j.UserID)
	}
	return ""
}

// A cursor belongs to an immutable window. Retain both on transport errors.
// Restart a completed scan with overlap for records delayed at the provider.
func (w *apimartActualWorker) scan(ctx context.Context, a *Account, j *APIMartSettlementJob, ids []string) string {
	start := j.CreatedAt.Add(-time.Hour).Unix()
	if j.Watermark-3600 > start {
		start = j.Watermark - 3600
	}
	if j.WindowEnd == 0 {
		j.WindowEnd = min(time.Now().Unix(), start+30*86400)
	}
	if j.WindowEnd <= start {
		return "consume_not_found"
	}
	p, err := w.client.ListRequests(ctx, a, APIMartLogListQuery{Start: time.Unix(start, 0), End: time.Unix(j.WindowEnd, 0), Cursor: j.Cursor, PageSize: 100})
	if err != nil || p == nil {
		return "provider_unavailable"
	}
	if j.Partial == nil {
		j.Partial = map[string]APIMartActualEvidence{}
	}
	for _, r := range p.Records {
		for _, id := range ids {
			if r.ID != id || r.Type != "consume" {
				continue
			}
			q := APIMartActualQuery{AccountID: j.AccountID, Model: j.Intent.Model}
			if j.Intent.RequestID != "" {
				q.RequestID = id
			} else {
				q.TaskID = id
			}
			e, err := APIMartEvidenceFromLog(r, q)
			if err != nil {
				return "invalid_list_evidence"
			}
			if old, ok := j.Partial[id]; ok && old.CostUSD != e.CostUSD {
				return "conflicting_list_evidence"
			}
			j.Partial[id] = *e
		}
	}
	if p.HasMore {
		if p.NextCursor == "" || p.NextCursor == j.Cursor {
			return "invalid_cursor"
		}
		j.Cursor = p.NextCursor
		return "scanning"
	}
	if next := min(j.WindowEnd, p.Watermark); next > j.Watermark {
		j.Watermark = next
	}
	j.Cursor = ""
	j.WindowEnd = 0
	list := make([]APIMartActualEvidence, 0, len(ids))
	for _, id := range ids {
		e, ok := j.Partial[id]
		if !ok {
			return "consume_not_found"
		}
		list = append(list, e)
	}
	return w.apply(ctx, j, list)
}
