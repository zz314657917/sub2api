package service

import (
	"context"
	"log/slog"
	"time"
)

// One bounded worker per process. Database leases provide cross-instance
// coordination and crash recovery; this worker never creates upstream tasks.
type GlobalAIOPCV2Poller struct {
	ledger GlobalAIOPCV2Ledger
	query  func(context.Context, *GlobalAIOPCV2Task) error
	cancel context.CancelFunc
	done   chan struct{}
}

func NewGlobalAIOPCV2Poller(ledger GlobalAIOPCV2Ledger, s *OpenAIGatewayService) *GlobalAIOPCV2Poller {
	p := &GlobalAIOPCV2Poller{ledger: ledger, done: make(chan struct{})}
	p.query = func(ctx context.Context, t *GlobalAIOPCV2Task) error {
		account, err := s.LoadGlobalAIOPCV2BoundAccount(ctx, t.AccountID, t.GroupID)
		if err != nil {
			return err
		}
		slot, err := s.tryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
		if err != nil {
			return err
		}
		if !slot.Acquired {
			return ErrNoAvailableAccounts
		}
		if slot.ReleaseFunc != nil {
			defer slot.ReleaseFunc()
		}
		resp, err := s.QueryGlobalAIOPCV2Task(ctx, ledger, account, t)
		if err != nil {
			return err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return ErrNoAvailableAccounts
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go p.run(ctx)
	return p
}
func (p *GlobalAIOPCV2Poller) Stop() {
	if p != nil && p.cancel != nil {
		p.cancel()
		<-p.done
	}
}
func (p *GlobalAIOPCV2Poller) run(ctx context.Context) {
	defer close(p.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOne(ctx)
		}
	}
}
func (p *GlobalAIOPCV2Poller) pollOne(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	tasks, err := p.ledger.ClaimPoll(ctx, 1, time.Minute)
	if err != nil {
		if parent.Err() == nil {
			slog.Warn("globalaiopc_v2.poll_claim_unavailable")
		}
		return
	}
	for i := range tasks {
		t := &tasks[i]
		err = p.query(ctx, t)
		if parent.Err() != nil {
			return
		}
		next, done := context.WithTimeout(parent, 5*time.Second)
		defer done()
		if time.Since(t.CreatedAt) > 72*time.Hour {
			err = p.ledger.MarkPollReview(next, t.ID, t.LeaseToken)
		} else {
			delay := time.Duration(1<<min(7, max(1, t.PollAttempts))) * time.Second
			if err != nil && delay < 15*time.Second {
				delay = 15*time.Second
			}
			err = p.ledger.ReleasePoll(next, t.ID, t.LeaseToken, delay)
		}
		if err != nil {
			slog.Warn("globalaiopc_v2.poll_update_unavailable", "reservation_id", t.ID)
		}
	}
}
