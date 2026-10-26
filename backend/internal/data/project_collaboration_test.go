package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func teamApply(t *testing.T, s *Store, p Principal, pr domain.Project, c domain.TeamCommand) domain.TeamReceipt {
	t.Helper()
	r, e := s.ExecuteTeamCommand(context.Background(), p, pr.ID, c)
	if e != nil {
		t.Fatalf("team %s: %v", c.Action, e)
	}
	return r
}
func teamNext(pr domain.Project, item domain.TeamItem, action string) domain.TeamCommand {
	return domain.TeamCommand{CommandID: domain.ID(), BranchID: pr.BranchID, ItemID: item.ID, ExpectedRevision: item.Revision, Action: action}
}
func teamCreate(pr domain.Project, assignee, reviewer, entity string) domain.TeamCommand {
	return domain.TeamCommand{CommandID: domain.ID(), BranchID: pr.BranchID, Action: "create", Title: "修订这一段", Goal: "提交这段的固定正式稿，由指定成员审阅", AssigneeID: assignee, ReviewerIDs: []string{reviewer}, Targets: []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 1}}, Completion: "reviewed"}
}

func TestProjectTeamLocalReviewDoesNotReplaceProjectReviewAndReceipts(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	editor := collabMember(t, s, p, "editor")
	reviewer := collabMember(t, s, p, "reviewer")
	viewer := collabMember(t, s, p, "viewer")
	entity := createEntity(t, s, p, pr)
	protect := createEntity(t, s, p, pr)
	formal, e := s.Execute(ctx, p, envelope(p, pr, "review.openRound", domain.Row{"title": "原整项目审核"}, nil, nil))
	if e != nil {
		t.Fatal(e)
	}
	formalRound := ""
	for _, change := range formal.Changes {
		if change.ResourceType == "review" {
			formalRound = change.ResourceID
		}
	}
	create := teamCreate(pr, editor.UserID, reviewer.UserID, entity)
	create.Protected = []domain.TeamRef{{Kind: "entity", ID: protect, Revision: 1}}
	a := teamApply(t, s, p, pr, create)
	if a.Item.State != "pending" || a.Item.Revision != 1 || a.RequestHash != Hash(string(teamJSON(create))) {
		t.Fatal(a)
	}
	accept := teamNext(pr, a.Item, "accept")
	b := teamApply(t, s, editor, pr, accept)
	submit := teamNext(pr, b.Item, "submit")
	submit.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 1}}, Note: "固定正式稿，事后审核"}
	c := teamApply(t, s, editor, pr, submit)
	if c.Item.State != "review" || c.Item.Submission == nil {
		t.Fatal(c)
	}
	round := c.Item.Submission.RoundID
	if _, e = s.Execute(ctx, reviewer, envelope(reviewer, pr, "review.decide", domain.Row{"roundId": round, "decision": "approved"}, nil, map[string]int64{round: 1})); errorCode(e) != "team_review_required" {
		t.Fatalf("ordinary review bypass: %v", e)
	}
	decide := teamNext(pr, c.Item, "decide")
	decide.Decision = "approved"
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, decide); errorCode(e) != "forbidden" {
		t.Fatalf("unassigned owner review: %v", e)
	}
	d := teamApply(t, s, reviewer, pr, decide)
	if d.Item.State != "completed" || d.Item.Submission.ReviewStatus != "approved" {
		t.Fatal(d)
	}
	overview := lifecycleView(t, s, p, pr)
	if domain.String(overview["currentReview"].(domain.Row), "id") != formalRound || overview["phase"].(domain.ProjectPhase).Stage != "review" {
		t.Fatalf("local review replaced whole project: %+v", overview)
	}
	for _, actor := range []Principal{p, editor, reviewer, viewer} {
		v, e := s.ProjectTeam(ctx, actor, pr.ID, pr.BranchID)
		if e != nil || len(v.Items) != 1 || v.Items[0].State != "completed" || len(v.Members) != 4 {
			t.Fatal(v, e)
		}
	}
	receipt, e := s.TeamCommandReceipt(ctx, editor, pr.ID, pr.BranchID, accept.CommandID)
	if e != nil || receipt.ActorID != editor.UserID || !receipt.Replayed || receipt.RequestHash != b.RequestHash {
		t.Fatal(receipt, e)
	}
	if _, e = s.TeamCommandReceipt(ctx, p, pr.ID, pr.BranchID, accept.CommandID); errorCode(e) != "not_found" {
		t.Fatal("cross author receipt", e)
	}
	replay, e := s.ExecuteTeamCommand(ctx, p, pr.ID, create)
	if e != nil || !replay.Replayed || replay.EventID != a.EventID {
		t.Fatal(replay, e)
	}
	create.Goal = "换了意图"
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, create); errorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": a.CommandID}, nil, nil)); errorCode(e) != "not_undoable" {
		t.Fatal("team undo", e)
	}
	var runs, plans int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM production_plans)`).Scan(&runs, &plans); e != nil || runs != 0 || plans != 0 {
		t.Fatalf("organization launched production %d %d %v", runs, plans, e)
	}
}

func TestProjectTeamConcurrentCASFreshInputsAndReassignment(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	other := collabMember(t, s, p, "editor")
	entity := createEntity(t, s, p, pr)
	protect := createEntity(t, s, p, pr)
	c := teamCreate(pr, p.UserID, p.UserID, entity)
	c.Protected = []domain.TeamRef{{Kind: "entity", ID: protect, Revision: 1}}
	created := teamApply(t, s, p, pr, c)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := s.ExecuteTeamCommand(ctx, p, pr.ID, teamNext(pr, created.Item, "accept"))
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	passed, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			passed++
		} else if errorCode(e) == "revision_conflict" {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if passed != 1 || conflicts != 1 {
		t.Fatal(passed, conflicts)
	}
	view, e := s.ProjectTeam(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	accepted := view.Items[0]
	if _, e = s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": protect, "content": "新的保护稿"}, []string{protect}, map[string]int64{protect: 1})); e != nil {
		t.Fatal(e)
	}
	submit := teamNext(pr, accepted, "submit")
	submit.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 1}}}
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, submit); errorCode(e) != "revision_conflict" {
		t.Fatal("stale protected input", e)
	}
	reassign := teamNext(pr, accepted, "reassign")
	reassign.AssigneeID = other.UserID
	reassign.ReviewerIDs = []string{p.UserID}
	reassign.Targets = c.Targets
	reassign.Protected = []domain.TeamRef{{Kind: "entity", ID: protect, Revision: 2}}
	reassign.Note = "明确核对保护稿后改派"
	changed := teamApply(t, s, p, pr, reassign)
	if changed.Item.State != "pending" || changed.Item.AssigneeID != other.UserID {
		t.Fatal(changed)
	}
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, teamNext(pr, changed.Item, "accept")); errorCode(e) != "forbidden" {
		t.Fatal("former assignee", e)
	}
	next := teamApply(t, s, other, pr, teamNext(pr, changed.Item, "accept"))
	decline := teamNext(pr, next.Item, "decline")
	decline.Note = "材料仍不足"
	back := teamApply(t, s, other, pr, decline)
	if back.Item.State != "declined" {
		t.Fatal(back)
	}
	cancel := teamNext(pr, back.Item, "cancel")
	cancel.Note = "改为另一安排，原执行不取消"
	last := teamApply(t, s, p, pr, cancel)
	if last.Item.State != "cancelled" {
		t.Fatal(last)
	}
	if _, e = s.ExecuteTeamCommand(ctx, other, pr.ID, teamNext(pr, last.Item, "accept")); errorCode(e) != "team_item_cancelled" {
		t.Fatal(e)
	}
}

func TestProjectTeamVersionScopeMemberAndCycleFences(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	editor := collabMember(t, s, p, "editor")
	reviewer := collabMember(t, s, p, "reviewer")
	entity := createEntity(t, s, p, pr)
	unrelated := createEntity(t, s, p, pr)
	c := teamCreate(pr, editor.UserID, reviewer.UserID, entity)
	a := teamApply(t, s, p, pr, c)
	b := teamApply(t, s, editor, pr, teamNext(pr, a.Item, "accept"))
	wrong := teamNext(pr, b.Item, "submit")
	wrong.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "entity", ID: unrelated, Revision: 1}}}
	if _, e := s.ExecuteTeamCommand(ctx, editor, pr.ID, wrong); errorCode(e) != "scope_mismatch" {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, editor, envelope(editor, pr, "entity.update", domain.Row{"id": entity, "content": "明确保存的新正式稿"}, []string{entity}, map[string]int64{entity: 1})); e != nil {
		t.Fatal(e)
	}
	submit := teamNext(pr, b.Item, "submit")
	submit.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 2}}}
	fixed := teamApply(t, s, editor, pr, submit)
	if _, e := s.Execute(ctx, editor, envelope(editor, pr, "entity.update", domain.Row{"id": entity, "content": "审核前又变更"}, []string{entity}, map[string]int64{entity: 2})); e != nil {
		t.Fatal(e)
	}
	d := teamNext(pr, fixed.Item, "decide")
	d.Decision = "approved"
	if _, e := s.ExecuteTeamCommand(ctx, reviewer, pr.ID, d); errorCode(e) != "revision_conflict" {
		t.Fatal("changed submission approved", e)
	}
	v, e := s.ProjectTeam(ctx, p, pr.ID, pr.BranchID)
	if e != nil || v.Items[0].State != "blocked" || v.Items[0].Submission.Current {
		t.Fatal(v, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now(),revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, editor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProjectTeam(ctx, editor, pr.ID, pr.BranchID); errorCode(e) != "forbidden" {
		t.Fatal("revoked member", e)
	}
	if _, e = s.TeamCommandReceipt(ctx, editor, pr.ID, pr.BranchID, submit.CommandID); errorCode(e) != "forbidden" {
		t.Fatal("revoked receipt", e)
	}
	readOnly := p
	readOnly.TokenScope = "read"
	if _, e = s.ExecuteTeamCommand(ctx, readOnly, pr.ID, teamNext(pr, fixed.Item, "cancel")); errorCode(e) != "forbidden" {
		t.Fatal("read token", e)
	}
	other, e := s.CreateProject(ctx, p, "另一个工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	foreign := teamCreate(other, p.UserID, p.UserID, entity)
	if _, e = s.ExecuteTeamCommand(ctx, p, other.ID, foreign); errorCode(e) != "not_found" && errorCode(e) != "scope_mismatch" {
		t.Fatal("foreign source", e)
	}
	multi := teamCreate(pr, p.UserID, p.UserID, entity)
	multi.Targets = []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 3}, {Kind: "entity", ID: unrelated, Revision: 1}}
	m := teamApply(t, s, p, pr, multi)
	m = teamApply(t, s, p, pr, teamNext(pr, m.Item, "accept"))
	partial := teamNext(pr, m.Item, "submit")
	partial.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 3}}}
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, partial); errorCode(e) != "scope_mismatch" {
		t.Fatal("omitted target completed", e)
	}
	partial.CommandID = domain.ID()
	partial.Submission.Refs = append(partial.Submission.Refs, domain.TeamRef{Kind: "entity", ID: unrelated, Revision: 1})
	teamApply(t, s, p, pr, partial)
	lifecycleExec(t, s, p, pr, "reopen", domain.Row{"reason": "明确新一轮修改"})
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, teamNext(pr, fixed.Item, "cancel")); errorCode(e) != "scope_mismatch" {
		t.Fatal("old cycle", e)
	}
}

func TestProjectTeamUsedCompletionTracksActualClipAndReviewInvalidation(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	c := teamCreate(pr, p.UserID, p.UserID, f.entity)
	c.Completion = "used"
	a := teamApply(t, s, p, pr, c)
	b := teamApply(t, s, p, pr, teamNext(pr, a.Item, "accept"))
	sub := teamNext(pr, b.Item, "submit")
	sub.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "take", ID: f.take, Revision: 1}}}
	fixed := teamApply(t, s, p, pr, sub)
	d := teamNext(pr, fixed.Item, "decide")
	d.Decision = "approved"
	done := teamApply(t, s, p, pr, d)
	if done.Item.State != "completed" || !done.Item.Submission.Used || len(done.Item.Submission.UsageIDs) != 2 {
		t.Fatal(done)
	}
	// Removing actual usages cannot leave a manually ticked completion behind.
	for _, id := range []string{f.a, f.b} {
		var rev int64
		if e := s.Pool.QueryRow(ctx, `SELECT revision FROM clips WHERE id=$1`, id).Scan(&rev); e != nil {
			t.Fatal(e)
		}
		if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, pr, "clip.delete", domain.Row{"id": id}, []string{f.entity}, map[string]int64{id: rev})); e != nil {
			t.Fatal(e)
		}
	}
	v, e := s.ProjectTeam(ctx, p, pr.ID, pr.BranchID)
	if e != nil || v.Items[0].State != "awaiting_use" || v.Items[0].Submission.Used {
		t.Fatal(v, e)
	}
	// GET and receipt reads never mutate the accepted revision or start a Run.
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1`, d.CommandID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var original domain.TeamReceipt
	if json.Unmarshal(raw, &original) != nil || original.Item.State != "completed" {
		t.Fatal(string(raw))
	}
}

func TestProjectTeamSourceChangesDependenciesAndAtomicRollback(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	a := teamApply(t, s, p, pr, teamCreate(pr, p.UserID, p.UserID, f.entity))
	accepted := teamApply(t, s, p, pr, teamNext(pr, a.Item, "accept"))
	dependent := teamCreate(pr, p.UserID, p.UserID, f.entity)
	dependent.Title = "需等前一项"
	dependent.DependsOn = []string{a.Item.ID}
	b := teamApply(t, s, p, pr, dependent)
	b = teamApply(t, s, p, pr, teamNext(pr, b.Item, "accept"))
	blocked := teamNext(pr, b.Item, "submit")
	blocked.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "take", ID: f.take, Revision: 1}}}
	if _, e := s.ExecuteTeamCommand(ctx, p, pr.ID, blocked); errorCode(e) != "team_dependency_blocked" {
		t.Fatal(e)
	}
	// A command insert failure occurs after review, submission and item writes.
	// Every row, revision and outbox event must roll back as one transaction.
	if _, e := s.Pool.Exec(ctx, `CREATE FUNCTION reject_team_submit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.type='project.team.submit' THEN RAISE EXCEPTION 'isolated team transaction fault'; END IF; RETURN NEW; END; $$; CREATE TRIGGER reject_team_submit BEFORE INSERT ON commands FOR EACH ROW EXECUTE FUNCTION reject_team_submit()`); e != nil {
		t.Fatal(e)
	}
	bad := teamNext(pr, accepted.Item, "submit")
	bad.Submission = &domain.TeamSubmissionInput{Refs: []domain.TeamRef{{Kind: "take", ID: f.take, Revision: 1}}}
	if _, e := s.ExecuteTeamCommand(ctx, p, pr.ID, bad); e == nil {
		t.Fatal("fault did not execute")
	}
	var submissions, rounds, commands int
	var revision int64
	if e := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM project_team_submissions),(SELECT count(*) FROM review_rounds WHERE purpose='assignment'),(SELECT count(*) FROM commands WHERE id=$1),(SELECT revision FROM project_team_items WHERE id=$2)`, bad.CommandID, a.Item.ID).Scan(&submissions, &rounds, &commands, &revision); e != nil || submissions != 0 || rounds != 0 || commands != 0 || revision != accepted.Item.Revision {
		t.Fatal(submissions, rounds, commands, revision, e)
	}
	if _, e := s.Pool.Exec(ctx, `DROP TRIGGER reject_team_submit ON commands; DROP FUNCTION reject_team_submit()`); e != nil {
		t.Fatal(e)
	}
	fixed := teamApply(t, s, p, pr, bad)
	decision := teamNext(pr, fixed.Item, "decide")
	decision.Decision = "approved"
	done := teamApply(t, s, p, pr, decision)
	if done.Item.State != "completed" {
		t.Fatal(done)
	}
	if _, e := s.ExecuteTeamCommand(ctx, p, pr.ID, blocked); e != nil {
		t.Fatal("completed dependency did not release submission", e)
	}
	var asset string
	if e := s.Pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id=$1`, f.take).Scan(&asset); e != nil {
		t.Fatal(e)
	}
	use := useRead(t, s, p, pr, asset)
	values := use.Values
	values.SourceName = "新的来源声明，需要重新审核"
	useSave(t, s, p, pr, use, values)
	view, e := s.ProjectTeam(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, item := range view.Items {
		if item.State != "blocked" || item.Submission.Current {
			t.Fatal("source change reused old approval", item)
		}
	}
	stale := teamNext(pr, done.Item, "decide")
	stale.Decision = "approved"
	if _, e = s.ExecuteTeamCommand(ctx, p, pr.ID, stale); errorCode(e) != "revision_conflict" {
		t.Fatal(e)
	}
}

func TestProjectTeamBindingTrustBoundaryTargetsAndReassignment(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, pr)
	other := createEntity(t, s, p, pr)
	a := teamApply(t, s, p, pr, teamCreate(pr, p.UserID, p.UserID, entity))
	accepted := teamApply(t, s, p, pr, teamNext(pr, a.Item, "accept"))
	bind := teamNext(pr, accepted.Item, "bindExecution")
	bind.Execution = &domain.TeamExecutionRef{PlanID: "original-plan", TaskID: "original-task", Generation: 1}
	wrong := func(_ context.Context, _ pgx.Tx, _ Principal, _, _ string, ref domain.TeamExecutionRef, actor string) (domain.TeamExecutionSummary, error) {
		return domain.TeamExecutionSummary{TeamExecutionRef: ref, ActorID: p.UserID, TargetObjectID: other, Role: "writer", Available: true}, nil
	}
	if _, e := s.ExecuteTeamCommand(ctx, p, pr.ID, bind, wrong); errorCode(e) != "scope_mismatch" {
		t.Fatal("unrelated task bound", e)
	}
	valid := func(_ context.Context, _ pgx.Tx, _ Principal, _, _ string, ref domain.TeamExecutionRef, actor string) (domain.TeamExecutionSummary, error) {
		return domain.TeamExecutionSummary{TeamExecutionRef: ref, ActorID: p.UserID, TargetObjectID: entity, Role: "writer", State: "running", RunID: "original-run", Available: true}, nil
	}
	r, e := s.ExecuteTeamCommand(ctx, p, pr.ID, bind, valid)
	if e != nil || len(r.Item.Executions) != 1 || !r.Item.Executions[0].Available {
		t.Fatal(r, e)
	}
	public, _ := json.Marshal(r)
	if string(public) == "" || containsTeamText(public, "targetObjectId") {
		t.Fatal("internal execution target leaked")
	}
	fresh, e := s.ProjectTeam(ctx, p, pr.ID, pr.BranchID, wrong)
	if e != nil || fresh.Items[0].Executions[0].Available || fresh.Items[0].Executions[0].State != "" {
		t.Fatal("fresh target mismatch not withheld", fresh, e)
	}
	reassign := teamNext(pr, r.Item, "reassign")
	reassign.AssigneeID = p.UserID
	reassign.ReviewerIDs = []string{p.UserID}
	reassign.Targets = []domain.TeamRef{{Kind: "entity", ID: entity, Revision: 1}}
	reassign.Note = "新分配修订不继承旧执行归因"
	changed := teamApply(t, s, p, pr, reassign)
	if len(changed.Item.Executions) != 0 {
		t.Fatal("old allocation binding appeared current", changed)
	}
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM project_team_execution_bindings WHERE item_id=$1`, r.Item.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal("binding history was lost", n, e)
	}
}

func containsTeamText(raw []byte, value string) bool {
	var v any
	_ = json.Unmarshal(raw, &v)
	body, _ := json.Marshal(v)
	return strings.Contains(string(body), value)
}

type teamCountingTx struct {
	pgx.Tx
	queries int
}

func (q *teamCountingTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	q.queries++
	return q.Tx.QueryRow(ctx, sql, args...)
}
func (q *teamCountingTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	q.queries++
	return q.Tx.Query(ctx, sql, args...)
}

func TestProjectTeamSharedDependenciesHaveLinearQueryBudget(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, pr)
	ids := []string{}
	for i := 0; i < 12; i++ {
		c := teamCreate(pr, p.UserID, p.UserID, entity)
		if i > 0 {
			c.DependsOn = append(c.DependsOn, ids[i-1])
		}
		if i > 1 {
			c.DependsOn = append(c.DependsOn, ids[i-2])
		}
		r := teamApply(t, s, p, pr, c)
		ids = append(ids, r.Item.ID)
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	project, p, e := teamAccess(ctx, tx, p, pr.ID, pr.BranchID, false)
	if e != nil {
		t.Fatal(e)
	}
	last, e := teamItemRow(ctx, tx, pr.ID, pr.BranchID, ids[len(ids)-1])
	if e != nil {
		t.Fatal(e)
	}
	count := &teamCountingTx{Tx: tx}
	view, e := teamItemView(ctx, count, p, project, last, nil, map[string]bool{})
	if e != nil || view.State != "blocked" {
		t.Fatal(view, e)
	}
	if count.queries > 80 {
		t.Fatalf("12 shared dependency nodes caused %d queries, expected linear bounded work", count.queries)
	}
}
