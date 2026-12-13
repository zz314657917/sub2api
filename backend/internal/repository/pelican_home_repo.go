package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// An old client's read-modify-write must not restore a grant revoked by a
// concurrent administrator on another API instance. The settings trigger runs
// in this same statement's transaction.
func (r *pelicanTestRepository) CompareAndSetPelicanSettings(ctx context.Context, old string, missing bool, value string) error {
	var res sql.Result
	var err error
	if missing {
		res, err = r.db.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES($1,$2,NOW()) ON CONFLICT(key) DO NOTHING`, service.PelicanTestSettingsKey, value)
	} else {
		res, err = r.db.ExecContext(ctx, `UPDATE settings SET value=$2,updated_at=NOW() WHERE key=$1 AND value=$3`, service.PelicanTestSettingsKey, value, old)
	}
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return service.ErrPelicanSettingsConflict
	}
	return err
}

// Reused for the list and the conditional image response. The live plan join
// prevents a plan moved to another group or cleared of a model from leaking.
const visibleHomeCards = `SELECT h.group_id,c.model,c.round_number,c.tested_at,c.latency_ms,c.digest,c.png
 FROM pelican_home_cards c JOIN pelican_home_plans h USING(grant_id)
 JOIN groups g ON g.id=h.group_id AND g.deleted_at IS NULL AND g.status='active'
 JOIN pelican_test_plans p ON p.id=h.plan_id AND p.home_visible AND c.plan_id=p.id AND p.group_id=h.group_id AND c.model=ANY(p.model_ids)
 JOIN pelican_home_state s ON s.singleton AND s.enabled`

func (r *pelicanTestRepository) HomeManifest(ctx context.Context) (service.PelicanHomeManifest, error) {
	out := service.PelicanHomeManifest{Groups: []service.PelicanHomeGroup{}}
	rows, err := r.db.QueryContext(ctx, `WITH visible_plans AS (
 SELECT h.group_id,h.grant_id,h.plan_id,g.name,p.model_ids
 FROM pelican_home_plans h JOIN groups g ON g.id=h.group_id AND g.deleted_at IS NULL AND g.status='active'
 JOIN pelican_test_plans p ON p.id=h.plan_id AND p.group_id=h.group_id AND p.home_visible
 JOIN pelican_home_state s ON s.singleton AND s.enabled
), entries AS (
 SELECT group_id,model,round_number,tested_at,latency_ms,digest FROM (`+visibleHomeCards+`) c
 UNION ALL
 SELECT h.group_id,m.model,GREATEST(1,r.run_generation),r.finished_at,r.latency_ms,NULL::text
 FROM visible_plans h CROSS JOIN LATERAL unnest(h.model_ids) m(model)
 CROSS JOIN LATERAL (SELECT status,finished_at,latency_ms,run_generation FROM pelican_test_results
   WHERE plan_id=h.plan_id AND group_id=h.group_id AND model_id=m.model AND finished_at IS NOT NULL
   ORDER BY finished_at DESC NULLS LAST,id DESC LIMIT 1) r
 WHERE r.status='failed'
)
 SELECT s.enabled,g.group_id,g.name,c.model,c.round_number,c.tested_at,c.latency_ms,c.digest FROM pelican_home_state s
 LEFT JOIN (SELECT DISTINCT group_id,name FROM visible_plans) g ON s.enabled
 LEFT JOIN entries c USING(group_id) WHERE s.singleton ORDER BY g.group_id,c.tested_at DESC NULLS LAST,c.model,c.digest`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var prev int64
	for rows.Next() {
		var id, round, latency sql.NullInt64
		var label, model, digest sql.NullString
		var tested sql.NullTime
		if err = rows.Scan(&out.Enabled, &id, &label, &model, &round, &tested, &latency, &digest); err != nil {
			return out, err
		}
		if !id.Valid {
			continue
		}
		if id.Int64 != prev {
			out.Groups = append(out.Groups, service.PelicanHomeGroup{Label: label.String, Results: []service.PelicanHomeResult{}})
			prev = id.Int64
		}
		if model.Valid {
			g := &out.Groups[len(out.Groups)-1]
			result := service.PelicanHomeResult{Model: model.String, Round: round.Int64, TestedAt: tested.Time.UTC(), LatencyMS: latency.Int64, Failed: !digest.Valid}
			if digest.Valid {
				result.ImageURL = service.PelicanHomeImagePrefix + digest.String + ".png"
			}
			g.Results = append(g.Results, result)
		}
	}
	return out, rows.Err()
}
func (r *pelicanTestRepository) HomeImage(ctx context.Context, digest string, metadataOnly bool) ([]byte, error) {
	var b []byte
	err := r.db.QueryRowContext(ctx, `SELECT CASE WHEN $2 THEN NULL::bytea ELSE png END FROM (`+visibleHomeCards+`) v WHERE digest=$1`, digest, metadataOnly).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPelicanNotFound
	}
	return b, err
}

// Only the newest success per opted-in plan/model; a failed render cannot
// alter the old projection. The HTML is not fetched by the pending-job scan.
const homeCandidates = `SELECT h.grant_id,h.group_id,m.model,r.id,r.plan_id,r.finished_at,r.latency_ms,r.run_generation
 FROM pelican_home_plans h JOIN groups g ON g.id=h.group_id AND g.deleted_at IS NULL AND g.status='active'
 JOIN pelican_home_state s ON s.singleton AND s.enabled
 JOIN pelican_test_plans p ON p.id=h.plan_id AND p.group_id=h.group_id AND p.home_visible
 CROSS JOIN LATERAL unnest(p.model_ids) m(model)
 CROSS JOIN LATERAL (SELECT r.id,r.plan_id,r.finished_at,r.latency_ms,r.run_generation FROM pelican_test_results r
 WHERE r.plan_id=h.plan_id AND r.group_id=h.group_id AND r.model_id=m.model AND r.status='success' AND r.finished_at IS NOT NULL
 ORDER BY r.finished_at DESC NULLS LAST,r.id DESC LIMIT 1) r
 LEFT JOIN pelican_home_cards c ON c.grant_id=h.grant_id AND c.model=m.model
 WHERE (r.id,$1::text) IS DISTINCT FROM (c.result_id,c.render_version)`

func (r *pelicanTestRepository) PendingHomeJobs(ctx context.Context, version string) ([]service.PelicanHomeJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT grant_id,id,model FROM (`+homeCandidates+`) candidates ORDER BY grant_id,model`, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []service.PelicanHomeJob
	for rows.Next() {
		var j service.PelicanHomeJob
		if err = rows.Scan(&j.GrantID, &j.ResultID, &j.Model); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

const selectedHomeJob = ` FROM (` + homeCandidates + `) j WHERE j.grant_id=$2 AND j.id=$3 AND j.model=$4`

func (r *pelicanTestRepository) RenderHomeJob(ctx context.Context, job service.PelicanHomeJob, version string, render service.PelicanHomeRender) error {
	// One renderer call across all API replicas. Do not lock any grant, plan,
	// result or settings row while waiting for the external renderer.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lock bool
	if err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(1936745001,269)`).Scan(&lock); err != nil {
		return err
	}
	if !lock {
		return service.ErrPelicanHomeRenderBusy
	}
	args := []any{version, job.GrantID, job.ResultID, job.Model}
	var html string
	err = tx.QueryRowContext(ctx, `SELECT (SELECT html FROM pelican_test_results WHERE id=j.id)`+selectedHomeJob, args...).Scan(&html)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := render(ctx, html)
	if err != nil {
		return err
	}
	if len(b) == 0 || len(b) > 2<<20 {
		return errors.New("invalid thumbnail size")
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%d:%d:%s:", job.GrantID, job.ResultID, version)
	hash.Write(b)
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	// A fresh READ COMMITTED statement fences withdrawal/reapproval, competing
	// successes, plan edits, and already-published versions after rendering.
	_, err = tx.ExecContext(ctx, `INSERT INTO pelican_home_cards(grant_id,model,result_id,plan_id,render_version,round_number,tested_at,latency_ms,digest,png)
 SELECT j.grant_id,j.model,j.id,j.plan_id,$1,COALESCE(NULLIF(j.run_generation,0),
 (SELECT count(*) FROM pelican_test_results hist WHERE hist.plan_id=j.plan_id AND hist.group_id=j.group_id AND hist.model_id=j.model AND (hist.finished_at IS NULL OR (hist.finished_at,hist.id)<=(j.finished_at,j.id)))),j.finished_at,j.latency_ms,$5,$6`+selectedHomeJob+`
 ON CONFLICT(grant_id,model) DO UPDATE SET result_id=EXCLUDED.result_id,plan_id=EXCLUDED.plan_id,render_version=EXCLUDED.render_version,round_number=EXCLUDED.round_number,tested_at=EXCLUDED.tested_at,latency_ms=EXCLUDED.latency_ms,digest=EXCLUDED.digest,png=EXCLUDED.png`, append(args, digest, b)...)
	if err != nil {
		return err
	}
	return tx.Commit()
}

var _ service.PelicanHomeReader = (*pelicanTestRepository)(nil)
var _ service.PelicanHomeWorkerRepository = (*pelicanTestRepository)(nil)
