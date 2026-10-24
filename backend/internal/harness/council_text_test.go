package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func councilRuntimeFixture(t *testing.T) (*promptFixture, data.CouncilReport, Scope) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	now := time.Now()
	cfg := data.DefaultCouncilConfig()
	_, e := f.s.UpdateCouncilConfig(ctx, f.p, data.CouncilConfigInput{AIEnabled: true, DailyHour: cfg.DailyHour, Timezone: cfg.Timezone, MaxModelCalls: cfg.MaxModelCalls, MaxOutputTokens: cfg.MaxOutputTokens, ExpectedRevision: cfg.Revision}, now)
	if e != nil {
		t.Fatal(e)
	}
	day, _ := data.CouncilDay(cfg, now)
	report, claimed, e := f.s.ClaimCouncilReport(ctx, f.p, uuid.NewString(), day, "ai", now)
	if e != nil || !claimed {
		t.Fatal(report, claimed, e)
	}
	scope := Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID}
	return f, report, scope
}

func councilPausedDevelopmentFixture(t *testing.T) (*promptFixture, data.CouncilReport, Scope, string) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	now := time.Now()
	cfg, err := f.s.UpdateCouncilConfig(ctx, f.p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: true, AIEnabled: true, DailyHour: 0, Timezone: "Asia/Singapore", MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	day, _ := data.CouncilDay(cfg, now)
	report, claimed, err := f.s.ClaimCouncilReport(ctx, f.p, uuid.NewString(), day, "ai", now)
	if err != nil || !claimed {
		t.Fatal(claimed, err)
	}
	runID, actionID, executionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	report.DevelopmentAction = &data.CouncilDevelopmentAction{ReportID: report.ID, ActionID: actionID, ExecutionID: executionID}
	report.Actions = []data.CouncilAction{{ID: actionID, Title: "修复既有源码", Rationale: "限定改动并检查", Status: "in_progress", Revision: 2, Execution: &data.CouncilActionExecution{ID: executionID, State: "running", SchedulerReportID: report.ID, RunID: runID, RunIDs: []string{runID}, ChangedFiles: []string{}, Checks: []data.CouncilExecutionCheck{}, UpdatedAt: now.UTC().Format(time.RFC3339Nano)}}}
	if err = f.s.SaveCouncilReport(ctx, f.p, report); err != nil {
		t.Fatal(err)
	}
	scope := Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: report.ProjectID, BranchID: report.BranchID}
	if _, err = f.svc.EnsureCouncilTurn(ctx, scope, report.ID, runID, report.ID, "开发执行席", `{"action":"original"}`, 2000); err != nil {
		t.Fatal(err)
	}
	if _, err = f.a.Repo.Transition(ctx, runID, Running, ""); err != nil {
		t.Fatal(err)
	}
	paused, err := f.s.UpdateCouncilConfig(ctx, f.p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: false, AIEnabled: true, DailyHour: 0, Timezone: cfg.Timezone, MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: cfg.Revision}, now)
	if err != nil {
		t.Fatal(err)
	}
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: runID, Step: 1})
	if err != nil || step.Outcome != "blocked" || !strings.HasPrefix(step.Reason, "AUTH_REVOKED:") || f.calls.Load() != 0 {
		t.Fatal("real disabled gate did not pause before a provider attempt", step, err, f.calls.Load())
	}
	if _, err = f.a.Repo.Transition(ctx, runID, Pausing, step.Reason); err != nil {
		t.Fatal(err)
	}
	if _, err = f.a.Repo.Transition(ctx, runID, Paused, step.Reason); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.UpdateCouncilConfig(ctx, f.p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: true, AIEnabled: true, DailyHour: 0, Timezone: cfg.Timezone, MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: paused.Revision}, now); err != nil {
		t.Fatal(err)
	}
	return f, report, scope, runID
}

func TestCouncilDevelopmentPGResumesOnlyOriginalUnsubmittedGatePause(t *testing.T) {
	f, report, scope, runID := councilPausedDevelopmentFixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		run, err := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID)
		if err != nil || run.ID != runID || run.State != Paused {
			t.Fatal("original resume signal unavailable", run, err)
		}
	}
	var signals, inputs, attempts, runs int
	if err := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_outbox WHERE run_id=$1 AND kind='signal'),(SELECT count(*) FROM runtime_inputs WHERE run_id=$1 AND kind='resume'),(SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM runtime_runs WHERE data->>'councilReportId'=$2)`, runID, report.ID).Scan(&signals, &inputs, &attempts, &runs); err != nil || signals != 1 || inputs != 1 || attempts != 0 || runs != 1 {
		t.Fatal("duplicate resume or pre-resume dispatch", signals, inputs, attempts, runs, err)
	}
	var racers sync.WaitGroup
	raceErrors := make(chan error, 7)
	start := make(chan struct{})
	for i := 0; i < 6; i++ {
		racers.Add(1)
		go func() {
			defer racers.Done()
			<-start
			_, e := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID)
			raceErrors <- e
		}()
	}
	racers.Add(1)
	go func() { defer racers.Done(); <-start; _, e := f.a.Inspect(ctx, runID); raceErrors <- e }()
	close(start)
	racers.Wait()
	close(raceErrors)
	for e := range raceErrors {
		if e != nil {
			t.Fatal("ApplyInputs raced a duplicate original resume", e)
		}
	}
	// The existing workflow signal path calls Inspect/ApplyInputs, then advances
	// precisely this queued original Run. No fresh Run or operation is created.
	if inspected, err := f.a.Inspect(ctx, runID); err != nil || inspected.State != Queued {
		t.Fatal("ordinary workflow inspection did not apply resume", inspected, err)
	}
	if same, err := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID); err != nil || same.ID != runID || same.State != Queued {
		t.Fatal("ApplyInputs racing the second resume was not an idempotent original read", same, err)
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{executionEnabled}','false') WHERE workspace_id=$1`, scope.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if same, err := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID); err != nil || same.State != Queued {
		t.Fatal("disabled switch prevented an idempotent original read", same, err)
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{executionEnabled}','true') WHERE workspace_id=$1`, scope.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.Repo.Transition(ctx, runID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if same, err := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID); err != nil || same.State != Running {
		t.Fatal("already running original was not read idempotently", same, err)
	}
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: runID, Step: 1})
	if err != nil || step.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("original provider request was not dispatched once", step, err, f.calls.Load())
	}
	if _, err = f.a.Repo.Transition(ctx, runID, Succeeded, "actual original result"); err != nil {
		t.Fatal(err)
	}
	if same, err := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID); err != nil || same.State != Succeeded {
		t.Fatal("a completed original was not returned as a read", same, err)
	}
	original, found, err := f.svc.ReadCouncilTurn(ctx, scope, report.ID, runID)
	if err != nil || !found || original.ID != runID || original.State != Succeeded || f.calls.Load() != 1 {
		t.Fatal("original identity or single provider call lost", original, found, err)
	}
	if err := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_inputs WHERE run_id=$1 AND kind='resume'),(SELECT count(*) FROM runtime_outbox WHERE run_id=$1 AND kind='signal'),(SELECT count(*) FROM runtime_attempts WHERE run_id=$1)`, runID).Scan(&inputs, &signals, &attempts); err != nil || inputs != 1 || signals != 1 || attempts != 1 {
		t.Fatal("racing reads created another resume or attempt", inputs, signals, attempts, err)
	}
}

func TestCouncilDevelopmentPGResumeRejectsControlAttemptUnknownAndChangedAuthority(t *testing.T) {
	for _, name := range []string{"explicit pause", "attempt exists", "unknown outcome", "different scope", "different owner", "action deferred", "execution off", "unrelated pause"} {
		t.Run(name, func(t *testing.T) {
			f, report, scope, runID := councilPausedDevelopmentFixture(t)
			ctx := context.Background()
			want := "COUNCIL_RESUME_DENIED"
			var err error
			switch name {
			case "explicit pause":
				_, err = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET control='pause' WHERE id=$1`, runID)
			case "attempt exists":
				want = "COUNCIL_RESUME_UNSAFE"
				_, err = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'dispatching','{}','{}')`, runID+"-step-0001", runID)
			case "unknown outcome":
				want = "COUNCIL_RESUME_UNSAFE"
				_, err = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='waiting_external',reason='unknown_outcome' WHERE id=$1`, runID)
			case "different scope":
				scope.ProjectID = uuid.NewString()
			case "different owner":
				_, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID)
			case "action deferred":
				_, err = f.s.UpdateCouncilAction(ctx, f.p, report.ID, report.Actions[0].ID, data.CouncilActionInput{Status: "deferred", ExpectedRevision: 2}, time.Now())
			case "execution off":
				want = "COUNCIL_RESUME_WAIT"
				_, err = f.s.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{executionEnabled}','false') WHERE workspace_id=$1`, scope.WorkspaceID)
			case "unrelated pause":
				_, err = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET reason='MAX_STEPS_REACHED: original boundary' WHERE id=$1`, runID)
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID)
			var blocked *RuntimeError
			if !errors.As(err, &blocked) || blocked.Code != want {
				t.Fatalf("resume rejection %s: got %v want %s", name, err, want)
			}
			var count int
			if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_inputs WHERE run_id=$1 AND kind='resume'`, runID).Scan(&count); err != nil || count != 0 || f.calls.Load() != 0 {
				t.Fatal("unsafe resume produced an input or provider request", count, f.calls.Load(), err)
			}
		})
	}
}

func TestCouncilDevelopmentPGResumePreservesOriginalDeadline(t *testing.T) {
	f, report, scope, runID := councilPausedDevelopmentFixture(t)
	ctx := context.Background()
	if _, err := f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '6 minutes' WHERE id=$1`, runID); err != nil {
		t.Fatal(err)
	}
	original, err := f.a.Repo.Get(ctx, runID)
	if err != nil || original.State != Paused || original.Budget.MaxDurationSeconds != 300 || !f.a.Repo.Expired(original) {
		t.Fatal("fixture did not exceed the original wall-clock budget", original, err)
	}
	var initialOutbox int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1`, runID).Scan(&initialOutbox); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, err = f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID)
		var expired *RuntimeError
		if !errors.As(err, &expired) || expired.Code != "COUNCIL_RESUME_EXPIRED" {
			t.Fatal("expired pause accepted a resume", err)
		}
	}
	// An old unknown outcome must retain its unsafe classification. The
	// deadline cannot be used to turn an uncertain request into fresh work.
	if _, err = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='waiting_external',reason='unknown_outcome' WHERE id=$1`, runID); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID)
	var unsafe *RuntimeError
	if !errors.As(err, &unsafe) || unsafe.Code != "COUNCIL_RESUME_UNSAFE" {
		t.Fatal("an expired unknown result lost its original recovery boundary", err)
	}
	// Once a resume has already advanced, duplicate calls only read that
	// original state, including after its deadline or the live switch closes.
	if _, err = f.s.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{executionEnabled}','false') WHERE workspace_id=$1`, scope.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	for _, state := range []State{Queued, Running, Succeeded} {
		if _, err = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET state=$2 WHERE id=$1`, runID, state); err != nil {
			t.Fatal(err)
		}
		same, e := f.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report.ID, runID)
		if e != nil || same.ID != original.ID || same.State != state || !same.CreatedAt.Equal(original.CreatedAt) || same.Budget != original.Budget {
			t.Fatal("deadline changed an idempotent original read", same, e)
		}
	}
	var inputs, outbox, attempts, runs int
	if err = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_inputs WHERE run_id=$1),(SELECT count(*) FROM runtime_outbox WHERE run_id=$1),(SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM runtime_runs WHERE data->>'councilReportId'=$2)`, runID, report.ID).Scan(&inputs, &outbox, &attempts, &runs); err != nil || inputs != 0 || outbox != initialOutbox || attempts != 0 || runs != 1 || f.calls.Load() != 0 {
		t.Fatal("expired resume created input, outbox, attempt or provider work", inputs, outbox, initialOutbox, attempts, runs, f.calls.Load(), err)
	}
}

func TestCouncilTextPGOriginalRunPrivateScopeAndNoCreativeEffects(t *testing.T) {
	f, report, scope := councilRuntimeFixture(t)
	ctx := context.Background()
	id, session := uuid.NewString(), uuid.NewString()
	instruction, material := "独立判断，引用明确证据。", "冻结证据，禁止工具或记忆扩权。"
	wrongScope := scope
	wrongScope.ProjectID = uuid.NewString()
	if _, e := f.svc.EnsureCouncilTurn(ctx, wrongScope, report.ID, uuid.NewString(), session, instruction, material, 512); e == nil {
		t.Fatal("turn escaped report frozen project scope")
	}
	first, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, id, session, instruction, material, 512)
	if e != nil {
		t.Fatal(e)
	}
	second, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, id, session, instruction, material, 512)
	if e != nil || second.ID != first.ID {
		t.Fatal(second, e)
	}
	if first.CouncilReportID != report.ID || first.Modality != "text" || first.Mode != "discuss" || first.Scope.AllowGeneration || len(first.Scope.AllowedTools) != 0 || len(first.Scope.ObjectIDs) != 0 || first.Budget.MaxSteps != 1 || first.Budget.MaxImages != 0 || first.Budget.MaxVideos != 0 || first.Budget.MaxAudio != 0 {
		t.Fatal("scope expanded", first)
	}
	var runs, outbox int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM runtime_outbox WHERE run_id=$1)`, id).Scan(&runs, &outbox); e != nil || runs != 1 || outbox != 1 {
		t.Fatal(runs, outbox, e)
	}
	if _, e = f.svc.EnsureCouncilTurn(ctx, scope, report.ID, id, session, instruction, material+"改变", 512); e == nil {
		t.Fatal("same Run identity silently replaced prompt")
	}
	if w := f.http("GET", "/runs/"+id, nil); w.Code != 404 {
		t.Fatal("private council Run readable from ordinary route", w.Code, w.Body.String())
	}
	list := f.http("GET", "/runs?projectId="+f.project.ID+"&branchId="+f.project.BranchID, nil)
	if list.Code != 200 {
		t.Fatal(list.Code, list.Body.String())
	}
	var page struct {
		Runs []Run `json:"runs"`
	}
	if e = json.Unmarshal(list.Body.Bytes(), &page); e != nil || len(page.Runs) != 0 {
		t.Fatal(page, e)
	}
	canvas, e := f.a.Repo.canvasRunsList(ctx, scope, `{"cursor":"","limit":20}`)
	if e != nil {
		t.Fatal(e)
	}
	if items, ok := canvas["items"].([]map[string]any); !ok || len(items) != 0 {
		t.Fatal("private Run exposed to current_runs", canvas)
	}
	if _, e = f.a.Repo.canvasRunRead(ctx, scope, string(marshal(map[string]any{"runId": id, "offset": 0, "limit": 1000}))); e == nil {
		t.Fatal("private Run exposed by tool read")
	}
	_, personal := personalTestTurn(t, f.a, f.p, "查看当前项目原任务的状态", f.project.ID, f.project.BranchID, f.scope.ObjectIDs[0])
	personalResult, e := f.a.executePersonalTool(ctx, personal, canvasToolTestCall("current_runs_read", map[string]any{}))
	if e != nil || strings.Contains(personalResult.Content, id) || strings.Contains(personalResult.Content, `"denied":true`) {
		t.Fatal("personal current_runs exposed private Council Run or did not execute", personalResult, e)
	}
	view, e := f.s.CouncilOverview(ctx, f.p)
	if e != nil || view.Health.ActiveRuns != 1 {
		t.Fatal("council work inflated project health", view.Health, e)
	}
	// Execute only against the fixture's local HTTP mock, never a paid provider.
	if _, e = f.a.Repo.Transition(ctx, id, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	attempt, e := f.a.Repo.Attempt(ctx, id+"-step-0001")
	if e != nil || len(attempt.Render.MemoryIDs) != 0 || len(attempt.Result.ToolCalls) != 0 {
		t.Fatal(attempt, e)
	}
	var candidates, assets int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM takes),(SELECT count(*) FROM assets)`).Scan(&candidates, &assets); e != nil || candidates != 0 || assets != 0 || f.calls.Load() != 1 {
		t.Fatal("text advisory created creative output or provider duplicates", candidates, assets, f.calls.Load(), e)
	}
}

func TestCouncilTextPGM3ControlFreezesOnlyNewRunAndOriginalReadIsPrivate(t *testing.T) {
	f, report, scope := councilRuntimeFixture(t)
	ctx := context.Background()
	session := uuid.NewString()
	oldID := uuid.NewString()
	old, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, oldID, session, "原指令", "原材料", 512)
	if e != nil || old.Text != nil {
		t.Fatal(old, e)
	}
	f.a.Gateway.Text.Model = "MiniMax-M3"
	f.a.Gateway.TextThinking = "adaptive"
	replayed, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, oldID, session, "原指令", "原材料", 512)
	if e != nil || replayed.Text != nil {
		t.Fatal("old Run text controls changed", replayed, e)
	}
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		bodies = append(bodies, body)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"完整意见"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":5}}`))
	}))
	defer server.Close()
	f.a.Gateway.Text.Endpoint = server.URL
	f.a.Gateway.Client = server.Client()
	newID := uuid.NewString()
	admitted, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, newID, session, "精简指令", "冻结材料", 512)
	if e != nil || admitted.Text == nil || admitted.Text.Thinking != "disabled" {
		t.Fatal("new M3 run inherited reasoning budget", admitted, e)
	}
	if _, e = f.a.Repo.Transition(ctx, newID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: newID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if len(bodies) != 1 || bodies[0]["thinking"].(map[string]any)["type"] != "disabled" || f.a.Gateway.TextThinking != "adaptive" {
		t.Fatal("per Run control modified shared default or wrong wire", bodies)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{aiEnabled}','false') WHERE workspace_id=$1`, scope.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	original, found, e := f.svc.ReadCouncilTurn(ctx, scope, report.ID, newID)
	if e != nil || !found || original.Result.Text != "完整意见" {
		t.Fatal("disabled AI prevented original result read", original, found, e)
	}
	wrong := scope
	wrong.ProjectID = uuid.NewString()
	if _, _, e = f.svc.ReadCouncilTurn(ctx, wrong, report.ID, newID); e == nil {
		t.Fatal("original read escaped frozen project")
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE data->>'councilReportId'=$1`, report.ID).Scan(&count); e != nil || count != 2 {
		t.Fatal("original read created another Run", count, e)
	}
}

func TestCouncilTextPGInvalidRecoveredProviderOutputNeverReachesSink(t *testing.T) {
	f, report, scope := councilRuntimeFixture(t)
	ctx := context.Background()
	var sinkCalls atomic.Int32
	f.a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		sinkCalls.Add(1)
		return "", fmt.Errorf("council cannot register creative artifacts")
	}
	tool := gateway.ToolCall{ID: "forbidden", Type: "function"}
	tool.Function.Name = "image.generate"
	tool.Function.Arguments = `{}`
	for _, test := range []struct {
		name   string
		result gateway.Result
	}{
		{"artifact", gateway.Result{Text: "意见", Artifacts: []gateway.Artifact{{Name: "forbidden.png", MIME: "image/png", Data: []byte("fixture")}}}},
		{"tool", gateway.Result{Text: "意见", ToolCalls: []gateway.ToolCall{tool}}},
		{"artifact-reference", gateway.Result{Text: "意见", ArtifactRefs: []string{"take:invented"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			id := uuid.NewString()
			run, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, id, uuid.NewString(), "独立分析", "原始材料", 512)
			if e != nil {
				t.Fatal(e)
			}
			run, e = f.a.Repo.Transition(ctx, id, Running, "")
			if e != nil {
				t.Fatal(e)
			}
			render, e := Compile(run.Prompt, run.Goal, nil, 24000)
			if e != nil {
				t.Fatal(e)
			}
			attempt := Attempt{OperationID: id + "-step-0001", RunID: id, Step: 1, Status: "dispatching", Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 512, Messages: render.Messages}, Render: render}
			owned, e := f.a.Repo.PrepareAttempt(ctx, run, attempt)
			if e != nil || !owned {
				t.Fatal(owned, e)
			}
			if e = f.a.saveSpool(attempt.OperationID, test.result); e != nil {
				t.Fatal(e)
			}
			result, e := f.a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
			if e != nil || result.Outcome != "failed" {
				t.Fatal(result, e)
			}
			saved, e := f.a.Repo.Attempt(ctx, attempt.OperationID)
			if e != nil || saved.Error == nil || saved.Error.Code != "COUNCIL_REPLY_INVALID" {
				t.Fatal(saved, e)
			}
		})
	}
	if sinkCalls.Load() != 0 || f.calls.Load() != 0 {
		t.Fatal("recovered invalid output reached a sink or a new provider", sinkCalls.Load(), f.calls.Load())
	}
}

func TestCouncilTextPGLateDispatchedReplySettlesAfterAIDisabled(t *testing.T) {
	f, report, scope := councilRuntimeFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if _, e := f.s.Pool.Exec(r.Context(), `UPDATE council_configs SET document=jsonb_set(document,'{aiEnabled}','false') WHERE workspace_id=$1`, f.p.WorkspaceID); e != nil {
			t.Error(e)
		}
		if _, e := f.s.Pool.Exec(r.Context(), `UPDATE council_reports SET document=jsonb_set(document,'{state}','"failed"') WHERE id=$1`, report.ID); e != nil {
			t.Error(e)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"原请求的迟到文字意见"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":5}}`))
	}))
	defer server.Close()
	f.a.Gateway.Text.Endpoint = server.URL
	f.a.Gateway.Client = server.Client()
	id := uuid.NewString()
	if _, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, id, uuid.NewString(), "独立分析", "冻结材料", 512); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.Repo.Transition(ctx, id, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	saved, e := f.a.Repo.Attempt(ctx, id+"-step-0001")
	if e != nil || saved.Status != "succeeded" || saved.Result.Text != "原请求的迟到文字意见" || calls.Load() != 1 {
		t.Fatal(saved, calls.Load(), e)
	}
	if _, e = f.svc.EnsureCouncilTurn(ctx, scope, report.ID, uuid.NewString(), uuid.NewString(), "新分析", "新材料", 512); e == nil {
		t.Fatal("disabled AI admitted a replacement")
	}
	var attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, id).Scan(&attempts); e != nil || attempts != 1 {
		t.Fatal(attempts, e)
	}
}

func TestCouncilTextPGDisableAndOwnerRevocationBlockNewAndQueuedCalls(t *testing.T) {
	f, report, scope := councilRuntimeFixture(t)
	ctx := context.Background()
	id := uuid.NewString()
	session := uuid.NewString()
	if _, e := f.svc.EnsureCouncilTurn(ctx, scope, report.ID, id, session, "独立分析", "原始材料", 512); e != nil {
		t.Fatal(e)
	}
	view, e := f.s.CouncilOverview(ctx, f.p)
	if e != nil {
		t.Fatal(e)
	}
	cfg := view.Config
	_, e = f.s.UpdateCouncilConfig(ctx, f.p, data.CouncilConfigInput{AIEnabled: false, DailyHour: cfg.DailyHour, Timezone: cfg.Timezone, MaxModelCalls: cfg.MaxModelCalls, MaxOutputTokens: cfg.MaxOutputTokens, ExpectedRevision: cfg.Revision}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.svc.EnsureCouncilTurn(ctx, scope, report.ID, uuid.NewString(), session, "独立分析", "原始材料", 512); e == nil {
		t.Fatal("disabled AI created turn")
	}
	if _, e = f.a.Repo.Transition(ctx, id, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
	if e != nil {
		t.Fatal(e)
	}
	if result.Outcome == "succeeded" || f.calls.Load() != 0 {
		t.Fatal("queued turn called provider after disable", result, f.calls.Load())
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.svc.EnsureCouncilTurn(ctx, scope, report.ID, uuid.NewString(), session, "独立分析", "原始材料", 512); e == nil {
		t.Fatal("former owner admitted council Run")
	}
}
