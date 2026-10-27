package harness

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A memory forget holds the project scope before purging task rows. Every
// professional plan path must wait there before it can lock those same rows;
// otherwise handoff, settlement or controls can deadlock with that forget.
func TestProfessionalContextPGPlanLocksMemoryBeforeTaskRows(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("lock fixture dispatched a provider request")
		http.Error(w, "unexpected", 500)
	}))
	defer provider.Close()
	f := professionalContextAdmit(t, provider)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	memory, err := f.store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer memory.Rollback(context.Background())
	if err = lockMemoryProjectTx(ctx, memory, f.scope.WorkspaceID, f.scope.ProjectID); err != nil {
		t.Fatal(err)
	}
	var blocker int
	if err = memory.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		tx, err := f.store.Pool.Begin(ctx)
		if err != nil {
			done <- err
			return
		}
		defer tx.Rollback(context.Background())
		if _, err = lockProduction(ctx, tx, f.admitted.PlanID); err == nil {
			_, err = tx.Exec(ctx, "SELECT id FROM production_tasks WHERE id=$1 FOR UPDATE", f.admitted.TaskID)
		}
		done <- err
	}()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		if err = f.store.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event='advisory' AND $1::int=ANY(pg_blocking_pids(pid)))", blocker).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err = <-done:
			t.Fatalf("plan path bypassed the memory scope before task locks: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
	// While the plan path waits for memory, the task must still be available to
	// the erasure transaction rather than held by the waiting consumer.
	observer, err := f.store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = observer.Exec(ctx, "SELECT id FROM production_tasks WHERE id=$1 FOR UPDATE NOWAIT", f.admitted.TaskID); err != nil {
		observer.Rollback(context.Background())
		t.Fatal("waiting plan retained a task lock", err)
	}
	if err = observer.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err = memory.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(fmt.Errorf("plan did not continue after memory release: %w", err))
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
