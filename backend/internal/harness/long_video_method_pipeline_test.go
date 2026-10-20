package harness

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"orafo/internal/transcription"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
)

// Real local media, normalization, original jobs, commands and PostgreSQL are
// exercised. Remote ASR/text responses and author declarations are synthetic.
type longVideoFixture struct {
	f        *promptFixture
	files    *assets.Service
	ctx      context.Context
	input    LongVideoMethodInvocationRequestV1
	proposal domain.LongVideoMethodProposalV1
	calls    *atomic.Int32
}
type longVideoASR struct {
	t     *testing.T
	calls atomic.Int32
}

func (p *longVideoASR) ValidateTranscription(in gateway.TranscriptionInput) error {
	if in.DurationMillis != 4000 || in.MIME != "audio/wav" || len(in.Data) < 128000 || string(in.Data[:4]) != "RIFF" {
		p.t.Errorf("whole original normalization differs: %d %s %d", in.DurationMillis, in.MIME, len(in.Data))
	}
	return nil
}
func (p *longVideoASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.ValidateTranscription(in)
	p.calls.Add(1)
	return gateway.Transcript{Text: "合成连续区间", Duration: 4, Speakers: 1, ProviderRequestID: "synthetic-part", Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0, End: 2, Text: "保留完整条件。", Speaker: "speaker1"}, {ID: 1, Start: 2, End: 4, Text: "在条件内采用结论。", Speaker: "speaker1"}}}, nil
}
func longVideoWire(t *testing.T, label string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, label+".json"), marshal(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func newLongVideoFixture(t *testing.T, counts ...int) longVideoFixture {
	t.Helper()
	count := 1
	if len(counts) > 0 {
		count = counts[0]
	}
	if count < 1 || count > 3 {
		t.Fatal("invalid synthetic short count")
	}
	f := newPromptFixture(t)
	ctx := context.Background()
	entity := domain.ID()
	entityKind := "video"
	name, mime := "synthetic-original.mp4", "video/mp4"
	if true {
		entityKind = "video"
		name, mime = "synthetic-original.mp4", "video/mp4"
	}
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: marshal(domain.Row{"id": entity, "type": entityKind, "title": "合成八秒原录音", "content": "", "x": 0, "y": 0})}
	if _, e := f.s.Execute(ctx, f.p, cmd); e != nil {
		t.Fatal(e)
	}
	wav := make([]byte, 44+8000*48)
	copy(wav, mediaTestWAV()[:44])
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	// Four distinct real PCM regions make a false/shifted cut detectable later.
	for i := 0; i < 8000*24; i++ {
		frequency := float64(330 + (i/(2000*24))*110)
		value := int16(8000 * math.Sin(2*math.Pi*frequency*float64(i)/24000))
		binary.LittleEndian.PutUint16(wav[44+2*i:], uint16(value))
	}
	if true {
		dir := t.TempDir()
		input, output := filepath.Join(dir, "original.wav"), filepath.Join(dir, "original.mp4")
		if e := os.WriteFile(input, wav, 0600); e != nil {
			t.Fatal(e)
		}
		encode := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-v", "error", "-f", "lavfi", "-i", "color=c=0x287c6d:s=320x180:r=25:d=8", "-i", input, "-map", "0:v:0", "-map", "1:a:0", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ar", "24000", "-t", "8", "-movflags", "+faststart", output)
		if out, e := encode.CombinedOutput(); e != nil {
			t.Fatal("actual synthetic video fixture encode", e, string(out))
		}
		var e error
		wav, e = os.ReadFile(output)
		if e != nil {
			t.Fatal(e)
		}
	}
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	asset, take, e := files.RegisterOperationInBranch(ctx, f.p, f.project.ID, f.scope.BranchID, entity, domain.ID(), name, mime, bytes.NewReader(wav))
	if e != nil {
		t.Fatal(e)
	}
	if asset.SHA256 == "" || asset.Size != int64(len(wav)) {
		t.Fatal("physical source asset differs", asset)
	}
	row, e := f.s.Pool.Query(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity)
	if e != nil {
		t.Fatal(e)
	}
	var rev int64
	row.Next()
	if e = row.Scan(&rev); e != nil {
		t.Fatal(e)
	}
	row.Close()

	asr := &longVideoASR{t: t}
	activity := &transcription.Activities{Store: f.s, Assets: files, Gateway: asr, SpoolRoot: t.TempDir()}
	verify := media.LongVideoSourceVerifier(files)
	ctx = data.WithLongVideoMethodMediaVerifier(ctx, verify)
	ids := []string{}
	for part := 0; part < 2; part++ {
		tr := domain.ID()
		ids = append(ids, tr)
		command := domain.Command{SchemaVersion: 1, CommandID: tr, CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "transcript.start", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{entity: rev, take.ID: take.Revision}, Payload: marshal(domain.Row{"entityId": entity, "takeId": take.ID, "startTick": part * 4000, "endTick": (part + 1) * 4000, "language": "zh", "granularity": "sentence"})}
		if _, e = f.s.Execute(ctx, f.p, command); e != nil {
			t.Fatal(e)
		}
		if e = activity.Execute(ctx, tr); e != nil {
			t.Fatal(e)
		}
		if e = activity.Execute(ctx, tr); e != nil || asr.calls.Load() != int32(part+1) {
			t.Fatal("ASR replay dispatched again", e, asr.calls.Load())
		}
		var raw []byte
		if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, tr).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var doc domain.TranscriptDocument
		if e = json.Unmarshal(raw, &doc); e != nil || len(doc.Segments) != 2 {
			t.Fatal(e, doc)
		}
		if doc.Segments[0].StartTick != int64(part*4000) || doc.Segments[1].EndTick != int64((part+1)*4000) {
			t.Fatal("original ASR range was not mapped", doc)
		}
		patches := []domain.TranscriptSegmentPatch{}
		for _, s := range doc.Segments {
			patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, ConfirmTiming: true})
		}
		command.CommandID = domain.ID()
		command.Type = "transcript.correct"
		command.ExpectedRevisions = map[string]int64{tr: 1}
		command.Payload = marshal(domain.Row{"id": tr, "patches": patches, "reason": "合成作者校时命令，不代表真实听感"})
		if _, e = f.s.Execute(ctx, f.p, command); e != nil {
			t.Fatal(e)
		}
		for i := range doc.Speakers {
			doc.Speakers[i].Label = "合成说话人"
			doc.Speakers[i].Confirmed = true
		}
		command.CommandID = domain.ID()
		command.Type = "transcript.speakers"
		command.ExpectedRevisions = map[string]int64{tr: 2}
		command.Payload = marshal(domain.Row{"id": tr, "speakers": doc.Speakers, "reason": "合成身份核对"})
		if _, e = f.s.Execute(ctx, f.p, command); e != nil {
			t.Fatal(e)
		}
	}
	f.a.Repo.LongVideoMediaVerifier = verify
	f.svc.Repo.LongVideoMediaVerifier = verify
	if _, e = f.s.PreviewLongVideoMethodSource(ctx, f.p, f.project.ID, domain.LongVideoMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.scope.BranchID, TranscriptIDs: ids[:1]}); e == nil {
		t.Fatal("incomplete source accepted")
	}
	actual, e := f.s.PreviewLongVideoMethodSource(ctx, f.p, f.project.ID, domain.LongVideoMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.scope.BranchID, TranscriptIDs: ids})
	if e != nil {
		t.Fatal(e)
	}
	if len(actual.Parts) != 2 || actual.Media.DurationTick != 8000 || actual.Proof.Width != 320 || actual.Proof.Height != 180 || actual.Proof.SHA256 != asset.SHA256 {
		t.Fatal("actual physical source proof differs", actual)
	}
	for _, p := range actual.Parts {
		if p.Selection.Revision != 3 || p.OriginalDocument.Segments[0].Alignment != "provider" || p.OriginalDocument.Speakers[0].Confirmed {
			t.Fatal("original ASR replaced", p)
		}
	}
	longVideoWire(t, "actual-source", actual)
	entries := []domain.LongVideoMethodEntryV1{}
	for _, i := range []int{0, 2, 3} {
		s := actual.Document.Segments[i]
		entries = append(entries, domain.LongVideoMethodEntryV1{Key: fmt.Sprintf("e%d", len(entries)+1), SegmentID: s.ID, SourceStartTick: s.StartTick, SourceEndTick: s.EndTick, CaptionText: s.Text, Reason: "保留完整边界和结论"})
	}
	proposal := domain.LongVideoMethodProposalV1{SchemaVersion: 1, Title: "合成短片", Shorts: []domain.LongVideoMethodShortV1{{Key: "s1", Title: "完整条件", Hook: "先明确条件", Reason: "包含适用条件与结论", Entries: entries, Variants: []domain.LongVideoMethodVariantV1{{Format: "vertical", Visual: domain.DefaultClipVisual()}, {Format: "horizontal", Visual: domain.DefaultClipVisual()}}, CoverSourceTick: 4500, CoverTitle: "条件与结论", BRollSuggestions: []string{"建议补拍现场资料；尚未插入"}}}}
	for i := 1; i < count; i++ {
		var short domain.LongVideoMethodShortV1
		if e = json.Unmarshal(marshal(proposal.Shorts[0]), &short); e != nil {
			t.Fatal(e)
		}
		short.Key = fmt.Sprintf("s%d", i+1)
		short.Title = fmt.Sprintf("合成独立主题 %d", i+1)
		proposal.Shorts = append(proposal.Shorts, short)
	}
	calls := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
			Max      int               `json:"max_completion_tokens"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if len(body.Messages) != 3 || len(body.Tools) != 1 || body.Max != 4096 {
			t.Error("unexpected admitted provider request", body.Max)
		}
		longVideoWire(t, "loopback-request", body)
		call := gateway.ToolCall{ID: "synthetic-short-call", Type: "function"}
		call.Function.Name = longVideoMethodTool
		call.Function.Arguments = string(marshal(proposal))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 14, "completion_tokens": 40}})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	f.svc.Gateway = f.a.Gateway
	installed := methodEnabled(t, f, builtinLongVideoStructureV1())
	input := LongVideoMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: domain.LongVideoMethodRefV1, MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.LongVideoMethodInputV1{Source: actual.Selection, Goal: "合成完整原语境技术验收", TargetAudience: "技术验收者", Count: count, MinDurationTick: 5000, MaxDurationTick: 6000, Formats: []string{"vertical", "horizontal"}, ProtectedRanges: []domain.LongVideoMethodProtectedRangeV1{{ID: domain.ID(), StartTick: 4000, EndTick: 8000, Reason: "条件与结论不得截断"}}, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}}
	return longVideoFixture{f, files, ctx, input, proposal, calls}
}
func longVideoCurrent(t *testing.T, v longVideoFixture) data.LongVideoMethodRecordV1 {
	t.Helper()
	r, e := v.f.s.LongVideoMethodState(v.ctx, v.f.p, v.f.project.ID, v.input.BranchID, v.input.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func longVideoAction(r data.LongVideoMethodRecordV1, kind string) domain.LongVideoMethodActionV1 {
	return domain.LongVideoMethodActionV1{SchemaVersion: 1, InvocationID: r.InvocationID, BranchID: r.Scope.BranchID, MessageID: domain.ID(), Kind: kind, ExpectedRevision: r.Revision, DraftRevision: r.DraftRevision, DraftDigest: r.DraftDigest}
}
func longVideoAdoptFixture(t *testing.T, v longVideoFixture) data.LongVideoMethodAdoptionPlanV1 {
	t.Helper()
	f, ctx := v.f, v.ctx
	p, e := f.a.Repo.PreviewLongVideoMethodInvocation(ctx, f.scope, v.input, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	req := CreateLongVideoMethodInvocationV1{Request: v.input, ExpectedPreviewDigest: p.Digest}
	longVideoWire(t, "invocation-request", v.input)
	longVideoWire(t, "preview", p)
	longVideoWire(t, "admission-request", req)
	admission, e := f.a.Repo.CreateLongVideoMethodInvocation(ctx, f.scope, req, f.a.Gateway)
	if e != nil || admission.State != "accepted" {
		t.Fatal(e, admission)
	}
	replay, e := f.a.Repo.CreateLongVideoMethodInvocation(ctx, f.scope, req, f.a.Gateway)
	if e != nil || !reflect.DeepEqual(admission, replay) || v.calls.Load() != 0 {
		t.Fatal("admission recovery differs", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || result.Result.Outcome != "long_video_recut_candidate" {
		t.Fatal(e, result)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil || v.calls.Load() != 1 {
		t.Fatal("attempt repeated provider", e, v.calls.Load())
	}
	r := longVideoCurrent(t, v)
	if r.Draft != nil || r.ReviewedDigest != "" {
		t.Fatal("model approved itself")
	}
	longVideoWire(t, "candidate-state", r)
	a := longVideoAction(r, "save")
	a.Origin = "model-candidate"
	a.Draft = &v.proposal
	receipt, e := f.s.LongVideoMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	longVideoWire(t, "save-request", a)
	longVideoWire(t, "save-receipt", receipt)
	r = longVideoCurrent(t, v)
	longVideoWire(t, "saved-state", r)
	if _, e = f.s.PreviewLongVideoMethodAdoption(ctx, f.p, f.project.ID, longVideoAction(r, "adopt")); e == nil {
		t.Fatal("save alone authorized adoption")
	}
	a = longVideoAction(r, "review")
	a.Review = &domain.LongVideoMethodReviewV1{SourceDigest: r.DraftPreview.SourceDigest, PreviewDigest: r.DraftPreview.Digest, AcknowledgedDiagnosticIDs: r.DraftPreview.DiagnosticIDs, CutListeningConfirmed: true, ContextConfirmed: true}
	receipt, e = f.s.LongVideoMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	longVideoWire(t, "review-request", a)
	longVideoWire(t, "review-receipt", receipt)
	r = longVideoCurrent(t, v)
	longVideoWire(t, "reviewed-state", r)
	plan, e := f.s.PreviewLongVideoMethodAdoption(ctx, f.p, f.project.ID, longVideoAction(r, "adopt"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Execute(ctx, f.p, plan.LongVideo.Command); e == nil {
		t.Fatal("generic command bypass")
	}
	adopted, e := f.s.AdoptLongVideoMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || adopted.State != "applied" || adopted.Result == nil {
		t.Fatal(e, adopted)
	}
	again, e := f.s.AdoptLongVideoMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(adopted, again) {
		t.Fatal("adoption replay differs", e)
	}
	full, e := f.s.CommandReceipt(ctx, f.p, f.project.ID, v.input.BranchID, adopted.Result.CommandID)
	if e != nil || full.State != "accepted" || full.RequestHash != data.Hash(full.CanonicalRequest) || !reflect.DeepEqual(full.Result, adopted.Result) {
		t.Fatal("original command receipt differs", e)
	}
	longVideoWire(t, "admission", admission)
	longVideoWire(t, "plan", plan)
	longVideoWire(t, "adoption", adopted)
	longVideoWire(t, "command", full)
	return plan
}
func TestLongVideoPGOriginalASRIndependentVariantsImportAndEdit(t *testing.T) {
	v := newLongVideoFixture(t)
	f, ctx := v.f, v.ctx
	before, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	plan := longVideoAdoptFixture(t, v)
	after, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before.Entities, after.Entities) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(before.Transcripts, after.Transcripts) || !reflect.DeepEqual(before.Clips, after.Clips) || !reflect.DeepEqual(before.Captions, after.Captions) {
		t.Fatal("original source branch changed")
	}
	if len(plan.LongVideo.Outputs) != 2 {
		t.Fatal("missing independent variants")
	}
	seen := map[string]bool{}
	for _, out := range plan.LongVideo.Outputs {
		if out.BranchID == f.scope.BranchID || seen[out.BranchID] || out.DurationTick != 6000 || len(out.UsageIDs) != 3 || len(out.CaptionIDs) != 3 {
			t.Fatal("invalid independent branch", out)
		}
		seen[out.BranchID] = true
		snap, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, out.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		if len(snap.Clips) != 3 || len(snap.Captions) != 3 || len(snap.Transcripts) != 1 || len(snap.PaperEdits) != 1 {
			t.Fatal("cut graph incomplete")
		}
		if _, e = data.ValidateArchiveGraph(snap); e != nil {
			t.Fatal(e)
		}
		if e = data.ValidateCaptionSources(snap); e != nil {
			t.Fatal(e)
		}
		times := map[int64]int64{0: 0, 2000: 4000, 4000: 6000}
		for _, clip := range snap.Clips {
			if int64(domain.Number(clip, "sourceInTick")) != times[int64(domain.Number(clip, "startTick"))] {
				t.Fatal("actual source interval differs", clip)
			}
		}
		prepared := map[string]domain.Row{}
		for _, asset := range snap.Assets {
			file, e := v.files.Resolve(ctx, f.p, domain.String(asset, "id"))
			if e != nil {
				t.Fatal(e)
			}
			sum, size, e := objectstore.HashFileContext(ctx, file)
			if e != nil || sum != domain.String(asset, "sha256") || size != int64(domain.Number(asset, "size")) {
				t.Fatal("actual asset mismatch", e)
			}
			row, e := f.s.Asset(ctx, f.p, domain.String(asset, "id"))
			if e != nil {
				t.Fatal(e)
			}
			prepared[domain.String(asset, "id")] = row
		}
		imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), domain.LongVideoMethodHash(snap), "合成短片源工程回开", snap, prepared, json.RawMessage(`{"syntheticOnly":true,"humanListeningApproved":false}`))
		if e != nil {
			t.Fatal(e)
		}
		reopened, e := f.s.SnapshotBranch(ctx, f.p, imported.Project.ID, imported.Project.BranchID)
		if e != nil || len(reopened.Clips) != 3 || len(reopened.Captions) != 3 || len(reopened.PaperEdits) != 1 {
			t.Fatal("original source import incomplete", e)
		}
		if _, e = data.ValidateArchiveGraph(reopened); e != nil {
			t.Fatal(e)
		}
		if e = data.ValidateCaptionSources(reopened); e != nil {
			t.Fatal(e)
		}
		longVideoWire(t, out.Format+"-source", snap)
		longVideoWire(t, out.Format+"-reopened", reopened)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("structure adoption falsely completed final delivery", e, tick)
	}
}
