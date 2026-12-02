package service

import (
	"context"
	"errors"
	"time"
)

var (
	ErrGlobalAIOPCV2Conflict           = errors.New("V2 video task ownership or state conflict")
	ErrGlobalAIOPCV2InvalidEvidence    = errors.New("invalid or insufficient V2 video accounting evidence")
	ErrGlobalAIOPCV2BillingUnsupported = errors.New("V2 video requires a standard balance group, an unrestricted API key and a platform-owned account without spending limits")
)

type GlobalAIOPCV2Reservation struct {
	UserID, APIKeyID, GroupID, AccountID int64
	IdempotencyKey, RequestHash          string
	Snapshot                             GlobalAIOPCV2PriceSnapshot
}

type GlobalAIOPCV2Task struct {
	ID            int64                      `json:"id"`
	UserID        int64                      `json:"user_id"`
	APIKeyID      int64                      `json:"api_key_id"`
	GroupID       int64                      `json:"group_id"`
	AccountID     int64                      `json:"account_id"`
	TaskID        string                     `json:"task_id"`
	State         string                     `json:"state"`
	Snapshot      GlobalAIOPCV2PriceSnapshot `json:"snapshot"`
	ReservedCost  string                     `json:"reserved_cost"`
	Amount        *string                    `json:"amount,omitempty"`
	SettledAmount *string                    `json:"settled_amount,omitempty"`
	AbsorbedCost  *string                    `json:"absorbed_cost,omitempty"`
	ChargedCost   *string                    `json:"charged_cost,omitempty"`
	Reason        string                     `json:"reason"`
	RequestHash   string                     `json:"-"`
	LeaseToken    string                     `json:"-"`
	PollAttempts  int                        `json:"poll_attempts"`
	CreatedAt     time.Time                  `json:"created_at"`
}

// RefundReceipt is populated only for a verified, full upstream refund/void.
// A failed state or a zero amount on failure is not a refund receipt.
type GlobalAIOPCV2Terminal struct {
	Status        string
	Amount        *string
	RefundReceipt string
}

type GlobalAIOPCV2Resolution struct {
	Action      string  `json:"action"`
	EvidenceRef string  `json:"evidence_ref"`
	Amount      *string `json:"amount"`
	TaskID      string  `json:"task_id"`
}

type GlobalAIOPCV2Ledger interface {
	Reserve(context.Context, GlobalAIOPCV2Reservation) (*GlobalAIOPCV2Task, bool, error)
	LookupReplay(ctx context.Context, userID, keyID, groupID int64, idempotencyKey, requestHash string) (*GlobalAIOPCV2Task, error)
	GetOwned(ctx context.Context, userID, keyID, groupID int64, taskID string) (*GlobalAIOPCV2Task, error)
	GetByPrincipal(ctx context.Context, userID, keyID int64, taskID string) (*GlobalAIOPCV2Task, error)
	Bind(ctx context.Context, id, accountID int64, taskID string) error
	MarkUnknown(ctx context.Context, id int64) error
	Observe(ctx context.Context, id, accountID int64, taskID string, terminal GlobalAIOPCV2Terminal) (*GlobalAIOPCV2Task, error)
	ClaimPoll(ctx context.Context, limit int, lease time.Duration) ([]GlobalAIOPCV2Task, error)
	ReleasePoll(ctx context.Context, id int64, leaseToken string, delay time.Duration) error
	MarkPollReview(ctx context.Context, id int64, leaseToken string) error
	ListReview(ctx context.Context, afterID int64, limit int) ([]GlobalAIOPCV2Task, int64, error)
	Resolve(ctx context.Context, id, actorID int64, in GlobalAIOPCV2Resolution) (*GlobalAIOPCV2Task, error)
}
