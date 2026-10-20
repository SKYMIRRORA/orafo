package harness

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func methodEnabled(t *testing.T, f *promptFixture, s Skill) MethodInstallReceipt {
	t.Helper()
	id := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(s)))
	return methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(s)))
}
func methodHTTPRun(t *testing.T, f *promptFixture, s Skill, i MethodInstallReceipt) Run {
	t.Helper()
	req := CreateRunRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Goal: "按原固定来源写候选", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 6, MaxOutputTokens: 100, MaxDurationSeconds: 3600}}
	if s.ID != "" {
		req.SkillRef = methodRef(s)
		req.MethodSelection = &MethodSelection{InstallID: i.InstallID, ExpectedRevision: i.Revision, DependencyLockID: i.DependencyLockID}
	}
	response := f.http("POST", "/runs", req)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	var run Run
	if e := json.Unmarshal(response.Body.Bytes(), &run); e != nil {
		t.Fatal(e)
	}
	return run
}
func methodLegacyRun(t *testing.T, f *promptFixture, s Skill) Run {
	t.Helper()
	run := methodHTTPRun(t, f, Skill{}, MethodInstallReceipt{})
	run.SkillRef = methodRef(s)
	run.Scope.AllowedTools = append([]string{}, s.Tools...)
	_, e := f.s.Pool.Exec(context.Background(), `UPDATE runtime_runs SET data=$2,created_at=(SELECT enforced_after FROM runtime_method_boundary)-interval '60 seconds',state='waiting_input' WHERE id=$1`, run.ID, marshal(run))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(context.Background(), `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	run, e = f.a.Repo.Get(context.Background(), run.ID)
	if e != nil {
		t.Fatal(e)
	}
	return run
}
func methodLegacyCommand(t *testing.T, f *promptFixture, run Run) MethodLegacyCommand {
	t.Helper()
	p, e := f.a.Repo.MethodLegacyPreview(context.Background(), f.scope, run.ID, f.a.Gateway)
	if e != nil || !p.Ready {
		t.Fatal(p, e)
	}
	return MethodLegacyCommand{ID: uuid.NewString(), ProjectID: f.project.ID, RunID: run.ID, InstallID: p.Install.ID, ExpectedRevision: p.Revision, PreviewDigest: p.Digest}
}
func TestMethodInstallPGConcurrentAddOneIdentityOneWinner(t *testing.T) {
	for _, different := range []bool{false, true} {
		t.Run(map[bool]string{false: "same-version", true: "different-version"}[different], func(t *testing.T) {
			f := newPromptFixture(t)
			s := methodFixtureSkill(t, f)
			next := s
			if different {
				next.Version = "1.1.0"
				next.Instructions += " revision two"
				if _, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, next, f.a.Gateway); e != nil {
					t.Fatal(e)
				}
			}
			id := uuid.NewString()
			commands := []MethodInstallCommand{methodPreviewCommand(t, f, "install.add", id, methodRef(s)), methodPreviewCommand(t, f, "install.add", id, methodRef(next))}
			// Hold source admission so both transactions resolve their original empty
			// preview before either can create the installation.
			ctx := context.Background()
			block, e := f.s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer block.Rollback(ctx)
			key := "method-source:" + f.p.WorkspaceID + ":" + f.project.ID + ":project:" + s.ID
			if _, e = block.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
				t.Fatal(e)
			}
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			receipts := make(chan MethodInstallReceipt, 2)
			for _, c := range commands {
				wg.Add(1)
				go func(c MethodInstallCommand) {
					defer wg.Done()
					receipt, e := f.a.Repo.ExecuteMethodInstall(ctx, f.scope, c, f.a.Gateway)
					errs <- e
					receipts <- receipt
				}(c)
			}
			deadline := time.Now().Add(3 * time.Second)
			for {
				var blocked int
				e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory' AND query LIKE '%pg_advisory_xact_lock%'`).Scan(&blocked)
				if e != nil {
					t.Fatal(e)
				}
				if blocked >= 2 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("competitors did not both reach source admission")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if e = block.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			wg.Wait()
			close(errs)
			close(receipts)
			success := 0
			for e := range errs {
				if e == nil {
					success++
				} else if !strings.Contains(e.Error(), "METHOD_INSTALL_CONFLICT") {
					t.Fatal(e)
				}
			}
			if success != 1 {
				t.Fatal("concurrent add winners", success)
			}
			var winner MethodInstallReceipt
			for r := range receipts {
				if r.ID != "" {
					winner = r
				}
			}
			var version string
			var revision int
			var count int
			if e = f.s.Pool.QueryRow(ctx, `SELECT selected_version,revision FROM runtime_skill_installs WHERE id=$1`, id).Scan(&version, &revision); e != nil {
				t.Fatal(e)
			}
			if version != winner.SelectedVersion || revision != 1 {
				t.Fatal("winner overwritten", version, revision, winner)
			}
			if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_method_commands WHERE install_id=$1`, id).Scan(&count); e != nil || count != 1 {
				t.Fatal(count, e)
			}
			for _, c := range commands {
				if c.ID == winner.ID {
					replayed, e := f.a.Repo.ExecuteMethodInstall(ctx, f.scope, c, f.a.Gateway)
					if e != nil || replayed.ID != winner.ID {
						t.Fatal(replayed, e)
					}
				}
			}
		})
	}
}
func TestMethodInstallPGNewAdmissionAndOldFixedVersionLocalHTTP(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	install := methodEnabled(t, f, s)
	old := methodHTTPRun(t, f, s, install)
	next := s
	next.Version = "1.1.0"
	next.Instructions = "ONLY-VERSION-TWO " + next.Instructions
	if _, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, next, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	selected := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", install.InstallID, methodRef(next)))
	newer := methodHTTPRun(t, f, next, selected)
	for _, run := range []Run{old, newer} {
		if _, e := f.a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
			t.Fatal(e)
		}
		result, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if e != nil || result.Outcome != "completed" {
			t.Fatal(result, e)
		}
	}
	for index, run := range []Run{old, newer} {
		a, e := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
		if e != nil {
			t.Fatal(e)
		}
		payload := string(marshal(a.Request.Messages))
		if strings.Contains(payload, "ONLY-VERSION-TWO") != (index == 1) {
			t.Fatal("source version drift", payload)
		}
	}
	if f.calls.Load() != 2 {
		t.Fatal(f.calls.Load())
	}
	// An accepted v1 Run remains v1 after project selection changes; disabling
	// does prevent its next step, while its completed original receipt survives.
	methodApply(t, f, methodPreviewCommand(t, f, "install.disable", install.InstallID, ""))
	result, e := f.a.executeStep(ctx, StepInput{RunID: old.ID, Step: 2})
	if e != nil || result.Outcome != "requires_input" || !strings.Contains(result.Reason, "METHOD_NOT_ENABLED") {
		t.Fatal(result, e)
	}
	result, e = f.a.executeStep(ctx, StepInput{RunID: old.ID, Step: 1})
	if e != nil || result.Outcome != "completed" || f.calls.Load() != 2 {
		t.Fatal(result, e, f.calls.Load())
	}
	if get := f.http("GET", "/runs/"+old.ID, nil); get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
	// Plain Run behavior is independent of the new method installation boundary.
	plain := methodHTTPRun(t, f, Skill{}, MethodInstallReceipt{})
	if _, e = f.a.Repo.Transition(ctx, plain.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e = f.a.executeStep(ctx, StepInput{RunID: plain.ID, Step: 1})
	if e != nil || result.Outcome != "completed" || f.calls.Load() != 3 {
		t.Fatal(result, e)
	}
}
func TestMethodInstallPGPinCreateRaceAndFinalPermissionConfiguration(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	i := methodEnabled(t, f, s)
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "race", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 6, MaxOutputTokens: 100, MaxDurationSeconds: 3600}, SkillRef: methodRef(s)}
	run.Scope.AllowedTools = s.Tools
	var e error
	run.Method, e = f.a.Repo.PinMethodSelection(ctx, run, &MethodSelection{i.InstallID, i.Revision, i.DependencyLockID}, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.disable", i.InstallID, ""))
	e = f.a.Repo.Create(ctx, run)
	referenceErrorCode(t, e, "METHOD_NOT_ENABLED")
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, run.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	i = methodApply(t, f, methodPreviewCommand(t, f, "install.enable", i.InstallID, methodRef(s)))
	run = methodHTTPRun(t, f, s, i)
	run, e = f.a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	_, configuration, e := f.a.Gateway.MethodConfiguration("text.generate")
	if e != nil {
		t.Fatal(e)
	}
	a := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 100}, MethodConfigurationID: configuration + "-changed"}
	owned, e := f.a.Repo.PrepareAttempt(ctx, run, a)
	if owned {
		t.Fatal("changed configuration admitted")
	}
	referenceErrorCode(t, e, "METHOD_CONFIGURATION_CONFLICT")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	a.MethodConfigurationID = configuration
	owned, e = f.a.Repo.PrepareAttempt(ctx, run, a)
	if owned {
		t.Fatal("revoked actor admitted")
	}
	referenceErrorCode(t, e, "AUTH_REVOKED")
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal("rejected admission spent budget", count, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("race called provider")
	}
}
func TestMethodInstallPGLegacySameRunOnceOriginalBudgetAndTTL(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	i := methodEnabled(t, f, s)
	old := methodLegacyRun(t, f, s)
	next := s
	next.Version = "1.1.0"
	if _, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, next, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", i.InstallID, methodRef(next)))
	c := methodLegacyCommand(t, f, old)
	before, e := f.a.Repo.MethodLegacyPreview(ctx, f.scope, old.ID, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if before.SkillRef != methodRef(s) || before.Install.SelectedVersion != next.Version || before.RemainingSeconds < 3500 || before.RemainingSeconds > 3540 {
		t.Fatal(before)
	}
	var originalOutbox int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1`, old.ID).Scan(&originalOutbox); e != nil {
		t.Fatal(e)
	}
	receipt, e := f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway)
	if e != nil || again.DependencyLockID != receipt.DependencyLockID {
		t.Fatal(again, e)
	}
	current, e := f.a.Repo.Get(ctx, old.ID)
	if e != nil {
		t.Fatal(e)
	}
	if current.ID != old.ID || current.SkillRef != old.SkillRef || current.Budget != old.Budget || !current.CreatedAt.Equal(old.CreatedAt) || current.State != old.State || current.Step != old.Step || current.Method.DependencyLock.Skill.Version != s.Version {
		t.Fatal("binding changed original authorization", current)
	}
	var bindings, outbox int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_method_run_bindings WHERE run_id=$1`, old.ID).Scan(&bindings)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1`, old.ID).Scan(&outbox)
	if bindings != 1 || outbox != originalOutbox || f.calls.Load() != 0 {
		t.Fatal(bindings, outbox, originalOutbox, f.calls.Load())
	}
	c.ID = uuid.NewString()
	_, e = f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway)
	referenceErrorCode(t, e, "METHOD_LEGACY_BLOCKED")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	get := f.http("GET", "/method-installs/commands/"+receipt.ID+"?projectId="+f.project.ID, nil)
	if get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
}
func TestMethodInstallPGLegacyDispatchEvidenceAndUnknownReceipt(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	methodEnabled(t, f, s)
	for _, sample := range []struct {
		name, status, certainty string
		result                  gateway.Result
		eligible                bool
	}{{"explicit-not-sent", "failed", "not_dispatched", gateway.Result{}, true}, {"intent-uncertain", "dispatching", "", gateway.Result{}, false}, {"unknown", "unknown_outcome", "unknown_outcome", gateway.Result{}, false}, {"provider-receipt", "failed", "not_dispatched", gateway.Result{ProviderRequestID: "receipt-from-original"}, false}, {"completed", "succeeded", "", gateway.Result{Text: "original result"}, false}} {
		t.Run(sample.name, func(t *testing.T) {
			run := methodLegacyRun(t, f, s)
			op := run.ID + "-step-0001"
			failure := &gateway.Error{Code: "FIXTURE", Message: "local evidence", Certainty: sample.certainty}
			if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,result,error,render) VALUES($1,$2,1,$3,'{}',$4,$5,'{}')`, op, run.ID, sample.status, marshal(sample.result), marshal(failure)); e != nil {
				t.Fatal(e)
			}
			if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_budget(operation_id,run_id,images,token_limit,status) VALUES($1,$2,0,100,'pending_reconciliation')`, op, run.ID); e != nil {
				t.Fatal(e)
			}
			p, e := f.a.Repo.MethodLegacyPreview(ctx, f.scope, run.ID, f.a.Gateway)
			if e != nil || p.Ready != sample.eligible {
				t.Fatal(p, e)
			}
			if sample.eligible {
				c := methodLegacyCommand(t, f, run)
				if _, e = f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway); e != nil {
					t.Fatal(e)
				}
			} else {
				c := MethodLegacyCommand{ID: uuid.NewString(), ProjectID: f.project.ID, RunID: run.ID, InstallID: p.Install.ID, ExpectedRevision: p.Revision, PreviewDigest: p.Digest}
				_, e = f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway)
				referenceErrorCode(t, e, "METHOD_LEGACY_BLOCKED")
			}
			if sample.status == "unknown_outcome" {
				if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='running' WHERE id=$1`, run.ID); e != nil {
					t.Fatal(e)
				}
				out, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
				if e != nil || out.Outcome != "unknown_outcome" {
					t.Fatal(out, e)
				}
			}
			var status string
			if e = f.s.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, op).Scan(&status); e != nil || status != "pending_reconciliation" {
				t.Fatal(status, e)
			}
		})
	}
	if f.calls.Load() != 0 {
		t.Fatal("legacy receipt recovery resent request")
	}
}

func TestMethodInstallPGLegacyRequiresQuiescenceAndSeparateResume(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	methodEnabled(t, f, s)
	for _, state := range []State{Queued, Running, WaitingInput, Paused} {
		t.Run(string(state), func(t *testing.T) {
			run := methodLegacyRun(t, f, s)
			if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET state=$2 WHERE id=$1`, run.ID, state); e != nil {
				t.Fatal(e)
			}
			if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=NULL WHERE run_id=$1`, run.ID); e != nil {
				t.Fatal(e)
			}
			p, e := f.a.Repo.MethodLegacyPreview(ctx, f.scope, run.ID, f.a.Gateway)
			if e != nil || p.Ready {
				t.Fatal("pending start can auto continue", p, e)
			}
			c := MethodLegacyCommand{ID: uuid.NewString(), ProjectID: f.project.ID, RunID: run.ID, InstallID: p.Install.ID, ExpectedRevision: p.Revision, PreviewDigest: p.Digest}
			_, e = f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway)
			referenceErrorCode(t, e, "METHOD_LEGACY_BLOCKED")
			if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1`, run.ID); e != nil {
				t.Fatal(e)
			}
			p, e = f.a.Repo.MethodLegacyPreview(ctx, f.scope, run.ID, f.a.Gateway)
			if e != nil || p.Ready != (state == WaitingInput || state == Paused) {
				t.Fatal("state gate", p, e)
			}
		})
	}
	run := methodLegacyRun(t, f, s)
	input, e := f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: run.PlanRevision})
	if e != nil {
		t.Fatal(e)
	}
	p, e := f.a.Repo.MethodLegacyPreview(ctx, f.scope, run.ID, f.a.Gateway)
	if e != nil || p.Ready {
		t.Fatal("pending resume admitted", p, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_inputs SET receipt='rejected',applied_at=now() WHERE message_id=$1`, input.MessageID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	c := methodLegacyCommand(t, f, run)
	if _, e = f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.Get(ctx, run.ID)
	if e != nil || current.State != WaitingInput || current.Control != run.Control || current.Budget != run.Budget || !current.CreatedAt.Equal(run.CreatedAt) {
		t.Fatal(current, e)
	}
	// Even a stale queued Activity cannot call the provider while the original
	// Run remains WaitingInput: final admission still holds the Run row lock.
	if out, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1}); e != nil || out.Outcome != "controlled" || f.calls.Load() != 0 {
		t.Fatal(out, e)
	}
	if _, e = f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: run.PlanRevision}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.ApplyInputs(ctx, run.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || out.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal(out, e, f.calls.Load())
	}
}

func TestMethodInstallPGHTTPAllEntryPointsAndReadToolScope(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	invoke := map[string]any{"projectId": f.project.ID, "ref": methodRef(s), "goal": "invoke candidate", "budget": Budget{MaxSteps: 2, MaxOutputTokens: 100, MaxDurationSeconds: 900}}
	response := f.http("POST", "/skills/invoke", invoke)
	if response.Code != 400 || !strings.Contains(response.Body.String(), "METHOD_RUN_ID_REQUIRED") {
		t.Fatal(response.Code, response.Body.String())
	}
	invoke["id"] = uuid.NewString()
	response = f.http("POST", "/skills/invoke", invoke)
	if response.Code != 400 || !strings.Contains(response.Body.String(), "METHOD_SELECTION_REQUIRED") {
		t.Fatal(response.Code, response.Body.String())
	}
	plain := methodHTTPRun(t, f, Skill{}, MethodInstallReceipt{})
	if _, e := f.a.Repo.methodForReadTool(ctx, plain, methodRef(s)); e == nil {
		t.Fatal("uninstalled method read")
	}
	i := methodEnabled(t, f, s)
	invoke["methodSelection"] = &MethodSelection{i.InstallID, i.Revision, i.DependencyLockID}
	response = f.http("POST", "/skills/invoke", invoke)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	var original Run
	if e := json.Unmarshal(response.Body.Bytes(), &original); e != nil {
		t.Fatal(e)
	}
	response = f.http("POST", "/skills/invoke", invoke)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	var replay Run
	json.Unmarshal(response.Body.Bytes(), &replay)
	if original.ID != replay.ID {
		t.Fatal("invoke identity changed")
	}
	loaded, e := f.a.Repo.methodForReadTool(ctx, plain, methodRef(s))
	if e != nil || methodRef(loaded) != methodRef(s) {
		t.Fatal(loaded, e)
	}
	denied := plain
	denied.Scope.AllowedTools = []string{}
	call := gateway.ToolCall{ID: "readonly", Type: "function"}
	call.Function.Name = "skill_load"
	call.Function.Arguments = string(marshal(map[string]any{"ref": methodRef(s)}))
	_, e = f.a.Repo.ExecuteReadTool(ctx, denied, call)
	referenceErrorCode(t, e, "TOOL_DENIED")
	newer := s
	newer.Version = "1.1.0"
	if _, e = f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, newer, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", i.InstallID, methodRef(newer)))
	if _, e = f.a.Repo.methodForReadTool(ctx, plain, methodRef(s)); e == nil {
		t.Fatal("ordinary read borrowed old run pin")
	}
	if _, e = f.a.Repo.methodForReadTool(ctx, original, methodRef(s)); e != nil {
		t.Fatal("original pin inaccessible", e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.disable", i.InstallID, ""))
	invoke["id"] = uuid.NewString()
	response = f.http("POST", "/skills/invoke", invoke)
	if response.Code != 400 || !strings.Contains(response.Body.String(), "METHOD_NOT_ENABLED") {
		t.Fatal(response.Code, response.Body.String())
	}
	if _, e = f.a.Repo.methodForReadTool(ctx, original, methodRef(s)); e == nil {
		t.Fatal("disabled method read")
	}
	if get := f.http("GET", "/runs/"+original.ID, nil); get.Code != 200 {
		t.Fatal("old receipt not readable", get.Code)
	}
	if f.calls.Load() != 0 {
		t.Fatal("read/accept/enable called provider")
	}
}

func TestMethodInstallPGLegacyExpiryArchiveSourceAndRevisionRejected(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	methodEnabled(t, f, s)
	for _, kind := range []string{"expiry", "archive", "permission", "source", "revision"} {
		t.Run(kind, func(t *testing.T) {
			run := methodLegacyRun(t, f, s)
			c := methodLegacyCommand(t, f, run)
			switch kind {
			case "expiry":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '2 hours' WHERE id=$1`, run.ID)
			case "archive":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID)
				defer f.s.Pool.Exec(ctx, `UPDATE projects SET status='active' WHERE id=$1`, f.project.ID)
			case "permission":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID)
				defer f.s.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1`, f.p.UserID)
			case "source":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_versions SET status='revoked' WHERE id=$1`, s.ID)
				defer f.s.Pool.Exec(ctx, `UPDATE runtime_skill_versions SET status='published' WHERE id=$1`, s.ID)
			case "revision":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET revision=revision+1 WHERE id=$1`, run.ID)
			}
			if _, e := f.a.Repo.BindLegacyMethod(ctx, f.scope, c, f.a.Gateway); e == nil {
				t.Fatal("changed legacy condition admitted", kind)
			}
			var count int
			if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_method_run_bindings WHERE run_id=$1`, run.ID).Scan(&count); e != nil || count != 0 {
				t.Fatal(count, e)
			}
		})
	}
}
