package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Opt in with a disposable PostgreSQL URL. All objects live in a fresh schema.
func TestPelicanHomePostgres(t *testing.T) {
	dsn := os.Getenv("PELICAN_HOME_TEST_DSN")
	if dsn == "" {
		t.Skip("PELICAN_HOME_TEST_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer admin.Close()
	schema := fmt.Sprintf("pelican_home_test_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() { _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); require.NoError(t, err) }()
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`CREATE TABLE groups (id BIGINT PRIMARY KEY,name TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'active',deleted_at TIMESTAMPTZ);CREATE TABLE settings(key text primary key,value text not null,updated_at timestamptz not null)`)
	for _, file := range []string{"243_pelican_tests.sql", "244_pelican_cost_cleanup.sql", "245_pelican_reasoning_effort.sql", "248_pelican_plan_timeout.sql", "251_pelican_multi_model.sql", "252_pelican_preferred_accounts.sql", "269_pelican_home_publications.sql"} {
		b, err := os.ReadFile("../../migrations/" + file)
		require.NoError(t, err)
		exec(string(b))
	}
	repo := &pelicanTestRepository{db: db}
	manifest := func() service.PelicanHomeManifest {
		t.Helper()
		m, e := repo.HomeManifest(ctx)
		require.NoError(t, e)
		return m
	}
	pending := func() []service.PelicanHomeJob {
		t.Helper()
		j, e := repo.PendingHomeJobs(ctx, "v1")
		require.NoError(t, e)
		return j
	}
	calls := 0
	render := func(_ context.Context, h string) ([]byte, error) { calls++; return []byte("fixture:" + h), nil }
	publish := func(job service.PelicanHomeJob) {
		t.Helper()
		require.NoError(t, repo.RenderHomeJob(ctx, job, "v1", render))
	}
	exec(`INSERT INTO groups(id,name) VALUES (1,'A'),(2,'B'),(3,'A'); INSERT INTO pelican_test_plans (id,group_id,model_id,model_ids,interval_minutes) VALUES(11,1,'gpt-6.3-astra',ARRAY['gpt-6.3-astra','gpt-6.2-sol','other'],60),(12,2,'gpt-6.3-astra',ARRAY['gpt-6.3-astra'],60),(13,3,'gpt-6.2-sol',ARRAY['gpt-6.2-sol'],60),(14,1,'gpt-6.3-astra',ARRAY['gpt-6.3-astra'],60)`)
	insert := func(id, plan, group, round int, model, status string, when int) {
		exec(`INSERT INTO pelican_test_results(id,plan_id,group_id,model_id,account_id,prompt_version,status,min_chars,run_generation,latency_ms,finished_at,html) VALUES($1,$2,$3,$4,1,'v',$5,100,$6,$1,to_timestamp($7),$8)`, id, plan, group, model, status, round, when, fmt.Sprint(id))
	}
	const astra = "gpt-6.3-astra"
	const sol = "gpt-6.2-sol"
	insert(1, 11, 1, 0, astra, "success", 100)
	insert(2, 14, 1, 7, astra, "success", 100)
	insert(3, 11, 1, 0, sol, "success", 111)
	insert(4, 13, 3, 4, sol, "success", 200)
	insert(5, 11, 1, 8, "other", "success", 123)
	insert(6, 11, 1, 9, astra, "failed", 300)

	on := `{"enabled":true,"home_public_enabled":true,"home_public_group_ids":[2,1]}`
	off := `{"enabled":false,"home_public_enabled":true,"home_public_group_ids":[2,1]}`
	require.NoError(t, repo.CompareAndSetPelicanSettings(ctx, "", true, on))
	migration, err := os.ReadFile("../../migrations/288_pelican_plan_home_visibility.sql")
	require.NoError(t, err)
	exec(string(migration))
	require.Empty(t, manifest().Groups)
	require.Empty(t, pending())
	plans, err := repo.ListPlans(ctx)
	require.NoError(t, err)
	for _, p := range plans {
		require.False(t, p.HomeVisible)
	}
	input := service.PelicanPlanInput{GroupID: 1, ModelIDs: []string{astra, sol, "other"}, ModelID: astra, IntervalMinutes: 60, MinChars: 100, MaxResults: 5}
	created, err := repo.CreatePlan(ctx, input, "A")
	require.NoError(t, err)
	require.False(t, created.HomeVisible)
	enabled := true
	input.HomeVisible = &enabled
	change, err := repo.UpdatePlan(ctx, 11, input, "A")
	require.NoError(t, err)
	require.True(t, change.HomeVisible)
	// The second plan in group A has a newer row for the same model. It stays private.
	require.Len(t, manifest().Groups, 1)
	require.True(t, manifest().Groups[0].Results[0].Failed)
	require.Empty(t, manifest().Groups[0].Results[0].ImageURL)
	jobs := pending()
	require.Len(t, jobs, 3)
	for _, job := range jobs {
		publish(job)
	}
	require.Equal(t, 3, calls)
	m := manifest()
	require.Len(t, m.Groups[0].Results, 4)
	first := m.Groups[0].Results[3]
	require.Equal(t, astra, first.Model)
	require.EqualValues(t, 1, first.Round)
	require.EqualValues(t, 100, first.TestedAt.Unix())
	require.EqualValues(t, 1, m.Groups[0].Results[2].Round)
	digest := func(result service.PelicanHomeResult) string {
		return strings.TrimSuffix(strings.TrimPrefix(result.ImageURL, service.PelicanHomeImagePrefix), ".png")
	}
	b, e := repo.HomeImage(ctx, digest(first), false)
	require.NoError(t, e)
	require.Equal(t, "fixture:1", string(b))
	b, e = repo.HomeImage(ctx, digest(first), true)
	require.NoError(t, e)
	require.Empty(t, b)
	// A restarted repository, repeated visits, and duplicate jobs do not render.
	repo = &pelicanTestRepository{db: db}
	require.Empty(t, pending())
	publish(jobs[0])
	for range 10 {
		require.True(t, reflect.DeepEqual(m, manifest()))
	}
	require.Equal(t, 3, calls)
	insert(7, 11, 1, 10, astra, "success", 400)
	jobs = pending()
	require.Len(t, jobs, 1)
	require.Error(t, repo.RenderHomeJob(ctx, jobs[0], "v1", func(context.Context, string) ([]byte, error) { return nil, errors.New("renderer busy") }))
	require.Equal(t, m.Groups[0].Results[1:], manifest().Groups[0].Results)
	publish(jobs[0])
	after := manifest()
	require.Equal(t, m.Groups[0].Results[2], after.Groups[0].Results[2])
	require.EqualValues(t, 400, after.Groups[0].Results[0].TestedAt.Unix())
	_, err = repo.HomeImage(ctx, digest(first), true)
	require.ErrorIs(t, err, service.ErrPelicanNotFound)
	// Revocation and re-approval while rendering must invalidate the OLD grant
	// and its URLs; work queued under that grant cannot publish after return.
	insert(8, 11, 1, 11, astra, "success", 500)
	job := pending()[0]
	require.NoError(t, repo.RenderHomeJob(ctx, job, "v1", func(context.Context, string) ([]byte, error) {
		otherReplica := &pelicanTestRepository{db: db}
		otherJobs := pending()
		require.Contains(t, otherJobs, job)
		require.ErrorIs(t, otherReplica.RenderHomeJob(ctx, job, "v1", func(context.Context, string) ([]byte, error) {
			t.Fatal("concurrent duplicate render")
			return nil, nil
		}), service.ErrPelicanHomeRenderBusy)
		require.NoError(t, repo.CompareAndSetPelicanSettings(ctx, on, false, off))
		require.False(t, manifest().Enabled)
		require.Empty(t, manifest().Groups)
		_, e := repo.HomeImage(ctx, digest(after.Groups[0].Results[0]), true)
		require.ErrorIs(t, e, service.ErrPelicanNotFound)
		require.ErrorIs(t, repo.CompareAndSetPelicanSettings(ctx, on, false, on), service.ErrPelicanSettingsConflict)
		require.NoError(t, repo.CompareAndSetPelicanSettings(ctx, off, false, on))
		return []byte("stale"), nil
	}))
	require.Empty(t, manifest().Groups[0].Results)
	require.NotEqual(t, job.GrantID, pending()[0].GrantID)
	// Newer success arriving during a slow render fences the overtaken job.
	for _, candidate := range pending() {
		if candidate.Model == astra {
			job = candidate
		}
	}
	require.EqualValues(t, 8, job.ResultID)
	require.NoError(t, repo.RenderHomeJob(ctx, job, "v1", func(context.Context, string) ([]byte, error) {
		insert(9, 11, 1, 12, astra, "success", 600)
		return []byte("overtaken"), nil
	}))
	require.Empty(t, manifest().Groups[0].Results)
	for _, j := range pending() {
		publish(j)
	}
	last := manifest().Groups[0].Results[0]
	require.EqualValues(t, 600, last.TestedAt.Unix())
	_, err = repo.HomeImage(ctx, digest(after.Groups[0].Results[1]), true)
	require.ErrorIs(t, err, service.ErrPelicanNotFound)
	enabled = false
	_, err = repo.UpdatePlan(ctx, 11, input, "A")
	require.NoError(t, err)
	require.Empty(t, manifest().Groups)
	require.Empty(t, pending())
	_, err = repo.HomeImage(ctx, digest(last), true)
	require.ErrorIs(t, err, service.ErrPelicanNotFound)
	enabled = true
	_, err = repo.UpdatePlan(ctx, 11, input, "A")
	require.NoError(t, err)
	require.Empty(t, manifest().Groups[0].Results)
	require.NotEqual(t, job.GrantID, pending()[0].GrantID)
	exec("UPDATE pelican_test_plans SET home_visible=true WHERE id=14")
	require.Len(t, pending(), 4)
	for _, j := range pending() {
		publish(j)
	}
	require.Len(t, manifest().Groups[0].Results, 4)
	require.NoError(t, repo.DeletePlan(ctx, 11))
	require.Len(t, manifest().Groups[0].Results, 1)
	require.EqualValues(t, 7, manifest().Groups[0].Results[0].Round)
}
