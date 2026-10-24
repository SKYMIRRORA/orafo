package harness

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
)

func TestDramaMemoryPGScopeWaitRechecksProjectInvalidation(t *testing.T) {
	for _, mode := range []string{"admission", "bound_context"} {
		t.Run(mode, func(t *testing.T) {
			a, store, principal, project, create := productionFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			target, other := create("原任务固定正文"), create("另一个目标")
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			definition := creativeTeamTestDefinition("episode_writer", "只用固定原来源；项目记忆须当前有效。")
			definition.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
			creativeTeamTestPublish(t, store, principal, definition, 0, 0)
			memoryTestCreate(t, a.Repo, scope, "tone", "original quiet tone", memoryTestContext(project.BranchID, target))
			preview, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"})
			if err != nil || preview.Selection == nil {
				t.Fatal(preview, err)
			}
			in := dramaE2EPrepare(target, "episode.draft")
			in.Goal, in.MemoryRetrieval = "tone", &preview.Selection.Pin
			configuration := strings.Repeat("a", 64)
			prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
			if err != nil {
				t.Fatal(err)
			}
			admit := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: in.Budget.MaxSteps, ApproveOutputTokensPerCall: in.Budget.MaxOutputTokens}
			var run Run
			var task string
			if mode == "bound_context" {
				receipt, err := a.Repo.AdmitDrama(ctx, scope, admit, configuration)
				if err != nil {
					t.Fatal(err)
				}
				task = receipt.TaskID
				run, err = a.Repo.Get(ctx, receipt.RunID)
				if err != nil {
					t.Fatal(err)
				}
			}
			var before int
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&before); err != nil {
				t.Fatal(err)
			}
			mutation, err := store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer mutation.Rollback(context.Background())
			if err = lockMemoryProjectTx(ctx, mutation, scope.WorkspaceID, scope.ProjectID); err != nil {
				t.Fatal(err)
			}
			var blocker int
			if err = mutation.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				if mode == "admission" {
					_, err := a.Repo.AdmitDrama(ctx, scope, admit, configuration)
					done <- err
					return
				}
				_, err := a.Repo.DramaContext(ctx, run)
				done <- err
			}()
			// Wait for an observed PostgreSQL lock dependency, not a presumed
			// scheduler delay. The owner transaction has only the memory lock.
			ticker := time.NewTicker(5 * time.Millisecond)
			defer ticker.Stop()
			for {
				var waiting bool
				if err = store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event='advisory' AND $1::int=ANY(pg_blocking_pids(pid)))`, blocker).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				select {
				case err := <-done:
					t.Fatal("operation did not wait on the original memory lock", err)
				case <-ctx.Done():
					t.Fatal("memory lock wait was not observed", ctx.Err())
				case <-ticker.C:
				}
			}
			_, err = createMemoryTx(ctx, mutation, MemoryEntry{ID: uuid.NewString(), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: "preference", Predicate: "unrelated", Value: "other target candidate", Source: "explicit author", Status: "candidate", Context: memoryTestContext(project.BranchID, other)})
			if err != nil {
				t.Fatal(err)
			}
			// The candidate is outside the original retrieval's target. Its
			// digest remains equal, so only the current project flag can reject.
			digest, err := currentMemoryScopeDigest(ctx, mutation, scope, *preview.Retrieval.Request)
			if err != nil || digest != preview.Selection.ScopeDigest {
				t.Fatal("fixture changed the narrow retrieval set", digest, err)
			}
			if err = mutation.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case err = <-done:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			var failure *RuntimeError
			if err == nil || !errors.As(err, &failure) {
				t.Fatal("stale project binding continued after the wait", err)
			}
			if mode == "admission" && failure.Code != "DRAMA_MEMORY_STALE" {
				t.Fatal(failure)
			}
			var after int
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&after); err != nil || after != before {
				t.Fatal("rejected wait created a replacement Run", before, after, err)
			}
			var invalidated bool
			if mode == "admission" {
				err = store.Pool.QueryRow(ctx, `SELECT (snapshot->>'memoryInvalidated')::boolean FROM drama_agent_prepares WHERE command_id=$1`, prepared.CommandID).Scan(&invalidated)
			} else {
				err = store.Pool.QueryRow(ctx, `SELECT (binding->>'memoryInvalidated')::boolean FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=1`, task).Scan(&invalidated)
			}
			if err != nil || !invalidated {
				t.Fatal("original durable invalidation was lost", err)
			}
		})
	}
}
