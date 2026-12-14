package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Requires a new, task-owned PostgreSQL database. Do not point this test at a shared database.
func TestWelfareRechargeDrawPostgres(t *testing.T) {
	dsn := os.Getenv("WELFARE_DRAW_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("WELFARE_DRAW_TEST_POSTGRES_DSN not set; requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, ApplyMigrations(ctx, db))
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := &welfareRepository{client: client, sql: db}
	settings := NewSettingRepository(client)
	svc := service.NewWelfareService(repo, NewUserRepository(client, db), NewRedeemCodeRepository(client), settings, client, nil, nil)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	user := func(i int) int64 {
		t.Helper()
		u, err := client.User.Create().SetEmail(fmt.Sprintf("welfare-draw-%d@example.test", i)).SetPasswordHash("test-hash").SetBalance(1).SetTotalRecharged(2).Save(ctx)
		require.NoError(t, err)
		return u.ID
	}
	order := func(id int64, amount, pay, refund float64, confirmed, fulfilled bool, kind string) {
		t.Helper()
		exec(`INSERT INTO payment_orders (user_id,amount,pay_amount,refund_amount,refund_at,completed_at,order_type,expires_at)
		VALUES ($1,$2,$3,$4,CASE WHEN $5 THEN NOW() END,CASE WHEN $6 THEN NOW() END,$7,NOW())`, id, amount, pay, refund, confirmed, fulfilled, kind)
	}
	const n = 63
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = user(i)
	}
	order(ids[0], 499.99, 499.99, 0, false, true, "balance")
	order(ids[0], 100, 100, 0, false, false, "balance")
	order(ids[0], 100, 100, 0, false, true, "subscription")
	order(ids[0], 100, 100, 150, true, true, "balance")
	total, eligible, err := repo.RechargeDrawQualification(ctx, ids[0], 500)
	require.NoError(t, err)
	require.Equal(t, 499.99, total)
	require.False(t, eligible)
	order(ids[1], 525, 475, 25, true, true, "balance")
	order(ids[1], 150, 150, 150, true, true, "balance")
	order(ids[2], 500, 490, 400, false, true, "balance")
	for i := 3; i < n; i++ {
		order(ids[i], 500, 500, 0, false, true, "balance")
	}
	for _, id := range ids[1:] {
		total, eligible, err := repo.RechargeDrawQualification(ctx, id, 500)
		require.NoError(t, err)
		require.Equal(t, float64(500), total)
		require.True(t, eligible)
	}

	params := service.WelfareRechargeDrawParams{Capacity: 60, WinnerCount: 6, RewardAmount: 5, MinimumNetRecharge: 500}
	require.NoError(t, settings.Set(ctx, service.SettingKeyWelfareEnabled, "true"))
	_, err = svc.OpenRechargeDrawRound(ctx, ids[0], params)
	require.ErrorIs(t, err, service.ErrWelfareDrawDisabled)
	require.NoError(t, settings.Set(ctx, service.SettingKeyWelfareRechargeDrawEnabled, "true"))
	round, err := svc.OpenRechargeDrawRound(ctx, ids[0], params)
	require.NoError(t, err)
	_, err = svc.OpenRechargeDrawRound(ctx, ids[0], params)
	require.ErrorIs(t, err, service.ErrWelfareDrawAlreadyOpen)
	_, err = svc.JoinRechargeDrawRound(ctx, ids[0], round.ID)
	require.ErrorIs(t, err, service.ErrWelfareDrawIneligible)

	joinConcurrent := func(users []int64, expectedAccepted int) {
		t.Helper()
		var wg sync.WaitGroup
		results := make(chan error, len(users))
		for _, id := range users {
			wg.Go(func() { _, err := svc.JoinRechargeDrawRound(ctx, id, round.ID); results <- err })
		}
		wg.Wait()
		close(results)
		accepted := 0
		for err := range results {
			if err == nil {
				accepted++
				continue
			}
			require.ErrorIs(t, err, service.ErrWelfareDrawClosed)
		}
		require.Equal(t, expectedAccepted, accepted)
	}
	joinConcurrent([]int64{ids[1], ids[1]}, 2)
	require.NoError(t, settings.Set(ctx, service.SettingKeyWelfareRechargeDrawEnabled, "false"))
	_, err = svc.JoinRechargeDrawRound(ctx, ids[2], round.ID)
	require.ErrorIs(t, err, service.ErrWelfareDrawDisabled)
	_, err = svc.JoinRechargeDrawRound(ctx, ids[1], round.ID)
	require.NoError(t, err)
	_, err = svc.OpenRechargeDrawRound(ctx, ids[0], params)
	require.ErrorIs(t, err, service.ErrWelfareDrawDisabled)
	require.NoError(t, settings.Set(ctx, service.SettingKeyWelfareRechargeDrawEnabled, "true"))
	for _, id := range ids[2:60] {
		_, err := svc.JoinRechargeDrawRound(ctx, id, round.ID)
		require.NoError(t, err)
	}

	// Fail after every balance and audit write has run, proving complete rollback.
	exec(`CREATE FUNCTION welfare_draw_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced settlement failure'; END $$`)
	exec(`CREATE TRIGGER welfare_draw_test_fail BEFORE UPDATE OF settled_at ON welfare_recharge_draw_rounds FOR EACH ROW EXECUTE FUNCTION welfare_draw_test_fail()`)
	_, err = svc.JoinRechargeDrawRound(ctx, ids[60], round.ID)
	require.ErrorContains(t, err, "forced settlement failure")
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM welfare_recharge_draw_entries WHERE round_id=$1`, round.ID).Scan(&count))
	require.Equal(t, 59, count)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM redeem_codes WHERE type='welfare_draw_reward'`).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE email LIKE 'welfare-draw-%@example.test' AND (balance<>1 OR total_recharged<>2)`).Scan(&count))
	require.Zero(t, count)
	exec(`DROP TRIGGER welfare_draw_test_fail ON welfare_recharge_draw_rounds`)
	joinConcurrent(ids[60:], 1)

	rounds, err := svc.ListRechargeDrawRounds(ctx)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	require.Equal(t, 60, rounds[0].JoinedCount)
	require.NotNil(t, rounds[0].SettledAt)
	var payout float64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*), COALESCE(sum(rc.value),0) FROM redeem_codes rc JOIN welfare_recharge_draw_entries e
		ON e.reward_redeem_code_id=rc.id JOIN users u ON u.id=e.user_id
		WHERE e.round_id=$1 AND rc.status='used' AND rc.value=5 AND rc.used_by=e.user_id AND u.balance=6 AND u.total_recharged=2`, round.ID).Scan(&count, &payout))
	require.Equal(t, 6, count)
	require.Equal(t, float64(30), payout)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM redeem_codes WHERE type='welfare_draw_reward'`).Scan(&count))
	require.Equal(t, 6, count)

	second, err := svc.OpenRechargeDrawRound(ctx, ids[0], params)
	require.NoError(t, err)
	require.NotEqual(t, round.ID, second.ID)
	entry, err := svc.JoinRechargeDrawRound(ctx, ids[1], round.ID)
	require.NoError(t, err)
	require.Equal(t, round.ID, entry.RoundID)
	require.NotNil(t, entry.SettledAt)
	_, err = svc.JoinRechargeDrawRound(ctx, ids[0], round.ID)
	require.True(t, errors.Is(err, service.ErrWelfareDrawClosed))

	// Finish the second round and exercise distinct consecutive thresholds.
	exec(`UPDATE welfare_recharge_draw_rounds SET settled_at=NOW() WHERE id=$1`, second.ID)
	below, at, high := user(n), user(n+1), user(n+2)
	order(below, 299.99, 299.99, 0, false, true, "balance")
	order(at, 300, 300, 0, false, true, "balance")
	order(high, 800, 800, 0, false, true, "balance")
	small := service.WelfareRechargeDrawParams{Capacity: 1, WinnerCount: 1, RewardAmount: 5, MinimumNetRecharge: 300}
	a, err := svc.OpenRechargeDrawRound(ctx, ids[0], small)
	require.NoError(t, err)
	_, err = svc.JoinRechargeDrawRound(ctx, below, a.ID)
	require.ErrorIs(t, err, service.ErrWelfareDrawIneligible)
	require.ErrorContains(t, err, "at least 300 points")
	entry, err = svc.JoinRechargeDrawRound(ctx, at, a.ID)
	require.NoError(t, err)
	require.Equal(t, float64(300), entry.MinimumNetRecharge)
	small.MinimumNetRecharge = 800
	b, err := svc.OpenRechargeDrawRound(ctx, ids[0], small)
	require.NoError(t, err)
	require.Equal(t, float64(800), b.MinimumNetRecharge)
	_, err = svc.JoinRechargeDrawRound(ctx, at, b.ID)
	require.ErrorIs(t, err, service.ErrWelfareDrawIneligible)
	require.ErrorContains(t, err, "at least 800 points")
	entry, err = svc.JoinRechargeDrawRound(ctx, at, a.ID)
	require.NoError(t, err)
	require.Equal(t, float64(300), entry.MinimumNetRecharge)
	history, err := repo.RechargeDrawHistory(ctx, at, 10)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, float64(300), history[0].MinimumNetRecharge)
	entry, err = svc.JoinRechargeDrawRound(ctx, high, b.ID)
	require.NoError(t, err)
	require.Equal(t, float64(800), entry.MinimumNetRecharge)

	// The winner must remain visible after more than ten newer losing rounds.
	for range 11 {
		var id int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO welfare_recharge_draw_rounds
			(capacity,winner_count,reward_amount,opened_by,settled_at) VALUES (2,1,5,$1,clock_timestamp()) RETURNING id`, ids[0]).Scan(&id))
		exec(`INSERT INTO welfare_recharge_draw_entries (round_id,user_id) VALUES ($1,$2)`, id, at)
	}
	participated, wins, err := repo.RechargeDrawCounts(ctx, at)
	require.NoError(t, err)
	require.Equal(t, int64(12), participated)
	require.Equal(t, int64(1), wins)
	myWins, err := repo.RechargeDrawMyWins(ctx, at, 10)
	require.NoError(t, err)
	require.Len(t, myWins, 1)
	require.Equal(t, a.ID, myWins[0].RoundID)
	exec(`UPDATE users SET username='小星星' WHERE id=$1`, high)
	exec(`UPDATE users SET username='', email='alice@example.test' WHERE id=$1`, at)
	recent, err := repo.RechargeDrawRecentWinners(ctx, 6)
	require.NoError(t, err)
	require.Len(t, recent, 6)
	require.Equal(t, "小星星", recent[0].DisplayName)
	require.Equal(t, "a***e@example.test", recent[1].DisplayName)
	require.Equal(t, b.ID, recent[0].RoundID)
	require.Equal(t, float64(5), recent[0].RewardAmount)

	// Exercise the lifetime overview and real balance settlement of both check-ins.
	require.NoError(t, settings.SetMultiple(ctx, map[string]string{
		service.SettingKeyWelfareDailyCheckinEnabled:            "true",
		service.SettingKeyWelfareDailyCheckinMinAccountAgeHours: "0",
		service.SettingKeyWelfareDailyCheckinRewardMin:          "5",
		service.SettingKeyWelfareDailyCheckinRewardMax:          "5",
		service.SettingKeyWelfareDailyCheckinMilestone7Amount:   "7",
	}))
	// Seed prior days in the welfare calendar, not the database session's timezone.
	today := timezone.Today()
	date := today.Format("2006-01-02")
	exec(`INSERT INTO welfare_daily_checkins (checkin_date,reward_month,user_id,amount)
		SELECT $2::date - n, to_char($2::date,'YYYY-MM'), $1, 1 FROM generate_series(1, LEAST(6, EXTRACT(DAY FROM $2::date)::int - 1)) n`, at, date)
	exec(`CREATE FUNCTION welfare_checkin_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced check-in attachment failure'; END $$`)
	exec(`CREATE TRIGGER welfare_checkin_test_fail BEFORE UPDATE OF reward_medium ON welfare_daily_checkins FOR EACH ROW EXECUTE FUNCTION welfare_checkin_test_fail()`)
	_, err = svc.ClaimDailyCheckin(ctx, at)
	require.ErrorContains(t, err, "forced check-in attachment failure")
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM welfare_daily_checkins WHERE user_id=$1 AND checkin_date=$2::date`, at, date).Scan(&count))
	require.Zero(t, count)
	exec(`DROP TRIGGER welfare_checkin_test_fail ON welfare_daily_checkins`)
	_, err = svc.ClaimDailyCheckin(ctx, at)
	require.NoError(t, err)
	_, err = svc.ClaimDailyCheckin(ctx, at)
	require.ErrorIs(t, err, service.ErrWelfareDailyCheckinAlreadyClaimed)
	if today.Day() >= 7 {
		_, err = svc.ClaimDailyCheckinMilestone(ctx, at, 7)
		require.NoError(t, err)
		_, err = svc.ClaimDailyCheckinMilestone(ctx, at, 7)
		require.ErrorIs(t, err, service.ErrWelfareCheckinMilestoneAlreadyClaimed)
	}
	want := float64(10)
	if today.Day() >= 7 {
		want += 7
	}
	// Historical linked balance credits are counted; old vouchers and ambiguous post-cutover audits are not.
	for i, status := range []string{"", "active", "depleted", "expired", "unknown"} {
		var auditID, claimID int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO redeem_codes(code,type,value,status,used_by,used_at)
			VALUES($1,$2,5,'used',$3,CASE WHEN $4='unknown' THEN NOW() ELSE '2000-01-01'::timestamptz END) RETURNING id`,
			fmt.Sprintf("historical-checkin-%d", i), service.RedeemTypeDailyCheckin, at, status).Scan(&auditID))
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO welfare_daily_checkins(checkin_date,reward_month,user_id,amount,redeem_code_id,created_at)
			VALUES('2000-01-01'::date+$1::int,'2000-01',$2,5,$3,'2000-01-01') RETURNING id`, i, at, auditID).Scan(&claimID))
		if status != "" && status != "unknown" {
			exec(`INSERT INTO welfare_vouchers(user_id,source_type,source_id,amount,remaining_amount,status) VALUES($1,$2,$3,5,0,$4)`, at, service.RedeemTypeDailyCheckin, claimID, status)
		}
	}
	overview, err := svc.GetOverview(ctx, at)
	require.NoError(t, err)
	require.Equal(t, want+5, overview.LifetimeRewardPoints)
	u, err := client.User.Get(ctx, at)
	require.NoError(t, err)
	require.Equal(t, want+1, u.Balance)
	require.Equal(t, float64(2), u.TotalRecharged)
	exec(`UPDATE users SET balance=0 WHERE id=$1`, at)
	total, err = repo.LifetimeWelfareRewardPoints(ctx, at)
	require.NoError(t, err)
	require.Equal(t, want+5, total)
	total, err = repo.LifetimeWelfareRewardPoints(ctx, below)
	require.NoError(t, err)
	require.Zero(t, total)

	t.Run("yesterday actual balance spend", func(t *testing.T) {
		exec := func(query string, args ...any) {
			t.Helper()
			_, err := db.ExecContext(ctx, query, args...)
			require.NoError(t, err)
		}
		var account, key, otherKey int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO accounts(name,platform,type) VALUES('draw-fixture','openai','apikey') RETURNING id`).Scan(&account))
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO api_keys(user_id,key,name) VALUES($1,'draw-fixture-key','draw') RETURNING id`, high).Scan(&key))
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO api_keys(user_id,key,name) VALUES($1,'draw-fixture-other','draw') RETURNING id`, at).Scan(&otherKey))
		end := timezone.StartOfDay(time.Now())
		start := end.AddDate(0, 0, -1)
		log := func(uid, apiKey int64, request, status string, kind int, created time.Time) int64 {
			t.Helper()
			var id int64
			require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,model,billing_status,billing_type,created_at,actual_cost)
			VALUES($1,$2,$3,$4,'fixture',$5,$6,$7,999) RETURNING id`, uid, apiKey, account, request, status, kind, created).Scan(&id))
			return id
		}
		ledger := func(uid, apiKey, id int64, charge, amount string, kind int, applied bool) {
			t.Helper()
			exec(`INSERT INTO billing_usage_entries(usage_log_id,ledger_key,user_id,api_key_id,delta_usd,billing_type,applied)
			VALUES($1,$2,$3,$4,$5,$6,$7)`, id, charge, uid, apiKey, amount, kind, applied)
		}
		outbox := func(id int64, request, status, fields string) {
			t.Helper()
			exec(`INSERT INTO usage_billing_settlement_outbox(usage_log_id,request_id,api_key_id,status,payload) VALUES($1,$2,$3,$4,$5::jsonb)`, id, request, key, status, fields)
		}
		command := func(request, balance, prepaid string, kind int) string {
			return fmt.Sprintf(`{"RequestID":%q,"UserID":%d,"APIKeyID":%d,"BillingType":%d,"BalanceCost":%s,"PrepaidBalanceCost":%s,"SubscriptionCost":0}`, request, high, key, kind, balance, prepaid)
		}
		check := func(want string, eligible bool) {
			t.Helper()
			got, passed, err := repo.RechargeDrawYesterdaySpend(ctx, high, start, end, 10)
			require.NoError(t, err)
			require.Equal(t, want, got)
			require.Equal(t, eligible, passed)
		}
		for _, f := range []struct {
			name, status string
			kind         int
			created      time.Time
			applied      bool
		}{
			{"before", "applied", 0, start.Add(-time.Microsecond), true},
			{"end", "applied", 0, end, true},
			{"pending", "pending", 0, start, true},
			{"failed", "failed", 0, start, true},
			{"unapplied", "applied", 0, start, false},
			{"subscription", "applied", 1, start, true},
			{"trial", "applied", 2, start, true},
		} {
			ledger(high, key, log(high, key, f.name, f.status, f.kind, f.created), f.name, "100", f.kind, f.applied)
		}
		ledger(at, otherKey, log(at, otherKey, "other", "applied", 0, start), "other", "100", 0, true)
		waiting := log(high, key, "waiting", "applied", 0, start)
		ledger(high, key, waiting, "waiting", "100", 0, true)
		outbox(waiting, "waiting", "pending", command("waiting", "100", "0", 0))
		unproved := log(high, key, "unproved", "applied", 0, start)
		ledger(high, key, unproved, "unproved", "100", 0, true)
		outbox(unproved, "unproved", "applied", command("unproved", "50", "0", 0))
		check("0", false)

		mixed := log(high, key, "mixed", "applied", 0, start)
		exec(`INSERT INTO billing_usage_entries (id,usage_log_id,ledger_key,user_id,api_key_id,delta_usd,billing_type)
		SELECT id,$1,'legacy:'||id,$2,$3,8,0 FROM nextval('billing_usage_entries_id_seq') id`, mixed, high, key)
		for i, amount := range []string{"3", "2"} {
			var voucher int64
			require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO welfare_vouchers(user_id,source_type,source_id,amount,remaining_amount) VALUES($1,'draw-fixture',$2,$3,0) RETURNING id`, high, i, amount).Scan(&voucher))
			exec(`INSERT INTO welfare_voucher_deductions(user_id,voucher_id,operation_type,operation_key,amount,refunded_amount) VALUES($1,$2,'usage_billing',$3,$4,1)`, high, voucher, fmt.Sprintf("mixed:%d", key), amount)
		}
		check("5", false)
		trial := log(high, key, "trial-paid", "applied", 2, start)
		ledger(high, key, trial, "trial-paid", "100", 0, true)
		ledger(high, key, trial, "trial-paid:trial-overage", "2", 0, true)
		outbox(trial, "trial-paid", "applied", fmt.Sprintf(`{"primary":%s,"overage":%s}`, command("trial-paid", "0", "0", 2), command("trial-paid:trial-overage", "2", "0", 0)))
		check("7", false)
		for _, f := range []struct{ task, status, refund string }{{"paid", "charged", "0"}, {"held", "pending", "0"}, {"refunded", "refunded", "3"}} {
			request := "video_task:" + f.task
			id := log(high, key, request, "applied", 0, start)
			ledger(high, key, id, request, "3", 0, true)
			outbox(id, request, "applied", command(request, "0", "3", 0))
			exec(`INSERT INTO openai_video_tasks(task_id,user_id,api_key_id,account_id,model,billing_status,reserved_cost,refunded_cost,usage_log_id)
			VALUES($1,$2,$3,$4,'fixture',$5,3,$6,CASE WHEN $5::varchar='charged' THEN NULL ELSE $7::bigint END)`, f.task, high, key, account, f.status, f.refund, id)
		}
		check("10", false)
		minimum := float64(10)
		small.MinimumYesterdaySpend = &minimum
		spendRound, err := svc.OpenRechargeDrawRound(ctx, ids[0], small)
		require.NoError(t, err)
		require.Equal(t, &minimum, spendRound.MinimumYesterdaySpend)
		readOverview := func(want string, eligible bool) {
			t.Helper()
			result, err := svc.GetOverview(ctx, high)
			require.NoError(t, err)
			require.Equal(t, &want, result.RechargeDraw.YesterdaySpend)
			require.True(t, result.RechargeDraw.RechargeEligible)
			require.Equal(t, &eligible, result.RechargeDraw.YesterdaySpendEligible)
			require.Equal(t, eligible, result.RechargeDraw.Eligible)
		}
		readOverview("10", false)
		_, err = svc.JoinRechargeDrawRound(ctx, high, spendRound.ID)
		require.ErrorContains(t, err, "WELFARE_DRAW_SPEND_INELIGIBLE")
		tiny := log(high, key, "tiny", "applied", 0, end.Add(-time.Microsecond))
		ledger(high, key, tiny, "tiny", "0.00000001", 0, true)
		outbox(tiny, "tiny", "applied", command("tiny", "0.00000001", "0", 0))
		check("10.00000001", true)
		readOverview("10.00000001", true)
		joined, err := svc.JoinRechargeDrawRound(ctx, high, spendRound.ID)
		require.NoError(t, err)
		require.NotNil(t, joined.SettledAt)
		exec(`UPDATE usage_logs SET created_at=$1 WHERE user_id=$2`, end, high)
		check("0", false)
		retry, err := svc.JoinRechargeDrawRound(ctx, high, spendRound.ID)
		require.NoError(t, err)
		require.Equal(t, joined, retry)
	})

	t.Run("cancel empty rounds", func(t *testing.T) {
		params := service.WelfareRechargeDrawParams{Capacity: 2, WinnerCount: 1, RewardAmount: 5, MinimumNetRecharge: 300}
		var rewardsBefore, rewardsAfter int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM redeem_codes WHERE type='welfare_draw_reward'`).Scan(&rewardsBefore))
		balanceBefore, err := client.User.Get(ctx, high)
		require.NoError(t, err)
		open, err := svc.OpenRechargeDrawRound(ctx, ids[0], params)
		require.NoError(t, err)
		require.Nil(t, open.CanceledAt)
		_, err = svc.OpenRechargeDrawRound(ctx, ids[0], params)
		require.ErrorIs(t, err, service.ErrWelfareDrawAlreadyOpen)
		require.NoError(t, settings.Set(ctx, service.SettingKeyWelfareRechargeDrawEnabled, "false"))
		canceled, err := svc.CancelRechargeDrawRound(ctx, ids[0], open.ID)
		require.NoError(t, err)
		require.NotNil(t, canceled.CanceledAt)
		require.Equal(t, &ids[0], canceled.CanceledBy)
		require.Nil(t, canceled.SettledAt)
		retry, err := svc.CancelRechargeDrawRound(ctx, ids[1], open.ID)
		require.NoError(t, err)
		require.True(t, canceled.CanceledAt.Equal(*retry.CanceledAt))
		require.Equal(t, canceled.CanceledBy, retry.CanceledBy)
		_, err = svc.OpenRechargeDrawRound(ctx, ids[0], params)
		require.ErrorIs(t, err, service.ErrWelfareDrawDisabled)
		require.NoError(t, settings.Set(ctx, service.SettingKeyWelfareRechargeDrawEnabled, "true"))
		rounds, err := svc.ListRechargeDrawRounds(ctx)
		require.NoError(t, err)
		require.Equal(t, open.ID, rounds[0].ID)
		view, err := svc.GetOverview(ctx, high)
		require.NoError(t, err)
		require.NotEqual(t, open.ID, view.RechargeDraw.Round.ID)
		_, err = svc.CancelRechargeDrawRound(ctx, ids[0], view.RechargeDraw.Round.ID)
		require.ErrorIs(t, err, service.ErrWelfareDrawCancelSettled)
		newRound, err := svc.OpenRechargeDrawRound(ctx, ids[0], params)
		require.NoError(t, err)
		_, err = svc.JoinRechargeDrawRound(ctx, high, open.ID)
		require.ErrorIs(t, err, service.ErrWelfareDrawClosed)
		_, err = svc.JoinRechargeDrawRound(ctx, high, newRound.ID)
		require.NoError(t, err)
		beforeCancel, err := svc.GetOverview(ctx, high)
		require.NoError(t, err)
		populated, err := svc.CancelRechargeDrawRound(ctx, ids[0], newRound.ID)
		require.NoError(t, err)
		require.Equal(t, 1, populated.JoinedCount)
		require.NotNil(t, populated.CanceledAt)
		populatedRetry, err := svc.CancelRechargeDrawRound(ctx, ids[1], newRound.ID)
		require.NoError(t, err)
		require.Equal(t, 1, populatedRetry.JoinedCount)
		require.True(t, populated.CanceledAt.Equal(*populatedRetry.CanceledAt))
		require.Equal(t, populated.CanceledBy, populatedRetry.CanceledBy)
		oldEntry, err := svc.JoinRechargeDrawRound(ctx, high, newRound.ID)
		require.NoError(t, err)
		require.Equal(t, newRound.ID, oldEntry.RoundID)
		require.True(t, populated.CanceledAt.Equal(*oldEntry.CanceledAt))
		require.Zero(t, oldEntry.RewardAmount)
		_, err = svc.JoinRechargeDrawRound(ctx, at, newRound.ID)
		require.ErrorIs(t, err, service.ErrWelfareDrawClosed)
		afterCancel, err := svc.GetOverview(ctx, high)
		require.NoError(t, err)
		require.NotEqual(t, newRound.ID, afterCancel.RechargeDraw.Round.ID)
		require.Equal(t, beforeCancel.RechargeDraw.ParticipationCount, afterCancel.RechargeDraw.ParticipationCount)
		require.Equal(t, beforeCancel.RechargeDraw.WinCount, afterCancel.RechargeDraw.WinCount)
		require.Equal(t, beforeCancel.RechargeDraw.MyWins, afterCancel.RechargeDraw.MyWins)
		require.Equal(t, *oldEntry, afterCancel.RechargeDraw.History[0])
		rounds, err = svc.ListRechargeDrawRounds(ctx)
		require.NoError(t, err)
		require.Equal(t, newRound.ID, rounds[0].ID)
		require.Equal(t, 1, rounds[0].JoinedCount)
		require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM redeem_codes WHERE type='welfare_draw_reward'`).Scan(&rewardsAfter))
		require.Equal(t, rewardsBefore, rewardsAfter)
		balanceAfter, err := client.User.Get(ctx, high)
		require.NoError(t, err)
		require.Equal(t, balanceBefore.Balance, balanceAfter.Balance)
	})
}
