package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func publishedRepairPGFixture(t *testing.T) (*Store, Principal, CouncilReport) {
	t.Helper()
	s, p, r, validation := repairPGFixture(t)
	ctx, now := context.Background(), time.Now().UTC()
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	input := councilInput(view.Config)
	input.MaxModelCalls = 16
	if _, e = s.UpdateCouncilConfig(ctx, p, input, now); e != nil {
		t.Fatal(e)
	}
	r, _, e = s.AuthorizeCouncilRepair(ctx, p, r.ID, CouncilRepairInput{ID: domain.ID(), ExpectedRevision: r.Revision, ReviewNotes: []string{"原授权评议保留"}}, validation, now)
	if e != nil {
		t.Fatal(e)
	}
	id := uuid.NewSHA1(uuid.MustParse(r.ID), []byte("council.v1/synthesis_repair_1/moderator")).String()
	text := `{"summary":"JSON合法但语义待审","findings":[],"actions":[],"dissent":[]}`
	scope := domain.Row{"workspaceId": p.WorkspaceID, "actorId": p.UserID, "projectId": r.ProjectID, "branchId": r.BranchID}
	raw, _ := json.Marshal(domain.Row{"councilReportId": r.ID, "scope": scope})
	result, _ := json.Marshal(domain.Row{"text": text})
	if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result) VALUES($1,$2,$3,$4,$5,'succeeded',$6,$7)`, id, p.WorkspaceID, r.ProjectID, p.UserID, r.ID, raw, result); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}',$3)`, id+"-step-0001", id, result); e != nil {
		t.Fatal(e)
	}
	r.Discussion = append(r.Discussion, CouncilDiscussion{AgentID: "moderator", Phase: "synthesis_repair_1", RunID: id, State: "succeeded", Text: text})
	r.State = "succeeded"
	r.Actions = []CouncilAction{{ID: domain.ID(), Title: "尚未处置的行动", Status: "proposed", Revision: 1, Verification: "已有验收标准不等于已处置"}}
	if e = s.SaveCouncilReport(ctx, p, r); e != nil {
		t.Fatal(e)
	}
	r.Revision++
	return s, p, r
}

func TestCouncilSemanticReviewPGConcurrentImmutableAndIdempotent(t *testing.T) {
	s, p, r := publishedRepairPGFixture(t)
	ctx, now := context.Background(), time.Now().UTC()
	in := CouncilRepairInput{ID: domain.ID(), ExpectedRevision: r.Revision, ReviewRunID: r.Discussion[14].RunID, ReviewNotes: []string{"缺证不能推未实现；请核13份原意见"}}
	base, _ := json.Marshal(r)
	auth, _ := json.Marshal(r.RepairAuthorization)
	type result struct {
		r       CouncilReport
		claimed bool
		e       error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			out, claimed, e := s.ReviewCouncilRepair(ctx, p, r.ID, in, now)
			results <- result{out, claimed, e}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	claims := 0
	var reviewed CouncilReport
	for out := range results {
		if out.e != nil || len(out.r.RepairReviews) != 1 || out.r.Revision != r.Revision+1 {
			t.Fatal(out)
		}
		if out.claimed {
			claims++
			reviewed = out.r
		}
	}
	if claims != 1 {
		t.Fatal("duplicate review admission", claims)
	}
	if _, e := s.UpdateCouncilAction(ctx, p, r.ID, r.Actions[0].ID, CouncilActionInput{Status: "accepted", ExpectedRevision: 1}, now); errorCode(e) != "conflict" {
		t.Fatal("old tab changed action while repair running", e)
	}
	gotAuth, _ := json.Marshal(reviewed.RepairAuthorization)
	previousActions, _ := json.Marshal(reviewed.RepairReviews[0].PreviousActions)
	originalActions, _ := json.Marshal(r.Actions)
	if string(previousActions) != string(originalActions) {
		t.Fatal("semantic review lost replaced action identities and metadata")
	}
	if string(auth) != string(gotAuth) || councilFrozenJSON(reviewed) != councilFrozenJSON(r) || reviewed.Discussion[14] != r.Discussion[14] || reviewed.State != "running" || reviewed.ValidationErrors[1].Code != "owner_review_rejected" {
		t.Fatal("review rewrote original material or authorization", reviewed)
	}
	if e := s.SaveCouncilReport(ctx, p, r); errorCode(e) != "conflict" {
		t.Fatal("stale lease overwrote review", e)
	}
	changed := in
	changed.ReviewNotes = []string{"偷偷换评议"}
	if _, _, e := s.ReviewCouncilRepair(ctx, p, r.ID, changed, now); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	cfg := councilInput(view.Config)
	cfg.AIEnabled = false
	if _, e = s.UpdateCouncilConfig(ctx, p, cfg, now); e != nil {
		t.Fatal(e)
	}
	replay, claimed, e := s.ReviewCouncilRepair(ctx, p, r.ID, in, now)
	if e != nil || claimed || replay.RepairReviews[0].RequestID != in.ID {
		t.Fatal("idempotent review recovery lost", replay, claimed, e)
	}
	reviewed.RepairReviews[0].ReviewNotes = []string{"engine试图改评阅"}
	if e = s.SaveCouncilReport(ctx, p, reviewed); e != nil {
		t.Fatal(e)
	}
	stored, e := s.CouncilReport(ctx, p, in.ID)
	if e != nil || stored.RepairReviews[0].ReviewNotes[0] != in.ReviewNotes[0] {
		t.Fatal("engine changed frozen review", stored, e)
	}
	var original CouncilReport
	if e = json.Unmarshal(base, &original); e != nil || councilFrozenJSON(stored) != councilFrozenJSON(original) {
		t.Fatal("original input changed", e)
	}
	// A new publication has a new action identity; old tabs cannot act on it.
	stored.LeaseToken = reviewed.LeaseToken
	stored.State = "succeeded"
	stored.Actions = []CouncilAction{{ID: domain.ID(), Title: "新综合的新行动", Status: "proposed", Revision: 1}}
	if e = s.SaveCouncilReport(ctx, p, stored); e != nil {
		t.Fatal(e)
	}
	if _, e = s.UpdateCouncilAction(ctx, p, r.ID, r.Actions[0].ID, CouncilActionInput{Status: "accepted", ExpectedRevision: 1}, now); errorCode(e) != "not_found" {
		t.Fatal("old action identity accepted new publication", e)
	}
}

func TestCouncilSemanticReviewPGRejectsUnknownDisposedDisabledAndExpired(t *testing.T) {
	s, p, r := publishedRepairPGFixture(t)
	ctx, now := context.Background(), time.Now().UTC()
	in := CouncilRepairInput{ID: domain.ID(), ExpectedRevision: r.Revision, ReviewRunID: r.Discussion[14].RunID, ReviewNotes: []string{"明确语义驳回"}}
	readonly := p
	readonly.TokenScope = "read"
	if _, _, e := s.ReviewCouncilRepair(ctx, readonly, r.ID, in, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	editor := insertMessageMember(t, s, p.WorkspaceID, "评议编辑无权", "editor")
	if _, _, e := s.ReviewCouncilRepair(ctx, editor, r.ID, in, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	stale := in
	stale.ExpectedRevision++
	if _, _, e := s.ReviewCouncilRepair(ctx, p, r.ID, stale, now); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	empty := in
	empty.ReviewNotes = nil
	if _, _, e := s.ReviewCouncilRepair(ctx, p, r.ID, empty, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, _, e := s.ReviewCouncilRepair(ctx, p, r.ID, in, now.Add(24*time.Hour)); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	for _, status := range []string{"dispatching", "accepted_pending", "unknown_outcome"} {
		if _, e := s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status=$2 WHERE run_id=$1`, in.ReviewRunID, status); e != nil {
			t.Fatal(e)
		}
		if _, _, e := s.ReviewCouncilRepair(ctx, p, r.ID, in, now); errorCode(e) != "conflict" {
			t.Fatal("unresolved receipt admitted next repair", status, e)
		}
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='succeeded' WHERE run_id=$1`, in.ReviewRunID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='interrupted' WHERE id=$1`, in.ReviewRunID); e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.ReviewCouncilRepair(ctx, p, r.ID, in, now); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, in.ReviewRunID); e != nil {
		t.Fatal(e)
	}
	view, e := s.CouncilOverview(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	cfg := councilInput(view.Config)
	cfg.AIEnabled = false
	disabled, e := s.UpdateCouncilConfig(ctx, p, cfg, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.ReviewCouncilRepair(ctx, p, r.ID, in, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	cfg = councilInput(disabled)
	cfg.AIEnabled = true
	if _, e = s.UpdateCouncilConfig(ctx, p, cfg, now); e != nil {
		t.Fatal(e)
	}
	updated, e := s.UpdateCouncilAction(ctx, p, r.ID, r.Actions[0].ID, CouncilActionInput{Status: "accepted", ExpectedRevision: 1}, now)
	if e != nil {
		t.Fatal(e)
	}
	updated, e = s.UpdateCouncilAction(ctx, p, r.ID, r.Actions[0].ID, CouncilActionInput{Status: "proposed", ExpectedRevision: 2}, now)
	if e != nil {
		t.Fatal(e)
	}
	in.ExpectedRevision = updated.Revision
	if _, _, e = s.ReviewCouncilRepair(ctx, p, r.ID, in, now); errorCode(e) != "conflict" {
		t.Fatal("disposed then restored action overwritten", e)
	}
}

func TestCouncilSavePGCannotOverwriteDispositionFromAnotherWriter(t *testing.T) {
	s, p, r := publishedRepairPGFixture(t)
	ctx, now := context.Background(), time.Now().UTC()
	updated, e := s.UpdateCouncilAction(ctx, p, r.ID, r.Actions[0].ID, CouncilActionInput{Status: "accepted", ExpectedRevision: 1}, now)
	if e != nil {
		t.Fatal(e)
	}
	// Model a pre-upgrade/raced running checkpoint with an already disposed action.
	updated.State = "running"
	updated.LeaseToken = domain.ID()
	raw, _ := json.Marshal(updated)
	if _, e = s.Pool.Exec(ctx, `UPDATE council_reports SET document=$3,lease_token=$4,lease_until=now()+interval '120 seconds' WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, r.ID, raw, updated.LeaseToken); e != nil {
		t.Fatal(e)
	}
	updated.State = "succeeded"
	updated.Actions = []CouncilAction{{ID: domain.ID(), Title: "模型重写行动", Status: "proposed", Revision: 1}}
	if e = s.SaveCouncilReport(ctx, p, updated); errorCode(e) != "conflict" {
		t.Fatal("model overwrote accepted action", e)
	}
}
