package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	VideoRetailAmountUnit  = "site_balance_unit"
	videoRetailProviderArk = "3zapi"
	videoRetailProviderV2  = "3zapi_v2"
)

var ErrVideoRetailTaskNotFound = errors.New("video task not found")

type VideoRetailReceipt struct {
	ID            string            `json:"id"`
	Provider      string            `json:"provider"`
	BillingStatus string            `json:"billing_status"`
	ActualCost    *string           `json:"actual_cost"`
	AmountUnit    string            `json:"amount_unit"`
	Usage         *VideoRetailUsage `json:"usage"`
}

type VideoRetailUsage struct {
	CompletionTokens int `json:"completion_tokens"`
}

// ArkVideoReceiptReader returns only evidence from the original billing transaction.
// A charged task must also match its linked usage log. Only a pending terminal
// task may look up the transaction by its billing ID without a log link.
type ArkVideoReceiptReader interface {
	ReadArkVideoDebit(ctx context.Context, usageID *int64, userID, keyID, accountID int64, billingID string) (amount string, tokens int, err error)
}

func (s *OpenAIGatewayService) VideoRetailReceipt(ctx context.Context, ledger GlobalAIOPCV2Ledger, key *APIKey, provider, id string) (VideoRetailReceipt, error) {
	r := VideoRetailReceipt{ID: id, Provider: provider, AmountUnit: VideoRetailAmountUnit, BillingStatus: "unavailable"}
	if key == nil || key.User == nil || key.UserID <= 0 || key.UserID != key.User.ID || key.ID <= 0 {
		return r, ErrVideoRetailTaskNotFound
	}
	switch provider {
	case videoRetailProviderArk:
		if IsGlobalAIOPCV2OfficialSeedancePublicID(id) {
			if ledger == nil {
				return r, errors.New("official Seedance receipt storage unavailable")
			}
			t, err := ledger.GetOfficialSeedanceByPrincipal(ctx, key.UserID, key.ID, id)
			if errors.Is(err, sql.ErrNoRows) {
				return r, ErrVideoRetailTaskNotFound
			}
			if err != nil {
				return r, err
			}
			if t == nil || t.UserID != key.UserID || t.APIKeyID != key.ID || GlobalAIOPCV2OfficialSeedancePublicID(t) != id {
				return r, ErrVideoRetailTaskNotFound
			}
			switch t.State {
			case "settled", "refunded":
				if t.ChargedCost != nil {
					r.setFinalCost(*t.ChargedCost, t.State == "refunded")
				}
			case "submitting", "unknown", "polling", "review":
				r.BillingStatus = "pending"
			}
			return r, nil
		}
		if id == "" || id != strings.TrimSpace(id) {
			return r, ErrVideoRetailTaskNotFound
		}
		t, err := s.seedanceTaskForPrincipal(ctx, SeedanceTaskKey(id), key, key.User)
		if errors.Is(err, ErrSeedanceTaskNotFound) {
			return r, ErrVideoRetailTaskNotFound
		}
		if err != nil {
			return r, err
		}
		switch t.BillingStatus {
		case OpenAIVideoTaskBillingReserved:
			r.BillingStatus = "pending"
		case OpenAIVideoTaskBillingFailedNoCost, OpenAIVideoTaskBillingReservationFailed:
			r.setCost("no_charge", "0")
		case OpenAIVideoTaskBillingRefunded:
			r.setCost("refunded", "0")
		case OpenAIVideoTaskBillingPending, OpenAIVideoTaskBillingCharged:
			var usageID *int64
			if t.BillingStatus == OpenAIVideoTaskBillingPending {
				r.BillingStatus = "pending"
				if t.Status != "succeeded" {
					break
				}
			} else {
				usageID = t.UsageLogID
				if usageID == nil || *usageID <= 0 {
					break
				}
			}
			o, err := readSeedanceObservation(t.LastStatusResponse, t.TaskID)
			if err != nil || o.Status != "succeeded" || o.Usage.CompletionTokens == nil {
				break
			}
			repo, ok := s.usageBillingRepo.(ArkVideoReceiptReader)
			if !ok {
				return r, errors.New("Ark receipt storage unavailable")
			}
			amount, tokens, err := repo.ReadArkVideoDebit(ctx, usageID, t.UserID, t.APIKeyID, t.AccountID, seedanceBillingID(t.TaskID))
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return r, err
			}
			if tokens != *o.Usage.CompletionTokens {
				break
			}
			if r.setFinalCost(amount, false) {
				r.Usage = &VideoRetailUsage{CompletionTokens: tokens}
			}
		}
	case videoRetailProviderV2:
		if !IsGlobalAIOPCV2TaskID(id) {
			return r, ErrVideoRetailTaskNotFound
		}
		if ledger == nil {
			return r, errors.New("V2 receipt storage unavailable")
		}
		t, err := ledger.GetByPrincipal(ctx, key.UserID, key.ID, id)
		if errors.Is(err, sql.ErrNoRows) {
			return r, ErrVideoRetailTaskNotFound
		}
		if err != nil {
			return r, err
		}
		if t == nil || t.UserID != key.UserID || t.APIKeyID != key.ID || t.TaskID != id || t.Snapshot.OfficialSeedance {
			return r, ErrVideoRetailTaskNotFound
		}
		switch t.State {
		case "settled", "refunded":
			if t.ChargedCost != nil {
				r.setFinalCost(*t.ChargedCost, t.State == "refunded")
			}
		case "submitting", "unknown", "polling", "review":
			r.BillingStatus = "pending"
		}
	default:
		return r, ErrVideoRetailTaskNotFound
	}
	return r, nil
}

func (r *VideoRetailReceipt) setCost(status, amount string) {
	r.BillingStatus, r.ActualCost = status, &amount
}

func (r *VideoRetailReceipt) setFinalCost(raw string, refunded bool) bool {
	amount, err := decimal.NewFromString(raw)
	if err != nil || amount.IsNegative() || (refunded && !amount.IsZero()) {
		return false
	}
	status := "settled"
	if refunded {
		status = "refunded"
	} else if amount.IsZero() {
		status = "no_charge"
	}
	r.setCost(status, amount.String())
	return true
}
