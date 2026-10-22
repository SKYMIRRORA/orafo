package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PurgeLoop is a recoverable payload-cleanup scan. It never schedules creative work.
func (a *Activities) PurgeLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	workspaceSweep := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = a.PurgeOnce(ctx)
			if time.Since(workspaceSweep) >= time.Minute {
				_, _ = a.Repo.CollectExpiredExecutionCheckpointFiles(ctx)
				workspaceSweep = time.Now()
			}
		}
	}
}
func (a *Activities) PurgeOnce(ctx context.Context) error {
	rows, e := a.Repo.Pool.Query(ctx, `SELECT operation_id FROM runtime_payload_purge WHERE completed_at IS NULL ORDER BY requested_at LIMIT 100`)
	if e != nil {
		return e
	}
	ops := []string{}
	for rows.Next() {
		var op string
		if e = rows.Scan(&op); e != nil {
			rows.Close()
			return e
		}
		ops = append(ops, op)
	}
	rows.Close()
	for _, op := range ops {
		if strings.ContainsAny(op, "/\\") || strings.Contains(op, "..") {
			return &RuntimeError{"PAYLOAD_PATH_INVALID", "Invalid operation identifier"}
		}
		path := a.spoolPath(op)
		root, e := filepath.Abs(a.SpoolRoot)
		if e != nil {
			return e
		}
		absolute, e := filepath.Abs(path)
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(root, absolute)
		if e != nil || strings.HasPrefix(rel, "..") {
			return &RuntimeError{"PAYLOAD_PATH_INVALID", "Purge target outside spool root"}
		}
		e = os.Remove(absolute)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			_, _ = a.Repo.Pool.Exec(ctx, `UPDATE runtime_payload_purge SET last_error='Local spool removal failed; cleanup will retry' WHERE operation_id=$1`, op)
			continue
		}
		var experiment bool
		if e = a.Repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r JOIN runtime_payload_purge p ON p.run_id=r.id WHERE p.operation_id=$1 AND r.data ? 'experiment')`, op).Scan(&experiment); e != nil {
			return e
		}
		if experiment {
			_, e = a.Repo.Pool.Exec(ctx, `UPDATE runtime_prompt_experiment_results SET content=''::bytea,deleted=true WHERE sample_id IN(SELECT s.id FROM runtime_prompt_experiment_samples s JOIN runtime_payload_purge p ON p.run_id=s.run_id WHERE p.operation_id=$1)`, op)
			if e != nil {
				return e
			}
		}
		_, e = a.Repo.Pool.Exec(ctx, `UPDATE runtime_payload_purge SET completed_at=now(),last_error='' WHERE operation_id=$1`, op)
		if e != nil {
			return e
		}
	}
	return nil
}
func (r *Repository) PayloadDeleted(ctx context.Context, op string) (bool, error) {
	var deleted bool
	e := r.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE operation_id=$1)`, op).Scan(&deleted)
	return deleted, e
}
