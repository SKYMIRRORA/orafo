package harness

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func seriesVideoCommand(t *testing.T, args ...string) []byte {
	t.Helper()
	bin := os.Getenv("ORAFO_FFMPEG")
	if bin == "" {
		bin = "ffmpeg"
	}
	cmd := exec.Command(bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, e := cmd.Output()
	if e != nil {
		t.Fatal(e, stderr.String())
	}
	return out
}
func seriesVideoPCM(t *testing.T, path string) []byte {
	return seriesVideoCommand(t, "-v", "error", "-i", path, "-map", "0:a:0", "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", "-f", "s16le", "pipe:1")
}
func seriesVideoRGB(t *testing.T, path string) []byte {
	return seriesVideoCommand(t, "-v", "error", "-i", path, "-map", "0:v:0", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
}

func TestSeriesAdaptationPGActualVideoOriginalProductionReviewAdoptAndImport(t *testing.T) {
	if os.Getenv("ORAFO_SERIES_VIDEO_TESTS") != "1" {
		t.Skip("explicit fixed local media runtime required")
	}
	ctx := context.Background()
	f, in := seriesAdaptationPGFixture(t)
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	compiler := media.NewPlanCompiler()
	root := t.TempDir()
	original := filepath.Join(root, "own-original.mp4")
	seriesVideoCommand(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=red:s=160x120:r=25:d=1", "-f", "lavfi", "-i", "color=blue:s=160x120:r=25:d=1", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1", "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v];[2:a][3:a]concat=n=2:v=0:a=1[a]", "-map", "[v]", "-map", "[a]", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", original)
	entity := domain.ID()
	create := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{entity: 0}, Payload: marshal(domain.Row{"id": entity, "type": "video", "title": "自制红蓝与双音原片", "x": 0, "y": 0})}
	if _, e := f.s.Execute(ctx, f.p, create); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(original)
	if e != nil {
		t.Fatal(e)
	}
	asset, take, e := files.RegisterOperationInBranchWithProvenance(ctx, f.p, f.project.ID, f.scope.BranchID, entity, domain.ID(), "自制原片.mp4", "video/mp4", bytes.NewReader(raw), domain.Row{"kind": "synthetic-local-test"})
	if e != nil {
		t.Fatal(e)
	}
	f.a.Repo.SeriesAssetVerifier = func(c context.Context, p data.Principal, pin domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		file, e := files.Resolve(c, p, pin.AssetID)
		if e != nil {
			return domain.SeriesAssetProofV1{}, e
		}
		h, n, e := objectstore.HashFileContext(c, file)
		if e != nil || h != pin.SHA256 || n != pin.Size {
			return domain.SeriesAssetProofV1{}, errors.New("actual bytes mismatch")
		}
		streams, img, e := compiler.ProbeSource(c, h, file, pin.MIMEType)
		return domain.SeriesAssetProofV1{AssetSHA256: h, Size: n, Streams: streams, Image: img}, e
	}
	var er, tr int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE t.id=$1`, take.ID).Scan(&er, &tr); e != nil {
		t.Fatal(e)
	}
	hash := imageHash(raw)
	in.Input.Source = domain.SeriesMasterSelectionV1{Kind: "media", Media: &domain.SeriesMediaSelectionV1{EntityID: entity, EntityRevision: er, TakeID: take.ID, TakeRevision: tr, AssetID: asset.ID, SHA256: hash, Range: domain.SeriesTimeRangeV1{EndTick: 2000, Timebase: 1000}}}
	in.Input.Budget.MaxVideoMilliseconds = 6000
	in.Input.Variants = []domain.SeriesVariantSpecV1{{Key: domain.ID(), Title: "明确倒序的竖版", Kind: "video", Width: 160, Height: 240, DurationMS: 2000, TextLanguage: "zh", AudioPolicy: "preserve", Format: "mp4", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 13}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者明确规格", Revision: "1"}}}
	preview, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if receipt, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	d := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: v.Variants[0].Key, MasterDigest: v.Plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{{ID: domain.ID(), Source: domain.SeriesTimeRangeV1{StartTick: 1000, EndTick: 2000, Timebase: 1000}, Target: domain.SeriesTimeRangeV1{EndTick: 1000, Timebase: 1000}}, {ID: domain.ID(), Source: domain.SeriesTimeRangeV1{EndTick: 1000, Timebase: 1000}, Target: domain.SeriesTimeRangeV1{StartTick: 1000, EndTick: 2000, Timebase: 1000}}}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, EmbeddedText: "none-observed", EmbeddedTextConfirmed: true}
	for _, piece := range d.Pieces {
		d.Visuals = append(d.Visuals, domain.SeriesPieceVisualV1{PieceID: piece.ID, Visual: domain.DefaultClipVisual()})
	}
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	a = seriesTestAction(v, "variant-confirm")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	v = seriesApplyTest(t, f, a)
	step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: d.VariantKey, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Kind: "output-create"}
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
	resolve := func(c context.Context, _ Scope, s domain.RenderSource) (string, error) {
		file, e := files.Resolve(c, f.p, s.AssetID)
		if e != nil {
			return "", e
		}
		h, n, e := objectstore.HashFileContext(c, file)
		if e != nil || h != s.SHA256 || n != s.Size {
			return "", errors.New("frozen media mismatch")
		}
		return file, nil
	}
	local := &SeriesLocal{Repo: f.a.Repo, Compiler: compiler, ResolveMedia: resolve}
	f.a.SeriesLocal = local
	f.a.SpoolRoot = t.TempDir()
	lost := true
	f.a.Sink = func(c context.Context, r Run, id string, artifact gateway.Artifact) (string, error) {
		_, take, e := files.RegisterOperationInBranchWithProvenance(c, f.p, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], id, artifact.Name, artifact.MIME, bytes.NewReader(artifact.Data), domain.Row(artifact.Provenance))
		if e == nil && lost {
			lost = false
			return "", errors.New("synthetic lost registration reply")
		}
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(c context.Context, _ Scope, id string) ([]byte, error) {
		file, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(file)
	}
	req := SeriesVideoRenderRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: d.VariantKey, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Generation: 1}
	checked, e := local.PreviewSeriesVideoRender(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	admitted, e := local.CreateSeriesVideoRender(ctx, f.scope, CreateSeriesVideoRenderV1{Preview: checked})
	if e != nil || admitted.State != "applied" {
		t.Fatal(admitted, e)
	}
	got, e := f.a.Repo.SeriesVideoRenderReceipt(ctx, f.scope, v.InvocationID, req.OperationID)
	if e != nil || !reflect.DeepEqual(admitted, got) {
		t.Fatal("original video GET changed", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	dispatch := tick.Dispatch[0]
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e == nil {
		t.Fatal("expected lost registration reply")
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("unknown auto dispatch", e)
	}
	seriesControlTest(t, f, v.InvocationID, "recover-local", dispatch.RunID)
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || !reflect.DeepEqual(tick.Dispatch[0], dispatch) {
		t.Fatal("recovery changed original", e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(v.VideoGenerations) != 1 || v.VideoGenerations[0].Candidate == nil {
		t.Fatal("delivered projection", e)
	}
	candidate := *v.VideoGenerations[0].Candidate
	var n, selected, attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected),(SELECT count(*) FROM runtime_attempts WHERE run_id=$2) FROM takes WHERE entity_id=$1`, v.Plan.Variants[0].OutputEntityID, dispatch.RunID).Scan(&n, &selected, &attempts); e != nil || n != 1 || selected != 0 || attempts != 0 || f.calls.Load() != 0 || v.Usage.VideoMilliseconds != 2000 {
		t.Fatal("recovery duplicated output/budget/provider", n, selected, attempts, e)
	}
	spoolRoot, e := f.a.seriesVideoRoot(dispatch.RunID)
	if e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir(spoolRoot)
	if e != nil || len(entries) != 1 {
		t.Fatal("spool re-rendered", len(entries), e)
	}
	digest, _ := domain.SeriesBoardCandidateDigestV1(candidate)
	a = seriesTestAction(v, "candidate-review")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.CandidateReview = &domain.SeriesCandidateDecisionV1{CandidateDigest: digest, Decision: "pass", ContentConfirmed: true, LayoutConfirmed: true, SafeAreaConfirmed: true, Notes: "实际逐帧与声音映射核对"}
	if _, e = f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, a); e == nil {
		t.Fatal("video accepted without timing/audio review")
	}
	a.CandidateReview.TimingConfirmed = true
	a.CandidateReview.AudioConfirmed = true
	v = seriesApplyTest(t, f, a)
	adopt := step
	adopt.OperationID = domain.ID()
	adopt.ExpectedRevision = v.Revision
	adopt.Kind = "candidate-adopt"
	adopt.Candidate = &candidate
	adoptPlan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, adopt)
	if e != nil {
		t.Fatal(e)
	}
	adopted, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: adoptPlan, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, adoptPlan.RequiredEditLeases)})
	if e != nil || adopted.State != "applied" {
		t.Fatal(adopted, e)
	}
	originalSnapshot, e := f.s.Snapshot(ctx, f.p, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	editable, audit, e := data.BuildSeriesVideoSourceProjectV1(v.Plan, v.Workspace.Protections, d)
	if e != nil {
		t.Fatal(e)
	}
	var assetRow domain.Row
	if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id=$1`, asset.ID).Scan(&assetRow); e != nil {
		t.Fatal(e)
	}
	imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), imageHash(marshal(editable)), "实际导入的可编辑视频版", editable, map[string]domain.Row{asset.ID: assetRow}, marshal(audit))
	if e != nil {
		t.Fatal("real video ImportProject", e)
	}
	snap, e := f.s.Snapshot(ctx, f.p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	originalFile, e := files.Resolve(ctx, f.p, candidate.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	roundtrip := filepath.Join(root, "imported.mp4")
	resolver := func(c context.Context, s domain.RenderSource) (string, error) { return resolve(c, f.scope, s) }
	actualPlan, e := compiler.CompileV3(ctx, snap, media.Options{Mode: "final", Width: 160, Height: 240}, resolver)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = media.RenderFromPlanV3(ctx, actualPlan, resolver, roundtrip, compiler); e != nil {
		t.Fatal(e)
	}
	rgb, pcm := seriesVideoRGB(t, originalFile), seriesVideoPCM(t, originalFile)
	if !bytes.Equal(rgb, seriesVideoRGB(t, roundtrip)) || !bytes.Equal(pcm, seriesVideoPCM(t, roundtrip)) {
		t.Fatal("actual imported project changed full RGB/PCM")
	}
	if len(rgb) != 50*160*240*3 || len(pcm) < 96000*4 {
		t.Fatal("actual media counts", len(rgb), len(pcm))
	}
	for i := 0; i < 50; i++ {
		frame := rgb[i*160*240*3:]
		center := (120*160 + 80) * 3
		red, blue := frame[center], frame[center+2]
		if i < 25 && (blue < 220 || red > 20) || i >= 25 && (red < 220 || blue > 20) {
			t.Fatal("actual time mapping", i)
		}
	}
	// Independent spectral check uses the known source tones. Ignore codec edge
	// transients, not whole segments; blue's 880Hz must precede red's 440Hz.
	energy := func(start, end int, freq float64) float64 {
		re, im := 0.0, 0.0
		for i := start; i < end; i++ {
			x := float64(int16(binary.LittleEndian.Uint16(pcm[i*4:])))
			phase := 2 * math.Pi * freq * float64(i) / 48000
			re += x * math.Cos(phase)
			im += x * math.Sin(phase)
		}
		return re*re + im*im
	}
	if energy(12000, 36000, 880) < 100*energy(12000, 36000, 440) || energy(60000, 84000, 440) < 100*energy(60000, 84000, 880) {
		t.Fatal("source audio pieces not reordered correctly")
	}
	clip := snap.Clips[0]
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
	command.EditLeases = storyEditLeaseProofs(t, copyFixture, domain.ID(), needs.Required)
	if _, e = f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal("real imported clip edit", e)
	}
	snap, e = f.s.Snapshot(ctx, f.p, snap.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	editedPlan, e := compiler.CompileV3(ctx, snap, media.Options{Mode: "final", Width: 160, Height: 240}, resolver)
	if e != nil {
		t.Fatal(e)
	}
	editedFile := filepath.Join(root, "edited.mp4")
	if _, e = media.RenderFromPlanV3(ctx, editedPlan, resolver, editedFile, compiler); e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(rgb, seriesVideoRGB(t, editedFile)) {
		t.Fatal("persisted actual edit did not change video")
	}
	after, e := f.s.Snapshot(ctx, f.p, f.project.ID)
	if e != nil || !bytes.Equal(marshal(originalSnapshot), marshal(after)) {
		t.Fatal("import/edit changed original work", e)
	}
	if dest := os.Getenv("ORAFO_SERIES_TEST_EVIDENCE_DIR"); dest != "" {
		dir := filepath.Join(dest, "video-production")
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, value := range map[string]any{"preview.json": checked, "admission.json": admitted, "candidate.json": candidate, "review.json": v, "adoption.json": adopted, "source-project.json": editable, "imported-edited.json": snap, "proof.json": domain.Row{"decodedFrames": 50, "fullRoundtripRGBExact": true, "fullRoundtripPCMExact": true, "knownTonePieceOraclePassed": true, "actualImporterAndOriginalClipEdit": true, "providerCalls": 0, "sourceProjectUnchanged": true, "renderAttempts": 1, "generationCount": 1, "spendVideoMilliseconds": 2000}} {
			if e = os.WriteFile(filepath.Join(dir, name), marshal(value), 0600); e != nil {
				t.Fatal(e)
			}
		}
		for name, path := range map[string]string{"candidate.mp4": originalFile, "roundtrip.mp4": roundtrip, "edited.mp4": editedFile} {
			b, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
