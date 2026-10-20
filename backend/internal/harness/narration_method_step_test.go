package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func narrationReadingFixture(t *testing.T) (*promptFixture, NarrationMethodInvocationV1) {
	t.Helper()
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
	if receipt, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, save); e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	v, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	confirm := narrationTextAction(v, "source-confirm")
	confirm.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
	if receipt, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, confirm); e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return f, v
}
func narrationStepRequest(v NarrationMethodInvocationV1, op domain.NarrationStepOperationV1) domain.NarrationStepRequestV1 {
	return domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: v.Plan.Source.Scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Operation: op}
}
func narrationStepApply(t *testing.T, f *promptFixture, v NarrationMethodInvocationV1, op domain.NarrationStepOperationV1) (NarrationMethodInvocationV1, domain.NarrationStepReceiptV1) {
	t.Helper()
	return narrationStepApplyContext(context.Background(), t, f, v, op)
}
func narrationStepApplyContext(ctx context.Context, t *testing.T, f *promptFixture, v NarrationMethodInvocationV1, op domain.NarrationStepOperationV1) (NarrationMethodInvocationV1, domain.NarrationStepReceiptV1) {
	t.Helper()
	req := narrationStepRequest(v, op)
	plan, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil {
		t.Fatal(op.Kind, "preview", e)
	}
	twice, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil || !reflect.DeepEqual(plan, twice) {
		t.Fatal("unstable actual preview", op.Kind, e)
	}
	r, e := f.s.ExecuteNarrationMethodStep(ctx, f.p, f.project.ID, domain.NarrationExecuteStepV1{Plan: plan, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, plan.RequiredEditLeases)})
	if e != nil || r.State != "applied" {
		t.Fatal(op.Kind, "apply", r.State, e)
	}
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, req.MessageID)
	if e != nil || !reflect.DeepEqual(got, r) {
		t.Fatal("original GET differs", e)
	}
	replay, e := f.s.ExecuteNarrationMethodStep(ctx, f.p, f.project.ID, domain.NarrationExecuteStepV1{Plan: plan})
	if e != nil || !reflect.DeepEqual(replay, r) {
		t.Fatal("same original replay differs", e)
	}
	next, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || next.Revision != v.Revision+1 {
		t.Fatal(next.Revision, e)
	}
	return next, r
}
func TestNarrationMethodPGActualSpeechPrimitivesAndFullCommandGET(t *testing.T) {
	f, v := narrationReadingFixture(t)
	ctx := context.Background()
	before := v.Plan.Source
	var originalRows []byte
	if e := f.s.Pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e WHERE project_id=$1`, f.project.ID).Scan(&originalRows); e != nil {
		t.Fatal(e)
	}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "output-create"})
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-initialize"})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: v.Workspace.Text.Speakers[0].ID, Name: "测试声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "voice-create", Voice: &voice})
	segments := []domain.FilmSpeechSegmentEditV1{}
	for _, sentence := range v.Workspace.Text.Sentences {
		segments = append(segments, domain.FilmSpeechSegmentEditV1{ID: sentence.ID, Text: sentence.Text, VoiceVersionID: voice.ID, PauseAfterMS: sentence.PauseAfterMS})
	}
	v, result := narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-save", Segments: segments})
	if !reflect.DeepEqual(v.Plan.Source, before) || v.Stage != "reading" || f.calls.Load() != 0 {
		t.Fatal("configuration generated or rewrote original")
	}
	var raw []byte
	if e := f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	if e := json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	if len(doc.Voices) != 1 || len(doc.Segments) != len(segments) || doc.Voices[0].Version != 1 {
		t.Fatal("original speech primitive missing", doc)
	}
	for i, s := range doc.Segments {
		if s.ID != segments[i].ID || s.Text != segments[i].Text || s.VoiceVersionID != voice.ID || s.SelectedTakeID != "" {
			t.Fatal("invented or mismatched speech candidate", s)
		}
	}
	if e := f.s.Pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e WHERE project_id=$1 AND id<>$2`, f.project.ID, v.Plan.OutputEntityID).Scan(&raw); e != nil || string(raw) != string(originalRows) {
		t.Fatal("unrelated entities changed", e)
	}
	// The complete command result is retained after any number of read-only GETs.
	for i := 0; i < 4; i++ {
		got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, result.MessageID)
		if e != nil || !reflect.DeepEqual(got, result) {
			t.Fatal(e)
		}
	}
	var count int
	if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, result.Result.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	// A changed sentence is not smuggled through a voice settings save.
	segments[0].Text = "未经原文确认的替换"
	_, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "speech-save", Segments: segments}))
	if e == nil {
		t.Fatal("changed source text bypassed source review")
	}
}
func TestNarrationMethodPGReservedStepGETOnlyAndOrdinaryCommandCannotBypass(t *testing.T) {
	f, v := narrationReadingFixture(t)
	ctx := context.Background()
	req := narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "output-create"})
	plan, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	received, e := f.s.ReserveNarrationMethodStep(ctx, f.p, f.project.ID, plan)
	if e != nil || received.State != "received" {
		t.Fatal(received, e)
	}
	for i := 0; i < 3; i++ {
		got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, req.MessageID)
		if e != nil || !reflect.DeepEqual(received, got) {
			t.Fatal(e)
		}
	}
	var exists bool
	if e := f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, v.Plan.OutputEntityID).Scan(&exists); e != nil || exists {
		t.Fatal("GET performed reserved modification", e)
	}
	if _, e = f.s.Execute(ctx, f.p, plan.Command); e == nil {
		t.Fatal("ordinary command bypassed parent reservation")
	}
	// Not a clock approximation: a new fixed-install revision is an exact conflict.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_installs SET status='disabled' WHERE id=$1`, v.Admission.Request.Request.MethodSelection.InstallID); e != nil {
		t.Fatal(e)
	}
	r, e := f.s.ExecuteNarrationMethodStep(ctx, f.p, f.project.ID, domain.NarrationExecuteStepV1{Plan: plan})
	if e != nil || r.State != "rejected" {
		t.Fatal("known conflict not retained", r, e)
	}
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, req.MessageID)
	if e != nil || !reflect.DeepEqual(got, r) {
		t.Fatal(e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, v.Plan.OutputEntityID).Scan(&exists); e != nil || exists {
		t.Fatal("rejected reservation wrote business", e)
	}
}
func TestNarrationMethodPGConcurrentOriginalStepCommitsOnce(t *testing.T) {
	f, v := narrationReadingFixture(t)
	ctx := context.Background()
	req := narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "output-create"})
	plan, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	values := make([]domain.NarrationStepReceiptV1, 6)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range values {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			values[i], errs[i] = f.s.ExecuteNarrationMethodStep(ctx, f.p, f.project.ID, domain.NarrationExecuteStepV1{Plan: plan})
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || values[i].State != "applied" || !reflect.DeepEqual(values[0], values[i]) {
			t.Fatal(i, values[i].State, e)
		}
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	got, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || got.Revision != v.Revision+1 || f.calls.Load() != 0 {
		t.Fatal(got.Revision, e)
	}
}

func TestNarrationMethodPGRejectedTextIdentityCannotReserveOrCharge(t *testing.T) {
	f, v := narrationReadingFixture(t)
	ctx := context.Background()
	request := narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "output-create"})
	plan, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	entity := f.scope.ObjectIDs[0]
	var content string
	var revision int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT content,revision FROM creative_entities WHERE id=$1`, entity).Scan(&content, &revision); e != nil {
		t.Fatal(e)
	}
	text, e := f.s.PreviewTextRevision(ctx, f.p, f.project.ID, domain.TextRevisionRequestV1{ProposalID: domain.ID(), BranchID: f.scope.BranchID, Changes: []domain.TextRevisionEdit{{Target: domain.TextRevisionTarget{Kind: "entity-content", ResourceID: entity}, ExpectedRevision: revision, BeforeSHA256: domain.ScriptHash(content), After: content + "人工改稿"}}, SpeechMarks: []domain.SpeechRevisionMark{}})
	if e != nil {
		t.Fatal(e)
	}
	wrong := text.ExpectedRevisions
	wrong[entity]++
	command := domain.Command{SchemaVersion: 1, CommandID: plan.Command.CommandID, CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "content.revision.apply", Scope: text.CommandScope, ExpectedRevisions: wrong, Payload: marshal(map[string]any{"plan": text.Plan})}
	if _, e = f.s.Execute(ctx, f.p, command); e == nil {
		t.Fatal("stale text unexpectedly applied")
	}
	var rejects int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, command.CommandID).Scan(&rejects); e != nil || rejects != 1 {
		t.Fatal("fixture did not create actual durable rejection", rejects, e)
	}
	var before, after []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(n) FROM narration_method_invocations n WHERE invocation_id=$1`, v.InvocationID).Scan(&before); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.ReserveNarrationMethodStep(ctx, f.p, f.project.ID, plan); e == nil {
		t.Fatal("occupied durable identity became received")
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(n) FROM narration_method_invocations n WHERE invocation_id=$1`, v.InvocationID).Scan(&after); e != nil || string(before) != string(after) {
		t.Fatal("failed reservation changed budget/revision", e)
	}
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, request.MessageID)
	if e != nil || got.State != "not_found" {
		t.Fatal("occupied identity left unrecoverable pending", got.State, e)
	}
}
