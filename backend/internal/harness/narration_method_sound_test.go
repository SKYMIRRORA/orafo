package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/transcription"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

type narrationSentenceASR struct {
	calls int
	t     *testing.T
}

func (p *narrationSentenceASR) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (p *narrationSentenceASR) Transcribe(ctx context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls++
	if in.DurationMillis != 41 || len(in.Data) < 1300 {
		p.t.Fatal("ASR did not receive exact complete milliseconds of actual sentence", in.DurationMillis, len(in.Data))
	}
	return gateway.Transcript{ProviderRequestID: "synthetic-two-aligned-parts", Duration: 0.041, Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0.001, End: 0.020, Speaker: "voice-a", Text: "清晨"}, {ID: 1, Start: 0.022, End: 0.040, Speaker: "voice-a", Text: "开门"}}}, nil
}
func TestNarrationSoundPGPerSentenceOriginalASRRetainsManyToOneMapping(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	f.a.Sink = func(c context.Context, r Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := files.RegisterOperationInBranchWithProvenance(c, data.Principal{WorkspaceID: r.Scope.WorkspaceID, UserID: r.Scope.ActorID, Role: f.p.Role}, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(c context.Context, s Scope, id string) ([]byte, error) {
		path, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	req := narrationSoundRequest(t, f, v, 0)
	v, p, proof := narrationRunSound(t, f, v, req)
	digest, e := domain.NarrationAudioCandidateDigestV1(*proof.Candidate)
	if e != nil {
		t.Fatal(e)
	}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-adopt", Accept: &domain.NarrationAudioAcceptanceV1{OperationID: p.OperationID, SegmentID: req.Segment.SegmentID, TakeID: proof.Candidate.TakeID, CandidateDigest: digest, Listened: true}})
	original := marshal(v.Workspace.Text)
	v, receipt := narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "sentence-transcribe", Alignment: &domain.NarrationAlignmentSelectionV1{OperationID: p.OperationID, SegmentID: req.Segment.SegmentID, TakeID: proof.Candidate.TakeID, CandidateDigest: digest}})
	if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET title='已改标题但固定声音未变',revision=revision+1 WHERE id=$1`, v.Plan.OutputEntityID); e != nil {
		t.Fatal(e)
	}
	provider := &narrationSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	for i := 0; i < 2; i++ {
		if e = worker.Execute(ctx, receipt.Result.CommandID); e != nil {
			t.Fatal(e)
		}
	}
	var jobState, reason string
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,COALESCE(error_message,'') FROM transcription_jobs WHERE id=$1`, receipt.Result.CommandID).Scan(&jobState, &reason); e != nil || jobState != "ready" {
		t.Fatal(jobState, reason, e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	next, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(next.Workspace.Alignments) != 1 || !bytes.Equal(original, marshal(next.Workspace.Text)) || next.Workspace.OriginalTranscript != nil {
		t.Fatal("alignment overwrote manuscript or absent", next.Workspace, e)
	}
	a := next.Workspace.Alignments[0]
	if a.SentenceID != req.Segment.SegmentID || a.Transcript.ID != receipt.Result.CommandID || a.Transcript.Source.TakeID != proof.Candidate.TakeID || len(a.Transcript.Document.Segments) != 2 {
		t.Fatal(a)
	}
	for _, part := range a.Transcript.Document.Segments {
		if part.ID == a.SentenceID || part.Alignment != "provider" {
			t.Fatal("invented same-domain ID or human confirmation", part)
		}
	}

	originalASR := marshal(next.Workspace.Alignments)
	oldRevision := a.Transcript.Revision
	patches := []domain.TranscriptSegmentPatch{}
	for _, part := range a.Transcript.Document.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: part.ID, ConfirmTiming: true})
	}
	next, corrected := narrationStepApply(t, f, next, domain.NarrationStepOperationV1{Kind: "alignment-correct", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: a.Transcript.ID, Revision: oldRevision}, Patches: patches}})
	if corrected.Result == nil || len(next.CurrentAlignments) != 1 || next.CurrentAlignments[0].Transcript == nil {
		t.Fatal("live corrected document absent")
	}
	current := next.CurrentAlignments[0].Transcript
	for _, part := range current.Document.Segments {
		if part.Alignment != "human_checked" {
			t.Fatal("explicit listening did not use original human confirmation")
		}
	}
	if !bytes.Equal(originalASR, marshal(next.Workspace.Alignments)) {
		t.Fatal("correction rewrote original ASR")
	}
	stale := narrationStepRequest(next, domain.NarrationStepOperationV1{Kind: "alignment-correct", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: a.Transcript.ID, Revision: oldRevision}, Patches: patches}})
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, stale); e == nil {
		t.Fatal("old transcript revision accepted")
	}
	speakers := append([]domain.TranscriptSpeaker{}, current.Document.Speakers...)
	for i := range speakers {
		speakers[i].Confirmed = true
		speakers[i].Label = "已回听旁白"
	}
	next, _ = narrationStepApply(t, f, next, domain.NarrationStepOperationV1{Kind: "alignment-speakers", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: a.Transcript.ID, Revision: current.Revision}, Speakers: speakers}})
	current = next.CurrentAlignments[0].Transcript
	for _, speaker := range current.Document.Speakers {
		if !speaker.Confirmed || speaker.ConfirmedBy != f.p.UserID {
			t.Fatal("speaker confirmation did not retain actor")
		}
	}
	mergedID := domain.ID()
	next, _ = narrationStepApply(t, f, next, domain.NarrationStepOperationV1{Kind: "alignment-resegment", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: current.ID, Revision: current.Revision}, Resegment: &domain.TranscriptResegmentV1{SourceSegmentIDs: []string{current.Document.Segments[0].ID, current.Document.Segments[1].ID}, ConfirmTiming: true, Segments: []domain.TranscriptResegmentSegmentV1{{ID: mergedID, SourceSegmentIDs: []string{current.Document.Segments[0].ID, current.Document.Segments[1].ID}, StartTick: 1, EndTick: 40, Text: "清晨开门", SpeakerID: current.Document.Speakers[0].ID}}}}})
	current = next.CurrentAlignments[0].Transcript
	if len(current.Document.Segments) != 1 || current.Document.Segments[0].ID != mergedID || current.Document.Segments[0].Alignment != "human_checked" || !bytes.Equal(originalASR, marshal(next.Workspace.Alignments)) {
		t.Fatal("manual mapping did not preserve original ASR")
	}
	if provider.calls != 1 || calls.Load() != 1 {
		t.Fatal("provider request repeated", provider.calls, calls.Load())
	}
	var quota int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT asr_milliseconds_spent FROM narration_method_invocations WHERE invocation_id=$1`, v.InvocationID).Scan(&quota); e != nil || quota != 41 {
		t.Fatal("incorrect range budget", quota, e)
	}
}

func narrationRunSound(t *testing.T, f *promptFixture, v NarrationMethodInvocationV1, req NarrationSoundRequestV1) (NarrationMethodInvocationV1, NarrationSoundPreviewV1, NarrationSoundResultV1) {
	t.Helper()
	ctx := context.Background()
	p, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.svc.CreateNarrationSound(ctx, f.scope, CreateNarrationSoundV1{Request: req, ExpectedPreviewDigest: p.Digest}); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		var reason string
		_ = f.s.Pool.QueryRow(ctx, `SELECT reason FROM narration_method_generations WHERE operation_id=$1`, p.OperationID).Scan(&reason)
		t.Fatal(tick, e, reason)
	}
	if e = f.a.Repo.TransitionForTest(ctx, p.RunID); e != nil {
		t.Fatal(e)
	}
	done, e := f.a.ExecuteStep(ctx, StepInput{p.RunID, 1})
	if e != nil || done.Outcome != "completed" {
		t.Fatal(done, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: p.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT result FROM narration_method_generations WHERE operation_id=$1`, p.OperationID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var result NarrationSoundResultV1
	if e = json.Unmarshal(raw, &result); e != nil || (req.Kind == "mix" && result.Mix == nil) || (req.Kind != "mix" && result.Candidate == nil) {
		t.Fatal(string(raw), e)
	}
	next, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return next, p, result
}

func TestNarrationSoundPGExplicitListeningAdoptionThenPauseOnlyActualAssembly(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	originalCount := len(v.Workspace.Text.Sentences)
	originalCandidates := []NarrationAudioCandidateV1{}
	for index := 0; index < originalCount; index++ {
		req := narrationSoundRequest(t, f, v, index)
		var p NarrationSoundPreviewV1
		var proof NarrationSoundResultV1
		v, p, proof = narrationRunSound(t, f, v, req)
		digest, e := domain.NarrationAudioCandidateDigestV1(*proof.Candidate)
		if e != nil {
			t.Fatal(e)
		}
		accept := &domain.NarrationAudioAcceptanceV1{OperationID: p.OperationID, SegmentID: req.Segment.SegmentID, TakeID: proof.Candidate.TakeID, CandidateDigest: digest, Listened: false}
		if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "speech-adopt", Accept: accept})); e == nil {
			t.Fatal("unchecked listening accepted")
		}
		accept.Listened = true
		v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-adopt", Accept: accept})
		originalCandidates = append(originalCandidates, *proof.Candidate)
	}
	// Both the original transcript mapping and adopted sentence bytes stay intact.
	var before []byte
	if e := f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&before); e != nil {
		t.Fatal(e)
	}
	var old domain.SpeechDocument
	if e := json.Unmarshal(before, &old); e != nil {
		t.Fatal(e)
	}
	pause := &domain.NarrationPauseEditV1{SegmentID: old.Segments[0].ID, PauseAfterMS: 500, Confirmed: true}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "pause-edit", Pause: pause})
	var raw []byte
	var docRevision int64
	if e := f.s.Pool.QueryRow(ctx, `SELECT document,revision FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw, &docRevision); e != nil {
		t.Fatal(e)
	}
	var current domain.SpeechDocument
	if e := json.Unmarshal(raw, &current); e != nil {
		t.Fatal(e)
	}
	for i, s := range current.Segments {
		a, b := s, old.Segments[i]
		a.PauseAfterMS = 0
		b.PauseAfterMS = 0
		if !reflect.DeepEqual(a, b) {
			t.Fatal("pause changed text, reading, selected take, or content revision", i)
		}
	}
	if calls.Load() != int32(originalCount) || v.Workspace.Text.Sentences[0].PauseAfterMS != 500 {
		t.Fatal("pause called provider or did not update human draft", calls.Load())
	}
	req := NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "assembly", Generation: 1, Document: domain.NarrationSoundDocumentV1{ID: v.Plan.SpeechDocumentID, Revision: docRevision}, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	_, _, proof := narrationRunSound(t, f, v, req)
	originalSamples := int64(originalCount*1000 + 12000)
	if calls.Load() != int32(originalCount) || proof.AlignedOriginal == nil || proof.AlignedOriginal.Original.Samples != originalSamples || proof.Candidate.Samples != originalSamples+(24-originalSamples%24)%24 || proof.AlignedOriginal.Original.TakeID == proof.Candidate.TakeID {
		t.Fatal("assembly didn't use actual source PCM and exact pause", proof.Candidate, calls.Load())
	}
	assembled, e := f.a.LoadAsset(ctx, f.scope, proof.Candidate.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	pcm, e := decodeSpeechWAV(t, assembled, true)
	if e != nil {
		t.Fatal(e)
	}
	want := []byte{}
	for i := 0; i < originalCount; i++ {
		want = append(want, mediaTestWAV()[44:]...)
		if i == 0 {
			want = append(want, make([]byte, 24000)...)
		}
	}
	originalAudio, e := f.a.LoadAsset(ctx, f.scope, proof.AlignedOriginal.Original.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	originalPCM, e := decodeSpeechWAV(t, originalAudio, true)
	if e != nil || !bytes.Equal(originalPCM, want) || imageHash(originalAudio) != proof.AlignedOriginal.Padding.OriginalSHA256 {
		t.Fatal("raw assembly was not independently retained", e)
	}
	want = append(want, make([]byte, proof.AlignedOriginal.Padding.PaddingSamples*2)...)
	if !bytes.Equal(pcm, want) {
		t.Fatal("entire decoded PCM differed")
	}
	for _, source := range originalCandidates {
		b, e := f.a.LoadAsset(ctx, f.scope, source.AssetID)
		if e != nil || imageHash(b) != source.SHA256 {
			t.Fatal("local assembly changed original", e)
		}
	}
}

func narrationConfiguredSpeech(t *testing.T) (*promptFixture, NarrationMethodInvocationV1) {
	t.Helper()
	f, v := narrationReadingFixture(t)
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "output-create"})
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-initialize"})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: v.Workspace.Text.Speakers[0].ID, Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "voice-create", Voice: &voice})
	segments := []domain.FilmSpeechSegmentEditV1{}
	for _, s := range v.Workspace.Text.Sentences {
		segments = append(segments, domain.FilmSpeechSegmentEditV1{ID: s.ID, Text: s.Text, VoiceVersionID: voice.ID, PauseAfterMS: s.PauseAfterMS})
	}
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-save", Segments: segments})
	f.svc.Repo = f.a.Repo
	return f, v
}
func narrationSoundRequest(t *testing.T, f *promptFixture, v NarrationMethodInvocationV1, index int) NarrationSoundRequestV1 {
	t.Helper()
	var raw []byte
	var rev int64
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT document,revision FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw, &rev); e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	if e := json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	s := doc.Segments[index]
	voice, _ := domain.SpeechVoice(doc, s.VoiceVersionID)
	selection := &SpeechSegmentSelection{DocumentID: v.Plan.SpeechDocumentID, SegmentID: s.ID, ExpectedContentRevision: s.ContentRevision, VoiceVersionID: s.VoiceVersionID}
	if s.Reading != nil {
		selection.ReadingID = s.Reading.ID
	}
	return NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "sentence", Generation: 1, Document: domain.NarrationSoundDocumentV1{ID: v.Plan.SpeechDocumentID, Revision: rev}, Segment: selection, ExpectedAudioDigest: domain.SpeechSegmentDigest(s, voice), Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
}
func narrationSyntheticSpeech(t *testing.T, f *promptFixture, unknown bool) *atomic.Int32 {
	t.Helper()
	var posts atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			if unknown {
				h, ok := w.(http.Hijacker)
				if !ok {
					t.Error("no hijacker")
					return
				}
				c, _, e := h.Hijack()
				if e == nil {
					c.Close()
				}
				return
			}
			json.NewEncoder(w).Encode(domain.Row{"request_id": "synthetic-narration-sound", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/original.wav"}}})
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(mediaTestWAV())
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Speech = gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	f.a.Gateway.DownloadClient = server.Client()
	f.svc.Gateway = f.a.Gateway
	return &posts
}
func TestNarrationSoundPGActualOriginalCreativeCandidateAndFinishReplay(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	req := narrationSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	second, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil || !reflect.DeepEqual(preview, second) || calls.Load() != 0 {
		t.Fatal("preview dispatched or varied", e)
	}
	in := CreateNarrationSoundV1{Request: req, ExpectedPreviewDigest: preview.Digest}
	receipt, e := f.svc.CreateNarrationSound(ctx, f.scope, in)
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	original, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || original.NarrationMethodSound == nil || original.NarrationMethodSound.Digest != preview.Selection.Digest {
		t.Fatal("stored run lost original pin", e)
	}
	for i := 0; i < 3; i++ {
		got, e := f.a.Repo.NarrationSoundReceipt(ctx, f.scope, v.InvocationID, req.MessageID)
		if e != nil || !reflect.DeepEqual(got, receipt) {
			t.Fatal("GET differs", e)
		}
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if e = f.a.Repo.TransitionForTest(ctx, preview.RunID); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{preview.RunID, 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: preview.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	var state string
	var raw, before []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,result,to_jsonb(g) FROM narration_method_generations g WHERE operation_id=$1`, preview.OperationID).Scan(&state, &raw, &before); e != nil || state != "delivered" {
		t.Fatal(state, e)
	}
	var proof NarrationSoundResultV1
	if e = json.Unmarshal(raw, &proof); e != nil || proof.Candidate == nil || proof.Candidate.Samples != 1000 || proof.Candidate.PCMSHA256 != imageHash(mediaTestWAV()[44:]) {
		t.Fatal("not actual complete PCM proof", string(raw), e)
	}
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, proof.Candidate.TakeID).Scan(&selected); e != nil || selected {
		t.Fatal("candidate automatically adopted", e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(g) FROM narration_method_generations g WHERE operation_id=$1`, preview.OperationID).Scan(&raw); e != nil || string(before) != string(raw) {
		t.Fatal("late completion rewrote actual candidate", e)
	}
	again, e := f.a.ExecuteStep(ctx, StepInput{preview.RunID, 1})
	if e != nil || len(again.Result.ArtifactRefs) != 1 || calls.Load() != 1 {
		t.Fatal("original replay dispatched provider", again, e, calls.Load())
	}
	replay, e := f.svc.CreateNarrationSound(ctx, f.scope, in)
	if e != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatal("same identity changed receipt", e)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT tts_spent FROM narration_method_invocations WHERE invocation_id=$1`, v.InvocationID).Scan(&n); e != nil || n != 1 {
		t.Fatal("double charge", n, e)
	}
}
func TestNarrationSoundPGConcurrentAdmissionAndChangedSourceReject(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	req := narrationSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	in := CreateNarrationSoundV1{Request: req, ExpectedPreviewDigest: preview.Digest}
	var wg sync.WaitGroup
	results := make([]NarrationSoundReceiptV1, 6)
	errs := make([]error, 6)
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = f.svc.CreateNarrationSound(ctx, f.scope, in) }(i)
	}
	wg.Wait()
	for i := range results {
		if errs[i] != nil || results[i].State != "applied" || !reflect.DeepEqual(results[0], results[i]) {
			t.Fatal(i, errs[i])
		}
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM narration_method_generations WHERE invocation_id=$1`, v.InvocationID).Scan(&n); e != nil || n != 1 || calls.Load() != 0 {
		t.Fatal(n, e)
	}
	changed := in
	changed.Request.MessageID = domain.ID()
	changed.Request.SessionID = domain.ID()
	rejected, e := f.svc.CreateNarrationSound(ctx, f.scope, changed)
	if e != nil || rejected.State != "rejected" {
		t.Fatal("stale revision not retained", rejected, e)
	}
	got, e := f.a.Repo.NarrationSoundReceipt(ctx, f.scope, v.InvocationID, changed.Request.MessageID)
	if e != nil || !reflect.DeepEqual(got, rejected) {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	run.ID = domain.ID()
	if e = f.a.Repo.Create(ctx, run); e == nil {
		t.Fatal("ordinary run admitted domain input")
	}
}
func TestNarrationSoundPGUnknownOriginalRequestNeverResent(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, true)
	ctx := context.Background()
	req := narrationSoundRequest(t, f, v, 0)
	p, e := f.svc.PreviewNarrationSound(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.svc.CreateNarrationSound(ctx, f.scope, CreateNarrationSoundV1{Request: req, ExpectedPreviewDigest: p.Digest}); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if e = f.a.Repo.TransitionForTest(ctx, p.RunID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		r, e := f.a.ExecuteStep(ctx, StepInput{p.RunID, 1})
		if e != nil || r.Outcome != "unknown_outcome" {
			t.Fatal(r, e)
		}
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	retry := req
	retry.MessageID = domain.ID()
	retry.ExpectedRevision = current.Revision
	retry.Generation = 2
	if _, e = f.svc.PreviewNarrationSound(ctx, f.scope, retry); e == nil {
		t.Fatal("unknown allowed a second request")
	}
	if calls.Load() != 1 {
		t.Fatal("unknown POST repeated", calls.Load())
	}
}
