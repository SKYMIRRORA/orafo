package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
)

func TestDramaMemoryPGInheritanceWaitReadsCurrentProducerInvalidation(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	target, other := create("林青把信封放在桌边，伸出的手停了一下。"), create("另一个目标的独立正文。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	definition := creativeTeamTestDefinition("episode_writer", "仅使用原来源和明确确认的项目软经验；候选不采用。")
	definition.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	creativeTeamTestPublish(t, store, principal, definition, 0, 0)
	memoryTestCreate(t, a.Repo, scope, "tone", "original restrained tone", memoryTestContext(project.BranchID, target))
	preview, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"})
	if err != nil || preview.Selection == nil || !preview.Usable || len(preview.Selection.Entries) != 1 {
		t.Fatal("actual producer retrieval unavailable", preview, err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "invalid original producer request", 400)
			return
		}
		digest := ""
		for _, message := range request.Messages {
			var contract map[string]any
			if message.Role == "user" && json.Unmarshal([]byte(message.Content), &contract) == nil && contract["taskType"] == "episode.draft" {
				digest, _ = contract["inputDigest"].(string)
			}
		}
		if digest == "" || !strings.Contains(string(marshal(request.Messages)), "original restrained tone") {
			http.Error(w, "missing original fixed producer memory", 400)
			return
		}
		switch n := calls.Add(1); n {
		case 1:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("producer-read", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"})}, "")
		case 2:
			if len(canvasObservedTool(t, request.Messages, "producer-read")) == 0 {
				http.Error(w, "missing actual source receipt", 400)
				return
			}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("producer-proposal", "drama_script_draft_propose", map[string]any{"expectedInputDigest": digest, "payload": dramaE2EDraftPayload()})}, "")
		case 3:
			if canvasObservedTool(t, request.Messages, "producer-proposal")["proposalRefId"] == nil {
				http.Error(w, "missing actual proposal receipt", 400)
				return
			}
			canvasMockReply(w, n, nil, dramaE2ERoleResult("episode.draft", digest, dramaE2EDraftPayload()))
		default:
			http.Error(w, "no extra producer or downstream dispatch", 500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	writer := dramaE2EPrepare(target, "episode.draft")
	writer.Goal, writer.MemoryRetrieval = "tone", &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, writer, configuration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 {
		t.Fatal("real producer dispatch missing", tick, err)
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 3; step++ {
		result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
		want := "continue"
		if step == 3 {
			want = "completed"
		}
		if err != nil || result.Outcome != want {
			t.Fatal("real producer did not finish", step, result, err)
		}
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, tick.Dispatch[0]); err != nil {
		t.Fatal(err)
	}
	plan, err := a.Repo.Production(ctx, admitted.PlanID)
	if err != nil || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || calls.Load() != 3 {
		t.Fatal("real producer artifact missing", plan, err, calls.Load())
	}
	// The reviewer has its default disabled direct-memory policy. A first
	// preparation proves that real producer lineage alone is supported.
	review := dramaE2EPrepare(target, "script.audit")
	review.PlanID, review.ExpectedPlanRevision, review.CandidateArtifactID = plan.ID, plan.Revision, plan.Artifacts[0].ID
	if review.MemoryRetrieval != nil {
		t.Fatal("race fixture must not add a direct retrieval")
	}
	baseline, err := a.Repo.PrepareDrama(ctx, scope, review, configuration)
	if err != nil || len(baseline.MemorySelections) != 1 || !baseline.MemorySelections[0].Inherited {
		t.Fatal("zero-direct producer lineage was not exercised", baseline, err)
	}
	review.CommandID = uuid.NewString()
	var beforePrepares, beforeRuns int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM runtime_runs)`).Scan(&beforePrepares, &beforeRuns); err != nil {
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
	go func() { _, err := a.Repo.PrepareDrama(ctx, scope, review, configuration); done <- err }()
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
			t.Fatal("downstream preparation did not wait on the memory lock", err)
		case <-ctx.Done():
			t.Fatal("actual memory lock wait not observed", ctx.Err())
		case <-ticker.C:
		}
	}
	if _, err = createMemoryTx(ctx, mutation, MemoryEntry{ID: uuid.NewString(), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: "preference", Predicate: "unrelated", Value: "another target candidate", Source: "explicit author", Status: "candidate", Context: memoryTestContext(project.BranchID, other)}); err != nil {
		t.Fatal(err)
	}
	digest, err := currentMemoryScopeDigest(ctx, mutation, scope, *preview.Retrieval.Request)
	if err != nil || digest != preview.Selection.ScopeDigest {
		t.Fatal("other target unexpectedly changed the original narrow digest", digest, err)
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
	if !errors.As(err, &failure) || failure.Code != "DRAMA_MEMORY_STALE" {
		t.Fatal("old producer flags crossed a project-wide invalidation", err)
	}
	var afterPrepares, afterRuns int
	var invalidated bool
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM runtime_runs),COALESCE((binding->>'memoryInvalidated')::boolean,false) FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, admitted.TaskID, admitted.Generation).Scan(&afterPrepares, &afterRuns, &invalidated); err != nil || afterPrepares != beforePrepares || afterRuns != beforeRuns || !invalidated || calls.Load() != 3 {
		t.Fatal("rejected inheritance created a preparation/Run or lost invalidation", beforePrepares, afterPrepares, beforeRuns, afterRuns, invalidated, calls.Load(), err)
	}
}
