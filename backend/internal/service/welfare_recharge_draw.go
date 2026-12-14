package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const (
	WelfareRechargeDrawMinimum    = 500
	WelfareRechargeDrawMaximum    = 1000000000
	welfareRechargeDrawRewardType = "welfare_draw_reward"
)

var (
	ErrWelfareDrawDisabled      = infraerrors.Forbidden("WELFARE_DRAW_DISABLED", "recharge draw is paused")
	ErrWelfareDrawIneligible    = infraerrors.Forbidden("WELFARE_DRAW_INELIGIBLE", "the round's net recharge minimum has not been met")
	ErrWelfareDrawClosed        = infraerrors.Conflict("WELFARE_DRAW_CLOSED", "the selected round is not open")
	ErrWelfareDrawAlreadyOpen   = infraerrors.Conflict("WELFARE_DRAW_ALREADY_OPEN", "a recharge draw round is already open")
	ErrWelfareDrawCancelSettled = infraerrors.Conflict("WELFARE_DRAW_CANCEL_SETTLED", "this round has already been settled")
	ErrWelfareDrawInvalid       = infraerrors.BadRequest("WELFARE_DRAW_INVALID", "invalid recharge draw parameters")
)

type WelfareRechargeDrawParams struct {
	Capacity              int      `json:"capacity"`
	WinnerCount           int      `json:"winner_count"`
	RewardAmount          float64  `json:"reward_amount"`
	MinimumNetRecharge    float64  `json:"minimum_net_recharge"`
	MinimumYesterdaySpend *float64 `json:"minimum_yesterday_spend,omitempty"`
}

func (p WelfareRechargeDrawParams) valid() bool {
	if p.MinimumYesterdaySpend != nil {
		a := *p.MinimumYesterdaySpend
		if !(a > 0 && a <= WelfareRechargeDrawMaximum && a == math.Round(a*100)/100) {
			return false
		}
	}
	return p.Capacity >= 1 && p.Capacity <= 1000 && p.WinnerCount >= 1 && p.WinnerCount <= p.Capacity &&
		p.RewardAmount > 0 && p.RewardAmount <= 10000 && p.RewardAmount == math.Round(p.RewardAmount*100)/100 &&
		p.MinimumNetRecharge > 0 && p.MinimumNetRecharge <= WelfareRechargeDrawMaximum &&
		p.MinimumNetRecharge == math.Round(p.MinimumNetRecharge*100)/100
}

type WelfareRechargeDrawRound struct {
	WelfareRechargeDrawParams
	ID          int64      `json:"id"`
	JoinedCount int        `json:"joined_count"`
	OpenedAt    time.Time  `json:"opened_at"`
	SettledAt   *time.Time `json:"settled_at,omitempty"`
	CanceledAt  *time.Time `json:"canceled_at,omitempty"`
	CanceledBy  *int64     `json:"canceled_by,omitempty"`
}

type WelfareRechargeDrawEntry struct {
	RoundID            int64      `json:"round_id"`
	MinimumNetRecharge float64    `json:"minimum_net_recharge"`
	JoinedAt           time.Time  `json:"joined_at"`
	SettledAt          *time.Time `json:"settled_at,omitempty"`
	CanceledAt         *time.Time `json:"canceled_at,omitempty"`
	RewardAmount       float64    `json:"reward_amount"`
}

type WelfareRechargeDrawRecentWinner struct {
	RoundID      int64   `json:"round_id"`
	RewardAmount float64 `json:"reward_amount"`
	DisplayName  string  `json:"display_name,omitempty"`
}

func DrawWinnerDisplayName(username, email string) string {
	name := strings.TrimSpace(username)
	if name != "" && !strings.Contains(name, "@") {
		return name
	}
	// A username can itself be an email. Never publish it verbatim.
	if name == "" {
		name = strings.TrimSpace(email)
	}
	local, domain, ok := strings.Cut(name, "@")
	if !ok || local == "" || domain == "" || strings.ContainsAny(domain, "@ \t\r\n") {
		return ""
	}
	chars := []rune(local)
	masked := "***"
	if len(chars) > 1 {
		masked = string(chars[0]) + masked
	}
	if len(chars) > 2 {
		masked += string(chars[len(chars)-1])
	}
	return masked + "@" + domain
}

type WelfareRechargeDrawView struct {
	YesterdaySpend         *string                           `json:"yesterday_spend,omitempty"`
	YesterdaySpendEligible *bool                             `json:"yesterday_spend_eligible,omitempty"`
	RechargeEligible       bool                              `json:"recharge_eligible"`
	RecentWinners          []WelfareRechargeDrawRecentWinner `json:"recent_winners"`
	MyWins                 []WelfareRechargeDrawEntry        `json:"my_wins"`
	ParticipationCount     int64                             `json:"participation_count"`
	WinCount               int64                             `json:"win_count"`
	Minimum                float64                           `json:"minimum,omitempty"`
	NetRecharge            float64                           `json:"net_recharge"`
	Eligible               bool                              `json:"eligible"`
	Round                  *WelfareRechargeDrawRound         `json:"round,omitempty"`
	Entry                  *WelfareRechargeDrawEntry         `json:"entry,omitempty"`
	History                []WelfareRechargeDrawEntry        `json:"history"`
}

type welfareRechargeDrawRepository interface {
	RechargeDrawYesterdaySpend(context.Context, int64, time.Time, time.Time, float64) (string, bool, error)
	RechargeDrawQualification(context.Context, int64, float64) (float64, bool, error)
	RechargeDrawRounds(context.Context, int, bool) ([]WelfareRechargeDrawRound, error)
	CountRechargeDrawEntries(context.Context, int64) (int, error)
	MarkRechargeDrawCanceled(context.Context, int64, int64, time.Time) error
	RechargeDrawHistory(context.Context, int64, int) ([]WelfareRechargeDrawEntry, error)
	RechargeDrawMyWins(context.Context, int64, int) ([]WelfareRechargeDrawEntry, error)
	RechargeDrawCounts(context.Context, int64) (int64, int64, error)
	RechargeDrawRecentWinners(context.Context, int) ([]WelfareRechargeDrawRecentWinner, error)
	LockRechargeDrawEnabled(context.Context) (bool, error)
	LockRechargeDrawRound(context.Context, int64) (*WelfareRechargeDrawRound, error)
	GetRechargeDrawEntry(context.Context, int64, int64) (*WelfareRechargeDrawEntry, error)
	InsertRechargeDrawRound(context.Context, int64, WelfareRechargeDrawParams) (*WelfareRechargeDrawRound, error)
	InsertRechargeDrawEntry(context.Context, int64, int64) error
	ListRechargeDrawEntrantIDs(context.Context, int64) ([]int64, error)
	SetRechargeDrawReward(context.Context, int64, int64, int64) error
	SettleRechargeDrawRound(context.Context, int64, time.Time) error
}

func (s *WelfareService) rechargeDrawRepo() (welfareRechargeDrawRepository, error) {
	repo, ok := s.repo.(welfareRechargeDrawRepository)
	if !ok {
		return nil, errors.New("recharge draw repository is not configured")
	}
	return repo, nil
}

func (s *WelfareService) buildRechargeDrawView(ctx context.Context, userID int64) (*WelfareRechargeDrawView, error) {
	repo, err := s.rechargeDrawRepo()
	if err != nil {
		return nil, err
	}
	view := &WelfareRechargeDrawView{}
	rounds, err := repo.RechargeDrawRounds(ctx, 1, false)
	if err != nil {
		return nil, err
	}
	if len(rounds) > 0 {
		view.Round = &rounds[0]
		view.Minimum = view.Round.MinimumNetRecharge
		view.NetRecharge, view.Eligible, err = repo.RechargeDrawQualification(ctx, userID, view.Minimum)
		if err != nil {
			return nil, err
		}
		view.RechargeEligible = view.Eligible
		if minimum := view.Round.MinimumYesterdaySpend; minimum != nil {
			start, end := rechargeDrawYesterday(s.nowTime())
			spent, passed, spendErr := repo.RechargeDrawYesterdaySpend(ctx, userID, start, end, *minimum)
			if spendErr != nil {
				return nil, spendErr
			}
			view.YesterdaySpend, view.YesterdaySpendEligible = &spent, &passed
			view.Eligible = view.Eligible && passed
		}
		view.Entry, err = repo.GetRechargeDrawEntry(ctx, rounds[0].ID, userID)
		if err != nil {
			return nil, err
		}
	}
	view.History, err = repo.RechargeDrawHistory(ctx, userID, 10)
	if err != nil {
		return nil, err
	}
	view.MyWins, err = repo.RechargeDrawMyWins(ctx, userID, 10)
	if err != nil {
		return nil, err
	}
	view.ParticipationCount, view.WinCount, err = repo.RechargeDrawCounts(ctx, userID)
	if err != nil {
		return nil, err
	}
	view.RecentWinners, err = repo.RechargeDrawRecentWinners(ctx, 6)
	return view, err
}

func (s *WelfareService) ListRechargeDrawRounds(ctx context.Context) ([]WelfareRechargeDrawRound, error) {
	repo, err := s.rechargeDrawRepo()
	if err != nil {
		return nil, err
	}
	return repo.RechargeDrawRounds(ctx, 20, true)
}

// The HTTP operation owns the Ent transaction so that caches are invalidated
// only after an actual commit. Never join an outer transaction or fall back to SQL autocommit.
func (s *WelfareService) withRechargeDrawTx(ctx context.Context, fn func(context.Context) error) error {
	if s.entClient == nil || dbent.TxFromContext(ctx) != nil {
		return errors.New("recharge draw requires its own Ent transaction")
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(dbent.NewTxContext(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *WelfareService) OpenRechargeDrawRound(ctx context.Context, adminID int64, params WelfareRechargeDrawParams) (round *WelfareRechargeDrawRound, err error) {
	if adminID <= 0 || !params.valid() {
		return nil, ErrWelfareDrawInvalid
	}
	repo, err := s.rechargeDrawRepo()
	if err != nil {
		return nil, err
	}
	err = s.withRechargeDrawTx(ctx, func(ctx context.Context) error {
		enabled, err := repo.LockRechargeDrawEnabled(ctx)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrWelfareDrawDisabled
		}
		round, err = repo.InsertRechargeDrawRound(ctx, adminID, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	return round, nil
}

// CancelRechargeDrawRound shares the row lock with signup. Check the entry
// table in a separate statement after taking the lock to observe a prior signup.
func (s *WelfareService) CancelRechargeDrawRound(ctx context.Context, adminID, roundID int64) (*WelfareRechargeDrawRound, error) {
	if adminID <= 0 || roundID <= 0 {
		return nil, ErrWelfareDrawInvalid
	}
	repo, err := s.rechargeDrawRepo()
	if err != nil {
		return nil, err
	}
	var round *WelfareRechargeDrawRound
	err = s.withRechargeDrawTx(ctx, func(ctx context.Context) error {
		var err error
		round, err = repo.LockRechargeDrawRound(ctx, roundID)
		if err != nil {
			return err
		}
		if round.SettledAt != nil {
			return ErrWelfareDrawCancelSettled
		}
		round.JoinedCount, err = repo.CountRechargeDrawEntries(ctx, roundID)
		if err != nil || round.CanceledAt != nil {
			return err
		}
		now := s.nowTime().Truncate(time.Microsecond)
		if err := repo.MarkRechargeDrawCanceled(ctx, roundID, adminID, now); err != nil {
			return err
		}
		round.CanceledAt, round.CanceledBy = &now, &adminID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return round, nil
}

func rechargeDrawYesterday(now time.Time) (time.Time, time.Time) {
	end := timezone.StartOfDay(now)
	return end.AddDate(0, 0, -1), end
}

func (s *WelfareService) JoinRechargeDrawRound(ctx context.Context, userID, roundID int64) (*WelfareRechargeDrawEntry, error) {
	if userID <= 0 || roundID <= 0 {
		return nil, ErrWelfareDrawInvalid
	}
	repo, err := s.rechargeDrawRepo()
	if err != nil {
		return nil, err
	}
	var entry *WelfareRechargeDrawEntry
	var winners []int64
	err = s.withRechargeDrawTx(ctx, func(ctx context.Context) error {
		round, err := repo.LockRechargeDrawRound(ctx, roundID)
		if err != nil {
			return err
		}
		entry, err = repo.GetRechargeDrawEntry(ctx, roundID, userID)
		if err != nil || entry != nil {
			return err
		}
		enabled, err := repo.LockRechargeDrawEnabled(ctx)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrWelfareDrawDisabled
		}
		if round.SettledAt != nil || round.CanceledAt != nil {
			return ErrWelfareDrawClosed
		}
		_, eligible, err := repo.RechargeDrawQualification(ctx, userID, round.MinimumNetRecharge)
		if err != nil {
			return err
		}
		if !eligible {
			minimum := strconv.FormatFloat(round.MinimumNetRecharge, 'f', -1, 64)
			return infraerrors.Forbidden("WELFARE_DRAW_INELIGIBLE", "at least "+minimum+" points of net historical recharge are required").
				WithMetadata(map[string]string{"minimum_net_recharge": minimum, "round_id": strconv.FormatInt(roundID, 10)})
		}
		now := s.nowTime()
		if minimum := round.MinimumYesterdaySpend; minimum != nil {
			start, end := rechargeDrawYesterday(now)
			spent, passed, err := repo.RechargeDrawYesterdaySpend(ctx, userID, start, end, *minimum)
			if err != nil {
				return err
			}
			if !passed {
				limit := strconv.FormatFloat(*minimum, 'f', -1, 64)
				return infraerrors.Forbidden("WELFARE_DRAW_SPEND_INELIGIBLE", "yesterday's balance spend must exceed "+limit+" points").WithMetadata(map[string]string{"minimum_yesterday_spend": limit, "yesterday_spend": spent})
			}
		}
		if err := repo.InsertRechargeDrawEntry(ctx, roundID, userID); err != nil {
			return err
		}
		entrants, err := repo.ListRechargeDrawEntrantIDs(ctx, roundID)
		if err != nil {
			return err
		}
		if len(entrants) > round.Capacity {
			return ErrWelfareDrawClosed
		}
		if len(entrants) == round.Capacity {
			winners, err = pickRechargeDrawWinners(entrants, round.WinnerCount)
			if err != nil {
				return err
			}
			// Stable lock ordering for balance updates, irrespective of draw order.
			slices.Sort(winners)
			now = now.UTC()
			for _, winnerID := range winners {
				if err := s.grantRechargeDrawReward(ctx, repo, round, winnerID, now); err != nil {
					return err
				}
			}
			if err := repo.SettleRechargeDrawRound(ctx, roundID, now); err != nil {
				return err
			}
		}
		entry, err = repo.GetRechargeDrawEntry(ctx, roundID, userID)
		if err == nil && entry == nil {
			return errors.New("recharge draw entry was not persisted")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, winnerID := range winners {
		s.invalidateBalanceCaches(cacheCtx, winnerID)
	}
	return entry, nil
}

func pickRechargeDrawWinners(entrants []int64, count int) ([]int64, error) {
	if count < 1 || count > len(entrants) {
		return nil, ErrWelfareDrawInvalid
	}
	for i := 0; i < count; i++ {
		offset, err := rand.Int(rand.Reader, big.NewInt(int64(len(entrants)-i)))
		if err != nil {
			return nil, fmt.Errorf("choose recharge draw winner: %w", err)
		}
		j := i + int(offset.Int64())
		entrants[i], entrants[j] = entrants[j], entrants[i]
	}
	return entrants[:count], nil
}

func (s *WelfareService) grantRechargeDrawReward(ctx context.Context, repo welfareRechargeDrawRepository, round *WelfareRechargeDrawRound, userID int64, now time.Time) error {
	balanceRepo, ok := s.userRepo.(welfareBalanceGrantRepository)
	if !ok || s.redeemRepo == nil {
		return errors.New("recharge draw reward repositories are not configured")
	}
	audit := &RedeemCode{
		Code:   "wd-" + strconv.FormatInt(round.ID, 36) + "-" + strconv.FormatInt(userID, 36),
		Type:   welfareRechargeDrawRewardType,
		Value:  round.RewardAmount,
		Status: StatusUsed,
		UsedBy: &userID,
		UsedAt: &now,
		Notes:  fmt.Sprintf("welfare recharge draw round %d", round.ID),
	}
	if err := s.redeemRepo.Create(ctx, audit); err != nil {
		return fmt.Errorf("create recharge draw reward audit: %w", err)
	}
	if err := balanceRepo.AddBalance(ctx, userID, round.RewardAmount); err != nil {
		return fmt.Errorf("grant recharge draw balance: %w", err)
	}
	return repo.SetRechargeDrawReward(ctx, round.ID, userID, audit.ID)
}
