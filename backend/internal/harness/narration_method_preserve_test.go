package harness

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/transcription"
	"runtime"
	"strings"
	"testing"
)

func TestNarrationPreservePGActualFixedRangeASRHumanTimingMixAndPackage(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("actual audio-delivery renderer is validated in private Linux")
	}
	f, v, files, receipt, ctx := narrationMediaASRFixture(t)
	provider := &narrationASRProvider{t: t}
	asr := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := asr.Execute(ctx, receipt.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	var e error
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	draft := *v.Workspace.Text
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
		draft.Sentences[i].BoundaryNeedsReview = false
	}
	for _, kind := range []string{"source-save", "source-confirm"} {
		a := narrationTextAction(v, kind)
		if kind == "source-save" {
			a.Draft = &draft
		} else {
			a.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
		}
		r, e := f.a.Repo.ApplyNarrationText(ctx, f.scope, a)
		if e != nil || r.State != "applied" {
			t.Fatal(r, e)
		}
		v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
	}
	v, _ = narrationStepApplyContext(ctx, t, f, v, domain.NarrationStepOperationV1{Kind: "output-create"})
	tr := v.Workspace.OriginalTranscript
	patches := []domain.TranscriptSegmentPatch{}
	for _, p := range tr.Document.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: p.ID, ConfirmTiming: true})
	}
	v, _ = narrationStepApplyContext(ctx, t, f, v, domain.NarrationStepOperationV1{Kind: "alignment-correct", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision}, Patches: patches}})
	speakers := append([]domain.TranscriptSpeaker{}, tr.Document.Speakers...)
	for i := range speakers {
		speakers[i].Confirmed = true
	}
	v, _ = narrationStepApplyContext(ctx, t, f, v, domain.NarrationStepOperationV1{Kind: "alignment-speakers", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 1}, Speakers: speakers}})
	picks := domain.NarrationSubtitleSelectionV1{Style: domain.DefaultCaptionStyle(), Tracks: []domain.NarrationSubtitleTrackSelectionV1{{SentenceID: "", Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 2}}}}
	subtitle, e := f.s.PreviewNarrationSubtitles(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, v.Revision, v.Plan.SourceDigest, picks)
	if e != nil || subtitle.OutputDurationMS != 4000 || len(subtitle.Cues) != 2 || subtitle.Cues[0].StartTick != 100 {
		t.Fatal("fixed range caption mapping", subtitle, e)
	}
	f.a.Repo.NarrationAssets = files
	f.svc.Repo = f.a.Repo
	req := NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "mix", Generation: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 90}, Mix: &NarrationMixInputV1{Subtitles: picks, Choices: domain.NarrationMixChoicesV1{Mode: "preserve-audio", OriginalSound: "primary", Layers: []domain.NarrationMixLayerV1{{Role: "primary", Source: *v.Plan.Source.Media, GainLinear: 1}}}}}
	v, mixed, proof := narrationRunSound(t, f, v, req)
	if proof.Mix == nil || proof.Candidate != nil {
		t.Fatal("actual original mix absent")
	}
	ctx = data.WithNarrationMixFileVerifier(ctx, files.VerifyNarrationMixFile)
	v, _ = narrationStepApplyContext(ctx, t, f, v, domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: &domain.NarrationMixAcceptanceV1{OperationID: mixed.OperationID, TakeID: proof.Mix.TakeID, PlanDigest: mixed.Selection.Source.Mix.Digest, Listened: true, SubtitlesChecked: true}})
	plan, e := f.s.PreviewNarrationPackage(ctx, f.p, f.project.ID, domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest})
	if e != nil {
		t.Fatal(e)
	}
	prepared, e := files.PrepareNarrationPackage(ctx, f.p, plan)
	if e != nil {
		t.Fatal(e)
	}
	v, _ = narrationStepApplyContext(data.WithNarrationPreparedPackage(ctx, prepared, files.VerifyNarrationPackageArchive), t, f, v, domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: plan.Digest, ArchiveSHA256: domain.String(prepared.Asset, "sha256"), ArchiveSize: int64(domain.Number(prepared.Asset, "size")), Confirmed: true}})
	if v.Stage != "complete" || len(v.Packages) != 1 || provider.calls != 1 || f.calls.Load() != 0 {
		t.Fatal("not one original ASR and zero TTS", v.Stage, provider.calls, f.calls.Load())
	}
	path, e := files.Resolve(ctx, f.p, v.Packages[0].AssetID)
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	parts := map[string][]byte{}
	for _, p := range z.File {
		r, e := p.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		parts[p.Name] = b
	}
	if len(parts) != 11 || len(parts["source.md"]) != 0 || !bytes.Contains(parts["transcript-original.json"], []byte("打开书店")) || strings.Count(string(parts["subtitles.srt"]), " --> ") != 2 || !strings.Contains(string(parts["subtitles.srt"]), "00:00:00,100") {
		t.Fatal("original transcript or fixed-range SRT missing")
	}
	if _, e = f.a.ProductionReconcile(context.Background(), ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
}
