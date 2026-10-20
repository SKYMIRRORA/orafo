package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"reflect"
	"runtime"
	"sync/atomic"
	"testing"
)

func TestNarrationMixPGActualOriginalCreativePublicationAndReadonlyRecovery(t *testing.T) {
	m := narrationTestMixedAndAdopted(t)
	f, v, ctx, proof, acceptance, tts, asr := m.f, m.v, m.ctx, m.proof, m.acceptance, m.tts, m.asr
	var e error
	// Editing a pause preserves the old adopted result for inspection, but that
	// old mix must not be approved again against newly moved subtitle times.
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "pause-edit", Pause: &domain.NarrationPauseEditV1{SegmentID: v.Workspace.Text.Sentences[0].ID, PauseAfterMS: 500, Confirmed: true}})
	if v.Workspace.AcceptedMix == nil || v.Workspace.AcceptedMix.TakeID != proof.Mix.TakeID {
		t.Fatal("local change erased original adopted record")
	}
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: acceptance})); e == nil {
		t.Fatal("old mix adopted after actual pause/timing changed")
	}
	if tts.Load() != 3 || asr.calls != 3 {
		t.Fatal("adoption/edit re-dispatched paid generation")
	}

}

type narrationMixFixture struct {
	f          *promptFixture
	v          NarrationMethodInvocationV1
	ctx        context.Context
	files      *assets.Service
	proof      NarrationSoundResultV1
	mixed      NarrationSoundPreviewV1
	acceptance *domain.NarrationMixAcceptanceV1
	tts        *atomic.Int32
	asr        *narrationSentenceASR
}

func narrationTestMixedAndAdopted(t *testing.T) narrationMixFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("original audio-delivery pinned loudness renderer is verified in isolated Linux")
	}
	f, v, picks, files, tts, asr := narrationCompleteSubtitleFixture(t)
	ctx := context.Background()
	f.a.Repo.NarrationAssets = files
	// Real sentence WAVs are 1000 samples each. Even an already-aligned
	// complete assembly retains a separate explicit alignment publication.
	var revision int64
	if e := f.s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	assembly := NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "assembly", Generation: 1, Document: domain.NarrationSoundDocumentV1{ID: v.Plan.SpeechDocumentID, Revision: revision}, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	v, assembled, original := narrationRunSound(t, f, v, assembly)
	if original.AlignedOriginal == nil || original.AlignedOriginal.Padding.PaddingSamples != 0 { // 3 x 1000 = 3000, exactly 125 ms.
		t.Fatal("actual source/padding proof missing", original)
	}
	var pin domain.NarrationMethodMediaPinV1
	c := original.Candidate
	if e := f.s.Pool.QueryRow(ctx, `SELECT e.id::text,e.revision,e.title,t.id::text,t.revision,a.id::text,a.sha256,a.size,a.mime_type,a.name,a.duration_ms FROM takes t JOIN assets a ON a.id=t.asset_id JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1`, c.TakeID).Scan(&pin.EntityID, &pin.EntityRevision, &pin.EntityTitle, &pin.TakeID, &pin.TakeRevision, &pin.AssetID, &pin.SHA256, &pin.Size, &pin.MIMEType, &pin.Name, &pin.DurationMS); e != nil {
		t.Fatal(e)
	}
	pin.EndMS = original.AlignedOriginal.Padding.DurationMS
	actualName := pin.EntityTitle
	pin.EntityTitle = "caller supplied false title"
	req := NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "mix", Generation: 1, Document: assembly.Document, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}, Mix: &NarrationMixInputV1{AssemblyOperationID: assembled.OperationID, Subtitles: picks, Choices: domain.NarrationMixChoicesV1{Mode: "dub", OriginalSound: "excluded", Layers: []domain.NarrationMixLayerV1{{Role: "primary", Source: pin, GainLinear: 0.5}}}}}
	checked, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	if checked.Selection.Source.Mix.Choices.Layers[0].Source.EntityTitle != actualName {
		t.Fatal("display metadata not resolved from actual asset")
	}
	before, e := files.Store.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	v, mixed, proof := narrationRunSound(t, f, v, req)
	if proof.Mix == nil || proof.Candidate != nil || proof.Mix.Report.Output.SHA256 != proof.Mix.SHA256 || proof.Mix.Report.Output.Size != proof.Mix.Bytes {
		t.Fatal("missing real mix result", proof)
	}
	if tts.Load() != 3 || asr.calls != 3 {
		t.Fatal("mix issued additional paid TTS/ASR", tts.Load(), asr.calls)
	}
	after, e := files.Store.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before.Clips, after.Clips) || !reflect.DeepEqual(before.Captions, after.Captions) {
		t.Fatal("read-only projection mutated project timeline")
	}
	output, e := files.Resolve(ctx, f.p, proof.Mix.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	hash, size, e := objectstore.HashFileContext(ctx, output)
	if e != nil || hash != proof.Mix.SHA256 || size != proof.Mix.Bytes {
		t.Fatal("actual output identity", e)
	}
	source, e := media.ProbeAudioDeliverySourceV1(ctx, domain.RenderSource{AssetID: proof.Mix.AssetID, ProjectID: f.project.ID, SHA256: hash, Size: size, MIMEType: "audio/wav"}, output)
	if e != nil || len(source.Streams) != 1 || source.Streams[0].SampleRate != 48000 || source.Streams[0].Channels != 2 || source.Streams[0].DurationPTS != 6000 {
		t.Fatal("actual mix decode", e)
	}
	// The original operation and its full stored selection remain recoverable;
	// repeated original Creative finish cannot publish a second asset/candidate.
	originalRun, e := f.a.Repo.Get(ctx, mixed.RunID)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := f.a.ExecuteStep(ctx, StepInput{mixed.RunID, 1})
	if e != nil || replay.Outcome != "completed" {
		t.Fatal(replay, e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	again, e := f.a.Repo.Get(ctx, mixed.RunID)
	if e != nil || !reflect.DeepEqual(again.Result, originalRun.Result) {
		t.Fatal("original known receipt changed", e)
	}
	var n int
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM narration_method_audio_publications WHERE operation_id=$1`, mixed.OperationID).Scan(&n); e != nil || n != 1 {
		t.Fatal("duplicate publication", n, e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT pin FROM narration_method_generations WHERE operation_id=$1`, mixed.OperationID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var stored NarrationSoundSelectionV1
	if e = json.Unmarshal(raw, &stored); e != nil || !reflect.DeepEqual(stored, mixed.Selection) {
		t.Fatal("full original fixed mix request lost", e)
	}
	ctx = data.WithNarrationMixFileVerifier(ctx, files.VerifyNarrationMixFile)
	acceptance := &domain.NarrationMixAcceptanceV1{OperationID: mixed.OperationID, TakeID: proof.Mix.TakeID, PlanDigest: mixed.Selection.Source.Mix.Digest, Listened: false, SubtitlesChecked: true}
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: acceptance})); e == nil {
		t.Fatal("unchecked listening adopted")
	}
	acceptance.Listened = true
	v, receipt := narrationStepApplyContext(ctx, t, f, v, domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: acceptance})
	if v.Workspace.AcceptedMix == nil || v.Workspace.AcceptedMix.TakeID != proof.Mix.TakeID || v.Workspace.AcceptedMix.CommandID != receipt.Result.CommandID {
		t.Fatal("explicit adopted mix not in durable workspace")
	}
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, proof.Mix.TakeID).Scan(&selected); e != nil || !selected {
		t.Fatal("actual original take.select not applied", e)
	}
	return narrationMixFixture{f: f, v: v, ctx: ctx, files: files, proof: proof, mixed: mixed, acceptance: acceptance, tts: tts, asr: asr}
}
