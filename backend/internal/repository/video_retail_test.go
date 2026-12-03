package repository

import (
	"context"
	"crypto/md5"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestVideoRetailGroupLiteHydratesExactZero(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	mock.ExpectQuery(`SELECT .*"groups"\."model_pricing".*FROM "groups" WHERE`).WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"id", "status", "platform", "model_pricing"}).AddRow(7, "active", "openai", []byte(`[{"models":["ark-seedance-2.0-standard-720p-no-refvideo"],"OutputPrice":0}]`)))
	g, err := newGroupRepositoryWithSQL(client, db).GetByIDLite(context.Background(), 7)
	require.NoError(t, err)
	require.EqualValues(t, 7, g.ID)
	require.Len(t, g.ModelPricing, 1)
	require.Equal(t, []string{"ark-seedance-2.0-standard-720p-no-refvideo"}, g.ModelPricing[0].Models)
	require.NotNil(t, g.ModelPricing[0].OutputPrice)
	require.Zero(t, *g.ModelPricing[0].OutputPrice)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVideoRetailReceiptRepositoryOnlyReadsBoundEvidence(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := &usageBillingRepository{db: db}
	const pattern = `^SELECT .*FROM usage_logs u JOIN billing_usage_entries e .*JOIN usage_billing_settlement_outbox o .*WHERE \(\$1::bigint IS NULL OR u.id=\$1\) AND u.user_id=\$2 AND u.api_key_id=\$3 AND u.account_id=\$4 AND u.request_id=\$5.*e\.delta_usd=u\.actual_cost.*'BalanceCost',e\.delta_usd,.*usage_billing_dedup_archive`
	for _, scenario := range []struct {
		name  string
		found bool
	}{{"applied balance debit", true}, {"no matching durable balance evidence", false}} {
		t.Run(scenario.name, func(t *testing.T) {
			rows := sqlmock.NewRows([]string{"delta_usd", "output_tokens"})
			if scenario.found {
				rows.AddRow("2.34", 100)
			}
			mock.ExpectQuery(pattern).WithArgs(1, 2, 3, 4, "seedance:example", 0).WillReturnRows(rows)
			usageID := int64(1)
			amount, tokens, err := r.ReadArkVideoDebit(context.Background(), &usageID, 2, 3, 4, "seedance:example")
			if scenario.found {
				require.NoError(t, err)
				require.Equal(t, "2.34", amount)
				require.Equal(t, 100, tokens)
			} else {
				require.ErrorIs(t, err, sql.ErrNoRows)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestVideoRetailArkReceiptPostgres(t *testing.T) {
	db := apimartDisposableDB(t) // initdb in t.TempDir; never accepts an existing DSN.
	ctx := context.Background()
	repo := &usageBillingRepository{db: db}
	logs := &usageLogRepository{db: db, sql: db}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var n int64
		require.NoError(t, db.QueryRow(q, args...).Scan(&n))
		return n
	}
	user := id(`INSERT INTO users(email,password_hash,balance) VALUES('receipt@example.invalid','unused',100) RETURNING id`)
	key := id(`INSERT INTO api_keys(user_id,key,name) VALUES($1,'receipt','receipt') RETURNING id`, user)
	account := id(`INSERT INTO accounts(name,platform,type) VALUES('receipt','openai','apikey') RETURNING id`)
	video := "video"
	for _, tc := range []struct {
		name, mutation string
		found          bool
	}{
		{"live", "", true},
		{"archived", `WITH moved AS (DELETE FROM usage_billing_dedup WHERE request_id=$1 RETURNING request_id,api_key_id,request_fingerprint,created_at) INSERT INTO usage_billing_dedup_archive(request_id,api_key_id,request_fingerprint,created_at) SELECT * FROM moved`, true},
		{"missing dedup", `DELETE FROM usage_billing_dedup WHERE request_id=$1`, false},
		{"foreign fingerprint", `UPDATE usage_billing_dedup SET request_fingerprint='other' WHERE request_id=$1`, false},
		{"pending outbox", `UPDATE usage_billing_settlement_outbox SET status='pending' WHERE request_id=$1`, false},
		{"wrong command tokens", `UPDATE usage_billing_settlement_outbox SET payload=jsonb_set(payload,'{primary,OutputTokens}','99') WHERE request_id=$1`, false},
		{"prepaid", `UPDATE usage_billing_settlement_outbox SET payload=jsonb_set(payload,'{primary,PrepaidBalanceCost}','1') WHERE request_id=$1`, false},
		{"composite", `UPDATE usage_billing_settlement_outbox SET payload=payload || '{"overage":{}}' WHERE request_id=$1`, false},
		{"second entry", `INSERT INTO billing_usage_entries(usage_log_id,ledger_key,user_id,api_key_id,billing_type,delta_usd) SELECT usage_log_id,ledger_key||':extra',user_id,api_key_id,billing_type,1 FROM billing_usage_entries WHERE ledger_key=$1`, false},
		{"unapplied entry", `UPDATE billing_usage_entries SET applied=false WHERE ledger_key=$1`, false},
		{"cost mismatch", `UPDATE usage_logs SET actual_cost=1 WHERE request_id=$1`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := "seedance:" + strings.ReplaceAll(tc.name, " ", "-")
			log := service.UsageLog{UserID: user, APIKeyID: key, AccountID: account, RequestID: request, Model: "video", MediaType: &video, OutputTokens: 100, ActualCost: 2.34, CreatedAt: time.Now()}
			cmd := service.UsageBillingCommand{UserID: user, APIKeyID: key, AccountID: account, RequestID: request, Model: "video", MediaType: video, OutputTokens: 100, BalanceCost: 2.34, FinalizeUsageLog: true}
			require.NoError(t, logs.CreatePending(ctx, &log, &cmd))
			_, _, err := repo.ReadArkVideoDebit(ctx, nil, user, key, account, request)
			require.ErrorIs(t, err, sql.ErrNoRows)
			cmd.UsageLogID = log.ID
			applied, err := repo.Apply(ctx, &cmd) // Fixture: original billing transaction, not receipt lookup.
			require.NoError(t, err)
			require.True(t, applied.Applied)
			if tc.mutation != "" {
				res, err := db.Exec(tc.mutation, request)
				require.NoError(t, err)
				n, err := res.RowsAffected()
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
			}
			for _, link := range []*int64{nil, &log.ID} {
				amount, tokens, err := repo.ReadArkVideoDebit(ctx, link, user, key, account, request)
				if tc.found {
					require.NoError(t, err)
					require.Equal(t, "2.34", strings.TrimRight(amount, "0"))
					require.Equal(t, 100, tokens)
				} else {
					require.ErrorIs(t, err, sql.ErrNoRows)
				}
			}
			if tc.name == "live" {
				wrong := log.ID + 1
				for _, args := range []struct {
					link    *int64
					u, k, a int64
					req     string
				}{
					{&wrong, user, key, account, request}, {nil, user + 1, key, account, request}, {nil, user, key + 1, account, request}, {nil, user, key, account + 1, request}, {nil, user, key, account, request + "-other"},
				} {
					_, _, err := repo.ReadArkVideoDebit(ctx, args.link, args.u, args.k, args.a, args.req)
					require.ErrorIs(t, err, sql.ErrNoRows)
				}
				require.EqualValues(t, 9766, id(`SELECT (balance*100)::bigint FROM users WHERE id=$1`, user))
			}
		})
	}
}

func TestVideoRetailTutorialMigrationGuardsPreviousBody(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		require.NoError(t, err)
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	dollar := func(src, tag string) string {
		parts := strings.Split(src, "$"+tag+"$")
		require.Len(t, parts, 3)
		return parts[1]
	}
	const dir = "../../migrations/"
	old := dollar(read(dir+"272_seedance_video_tutorial.sql"), "md")
	patch := read(dir + "273_update_seedance_video_task_privacy_tutorial.sql")
	old = strings.ReplaceAll(old, dollar(patch, "ark_old"), dollar(patch, "ark_new"))
	old = strings.ReplaceAll(old, dollar(patch, "old"), dollar(patch, "new"))
	next := read(dir + "274_video_retail_tutorial.sql")
	require.Contains(t, next, fmt.Sprintf("= '%x'", md5.Sum([]byte(old))))
	require.NotContains(t, next, fmt.Sprintf("= '%x'", md5.Sum([]byte(old+"\n管理员修订"))))
	// The bundled tutorial now follows 279; keep the 274 -> 279 guard tied to the shipped bytes.
	followup := read(dir + "279_seedance_tutorial_public_providers.sql")
	require.Contains(t, followup, fmt.Sprintf(`WHERE slug = 'seedance-video'
  AND md5(replace(content_md, E'\r\n', E'\n')) = '%x';`, md5.Sum([]byte(dollar(next, "video_retail_md")))))
	guard := strings.Split(next, "$video_retail_md$")[2]
	require.Contains(t, guard, "WHERE slug = 'seedance-video'")
	require.NotContains(t, guard, "status")
	require.NotContains(t, guard, "published_at")
}
