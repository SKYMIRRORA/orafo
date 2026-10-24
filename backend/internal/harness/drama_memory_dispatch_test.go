package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
)

func TestDramaMemoryPGMutationDuringMeterNeverDispatches(t *testing.T) {
	for _, action := range []string{"disable", "forget"} {
		t.Run(action, func(t *testing.T) {
			a, s, p, project, create := productionFixture(t)
			ctx := context.Background()
			target := create("她把信封放回桌上。")
			calls := 0
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.Error(w, "must not dispatch", 500) }))
			defer provider.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "memory-loopback", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
			_, route, err := a.Gateway.MethodConfiguration("text.generate")
			if err != nil {
				t.Fatal(err)
			}
			d := creativeTeamTestDefinition("episode_writer", "使用原固定输入，记忆是可撤回的软偏好。")
			d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
			creativeTeamTestPublish(t, s, p, d, 0, 0)
			scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
			note, err := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Action: "create", MemoryID: uuid.NewString(), Entry: &DramaMemoryCreateEntry{Kind: "preference", Predicate: "tone", Value: "quiet tone-memory-send-fence", Source: "author", Status: "confirmed"}})
			if err != nil {
				t.Fatal(err)
			}
			preview, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"})
			if err != nil || !preview.Usable || preview.Selection == nil {
				t.Fatal(preview, err)
			}
			in := dramaE2EPrepare(target, "episode.draft")
			in.Goal = "tone"
			in.MemoryRetrieval = &preview.Selection.Pin
			prepared, err := a.Repo.PrepareDrama(ctx, scope, in, route)
			if err != nil {
				t.Fatal(err)
			}
			admitted := dramaE2EAdmit(t, a, scope, prepared, route)
			meter := &councilRevokingMeter{revoke: func() {
				_, err := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Action: action, MemoryID: note.MemoryID, ExpectedRevision: note.Revision})
				if err != nil {
					t.Fatal(err)
				}
			}}
			a.Meter = meter
			if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
				t.Fatal(err)
			}
			result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
			if err != nil || calls != 0 || result.Outcome != "failed" || meter.released != 1 {
				t.Fatalf("result=%+v err=%v calls=%d meter=%+v", result, err, calls, meter)
			}
			attempt, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
			if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal(attempt, err)
			}
		})
	}
}

func TestDramaMemoryPGForgottenUnknownKeepsOriginalAttempt(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("保持原未知回执。")
	calls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		c, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = c.Close()
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "memory-loopback", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
	_, route, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	d := creativeTeamTestDefinition("episode_writer", "保持原身份与固定资料。")
	d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	creativeTeamTestPublish(t, s, p, d, 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	note, err := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Action: "create", MemoryID: uuid.NewString(), Entry: &DramaMemoryCreateEntry{Kind: "lesson", Predicate: "tone", Value: "private-tone-unknown-memory", Source: "author", Status: "confirmed"}})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"})
	if err != nil || preview.Selection == nil {
		t.Fatal(preview, err)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal = "tone"
	in.MemoryRetrieval = &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, route)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, route)
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	first, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || first.Outcome != "unknown_outcome" || calls != 1 {
		t.Fatal(first, err, calls)
	}
	before, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Action: "forget", MemoryID: note.MemoryID, ExpectedRevision: note.Revision})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || replay.Outcome != "unknown_outcome" || calls != 1 {
		t.Fatal("original unknown changed or re-sent", replay, err, calls)
	}
	after, err := a.Repo.Attempt(ctx, before.OperationID)
	if err != nil || after.OperationID != before.OperationID || after.Status != before.Status {
		t.Fatal(after, err)
	}
	var n int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, admitted.RunID).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

// A storage precondition models a completed worker whose Finish arrives after
// the author forgets its input. This checks actual settlement, not model quality.
func TestDramaMemoryPGLateFinishDoesNotRestoreForgottenBody(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("原稿保留。")
	d := creativeTeamTestDefinition("episode_writer", "保持固定来源。")
	d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	creativeTeamTestPublish(t, s, p, d, 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	note := memoryTestCreate(t, a.Repo, scope, "tone", "private-forgotten-finish-canary", nil)
	preview, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"})
	if err != nil || preview.Selection == nil {
		t.Fatal(preview, err)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal = "tone"
	in.MemoryRetrieval = &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded',result=$2 WHERE id=$1`, run.ID, marshal(gateway.Result{Text: "private-forgotten-finish-canary"})); err != nil {
		t.Fatal(err)
	}
	if err = a.Repo.UpdateMemory(ctx, p.WorkspaceID, project.ID, p.UserID, note.ID, note.Revision, "deleted", ""); err != nil {
		t.Fatal(err)
	}
	domain := run.ProductionDomain
	dispatch := ProductionDispatch{TaskID: admitted.TaskID, RunID: run.ID, Generation: admitted.Generation, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.Kind, InvocationID: domain.InvocationID, OperationID: domain.OperationID, ItemID: domain.ItemID}}
	for i := 0; i < 2; i++ {
		if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
			t.Fatal("forgotten late settlement must finish without body", err)
		}
	}
	var body string
	var passed bool
	var count int
	if err = s.Pool.QueryRow(ctx, `SELECT report::text,contract_passed FROM production_artifacts WHERE task_id=$1 AND generation=$2`, admitted.TaskID, admitted.Generation).Scan(&body, &passed); err != nil || passed || strings.Contains(body, note.Value) || !strings.Contains(body, "memoryPayloadDeleted") {
		t.Fatal(body, passed, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_artifacts WHERE task_id=$1`, admitted.TaskID).Scan(&count); err != nil || count != 1 {
		t.Fatal("late replay duplicated original artifact", count, err)
	}
}
