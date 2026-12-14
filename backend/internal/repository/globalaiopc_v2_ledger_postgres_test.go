package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Opt in with a PostgreSQL binary directory, NEVER a DSN. The only server we
// connect to is one this test initializes in t.TempDir() and starts on loopback.
func TestGlobalAIOPCV2LedgerPostgres(t *testing.T) {
	bin := os.Getenv("V2_TEST_POSTGRES_BIN")
	if bin == "" {
		t.Skip("set V2_TEST_POSTGRES_BIN to run on a disposable local PostgreSQL cluster")
	}
	tmp := t.TempDir()
	data := filepath.Join(tmp, "data")
	run := func(cmd string, args ...string) (string, error) {
		// pg_ctl's Windows child inherits stderr. A Go capture pipe would wait
		// for EOF until postgres stops, deadlocking start against test cleanup.
		logfile, err := os.CreateTemp(tmp, cmd+"-*.log")
		if err != nil {
			return "", err
		}
		c := exec.Command(filepath.Join(bin, cmd), args...)
		c.Stdout = logfile
		c.Stderr = logfile
		err = c.Run()
		_ = logfile.Close()
		out, _ := os.ReadFile(logfile.Name())
		return string(out), err
	}
	out, err := run("initdb", "-D", data, "-U", "postgres", "-A", "trust", "--encoding=UTF8", "--no-locale")
	require.NoError(t, err, out)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := l.Addr().(*net.TCPAddr).Port
	require.NoError(t, l.Close())
	addr := "127.0.0.1:" + strconv.Itoa(port)
	out, err = run("pg_ctl", "start", "-w", "-D", data, "-l", filepath.Join(tmp, "pg.log"), "-o", fmt.Sprintf("-h 127.0.0.1 -p %d", port))
	require.NoError(t, err, out)
	t.Cleanup(func() {
		out, e := run("pg_ctl", "stop", "-m", "fast", "-w", "-D", data)
		require.NoError(t, e, out)
		conn, e := net.DialTimeout("tcp4", addr, time.Second)
		if conn != nil {
			_ = conn.Close()
		}
		require.Error(t, e)
		t.Logf("stopped test cluster, %s closed", addr)
	})
	db, err := sql.Open("postgres", fmt.Sprintf("host=127.0.0.1 port=%d user=postgres dbname=postgres sslmode=disable", port))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	require.NoError(t, ApplyMigrations(ctx, db))
	t.Logf("task-only PostgreSQL on %s", addr)
	t.Run("official_confirmation_CAS", func(t *testing.T) {
		client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
		accounts := NewAccountRepository(client, db, nil)
		var id int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO accounts(name,platform,type,credentials,extra)
			VALUES('official-cas','openai','apikey','{"api_key":"fake-local","base_url":"https://mock.invalid"}',
			'{"globalaiopc_v2_enabled":true}') RETURNING id`).Scan(&id))
		a, err := accounts.GetByID(ctx, id)
		require.NoError(t, err)
		ref := false
		sku := service.GlobalAIOPCV2SKU{SKU: "sd_2.5_discount_nvid.resolution_720p", Revision: "rev1", ModelKey: "sd_2.5_discount_v1",
			ChildModelKey: "sd_2.5_discount_nvid", Resolution: "720p", HasReferenceVideo: &ref, BillingUnit: "TIME_TOKEN_BASED",
			Configured: true, UnitPrice: "1.5", InputTokenPrice: "44.1", OutputTokenPrice: "44.1"}
		require.NoError(t, accounts.UpdateExtra(ctx, id, service.NewGlobalAIOPCV2CatalogUpdate(a, []service.GlobalAIOPCV2SKU{sku})))
		a, err = accounts.GetByID(ctx, id)
		require.NoError(t, err)
		catalog, err := service.ReadGlobalAIOPCV2Catalog(a, nil)
		require.NoError(t, err)
		req := service.GlobalAIOPCV2OfficialBatchRequest{CatalogRevision: catalog.CatalogRevision,
			Items: []service.GlobalAIOPCV2OfficialSelection{{SKU: sku.SKU, SKURevision: sku.Revision}}}
		multiplier := func() (string, error) { return "1.20", nil }
		preview, err := service.PreviewGlobalAIOPCV2Official(a, req, multiplier)
		require.NoError(t, err)
		req.PreviewVersion = preview.PreviewVersion
		update, err := service.NewGlobalAIOPCV2OfficialConfirmUpdate(a, req, multiplier)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `UPDATE accounts SET credentials=credentials || '{"api_key":"rotated-local"}' WHERE id=$1`, id)
		require.NoError(t, err)
		require.ErrorIs(t, accounts.UpdateExtra(ctx, id, update), service.ErrGlobalAIOPCV2OfficialPreviewStale)
		_, err = db.ExecContext(ctx, `UPDATE accounts SET credentials=credentials || '{"api_key":"fake-local"}' WHERE id=$1`, id)
		require.NoError(t, err)
		results := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() { results <- accounts.UpdateExtra(ctx, id, update) }()
		}
		first, second := <-results, <-results
		if first != nil {
			first, second = second, first
		}
		require.NoError(t, first)
		require.ErrorIs(t, second, service.ErrGlobalAIOPCV2OfficialPreviewStale)
		fresh, err := accounts.GetByID(ctx, id)
		require.NoError(t, err)
		const model = "doubao-seedance-2-5-260628"
		require.True(t, service.IsGlobalAIOPCV2OfficialSeedanceBound(fresh, model))
		price, err := service.QuoteGlobalAIOPCV2OfficialSeedance(fresh, service.SeedanceRequestInfo{Model: model, Resolution: "720p", DurationSeconds: 10}, multiplier)
		require.NoError(t, err)
		var user, key, group int64
		require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash,balance) VALUES('official@example.invalid','unused',24) RETURNING id`).Scan(&user))
		require.NoError(t, db.QueryRow(`INSERT INTO groups(name,platform,routing_scope,rate_multiplier) VALUES('official','openai','video',3) RETURNING id`).Scan(&group))
		require.NoError(t, db.QueryRow(`INSERT INTO api_keys(user_id,key,name,group_id) VALUES($1,'official-test','official',$2) RETURNING id`, user, group).Scan(&key))
		_, err = db.Exec(`INSERT INTO account_groups(account_id,group_id) VALUES($1,$2)`, id, group)
		require.NoError(t, err)
		ledger := NewGlobalAIOPCV2Ledger(db, nil, nil)
		order := service.GlobalAIOPCV2Reservation{UserID: user, APIKeyID: key, GroupID: group, AccountID: id, Snapshot: price,
			IdempotencyKey: "\x00official-test", RequestHash: strings.Repeat("a", 64)}
		for _, change := range []func(*service.GlobalAIOPCV2PriceSnapshot){
			func(p *service.GlobalAIOPCV2PriceSnapshot) { p.MaxCredits = "1" },
			func(p *service.GlobalAIOPCV2PriceSnapshot) { p.UnitPrice, p.MaxCredits = "1", "10" },
			func(p *service.GlobalAIOPCV2PriceSnapshot) { p.RuleMaxCredits = "30" },
			func(p *service.GlobalAIOPCV2PriceSnapshot) { p.DurationSeconds, p.MaxCredits = 3, "4.5" },
		} {
			bad := order
			change(&bad.Snapshot)
			_, _, err := ledger.Reserve(ctx, bad)
			require.ErrorIs(t, err, service.ErrGlobalAIOPCV2BillingUnsupported)
		}
		for _, tc := range []struct {
			status, reason string
			amount         *string
		}{
			{"succeeded", "amount_missing_or_invalid", nil},
			{"succeeded", "amount_invalid_or_above_cap", ptrV2String("20.01")},
			{"failed", "refund_not_verified", ptrV2String("0")},
		} {
			t.Run(tc.reason, func(t *testing.T) {
				copy := order
				copy.IdempotencyKey += tc.reason
				pending, created, err := ledger.Reserve(ctx, copy)
				require.NoError(t, err)
				require.True(t, created)
				require.NoError(t, ledger.Bind(ctx, pending.ID, id, tc.reason))
				review, err := ledger.Observe(ctx, pending.ID, id, tc.reason, service.GlobalAIOPCV2Terminal{Status: tc.status, Amount: tc.amount})
				require.NoError(t, err)
				require.Equal(t, "review", review.State)
				require.Equal(t, tc.reason, review.Reason)
				require.Nil(t, review.ChargedCost)
				var balance string
				require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, user).Scan(&balance))
				require.Equal(t, "6.00000000", balance)
				_, err = ledger.Resolve(ctx, pending.ID, user, service.GlobalAIOPCV2Resolution{Action: "refund"})
				require.ErrorIs(t, err, service.ErrGlobalAIOPCV2InvalidEvidence)
				refunded, err := ledger.Resolve(ctx, pending.ID, user, service.GlobalAIOPCV2Resolution{Action: "refund", EvidenceRef: "verified-" + tc.reason})
				require.NoError(t, err)
				require.Equal(t, "refunded", refunded.State)
				require.Equal(t, "0.00000000", *refunded.ChargedCost)
			})
		}
		held, created, err := ledger.Reserve(ctx, order)
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, "18.00000000", held.ReservedCost)
		publicID := service.GlobalAIOPCV2OfficialSeedancePublicID(held)
		require.NotEmpty(t, publicID)
		require.Equal(t, order.OfficialSeedancePublicID(), publicID)
		require.NoError(t, ledger.Bind(ctx, held.ID, id, "local-official"))
		_, err = ledger.GetOfficialSeedanceByPrincipal(ctx, user, key+1, publicID)
		require.ErrorIs(t, err, sql.ErrNoRows)
		bound, err := ledger.GetOfficialSeedanceByPrincipal(ctx, user, key, publicID)
		require.NoError(t, err)
		require.Equal(t, held.ID, bound.ID)
		stop := service.GlobalAIOPCV2OfficialBatchRequest{CatalogRevision: catalog.CatalogRevision,
			DisableSKUs: []service.GlobalAIOPCV2OfficialDisableSelection{{SKU: sku.SKU, SKURevision: sku.Revision}}}
		preview, err = service.PreviewGlobalAIOPCV2Official(fresh, stop, multiplier)
		require.NoError(t, err)
		stop.PreviewVersion = preview.PreviewVersion
		update, err = service.NewGlobalAIOPCV2OfficialConfirmUpdate(fresh, stop, multiplier)
		require.NoError(t, err)
		require.NoError(t, accounts.UpdateExtra(ctx, id, update))
		replay, created, err := ledger.Reserve(ctx, order)
		require.NoError(t, err)
		require.False(t, created)
		require.Equal(t, held.ID, replay.ID)
		order.IdempotencyKey += "-stale"
		_, _, err = ledger.Reserve(ctx, order)
		require.ErrorIs(t, err, service.ErrGlobalAIOPCV2BillingUnsupported)
		for _, amount := range []string{"10", "15"} {
			settled, err := ledger.Observe(ctx, held.ID, id, bound.TaskID, service.GlobalAIOPCV2Terminal{Status: "succeeded", Amount: &amount})
			require.NoError(t, err)
			require.Equal(t, "settled", settled.State)
			require.Equal(t, "12.00000000", *settled.ChargedCost)
		}
		principal := &service.APIKey{ID: key, UserID: user, User: &service.User{ID: user}, GroupID: &group,
			Group: &service.Group{ID: group, Platform: service.PlatformOpenAI, RoutingScope: service.GroupRoutingScopeVideo, Status: service.StatusActive, AllowImageGeneration: true}}
		gateway := &service.OpenAIGatewayService{}
		receipt, err := gateway.VideoRetailReceipt(ctx, ledger, principal, "3zapi", publicID)
		require.NoError(t, err)
		require.Equal(t, "settled", receipt.BillingStatus)
		require.Equal(t, "12", *receipt.ActualCost)
		require.Nil(t, receipt.Usage)
		_, err = gateway.VideoRetailReceipt(ctx, ledger, principal, "3zapi_v2", bound.TaskID)
		require.ErrorIs(t, err, service.ErrVideoRetailTaskNotFound)
		principal.ID++
		_, err = gateway.VideoRetailReceipt(ctx, ledger, principal, "3zapi", publicID)
		require.ErrorIs(t, err, service.ErrVideoRetailTaskNotFound)
		var count int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM billing_usage_entries b JOIN usage_logs l ON l.id=b.usage_log_id
			JOIN users u ON u.id=b.user_id WHERE b.api_key_id=$1 AND b.delta_usd=12 AND u.balance=12 AND l.account_stats_cost=10
			AND l.actual_cost=12 AND l.model=$2 AND l.requested_model=$2 AND l.upstream_model=$2 AND l.request_id=$3
			AND b.ledger_key=$3 AND l.inbound_endpoint=$4 AND l.upstream_endpoint=$4`, key, model, held.IdempotencyHash, service.SeedanceTasksPath).Scan(&count))
		require.Equal(t, 1, count)
	})
	var user, key, group, account int64
	rowID := func(q string, args ...any) int64 {
		var i int64
		require.NoError(t, db.QueryRow(q, args...).Scan(&i))
		return i
	}
	execSQL := func(q string, args ...any) { _, err := db.Exec(q, args...); require.NoError(t, err) }
	user = rowID(`INSERT INTO users(email,password_hash,balance) VALUES('v2-test@example.invalid','unused',20) RETURNING id`)
	group = rowID(`INSERT INTO groups(name,platform,routing_scope) VALUES('v2-test','openai','video') RETURNING id`)
	key = rowID(`INSERT INTO api_keys(user_id,key,name,group_id) VALUES($1,'v2-test','v2-test',$2) RETURNING id`, user, group)
	account = rowID(`INSERT INTO accounts(name,platform,type,extra) VALUES('v2-test','openai','apikey','{"globalaiopc_v2_enabled":true}') RETURNING id`)
	execSQL(`INSERT INTO account_groups(account_id,group_id) VALUES($1,$2)`, account, group)
	balance := func(want string) {
		var got string
		require.NoError(t, db.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, user).Scan(&got))
		require.Equal(t, want, got)
	}
	repo := NewGlobalAIOPCV2Ledger(db, nil, nil)
	in := service.GlobalAIOPCV2Reservation{UserID: user, GroupID: group, APIKeyID: key, AccountID: account, IdempotencyKey: "test-1", RequestHash: strings.Repeat("a", 64), Snapshot: service.GlobalAIOPCV2PriceSnapshot{AccountID: account, SKU: "Demo_720p", ModelKey: "Demo", Mode: "cost_multiplier", MaxCredits: "10", CreditRate: "1", CostMultiplier: "1", BillingUnit: "per_task", UnitPrice: "8", Confirmed: true}}
	empty := in
	empty.IdempotencyKey = ""
	_, _, emptyErr := repo.Reserve(ctx, empty)
	require.ErrorIs(t, emptyErr, service.ErrGlobalAIOPCV2InvalidEvidence)
	for _, tc := range []struct {
		table, col         string
		id                 int64
		restricted, normal string
	}{{"api_keys", "quota", key, "100", "0"}, {"api_keys", "rate_limit_1d", key, "10", "0"}, {"groups", "subscription_type", group, "'subscription'", "'standard'"}, {"accounts", "extra", account, `'{"globalaiopc_v2_enabled":true,"quota_limit":100}'`, `'{"globalaiopc_v2_enabled":true}'`}} {
		q := "UPDATE " + tc.table + " SET " + tc.col + "=%s WHERE id=$1"
		execSQL(fmt.Sprintf(q, tc.restricted), tc.id)
		_, _, e := repo.Reserve(ctx, in)
		require.ErrorIs(t, e, service.ErrGlobalAIOPCV2BillingUnsupported)
		balance("20.00000000")
		execSQL(fmt.Sprintf(q, tc.normal), tc.id)
	}
	var wg sync.WaitGroup
	var fresh atomic.Int32
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, f, e := repo.Reserve(ctx, in)
			if f {
				fresh.Add(1)
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	require.EqualValues(t, 1, fresh.Load())
	balance("10.00000000")
	task, e := repo.LookupReplay(ctx, user, key, 0, in.IdempotencyKey, in.RequestHash)
	require.NoError(t, e)
	_, e = repo.LookupReplay(ctx, user, key, 0, in.IdempotencyKey, strings.Repeat("b", 64))
	require.ErrorIs(t, e, service.ErrGlobalAIOPCV2Conflict)
	require.NoError(t, repo.MarkUnknown(ctx, task.ID))
	again, f, e := repo.Reserve(ctx, in)
	require.NoError(t, e)
	require.False(t, f)
	require.Equal(t, "unknown", again.State)
	task, e = repo.Resolve(ctx, task.ID, user, service.GlobalAIOPCV2Resolution{Action: "bind", EvidenceRef: "bill-1", TaskID: "native-1"})
	require.NoError(t, e)
	require.ErrorIs(t, repo.Bind(ctx, task.ID, account, "another-id"), service.ErrGlobalAIOPCV2Conflict)
	_, e = repo.GetOwned(ctx, user, key, group+1, "native-1")
	require.ErrorIs(t, e, sql.ErrNoRows)
	leases, e := repo.ClaimPoll(ctx, 2, time.Minute)
	require.NoError(t, e)
	require.Len(t, leases, 1)
	leases2, e := NewGlobalAIOPCV2Ledger(db, nil, nil).ClaimPoll(ctx, 2, time.Minute)
	require.NoError(t, e)
	require.Empty(t, leases2)
	execSQL(`UPDATE globalaiopc_v2_video_tasks SET lease_until=NOW()-interval '1 second' WHERE id=$1`, task.ID)
	leases2, e = repo.ClaimPoll(ctx, 2, time.Minute)
	require.NoError(t, e)
	require.Len(t, leases2, 1)
	require.NotEqual(t, leases[0].LeaseToken, leases2[0].LeaseToken)
	require.NoError(t, repo.MarkPollReview(ctx, task.ID, leases[0].LeaseToken))
	cost := "2.34567891"
	term := service.GlobalAIOPCV2Terminal{Status: "succeeded", Amount: &cost}
	execSQL(`ALTER TABLE billing_usage_entries ADD CONSTRAINT v2_test_failure CHECK (ledger_key NOT LIKE 'globalaiopc-v2:%')`)
	_, e = repo.Observe(ctx, task.ID, account, "native-1", term)
	require.Error(t, e)
	balance("10.00000000")
	require.Zero(t, rowID(`SELECT count(*) FROM usage_logs WHERE api_key_id=$1`, key))
	execSQL(`ALTER TABLE billing_usage_entries DROP CONSTRAINT v2_test_failure`)
	errs = make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := repo.Observe(ctx, task.ID, account, "native-1", term); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	balance("17.65432109")
	require.EqualValues(t, 1, rowID(`SELECT count(*) FROM billing_usage_entries WHERE api_key_id=$1 AND delta_usd=2.34567891`, key))
	require.EqualValues(t, 1, rowID(`SELECT requests FROM user_usage_daily_stats WHERE user_id=$1 AND actual_cost=2.34567891`, user))
	// Distinct keys competing for the same funds must not reserve twice.
	type claim struct {
		task *service.GlobalAIOPCV2Task
		err  error
	}
	ch := make(chan claim, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := in
			c.IdempotencyKey = uuid.NewString()
			tt, _, err := repo.Reserve(ctx, c)
			ch <- claim{tt, err}
		}()
	}
	wg.Wait()
	close(ch)
	var winner *service.GlobalAIOPCV2Task
	denied := 0
	for x := range ch {
		if x.err != nil {
			require.ErrorIs(t, x.err, service.ErrInsufficientBalance)
			denied++
		} else {
			winner = x.task
		}
	}
	require.Equal(t, 1, denied)
	require.NotNil(t, winner)
	balance("7.65432109")
	require.ErrorIs(t, repo.Bind(ctx, winner.ID, account, "native-1"), service.ErrGlobalAIOPCV2Conflict)
	require.NoError(t, repo.Bind(ctx, winner.ID, account, "native-2"))
	zero := "0"
	review, e := repo.Observe(ctx, winner.ID, account, "native-2", service.GlobalAIOPCV2Terminal{Status: "failed", Amount: &zero})
	require.NoError(t, e)
	require.Equal(t, "review", review.State)
	balance("7.65432109")
	_, e = repo.Resolve(ctx, winner.ID, user, service.GlobalAIOPCV2Resolution{Action: "refund"})
	require.ErrorIs(t, e, service.ErrGlobalAIOPCV2InvalidEvidence)
	review, e = repo.Resolve(ctx, winner.ID, user, service.GlobalAIOPCV2Resolution{Action: "refund", EvidenceRef: "receipt-2"})
	require.NoError(t, e)
	require.Equal(t, "refunded", review.State)
	balance("17.65432109")
	for i, amt := range []*string{nil, ptrV2String("-2"), ptrV2String("11"), &zero} {
		in.IdempotencyKey = fmt.Sprint("amount-", i)
		n, _, e := repo.Reserve(ctx, in)
		require.NoError(t, e)
		id := fmt.Sprint("native-amount-", i)
		require.NoError(t, repo.Bind(ctx, n.ID, account, id))
		n, e = repo.Observe(ctx, n.ID, account, id, service.GlobalAIOPCV2Terminal{Status: "succeeded", Amount: amt})
		require.NoError(t, e)
		if i == 3 {
			require.Equal(t, "settled", n.State)
		} else {
			require.Equal(t, "review", n.State)
			balance("7.65432109")
			_, e = repo.Resolve(ctx, n.ID, user, service.GlobalAIOPCV2Resolution{Action: "settle", Amount: ptrV2String("11"), EvidenceRef: "bill"})
			require.ErrorIs(t, e, service.ErrGlobalAIOPCV2InvalidEvidence)
			_, e = repo.Resolve(ctx, n.ID, user, service.GlobalAIOPCV2Resolution{Action: "refund", EvidenceRef: fmt.Sprint("void-", i)})
			require.NoError(t, e)
		}
		balance("17.65432109")
	}

	in.IdempotencyKey = "overage"
	held, _, e := repo.Reserve(ctx, in)
	require.NoError(t, e)
	require.NoError(t, repo.Bind(ctx, held.ID, account, "overage-job"))
	held, e = repo.Observe(ctx, held.ID, account, "overage-job", service.GlobalAIOPCV2Terminal{Status: "succeeded", Amount: ptrV2String("13.5")})
	require.NoError(t, e)
	require.Equal(t, "review", held.State)
	for _, action := range []string{"settle", "absorb_overage"} {
		_, e = repo.Resolve(ctx, held.ID, user, service.GlobalAIOPCV2Resolution{Action: action, EvidenceRef: "invoice", Amount: ptrV2String("9")})
		require.ErrorIs(t, e, service.ErrGlobalAIOPCV2InvalidEvidence)
	}
	held, e = repo.Resolve(ctx, held.ID, user, service.GlobalAIOPCV2Resolution{Action: "absorb_overage", EvidenceRef: "invoice", Amount: ptrV2String("13.50")})
	require.NoError(t, e)
	require.Equal(t, "13.5", *held.Amount)
	require.Equal(t, "13.50", *held.SettledAmount)
	require.Equal(t, "10.00000000", *held.ChargedCost)
	require.Equal(t, "3.50000000", *held.AbsorbedCost)
	balance("7.65432109")
	require.EqualValues(t, 1, rowID(`SELECT count(*) FROM usage_logs WHERE id=(SELECT usage_log_id FROM globalaiopc_v2_video_tasks WHERE id=$1) AND actual_cost=10 AND account_stats_cost=13.5`, held.ID))
	require.EqualValues(t, 1, rowID(`SELECT count(*) FROM globalaiopc_v2_video_resolutions WHERE task_row_id=$1 AND actor_id=$2 AND action='absorb_overage' AND evidence_ref='invoice'`, held.ID, user))
	t.Run("special quote settles once at retail and keeps procurement separate", func(t *testing.T) {
		a := &service.Account{ID: account, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://example.invalid"}, Extra: map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true}}
		sku := service.GlobalAIOPCV2SKU{SKU: "flash", ModelKey: "sd_2.5_flash_special", BillingUnit: "TIME_BASED", Configured: true, UnitPrice: "0.35", Resolution: "720p", Revision: "v1"}
		for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(a, []service.GlobalAIOPCV2SKU{sku}) {
			a.Extra[k] = v
		}
		// Simulate a task sold before the default changed to 1.15.
		legacy := func() (string, error) { return "1.30", nil }
		rules, err := service.NewGlobalAIOPCV2RuleUpdate(a, service.GlobalAIOPCV2Rule{SKU: sku.SKU, SKURevision: sku.Revision, Confirmed: true, Mode: "cost_multiplier", CreditRate: "1", MaxCredits: "2", CostMultiplier: "1.30"}, legacy)
		require.NoError(t, err)
		for k, v := range rules {
			a.Extra[k] = v
		}
		order := in
		order.IdempotencyKey = "special-retail"
		order.Snapshot, err = service.QuoteGlobalAIOPCV2(a, []byte(`{"model":"sd_2.5_flash_special","resolution":"720p"}`), legacy)
		require.NoError(t, err)
		held, fresh, err := repo.Reserve(ctx, order)
		require.NoError(t, err)
		require.True(t, fresh)
		balance("5.05432109")
		require.NoError(t, repo.Bind(ctx, held.ID, account, "flash-job"))
		for i := 0; i < 2; i++ {
			settled, err := repo.Observe(ctx, held.ID, account, "flash-job", service.GlobalAIOPCV2Terminal{Status: "succeeded", Amount: ptrV2String("1.4")})
			require.NoError(t, err)
			require.Equal(t, "settled", settled.State)
			require.Equal(t, "1.82000000", *settled.ChargedCost)
			balance("5.83432109")
		}
		require.EqualValues(t, 1, rowID(`SELECT count(*) FROM usage_logs WHERE request_id=$1 AND actual_cost=1.82 AND account_stats_cost=1.4`, fmt.Sprintf("globalaiopc-v2:%d", held.ID)))
		principal := &service.APIKey{ID: key, UserID: user, User: &service.User{ID: user}}
		receipt, err := (&service.OpenAIGatewayService{}).VideoRetailReceipt(ctx, repo, principal, "3zapi_v2", "flash-job")
		require.NoError(t, err)
		require.Equal(t, "1.82", *receipt.ActualCost)
		require.Nil(t, receipt.Usage)
	})
	t.Run("fast_special_order_hold", func(t *testing.T) {
		a := &service.Account{
			ID: account, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
			Credentials: map[string]any{"base_url": "https://example.invalid"},
			Extra:       map[string]any{service.GlobalAIOPCV2EnabledExtraKey: true},
		}
		noRef := false
		sku := service.GlobalAIOPCV2SKU{
			SKU: "sku.mc.sd2_f_spec_nvid.resolution_720p", ModelKey: "sd_2.0_fast_special",
			BillingUnit: "TIME_BASED", PriceDisplay: "0.2积分/秒", UnitPrice: "0.2",
			Resolution: "720p", HasReferenceVideo: &noRef, Configured: true, Revision: "v1",
		}
		for k, v := range service.NewGlobalAIOPCV2CatalogUpdate(a, []service.GlobalAIOPCV2SKU{sku}) {
			a.Extra[k] = v
		}
		multiplier := func() (string, error) { return "1.15", nil }
		rules, err := service.NewGlobalAIOPCV2RuleUpdate(a, service.GlobalAIOPCV2Rule{
			SKU: sku.SKU, SKURevision: sku.Revision, Confirmed: true, Mode: "cost_multiplier",
			MaxCredits: "100", CreditRate: "1", CostMultiplier: "1.15",
		}, multiplier)
		require.NoError(t, err)
		for k, v := range rules {
			a.Extra[k] = v
		}
		body := []byte(`{"model":"sd_2.0_fast_special","resolution":"720p","duration":4}`)
		snapshot, err := service.QuoteGlobalAIOPCV2(a, body, multiplier)
		require.NoError(t, err)
		require.Equal(t, sku.SKU, snapshot.SKU)

		// 4 seconds cost 0.80 credits wholesale and 0.92 at retail. A balance
		// of 1.00 covers the order, not the configured 100-credit ceiling.
		for _, tc := range []struct{ name, amount, state, charged, balance string }{
			{"below", "0.60", "settled", "0.69000000", "0.31000000"},
			{"equal", "0.80", "settled", "0.92000000", "0.08000000"},
			{"above", "0.81", "review", "", "0.08000000"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				order := service.GlobalAIOPCV2Reservation{AccountID: account, GroupID: group, IdempotencyKey: "fast-4s-" + tc.name, RequestHash: fmt.Sprintf("%x", sha256.Sum256(body)), Snapshot: snapshot}
				require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO users(email,password_hash,balance) VALUES($1,'unused',1) RETURNING id`, tc.name+"@example.invalid").Scan(&order.UserID))
				require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO api_keys(user_id,key,name,group_id) VALUES($1,$2,'fast-4s',$3) RETURNING id`, order.UserID, order.IdempotencyKey, group).Scan(&order.APIKeyID))
				checkBalance := func(want string) {
					t.Helper()
					var got string
					require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM users WHERE id=$1`, order.UserID).Scan(&got))
					require.Equal(t, want, got)
				}
				held, fresh, err := repo.Reserve(ctx, order)
				require.NoError(t, err)
				require.True(t, fresh)
				require.Equal(t, "0.92000000", held.ReservedCost)
				checkBalance("0.08000000")
				replay, fresh, err := repo.Reserve(ctx, order)
				require.NoError(t, err)
				require.False(t, fresh)
				require.Equal(t, held.ID, replay.ID)
				checkBalance("0.08000000")

				job := "fast-job-" + tc.name
				require.NoError(t, repo.Bind(ctx, held.ID, account, job))
				result, err := repo.Observe(ctx, held.ID, account, job, service.GlobalAIOPCV2Terminal{Status: "succeeded", Amount: &tc.amount})
				require.NoError(t, err)
				require.Equal(t, tc.state, result.State)
				checkBalance(tc.balance)
				if tc.state == "review" {
					require.Nil(t, result.ChargedCost)
					var entries int
					require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM billing_usage_entries WHERE api_key_id=$1`, order.APIKeyID).Scan(&entries))
					require.Zero(t, entries)
				} else {
					require.NotNil(t, result.ChargedCost)
					require.Equal(t, tc.charged, *result.ChargedCost)
				}
			})
		}
	})
}
func ptrV2String(s string) *string { return &s }
