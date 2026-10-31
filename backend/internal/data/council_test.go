package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
	"time"
)

func councilInput(cfg CouncilConfig) CouncilConfigInput {
	return CouncilConfigInput{Enabled: cfg.Enabled, AIEnabled: cfg.AIEnabled, DailyHour: cfg.DailyHour, Timezone: cfg.Timezone, MaxModelCalls: cfg.MaxModelCalls, MaxOutputTokens: cfg.MaxOutputTokens, ExpectedRevision: cfg.Revision}
}

func TestCouncilPermissionsForOwnerAndReadToken(t *testing.T) {
	owner := Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), Role: "owner"}
	got := CouncilPermissionsFor(owner)
	if !got.CanObserve || !got.CanRun || !got.CanAct || !got.CanConfigure || got.Role != "owner" || got.TokenScope != "" {
		t.Fatal(got)
	}
	readonly := owner
	readonly.TokenScope = "read"
	got = CouncilPermissionsFor(readonly)
	if !got.CanObserve || got.CanRun || got.CanAct || got.CanConfigure || got.TokenScope != "read" {
		t.Fatal(got)
	}
}

func TestCouncilValidationAndLocalDay(t *testing.T) {
	cfg := DefaultCouncilConfig()
	if cfg.Enabled || cfg.AIEnabled || len(CouncilRoster()) != 7 {
		t.Fatal(cfg)
	}
	before := time.Date(2026, 10, 20, 0, 59, 0, 0, time.UTC)
	day, due := CouncilDay(cfg, before)
	if day != "2026-10-20" || due {
		t.Fatal(day, due)
	}
	day, due = CouncilDay(cfg, before.Add(time.Minute))
	if day != "2026-10-20" || !due {
		t.Fatal(day, due)
	}
	in := councilInput(cfg)
	in.Timezone = "not/a/timezone"
	if errorCode(validateCouncilConfig(in)) != "invalid_argument" {
		t.Fatal("bad timezone accepted")
	}
	in = councilInput(cfg)
	in.MaxModelCalls = 13
	if errorCode(validateCouncilConfig(in)) != "invalid_argument" {
		t.Fatal("insufficient review rounds accepted")
	}
	now := time.Now()
	signal := CouncilSignalInput{ID: domain.ID(), Kind: "competitor", Title: "竞品线索", Body: "待核实观察", EvidenceType: "inference", SourceLabel: "用户记录", ObservedAt: now.Format(time.RFC3339Nano)}
	if e := validateCouncilSignal(signal, now); e != nil {
		t.Fatal(e)
	}
	signal.SourceURL = "https://user:secret@example.com"
	if errorCode(validateCouncilSignal(signal, now)) != "invalid_argument" {
		t.Fatal("credential URL accepted")
	}
	signal.SourceURL = ""
	signal.ObservedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if errorCode(validateCouncilSignal(signal, now)) != "invalid_argument" {
		t.Fatal("future evidence accepted")
	}
	signal.ObservedAt = now.Format(time.RFC3339Nano)
	signal.Body = strings.Repeat("字", 6001)
	if errorCode(validateCouncilSignal(signal, now)) != "invalid_argument" {
		t.Fatal("oversized evidence accepted")
	}
}

func TestCouncilPGOwnerIsolationSignalIdempotencyAndDailyReport(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	day := now.In(time.FixedZone("Singapore", 8*3600)).Format("2006-01-02")
	editor := insertMessageMember(t, s, p.WorkspaceID, "智囊编辑", "editor")
	if _, e := s.CouncilOverview(ctx, editor); errorCode(e) != "forbidden" {
		t.Fatal("editor saw owner journal", e)
	}
	forged := editor
	forged.Role = "owner"
	if _, e := s.CouncilOverview(ctx, forged); errorCode(e) != "forbidden" {
		t.Fatal("cached role elevated membership", e)
	}
	initial, e := s.CouncilOverview(ctx, p)
	if e != nil || initial.Config.Enabled || initial.Config.AIEnabled || initial.Health.Projects != 1 {
		t.Fatal(initial, e)
	}
	if !initial.Permissions.CanObserve || !initial.Permissions.CanRun || !initial.Permissions.CanAct || !initial.Permissions.CanConfigure || initial.Permissions.Role != "owner" {
		t.Fatal("owner overview missing writable permissions", initial.Permissions)
	}
	readonly := p
	readonly.TokenScope = "read"
	if _, e = s.UpdateCouncilConfig(ctx, readonly, councilInput(initial.Config), now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	readView, e := s.CouncilOverview(ctx, readonly)
	if e != nil || !readView.Permissions.CanObserve || readView.Permissions.CanRun || readView.Permissions.CanAct || readView.Permissions.CanConfigure || readView.Permissions.TokenScope != "read" {
		t.Fatal("read-token overview must expose observe-only permissions", readView.Permissions, e)
	}
	signal := CouncilSignalInput{ID: domain.ID(), Kind: "requirement", Title: "潜在需求", Body: "用户希望更容易恢复任务", EvidenceType: "inference", SourceLabel: "用户提供记录，尚未核实", ObservedAt: now.Format(time.RFC3339Nano)}
	one, e := s.CreateCouncilSignal(ctx, p, signal, now)
	if e != nil {
		t.Fatal(e)
	}
	two, e := s.CreateCouncilSignal(ctx, p, signal, now.Add(time.Minute))
	if e != nil || one.CreatedAt != two.CreatedAt {
		t.Fatal(two, e)
	}
	signal.Body = "changed"
	if _, e = s.CreateCouncilSignal(ctx, p, signal, now); errorCode(e) != "conflict" {
		t.Fatal("request replay changed evidence", e)
	}
	for _, status := range []string{"dispatching", "accepted_pending", "unknown_outcome"} {
		run := domain.ID()
		if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$1,'running','{}')`, run, p.WorkspaceID, project.ID, p.UserID); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,$3,'{}','{}')`, run+"-step-0001", run, status); e != nil {
			t.Fatal(e)
		}
	}
	id := domain.ID()
	report, e := s.GenerateCouncilRuleReportWithID(ctx, p, id, day, now)
	if e != nil || report.ID != id || report.State != "succeeded" || len(report.Discussion) != 0 || report.ProjectID != project.ID || report.BranchID != project.BranchID {
		t.Fatal(report, e)
	}
	if report.Health.UnknownRuns != 1 || report.Health.ActiveRuns != 3 {
		t.Fatal("normal dispatch or accepted pending misclassified as unknown outcome", report.Health)
	}
	alias := domain.ID()
	replay, e := s.GenerateCouncilRuleReportWithID(ctx, p, alias, day, now)
	if e != nil || replay.ID != report.ID {
		t.Fatal(replay, e)
	}
	recovered, e := s.CouncilReport(ctx, p, alias)
	if e != nil || recovered.ID != report.ID {
		t.Fatal("dedup caller could not recover original request", recovered, e)
	}
	nextDay, _ := CouncilDay(initial.Config, now.Add(24*time.Hour))
	if _, e = s.GenerateCouncilRuleReportWithID(ctx, p, alias, nextDay, now); errorCode(e) != "conflict" {
		t.Fatal("request ID crossed days", e)
	}
	// An unrelated workspace ID never authorizes reading the original owner's report.
	other := p
	other.WorkspaceID = domain.ID()
	if _, e = s.CouncilReport(ctx, other, id); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'another owner workspace')`, other.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), other.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CouncilReport(ctx, other, id); errorCode(e) != "not_found" {
		t.Fatal("owner membership in another workspace leaked report", e)
	}
	if _, e = s.CouncilReport(ctx, other, alias); errorCode(e) != "not_found" {
		t.Fatal("request alias leaked across workspace", e)
	}
	foreign, e := s.CouncilOverview(ctx, other)
	if e != nil || len(foreign.Signals) != 0 || len(foreign.Reports) != 0 || foreign.Health.Projects != 0 {
		t.Fatal(foreign, e)
	}
	// Demotion is checked from the database rather than trusting the session role.
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CouncilReport(ctx, p, id); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
}

func TestCouncilPGLeasesFrozenInputAndActionVerification(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	initial, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	input := councilInput(initial.Config)
	input.AIEnabled = true
	input.Enabled = true
	cfg, e := s.UpdateCouncilConfig(ctx, p, input, now)
	if e != nil || cfg.Revision != 2 {
		t.Fatal(cfg, e)
	}
	if _, e = s.UpdateCouncilConfig(ctx, p, input, now); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	day, _ := CouncilDay(cfg, now)
	id := domain.ID()
	report, claimed, e := s.ClaimCouncilReport(ctx, p, id, day, "ai", now)
	if e != nil || !claimed || report.LeaseToken == "" {
		t.Fatal(report, claimed, e)
	}
	_, claimed, e = s.ClaimCouncilReport(ctx, p, domain.ID(), day, "ai", now)
	if e != nil || claimed {
		t.Fatal("parallel owner acquired active report", claimed, e)
	}
	report.Summary = "checkpoint"
	report.Health.Projects = 999
	report.Development = []CouncilEvidence{{ID: "development.snapshot", Type: "fact", Label: "工程快照", Detail: "原始材料", Source: "repository:docs", ObservedAt: now.Format(time.RFC3339Nano)}}
	report.DevelopmentCaptured = true
	report.Actions = []CouncilAction{{ID: domain.ID(), Title: "修正建议", Rationale: "先验证", Priority: "P1", Status: "proposed", Revision: 1}}
	if e = s.SaveCouncilReport(ctx, p, report); e != nil {
		t.Fatal(e)
	}
	report.Revision++
	stored, e := s.CouncilReport(ctx, p, id)
	if e != nil || stored.Health.Projects != 1 || stored.Revision != 2 || stored.LeaseToken != "" {
		t.Fatal(stored, e)
	}
	stale := report
	stale.Revision = 1
	if e = s.SaveCouncilReport(ctx, p, stale); errorCode(e) != "conflict" {
		t.Fatal("stale checkpoint accepted", e)
	}
	if e = s.ReleaseCouncilReportLease(ctx, p, report); e != nil {
		t.Fatal(e)
	}
	pending, e := s.PendingCouncilReports(ctx)
	if e != nil || len(pending) != 1 || pending[0].ID != id {
		t.Fatal(pending, e)
	}
	resumed, claimed, e := s.ClaimCouncilReport(ctx, p, id, day, "ai", time.Now())
	if e != nil || !claimed || resumed.LeaseToken == report.LeaseToken {
		t.Fatal(resumed, claimed, e)
	}
	if e = s.SaveCouncilReport(ctx, p, report); errorCode(e) != "conflict" {
		t.Fatal("old lease overwrote recovery", e)
	}
	resumed.Development[0].Detail = "模型或迟到进程试图替换原始工程事实"
	if e = s.SaveCouncilReport(ctx, p, resumed); e != nil {
		t.Fatal(e)
	}
	resumed.Revision++
	frozen, e := s.CouncilReport(ctx, p, id)
	if e != nil || frozen.Development[0].Detail != "原始材料" {
		t.Fatal("development evidence changed after capture", frozen, e)
	}
	action := resumed.Actions[0]
	if _, e = s.UpdateCouncilAction(ctx, p, id, action.ID, CouncilActionInput{Status: "accepted", ExpectedRevision: 1}, now); errorCode(e) != "conflict" {
		t.Fatal("running report action must remain read-only", e)
	}
	resumed.State = "succeeded"
	if e = s.SaveCouncilReport(ctx, p, resumed); e != nil {
		t.Fatal(e)
	}
	resumed.Revision++
	change := CouncilActionInput{Status: "verified", ExpectedRevision: 1, Verification: "自动检查"}
	if _, e = s.UpdateCouncilAction(ctx, p, id, action.ID, change, now); errorCode(e) != "conflict" {
		t.Fatal("skipped implementation", e)
	}
	change.Status = "accepted"
	accepted, e := s.UpdateCouncilAction(ctx, p, id, action.ID, change, now)
	if e != nil {
		t.Fatal(e)
	}
	change.ExpectedRevision = accepted.Actions[0].Revision
	change.Status = "in_progress"
	doing, e := s.UpdateCouncilAction(ctx, p, id, action.ID, change, now)
	if e != nil {
		t.Fatal(e)
	}
	change.ExpectedRevision = doing.Actions[0].Revision
	change.Status = "verified"
	change.Verification = ""
	if _, e = s.UpdateCouncilAction(ctx, p, id, action.ID, change, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	change.Verification = "实际验证任务A恢复后仍保持原Run，未新增派发"
	done, e := s.UpdateCouncilAction(ctx, p, id, action.ID, change, now)
	if e != nil || done.Actions[0].Status != "verified" {
		t.Fatal(done, e)
	}
	if e = s.SaveCouncilReport(ctx, p, resumed); errorCode(e) != "conflict" {
		t.Fatal("engine overwrote owner action", e)
	}
}

func TestCouncilPGDueScheduleFiltersCompletedAndFutureBeforeLimit(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	cfg := DefaultCouncilConfig()
	cfg.Enabled = true
	cfg.Timezone = "UTC"
	cfg.DailyHour = 0
	raw, _ := json.Marshal(cfg)
	// Older workspaces whose reports already exist must not hide workspace101.
	for i := 0; i < 101; i++ {
		workspace := domain.ID()
		if _, e := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'schedule fixture')`, workspace); e != nil {
			t.Fatal(e)
		}
		if _, e := s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), workspace, p.UserID); e != nil {
			t.Fatal(e)
		}
		if _, e := s.Pool.Exec(ctx, `INSERT INTO council_configs(workspace_id,actor_id,document,updated_at) VALUES($1,$2,$3,$4)`, workspace, p.UserID, raw, now.Add(-time.Hour)); e != nil {
			t.Fatal(e)
		}
		if _, e := s.Pool.Exec(ctx, `INSERT INTO council_reports(id,workspace_id,actor_id,report_day,engine,document) VALUES($1,$2,$3,'2026-10-20','rules','{"state":"succeeded"}')`, domain.ID(), workspace, p.UserID); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.UpdateCouncilConfig(ctx, p, councilInput(cfg), now); e != nil {
		t.Fatal(e)
	}
	due, e := s.DueCouncilPrincipals(ctx, now)
	if e != nil || len(due) != 1 || due[0].WorkspaceID != p.WorkspaceID {
		t.Fatal("completed workspaces starved next due workspace", due, e)
	}
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	input := councilInput(view.Config)
	input.DailyHour = 11
	if _, e = s.UpdateCouncilConfig(ctx, p, input, now); e != nil {
		t.Fatal(e)
	}
	due, e = s.DueCouncilPrincipals(ctx, now)
	if e != nil || len(due) != 0 {
		t.Fatal("future report considered due", due, e)
	}
	due, e = s.DueCouncilPrincipals(ctx, now.Add(time.Hour))
	if e != nil || len(due) != 1 {
		t.Fatal(due, e)
	}
}
