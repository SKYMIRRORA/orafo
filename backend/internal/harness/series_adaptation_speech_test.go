package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func seriesSpeechFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1) {
	return seriesSpeechConfiguredFixture(t, nil)
}
func seriesSpeechConfiguredFixture(t *testing.T, configure func(*promptFixture, *SeriesAdaptationRequestV1)) (*promptFixture, SeriesAdaptationInvocationV1) {
	t.Helper()
	ctx := context.Background()
	f, in := seriesAdaptationPGFixture(t)
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	compiler := media.NewPlanCompiler()
	path := filepath.Join(t.TempDir(), "own-video.mp4")
	if configure == nil {
		seriesVideoCommand(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=blue:s=160x120:r=25:d=4", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", path)
	} else {
		// The public preserve variant needs a real original audio stream. Keep
		// old silent fixtures intact, and register this complete original once.
		seriesVideoCommand(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=blue:s=160x120:r=25:d=4", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=4", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", path)
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	asset, take, e := files.RegisterOperationInBranchWithProvenance(ctx, f.p, f.project.ID, f.scope.BranchID, "", domain.ID(), "自制蓝色视频.mp4", "video/mp4", bytes.NewReader(raw), domain.Row{"kind": "synthetic-series-source"})
	if e != nil {
		t.Fatal(e)
	}
	var entity string
	var er, tr int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT e.id::text,e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE t.id=$1`, take.ID).Scan(&entity, &er, &tr); e != nil {
		t.Fatal(e)
	}
	f.a.Repo.SeriesAssetVerifier = func(c context.Context, p data.Principal, pin domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		file, e := files.Resolve(c, p, pin.AssetID)
		if e != nil {
			return domain.SeriesAssetProofV1{}, e
		}
		h, n, e := objectstore.HashFileContext(c, file)
		if e != nil || h != pin.SHA256 || n != pin.Size {
			return domain.SeriesAssetProofV1{}, errors.New("actual original changed")
		}
		streams, image, e := compiler.ProbeSource(c, h, file, pin.MIMEType)
		return domain.SeriesAssetProofV1{AssetSHA256: h, Size: n, Streams: streams, Image: image}, e
	}
	in.Input.Source = domain.SeriesMasterSelectionV1{Kind: "media", Media: &domain.SeriesMediaSelectionV1{EntityID: entity, EntityRevision: er, TakeID: take.ID, TakeRevision: tr, AssetID: asset.ID, SHA256: imageHash(raw), Range: domain.SeriesTimeRangeV1{EndTick: 4000, Timebase: 1000}, Text: &domain.SeriesMediaTextSelectionV1{Kind: "manuscript", Manuscript: &domain.SeriesManuscriptV1{Text: "作者原话一\n作者原话二", Confirmed: true}}}}
	in.Input.Budget.MaxVideoMilliseconds = 8000
	in.Input.Budget.MaxSpeechRequests = 4
	in.Input.Budget.MaxSpeechMilliseconds = 16000
	in.Input.Budget.MaxASRRequests = 4
	in.Input.Budget.MaxASRMilliseconds = 16000
	for i := range in.Input.Variants {
		v := &in.Input.Variants[i]
		v.Kind = "video"
		v.Width = 160
		v.Height = 240
		v.DurationMS = 4000
		v.Format = "mp4"
		v.AudioPolicy = "dub"
		v.CaptionLanguage = "zh"
	}
	if configure != nil {
		configure(f, &in)
	}
	p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	for index := range v.Variants {
		if v.Variants[index].Spec.Kind != "video" {
			continue
		}
		piece := domain.SeriesTimePieceV1{ID: domain.ID(), Source: domain.SeriesTimeRangeV1{EndTick: 4000, Timebase: 1000}, Target: domain.SeriesTimeRangeV1{EndTick: 4000, Timebase: 1000}}
		d := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: v.Variants[index].Key, MasterDigest: v.Plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{piece}, Visuals: []domain.SeriesPieceVisualV1{{PieceID: piece.ID, Visual: domain.DefaultClipVisual()}}, Captions: []domain.SeriesCaptionPlacementV1{}, EmbeddedText: "none-observed", EmbeddedTextConfirmed: true, AudioTradeoffConfirmed: true}
		for _, source := range v.Plan.TextUnits {
			u := source.Unit
			d.TargetText = append(d.TargetText, u)
			ref := domain.SeriesUnitRefV1{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}
			d.Alignment = append(d.Alignment, domain.SeriesAlignmentLinkV1{ID: domain.ID(), Source: []domain.SeriesUnitRefV1{ref}, Target: []domain.SeriesUnitRefV1{ref}, MeaningConfirmed: true})
		}
		a := seriesTestAction(v, "variant-save")
		a.VariantKey = d.VariantKey
		a.ExpectedVariantRevision = v.Variants[index].Revision
		a.Draft = &d
		v = seriesApplyTest(t, f, a)
	}
	return f, v
}
func seriesSpeechRequest(v SeriesAdaptationInvocationV1, op domain.SeriesSpeechOperationV1) domain.SeriesStepRequestV1 {
	return domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: v.Plan.Master.Scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].Check.PlanDigest, Kind: "speech", Speech: &op}
}
func seriesSpeechApplyTest(t *testing.T, f *promptFixture, v SeriesAdaptationInvocationV1, op domain.SeriesSpeechOperationV1) (SeriesAdaptationInvocationV1, domain.SeriesStepReceiptV1) {
	t.Helper()
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	r := seriesSpeechRequest(v, op)
	p, e := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, r)
	if e != nil {
		t.Fatal(op.Kind, e)
	}
	seriesSpeechWire(t, op.Kind+"-preview", p)
	got, e := f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: p, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, p.RequiredEditLeases)})
	if e != nil || got.State != "applied" {
		t.Fatal(op.Kind, got, e)
	}
	read, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, r.BranchID, v.InvocationID, r.OperationID)
	if e != nil || !reflect.DeepEqual(read, got) {
		t.Fatal("original receipt changed", e)
	}
	seriesSpeechWire(t, op.Kind+"-applied", got)
	next, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return next, got
}
func seriesSpeechWire(t *testing.T, name string, v any) {
	t.Helper()
	if root := os.Getenv("ORAFO_SERIES_SPEECH_WIRE"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		raw, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestSeriesSpeechPGOriginalCommandsHumanGateCompleteReceiptAndVariantIsolation(t *testing.T) {
	f, v := seriesSpeechFixture(t)
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	original := marshal(v.Plan.Master)
	other := marshal(v.Variants[1])
	if v.Variants[0].Check.ReadyForSample {
		t.Fatal("incomplete subtitles considered ready")
	}
	confirm := seriesTestAction(v, "variant-confirm")
	confirm.VariantKey = v.Variants[0].Key
	confirm.ExpectedVariantRevision = v.Variants[0].Revision
	confirm.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	if rejected, e := f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, confirm); e != nil || rejected.State != "rejected" {
		t.Fatal("missing subtitles need a durable rejection", rejected, e)
	}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "output-create"})
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "initialize"})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.SeriesSpeechRoleIDV1(v.InvocationID, v.Variants[0].Key), Name: "作者明确本版声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "voice-create", Voice: &voice})
	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, u := range v.Variants[0].Draft.TargetText {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: u.ID, Text: u.Text, VoiceVersionID: voice.ID, PauseAfterMS: 200})
	}
	v, receipt := seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: parts})
	row, e := f.s.SpeechDocument(ctx, f.p, f.project.ID, f.scope.BranchID, domain.SeriesSpeechEntityIDV1(v.InvocationID, v.Variants[0].Key))
	if e != nil {
		t.Fatal(e)
	}
	var saved domain.SpeechDocument
	if e = json.Unmarshal(marshal(row["document"]), &saved); e != nil || len(saved.Segments) != 2 || saved.Voices[0].Version != 1 {
		t.Fatal(saved, e)
	}
	for _, part := range saved.Segments {
		if part.SelectedTakeID != "" {
			t.Fatal("saving adopted audio")
		}
	}
	for i := 0; i < 3; i++ {
		got, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.OperationID)
		if e != nil || !reflect.DeepEqual(got, receipt) {
			t.Fatal(e)
		}
	}
	if !bytes.Equal(original, marshal(v.Plan.Master)) || !bytes.Equal(other, marshal(v.Variants[1])) || f.calls.Load() != 0 {
		t.Fatal("source/other version/provider changed")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&n); e != nil || n != 0 {
		t.Fatal("document edits generated speech", n, e)
	}
	bad := append([]domain.FilmSpeechSegmentEditV1{}, parts...)
	bad[0].Text = "偷换译文"
	if _, e = f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: bad})); e == nil {
		t.Fatal("unreviewed text replaced accepted target")
	}
	voice.RoleID = domain.SeriesSpeechRoleIDV1(v.InvocationID, v.Variants[1].Key)
	if _, e = f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "voice-create", Voice: &voice})); e == nil {
		t.Fatal("other version voice role accepted")
	}
}

func TestSeriesSpeechPGPendingSameIDAndLateLockedSentenceRejectWithoutChangingOtherSentence(t *testing.T) {
	f, v := seriesSpeechFixture(t)
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	r := seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "output-create"})
	p, e := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	received, e := f.s.ReserveSeriesAdaptationStep(ctx, f.p, f.project.ID, p)
	if e != nil || received.State != "received" {
		t.Fatal(received, e)
	}
	read, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, r.BranchID, v.InvocationID, r.OperationID)
	if e != nil || !reflect.DeepEqual(read, received) {
		t.Fatal("GET changed pending", e)
	}
	seriesSpeechWire(t, "received", received)
	var wait sync.WaitGroup
	results := make([]domain.SeriesStepReceiptV1, 4)
	errs := make([]error, 4)
	for i := range results {
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			results[i], errs[i] = f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: p})
		}(i)
	}
	wait.Wait()
	for i, got := range results {
		if errs[i] != nil || got.State != "applied" || !reflect.DeepEqual(got, results[0]) {
			t.Fatal("same command changed", i, got, errs[i])
		}
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, p.Command.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal("multiple commands", count, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "initialize"})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.SeriesSpeechRoleIDV1(v.InvocationID, v.Variants[0].Key), Name: "原声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "voice-create", Voice: &voice})
	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, u := range v.Variants[0].Draft.TargetText {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: u.ID, Text: u.Text, VoiceVersionID: voice.ID})
	}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: parts})
	parts[0].PauseAfterMS = 350
	r = seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: parts})
	p, e = f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	lease := storyEditLeaseProofs(t, f, v.InvocationID, p.RequiredEditLeases)
	if _, e = f.s.ReserveSeriesAdaptationStep(ctx, f.p, f.project.ID, p); e != nil {
		t.Fatal(e)
	}
	target := domain.SeriesSpeechEntityIDV1(v.InvocationID, v.Variants[0].Key)
	doc := domain.SeriesSpeechDocumentIDV1(v.InvocationID, v.Variants[0].Key)
	row, e := f.s.SpeechDocument(ctx, f.p, f.project.ID, r.BranchID, target)
	if e != nil {
		t.Fatal(e)
	}
	lock := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "speech.lock", Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{doc: int64(domain.Number(row, "revision"))}, Payload: marshal(domain.Row{"id": doc, "segmentId": parts[0].ID, "locked": true}), EditLeases: lease}
	if _, e = f.s.Execute(ctx, f.p, lock); e != nil {
		t.Fatal(e)
	}
	before, e := f.s.SpeechDocument(ctx, f.p, f.project.ID, r.BranchID, target)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: p, EditLeases: lease})
	if e != nil || got.State != "rejected" || got.Code != "speech_segment_locked" {
		t.Fatal("late lock failed to close original receipt", got, e)
	}
	after, e := f.s.SpeechDocument(ctx, f.p, f.project.ID, r.BranchID, target)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("rejected save changed document", e)
	}
	read, e = f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, r.BranchID, v.InvocationID, r.OperationID)
	if e != nil || !reflect.DeepEqual(read, got) {
		t.Fatal("GET changed rejection", e)
	}
	seriesSpeechWire(t, "locked-rejected", got)
	if f.calls.Load() != 0 {
		t.Fatal("local commands dispatched provider")
	}
}
