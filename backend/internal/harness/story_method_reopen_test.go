package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func storyReopenFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1, string, domain.StoryMethodStageReviewReceiptV1) {
	t.Helper()
	f, in, requirement := storySubjectsStructureFixture(t)
	ctx := context.Background()
	a := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{}).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, a)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	receipt, e := f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: check.Digest, Reason: "原结构人工确认"})
	if e != nil {
		t.Fatal(e)
	}
	return f, in, requirement, receipt
}
func storyReopenRequest(t *testing.T, f *promptFixture, parent string) domain.StoryMethodReopenRequestV1 {
	t.Helper()
	return domain.StoryMethodReopenRequestV1{Action: storyStepRequest(t, f, parent, domain.StoryMethodStructureOperationV1{}).Action, Reason: "明确返回结构补充原文中的刺猬、茶壶与信箱；不自动生成"}
}
func TestStoryMethodReopenPGOriginalAcceptanceSourceBudgetReplay(t *testing.T) {
	f, in, requirement, old := storyReopenFixture(t)
	ctx := context.Background()
	request := storyReopenRequest(t, f, in.InvocationID)
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := f.s.PreviewStoryMethodReopen(ctx, f.p, f.project.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.s.PreviewStoryMethodReopen(ctx, f.p, f.project.ID, request)
	if e != nil || !reflect.DeepEqual(plan, again) {
		t.Fatal("preview drift", e)
	}
	unchanged, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(before, unchanged) {
		t.Fatal("preview wrote", e)
	}
	var wg sync.WaitGroup
	results := make([]domain.StoryMethodReopenReceiptV1, 2)
	errs := make([]error, 2)
	for n := range results {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			results[n], errs[n] = f.s.ExecuteStoryMethodReopen(ctx, f.p, f.project.ID, domain.ExecuteStoryMethodReopenV1{Plan: plan})
		}(n)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("concurrent original replay", errs)
	}
	receipt := results[0]
	read, e := f.s.StoryMethodReopenReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(receipt, read) {
		t.Fatal("GET mismatch", e)
	}
	bytesA, _ := json.Marshal(receipt)
	bytesB, _ := json.Marshal(read)
	if string(bytesA) != string(bytesB) {
		t.Fatal("wire mismatch")
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before.Source, after.Source) || after.Groups[0].State != "waiting_input" || after.Groups[0].Items[0].Generation != before.Groups[0].Items[0].Generation+1 || after.Groups[1].State != "blocked" {
		t.Fatal("reopen source/state wrong", after.Groups)
	}
	oldRead, e := f.s.StoryMethodStageReviewReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, old.MessageID)
	if e != nil || !reflect.DeepEqual(old, oldRead) {
		t.Fatal("old acceptance altered", e)
	}
	var ops, alloc, attempts int
	e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM story_method_operations WHERE kind='reopen-structure' AND command_id IS NULL AND run_id IS NULL),(SELECT count(*) FROM story_method_budget_allocations WHERE operation_id=$1 AND allocation='{"localOperations":1}'::jsonb AND state='consumed'),(SELECT count(*) FROM runtime_attempts)`, domain.StoryMethodDerivedID(request.Action.MessageID, "operation", "reopen-structure")).Scan(&ops, &alloc, &attempts)
	if e != nil || ops != 1 || alloc != 1 || attempts != 0 {
		t.Fatal(ops, alloc, attempts, e)
	}
	records, e := f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, "", 0, 50)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, v := range records.Records {
		found = found || v.Kind == "reopen" && v.ID == request.Action.MessageID
	}
	if !found {
		t.Fatal("history cannot restore reopen")
	}
	op := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Create: &domain.StoryMethodSubjectCreateV1{Title: "茶壶", Description: "原茶壶", Protection: "不改为人物"}, RequirementIDs: []string{requirement}}}
	subject, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, op))
	if e != nil {
		t.Fatal(e)
	}
	if r, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: subject}); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	a := storyStepRequest(t, f, in.InvocationID, domain.StoryMethodStructureOperationV1{}).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, a)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: check.Digest, Reason: "原稿补充真实道具后再次明确确认"}); e != nil {
		t.Fatal(e)
	}
	final, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || len(final.Groups[1].Items) != 1 {
		t.Fatal("new true subject direction missing", e)
	}
	if read, e = f.s.StoryMethodReopenReceipt(ctx, f.p, f.project.ID, f.project.BranchID, in.InvocationID, request.Action.MessageID); e != nil || !reflect.DeepEqual(receipt, read) {
		t.Fatal("historical receipt changed after new source", e)
	}
	if out := os.Getenv("ORAFO_STORY_SUBJECT_WIRE"); out != "" {
		if e = os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]any{"reopen-preview": plan, "reopen-receipt": receipt, "reopen-get": read, "subject-preview": subject, "source-after": final, "records": records} {
			b, _ := json.MarshalIndent(v, "", "  ")
			if e = os.WriteFile(filepath.Join(out, name+".json"), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestStoryMethodReopenPGRejectsUnsafeTransitions(t *testing.T) {
	for _, name := range []string{"deadline", "budget", "pending", "later-accepted", "external-source", "disabled", "ended"} {
		t.Run(name, func(t *testing.T) {
			f, in, _, _ := storyReopenFixture(t)
			ctx := context.Background()
			r := storyReopenRequest(t, f, in.InvocationID)
			var e error
			switch name {
			case "deadline":
				_, e = f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET created_at=now()-interval '100 days' WHERE invocation_id=$1`, in.InvocationID)
			case "budget":
				_, e = f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET budget=jsonb_set(budget,'{maxLocalOperations}','1') WHERE invocation_id=$1`, in.InvocationID)
			case "pending":
				_, e = f.s.Pool.Exec(ctx, `UPDATE story_method_budget_allocations SET state='unknown' WHERE invocation_id=$1`, in.InvocationID)
			case "later-accepted":
				_, e = f.s.Pool.Exec(ctx, `UPDATE story_method_groups SET state='accepted' WHERE invocation_id=$1 AND stage_key='direction'`, in.InvocationID)
			case "external-source":
				_, e = f.s.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE project_id=$1`, f.project.ID)
			case "disabled":
				_, e = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_installs SET status='disabled' WHERE project_id=$1`, f.project.ID)
			case "ended":
				_, e = f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET lifecycle='ended' WHERE invocation_id=$1`, in.InvocationID)
			}
			if e != nil {
				t.Fatal(e)
			}
			if _, e = f.s.PreviewStoryMethodReopen(ctx, f.p, f.project.ID, r); e == nil {
				t.Fatal("unsafe reopen accepted")
			}
			var n int
			if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM story_method_operations WHERE kind='reopen-structure'`).Scan(&n); e != nil || n != 0 {
				t.Fatal("guard wrote operation", e)
			}
		})
	}
}
