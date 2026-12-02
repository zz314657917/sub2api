package repository

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Accept a binary directory only. No production or pre-existing test DSN is used.
func apimartDisposableDB(t *testing.T) *sql.DB {
	t.Helper()
	bin := os.Getenv("V2_TEST_POSTGRES_BIN")
	if bin == "" {
		t.Skip("set V2_TEST_POSTGRES_BIN for a fresh local cluster")
	}
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	run := func(name string, args ...string) {
		t.Helper()
		f, err := os.CreateTemp(dir, name+"*.log")
		require.NoError(t, err)
		cmd := exec.Command(filepath.Join(bin, name), args...)
		cmd.Stdout = f
		cmd.Stderr = f
		err = cmd.Run()
		_ = f.Close()
		if err != nil {
			out, _ := os.ReadFile(f.Name())
			t.Fatalf("%s: %v: %s", name, err, out)
		}
	}
	run("initdb", "-D", data, "-U", "postgres", "-A", "trust", "--encoding=UTF8", "--no-locale")
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := l.Addr().(*net.TCPAddr).Port
	require.NoError(t, l.Close())
	run("pg_ctl", "start", "-w", "-D", data, "-l", filepath.Join(dir, "db.log"), "-o", fmt.Sprintf("-h 127.0.0.1 -p %d", port))
	t.Cleanup(func() {
		run("pg_ctl", "stop", "-m", "fast", "-w", "-D", data)
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(port), time.Second)
		if c != nil {
			_ = c.Close()
		}
		require.Error(t, err)
		t.Logf("test PostgreSQL port %d closed", port)
	})
	db, err := sql.Open("postgres", fmt.Sprintf("host=127.0.0.1 port=%d user=postgres dbname=postgres sslmode=disable", port))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, ApplyMigrations(context.Background(), db))
	return db
}
func TestAPIMartImageRateListAndDetailPostgres(t *testing.T) {
	db := apimartDisposableDB(t)
	ctx := context.Background()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := newUsageLogRepositoryWithSQL(client, db)
	var userID, keyID, accountID, logID int64
	require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash) VALUES('rate@example.invalid','unused') RETURNING id`).Scan(&userID))
	require.NoError(t, db.QueryRow(`INSERT INTO api_keys(user_id,key,name) VALUES($1,'rate-test','rate-test') RETURNING id`, userID).Scan(&keyID))
	require.NoError(t, db.QueryRow(`INSERT INTO accounts(name,platform,type,credentials) VALUES('rate-test','openai','apikey','{"base_url":"https://api.apimart.ai/v1"}') RETURNING id`).Scan(&accountID))
	require.NoError(t, db.QueryRow(`INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,model,image_count,image_size,rate_multiplier,actual_cost) VALUES($1,$2,$3,'rate-test','gpt-image-2',1,'1K',16.8,0.42) RETURNING id`, userID, keyID, accountID).Scan(&logID))
	check := func(verified bool) {
		detail, err := repo.GetByID(ctx, logID)
		require.NoError(t, err)
		list, _, err := repo.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 10}, UsageLogFilters{UserID: userID})
		require.NoError(t, err)
		require.Len(t, list, 1)
		for _, l := range []*service.UsageLog{detail, &list[0]} {
			rate := service.CustomerUsageRateMultiplier(l)
			if verified {
				require.NotNil(t, rate)
				require.Equal(t, 2.0, *rate)
			} else {
				require.Nil(t, rate)
			}
			require.Equal(t, .42, l.ActualCost)
		}
	}
	check(true)
	_, err := db.Exec(`UPDATE accounts SET credentials='{}', updated_at=NOW()+interval '1 second' WHERE id=$1`, accountID)
	require.NoError(t, err)
	check(false)
}

func TestAPIMartActualSettlementPostgres(t *testing.T) {
	db := apimartDisposableDB(t)
	ctx := context.Background()
	repo := &usageBillingRepository{db: db}
	logs := &usageLogRepository{db: db, sql: db}
	id := func(query string, args ...any) int64 {
		t.Helper()
		var v int64
		require.NoError(t, db.QueryRow(query, args...).Scan(&v))
		return v
	}
	user := id(`INSERT INTO users(email,password_hash,balance) VALUES('actual@example.invalid','unused',100) RETURNING id`)
	key := id(`INSERT INTO api_keys(user_id,key,name) VALUES($1,'actual-test','actual-test') RETURNING id`, user)
	account := id(`INSERT INTO accounts(name,platform,type) VALUES('actual-test','openai','apikey') RETURNING id`)
	hash := strings.Repeat("a", 64)
	post := func(local, up, policy string, amount float64, adjust ...func(*service.UsageBillingCommand, *service.UsageLog)) *service.APIMartSettlementJob {
		t.Helper()
		c := service.UsageBillingCommand{RequestID: local, UserID: user, AccountID: account, APIKeyID: key, Model: "wire", BalanceCost: amount, APIMartPayer: "wallet", FinalizeUsageLog: true, APIMartSettlement: &service.APIMartSettlementIntent{Version: 1, Kind: "chat", Model: "wire", Policy: policy, FixedAmount: amount, Multiplier: 2, RequestID: up, CredentialHash: hash}}
		l := &service.UsageLog{UserID: user, APIKeyID: key, AccountID: account, RequestID: local, Model: "wire", ActualCost: amount, TotalCost: amount, CreatedAt: time.Now()}
		for _, fn := range adjust {
			fn(&c, l)
		}
		require.NoError(t, logs.CreatePending(ctx, l, &c))
		c.UsageLogID = l.ID
		v, err := repo.Apply(ctx, &c)
		require.NoError(t, err)
		require.True(t, v.Applied)
		v, err = repo.Apply(ctx, &c)
		require.NoError(t, err)
		require.False(t, v.Applied)
		j, err := repo.ClaimAPIMart(ctx)
		require.NoError(t, err)
		require.NotNil(t, j)
		return j
	}
	apply := func(j *service.APIMartSettlementJob, usd float64) error {
		return repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: j.Intent.RequestID, CostUSD: usd, Credits: usd * 10}})
	}
	balance := func(want int64) {
		t.Helper()
		require.Equal(t, want, id(`SELECT balance::bigint FROM users WHERE id=$1`, user))
	}
	j := post("local1", "official1", "cost_multiplier", 10)
	balance(90)
	require.Error(t, repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: "unrelated", CostUSD: 500}}))
	balance(90)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- apply(j, 3) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	balance(94)
	require.EqualValues(t, 6, id(`SELECT SUM(delta_usd)::bigint FROM billing_usage_entries`))
	require.EqualValues(t, 6, id(`SELECT SUM(actual_cost)::bigint FROM user_usage_daily_stats`))
	j = post("local2", "official2", "cost_multiplier", 1)
	balance(93)
	require.ErrorIs(t, apply(j, 100), service.ErrInsufficientBalance)
	balance(93)
	require.EqualValues(t, 100, id(`SELECT upstream_usd::bigint FROM apimart_actual_settlements WHERE id=$1`, j.ID))
	visibleLogID := id(`SELECT usage_log_id FROM apimart_actual_settlements WHERE id=$1`, j.ID)
	visible, readErr := logs.GetByID(ctx, visibleLogID)
	require.NoError(t, readErr)
	require.Equal(t, "pending", visible.BillingStatus)
	require.EqualValues(t, 1, visible.ActualCost)
	require.EqualValues(t, 1, id(`SELECT count(*) FROM usage_logs WHERE id=$1 AND billing_status='applied'`, visibleLogID))
	require.ErrorIs(t, apply(j, 1), service.ErrUsageBillingRequestConflict)
	require.EqualValues(t, 1, id(`SELECT count(*) FROM apimart_actual_settlements WHERE status='pending'`))
	_, err := db.Exec(`UPDATE users SET balance=300 WHERE id=$1`, user)
	require.NoError(t, err)
	require.NoError(t, apply(j, 100))
	balance(101)
	visible, readErr = logs.GetByID(ctx, visibleLogID)
	require.NoError(t, readErr)
	require.Equal(t, "applied", visible.BillingStatus)
	require.EqualValues(t, 200, visible.ActualCost)
	j = post("local3", "official3", "fixed", 1)
	require.NoError(t, apply(j, 990))
	balance(100)
	rows, err := (&accountRepository{sql: db}).ListAPIMartActuals(ctx, account, 0, 2)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, 990., *rows[0].UpstreamUSD)
	other, err := (&accountRepository{sql: db}).ListAPIMartActuals(ctx, account+100, 0, 2)
	require.NoError(t, err)
	require.Empty(t, other)
	j = post("local4", "official4", "cost_multiplier", 1)
	j.Cursor = "opaque"
	j.WindowEnd = 10
	j.Watermark = 4
	require.NoError(t, repo.RetryAPIMart(ctx, j, "scanning"))
	_, err = db.Exec(`UPDATE apimart_actual_settlements SET next_at=now() WHERE id=$1`, j.ID)
	require.NoError(t, err)
	newer, err := repo.ClaimAPIMart(ctx)
	require.NoError(t, err)
	require.Equal(t, "opaque", newer.Cursor)
	require.EqualValues(t, 10, newer.WindowEnd)
	require.NoError(t, apply(j, 1))
	balance(99)
	require.NoError(t, apply(newer, 1))
	balance(98)
	group := id(`INSERT INTO groups(name,platform,subscription_type) VALUES('original-group','openai','subscription') RETURNING id`)
	sub := id(`INSERT INTO user_subscriptions(user_id,group_id,starts_at,expires_at) VALUES($1,$2,now(),now()+interval '1 day') RETURNING id`, user, group)
	j = post("localsub", "subrecord", "cost_multiplier", 2, func(c *service.UsageBillingCommand, l *service.UsageLog) {
		c.APIMartPayer = "subscription"
		c.BalanceCost = 0
		c.SubscriptionCost = 2
		c.SubscriptionID = &sub
		c.GroupID = &group
		l.SubscriptionID = &sub
		l.GroupID = &group
	})
	require.NoError(t, apply(j, 2))
	balance(98)
	require.EqualValues(t, 4, id(`SELECT daily_usage_usd::bigint FROM user_subscriptions WHERE id=$1`, sub))
	v := &openAIVideoTaskRepository{db: db}
	vi := &service.OpenAIVideoTaskUpsertInput{TaskID: "placeholder", UserID: user, APIKeyID: key, AccountID: account, Model: "wire", UpstreamModel: "wire", ReservedCost: 2}
	_, err = v.ReserveBalance(ctx, vi)
	require.NoError(t, err)
	balance(96)
	vi.TaskID = "video-1"
	vi.APIMartSettlement = &service.APIMartSettlementIntent{Version: 1, Kind: "video", TaskIDs: []string{"video-1"}, Model: "wire", Policy: "fixed", FixedAmount: 2, CredentialHash: hash}
	vi.UserID++
	_, err = v.BindSubmitted(ctx, "placeholder", vi)
	require.Error(t, err)
	vi.UserID--
	_, err = v.BindSubmitted(ctx, "placeholder", vi)
	require.NoError(t, err)
	j, err = repo.ClaimAPIMart(ctx)
	require.NoError(t, err)
	require.NotNil(t, j)
	require.NoError(t, repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: "video-1", CostUSD: 50}}))
	balance(96)
	vi.APIMartSettlement = nil
	vi.TaskID = "historical-video"
	_, err = v.UpsertSubmitted(ctx, vi)
	require.NoError(t, err)
	j, err = repo.ClaimAPIMart(ctx)
	require.NoError(t, err)
	require.Nil(t, j)
	j = post("image-batch", "", "cost_multiplier", 4, func(c *service.UsageBillingCommand, l *service.UsageLog) {
		c.APIMartSettlement.Kind = "image"
		c.APIMartSettlement.TaskIDs = []string{"completed", "later"}
		c.APIMartSettlement.TaskActualUSD = map[string]float64{"completed": 1.25}
	})
	require.Equal(t, 1.25, j.Intent.TaskActualUSD["completed"])
	require.ErrorIs(t, repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: "completed", CostUSD: 1}}), service.ErrUsageBillingCommandInvalid)
	require.ErrorIs(t, repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: "completed", CostUSD: 1}, {RecordID: "later", CostUSD: .25}}), service.ErrUsageBillingRequestConflict)
	balance(92)
	require.NoError(t, repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: "completed", CostUSD: 1.25}, {RecordID: "later", CostUSD: .25}}))
	balance(93)
	// Real video reservation, early provider receipt, terminal prepaid usage,
	// then settle strictly the signed difference against the frozen reservation.
	for _, tc := range []struct {
		name string
		usd  float64
		want int64
	}{{"over", 4, 85}, {"under", 1, 83}} {
		name := "explicit-" + tc.name
		r := 2.
		x := &service.OpenAIVideoTaskUpsertInput{TaskID: "pending-" + name, UserID: user, APIKeyID: key, AccountID: account, Model: "wire", UpstreamModel: "wire", ReservedCost: 4}
		_, err = v.ReserveBalance(ctx, x)
		require.NoError(t, err)
		x.TaskID = name
		x.APIMartSettlement = &service.APIMartSettlementIntent{Version: 1, Kind: "video", TaskIDs: []string{name}, Model: "wire", Policy: "cost_multiplier", Multiplier: r, ExplicitVideoMultiplier: &r, CredentialHash: hash}
		_, err = v.BindSubmitted(ctx, "pending-"+name, x)
		require.NoError(t, err)
		r = 99 // admin changed after submit; frozen JSON must not change
		j, err = repo.ClaimAPIMart(ctx)
		require.NoError(t, err)
		require.NotNil(t, j)
		ev := []service.APIMartActualEvidence{{RecordID: name, CostUSD: tc.usd}}
		require.Error(t, repo.ApplyAPIMart(ctx, j, ev))
		require.EqualValues(t, 1, id(`SELECT count(*) FROM apimart_actual_settlements WHERE id=$1 AND status='pending' AND upstream_usd=$2`, j.ID, tc.usd))
		media := "video"
		log := &service.UsageLog{UserID: user, APIKeyID: key, AccountID: account, RequestID: "video_task:" + name, Model: "wire", MediaType: &media, ActualCost: 4, TotalCost: 4, CreatedAt: time.Now()}
		cmd := service.UsageBillingCommand{RequestID: log.RequestID, UserID: user, AccountID: account, APIKeyID: key, Model: "wire", MediaType: "video", PrepaidBalanceCost: 4, FinalizeUsageLog: true}
		require.NoError(t, logs.CreatePending(ctx, log, &cmd))
		cmd.UsageLogID = log.ID
		_, err = repo.Apply(ctx, &cmd)
		require.NoError(t, err)
		_, err = v.UpdateStatus(ctx, &service.OpenAIVideoTaskStatusUpdate{TaskID: name, Status: "completed", BillingStatus: service.OpenAIVideoTaskBillingCharged})
		require.NoError(t, err)
		if tc.name == "over" {
			before := id(`SELECT balance::bigint FROM users WHERE id=$1`, user)
			_, err = db.Exec(`UPDATE users SET balance=1 WHERE id=$1`, user)
			require.NoError(t, err)
			require.ErrorIs(t, repo.ApplyAPIMart(ctx, j, ev), service.ErrInsufficientBalance)
			balance(1)
			visible, err = logs.GetByID(ctx, log.ID)
			require.NoError(t, err)
			require.Equal(t, "pending", visible.BillingStatus)
			require.EqualValues(t, 4, visible.ActualCost)
			require.EqualValues(t, 1, id(`SELECT count(*) FROM usage_logs WHERE id=$1 AND billing_status='applied'`, log.ID))
			_, err = db.Exec(`UPDATE users SET balance=$2 WHERE id=$1`, user, before)
			require.NoError(t, err)
		}
		require.NoError(t, repo.ApplyAPIMart(ctx, j, ev))
		require.NoError(t, repo.ApplyAPIMart(ctx, j, ev))
		balance(tc.want)
		visible, err = logs.GetByID(ctx, log.ID)
		require.NoError(t, err)
		require.Equal(t, tc.usd*2, visible.ActualCost)
		require.Equal(t, "applied", visible.BillingStatus)
	}
	t.Run("explicit_video_failure_preserves_refund", func(t *testing.T) {
		r := 3.
		x := &service.OpenAIVideoTaskUpsertInput{TaskID: "failed-placeholder", UserID: user, APIKeyID: key, AccountID: account, Model: "wire", UpstreamModel: "wire", ReservedCost: 4}
		_, err := v.ReserveBalance(ctx, x)
		require.NoError(t, err)
		balance(79)
		x.TaskID = "failed-video"
		x.APIMartSettlement = &service.APIMartSettlementIntent{Version: 1, Kind: "video", TaskIDs: []string{x.TaskID}, Model: "wire", Policy: "cost_multiplier", Multiplier: r, ExplicitVideoMultiplier: &r, CredentialHash: hash}
		_, err = v.BindSubmitted(ctx, "failed-placeholder", x)
		require.NoError(t, err)
		_, err = v.RefundReserved(ctx, "openai", x.TaskID)
		require.NoError(t, err)
		balance(83)
		j, err := repo.ClaimAPIMart(ctx)
		require.NoError(t, err)
		require.NotNil(t, j)
		ev := []service.APIMartActualEvidence{{RecordID: x.TaskID, CostUSD: 20}}
		require.NoError(t, repo.ApplyAPIMart(ctx, j, ev))
		require.NoError(t, repo.ApplyAPIMart(ctx, j, ev))
		balance(83)
		require.EqualValues(t, 1, id(`SELECT count(*) FROM apimart_actual_settlements WHERE id=$1 AND reason='video_not_delivered' AND upstream_usd=20 AND adjustment=0`, j.ID))
	})
	t.Run("explicit_video_subscription_no_wallet_switch", func(t *testing.T) {
		r := 2.
		task := "subscription-video"
		i := &service.APIMartSettlementIntent{Version: 1, Kind: "video", TaskIDs: []string{task}, Model: "wire", Policy: "cost_multiplier", Multiplier: r, ExplicitVideoMultiplier: &r, VideoSubscriptionID: &sub, CredentialHash: hash}
		x := &service.OpenAIVideoTaskUpsertInput{TaskID: task, UserID: user, APIKeyID: key, GroupID: &group, AccountID: account, Model: "wire", UpstreamModel: "wire", EstimatedCost: 5, APIMartSettlement: i}
		_, err := v.UpsertSubmitted(ctx, x)
		require.NoError(t, err)
		loaded, err := v.GetByTaskID(ctx, "openai", task)
		require.NoError(t, err)
		require.Equal(t, sub, *loaded.APIMartSettlement.VideoSubscriptionID)
		request := "video_task:" + task
		media := "video"
		l := &service.UsageLog{UserID: user, APIKeyID: key, AccountID: account, GroupID: &group, SubscriptionID: &sub, RequestID: request, MediaType: &media, Model: "wire", BillingType: service.BillingTypeSubscription, ActualCost: 5, TotalCost: 5, CreatedAt: time.Now()}
		c := service.UsageBillingCommand{UserID: user, APIKeyID: key, AccountID: account, GroupID: &group, SubscriptionID: &sub, RequestID: request, MediaType: media, Model: "wire", BillingType: service.BillingTypeSubscription, SubscriptionCost: 5, FinalizeUsageLog: true}
		require.NoError(t, logs.CreatePending(ctx, l, &c))
		c.UsageLogID = l.ID
		bad := c
		bad.SubscriptionID = nil
		bad.SubscriptionCost = 0
		bad.BalanceCost = 5
		_, err = repo.Apply(ctx, &bad)
		require.ErrorIs(t, err, service.ErrUsageBillingRequestConflict)
		balance(83)
		_, err = repo.Apply(ctx, &c)
		require.NoError(t, err)
		_, err = v.UpdateStatus(ctx, &service.OpenAIVideoTaskStatusUpdate{TaskID: task, BillingStatus: service.OpenAIVideoTaskBillingCharged})
		require.NoError(t, err)
		j, err := repo.ClaimAPIMart(ctx)
		require.NoError(t, err)
		require.NotNil(t, j)
		require.NoError(t, repo.ApplyAPIMart(ctx, j, []service.APIMartActualEvidence{{RecordID: task, CostUSD: 4}}))
		balance(83)
		require.EqualValues(t, 12, id(`SELECT daily_usage_usd::bigint FROM user_subscriptions WHERE id=$1`, sub))
	})
}
