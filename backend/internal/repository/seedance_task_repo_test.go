package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSeedanceRepoInsertConflictNeverRebinds(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := NewOpenAIVideoTaskRepository(db)
	in := &service.OpenAIVideoTaskUpsertInput{TaskID: "seedance:task-1", Provider: service.OpenAIVideoTaskProviderArk, AccountID: 9, APIKeyID: 3, UserID: 2, Model: "video"}
	for _, invalid := range [][]byte{nil, {}, []byte(`null`), []byte(`[]`), []byte(`{`)} {
		in.SubmitResponse = invalid
		_, err := r.UpsertSubmitted(context.Background(), in)
		require.Error(t, err)
	}
	in.SubmitResponse = []byte(`{"version":1,"task_id":"seedance:task-1"}`)
	mock.ExpectQuery(`INSERT INTO openai_video_tasks .* ON CONFLICT \(provider, task_id\) DO NOTHING RETURNING`).WithArgs(in.TaskID, "ark", int64(2), int64(3), nil, int64(9), "video", nil, nil, nil, nil, nil, nil, nil, "submitted", "pending", float64(0), float64(0), float64(0), nil, string(in.SubmitResponse)).WillReturnError(sql.ErrNoRows)
	_, err = r.UpsertSubmitted(context.Background(), in)
	require.ErrorIs(t, err, service.ErrSeedanceTaskConflict)
	_, err = r.BindSubmitted(context.Background(), in.TaskID, in)
	require.ErrorIs(t, err, service.ErrSeedanceTaskConflict)
	_, err = r.ReserveBalance(context.Background(), in)
	require.Error(t, err)
	// APIMart keeps its existing upsert semantics and separate provider key.
	in.Provider = service.OpenAIVideoTaskProviderOpenAI
	mock.ExpectQuery(`INSERT INTO openai_video_tasks .* ON CONFLICT \(provider, task_id\) DO UPDATE SET user_id = EXCLUDED.user_id`).WillReturnError(sql.ErrNoRows)
	_, err = r.UpsertSubmitted(context.Background(), in)
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSeedanceRepoReadPreservesSQLNullVersusJSONNull(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	columns := strings.Split(strings.Join(strings.Fields(openAIVideoTaskColumns), ""), ",")
	for _, body := range []driver.Value{nil, []byte(`null`), []byte(`{"version":1}`)} {
		row := sqlmock.NewRows(columns).AddRow(int64(1), "seedance:task-1", "ark", int64(2), int64(3), nil, int64(9), "video", nil, nil, nil, nil, nil, nil, nil, "submitted", "pending", float64(0), float64(0), float64(0), nil, nil, body, nil, time.Now(), time.Now(), nil, nil)
		mock.ExpectQuery(`SELECT .* FROM openai_video_tasks WHERE provider`).WithArgs("ark", "seedance:task-1").WillReturnRows(row)
		task, err := NewOpenAIVideoTaskRepository(db).GetByTaskID(context.Background(), "ark", "seedance:task-1")
		require.NoError(t, err)
		if body == nil {
			require.Nil(t, task.SubmitResponse)
		} else {
			require.Equal(t, body, task.SubmitResponse)
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSeedanceRepoAppliedLogRequiredAndFirstTerminalEvidenceWins(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := NewOpenAIVideoTaskRepository(db)
	ctx := context.Background()
	const id = "seedance:task-1"
	in := &service.OpenAIVideoTaskStatusUpdate{TaskID: id, Provider: "ark", Status: "succeeded", BillingStatus: "pending", LastStatusResponse: []byte(`{"id":"task-1","status":"succeeded","usage":{"completion_tokens":5}}`)}
	mock.ExpectQuery(`UPDATE openai_video_tasks SET .* WHERE provider=\$1 AND task_id=\$2 AND completed_at IS NULL`).WithArgs("ark", id, "succeeded", string(in.LastStatusResponse), "pending").WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT .* FROM openai_video_tasks WHERE provider = \$1 AND task_id = \$2`).WithArgs("ark", id).WillReturnError(sql.ErrNoRows)
	_, err = r.UpdateStatus(ctx, in)
	require.ErrorIs(t, err, sql.ErrNoRows)
	in.SettlementRequestID = id
	mock.ExpectQuery(`UPDATE openai_video_tasks t SET .* t.billing_status='pending' AND EXISTS \(SELECT 1 FROM usage_logs l WHERE l.api_key_id=t.api_key_id AND l.request_id=\$3 AND l.billing_status='applied'\)`).WithArgs("ark", id, id).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT .* FROM openai_video_tasks WHERE provider = \$1 AND task_id = \$2`).WithArgs("ark", id).WillReturnError(sql.ErrNoRows)
	_, err = r.UpdateStatus(ctx, in)
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.NoError(t, mock.ExpectationsWereMet())
}
