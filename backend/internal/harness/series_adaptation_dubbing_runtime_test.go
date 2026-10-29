package harness

import (
	"bytes"
	"context"
	"errors"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"orafo/internal/transcription"
	"os"
	"path/filepath"
	"testing"
)

func TestSeriesAssemblyPGDubbingVideoEditableImport(t *testing.T) {
	SeriesDubbingFirstVariantFixtureForTest(t)
}

// External package tests reuse this actual isolated production chain to attach
// the original HTTP archive writer, rather than a replacement ZIP writer.
type SeriesDubbingPackageFixtureForTestV1 struct {
	fixture       *promptFixture
	Store         *data.Store
	Repo          *Repository
	Principal     data.Principal
	Scope         Scope
	Assets        *assets.Service
	Invocation    SeriesAdaptationInvocationV1
	publicInstall *MethodInstallReceipt
	publicRequest *SeriesAdaptationRequestV1
}

func SeriesDubbingFirstVariantFixtureForTest(t *testing.T) *SeriesDubbingPackageFixtureForTestV1 {
	f, v, files := seriesSoundFilesFixture(t)
	return seriesDubbingFirstPreparedForTest(t, f, v, files)
}
func seriesDubbingFirstPreparedForTest(t *testing.T, f *promptFixture, v SeriesAdaptationInvocationV1, files *assets.Service) *SeriesDubbingPackageFixtureForTestV1 {
	ctx := context.Background()
	tts := narrationSyntheticSpeech(t, f, false)
	asr := &seriesSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: asr, SpoolRoot: t.TempDir()}
	master, other := marshal(v.Plan.Master), marshal(v.Variants[1])
	alignments := []domain.SeriesAssemblyAlignmentV1{}
	for index := 0; index < 2; index++ {
		r := seriesSoundRequest(t, f, v, index)
		preview, e := f.svc.PreviewSeriesSound(ctx, f.scope, r)
		if e != nil {
			t.Fatal(e)
		}
		receipt, e := f.svc.CreateSeriesSound(ctx, f.scope, CreateSeriesSoundV1{Preview: preview})
		if e != nil {
			t.Fatal(e)
		}
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
		if e != nil || len(tick.Dispatch) != 1 {
			t.Fatal(tick, e)
		}
		result, e := f.a.ExecuteStep(ctx, StepInput{RunID: receipt.RunID, Step: 1})
		if e != nil || result.Outcome != "completed" {
			t.Fatal(result, e)
		}
		if _, e = f.a.SetState(ctx, StateChange{RunID: receipt.RunID, State: Succeeded}); e != nil {
			t.Fatal(e)
		}
		if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
			t.Fatal(e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		var candidate *domain.SeriesAudioCandidateV1
		for _, g := range v.SoundGenerations {
			if g.OperationID == r.OperationID {
				candidate = g.Result.Candidate
			}
		}
		if candidate == nil {
			t.Fatal("actual sentence candidate missing")
		}
		digest, e := candidate.Digest()
		if e != nil {
			t.Fatal(e)
		}
		v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "adopt", Accept: &domain.SeriesAudioAcceptanceV1{OperationID: r.OperationID, SegmentID: r.Segment.SegmentID, TakeID: candidate.TakeID, CandidateDigest: digest, Listened: true}})
		var started domain.SeriesStepReceiptV1
		v, started = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &domain.SeriesTranscribeSentenceV1{OperationID: r.OperationID, SegmentID: r.Segment.SegmentID, TakeID: candidate.TakeID, CandidateDigest: digest, Language: "zh", Generation: 1}})
		if e = worker.Execute(ctx, started.Result.CommandID); e != nil {
			t.Fatal(e)
		}
		if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
			t.Fatal(e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		alignments = append(alignments, domain.SeriesAssemblyAlignmentV1{SegmentID: r.Segment.SegmentID, JobID: started.Result.CommandID, TranscriptRevision: 1})
	}
	request := func() domain.SeriesAssemblyRequestV1 {
		var revision int64
		if e := f.s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, domain.SeriesSpeechDocumentIDV1(v.InvocationID, v.Variants[0].Key)).Scan(&revision); e != nil {
			t.Fatal(e)
		}
		return domain.SeriesAssemblyRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].Check.PlanDigest, DocumentRevision: revision, Alignments: append([]domain.SeriesAssemblyAlignmentV1{}, alignments...), PadToVariant: true}
	}
	read := func(r domain.SeriesAssemblyRequestV1) (domain.SeriesAssemblySourceV1, error) {
		return f.s.PreviewSeriesAssemblySource(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, r)
	}
	if _, e := read(request()); e == nil {
		t.Fatal("provider timing falsely counted as human checked")
	}
	for i, a := range alignments {
		patches := []domain.TranscriptSegmentPatch{}
		for _, g := range v.Transcriptions {
			if g.JobID == a.JobID {
				if g.Transcript == nil {
					t.Fatal("ASR transcript missing")
				}
				for _, s := range g.Transcript.Document.Segments {
					patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, ConfirmTiming: true})
				}
			}
		}
		if len(patches) != 2 {
			t.Fatal("expected actual two ASR parts")
		}
		v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &domain.SeriesAlignmentEditV1{JobID: a.JobID, TranscriptRevision: a.TranscriptRevision, Patches: patches, Reason: "作者逐段试听并确认实际时间"}})
		alignments[i].TranscriptRevision++
	}

	local := f.a.SeriesLocal
	local.Assets = files
	source, e := read(request())
	if e != nil {
		t.Fatal(e)
	}
	_, alignmentPlan, e := media.CompileSeriesAssemblyV1(ctx, source, func(c context.Context, id string) ([]byte, error) {
		p, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	})
	if e != nil {
		t.Fatal(e)
	}
	draft := *v.Variants[0].Draft
	ranges := map[string]domain.SeriesTimeRangeV1{}
	for _, caption := range alignmentPlan.Captions {
		r, ok := ranges[caption.SegmentID]
		if !ok {
			r = domain.SeriesTimeRangeV1{StartTick: caption.StartMS, EndTick: caption.EndMS, Timebase: 1000}
		} else {
			r.StartTick = min(r.StartTick, caption.StartMS)
			r.EndTick = max(r.EndTick, caption.EndMS)
		}
		ranges[caption.SegmentID] = r
	}
	for _, unit := range draft.TargetText {
		draft.Captions = append(draft.Captions, domain.SeriesCaptionPlacementV1{UnitID: unit.ID, Range: ranges[unit.ID]})
	}
	style := domain.DefaultCaptionStyle()
	style.FontSizeBP = 1000
	draft.CaptionStyle = &style
	action := seriesTestAction(v, "variant-save")
	action.VariantKey = draft.VariantKey
	action.ExpectedVariantRevision = v.Variants[0].Revision
	action.Draft = &draft
	v = seriesApplyTest(t, f, action)
	action = seriesTestAction(v, "variant-confirm")
	action.VariantKey = draft.VariantKey
	action.ExpectedVariantRevision = v.Variants[0].Revision
	action.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	v = seriesApplyTest(t, f, action)
	step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: draft.VariantKey, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Kind: "output-create"}
	plan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	if receipt, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: plan}); e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	src := request()
	req := SeriesAssemblyRenderRequestV1{SchemaVersion: 1, InvocationID: src.InvocationID, OperationID: src.OperationID, BranchID: src.BranchID, ExpectedRevision: src.ExpectedRevision, VariantKey: src.VariantKey, ExpectedVariantRevision: src.ExpectedVariantRevision, ExpectedPlanDigest: src.ExpectedPlanDigest, DocumentRevision: src.DocumentRevision, Alignments: src.Alignments, PadToVariant: true, Generation: 1}
	preview, e := local.PreviewSeriesAssemblyRender(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := local.CreateSeriesAssemblyRender(ctx, f.scope, CreateSeriesAssemblyRenderV1{Preview: preview})
	if e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(v.AssemblyGenerations) != 1 || v.AssemblyGenerations[0].Candidate == nil {
		t.Fatal(e)
	}
	mixed := *v.AssemblyGenerations[0].Candidate
	if mixed.RunID != receipt.RunID || tts.Load() != 2 || asr.calls != 2 {
		t.Fatal("assembly duplicated paid requests")
	}
	// The fixture originally registers its master in a separate immutable asset
	// root. Resolve only exact stored keys in sibling roots of this one test.
	resolveAsset := func(c context.Context, id string) (string, error) {
		if p, e := files.Resolve(c, f.p, id); e == nil {
			return p, nil
		}
		dirs, e := os.ReadDir(filepath.Dir(files.Root))
		if e != nil {
			return "", e
		}
		for _, dir := range dirs {
			if !dir.IsDir() {
				continue
			}
			a := &assets.Service{Store: f.s, Root: filepath.Join(filepath.Dir(files.Root), dir.Name())}
			if p, e := a.Resolve(c, f.p, id); e == nil {
				return p, nil
			}
		}
		return "", errors.New("fixture original asset unavailable")
	}
	strictResolve := func(c context.Context, scope Scope, s domain.RenderSource) (string, error) {
		if invocationIdentity(scope) != invocationIdentity(f.scope) || s.ProjectID != f.project.ID {
			return "", errors.New("real resolver rejected wrong original project")
		}
		p, e := resolveAsset(c, s.AssetID)
		if e != nil {
			return "", e
		}
		h, n, e := objectstore.HashFileContext(c, p)
		if e != nil || h != s.SHA256 || n != s.Size {
			return "", errors.New("source full bytes differ")
		}
		return p, nil
	}
	local.Compiler = media.NewPlanCompiler()
	f.a.Repo.SeriesAssetVerifier = func(c context.Context, p data.Principal, pin domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		file, err := resolveAsset(c, pin.AssetID)
		if err != nil {
			return domain.SeriesAssetProofV1{}, err
		}
		h, n, err := objectstore.HashFileContext(c, file)
		if err != nil || h != pin.SHA256 || n != pin.Size {
			return domain.SeriesAssetProofV1{}, errors.New("actual fixed media bytes mismatch")
		}
		streams, image, err := local.Compiler.ProbeSource(c, h, file, pin.MIMEType)
		return domain.SeriesAssetProofV1{AssetSHA256: h, Size: n, Streams: streams, Image: image}, err
	}
	local.ResolveMedia = strictResolve
	f.a.SpoolRoot = t.TempDir()
	selected := &domain.SeriesDubbingSelectionV1{OperationID: req.OperationID, CandidateDigest: domain.RenderDigest(mixed), Listened: true}
	vr := SeriesVideoRenderRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: draft.VariantKey, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Generation: 1, Dubbing: selected}
	rejected := vr
	unlistened := *selected
	unlistened.Listened = false
	rejected.Dubbing = &unlistened
	if _, e = local.PreviewSeriesVideoRender(ctx, f.scope, rejected); e == nil {
		t.Fatal("unlistened full assembly adopted")
	}
	checked, e := local.PreviewSeriesVideoRender(ctx, f.scope, vr)
	if e != nil {
		t.Fatal(e)
	}
	if checked.Dubbing == nil || checked.Dubbing.Candidate.SHA256 != mixed.Candidate.SHA256 {
		t.Fatal("full candidate not frozen in video")
	}
	admitted, e := local.CreateSeriesVideoRender(ctx, f.scope, CreateSeriesVideoRenderV1{Preview: checked})
	if e != nil || admitted.State != "applied" {
		t.Fatal(admitted, e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(v.VideoGenerations) != 1 || v.VideoGenerations[0].Candidate == nil {
		t.Fatal(e)
	}
	candidate := *v.VideoGenerations[0].Candidate
	digest, _ := domain.SeriesBoardCandidateDigestV1(candidate)
	action = seriesTestAction(v, "candidate-review")
	action.VariantKey = draft.VariantKey
	action.ExpectedVariantRevision = v.Variants[0].Revision
	action.CandidateReview = &domain.SeriesCandidateDecisionV1{CandidateDigest: digest, Decision: "pass", ContentConfirmed: true, LayoutConfirmed: true, SafeAreaConfirmed: true, TimingConfirmed: true, AudioConfirmed: true, Notes: "Synthetic method acceptance exercises explicit review; no real listening claim"}
	v = seriesApplyTest(t, f, action)
	adopt := step
	adopt.OperationID = domain.ID()
	adopt.ExpectedRevision = v.Revision
	adopt.ExpectedVariantRevision = v.Variants[0].Revision
	adopt.Kind = "candidate-adopt"
	adopt.Candidate = &candidate
	adoptPlan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, adopt)
	if e != nil {
		t.Fatal(e)
	}
	if adopted, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: adoptPlan, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, adoptPlan.RequiredEditLeases)}); e != nil || adopted.State != "applied" {
		t.Fatal(adopted, e)
	}
	before, e := f.s.Snapshot(ctx, f.p, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	editable, audit, e := data.BuildSeriesVideoSourceProjectWithDubbingV1(v.Plan, v.Workspace.Protections, draft, &domain.SeriesDubbingSourceV1{Candidate: mixed.Candidate, Plan: mixed.Plan})
	if e != nil {
		t.Fatal(e)
	}
	if len(editable.Assets) != 4 || len(editable.Captions) != 4 || len(editable.Tracks) != 2 || len(editable.Clips) != 2 {
		t.Fatal("editable source lacks original sentence WAVs, captions or real audio clip")
	}
	prepared := map[string]domain.Row{}
	for _, asset := range editable.Assets {
		var row domain.Row
		if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id=$1`, asset["id"]).Scan(&row); e != nil {
			t.Fatal(e)
		}
		prepared[domain.String(asset, "id")] = row
	}
	imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), imageHash(marshal(editable)), "实际完整配音可编辑版", editable, prepared, marshal(audit))
	if e != nil {
		t.Fatal(e)
	}
	snap, e := f.s.Snapshot(ctx, f.p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	resolver := func(c context.Context, s domain.RenderSource) (string, error) {
		if s.ProjectID != snap.Project.ID {
			return "", errors.New("imported source project mismatch")
		}
		p, e := resolveAsset(c, s.AssetID)
		if e != nil {
			return "", e
		}
		h, n, e := objectstore.HashFileContext(c, p)
		if e != nil || h != s.SHA256 || n != s.Size {
			return "", errors.New("imported original bytes mismatch")
		}
		return p, nil
	}
	compiled, e := local.Compiler.CompileV3(ctx, snap, media.Options{Mode: "final", Width: 160, Height: 240}, resolver)
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	roundtrip := filepath.Join(root, "roundtrip.mp4")
	if _, e = media.RenderFromPlanV3(ctx, compiled, resolver, roundtrip, local.Compiler); e != nil {
		t.Fatal(e)
	}
	actualFile, e := resolveAsset(ctx, candidate.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	originalRGB, originalPCM := seriesVideoRGB(t, actualFile), seriesVideoPCM(t, actualFile)
	if !bytes.Equal(originalRGB, seriesVideoRGB(t, roundtrip)) || !bytes.Equal(originalPCM, seriesVideoPCM(t, roundtrip)) {
		t.Fatal("imported actual editable project changed full RGB/PCM")
	}
	if len(originalRGB) != 100*160*240*3 || len(originalPCM) < 192000*4 {
		t.Fatal("actual output frame/sample counts")
	}
	var clip domain.Row
	videoTrack := ""
	for _, track := range snap.Tracks {
		if domain.String(track, "kind") == "video" {
			videoTrack = domain.String(track, "id")
		}
	}
	for _, c := range snap.Clips {
		if domain.String(c, "trackId") == videoTrack {
			clip = c
			break
		}
	}
	visual := domain.DefaultClipVisual()
	visual.OpacityBP = 2500
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: snap.Project.ID, BranchID: snap.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "clip.visual.set", Scope: domain.Scope{EntityIDs: []string{domain.String(clip, "entityId")}, UsageIDs: []string{domain.String(clip, "id")}}, ExpectedRevisions: map[string]int64{domain.String(clip, "id"): int64(domain.Number(clip, "revision"))}, Payload: marshal(domain.Row{"usageId": clip["id"], "visual": visual})}
	needs, e := f.s.RequiredEditLeases(ctx, f.p, command)
	if e != nil {
		t.Fatal(e)
	}
	copyFixture := &promptFixture{a: f.a, s: f.s, p: f.p, project: imported.Project, scope: f.scope, svc: f.svc}
	copyFixture.scope.ProjectID = snap.Project.ID
	copyFixture.scope.BranchID = snap.Project.BranchID
	command.EditLeases = storyEditLeaseProofs(t, copyFixture, v.InvocationID, needs.Required)
	if _, e = f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal(e)
	}
	snap, e = f.s.Snapshot(ctx, f.p, snap.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	compiled, e = local.Compiler.CompileV3(ctx, snap, media.Options{Mode: "final", Width: 160, Height: 240}, resolver)
	if e != nil {
		t.Fatal(e)
	}
	edited := filepath.Join(root, "edited.mp4")
	if _, e = media.RenderFromPlanV3(ctx, compiled, resolver, edited, local.Compiler); e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(originalRGB, seriesVideoRGB(t, edited)) {
		t.Fatal("real persisted clip edit did not change output")
	}
	after, e := f.s.Snapshot(ctx, f.p, f.project.ID)
	if e != nil || !bytes.Equal(marshal(before), marshal(after)) || !bytes.Equal(master, marshal(v.Plan.Master)) || !bytes.Equal(other, marshal(v.Variants[1])) {
		t.Fatal("editable import changed original work")
	}
	if tts.Load() != 2 || asr.calls != 2 {
		t.Fatal("video/import repeated paid providers")
	}
	seriesSpeechWire(t, "complete-proof", domain.Row{"actualVideoFrames": 100, "fullRoundtripRGBExact": true, "fullRoundtripPCMExact": true, "actualImporterAndPersistedEdit": true, "retainedOriginalSentenceAssets": 2, "syntheticTTSCalls": tts.Load(), "syntheticASRCalls": asr.calls, "realProviderCalls": 0, "realAudioListened": false, "completeMethod": false})
	seriesSpeechWire(t, "assembly-render-preview", preview)
	seriesSpeechWire(t, "assembly-render-receipt", receipt)
	seriesSpeechWire(t, "video-render-preview", checked)
	seriesSpeechWire(t, "video-render-receipt", admitted)
	seriesSpeechWire(t, "source-project", editable)
	seriesSpeechWire(t, "imported-edited", snap)
	// Consolidate only this synthetic fixture's content-addressed files so the
	// next check can use the production resolver and original archive writer.
	for _, asset := range editable.Assets {
		id := domain.String(asset, "id")
		if _, err := files.Resolve(ctx, f.p, id); err == nil {
			continue
		}
		from, err := resolveAsset(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		row, err := f.s.Asset(ctx, f.p, id)
		if err != nil {
			t.Fatal(err)
		}
		to, err := files.Path(domain.String(row, "storage_key"))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.MkdirAll(filepath.Dir(to), 0700); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(to, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = files.Resolve(ctx, f.p, id); err != nil {
			t.Fatal(err)
		}
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return &SeriesDubbingPackageFixtureForTestV1{fixture: f, Store: f.s, Repo: f.a.Repo, Principal: f.p, Scope: f.scope, Assets: files, Invocation: v}
}
