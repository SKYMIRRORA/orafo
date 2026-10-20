package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func narrationAdmit(t *testing.T) (*promptFixture, NarrationMethodInvocationRequestV1, NarrationMethodInvocationV1) {
	t.Helper()
	f, in := narrationPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{in, preview.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return f, in, v
}
func narrationTextAction(v NarrationMethodInvocationV1, kind string) NarrationTextActionV1 {
	return NarrationTextActionV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: v.Plan.Source.Scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: kind}
}
func TestNarrationMethodPGActualTextSaveSeparateHumanConfirmationAndOriginalRecovery(t *testing.T) {
	f, in, v := narrationAdmit(t)
	ctx := context.Background()
	if v.ReadOnly || v.Admission == nil || v.Stage != "source" || v.Revision != 1 || v.Workspace.Text == nil || v.Workspace.TextAcceptedDigest != "" {
		t.Fatal("unusable original projection", v)
	}
	var beforeCommands int
	if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&beforeCommands); e != nil {
		t.Fatal(e)
	}
	a := narrationTextAction(v, "source-confirm")
	a.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
	rejected, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, a)
	if e != nil || rejected.State != "rejected" {
		t.Fatal("unchecked source confirmed", rejected, e)
	}
	save := narrationTextAction(v, "source-save")
	draft := *v.Workspace.Text
	draft.Sentences[0].Text = "人改后的原话。"
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
	}
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	save.Draft = &draft
	receipt, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, save)
	if e != nil || receipt.State != "applied" || receipt.Result.Stage != "source" || receipt.Result.Revision != 2 {
		t.Fatal(receipt, e)
	}
	again, e := f.a.Repo.NarrationTextReceipt(ctx, f.scope, in.InvocationID, save.MessageID)
	if e != nil || !reflect.DeepEqual(again, receipt) {
		t.Fatal("GET differs from applied source save", e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	confirm := narrationTextAction(v, "source-confirm")
	confirm.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
	accepted, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, confirm)
	if e != nil || accepted.State != "applied" || accepted.Result.Stage != "reading" {
		t.Fatal(accepted, e)
	}
	if _, e = f.a.Repo.ApplyNarrationText(ctx, f.scope, confirm); e != nil {
		t.Fatal("same original replay failed", e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || v.Plan.Source.Selection.Manuscript.Text != "清晨 <>&\n店门打开。🙂" || v.Revision != 3 {
		t.Fatal("original overwritten", v, e)
	}
	var commands, generations int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&commands); e != nil {
		t.Fatal(e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM narration_method_generations`).Scan(&generations); e != nil {
		t.Fatal(e)
	}
	if commands != beforeCommands || generations != 0 || f.calls.Load() != 0 {
		t.Fatal("text confirmation secretly generated or altered business", commands, generations)
	}
}
func TestNarrationMethodPGSourceConfirmVersusOldTabEditCAS(t *testing.T) {
	f, in, v := narrationAdmit(t)
	ctx := context.Background()
	draft := *v.Workspace.Text
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
	}
	save := narrationTextAction(v, "source-save")
	save.Draft = &draft
	if _, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, save); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	confirm := narrationTextAction(v, "source-confirm")
	confirm.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
	edit := narrationTextAction(v, "source-save")
	b, _ := json.Marshal(v.Workspace.Text)
	var changed domain.NarrationTextDraftV1
	_ = json.Unmarshal(b, &changed)
	changed.Sentences[0].Text = "另一个标签页的改字"
	edit.Draft = &changed
	inputs := []NarrationTextActionV1{confirm, edit}
	out := make([]NarrationTextReceiptV1, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range inputs {
		wg.Add(1)
		go func(i int) { defer wg.Done(); out[i], errs[i] = f.a.Repo.ApplyNarrationText(ctx, f.scope, inputs[i]) }(i)
	}
	wg.Wait()
	applied, rejected := 0, 0
	for i, r := range out {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if r.State == "applied" {
			applied++
		} else if r.State == "rejected" {
			rejected++
		}
		read, e := f.a.Repo.NarrationTextReceipt(ctx, f.scope, in.InvocationID, inputs[i].MessageID)
		if e != nil || !reflect.DeepEqual(read, r) {
			t.Fatal("race receipt lost", e)
		}
	}
	if applied != 1 || rejected != 1 {
		t.Fatal("both old revisions won", out)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || v.Revision != 3 {
		t.Fatal(v, e)
	}
}
func TestNarrationMethodPGCollaboratorProjectionNeverIncludesOriginalActorProof(t *testing.T) {
	f, in, v := narrationAdmit(t)
	ctx := context.Background()
	actor := creativeEditor(t, f)
	scope := f.scope
	scope.ActorID = actor
	other, e := f.a.Repo.NarrationMethodInvocation(ctx, scope, in.InvocationID)
	if e != nil || !other.ReadOnly || other.Admission != nil || other.Workspace.Text == nil {
		t.Fatal("collaborator proof boundary", other, e)
	}
	if _, e = f.a.Repo.NarrationMethodAdmission(ctx, scope, in.InvocationID); e == nil {
		t.Fatal("collaborator read original actor admission")
	}
	a := narrationTextAction(v, "source-save")
	a.Draft = v.Workspace.Text
	if _, e = f.a.Repo.ApplyNarrationText(ctx, scope, a); e == nil {
		t.Fatal("collaborator modified original actor method")
	}
}
