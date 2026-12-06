package repository

import (
	"context"
	"github.com/d3l4var/Newsavar/internal/collector/service"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type RunRepository struct{ DB *pgxpool.Pool }

func (r RunRepository) StartRun(ctx context.Context, source string, started time.Time) (int64, error) {
	var id int64
	err := r.DB.QueryRow(ctx, `INSERT INTO collector_runs(source_id,status,started_at) SELECT id,'running',$2 FROM sources WHERE slug=$1 RETURNING id`, source, started).Scan(&id)
	return id, err
}
func (r RunRepository) FinishRun(ctx context.Context, id int64, res service.RunResult, runErr error) error {
	if id == 0 {
		return nil
	}
	// The caller context may already be canceled mid-run (e.g. an HTTP client
	// dropped the request). The run outcome must still be recorded, so write
	// with a detached short-lived context.
	writeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := r.DB.Exec(writeCtx, `UPDATE collector_runs SET status=$2,finished_at=$3,items_seen=$4,items_stored=$5,items_skipped=$6,error=$7 WHERE id=$1`, id, runStatus(runErr), res.FinishedAt, res.ItemsSeen, res.ItemsStored, res.ItemsSkipped, errorText(runErr))
	return err
}
func runStatus(err error) string {
	if err != nil {
		return "failed"
	}
	return "completed"
}
func errorText(err error) any {
	if err == nil {
		return nil
	}
	return err.Error()
}

var _ service.RunRecorder = RunRepository{}
