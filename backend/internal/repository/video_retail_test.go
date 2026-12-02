package repository

import (
	"context"
	"crypto/md5"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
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
	const pattern = `^SELECT .*FROM usage_logs u JOIN billing_usage_entries e .*JOIN usage_billing_settlement_outbox o .*WHERE u.id=\$1 AND u.user_id=\$2 AND u.api_key_id=\$3 AND u.account_id=\$4 AND u.request_id=\$5.*e\.delta_usd=u\.actual_cost.*'BalanceCost',e\.delta_usd,.*usage_billing_dedup_archive`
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
			amount, tokens, err := r.ReadArkVideoDebit(context.Background(), 1, 2, 3, 4, "seedance:example")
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
