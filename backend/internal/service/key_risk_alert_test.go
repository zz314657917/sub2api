package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type keyRiskTestStore struct {
	KeyRiskAlertRepository
	event              KeyRiskNotification
	calls              [][3]time.Time
	notified, failMark bool
}

func (r *keyRiskTestStore) Scan(_ context.Context, start, mid, end time.Time) error {
	r.calls = append(r.calls, [3]time.Time{start, mid, end})
	return nil
}
func (r *keyRiskTestStore) PendingNotifications(context.Context, int) ([]KeyRiskNotification, error) {
	if r.notified {
		return nil, nil
	}
	return []KeyRiskNotification{r.event}, nil
}
func (r *keyRiskTestStore) MarkNotified(_ context.Context, id int64) error {
	if r.failMark {
		r.failMark = false
		return errors.New("mark failed after durable ticket insert")
	}
	r.notified = id == r.event.ID
	return nil
}

type keyRiskTestNotifier struct {
	lastKey           string
	calls, insertions int
}

func (n *keyRiskTestNotifier) NotifyUser(_ context.Context, userID int64, eventType, key, content string, meta any) (*TicketDetail, bool, error) {
	n.calls++
	if n.lastKey == key {
		return nil, false, nil
	}
	n.lastKey = key
	n.insertions++
	return nil, true, nil
}
func TestKeyRiskScansCompleteWindowsAndRetriesStableEventID(t *testing.T) {
	now := time.Date(2026, 10, 12, 7, 12, 59, 0, time.UTC)
	end := now.Truncate(5 * time.Minute)
	r := &keyRiskTestStore{event: KeyRiskNotification{KeyRiskAlert: KeyRiskAlert{ID: 9, KeyName: "test", APIKeyID: 2, SourceCount: 2}, UserID: 3}, failMark: true}
	n := &keyRiskTestNotifier{}
	s := KeyRiskAlertService{r, n}
	ctx := context.Background()
	require.Error(t, s.scanAndNotify(ctx, now))
	require.NoError(t, s.scanAndNotify(ctx, now.Add(time.Minute)))
	require.NoError(t, s.scanAndNotify(ctx, now.Add(2*time.Minute)))
	require.Equal(t, 2, n.calls)
	require.Equal(t, 1, n.insertions)
	require.Equal(t, "api_key_risk_alert:9", n.lastKey)
	for _, span := range r.calls {
		require.Equal(t, [3]time.Time{end.Add(-10 * time.Minute), end.Add(-5 * time.Minute), end}, span)
	}
}
