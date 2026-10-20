package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestSeriesSoundReusePGVisualEditKeepsPaidAudioButChangedSentenceDoesNot(t *testing.T) {
	f, v, _, selection := seriesAdoptedSoundFixture(t)
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	original := v.SoundGenerations[0]
	var draft domain.SeriesVariantDraftV1
	if e := json.Unmarshal(marshal(v.Variants[0].Draft), &draft); e != nil {
		t.Fatal(e)
	}
	draft.Visuals[0].Visual.ScaleBP = 9000
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = v.Variants[0].Key
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &draft
	v = seriesApplyTest(t, f, a)
	if v.Variants[0].Check.PlanDigest == original.Preview.Request.ExpectedPlanDigest || v.Variants[0].Revision == original.Preview.Request.ExpectedVariantRevision {
		t.Fatal("fixture did not change visual plan")
	}
	// A real source-only edit preserves the paid speech bytes and can identify
	// the original adopted sentence for ASR. Preview does not send a provider call.
	p, e := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &selection}))
	if e != nil {
		t.Fatal("unrelated visual edit discarded existing paid audio", e)
	}
	seriesSpeechWire(t, "reuse-after-visual-preview", p)
	seriesSpeechWire(t, "reuse-after-visual", v)
	// A local pause is not a new utterance and must not consume speech budget.
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, domain.SeriesSpeechDocumentIDV1(v.InvocationID, v.Variants[0].Key)).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	if e = json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, s := range doc.Segments {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: s.ID, Text: s.Text, VoiceVersionID: s.VoiceVersionID, PauseAfterMS: s.PauseAfterMS})
	}
	parts[0].PauseAfterMS = 500
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: parts})
	if _, e = f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &selection})); e != nil {
		t.Fatal("local pause required another paid sound", e)
	}
	// The current semantic input must still match: change and explicitly confirm
	// the first sentence through the real variant editor, then save its speech.
	draft.TargetText[0].Text += "，作者新改内容"
	draft.TargetText[0].Revision++
	draft.TargetText[0].TextSHA256 = domain.ScriptHash(draft.TargetText[0].Text)
	for i := range draft.Alignment {
		for j, u := range draft.Alignment[i].Target {
			if u.ID == draft.TargetText[0].ID {
				draft.Alignment[i].Target[j] = domain.SeriesUnitRefV1{ID: u.ID, Revision: draft.TargetText[0].Revision, TextSHA256: draft.TargetText[0].TextSHA256}
			}
		}
	}
	a = seriesTestAction(v, "variant-save")
	a.VariantKey = v.Variants[0].Key
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &draft
	v = seriesApplyTest(t, f, a)
	parts[0].Text = draft.TargetText[0].Text
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: parts})
	if _, e = f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &selection})); e == nil {
		t.Fatal("changed utterance reused old audio")
	}
	if !reflect.DeepEqual(original, v.SoundGenerations[0]) || v.Usage.SpeechRequests != 1 || v.Usage.ASRRequests != 0 {
		t.Fatal("reuse rewrote paid result or dispatched another request", v.Usage)
	}
	seriesSpeechWire(t, "reuse-changed-sentence-blocked", v)
}
