package harness

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func waitImageBatchBlockedBy(t *testing.T, pool *pgxpool.Pool, pid uint32) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid))`, pid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("batch never reached the held real row lock")
}
func TestImageBatchLockOrderWithProjectFirstWriterAndMembershipRevoke(t *testing.T) {
	t.Run("project-first-existing-FK-write", func(t *testing.T) {
		f := newImageBatchFixture(t)
		f.tier(t, "chenghuai")
		in := f.body(t, 2)
		ctx := context.Background()
		old, err := f.store.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer old.Rollback(ctx)
		if _, err = old.Exec(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.project.ID); err != nil {
			t.Fatal(err)
		}
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- f.post(t, in) }()
		waitImageBatchBlockedBy(t, f.store.Pool, old.Conn().PgConn().PID())
		// A real existing project-first branch insert needs the workspace FK's KEY
		// SHARE. Batch's NO KEY UPDATE permits it instead of creating a lock cycle.
		limit, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if _, err = old.Exec(limit, `INSERT INTO branches(id,workspace_id,project_id,name,board_id,timeline_id) VALUES($1,$2,$3,'old project-first writer',$4,$5)`, uuid.NewString(), f.p.WorkspaceID, f.project.ID, uuid.NewString(), uuid.NewString()); err != nil {
			t.Fatal("FK insert deadlocked with batch", err)
		}
		if err = old.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case rec := <-done:
			if got := batchReceipt(t, rec); got.State != "accepted" {
				t.Fatal(got)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("batch failed to finish after old writer committed")
		}
		f.counts(t, 2, 2, 2, 0)
	})
	t.Run("workspace-first-membership-writer", func(t *testing.T) {
		f := newImageBatchFixture(t)
		f.tier(t, "chenghuai")
		in := f.body(t, 2)
		ctx := context.Background()
		writer, err := f.store.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Rollback(ctx)
		if _, err = writer.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, f.p.WorkspaceID); err != nil {
			t.Fatal(err)
		}
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- f.post(t, in) }()
		waitImageBatchBlockedBy(t, f.store.Pool, writer.Conn().PgConn().PID())
		if _, err = writer.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
			t.Fatal(err)
		}
		if err = writer.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case rec := <-done:
			if rec.Code != 403 {
				t.Fatal(rec.Code, rec.Body.String())
			}
		case <-time.After(4 * time.Second):
			t.Fatal("batch did not observe committed revoke")
		}
		f.counts(t, 0, 0, 0, 0)
	})
}

func TestImageBatchForgedPersistedBindingCannotBorrowCapacity(t *testing.T) {
	f := newImageBatchFixture(t)
	in := f.accepted(t)
	ctx := context.Background()
	id := in.Items[0].ID
	if _, err := f.store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{imageBatch}',(SELECT sibling.data->'imageBatch' FROM runtime_runs sibling WHERE sibling.id=$2)) WHERE id=$1`, id, in.Items[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.Repo.Transition(ctx, id, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := f.a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != 0 {
		t.Fatal("forged binding called provider", result)
	}
	var attempts int
	if err = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("forged binding made attempt", attempts, err)
	}
	f.counts(t, 2, 2, 2, 0)
	run, err := f.a.Repo.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	_, cancelErr := f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: id, Kind: "cancel", ExpectedPlanRevision: run.PlanRevision})
	f.counts(t, 2, 2, 2, 0)
	if cancelErr == nil {
		t.Fatal("forged binding allowed cancellation to clear sibling capacity")
	}
}
