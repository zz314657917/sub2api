//go:build integration

package repository

import (
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestSeedanceTutorialPublicProvidersMigration(t *testing.T) {
	bundle, err := os.ReadFile("../../../frontend/src/views/public/seedanceVideoTutorial.md")
	require.NoError(t, err)
	want := strings.ReplaceAll(string(bundle), "\r\n", "\n")

	tx, err := integrationDB.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TEMP TABLE tutorial_pages (LIKE public.tutorial_pages INCLUDING ALL) ON COMMIT DROP`)
	require.NoError(t, err)
	apply := func(name string) int64 {
		t.Helper()
		script, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		r, err := tx.Exec(string(script))
		require.NoError(t, err)
		n, err := r.RowsAffected()
		require.NoError(t, err)
		return n
	}
	body := func() string {
		t.Helper()
		var md string
		require.NoError(t, tx.QueryRow(`SELECT content_md FROM tutorial_pages WHERE slug = 'seedance-video'`).Scan(&md))
		return md
	}
	for _, name := range []string{"272_seedance_video_tutorial.sql", "273_update_seedance_video_task_privacy_tutorial.sql", "274_video_retail_tutorial.sql"} {
		require.EqualValues(t, 1, apply(name))
	}
	shipped := strings.ReplaceAll(body(), "\r\n", "\n")
	const followup = "279_seedance_tutorial_public_providers.sql"
	for _, tc := range []struct {
		before, after string
		updated       int64
	}{
		{shipped, want, 1},
		{strings.ReplaceAll(shipped, "\n", "\r\n"), strings.ReplaceAll(want, "\n", "\r\n"), 1},
		{shipped + " ", shipped + " ", 0},
		{want, want, 0},
	} {
		_, err := tx.Exec(`UPDATE tutorial_pages SET content_md = $1 WHERE slug = 'seedance-video'`, tc.before)
		require.NoError(t, err)
		require.Equal(t, tc.updated, apply(followup))
		require.Equal(t, tc.after, body())
	}
}
