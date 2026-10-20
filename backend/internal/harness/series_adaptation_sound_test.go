package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"reflect"
	"sync"
	"testing"
)

func seriesSoundFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1) {
	f, v, _ := seriesSoundFilesFixture(t)
	return f, v
}
func seriesSoundFilesFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1, *assets.Service) {
	t.Helper()
	f, v := seriesSpeechFixture(t)
	return seriesSoundPreparedFixture(t, f, v)
}
func seriesSoundPreparedFixture(t *testing.T, f *promptFixture, v SeriesAdaptationInvocationV1) (*promptFixture, SeriesAdaptationInvocationV1, *assets.Service) {
	t.Helper()
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "output-create"})
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "initialize"})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.SeriesSpeechRoleIDV1(v.InvocationID, v.Variants[0].Key), Name: "本版明确声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "voice-create", Voice: &voice})
	segments := []domain.FilmSpeechSegmentEditV1{}
	for _, u := range v.Variants[0].Draft.TargetText {
		segments = append(segments, domain.FilmSpeechSegmentEditV1{ID: u.ID, Text: u.Text, VoiceVersionID: voice.ID, PauseAfterMS: 200})
	}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "save", Segments: segments})
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	f.a.Sink = func(c context.Context, r Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := files.RegisterOperationInBranchWithProvenance(c, data.Principal{WorkspaceID: r.Scope.WorkspaceID, UserID: r.Scope.ActorID, Role: f.p.Role}, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(c context.Context, s Scope, id string) ([]byte, error) {
		file, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(file)
	}
	f.svc.Repo = f.a.Repo
	f.a.SeriesLocal = &SeriesLocal{Repo: f.a.Repo}
	return f, v, files
}
func seriesSoundRequest(t *testing.T, f *promptFixture, v SeriesAdaptationInvocationV1, index int) SeriesSoundRequestV1 {
	t.Helper()
	var raw []byte
	var revision int64
	id := domain.SeriesSpeechDocumentIDV1(v.InvocationID, v.Variants[0].Key)
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT document,revision FROM speech_documents WHERE id=$1`, id).Scan(&raw, &revision); e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	if e := json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	segment := doc.Segments[index]
	voice, _ := domain.SpeechVoice(doc, segment.VoiceVersionID)
	selection := SpeechSegmentSelection{DocumentID: id, SegmentID: segment.ID, ExpectedContentRevision: segment.ContentRevision, VoiceVersionID: voice.ID}
	if segment.Reading != nil {
		selection.ReadingID = segment.Reading.ID
	}
	return SeriesSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, SessionID: domain.ID(), ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, MasterDigest: v.Plan.MasterDigest, ExpectedPlanDigest: v.Variants[0].Check.PlanDigest, DocumentRevision: revision, Segment: selection, ExpectedAudioDigest: domain.SpeechSegmentDigest(segment, voice), Generation: 1, MaxAudioMilliseconds: 4000, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
}

func TestSeriesSoundPGOriginalRunActualPCMFullReceiptAndVariantIsolation(t *testing.T) {
	f, v := seriesSoundFixture(t)
	posts := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	master, other := marshal(v.Plan.Master), marshal(v.Variants[1])
	req := seriesSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewSeriesSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	second, e := f.svc.PreviewSeriesSound(ctx, f.scope, req)
	if e != nil || !reflect.DeepEqual(preview, second) || posts.Load() != 0 {
		t.Fatal("preview dispatched or changed", e)
	}
	in := CreateSeriesSoundV1{Preview: preview}
	var wg sync.WaitGroup
	values, errs := make([]SeriesSoundReceiptV1, 4), make([]error, 4)
	for i := range values {
		wg.Add(1)
		go func(i int) { defer wg.Done(); values[i], errs[i] = f.svc.CreateSeriesSound(ctx, f.scope, in) }(i)
	}
	wg.Wait()
	get, e := f.a.Repo.SeriesSoundReceipt(ctx, f.scope, v.InvocationID, req.OperationID)
	if e != nil || get.State != "applied" {
		t.Fatal(get, e)
	}
	for i := range values {
		if errs[i] != nil || !reflect.DeepEqual(get, values[i]) {
			t.Fatal("same original changed", i, errs[i])
		}
	}
	seriesSpeechWire(t, "sound-preview", preview)
	seriesSpeechWire(t, "sound-applied", get)
	run, e := f.a.Repo.Get(ctx, get.RunID)
	if e != nil || !reflect.DeepEqual(run.SeriesSound, &preview) {
		t.Fatal("original pin not retained", e)
	}
	seriesControlTest(t, f, v.InvocationID, "pause", "")
	paused, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(paused.Dispatch) != 0 || posts.Load() != 0 {
		t.Fatal("paused sentence dispatched", paused, e)
	}
	seriesControlTest(t, f, v.InvocationID, "resume", "")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != get.RunID || tick.Dispatch[0].ExecutionKind != "creative-run" {
		t.Fatal(tick, e)
	}
	d := tick.Dispatch[0]
	done, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || done.Outcome != "completed" {
		t.Fatal(done, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	next, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(next.SoundGenerations) != 1 {
		t.Fatal(next, e)
	}
	g := next.SoundGenerations[0]
	if g.State != "delivered" || g.Result == nil || g.Result.Candidate == nil {
		t.Fatal("no verified candidate", g)
	}
	proof := *g.Result.Candidate
	if proof.Samples != 1000 || proof.PCMSHA256 != imageHash(mediaTestWAV()[44:]) {
		t.Fatal("not full original PCM", proof)
	}
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, proof.TakeID).Scan(&selected); e != nil || selected {
		t.Fatal("candidate was auto adopted", selected, e)
	}
	if !bytes.Equal(master, marshal(next.Plan.Master)) || !bytes.Equal(other, marshal(next.Variants[1])) || posts.Load() != 1 || next.Usage.SpeechRequests != 1 || next.Usage.SpeechMilliseconds != req.MaxAudioMilliseconds || next.Usage.OutputTokens != 0 {
		t.Fatal("original/other variant/budget changed", next.Usage, posts.Load())
	}
	before := marshal(next)
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, d); e != nil {
		t.Fatal(e)
	}
	next, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || !bytes.Equal(before, marshal(next)) {
		t.Fatal("late callbacks changed result", e)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil || posts.Load() != 1 {
		t.Fatal("original speech repeated", e)
	}
	got, e := f.a.Repo.SeriesSoundReceipt(ctx, f.scope, v.InvocationID, req.OperationID)
	if e != nil || !reflect.DeepEqual(got, get) {
		t.Fatal("recovery changed original receipt", e)
	}
	seriesSpeechWire(t, "sound-projection", next)
	digest, e := proof.Digest()
	if e != nil {
		t.Fatal(e)
	}
	accept := &domain.SeriesAudioAcceptanceV1{OperationID: req.OperationID, SegmentID: req.Segment.SegmentID, TakeID: proof.TakeID, CandidateDigest: digest, Listened: false}
	if _, e = f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, seriesSpeechRequest(next, domain.SeriesSpeechOperationV1{Kind: "adopt", Accept: accept})); e == nil {
		t.Fatal("unconfirmed listening adopted")
	}
	accept.Listened = true
	next, adoption := seriesSpeechApplyTest(t, f, next, domain.SeriesSpeechOperationV1{Kind: "adopt", Accept: accept})
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, req.Segment.DocumentID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	if json.Unmarshal(raw, &doc) != nil || doc.Segments[0].SelectedTakeID != proof.TakeID || doc.Segments[1].SelectedTakeID != "" || posts.Load() != 1 || !bytes.Equal(other, marshal(next.Variants[1])) {
		t.Fatal("adoption affected another sentence/variant", doc)
	}
	if adoption.Result == nil || len(adoption.Result.Changes) != 1 || adoption.Result.Changes[0].ResourceType != "speechDocument" {
		t.Fatal("adoption changed wrong resources", adoption)
	}
}

func TestSeriesSoundPGUnknownOriginalGETBlocksSameSentenceRedoAndEnding(t *testing.T) {
	f, v := seriesSoundFixture(t)
	posts := narrationSyntheticSpeech(t, f, true)
	ctx := context.Background()
	req := seriesSoundRequest(t, f, v, 0)
	p, e := f.svc.PreviewSeriesSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.svc.CreateSeriesSound(ctx, f.scope, CreateSeriesSoundV1{Preview: p})
	if e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	done, e := f.a.ExecuteStep(ctx, StepInput{RunID: receipt.RunID, Step: 1})
	if e != nil || done.Outcome != "unknown_outcome" {
		t.Fatal(done, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: receipt.RunID, State: WaitingExternal}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(v.SoundGenerations) != 1 || v.SoundGenerations[0].State != "unknown" || v.SoundGenerations[0].Result.Candidate != nil {
		t.Fatal(v.SoundGenerations, e)
	}
	for i := 0; i < 3; i++ {
		got, e := f.a.Repo.SeriesSoundReceipt(ctx, f.scope, v.InvocationID, req.OperationID)
		if e != nil || !reflect.DeepEqual(got, receipt) {
			t.Fatal(e)
		}
	}
	retry := seriesSoundRequest(t, f, v, 0)
	retry.Generation = 2
	if _, e = f.svc.PreviewSeriesSound(ctx, f.scope, retry); e == nil {
		t.Fatal("unknown original permitted new generation")
	}
	if posts.Load() != 1 {
		t.Fatal("GET repeated speech", posts.Load())
	}
	seriesControlTest(t, f, v.InvocationID, "end", "")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	ending, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || ending.Done || len(ending.Dispatch) != 0 {
		t.Fatal("ending erased unknown after downgrade", ending, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.Control != "ending" || v.SoundGenerations[0].State != "unknown" || posts.Load() != 1 {
		t.Fatal("unknown changed after end", e)
	}
	seriesSpeechWire(t, "sound-unknown", v)
}
