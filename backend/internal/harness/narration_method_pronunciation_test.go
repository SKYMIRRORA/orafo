package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestNarrationPronunciationPGBranchImpactVersionedSaveConfirmAndWithdraw(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	ctx := context.Background()
	// A second actual speech document belongs to this branch, but not this method.
	other := speechFixture{a: f.a, s: f.s, p: f.p, project: f.project, entity: domain.ID(), id: domain.ID()}
	other.command(t, "entity.create", domain.Row{"id": other.entity, "type": "audio", "title": "同分支另一段旁白"}, nil)
	other.command(t, "speech.initialize", domain.Row{"id": other.id, "entityId": other.entity}, map[string]int64{other.entity: 1})
	other.voice = domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "另一声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	other.command(t, "speech.voice.create", domain.Row{"id": other.id, "voice": other.voice}, map[string]int64{other.id: 1})
	other.segments = []domain.SpeechSegment{{ID: domain.ID(), Text: v.Workspace.Text.Sentences[0].Text, VoiceVersionID: other.voice.ID}}
	other.save(t, 2)
	entry := domain.PronunciationEntryVersion{TermID: domain.ID(), Match: string([]rune(v.Workspace.Text.Sentences[0].Text)[:2]), Replacement: "明确送读", Language: "Chinese", Adapter: domain.PronunciationPlainText}
	op := domain.NarrationStepOperationV1{Kind: "pronunciation-save", Pronunciation: &domain.NarrationPronunciationEditV1{DictionaryRevision: 0, Entry: &entry, Confirmed: true}}
	req := narrationStepRequest(v, op)
	plan, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	if plan.PronunciationImpact == nil || len(plan.PronunciationImpact.Documents) != 2 || len(plan.Command.Scope.EntityIDs) != 2 {
		t.Fatalf("branch-wide scope omitted: %+v", plan.PronunciationImpact)
	}
	for _, d := range plan.PronunciationImpact.Documents {
		if len(d.ReviewSegmentIDs) == 0 {
			t.Fatal("missing matching sentences", d)
		}
	}
	dict, _, e := data.PronunciationRules(ctx, f.s.Pool, f.p.WorkspaceID, f.project.ID, f.scope.BranchID)
	if e != nil || dict != nil {
		t.Fatal("preview wrote dictionary", e)
	}
	v, receipt := narrationStepApply(t, f, v, op)
	if len(receipt.Result.Changes) != 3 || f.calls.Load() != 0 {
		t.Fatal("wrong change group or provider call", receipt.Result)
	}
	dict, rules, e := data.PronunciationRules(ctx, f.s.Pool, f.p.WorkspaceID, f.project.ID, f.scope.BranchID)
	if e != nil || len(rules) != 1 || rules[0].Version != 1 {
		t.Fatal(e, rules)
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	if e = json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	line := doc.Segments[0]
	voice, _ := domain.SpeechVoice(doc, line.VoiceVersionID)
	reading, e := domain.PreviewSpeechReading(line, voice, rules, 600)
	if e != nil || !reading.Ready {
		t.Fatal(e, reading)
	}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "reading-confirm", Reading: &domain.NarrationReadingConfirmationV1{DictionaryID: domain.String(dict, "id"), SegmentID: line.ID, PreviewDigest: reading.PreviewDigest}})
	// The original receipt remains exact, while an explicit dictionary withdrawal
	// requires rechecking the confirmed sentence and never creates another sound.
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "pronunciation-withdraw", Pronunciation: &domain.NarrationPronunciationEditV1{DictionaryRevision: 1, TermID: entry.TermID, Confirmed: true}})
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.MessageID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("old fact changed", e)
	}
	dict, rules, e = data.PronunciationRules(ctx, f.s.Pool, f.p.WorkspaceID, f.project.ID, f.scope.BranchID)
	if e != nil || len(rules) != 0 || int64(domain.Number(dict, "revision")) != 2 {
		t.Fatal("withdrawal failed", e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(raw, &doc) != nil || !doc.Segments[0].ReadingNeedsConfirmation || doc.Segments[0].Reading == nil {
		t.Fatal("withdrawal erased original proof instead of marking review")
	}
	op.Pronunciation.DictionaryRevision = 1
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, op)); e == nil {
		t.Fatal("stale dictionary revision allowed")
	}
}
