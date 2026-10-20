package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func storySubjectsStructureFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1, string) {
	t.Helper()
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	b := v.Source.Document.Blocks[1]
	requirement, proposal := domain.ID(), domain.ID()
	for _, op := range []domain.StoryMethodStructureOperationV1{
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: requirement, Text: "保留原动作", BlockID: b.ID, Start: 0, End: len([]rune(b.Text)), Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: requirement, Title: "原镜", Description: b.Text, DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
	} {
		plan, err := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op))
		if err != nil {
			t.Fatal(err)
		}
		if receipt, err := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); err != nil || receipt.State != "applied" {
			t.Fatal(receipt, err)
		}
	}
	return f, in, requirement
}

func TestStoryMethodSubjectsPGAtomicRealKindsAndOriginalLineage(t *testing.T) {
	f, in, requirement := storySubjectsStructureFixture(t)
	ctx := context.Background()
	original, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"character", "location", "prop"} {
		operation := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: kind, Create: &domain.StoryMethodSubjectCreateV1{Title: kind + " 原主体", Description: "明确外观 <>&😀 UUID 5672f04c-2d73-43c0-bfc4-5f56081cf99c", Protection: "不新增文字 / English quoted words"}, RequirementIDs: []string{requirement}}}
		request := storyStepRequest(t, f, in.InvocationID, operation)
		before := storySubjectEntityCount(t, f)
		plan, err := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if err != nil {
			t.Fatal(kind, err)
		}
		again, err := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if err != nil || !reflect.DeepEqual(plan, again) || storySubjectEntityCount(t, f) != before {
			t.Fatal("preview changed source", err)
		}
		// The ordinary command API cannot bypass the private association bridge.
		forged := plan.Command
		forged.CommandID = domain.ID()
		if _, err = f.s.Execute(ctx, f.p, forged); err == nil || storySubjectEntityCount(t, f) != before {
			t.Fatal("ordinary entry created method subject", err)
		}
		receipt, err := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
		if err != nil || receipt.State != "applied" || storySubjectEntityCount(t, f) != before+1 {
			t.Fatal(kind, receipt, err)
		}
		replay, err := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
		if err != nil || !reflect.DeepEqual(receipt, replay) {
			t.Fatal("original receipt drift", err)
		}
		read, err := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, request.Action.MessageID)
		if err != nil || !reflect.DeepEqual(receipt, read) {
			t.Fatal("GET original changed", err)
		}
		current, err := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
		if err != nil || domain.ScriptText(current.Source.Document) != domain.ScriptText(original.Source.Document) || current.Source.Source.ScriptDocumentID != original.Source.Source.ScriptDocumentID {
			t.Fatal("original text or document changed", err)
		}
		last := current.Source.Document.SubjectReferences[len(current.Source.Document.SubjectReferences)-1]
		if last.Kind != kind || len(last.RequirementIDs) != 1 || last.RequirementIDs[0] != requirement {
			t.Fatal("association fabricated", last)
		}
		found := false
		for _, entity := range current.Source.ReferencedEntities {
			if entity.ID == last.EntityID {
				found = entity.Type == kind && entity.Content == operation.Subject.Create.Description && domain.String(entity.Properties, "notes") == operation.Subject.Create.Protection
			}
		}
		if !found {
			t.Fatal("actual subject bytes/type missing")
		}
	}
	action := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{}).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, action)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: action, CheckerDigest: check.Digest, Reason: "明确保留原稿、原镜与三个不同真实主体"}); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || len(after.Groups[1].Items) != 3 {
		t.Fatal("directions not expanded from actual associations", e)
	}
	var attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); e != nil {
		t.Fatal(e)
	}
	if attempts != 0 {
		t.Fatal("subject registration called provider")
	}
}

func storySubjectEntityCount(t *testing.T, f *promptFixture) int {
	t.Helper()
	var n int
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM creative_entities`).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}

func TestStoryMethodSubjectsPGExistingRevisionAndRequirementsFailClosed(t *testing.T) {
	f, in, requirement := storySubjectsStructureFixture(t)
	ctx := context.Background()
	entity := domain.ID()
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.create", Payload: marshal(domain.Row{"id": entity, "type": "prop", "title": "已有茶壶", "content": "原物件，不是商品"})}
	if _, e := f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal(e)
	}
	op := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Existing: &domain.FilmEntityRefV1{EntityID: entity, Revision: 1}, RequirementIDs: []string{requirement}}}
	before := storySubjectEntityCount(t, f)
	for _, name := range []string{"wrong-revision", "wrong-kind", "foreign-requirement", "duplicate-requirement"} {
		bad := op
		subject := *op.Subject
		existing := *op.Subject.Existing
		subject.Existing = &existing
		bad.Subject = &subject
		switch name {
		case "wrong-revision":
			subject.Existing.Revision = 2
		case "wrong-kind":
			subject.Kind = "character"
		case "foreign-requirement":
			subject.RequirementIDs = []string{domain.ID()}
		case "duplicate-requirement":
			subject.RequirementIDs = []string{requirement, requirement}
		}
		if _, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, bad)); e == nil {
			t.Fatal(name, "accepted")
		}
		if storySubjectEntityCount(t, f) != before {
			t.Fatal("failed preview created entity")
		}
	}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op))
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	if storySubjectEntityCount(t, f) != before {
		t.Fatal("existing association duplicated entity")
	}
	if _, e = f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op)); e == nil {
		t.Fatal("same entity duplicated association")
	}
}
