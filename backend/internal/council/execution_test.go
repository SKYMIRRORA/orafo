package council

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/productdev"
)

func TestDevelopmentPlanRequiresReadProofAndUniqueReplacement(t *testing.T) {
	content := "export const value = 1;\n"
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	ex := data.CouncilActionExecution{ID: uuid.NewString(), Sources: []data.CouncilExecutionSource{{Path: "web/value.ts", SHA256: hash, Content: content}}}
	reply := developmentReply{Edits: []developmentEdit{{Path: "web/value.ts", BeforeSHA256: hash, OldText: "value = 1", NewText: "value = 2"}}, Checks: []string{"verify"}}
	plan, err := developmentPlan("workspace", ex, reply)
	if err != nil || len(plan.Changes) != 1 || plan.Changes[0].Content != "export const value = 2;\n" {
		t.Fatal(plan, err)
	}
	reply.Edits[0].BeforeSHA256 = strings.Repeat("0", 64)
	if _, err = developmentPlan("workspace", ex, reply); err == nil {
		t.Fatal("unread source identity accepted")
	}
	for _, text := range []string{"```json\n{}\n```", `{"command":"deploy"}`, `{} {}`} {
		if _, err := parseDevelopmentReply(text); err == nil {
			t.Fatal("unsupported reply accepted", text)
		}
	}
	reply.Edits[0].BeforeSHA256 = hash
	if err := validateDevelopmentView(reply, `{"sources":[{"path":"web/value.ts","content":"unrelated excerpt"}]}`); err == nil {
		t.Fatal("unseen replacement text was accepted")
	}
	if _, err := developmentPlan("workspace", ex, developmentReply{Changes: []productdev.Change{{Path: "web/value.ts", BeforeSHA256: hash, Content: "lost tail"}}, Checks: []string{"verify"}}); err == nil {
		t.Fatal("excerpt could overwrite entire source")
	}
}

func TestProductTeamCarryoverBoundsLargeCheckLogs(t *testing.T) {
	r := fixtureReport()
	r.Config.ObservationVersion = 3
	for i := 0; i < 20; i++ {
		checks := []data.CouncilExecutionCheck{}
		for j := 0; j < 16; j++ {
			checks = append(checks, data.CouncilExecutionCheck{Name: "old-check", ExitCode: 1, Output: strings.Repeat("large diagnostic output ", 1000)})
		}
		r.CarryoverActions = append(r.CarryoverActions, data.CouncilCarryoverAction{ReportID: uuid.NewString(), Day: "2026-10-20", Action: data.CouncilAction{ID: uuid.NewString(), Title: "继续原行动", Rationale: strings.Repeat("context", 1000), Execution: &data.CouncilActionExecution{ID: uuid.NewString(), State: "failed", Checks: checks}}})
	}
	_, material, _, err := prompt(r, turn{AgentID: "pm-scope", Phase: "independent"})
	if err != nil || len([]rune(material)) > 60000 || !strings.Contains(material, "checkCoverage") {
		t.Fatal("old diagnostics prevented next day continuation", len(material), err)
	}
}

func TestDevelopmentRangesExposeRequestedTailWithoutReplacingWholeSource(t *testing.T) {
	content := strings.Repeat("unchanged line\n", 1500) + "export const target = 1;\n"
	ex := data.CouncilActionExecution{Sources: []data.CouncilExecutionSource{{Path: "web/large.ts", SHA256: strings.Repeat("1", 64), Content: content}}, SourceViews: []data.CouncilExecutionSourceView{{Path: "web/large.ts", StartLine: 1501, EndLine: 1501}}}
	_, material := developmentPrompt(data.CouncilAction{ID: uuid.NewString()}, ex, []string{"source-syntax"}, nil)
	if !strings.Contains(material, "target = 1") {
		t.Fatal("requested tail was not supplied")
	}
	reply := developmentReply{Edits: []developmentEdit{{Path: "web/large.ts", OldText: "target = 1"}}}
	if err := validateDevelopmentView(reply, material); err != nil {
		t.Fatal(err)
	}
	reply.Edits[0].OldText = "unchanged line"
	if validateDevelopmentView(reply, material) == nil {
		t.Fatal("unseen prefix accepted as proof of viewing")
	}
}

func TestProductTeamActualCheckProcess(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-1] != "product-team-real-check" {
		return
	}
	raw, err := os.ReadFile("web/value.ts")
	if err != nil || string(raw) != "export const value = 2;\n" {
		os.Exit(7)
	}
	fmt.Println("PASS actual isolated source value=2")
	os.Exit(0)
}

func TestProductTeamPGContinuesYesterdayOriginalActionAndStopsUnknown(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		t.Run(fmt.Sprint("unknown=", unknown), func(t *testing.T) {
			store, p, a := observationPGFixture(t)
			ctx := context.Background()
			now := time.Now()
			cfg, err := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: true, AIEnabled: true, DailyHour: 0, Timezone: "Asia/Singapore", MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: 1}, now)
			if err != nil {
				t.Fatal(err)
			}
			oldDay, _ := data.CouncilDay(cfg, now.Add(-24*time.Hour))
			day, _ := data.CouncilDay(cfg, now)
			old, claimed, err := store.ClaimCouncilReport(ctx, p, uuid.NewString(), oldDay, "ai", now)
			if err != nil || !claimed {
				t.Fatal(err)
			}
			oldAction := data.CouncilAction{ID: uuid.NewString(), Title: "继续修复界面常量", Rationale: "修改web/value.ts", Status: "proposed", Revision: 1}
			old.Actions = []data.CouncilAction{oldAction}
			old.State = "succeeded"
			if err = store.SaveCouncilReport(ctx, p, old); err != nil {
				t.Fatal(err)
			}
			oldAction, _, err = store.ClaimCouncilActionExecution(ctx, p, old.ID, oldAction.ID, uuid.NewString(), 1, now.Add(-24*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			prior := *oldAction.Execution
			prior.State = "failed"
			prior.Error = "yesterday actual check failed"
			if unknown {
				prior.State = "unknown"
			}
			oldAction, err = store.SaveCouncilActionExecution(ctx, p, old.ID, oldAction.ID, oldAction.Revision, prior, now.Add(-24*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			_ = os.MkdirAll(filepath.Join(root, "web"), 0700)
			content := "export const value = 1;\n"
			_ = os.WriteFile(filepath.Join(root, "web", "value.ts"), []byte(content), 0600)
			for _, args := range [][]string{{"init", "-q"}, {"add", "web"}, {"-c", "user.name=Product Team Test", "-c", "user.email=product-team@example.invalid", "-c", "core.hooksPath=", "commit", "-qm", "fixture"}} {
				cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
				if out, e := cmd.CombinedOutput(); e != nil {
					t.Fatal(e, string(out))
				}
			}
			program, _ := os.Executable()
			engine := &productdev.Engine{Root: root, WorkspaceID: p.WorkspaceID, StateRoot: t.TempDir(), Checks: map[string]productdev.Check{"verify": {Program: program, Args: []string{"-test.run=^TestProductTeamActualCheckProcess$", "--", "product-team-real-check"}, Timeout: 15 * time.Second}}}
			var calls atomic.Int32
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				var req struct {
					Messages []gateway.Message `json:"messages"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				if !strings.Contains(fmt.Sprint(req.Messages), "yesterday actual check failed") {
					t.Error("yesterday failure omitted from developer context")
				}
				text := `{"readPaths":["web/value.ts"]}`
				if n > 1 {
					raw, _ := json.Marshal(developmentReply{Edits: []developmentEdit{{Path: "web/value.ts", BeforeSHA256: hash, OldText: "value = 1", NewText: "value = 2"}}, Checks: []string{"verify"}})
					text = string(raw)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": gateway.Message{Role: "assistant", Content: text}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 10}})
			}))
			defer server.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "isolated-fixture", AllowHTTP: true}, Client: server.Client()}
			svc := Service{Store: store, Runner: &councilPGRunner{harness.NewService(store.Pool, nil, a.Gateway), a}, Executor: &DevelopmentExecutor{Engine: engine}}
			current, claimed, err := store.ClaimCouncilReport(ctx, p, uuid.NewString(), day, "ai", now)
			if err != nil || !claimed {
				t.Fatal(err)
			}
			current.Actions = []data.CouncilAction{{ID: uuid.NewString(), Title: "今天的新建议", Rationale: "应该排在昨天之后", Status: "proposed", Revision: 1}}
			if err = svc.captureCarryover(ctx, p, &current); err != nil {
				t.Fatal(err)
			}
			svc.develop(ctx, p, &current)
			final, err := store.CouncilReport(ctx, p, old.ID)
			if err != nil {
				t.Fatal(err)
			}
			actual := final.Actions[0]
			if actual.ID != oldAction.ID {
				t.Fatal("continuation cloned the original action")
			}
			if unknown {
				if calls.Load() != 0 || actual.Execution.ID != prior.ID || actual.Execution.State != "unknown" {
					t.Fatal("unknown redispatched", actual, calls.Load())
				}
				return
			}
			if calls.Load() != 2 || actual.Execution.State != "succeeded" || len(actual.ExecutionAttempts) != 1 || actual.ExecutionAttempts[0].ID != prior.ID {
				t.Fatal(actual, calls.Load())
			}
			today, err := store.CouncilReport(ctx, p, current.ID)
			if err != nil || today.Actions[0].Execution != nil || today.DevelopmentAction.ReportID != old.ID {
				t.Fatal("new action ran before yesterday", today, err)
			}
		})
	}
}

type interruptedExecutionStore struct {
	*data.Store
	interrupt bool
}

// This runner exercises the real admission race: the original Run is admitted,
// its live switch closes before its first attempt, and ExecuteStep returns the
// same blocked outcome that the Temporal workflow projects to Paused.
type gatedDevelopmentRunner struct {
	*councilPGRunner
	store         *data.Store
	pausedID      string
	resumed       []string
	expireOnPause bool
}

func (r *gatedDevelopmentRunner) EnsureCouncilTurn(ctx context.Context, scope harness.Scope, report, id, session, instructions, material string, tokens int) (harness.Run, error) {
	if r.pausedID != "" || !strings.Contains(instructions, "开发执行席") {
		return r.councilPGRunner.EnsureCouncilTurn(ctx, scope, report, id, session, instructions, material, tokens)
	}
	run, err := r.svc.EnsureCouncilTurn(ctx, scope, report, id, session, instructions, material, tokens)
	if err != nil {
		return run, err
	}
	if _, err = r.store.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{executionEnabled}','false') WHERE workspace_id=$1`, scope.WorkspaceID); err != nil {
		return run, err
	}
	defer func() {
		_, _ = r.store.Pool.Exec(ctx, `UPDATE council_configs SET document=jsonb_set(document,'{executionEnabled}','true') WHERE workspace_id=$1`, scope.WorkspaceID)
	}()
	if _, err = r.a.Repo.Transition(ctx, id, harness.Running, ""); err != nil {
		return run, err
	}
	step, err := r.a.ExecuteStep(ctx, harness.StepInput{RunID: id, Step: 1})
	if err != nil || step.Outcome != "blocked" || !strings.HasPrefix(step.Reason, "AUTH_REVOKED:") {
		return run, fmt.Errorf("expected the real live admission pause: %s %v", step.Outcome, err)
	}
	if _, err = r.a.Repo.Transition(ctx, id, harness.Pausing, step.Reason); err != nil {
		return run, err
	}
	if run, err = r.a.Repo.Transition(ctx, id, harness.Paused, step.Reason); err != nil {
		return run, err
	}
	if r.expireOnPause {
		if _, err = r.store.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '6 minutes' WHERE id=$1`, id); err != nil {
			return run, err
		}
		if run, err = r.a.Repo.Get(ctx, id); err != nil {
			return run, err
		}
	}
	var count int
	if err = r.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, id).Scan(&count); err != nil || count != 0 {
		return run, fmt.Errorf("paused original already had %d attempts: %v", count, err)
	}
	r.pausedID = id
	return run, nil
}

func (r *gatedDevelopmentRunner) ResumeCouncilDevelopmentTurn(ctx context.Context, scope harness.Scope, report, id string) (harness.Run, error) {
	run, err := r.svc.ResumeCouncilDevelopmentTurn(ctx, scope, report, id)
	if err != nil {
		return run, err
	}
	r.resumed = append(r.resumed, id)
	// The existing Temporal workflow receives its committed outbox signal and
	// invokes this same Inspect/ApplyInputs path before executing the old step.
	if _, err = r.a.Inspect(ctx, id); err != nil {
		return run, err
	}
	run, _, err = r.svc.ReadCouncilTurn(ctx, scope, report, id)
	return r.finish(ctx, run, err)
}

func (s *interruptedExecutionStore) SaveCouncilActionExecution(ctx context.Context, p data.Principal, report, action string, revision int64, execution data.CouncilActionExecution, now time.Time) (data.CouncilAction, error) {
	if s.interrupt && execution.Step == 1 {
		s.interrupt = false
		return data.CouncilAction{}, errors.New("simulated process loss after original model result before source checkpoint")
	}
	return s.Store.SaveCouncilActionExecution(ctx, p, report, action, revision, execution, now)
}

func TestProductTeamPGExpiredOriginalPauseBlocksWithoutNewWork(t *testing.T) {
	store, p, a := observationPGFixture(t)
	ctx := context.Background()
	now := time.Now()
	cfg, err := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: true, AIEnabled: true, DailyHour: 0, Timezone: "Asia/Singapore", MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "expired pause must not reach the provider", http.StatusInternalServerError)
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "isolated-fixture", AllowHTTP: true}, Client: server.Client()}
	root := t.TempDir()
	if out, e := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	engine := &productdev.Engine{Root: root, WorkspaceID: p.WorkspaceID, StateRoot: t.TempDir(), Checks: map[string]productdev.Check{"verify": {Program: program, Args: []string{"-test.run=^TestProductTeamActualCheckProcess$"}, Timeout: time.Second}}}
	runner := &gatedDevelopmentRunner{councilPGRunner: &councilPGRunner{harness.NewService(store.Pool, nil, a.Gateway), a}, store: store, expireOnPause: true}
	svc := Service{Store: store, Runner: runner, Executor: &DevelopmentExecutor{Engine: engine}}
	day, _ := data.CouncilDay(cfg, now)
	report, claimed, err := store.ClaimCouncilReport(ctx, p, uuid.NewString(), day, "ai", now)
	if err != nil || !claimed {
		t.Fatal(claimed, err)
	}
	report.Actions = []data.CouncilAction{{ID: uuid.NewString(), Title: "修复界面常量", Rationale: "修改web/value.ts", Status: "proposed", Revision: 1}}
	if err = store.SaveCouncilReport(ctx, p, report); err != nil {
		t.Fatal(err)
	}
	if err = svc.refreshDevelopmentReport(ctx, p, &report); err != nil {
		t.Fatal(err)
	}
	svc.develop(ctx, p, &report)
	final, err := store.CouncilReport(ctx, p, report.ID)
	if err != nil || final.State != "succeeded" || len(final.Actions) != 1 || final.Actions[0].Execution == nil {
		t.Fatal("expired original was left polling", final, err)
	}
	execution := final.Actions[0].Execution
	if execution.State != "blocked" || !strings.Contains(execution.Error, "原预算期限") || len(execution.RunIDs) != 1 || execution.RunIDs[0] != runner.pausedID || len(runner.resumed) != 0 {
		t.Fatal("expired original was resumed or lost its original identity", execution, runner.pausedID, runner.resumed)
	}
	original, err := a.Repo.Get(ctx, runner.pausedID)
	if err != nil || original.State != harness.Paused || original.Budget.MaxDurationSeconds != 300 || !a.Repo.Expired(original) {
		t.Fatal("expired original budget or pause changed", original, err)
	}
	// Re-reading the same completed scheduler cannot create another request.
	svc.develop(ctx, p, &final)
	same, err := a.Repo.Get(ctx, runner.pausedID)
	if err != nil || !same.CreatedAt.Equal(original.CreatedAt) || same.Budget != original.Budget {
		t.Fatal("original deadline was rewritten", same, err)
	}
	var inputs, signals, attempts, runs int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_inputs WHERE run_id=$1),(SELECT count(*) FROM runtime_outbox WHERE run_id=$1 AND kind='signal'),(SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM runtime_runs WHERE data->>'councilReportId'=$2)`, runner.pausedID, report.ID).Scan(&inputs, &signals, &attempts, &runs); err != nil || inputs != 0 || signals != 0 || attempts != 0 || runs != 1 || calls.Load() != 0 {
		t.Fatal("expired original created new work", inputs, signals, attempts, runs, calls.Load(), err)
	}
}

func TestProductTeamPGDailyReadsEditsChecksAndResumesOriginalRun(t *testing.T) {
	store, p, a := observationPGFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, err := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", ExecutionEnabled: true, AIEnabled: true, DailyHour: 0, Timezone: "Asia/Singapore", MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: 1}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err = os.MkdirAll(filepath.Join(root, "web"), 0700); err != nil {
		t.Fatal(err)
	}
	content := "export const value = 1;\n"
	if err = os.WriteFile(filepath.Join(root, "web", "value.ts"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "web"}, {"-c", "user.name=Product Team Test", "-c", "user.email=product-team@example.invalid", "-c", "core.hooksPath=", "commit", "-qm", "fixture"}} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	program, _ := os.Executable()
	engine := &productdev.Engine{Root: root, WorkspaceID: p.WorkspaceID, StateRoot: t.TempDir(), Checks: map[string]productdev.Check{"verify": {Program: program, Args: []string{"-test.run=^TestProductTeamActualCheckProcess$", "--", "product-team-real-check"}, Timeout: 15 * time.Second}}}
	var calls, developers atomic.Int32
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
		}
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		policy := req.Messages[0].Content
		text := "按真实采样提出判断并保留未知。"
		tools := []gateway.ToolCall{}
		if len(req.Tools) > 0 {
			tools = []gateway.ToolCall{observationCall("runtime", "council_runtime_summary")}
		}
		if strings.Contains(policy, "本轮汇总全部已完成讨论") {
			text = `{"summary":"修复一个有证据的源码问题","findings":[],"actions":[{"title":"修复界面常量","rationale":"修改web/value.ts中的值","priority":"P1","verification":"运行固定verify检查"}],"dissent":[]}`
		}
		if strings.Contains(policy, "开发执行席") {
			if developers.Add(1) == 1 {
				text = `{"readPaths":["web/value.ts"]}`
			} else {
				if !strings.Contains(fmt.Sprint(req.Messages), hash) {
					t.Error("developer did not receive actual source digest")
				}
				raw, _ := json.Marshal(developmentReply{Edits: []developmentEdit{{Path: "web/value.ts", BeforeSHA256: hash, OldText: "value = 1", NewText: "value = 2"}}, Checks: []string{"verify"}})
				text = string(raw)
			}
		}
		finish := "stop"
		if len(tools) > 0 {
			finish = "tool_calls"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": gateway.Message{Role: "assistant", Content: text, ToolCalls: tools}, "finish_reason": finish}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 10}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "isolated-fixture", AllowHTTP: true}, Client: server.Client()}
	runner := &gatedDevelopmentRunner{councilPGRunner: &councilPGRunner{harness.NewService(store.Pool, nil, a.Gateway), a}, store: store}
	wrapped := &interruptedExecutionStore{Store: store, interrupt: true}
	svc := Service{Store: wrapped, Runner: runner, Executor: &DevelopmentExecutor{Engine: engine}, ObservationAvailable: func() bool { return true }, Available: func() bool { return true }}
	day, _ := data.CouncilDay(cfg, time.Now())
	id := uuid.NewString()
	report, claimed, err := store.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
	if err != nil || !claimed {
		t.Fatal(claimed, err)
	}
	svc.work(ctx, p, report)
	first, err := store.CouncilReport(ctx, p, id)
	if err != nil || first.State != "running" || first.DevelopmentAction == nil {
		t.Fatal(first.State, first.Gaps, err)
	}
	deferred, err := store.UpdateCouncilAction(ctx, p, id, first.Actions[0].ID, data.CouncilActionInput{Status: "deferred", ExpectedRevision: first.Actions[0].Revision}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	waiting, claimed, err := store.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
	if err != nil || !claimed {
		t.Fatal("deferred original lease", claimed, err)
	}
	beforeDeferred := calls.Load()
	svc.work(ctx, p, waiting)
	stillWaiting, err := store.CouncilReport(ctx, p, id)
	if err != nil || stillWaiting.State != "running" || calls.Load() != beforeDeferred || stillWaiting.Actions[0].Execution.RunID != first.Actions[0].Execution.RunID {
		t.Fatal("deferring lost the original scheduler or dispatched another Run", stillWaiting.State, calls.Load(), err)
	}
	if _, err = store.UpdateCouncilAction(ctx, p, id, first.Actions[0].ID, data.CouncilActionInput{Status: "accepted", ExpectedRevision: deferred.Actions[0].Revision}, time.Now()); err != nil {
		t.Fatal("owner could not continue the same deferred original action", err)
	}
	paused, err := store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", AIEnabled: true, ExecutionEnabled: false, DailyHour: 0, Timezone: cfg.Timezone, MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: cfg.Revision}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: first.ProjectID, BranchID: first.BranchID}
	if _, err := runner.svc.EnsureCouncilTurn(ctx, scope, id, uuid.NewString(), id, "developer execution", "{}", 2000); err == nil {
		t.Fatal("queued developer admission ignored the live execution switch")
	}
	if original, found, err := runner.svc.ReadCouncilTurn(ctx, scope, id, first.Actions[0].Execution.RunID); err != nil || !found || original.State != harness.Succeeded {
		t.Fatal("execution pause hid original settled result", err)
	}
	_, err = store.UpdateCouncilConfig(ctx, p, data.CouncilConfigInput{ObservationVersion: 3, ProductTeamTier: "duty", AIEnabled: true, ExecutionEnabled: true, DailyHour: 0, Timezone: cfg.Timezone, MaxModelCalls: 27, MaxOutputTokens: 2000, ExpectedRevision: paused.Revision}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	resume, claimed, err := store.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
	if err != nil || !claimed {
		t.Fatal("recovery lease", claimed, err)
	}
	svc.work(ctx, p, resume)
	final, err := store.CouncilReport(ctx, p, id)
	if err != nil || final.State != "succeeded" || len(final.Actions) != 1 || final.Actions[0].Execution == nil {
		t.Fatal(final.State, final.Gaps, err)
	}
	execution := final.Actions[0].Execution
	if execution.State != "succeeded" || len(execution.Checks) != 1 || execution.Checks[0].ExitCode != 0 || !strings.Contains(execution.Checks[0].Output, "PASS actual") || len(execution.RunIDs) != 2 || developers.Load() != 2 || calls.Load() != 21 {
		t.Fatal(execution, calls.Load(), developers.Load())
	}
	if runner.pausedID == "" || len(runner.resumed) != 1 || runner.resumed[0] != runner.pausedID || execution.RunIDs[0] != runner.pausedID {
		t.Fatal("paused original was not resumed under exactly its old Run ID", runner.pausedID, runner.resumed, execution.RunIDs)
	}
	if raw, e := os.ReadFile(filepath.Join(root, "web", "value.ts")); e != nil || string(raw) != content {
		t.Fatal("original worktree changed", e, string(raw))
	}
	local, e := engine.Inspect(ctx, p.WorkspaceID, execution.ID)
	if e != nil || !strings.Contains(local.Diff, "value = 2") {
		t.Fatal(local, e)
	}
	before := calls.Load()
	same, e := svc.Generate(ctx, p, uuid.NewString(), "ai")
	if e != nil || same.ID != id || calls.Load() != before {
		t.Fatal("same daily report redispatched", e)
	}
	if !strings.Contains(final.Discussion[0].Text, "真实采样") || len(final.Observations) != 6 {
		t.Fatal("v3 observation tools missing", len(final.Observations))
	}
}
