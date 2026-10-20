package harness

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func narrationHistoryWire(t *testing.T, name string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_NARRATION_HISTORY_WIRE"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestNarrationHistoryPGOriginalIndexIncludesRejectedWithoutRevisionChange(t *testing.T) {
	f, in, v := narrationAdmit(t)
	ctx := context.Background()
	var originalCommands int
	if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&originalCommands); e != nil {
		t.Fatal(e)
	}
	page, e := f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 20)
	if e != nil || len(page.Items) != 1 || !page.Items[0].CanContinue || page.Items[0].SkillRef != in.SkillRef || page.Items[0].Title != in.Input.OutputTitle {
		t.Fatal(page, e)
	}
	before, e := f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID)
	if e != nil || len(before.Records) != 1 || before.Records[0].Kind != "admission" || !before.CanContinue {
		t.Fatal(before, e)
	}
	a := narrationTextAction(v, "source-confirm")
	a.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
	rejected, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, a)
	if e != nil || rejected.State != "rejected" {
		t.Fatal(rejected, e)
	}
	after, e := f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID)
	if e != nil || after.Revision != before.Revision || after.RecordsDigest == before.RecordsDigest || len(after.Records) != 2 {
		t.Fatal(after, e)
	}
	if after.Records[1].Kind != "text" || after.Records[1].RequestHash != rejected.RequestHash {
		t.Fatal("wrong original indexed action")
	}
	again, e := f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(after, again) {
		t.Fatal("GET changes history", e)
	}
	var commands, generations int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM narration_method_generations)`).Scan(&commands, &generations); e != nil {
		t.Fatal(e)
	}
	if commands != originalCommands || generations != 0 || f.calls.Load() != 0 {
		t.Fatal("history dispatched or wrote commands", commands, generations)
	}
	narrationHistoryWire(t, "history-page", page)
	narrationHistoryWire(t, "history-records", after)
	narrationHistoryWire(t, "history-rejected", rejected)
	narrationHistoryWire(t, "history-admission", v.Admission)
	narrationHistoryWire(t, "history-projection", v)
}

func TestNarrationHistoryPGPaginationScopeAndCurrentAuthority(t *testing.T) {
	f, in, _ := narrationAdmit(t)
	ctx := context.Background()
	in.InvocationID = domain.ID()
	p, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{in, p.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	first, e := f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 1)
	if e != nil || len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatal(first, e)
	}
	last, e := f.a.Repo.NarrationMethodHistory(ctx, f.scope, first.NextCursor, 1)
	if e != nil || len(last.Items) != 1 || last.NextCursor != "" || last.Items[0].InvocationID == first.Items[0].InvocationID {
		t.Fatal(last, e)
	}
	wrong := f.scope
	wrong.BranchID = domain.ID()
	if _, e = f.a.Repo.NarrationMethodHistory(ctx, wrong, first.NextCursor, 1); e == nil {
		t.Fatal("cross branch cursor accepted")
	}
	wrong = f.scope
	wrong.ActorID = domain.ID()
	if _, e = f.a.Repo.NarrationMethodHistoryRecords(ctx, wrong, in.InvocationID); e == nil {
		t.Fatal("other actor read original action index")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	view, e := f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 20)
	if e != nil || len(view.Items) != 2 || view.Items[0].CanContinue || view.Items[0].Availability != "read-only" {
		t.Fatal(view, e)
	}
	records, e := f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID)
	if e != nil || records.CanContinue {
		t.Fatal(records, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 20); e == nil {
		t.Fatal("revoked membership read history")
	}
	if _, e = f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("revoked membership read canonical index")
	}
}

func TestNarrationHistoryPGExpiredInstallDisabledAndEndPreserveOriginalBudget(t *testing.T) {
	f, in, v := narrationAdmit(t)
	ctx := context.Background()
	// Time passage is a test fixture only; application history never writes a deadline.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE narration_method_invocations SET created_at=now()-interval '2 hours' WHERE invocation_id=$1`, in.InvocationID); e != nil {
		t.Fatal(e)
	}
	page, e := f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 20)
	if e != nil || page.Items[0].CanContinue || page.Items[0].Availability != "expired" {
		t.Fatal(page, e)
	}
	records, e := f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID)
	if e != nil || records.CanContinue {
		t.Fatal(records, e)
	}
	got, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(got.Plan.Budget, v.Plan.Budget) || got.Revision != v.Revision {
		t.Fatal("read extended plan", e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE narration_method_invocations SET created_at=now() WHERE invocation_id=$1`, in.InvocationID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_installs SET status='disabled' WHERE id=$1`, in.MethodSelection.InstallID); e != nil {
		t.Fatal(e)
	}
	page, e = f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 20)
	if e != nil || page.Items[0].Availability != "install-disabled" || page.Items[0].CanContinue {
		t.Fatal(page, e)
	}
	_, _ = narrationControlApply(t, f, v, "end")
	page, e = f.a.Repo.NarrationMethodHistory(ctx, f.scope, "", 20)
	if e != nil || page.Items[0].Availability != "ended" || page.Items[0].CanContinue {
		t.Fatal(page, e)
	}
	records, e = f.a.Repo.NarrationMethodHistoryRecords(ctx, f.scope, in.InvocationID)
	if e != nil || records.CanContinue || len(records.Records) != 2 || records.Records[1].Kind != "control" {
		t.Fatal(records, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("history caused provider call")
	}
}
