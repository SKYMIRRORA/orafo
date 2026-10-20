package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/transcription"
	"orafo/internal/workflows"
)

type narrationLiveASR struct{ calls atomic.Int32 }

func (*narrationLiveASR) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (p *narrationLiveASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls.Add(1)
	if in.DurationMillis != 1000 {
		return gateway.Transcript{}, domain.E("synthetic_bad_source", "expected actual complete 1000ms WAV")
	}
	return gateway.Transcript{ProviderRequestID: "explicit-synthetic-narration-asr", Duration: 1, Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0, End: 1, Speaker: "speaker-1", Text: "清晨开门。"}}}, nil
}

// Actual private PG + Temporal + original workflows + loopback TTS. No model
// credentials are read. Human choices here are transaction fixtures, not a
// claim that a real voice or caption has been reviewed by the user.
func TestNarrationMethodLiveOriginalCreativeAndASRPauseRestart(t *testing.T) {
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" {
		t.Skip("isolated actual Temporal required")
	}
	f := newAssetSearchHTTPFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	ns := "narration-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: ns, Description: "Synthetic narration original workflow regression", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address, Namespace: ns})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	var posts atomic.Int32
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	wav := make([]byte, 44+48000)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 24000)
	binary.LittleEndian.PutUint32(wav[28:], 48000)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], 48000)
	for i := 44; i < len(wav); i += 2 {
		binary.LittleEndian.PutUint16(wav[i:], uint16((i%200)*13))
	}
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			select {
			case entered <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			json.NewEncoder(w).Encode(domain.Row{"request_id": "synthetic-narration-live", "output": domain.Row{"audio": domain.Row{"url": provider.URL + "/source.wav"}}})
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(wav)
	}))
	defer provider.Close()
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: provider.URL, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}, ASR: gateway.Channel{Endpoint: provider.URL, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: provider.Client(), DownloadClient: provider.Client()}
	svc := harness.NewService(f.store.Pool, tc, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	acts := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return f.store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	acts.Sink = func(c context.Context, r harness.Run, op string, a gateway.Artifact) (string, error) {
		_, take, e := f.api.Assets.RegisterOperationInBranchWithProvenance(c, f.actor, scope.ProjectID, scope.BranchID, r.Scope.ObjectIDs[0], op, a.Name, a.MIME, bytes.NewReader(a.Data), domain.Row(a.Provenance))
		return "take:" + take.ID, e
	}
	acts.LoadAsset = func(c context.Context, _ harness.Scope, id string) ([]byte, error) {
		p, e := f.api.Assets.Resolve(c, f.actor, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	}
	svc.SetAssetLoader(acts.LoadAsset)
	start := func() worker.Worker {
		w := worker.New(tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 4})
		workflows.RegisterProduction(w, acts)
		w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
		w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		if e := w.Start(); e != nil {
			t.Fatal(e)
		}
		return w
	}
	w := start()
	defer func() {
		if w != nil {
			w.Stop()
		}
	}()
	asr := &narrationLiveASR{}
	aw := worker.New(tc, transcription.TaskQueue, worker.Options{WorkerStopTimeout: time.Second})
	transcription.Register(aw, f.store, f.api.Assets, asr)
	if e = aw.Start(); e != nil {
		t.Fatal(e)
	}
	defer aw.Stop()
	install := domain.ID()
	ref := "orafo.narration-caption@1.0.0"
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "清晨开门。"}}, OutputMode: "dub", OutputTitle: "合成声音工作流验证", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 3, MaxASROperations: 3, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 40, MaxDurationSeconds: 600}, MaxConcurrent: 1}
	base := "/api/v1/projects/" + scope.ProjectID + "/narration-method/"
	root := base + "invocations/" + in.InvocationID
	query := "?branchId=" + scope.BranchID
	call := func(method, path string, body, out any) {
		t.Helper()
		r := request(f.api, method, path, body, f.cookie, f.csrf)
		asRow(t, r, 200)
		if out != nil {
			if e := json.Unmarshal(r.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
	}
	read := func() harness.NarrationMethodInvocationV1 {
		var v harness.NarrationMethodInvocationV1
		call("GET", root+query, nil, &v)
		return v
	}
	var preview harness.NarrationMethodPreviewV1
	call("POST", base+"preview", in, &preview)
	var admitted harness.NarrationMethodAdmissionV1
	call("POST", base+"invocations", harness.CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, &admitted)
	if e = svc.ProductionDispatchOnce(ctx); e != nil {
		t.Fatal(e)
	}
	defer tc.CancelWorkflow(context.Background(), "orafo-plan-"+in.InvocationID, "")
	control := func(kind string) {
		t.Helper()
		v := read()
		input := harness.NarrationControlV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: kind, Reason: "明确合成测试控制原任务"}
		var r harness.NarrationControlReceiptV1
		call("POST", base+"controls", input, &r)
		if r.State != "applied" {
			t.Fatal(r)
		}
		var got harness.NarrationControlReceiptV1
		call("GET", root+"/controls/"+input.MessageID+query, nil, &got)
		if !bytes.Equal(mustNarrationJSON(r), mustNarrationJSON(got)) {
			t.Fatal("control GET changed")
		}
		if e := svc.ProductionDispatchOnce(ctx); e != nil {
			t.Fatal(e)
		}
	}
	v := read()
	draft := *v.Workspace.Text
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
	}
	textAction := func(kind string) {
		t.Helper()
		v = read()
		a := harness.NarrationTextActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: kind}
		if kind == "source-save" {
			a.Draft = &draft
		} else {
			a.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
		}
		var r harness.NarrationTextReceiptV1
		call("POST", base+"text", a, &r)
		if r.State != "applied" {
			t.Fatal(r)
		}
	}
	textAction("source-save")
	textAction("source-confirm")
	step := func(op domain.NarrationStepOperationV1) domain.NarrationStepReceiptV1 {
		t.Helper()
		v = read()
		r := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Operation: op}
		var p domain.NarrationStepPlanV1
		call("POST", base+"step-preview", r, &p)
		if len(p.RequiredEditLeases) > 0 {
			t.Fatal("fixture unexpectedly requires leases")
		}
		var result domain.NarrationStepReceiptV1
		call("POST", base+"steps", domain.NarrationExecuteStepV1{Plan: p}, &result)
		if result.State != "applied" {
			t.Fatal(result)
		}
		return result
	}
	step(domain.NarrationStepOperationV1{Kind: "output-create"})
	step(domain.NarrationStepOperationV1{Kind: "speech-initialize"})
	v = read()
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: v.Workspace.Text.Speakers[0].ID, Name: "测试旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	step(domain.NarrationStepOperationV1{Kind: "voice-create", Voice: &voice})
	line := v.Workspace.Text.Sentences[0]
	step(domain.NarrationStepOperationV1{Kind: "speech-save", Segments: []domain.FilmSpeechSegmentEditV1{{ID: line.ID, Text: line.Text, VoiceVersionID: voice.ID}}})
	v = read()
	var raw []byte
	var revision int64
	if e = f.store.Pool.QueryRow(ctx, `SELECT document,revision FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw, &revision); e != nil {
		t.Fatal(e)
	}
	var speech domain.SpeechDocument
	if e = json.Unmarshal(raw, &speech); e != nil {
		t.Fatal(e)
	}
	sv, _ := domain.SpeechVoice(speech, voice.ID)
	sound := harness.NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "sentence", Generation: 1, Document: domain.NarrationSoundDocumentV1{ID: v.Plan.SpeechDocumentID, Revision: revision}, Segment: &harness.SpeechSegmentSelection{DocumentID: v.Plan.SpeechDocumentID, SegmentID: line.ID, ExpectedContentRevision: speech.Segments[0].ContentRevision, VoiceVersionID: voice.ID}, ExpectedAudioDigest: domain.SpeechSegmentDigest(speech.Segments[0], sv), Budget: harness.Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 90}}
	var sp harness.NarrationSoundPreviewV1
	call("POST", base+"sound-preview", sound, &sp)
	var sr harness.NarrationSoundReceiptV1
	call("POST", base+"sounds", harness.CreateNarrationSoundV1{Request: sound, ExpectedPreviewDigest: sp.Digest}, &sr)
	if sr.State != "applied" {
		t.Fatal(sr)
	}
	if e = svc.ProductionDispatchOnce(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("TTS was never dispatched")
	}
	control("pause")
	close(release)
	released = true
	wait := func(predicate func(harness.NarrationMethodInvocationV1) bool) harness.NarrationMethodInvocationV1 {
		t.Helper()
		for {
			v := read()
			if predicate(v) {
				return v
			}
			if e := svc.ProductionDispatchOnce(ctx); e != nil {
				t.Fatal(e)
			}
			if e := svc.DispatchOnce(ctx); e != nil {
				t.Fatal(e)
			}
			select {
			case <-ctx.Done():
				t.Fatalf("timeout last parent %s control %s generations %+v", v.RunState, v.Control, v.Generations)
				return v
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	wait(func(v harness.NarrationMethodInvocationV1) bool {
		r, e := svc.Repo.Get(ctx, sp.RunID)
		return e == nil && r.State == harness.Paused
	})
	control("resume")
	v = wait(func(v harness.NarrationMethodInvocationV1) bool {
		return len(v.Generations) == 1 && v.Generations[0].State == "delivered"
	})
	if posts.Load() != 1 || v.Generations[0].RunID != sp.RunID {
		t.Fatal("resume changed identity or repeated TTS")
	}
	candidate := v.Generations[0].Result.Candidate
	digest, _ := domain.NarrationAudioCandidateDigestV1(*candidate)
	step(domain.NarrationStepOperationV1{Kind: "speech-adopt", Accept: &domain.NarrationAudioAcceptanceV1{OperationID: sp.OperationID, SegmentID: line.ID, TakeID: candidate.TakeID, CandidateDigest: digest, Listened: true}})
	w.Stop()
	w = nil
	w = start() // The original persisted candidate survives worker restart.
	alignment := step(domain.NarrationStepOperationV1{Kind: "sentence-transcribe", Alignment: &domain.NarrationAlignmentSelectionV1{OperationID: sp.OperationID, SegmentID: line.ID, TakeID: candidate.TakeID, CandidateDigest: digest}})
	control("pause")
	if e = transcription.Dispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	time.Sleep(2300 * time.Millisecond)
	if asr.calls.Load() != 0 {
		t.Fatal("paused ASR dispatched")
	}
	control("resume")
	v = wait(func(v harness.NarrationMethodInvocationV1) bool { return len(v.Workspace.Alignments) == 1 })
	if asr.calls.Load() != 1 || v.Workspace.Alignments[0].Transcript.ID != alignment.Result.CommandID || posts.Load() != 1 {
		t.Fatal("ASR or TTS identity changed/repeated")
	}
	control("end")
	wait(func(v harness.NarrationMethodInvocationV1) bool { return v.RunState == harness.Cancelled })
	var count int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, sp.RunID).Scan(&count); e != nil || count != 1 {
		t.Fatal("not exactly one original attempt", count, e)
	}
}

func mustNarrationJSON(v any) []byte { b, _ := json.Marshal(v); return b }
