package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func storyMethodAcceptedFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1) {
	t.Helper()
	f, in := storyMethodPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	return f, in
}
func storyStepRequest(t *testing.T, f *promptFixture, id string, op domain.StoryMethodStructureOperationV1) domain.StoryMethodStepRequestV1 {
	t.Helper()
	v, e := f.a.Repo.StoryMethodInvocation(context.Background(), f.scope, id)
	if e != nil {
		t.Fatal(e)
	}
	group := v.Groups[0]
	item := group.Items[0]
	return domain.StoryMethodStepRequestV1{Action: domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.project.BranchID, GroupID: group.ID, ItemID: item.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: group.Revision, ExpectedItemRevision: item.Revision, Generation: item.Generation, SourceDigest: v.SourceDigest}, Operation: op}
}
func TestStoryMethodPGOriginalStructureCommandsAtomicLineageAndGetOnly(t *testing.T) {
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	original, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	block := original.Source.Document.Blocks[1]
	initialCheckAction := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{Kind: "script-save", Save: &domain.StoryMethodScriptSaveV1{}}).Action
	missing, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, initialCheckAction)
	if e != nil || missing.Ready || len(missing.Blockers) == 0 {
		t.Fatal("empty mapping falsely ready", missing, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: initialCheckAction, CheckerDigest: missing.Digest, Reason: "缺镜不能当作通过"}); e == nil {
		t.Fatal("empty structure accepted")
	}
	requirement := domain.ID()
	proposal := domain.ID()
	operations := []domain.StoryMethodStructureOperationV1{
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: requirement, Text: "保留举伞动作", BlockID: block.ID, Start: 0, End: len([]rune(block.Text)), Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: requirement, Title: "举伞", Description: "她在渡口举起伞", DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
	}
	var first domain.StoryMethodStepReceiptV1
	for i, op := range operations {
		request := storyStepRequest(t, f, in.InvocationID, op)
		plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if e != nil {
			t.Fatalf("preview %d: %v", i, e)
		}
		twice, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if e != nil || !reflect.DeepEqual(plan, twice) {
			t.Fatalf("preview identity changed %d: %v", i, e)
		}
		before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		if before.SourceDigest != request.Action.SourceDigest {
			t.Fatal("preview wrote source")
		}
		received, e := f.s.ReserveStoryMethodStep(ctx, f.p, f.project.ID, plan)
		if e != nil || received.State != "received" {
			t.Fatal(received, e)
		}
		// Public original-command endpoint cannot borrow the reserved identity.
		if _, e = f.s.Execute(ctx, f.p, plan.Command); e == nil {
			t.Fatal("public command used reserved method ID")
		}
		read, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, request.Action.MessageID)
		if e != nil || read.State != "received" {
			t.Fatal(read, e)
		}
		var exists bool
		if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil || exists {
			t.Fatal("GET executed command", e)
		}
		applied, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
		if e != nil || applied.State != "applied" {
			t.Fatalf("apply %d: %v state=%s", i, e, applied.State)
		}
		if i == 0 {
			first = applied
		}
		replay, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
		if e != nil || !reflect.DeepEqual(replay, applied) {
			t.Fatal("same action changed receipt", e)
		}
		after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
		if e != nil || after.SourceDigest != plan.AfterSourceDigest || after.Revision != before.Revision+1 {
			t.Fatal(after, e)
		}
		var actualType string
		if e = f.s.Pool.QueryRow(ctx, `SELECT type FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&actualType); e != nil || actualType != plan.Command.Type {
			t.Fatal("lost original command type", e)
		}
	}
	current, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || len(current.Source.OrderedShots) != 1 || current.Source.Source.Kind != "saved-script" || current.Source.Source.OriginOutlineCommandID != "" {
		t.Fatal("manual source fake origin or missing actual shot", current, e)
	}
	old, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, first.MessageID)
	if e != nil || !reflect.DeepEqual(first, old) {
		t.Fatal("historical action changed", e)
	}
	var parents, commands, lineage, budgets int
	e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM commands WHERE correlation_id IN (SELECT message_id::text FROM story_method_actions)),(SELECT count(*) FROM story_method_source_lineage),(SELECT count(*) FROM story_method_budget_allocations WHERE state='consumed')`).Scan(&parents, &commands, &lineage, &budgets)
	if e != nil || parents != 1 || commands != 3 || lineage != 4 || budgets != 3 {
		t.Fatal(parents, commands, lineage, budgets, e)
	}
	checkAction := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{Kind: "script-save", Save: &domain.StoryMethodScriptSaveV1{}}).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, checkAction)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	review := domain.StoryMethodStageReviewV1{Action: checkAction, CheckerDigest: check.Digest, Reason: "原文举伞动作已经明确映射至本镜，媒体还未制作"}
	accepted, e := f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, review)
	if e != nil || accepted.State != "applied" {
		t.Fatal(accepted, e)
	}
	reread, e := f.s.StoryMethodStageReviewReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, checkAction.MessageID)
	if e != nil || !reflect.DeepEqual(accepted, reread) {
		t.Fatal("review lost response recovery changed", e)
	}
	again, e := f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, review)
	if e != nil || !reflect.DeepEqual(accepted, again) {
		t.Fatal("review replay changed", e)
	}
	confirmed, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || confirmed.Groups[0].State != "accepted" || confirmed.Groups[1].State != "waiting_input" || len(confirmed.Groups[3].Items) != 1 || confirmed.Groups[3].Items[0].EntityID == nil || *confirmed.Groups[3].Items[0].EntityID != confirmed.Source.OrderedShots[0].Entity.ID {
		t.Fatal("downstream actual item mapping", confirmed, e)
	}
	afterAccept := storyStepRequest(t, f, in.InvocationID, operations[0])
	if _, e = f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, afterAccept); e == nil {
		t.Fatal("accepted structure changed")
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || tick.Done {
		t.Fatal("structure accepted falsely completed film", tick, e)
	}
}

func TestStoryMethodPGReservedStepExternalEditGetsDurableRejection(t *testing.T) {
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	block := v.Source.Document.Blocks[1]
	op := domain.StoryMethodStructureOperationV1{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: domain.ID(), Text: "举伞", BlockID: block.ID, Start: 0, End: 2, Disposition: "active"}}
	r := storyStepRequest(t, f, in.InvocationID, op)
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.ReserveStoryMethodStep(ctx, f.p, f.project.ID, plan); e != nil {
		t.Fatal(e)
	}
	// A real ordinary edit is allowed, but cannot silently rebase this original action.
	entity := v.Source.ScriptEntity
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.update", Payload: marshal(domain.Row{"id": entity.ID, "title": "方法外改名"}), Scope: domain.Scope{EntityIDs: []string{entity.ID}}, ExpectedRevisions: map[string]int64{entity.ID: entity.Revision}}
	if _, e = f.s.Execute(ctx, f.p, c); e != nil {
		t.Fatal(e)
	}
	rejected, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
	if e != nil || rejected.State != "rejected" || rejected.Result != nil {
		t.Fatal(rejected.State, e)
	}
	read, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, r.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, rejected) {
		t.Fatal("rejected GET mismatch", e)
	}
	retry, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
	if e != nil || !reflect.DeepEqual(retry, rejected) {
		t.Fatal("rejected automatically executed", e)
	}
	var commands, lineage int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands WHERE id=$1),(SELECT count(*) FROM story_method_source_lineage WHERE invocation_id=$2)`, plan.Command.CommandID, in.InvocationID).Scan(&commands, &lineage); e != nil || commands != 0 || lineage != 1 {
		t.Fatal(commands, lineage, e)
	}
}
