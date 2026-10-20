package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"sync"
	"testing"
	"time"
)

func repairPGFixture(t *testing.T) (*Store, Principal, CouncilReport, CouncilValidationError) {
	t.Helper()
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	cfg := DefaultCouncilConfig()
	input := councilInput(cfg)
	input.AIEnabled = true
	input.MaxModelCalls = 14
	if _, e := s.UpdateCouncilConfig(ctx, p, input, now); e != nil {
		t.Fatal(e)
	}
	day, _ := CouncilDay(cfg, now)
	r, claimed, e := s.ClaimCouncilReport(ctx, p, domain.ID(), day, "ai", now)
	if e != nil || !claimed {
		t.Fatal(r, claimed, e)
	}
	agents := []string{"strategist", "empathy", "engineering", "market", "creative", "redteam", "moderator"}
	for i := 0; i < 14; i++ {
		phase := "independent"
		agent := agents[i%7]
		if i >= 7 && i < 13 {
			phase = "challenge"
			agent = agents[i-7]
		}
		if i == 13 {
			phase = "synthesis"
			agent = "moderator"
		}
		text := "保留原始成员意见"
		if i == 13 {
			text = `{"summary":"非法"引号"","findings":[],"actions":[],"dissent":[]}`
		}
		id := domain.ID()
		scope := domain.Row{"workspaceId": p.WorkspaceID, "actorId": p.UserID, "projectId": r.ProjectID, "branchId": r.BranchID}
		raw, _ := json.Marshal(domain.Row{"councilReportId": r.ID, "scope": scope})
		result, _ := json.Marshal(domain.Row{"text": text})
		if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result) VALUES($1,$2,$3,$4,$5,'succeeded',$6,$7)`, id, p.WorkspaceID, r.ProjectID, p.UserID, r.ID, raw, result); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}',$3)`, id+"-step-0001", id, result); e != nil {
			t.Fatal(e)
		}
		r.Discussion = append(r.Discussion, CouncilDiscussion{AgentID: agent, Phase: phase, RunID: id, State: "succeeded", Text: text})
	}
	r.State = "failed"
	r.Summary = "原综合严格失败"
	r.DevelopmentCaptured = true
	r.Development = []CouncilEvidence{{ID: "development.frozen", Type: "observation", Detail: "原观察", Source: "fixture"}}
	if e = s.SaveCouncilReport(ctx, p, r); e != nil {
		t.Fatal(e)
	}
	r.Revision++
	validation := CouncilValidationError{RunID: r.Discussion[13].RunID, Phase: "synthesis", Code: "invalid_synthesis", Message: "offset=21：原JSON语法无效", RecordedAt: now.Format(time.RFC3339Nano)}
	return s, p, r, validation
}
func councilFrozenJSON(r CouncilReport) string {
	b, _ := json.Marshal(struct {
		Config      CouncilConfig
		Health      CouncilHealth
		Development []CouncilEvidence
		Signals     []CouncilSignal
		Discussion  []CouncilDiscussion
	}{r.Config, r.Health, r.Development, r.Signals, r.Discussion[:14]})
	return string(b)
}

func TestCouncilRepairPGExplicitBudgetAtomicOriginalsAndIdempotency(t *testing.T) {
	s, p, r, validation := repairPGFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	request := CouncilRepairInput{ID: domain.ID(), ExpectedRevision: r.Revision, ReviewNotes: []string{"本评议不冒充原来源事实；先核对授权记录"}}
	if _, _, e := s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now); errorCode(e) != "conflict" {
		t.Fatal("fourteen cap silently expanded", e)
	}
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	input := councilInput(view.Config)
	input.MaxModelCalls = 16
	input.MaxOutputTokens = 4000
	cfg, e := s.UpdateCouncilConfig(ctx, p, input, now)
	if e != nil {
		t.Fatal(e)
	}
	readonly := p
	readonly.TokenScope = "read"
	if _, _, e = s.AuthorizeCouncilRepair(ctx, readonly, r.ID, request, validation, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	editor := insertMessageMember(t, s, p.WorkspaceID, "修订编辑无权", "editor")
	if _, _, e = s.AuthorizeCouncilRepair(ctx, editor, r.ID, request, validation, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	// A stored succeeded label without the actual settled attempt is insufficient.
	if _, e = s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='unknown_outcome' WHERE run_id=$1`, r.Discussion[2].RunID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now); errorCode(e) != "conflict" {
		t.Fatal("unknown original admitted replacement", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='succeeded' WHERE run_id=$1`, r.Discussion[2].RunID); e != nil {
		t.Fatal(e)
	}
	original := councilFrozenJSON(r)
	authorized, claimed, e := s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now)
	if e != nil || !claimed || authorized.Config.MaxModelCalls != 14 || authorized.RepairAuthorization.MaxRepairs != 2 || authorized.RepairAuthorization.ConfigRevision != cfg.Revision || authorized.RepairAuthorization.MaxOutputTokens != 4000 {
		t.Fatal(authorized, claimed, e)
	}
	if councilFrozenJSON(authorized) != original || authorized.LeaseToken == "" || authorized.Revision != r.Revision+1 {
		t.Fatal("original inputs or lease broken", authorized)
	}
	replay, claimed, e := s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now)
	if e != nil || claimed || replay.Revision != authorized.Revision {
		t.Fatal("same request duplicated admission", replay, claimed, e)
	}
	changed := request
	changed.ReviewNotes = []string{"不同评议"}
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, changed, validation, now); errorCode(e) != "conflict" {
		t.Fatal("same identity changed notes", e)
	}
	changed = request
	changed.ID = domain.ID()
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, changed, validation, now); errorCode(e) != "conflict" {
		t.Fatal("second admission expanded budget", e)
	}
	if e = s.SaveCouncilReport(ctx, p, r); errorCode(e) != "conflict" {
		t.Fatal("old report lease erased new authorization", e)
	}
	authorized.RepairAuthorization.MaxRepairs = 99
	authorized.Discussion[0].Text = "被替换的旧意见"
	if e = s.SaveCouncilReport(ctx, p, authorized); errorCode(e) != "conflict" {
		t.Fatal("original discussion rewritten", e)
	}
	stored, e := s.CouncilReport(ctx, p, request.ID)
	if e != nil || stored.RepairAuthorization.MaxRepairs != 2 || councilFrozenJSON(stored) != original {
		t.Fatal("original ID recovery or frozen authorization changed", stored, e)
	}
	// Even a current valid lease cannot silently enlarge the frozen authorization.
	stored.RepairAuthorization.MaxRepairs = 99
	stored.RepairAuthorization.ReviewNotes = []string{"替换冻结评议"}
	stored.LeaseToken = authorized.LeaseToken
	if e = s.SaveCouncilReport(ctx, p, stored); e != nil {
		t.Fatal(e)
	}
	stored, e = s.CouncilReport(ctx, p, r.ID)
	if e != nil || stored.RepairAuthorization.MaxRepairs != 2 || len(stored.RepairAuthorization.ReviewNotes) != 1 || stored.RepairAuthorization.ReviewNotes[0] != request.ReviewNotes[0] || councilFrozenJSON(stored) != original {
		t.Fatal("current lease replaced frozen authorization", stored, e)
	}
}

func TestCouncilRepairPGConcurrentAdmissionUsesOneAuthorization(t *testing.T) {
	s, p, r, validation := repairPGFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	input := councilInput(view.Config)
	input.MaxModelCalls = 16
	if _, e = s.UpdateCouncilConfig(ctx, p, input, now); e != nil {
		t.Fatal(e)
	}
	request := CouncilRepairInput{ID: domain.ID(), ExpectedRevision: r.Revision, ReviewNotes: []string{"同一授权不能重复扩额"}}
	type result struct {
		report  CouncilReport
		claimed bool
		err     error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			report, claimed, err := s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now)
			results <- result{report, claimed, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	claims := 0
	for out := range results {
		if out.err != nil || out.report.RepairAuthorization == nil || out.report.RepairAuthorization.RequestID != request.ID || out.report.Revision != r.Revision+1 {
			t.Fatal("concurrent admission failed original recovery", out)
		}
		if out.claimed {
			claims++
		}
	}
	if claims != 1 {
		t.Fatal("expected exactly one persisted authorization", claims)
	}
	var aliases int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM council_report_requests WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, request.ID).Scan(&aliases); e != nil || aliases != 1 {
		t.Fatal("request identity duplicated", aliases, e)
	}
}

func TestCouncilRepairPGDisableRevisionAndReviewInput(t *testing.T) {
	s, p, r, validation := repairPGFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	input := councilInput(view.Config)
	input.MaxModelCalls = 16
	input.AIEnabled = false
	cfg, e := s.UpdateCouncilConfig(ctx, p, input, now)
	if e != nil {
		t.Fatal(e)
	}
	request := CouncilRepairInput{ID: domain.ID(), ExpectedRevision: r.Revision}
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now); errorCode(e) != "forbidden" {
		t.Fatal("disabled AI authorized new calls", e)
	}
	input = councilInput(cfg)
	input.AIEnabled = true
	if _, e = s.UpdateCouncilConfig(ctx, p, input, now); e != nil {
		t.Fatal(e)
	}
	stale := request
	stale.ExpectedRevision = 999
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, stale, validation, now); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now.Add(24*time.Hour)); errorCode(e) != "conflict" {
		t.Fatal("expired report accepted", e)
	}
	request.ReviewNotes = []string{strings.Repeat("字", 801)}
	if _, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, request, validation, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
}
