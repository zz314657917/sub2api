package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"time"
)

// APIMartSettlementIntent is private billing data. It contains no plaintext key,
// prompt, provider response, signed URL, or customer-selected request identifier.
type APIMartSettlementIntent struct {
	Version                 int
	Kind, Model, RequestID  string
	TaskIDs                 []string
	Policy                  string
	FixedAmount, Multiplier float64
	CredentialHash          string
	ActualUSD               *float64           `json:",omitempty"`
	ExplicitVideoMultiplier *float64           `json:",omitempty"`
	VideoSubscriptionID     *int64             `json:",omitempty"`
	TaskActualUSD           map[string]float64 `json:",omitempty"` // verified final cost of each completed task, not a batch estimate
}

func APIMartCredentialHash(a *Account) string {
	if !IsAPIMartBillingAccount(a) {
		return ""
	}
	key := strings.TrimSpace(a.GetCredential("api_key"))
	if key == "" {
		return ""
	}
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}
func validAPIMartMoney(x float64) bool { return x >= 0 && x < 1e12 && !math.IsNaN(x) }
func (i *APIMartSettlementIntent) Valid() bool {
	if i == nil || i.Version != 1 || strings.TrimSpace(i.Model) == "" || isAPIMartGPTImage2Model(i.Model) || len(i.CredentialHash) != 64 || !validAPIMartMoney(i.FixedAmount) || !validAPIMartMoney(i.Multiplier) {
		return false
	}
	if _, err := hex.DecodeString(i.CredentialHash); err != nil {
		return false
	}
	if i.Policy != "fixed" && i.Policy != "cost_multiplier" {
		return false
	}
	if len(i.TaskIDs) > 128 {
		return false
	}
	seen := map[string]bool{}
	for _, id := range i.TaskIDs {
		if !apimartIdentifier(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	if len(i.TaskActualUSD) > 0 {
		if i.Kind != "image" {
			return false
		}
		var sum float64
		for id, usd := range i.TaskActualUSD {
			if !seen[id] || !validAPIMartMoney(usd) {
				return false
			}
		}
		for _, id := range i.TaskIDs {
			sum += i.TaskActualUSD[id]
		}
		if i.ActualUSD != nil && (len(i.TaskActualUSD) != len(i.TaskIDs) || QuantizeUsageBillingAmount(sum) != QuantizeUsageBillingAmount(*i.ActualUSD)) {
			return false
		}
	}
	if i.ActualUSD != nil && len(i.TaskIDs) > 1 && len(i.TaskActualUSD) != len(i.TaskIDs) {
		return false
	}
	if i.RequestID != "" && !apimartIdentifier(i.RequestID) {
		return false
	}
	if i.ActualUSD != nil && (i.Kind != "image" || len(i.TaskIDs) == 0 || !validAPIMartMoney(*i.ActualUSD)) {
		return false
	}
	if i.Kind != "video" && (i.ExplicitVideoMultiplier != nil || i.VideoSubscriptionID != nil) {
		return false
	}
	switch i.Kind {
	case "chat":
		return len(i.TaskIDs) == 0
	case "image":
		return i.RequestID == "" || len(i.TaskIDs) == 0
	case "video":
		if len(i.TaskIDs) != 1 || i.RequestID != "" {
			return false
		}
		if i.Policy == "fixed" {
			return i.ExplicitVideoMultiplier == nil && i.VideoSubscriptionID == nil
		}
		return i.ExplicitVideoMultiplier != nil && *i.ExplicitVideoMultiplier == i.Multiplier && i.Multiplier > 0 && (i.VideoSubscriptionID == nil || *i.VideoSubscriptionID > 0)
	}
	return false
}

// Claim leases a single row. Attempts fences stale workers; a replay reuses
// the same per-operation ledger key and cannot move money a second time.
type APIMartSettlementJob struct {
	ID, AccountID, UserID, APIKeyID, GroupID int64
	Attempts                                 int
	Cursor                                   string
	WindowEnd, Watermark                     int64
	CreatedAt                                time.Time
	Intent                                   APIMartSettlementIntent
	Evidence                                 []APIMartActualEvidence
	Partial                                  map[string]APIMartActualEvidence
}
type APIMartAdminReader interface {
	ListAPIMartActuals(ctx context.Context, accountID, beforeID int64, limit int) ([]APIMartAdminRow, error)
}
type APIMartAdminRow struct {
	ID             int64     `json:"id"`
	Kind           string    `json:"kind"`
	Status         string    `json:"status"`
	Reason         string    `json:"reason"`
	CreatedAt      time.Time `json:"created_at"`
	OriginalAmount float64   `json:"original_amount"`
	UpstreamUSD    *float64  `json:"upstream_usd"`
	Adjustment     *float64  `json:"adjustment"`
}
type APIMartSettlementStore interface {
	ClaimAPIMart(context.Context) (*APIMartSettlementJob, error)
	RetryAPIMart(context.Context, *APIMartSettlementJob, string) error
	ApplyAPIMart(context.Context, *APIMartSettlementJob, []APIMartActualEvidence) error
}
