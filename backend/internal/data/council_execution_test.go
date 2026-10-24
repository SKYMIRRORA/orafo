package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func executionSource(path, content string) CouncilExecutionSource {
	digest := sha256.Sum256([]byte(content))
	return CouncilExecutionSource{Path: path, Content: content, SHA256: hex.EncodeToString(digest[:])}
}

func TestCouncilExecutionReceiptRequiresRealChecksAndRelativeSources(t *testing.T) {
	execution := CouncilActionExecution{ID: domain.ID(), State: "succeeded", Checks: []CouncilExecutionCheck{{Name: "unit", ExitCode: 0, Output: "PASS"}}, Sources: []CouncilExecutionSource{executionSource("web/source.ts", "original")}}
	if err := validateCouncilExecution(execution); err != nil {
		t.Fatal(err)
	}
	execution.Checks[0].ExitCode = 1
	if validateCouncilExecution(execution) == nil {
		t.Fatal("a failed actual check cannot be stored as success")
	}
	execution.Checks = nil
	if validateCouncilExecution(execution) == nil {
		t.Fatal("a success assertion without check receipts was accepted")
	}
	execution.State = "running"
	execution.Sources[0].Content = "different from frozen digest"
	if validateCouncilExecution(execution) == nil {
		t.Fatal("source digest did not prove its actual bytes")
	}
	execution.Sources = nil
	for _, file := range []string{"../outside", "/absolute", "C:/private", "web\\source.ts", "web/../source.ts"} {
		execution.ChangedFiles = []string{file}
		if validateCouncilExecution(execution) == nil {
			t.Fatalf("unsafe relative file %q accepted", file)
		}
	}
	execution.ChangedFiles = nil
	execution.RunIDs = []string{domain.ID()}
	execution.RunIDs = append(execution.RunIDs, execution.RunIDs[0])
	if validateCouncilExecution(execution) == nil {
		t.Fatal("a second step reused the first step's Run identity")
	}
}

func TestCouncilExecutionOriginalIdentityAndFrozenMaterials(t *testing.T) {
	original := CouncilActionExecution{ID: domain.ID(), State: "running", Step: 1, RunID: domain.ID(), SchedulerReportID: domain.ID(), Sources: []CouncilExecutionSource{executionSource("web/original.ts", "frozen")}}
	original.RunIDs = []string{original.RunID}
	next := original
	next.Step = 2
	next.RunIDs = append(append([]string{}, original.RunIDs...), domain.ID())
	next.Sources = append(append([]CouncilExecutionSource{}, original.Sources...), executionSource("backend/other.go", "read later"))
	if err := councilExecutionTransition(original, next); err != nil {
		t.Fatal(err)
	}
	modified := next
	modified.RunIDs = []string{domain.ID(), next.RunIDs[1]}
	if councilExecutionTransition(original, modified) == nil {
		t.Fatal("an admitted step's original Run was replaced")
	}
	modified = next
	modified.Sources = []CouncilExecutionSource{executionSource("web/original.ts", "rewritten")}
	if councilExecutionTransition(original, modified) == nil {
		t.Fatal("a frozen source was silently updated")
	}
	modified = next
	modified.SchedulerReportID = domain.ID()
	if councilExecutionTransition(original, modified) == nil {
		t.Fatal("an execution moved to a different scheduler report")
	}
	original.State = "unknown"
	next = original
	next.UpdatedAt = time.Now().Format(time.RFC3339Nano)
	if err := councilExecutionTransition(original, next); err != nil {
		t.Fatal("reading the same unknown receipt must remain possible", err)
	}
	next.State = "running"
	if councilExecutionTransition(original, next) == nil {
		t.Fatal("unknown execution authorized a retry")
	}
	original.State, original.PlanJSON = "running", json.RawMessage(`{"checks":["unit"]}`)
	next = original
	next.PlanJSON = json.RawMessage(`{"checks":["different"]}`)
	if councilExecutionTransition(original, next) == nil {
		t.Fatal("admitted execution plan changed")
	}
}

func TestCouncilCarryoverOnlyContinuesUnfinishedDispositions(t *testing.T) {
	for _, status := range []string{"proposed", "accepted", "in_progress"} {
		if !councilActionContinuable(CouncilAction{Status: status}) {
			t.Fatalf("unfinished action %s was dropped", status)
		}
	}
	for _, status := range []string{"verified", "rejected", "deferred", "done", "dismissed", "paused", ""} {
		if councilActionContinuable(CouncilAction{Status: status}) {
			t.Fatalf("owner disposition %s was ignored", status)
		}
	}
}

func insertExecutionReport(t *testing.T, s *Store, p Principal, day string, actions []CouncilAction, now time.Time) CouncilReport {
	t.Helper()
	report := CouncilReport{ID: domain.ID(), Day: day, State: "succeeded", Engine: "ai", Config: CouncilConfig{ObservationVersion: 3, AIEnabled: true, ExecutionEnabled: true, Timezone: "Asia/Singapore"}, Actions: actions, Revision: 1}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(context.Background(), `INSERT INTO council_reports(id,workspace_id,actor_id,report_day,engine,document,created_at,updated_at) VALUES($1,$2,$3,$4::date,'ai',$5,$6,$6)`, report.ID, p.WorkspaceID, p.UserID, day, raw, now)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func enableExecutionConfig(t *testing.T, s *Store, p Principal) {
	t.Helper()
	cfg := DefaultCouncilConfig()
	cfg.ObservationVersion, cfg.ProductTeamTier, cfg.MaxModelCalls = 3, "duty", 21
	cfg.AIEnabled, cfg.ExecutionEnabled = true, true
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(context.Background(), `INSERT INTO council_configs(workspace_id,actor_id,document) VALUES($1,$2,$3) ON CONFLICT(workspace_id) DO UPDATE SET document=excluded.document`, p.WorkspaceID, p.UserID, raw); err != nil {
		t.Fatal(err)
	}
}

func TestCouncilExecutionPGConcurrentClaimAndOwnerDisposition(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	enableExecutionConfig(t, s, p)
	action := CouncilAction{ID: domain.ID(), Title: "Fix isolated source", Status: "proposed", Revision: 1}
	report := insertExecutionReport(t, s, p, now.AddDate(0, 0, -1).Format("2006-01-02"), []CouncilAction{action}, now)
	executionID := domain.ID()
	var wait sync.WaitGroup
	claims := make(chan bool, 8)
	errors := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, claimed, err := s.ClaimCouncilActionExecution(ctx, p, report.ID, action.ID, executionID, 1, now)
			claims <- claimed
			errors <- err
		}()
	}
	wait.Wait()
	close(claims)
	close(errors)
	winners := 0
	for claimed := range claims {
		if claimed {
			winners++
		}
	}
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	if winners != 1 {
		t.Fatalf("execution was dispatched %d times", winners)
	}
	current, err := s.CouncilReport(ctx, p, report.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimed := current.Actions[0]
	if claimed.Execution == nil || claimed.Execution.State != "queued" || claimed.Status != "proposed" {
		t.Fatal("claim pretended to have performed work", claimed)
	}
	execution := *claimed.Execution
	execution.State = "running"
	execution.RunID = domain.ID()
	execution.RunIDs = []string{execution.RunID}
	execution.Step = 1
	claimed, err = s.SaveCouncilActionExecution(ctx, p, report.ID, action.ID, claimed.Revision, execution, now)
	if err != nil {
		t.Fatal(err)
	}
	paused, err := s.UpdateCouncilAction(ctx, p, report.ID, action.ID, CouncilActionInput{ExpectedRevision: claimed.Revision, Status: "deferred", Verification: "owner paused"}, now)
	if err != nil {
		t.Fatal(err)
	}
	execution.State = "succeeded"
	execution.ChangedFiles = []string{"web/source.ts"}
	execution.Checks = []CouncilExecutionCheck{{Name: "unit", ExitCode: 0, Output: "PASS"}}
	if _, err = s.SaveCouncilActionExecution(ctx, p, report.ID, action.ID, claimed.Revision, execution, now); errorCode(err) != "conflict" {
		t.Fatal("a stale execution overwrote owner action revision", err)
	}
	completed, err := s.SaveCouncilActionExecution(ctx, p, report.ID, action.ID, paused.Actions[0].Revision, execution, now)
	if err != nil || completed.Status != "deferred" || completed.Execution.State != "succeeded" {
		t.Fatal("late receipt lost the owner's pause", completed, err)
	}
	if _, next, err := s.ClaimCouncilActionExecution(ctx, p, report.ID, action.ID, domain.ID(), completed.Revision, now.AddDate(0, 0, 1)); err != nil || next {
		t.Fatal("a successful original execution was dispatched again", next, err)
	}
}

func TestCouncilExecutionPGRunningActionPauseAndResumeKeepOriginalIdentity(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	runID, executionID := domain.ID(), domain.ID()
	action := CouncilAction{ID: domain.ID(), Title: "Current development", Status: "in_progress", Revision: 1, Execution: &CouncilActionExecution{ID: executionID, State: "running", RunID: runID, RunIDs: []string{runID}, Step: 1}}
	other := CouncilAction{ID: domain.ID(), Title: "Unselected suggestion", Status: "proposed", Revision: 1}
	report := insertExecutionReport(t, s, p, now.Format("2006-01-02"), []CouncilAction{action, other}, now)
	report.State = "running"
	report.DevelopmentAction = &CouncilDevelopmentAction{ReportID: report.ID, ActionID: action.ID, ExecutionID: executionID}
	storeReport := func() {
		t.Helper()
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Pool.Exec(ctx, `UPDATE council_reports SET document=$2,revision=$3 WHERE id=$1`, report.ID, raw, report.Revision); err != nil {
			t.Fatal(err)
		}
	}
	storeReport()
	for _, in := range []struct{ id, status string }{{other.ID, "deferred"}, {action.ID, "accepted"}, {action.ID, "in_progress"}, {action.ID, "verified"}} {
		if _, err := s.UpdateCouncilAction(ctx, p, report.ID, in.id, CouncilActionInput{ExpectedRevision: 1, Status: in.status, Verification: "does not authorize finishing an active execution"}, now); errorCode(err) != "conflict" {
			t.Fatalf("active report accepted unrelated or completion action %s: %v", in.status, err)
		}
	}
	paused, err := s.UpdateCouncilAction(ctx, p, report.ID, action.ID, CouncilActionInput{ExpectedRevision: 1, Status: "deferred", Verification: "owner pause"}, now)
	if err != nil || paused.State != "running" || paused.Actions[0].Status != "deferred" {
		t.Fatal("owner could not pause the current execution", paused, err)
	}
	if _, err = s.UpdateCouncilAction(ctx, p, report.ID, action.ID, CouncilActionInput{ExpectedRevision: 1, Status: "accepted"}, now); errorCode(err) != "conflict" {
		t.Fatal("stale owner decision overwrote the pause", err)
	}
	resumed, err := s.UpdateCouncilAction(ctx, p, report.ID, action.ID, CouncilActionInput{ExpectedRevision: paused.Actions[0].Revision, Status: "accepted", Verification: "continue original"}, now)
	if err != nil || resumed.State != "running" || resumed.Actions[0].Status != "accepted" || resumed.Actions[0].Execution.ID != executionID || resumed.Actions[0].Execution.RunID != runID || len(resumed.Actions[0].ExecutionAttempts) != 0 {
		t.Fatal("resume did not retain the original action and execution", resumed, err)
	}
	report = resumed
	report.DevelopmentAction.ExecutionID = domain.ID()
	storeReport()
	if _, err = s.UpdateCouncilAction(ctx, p, report.ID, action.ID, CouncilActionInput{ExpectedRevision: resumed.Actions[0].Revision, Status: "deferred"}, now); errorCode(err) != "conflict" {
		t.Fatal("a mismatched execution reference enabled a control", err)
	}
}

func TestCouncilExecutionPGCarryoverScopeBoundsAndNewDayAttempt(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Date(2026, 10, 21, 5, 0, 0, 0, time.UTC)
	enableExecutionConfig(t, s, p)
	one, two := CouncilAction{ID: domain.ID(), Status: "in_progress", Revision: 1}, CouncilAction{ID: domain.ID(), Status: "accepted", Revision: 1}
	report := insertExecutionReport(t, s, p, "2026-10-20", []CouncilAction{one, {ID: domain.ID(), Status: "verified", Revision: 1}, two, {ID: domain.ID(), Status: "deferred", Revision: 1}}, now)
	otherOwner := insertMessageMember(t, s, p.WorkspaceID, "other execution owner", "owner")
	insertExecutionReport(t, s, otherOwner, "2026-10-19", []CouncilAction{{ID: domain.ID(), Status: "in_progress", Revision: 1}}, now)
	items, gaps, err := s.CouncilCarryoverActions(ctx, p, "2026-10-21", 1)
	if err != nil || len(items) != 1 || len(gaps) != 1 || items[0].ReportID != report.ID || items[0].Action.ID != one.ID {
		t.Fatal(items, gaps, err)
	}
	items, gaps, err = s.CouncilCarryoverActions(ctx, p, "2026-10-21", 10)
	if err != nil || len(items) != 2 || len(gaps) != 0 {
		t.Fatal("another owner or a terminal/deferred action leaked", items, gaps, err)
	}
	if _, _, err = s.ClaimCouncilActionExecution(ctx, otherOwner, report.ID, one.ID, domain.ID(), 1, now); errorCode(err) != "not_found" {
		t.Fatal("another owner claimed private original action", err)
	}
	firstID := domain.ID()
	claimed, first, err := s.ClaimCouncilActionExecution(ctx, p, report.ID, one.ID, firstID, 1, now)
	if err != nil || !first {
		t.Fatal(claimed, first, err)
	}
	blocked := *claimed.Execution
	blocked.State, blocked.Error = "blocked", "source is dirty"
	claimed, err = s.SaveCouncilActionExecution(ctx, p, report.ID, one.ID, claimed.Revision, blocked, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.ClaimCouncilActionExecution(ctx, p, report.ID, one.ID, domain.ID(), claimed.Revision, now.Add(time.Hour)); errorCode(err) != "conflict" {
		t.Fatal("same-day failed attempt retried", err)
	}
	nextID := domain.ID()
	continued, next, err := s.ClaimCouncilActionExecution(ctx, p, report.ID, one.ID, nextID, claimed.Revision, now.AddDate(0, 0, 1))
	if err != nil || !next || continued.ID != one.ID || continued.Execution.ID != nextID || len(continued.ExecutionAttempts) != 1 || continued.ExecutionAttempts[0].ID != firstID {
		t.Fatal("next-day continuation replaced the original action or receipt", continued, next, err)
	}
	unknown := *continued.Execution
	unknown.State, unknown.Error = "unknown", "check result unavailable"
	continued, err = s.SaveCouncilActionExecution(ctx, p, report.ID, one.ID, continued.Revision, unknown, now.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if original, retry, err := s.ClaimCouncilActionExecution(ctx, p, report.ID, one.ID, domain.ID(), continued.Revision, now.AddDate(0, 0, 2)); err != nil || retry || original.Execution.ID != nextID || !strings.Contains(original.Execution.Error, "unavailable") {
		t.Fatal("unknown result became a new attempt", original, retry, err)
	}
}
