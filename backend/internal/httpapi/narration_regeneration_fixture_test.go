package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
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
	"orafo/internal/media"
	"orafo/internal/transcription"
	"orafo/internal/workflows"
)

var narrationRegenTexts = []string{"清晨打开书店。", "整理桌上的书。", "迎接今天的读者。", "把桌上的旧书仔细整理好。"}
var narrationRegenDurations = []int64{1000, 1200, 1400, 2100, 2200}

func narrationRegenWAV(ms int64, variation int) []byte {
	b := make([]byte, 44+ms*48)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 24000)
	binary.LittleEndian.PutUint32(b[28:], 48000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(len(b)-44))
	for i := 44; i < len(b); i += 2 {
		binary.LittleEndian.PutUint16(b[i:], uint16(int16(((i+variation*11)%200-100)*71)))
	}
	return b
}

type narrationRegenASR struct {
	calls   atomic.Int32
	mu      sync.Mutex
	sources []domain.Row
}

func (*narrationRegenASR) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (a *narrationRegenASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	a.calls.Add(1)
	index := -1
	for i, ms := range narrationRegenDurations {
		if in.DurationMillis == ms {
			index = i
		}
	}
	if index < 0 || len(in.Data) < 44 || !bytes.HasPrefix(in.Data, []byte("RIFF")) {
		return gateway.Transcript{}, domain.E("synthetic_source_mismatch", "expected complete real normalized WAV")
	}
	if index >= len(narrationRegenTexts) {
		index = len(narrationRegenTexts) - 1
	}
	a.mu.Lock()
	a.sources = append(a.sources, domain.Row{"operationId": in.OperationID, "durationMillis": in.DurationMillis, "submittedWavSHA256": domain.ScriptHash(string(in.Data)), "bytes": len(in.Data)})
	a.mu.Unlock()
	end := float64(in.DurationMillis) / 1000
	return gateway.Transcript{ProviderRequestID: "synthetic-regen-" + in.OperationID, Duration: end, Speakers: 1, Text: narrationRegenTexts[index], Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0, End: end, Speaker: "narrator", Text: narrationRegenTexts[index]}}}, nil
}

type narrationRegenFixture struct {
	t                 *testing.T
	f                 assetSearchHTTPFixture
	ctx               context.Context
	svc               *harness.Service
	gateway           *gateway.Gateway
	acts              *harness.Activities
	tc                client.Client
	w                 worker.Worker
	scope             harness.Scope
	base, root, query string
	invocation        string
	posts             atomic.Int32
	asr               *narrationRegenASR
	picks             domain.NarrationSubtitleSelectionV1
	wireDir           string
	wireSequence      int
}

// The provider and human choices are explicitly synthetic. ProductionTask,
// Creative, ASR workflows, fixed PCM renderers and all HTTP/command writes are
// original implementations. No Run state or business row is fabricated here.
func newNarrationRegenFixture(t *testing.T) *narrationRegenFixture {
	t.Helper()
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" {
		t.Skip("isolated actual Temporal required")
	}
	x := &narrationRegenFixture{t: t, f: newAssetSearchHTTPFixture(t), asr: &narrationRegenASR{}, picks: domain.NarrationSubtitleSelectionV1{Style: domain.DefaultCaptionStyle(), Tracks: []domain.NarrationSubtitleTrackSelectionV1{}}}
	x.picks.Style.FontSizeBP = 480
	var cancel context.CancelFunc
	x.ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	if dir := os.Getenv("ORAFO_NARRATION_REGEN_WIRE"); dir != "" {
		x.wireDir = filepath.Join(dir, t.Name())
		if e := os.MkdirAll(x.wireDir, 0755); e != nil {
			t.Fatal(e)
		}
	}
	ns := "narration-regen-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(x.ctx, &workflowservice.RegisterNamespaceRequest{Namespace: ns, Description: "Explicit synthetic single-sentence regeneration original HTTP workflow", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	x.tc, e = client.DialContext(x.ctx, client.Options{HostPort: address, Namespace: ns})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(x.tc.Close)
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			n := x.posts.Add(1)
			if int(n) > len(narrationRegenDurations) {
				http.Error(w, "unexpected duplicate provider call", 500)
				return
			}
			var body struct {
				Input struct {
					Text string `json:"text"`
				} `json:"input"`
			}
			index := int(n) - 1
			if index >= len(narrationRegenTexts) {
				index = len(narrationRegenTexts) - 1
			}
			expectedText := narrationRegenTexts[index]
			if n == 2 || n == 3 {
				expectedText = "\n" + expectedText
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Input.Text != expectedText {
				http.Error(w, "unexpected submitted sentence text", 400)
				return
			}
			json.NewEncoder(w).Encode(domain.Row{"request_id": fmt.Sprintf("explicit-synthetic-regen-%d", n), "output": domain.Row{"audio": domain.Row{"url": fmt.Sprintf("%s/%d.wav", provider.URL, n)}}})
			return
		}
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".wav"))
		if err != nil || n < 1 || n > len(narrationRegenDurations) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(narrationRegenWAV(narrationRegenDurations[n-1], n))
	}))
	t.Cleanup(provider.Close)
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: provider.URL, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}, ASR: gateway.Channel{Endpoint: provider.URL, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: provider.Client(), DownloadClient: provider.Client()}
	x.gateway = g
	x.scope = harness.Scope{WorkspaceID: x.f.actor.WorkspaceID, ProjectID: x.f.project.ID, BranchID: x.f.project.BranchID, ActorID: x.f.actor.UserID}
	x.svc = harness.NewService(x.f.store.Pool, x.tc, g)
	x.f.api.DomainMethods = x.svc
	x.svc.Repo.NarrationAssets = x.f.api.Assets
	x.svc.Repo.NarrationAudioVerifier = media.NarrationSourceVerifier(x.f.api.Assets)
	x.acts = &harness.Activities{Repo: x.svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	x.acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return x.f.store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	x.acts.Sink = func(c context.Context, r harness.Run, op string, a gateway.Artifact) (string, error) {
		_, take, e := x.f.api.Assets.RegisterOperationInBranchWithProvenance(c, x.f.actor, x.scope.ProjectID, x.scope.BranchID, r.Scope.ObjectIDs[0], op, a.Name, a.MIME, bytes.NewReader(a.Data), domain.Row(a.Provenance))
		return "take:" + take.ID, e
	}
	x.acts.LoadAsset = func(c context.Context, _ harness.Scope, id string) ([]byte, error) {
		p, e := x.f.api.Assets.Resolve(c, x.f.actor, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	}
	x.svc.SetAssetLoader(x.acts.LoadAsset)
	x.startWorker()
	t.Cleanup(func() {
		if x.w != nil {
			x.w.Stop()
		}
	})
	aw := worker.New(x.tc, transcription.TaskQueue, worker.Options{WorkerStopTimeout: time.Second})
	transcription.Register(aw, x.f.store, x.f.api.Assets, x.asr)
	if e = aw.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(aw.Stop)
	install, ref := domain.ID(), "orafo.narration-caption@1.0.0"
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := x.svc.Repo.MethodInstallPreview(x.ctx, x.scope, kind, install, ref, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = x.svc.Repo.ExecuteMethodInstall(x.ctx, x.scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: x.scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: x.scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: strings.Join(narrationRegenTexts[:3], "\n")}}, OutputMode: "dub", OutputTitle: "明确合成三句重做验证", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 6, MaxCommands: 100, MaxDurationSeconds: 900}, MaxConcurrent: 1}
	x.invocation = in.InvocationID
	x.base = "/api/v1/projects/" + x.scope.ProjectID + "/narration-method/"
	x.root = x.base + "invocations/" + in.InvocationID
	x.query = "?branchId=" + x.scope.BranchID
	var p harness.NarrationMethodPreviewV1
	x.call("POST", x.base+"preview", in, &p)
	var admitted harness.NarrationMethodAdmissionV1
	x.call("POST", x.base+"invocations", harness.CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, &admitted)
	if e = x.svc.ProductionDispatchOnce(x.ctx); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { x.tc.CancelWorkflow(context.Background(), "orafo-plan-"+in.InvocationID, "") })
	v := x.read()
	draft := *v.Workspace.Text
	if len(draft.Sentences) != 3 {
		t.Fatalf("expected three actual manuscript sentences, got %d", len(draft.Sentences))
	}
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
		draft.Sentences[i].PauseAfterMS = 200
	}
	for _, kind := range []string{"source-save", "source-confirm"} {
		v = x.read()
		a := harness.NarrationTextActionV1{SchemaVersion: 1, InvocationID: x.invocation, MessageID: domain.ID(), BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: kind}
		if kind == "source-save" {
			a.Draft = &draft
		} else {
			a.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
		}
		var receipt harness.NarrationTextReceiptV1
		x.call("POST", x.base+"text", a, &receipt)
		if receipt.State != "applied" {
			t.Fatal(receipt)
		}
	}
	x.step(domain.NarrationStepOperationV1{Kind: "output-create"})
	x.step(domain.NarrationStepOperationV1{Kind: "speech-initialize"})
	v = x.read()
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: v.Workspace.Text.Speakers[0].ID, Name: "合成测试旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	x.step(domain.NarrationStepOperationV1{Kind: "voice-create", Voice: &voice})
	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, line := range v.Workspace.Text.Sentences {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: line.ID, Text: line.Text, VoiceVersionID: voice.ID, PauseAfterMS: line.PauseAfterMS})
	}
	x.step(domain.NarrationStepOperationV1{Kind: "speech-save", Segments: parts})
	x.save("fixture-boundary", domain.Row{"provider": "explicit-loopback-synthetic", "humanReview": "synthetic transaction choices, not actual listening", "actualTemporalNamespace": ns, "productionWorkflow": "original", "parentSourceManifestSHA256": "068e965b213fe44cc0c25be062645ab6b15e9689c78847923bacfbfb4e5f5bb2"})
	return x
}

func (x *narrationRegenFixture) startWorker() {
	x.w = worker.New(x.tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 4})
	workflows.RegisterProduction(x.w, x.acts)
	x.w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
	x.w.RegisterActivityWithOptions(x.acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	x.w.RegisterActivityWithOptions(x.acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	x.w.RegisterActivityWithOptions(x.acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	if e := x.w.Start(); e != nil {
		x.t.Fatal(e)
	}
}
func (x *narrationRegenFixture) save(name string, value any) {
	x.t.Helper()
	if x.wireDir == "" {
		return
	}
	b, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		x.t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(x.wireDir, name+".json"), b, 0644); e != nil {
		x.t.Fatal(e)
	}
}
func (x *narrationRegenFixture) call(method, url string, body, out any) {
	x.t.Helper()
	r := request(x.f.api, method, url, body, x.f.cookie, x.f.csrf)
	asRow(x.t, r, 200)
	if out != nil {
		if e := json.Unmarshal(r.Body.Bytes(), out); e != nil {
			x.t.Fatal(e)
		}
	}
	x.wireSequence++
	x.save(fmt.Sprintf("http-%04d", x.wireSequence), domain.Row{"method": method, "url": url, "request": body, "status": r.Code, "response": json.RawMessage(r.Body.Bytes())})
}
func (x *narrationRegenFixture) read() harness.NarrationMethodInvocationV1 {
	x.t.Helper()
	var v harness.NarrationMethodInvocationV1
	x.call("GET", x.root+x.query, nil, &v)
	return v
}
func (x *narrationRegenFixture) step(op domain.NarrationStepOperationV1) domain.NarrationStepReceiptV1 {
	x.t.Helper()
	v := x.read()
	r := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: x.invocation, MessageID: domain.ID(), BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Operation: op}
	var p domain.NarrationStepPlanV1
	x.call("POST", x.base+"step-preview", r, &p)
	if len(p.RequiredEditLeases) != 0 {
		x.t.Fatal("unexpected private-method lease", p.RequiredEditLeases)
	}
	var receipt domain.NarrationStepReceiptV1
	x.call("POST", x.base+"steps", domain.NarrationExecuteStepV1{Plan: p}, &receipt)
	if receipt.State != "applied" {
		x.t.Fatal(receipt)
	}
	var original domain.NarrationStepReceiptV1
	x.call("GET", x.root+"/steps/"+r.MessageID+x.query, nil, &original)
	if !reflect.DeepEqual(receipt, original) {
		x.t.Fatal("original step recovery differed")
	}
	return receipt
}
func (x *narrationRegenFixture) wait(accept func(harness.NarrationMethodInvocationV1) bool) harness.NarrationMethodInvocationV1 {
	x.t.Helper()
	for {
		v := x.read()
		if accept(v) {
			return v
		}
		for _, dispatch := range []func(context.Context) error{x.svc.ProductionDispatchOnce, x.svc.DispatchOnce, func(c context.Context) error { return transcription.Dispatch(c, x.f.store, x.tc) }} {
			if e := dispatch(x.ctx); e != nil {
				x.t.Fatal(e)
			}
		}
		select {
		case <-x.ctx.Done():
			x.t.Fatalf("original workflow timeout: %s %+v", v.RunState, v.Generations)
			return v
		case <-time.After(100 * time.Millisecond):
		}
	}
}
func (x *narrationRegenFixture) speech() (domain.SpeechDocument, int64) {
	x.t.Helper()
	v := x.read()
	var raw []byte
	var revision int64
	if e := x.f.store.Pool.QueryRow(x.ctx, `SELECT document,revision FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw, &revision); e != nil {
		x.t.Fatal(e)
	}
	var d domain.SpeechDocument
	if e := json.Unmarshal(raw, &d); e != nil {
		x.t.Fatal(e)
	}
	return d, revision
}
func (x *narrationRegenFixture) sound(kind string, index, generation int, mix *harness.NarrationMixInputV1) (harness.NarrationSoundPreviewV1, harness.NarrationSoundResultV1) {
	x.t.Helper()
	v := x.read()
	d, revision := x.speech()
	r := harness.NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: x.invocation, MessageID: domain.ID(), BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: kind, Generation: generation, Document: domain.NarrationSoundDocumentV1{ID: v.Plan.SpeechDocumentID, Revision: revision}, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 120}, Mix: mix}
	if kind == "sentence" {
		s := d.Segments[index]
		voice, _ := domain.SpeechVoice(d, s.VoiceVersionID)
		r.Segment = &harness.SpeechSegmentSelection{DocumentID: v.Plan.SpeechDocumentID, SegmentID: s.ID, ExpectedContentRevision: s.ContentRevision, VoiceVersionID: s.VoiceVersionID}
		r.ExpectedAudioDigest = domain.SpeechSegmentDigest(s, voice)
		r.Budget.MaxAudio = 1
	}
	var p harness.NarrationSoundPreviewV1
	x.call("POST", x.base+"sound-preview", r, &p)
	in := harness.CreateNarrationSoundV1{Request: r, ExpectedPreviewDigest: p.Digest}
	var receipt harness.NarrationSoundReceiptV1
	x.call("POST", x.base+"sounds", in, &receipt)
	if receipt.State != "applied" {
		x.t.Fatal(receipt)
	}
	v = x.wait(func(v harness.NarrationMethodInvocationV1) bool {
		for _, g := range v.Generations {
			if g.OperationID == p.OperationID {
				if g.State == "failed" || g.State == "cancelled" || g.State == "interrupted" {
					x.save("failed-generation", g)
					x.t.Fatal("original generation ended without delivery", g.State, g.Reason)
				}
				return g.State == "delivered"
			}
		}
		return false
	})
	var proof harness.NarrationSoundResultV1
	for _, g := range v.Generations {
		if g.OperationID == p.OperationID && g.Result != nil {
			proof = *g.Result
		}
	}
	var original harness.NarrationSoundReceiptV1
	x.call("GET", x.root+"/sounds/"+r.MessageID+x.query, nil, &original)
	if !reflect.DeepEqual(receipt, original) {
		x.t.Fatal("sound GET differed")
	}
	before := x.posts.Load()
	x.call("POST", x.base+"sounds", in, &original)
	if !reflect.DeepEqual(receipt, original) || x.posts.Load() != before {
		x.t.Fatal("same operation repeated provider")
	}
	return p, proof
}
func (x *narrationRegenFixture) adopt(index int, p harness.NarrationSoundPreviewV1, proof harness.NarrationSoundResultV1) {
	x.t.Helper()
	if proof.Candidate == nil {
		x.t.Fatal("missing actual candidate")
	}
	d, _ := x.speech()
	digest, e := domain.NarrationAudioCandidateDigestV1(*proof.Candidate)
	if e != nil {
		x.t.Fatal(e)
	}
	x.step(domain.NarrationStepOperationV1{Kind: "speech-adopt", Accept: &domain.NarrationAudioAcceptanceV1{OperationID: p.OperationID, SegmentID: d.Segments[index].ID, TakeID: proof.Candidate.TakeID, CandidateDigest: digest, Listened: true}})
}
func (x *narrationRegenFixture) align(index int, p harness.NarrationSoundPreviewV1, proof harness.NarrationSoundResultV1) domain.NarrationMethodTranscriptSnapshotV1 {
	x.t.Helper()
	d, _ := x.speech()
	id := d.Segments[index].ID
	digest, _ := domain.NarrationAudioCandidateDigestV1(*proof.Candidate)
	receipt := x.step(domain.NarrationStepOperationV1{Kind: "sentence-transcribe", Alignment: &domain.NarrationAlignmentSelectionV1{OperationID: p.OperationID, SegmentID: id, TakeID: proof.Candidate.TakeID, CandidateDigest: digest}})
	v := x.wait(func(v harness.NarrationMethodInvocationV1) bool {
		for _, a := range v.CurrentAlignments {
			if a.Transcript != nil && a.Transcript.ID == receipt.Result.CommandID {
				return true
			}
		}
		return false
	})
	var tr domain.NarrationMethodTranscriptSnapshotV1
	for _, a := range v.CurrentAlignments {
		if a.Transcript != nil && a.Transcript.ID == receipt.Result.CommandID {
			tr = *a.Transcript
		}
	}
	patches := []domain.TranscriptSegmentPatch{}
	for _, s := range tr.Document.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, ConfirmTiming: true})
	}
	x.step(domain.NarrationStepOperationV1{Kind: "alignment-correct", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision}, Patches: patches}})
	speakers := append([]domain.TranscriptSpeaker{}, tr.Document.Speakers...)
	for i := range speakers {
		speakers[i].Confirmed = true
	}
	x.step(domain.NarrationStepOperationV1{Kind: "alignment-speakers", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 1}, Speakers: speakers}})
	pick := domain.NarrationSubtitleTrackSelectionV1{SentenceID: id, Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 2}}
	found := false
	for i := range x.picks.Tracks {
		if x.picks.Tracks[i].SentenceID == id {
			x.picks.Tracks[i] = pick
			found = true
		}
	}
	if !found {
		x.picks.Tracks = append(x.picks.Tracks, pick)
	}
	for _, a := range x.read().CurrentAlignments {
		if a.Transcript != nil && a.Transcript.ID == tr.ID {
			return *a.Transcript
		}
	}
	x.t.Fatal("corrected original alignment absent")
	return tr
}
func (x *narrationRegenFixture) subtitles() domain.NarrationSubtitlePlanV1 {
	x.t.Helper()
	v := x.read()
	r := domain.NarrationSubtitleRequestV1{SchemaVersion: 1, InvocationID: x.invocation, BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Selection: x.picks}
	var plan domain.NarrationSubtitlePlanV1
	x.call("POST", x.base+"subtitles", r, &plan)
	return plan
}
