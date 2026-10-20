package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func subjectLifecycleOperation(t *testing.T, kind string, value domain.Row) domain.StoryMethodStructureOperationV1 {
	t.Helper()
	field := "subjectUpdate"
	if kind == "subject-remove" {
		field = "subjectRemove"
	}
	var op domain.StoryMethodStructureOperationV1
	if e := json.Unmarshal(marshal(domain.Row{"kind": kind, field: value}), &op); e != nil {
		t.Fatal("explicit lifecycle operation must decode", e)
	}
	return op
}
func subjectLifecycleOriginalEntity(t *testing.T, f *promptFixture, id string) string {
	t.Helper()
	var raw string
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT to_jsonb(e)::text FROM creative_entities e WHERE id=$1`, id).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	return raw
}
func TestStoryMethodSubjectLifecyclePGStableReferenceUpdateRemoveAndOriginalGET(t *testing.T) {
	f, in, first := storySubjectsStructureFixture(t)
	ctx := context.Background()
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	b := v.Source.Document.Blocks[1]
	second, proposal := domain.ID(), domain.ID()
	for _, op := range []domain.StoryMethodStructureOperationV1{
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: second, Text: "另一个原镜", BlockID: b.ID, Start: 0, End: len([]rune(b.Text)), Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: second, Title: "第二镜", Description: b.Text, DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
		{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Create: &domain.StoryMethodSubjectCreateV1{Title: "茶壶", Description: "原字节 English <>&😀", Protection: "不能添加文字"}, RequirementIDs: []string{first}}},
	} {
		plan, err := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op))
		if err != nil {
			t.Fatal(err)
		}
		if receipt, err := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); err != nil || receipt.State != "applied" {
			t.Fatal(receipt, err)
		}
	}
	v, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	ref := v.Source.Document.SubjectReferences[0]
	entity := subjectLifecycleOriginalEntity(t, f, ref.EntityID)
	beforeSource := marshal(v.Source)
	value := domain.Row{"referenceId": ref.ID, "entity": domain.Row{"entityId": ref.EntityID, "revision": 1}, "scriptRevision": v.Source.Source.ScriptRevision, "requirementIds": []string{first, second}, "reason": "原主体也出现在第二镜，明确补齐关联"}
	request := storyStepRequest(t, f, in.InvocationID, subjectLifecycleOperation(t, "subject-update", value))
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	repeat, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil || !reflect.DeepEqual(plan, repeat) {
		t.Fatal("preview drift", e)
	}
	prior, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(beforeSource, marshal(prior.Source)) {
		t.Fatal("preview wrote source", e)
	}
	forged := plan.Command
	forged.CommandID = domain.ID()
	if _, e = f.s.Execute(ctx, f.p, forged); e == nil {
		t.Fatal("ordinary script command accepted lifecycle extension")
	}
	var wg sync.WaitGroup
	receipts := make([]domain.StoryMethodStepReceiptV1, 2)
	errs := make([]error, 2)
	for i := range receipts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			receipts[i], errs[i] = f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || receipts[0].State != "applied" || !reflect.DeepEqual(receipts[0], receipts[1]) {
		t.Fatal("concurrent original receipt", errs)
	}
	got, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, receipts[0]) {
		t.Fatal("GET differs", e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	expected := ref
	expected.RequirementIDs = []string{first, second}
	if len(after.Source.Document.SubjectReferences) != 1 || !reflect.DeepEqual(after.Source.Document.SubjectReferences[0], expected) || subjectLifecycleOriginalEntity(t, f, ref.EntityID) != entity {
		t.Fatal("stable reference or original entity changed")
	}
	// A second create/link still cannot implicitly overwrite the original association.
	duplicate := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Existing: &domain.FilmEntityRefV1{EntityID: ref.EntityID, Revision: 1}, RequirementIDs: []string{second}}}
	if _, e = f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, duplicate)); e == nil {
		t.Fatal("old existing association silently overwritten")
	}
	removal := domain.Row{"referenceId": ref.ID, "entity": domain.Row{"entityId": ref.EntityID, "revision": 1}, "scriptRevision": after.Source.Source.ScriptRevision, "reason": "明确移除此稿关联，保留原主体与资产"}
	removeRequest := storyStepRequest(t, f, in.InvocationID, subjectLifecycleOperation(t, "subject-remove", removal))
	removePlan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, removeRequest)
	if e != nil {
		t.Fatal(e)
	}
	removed, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: removePlan})
	if e != nil || removed.State != "applied" {
		t.Fatal(removed, e)
	}
	final, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || len(final.Source.Document.SubjectReferences) != 0 || subjectLifecycleOriginalEntity(t, f, ref.EntityID) != entity {
		t.Fatal("removal mutated original entity or failed", e)
	}
	original, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(original, got) {
		t.Fatal("later removal rewrote update history", e)
	}
	var attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); e != nil || attempts != 0 {
		t.Fatal("association edit dispatched provider", e)
	}
}

func storySubjectLifecycleOneFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1, string, domain.ScriptSubjectReferenceV1) {
	t.Helper()
	f, in, requirement := storySubjectsStructureFixture(t)
	ctx := context.Background()
	op := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Create: &domain.StoryMethodSubjectCreateV1{Title: "茶壶", Description: "保留原描述", Protection: "不得添加文字"}, RequirementIDs: []string{requirement}}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op))
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return f, in, requirement, v.Source.Document.SubjectReferences[0]
}
func TestStoryMethodSubjectLifecyclePGRejectStaleForeignAndNoChangeWithoutAllocation(t *testing.T) {
	f, in, requirement, ref := storySubjectLifecycleOneFixture(t)
	ctx := context.Background()
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	state := func() string {
		var s string
		if e := f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_object('invocation',(SELECT to_jsonb(n) FROM story_method_invocations n WHERE invocation_id=$1),'actions',(SELECT count(*) FROM story_method_actions),'allocations',(SELECT count(*) FROM story_method_budget_allocations),'commands',(SELECT count(*) FROM commands))::text`, in.InvocationID).Scan(&s); e != nil {
			t.Fatal(e)
		}
		return s
	}
	before := state()
	for _, name := range []string{"foreign-reference", "foreign-entity", "stale-entity", "stale-script", "foreign-requirement", "same-selection"} {
		t.Run(name, func(t *testing.T) {
			er := domain.Row{"entityId": ref.EntityID, "revision": 1}
			value := domain.Row{"referenceId": ref.ID, "entity": er, "scriptRevision": v.Source.Source.ScriptRevision, "requirementIds": []string{requirement}, "reason": "明确核对修改"}
			switch name {
			case "foreign-reference":
				value["referenceId"] = domain.ID()
			case "foreign-entity":
				er["entityId"] = domain.ID()
			case "stale-entity":
				er["revision"] = 2
			case "stale-script":
				value["scriptRevision"] = v.Source.Source.ScriptRevision + 1
			case "foreign-requirement":
				value["requirementIds"] = []string{domain.ID()}
			}
			op := subjectLifecycleOperation(t, "subject-update", value)
			if _, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op)); e == nil {
				t.Fatal("invalid preview accepted")
			}
			if state() != before {
				t.Fatal("invalid preview allocated or wrote")
			}
		})
	}
	removal := domain.StoryMethodStructureOperationV1{Kind: "subject-remove", SubjectRemove: &domain.StoryMethodSubjectRemoveV1{ReferenceID: ref.ID, Entity: domain.FilmEntityRefV1{EntityID: ref.EntityID, Revision: 1}, ScriptRevision: v.Source.Source.ScriptRevision, Reason: "明确移除关联"}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, removal))
	if e != nil {
		t.Fatal(e)
	}
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{ref.EntityID}}, ExpectedRevisions: map[string]int64{ref.EntityID: 1}, Payload: marshal(domain.Row{"id": ref.EntityID, "content": "方法外显式修改后的新原文"})}
	if _, e = f.s.Execute(ctx, f.p, cmd); e != nil {
		t.Fatal(e)
	}
	changed := state()
	if _, e = f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e == nil {
		t.Fatal("old plan rebased onto changed entity")
	}
	if state() != changed {
		t.Fatal("stale submission allocated or partially wrote")
	}
}
func TestStoryMethodSubjectLifecyclePGAcceptedStructureRequiresExplicitReopen(t *testing.T) {
	f, in, _, ref := storySubjectLifecycleOneFixture(t)
	ctx := context.Background()
	a := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{}).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, a)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: check.Digest, Reason: "明确接收结构"}); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	op := domain.StoryMethodStructureOperationV1{Kind: "subject-remove", SubjectRemove: &domain.StoryMethodSubjectRemoveV1{ReferenceID: ref.ID, Entity: domain.FilmEntityRefV1{EntityID: ref.EntityID, Revision: 1}, ScriptRevision: v.Source.Source.ScriptRevision, Reason: "明确移除该关联"}}
	if _, e = f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op)); e == nil {
		t.Fatal("accepted structure edited without reopen")
	}
	preview, e := f.s.PreviewStoryMethodReopen(ctx, f.p, f.project.ID, storyReopenRequest(t, f, in.InvocationID))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.ExecuteStoryMethodReopen(ctx, f.p, f.project.ID, domain.ExecuteStoryMethodReopenV1{Plan: preview}); e != nil {
		t.Fatal(e)
	}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op))
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
}
