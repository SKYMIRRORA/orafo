package harness

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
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
	"sync"
	"sync/atomic"
	"testing"
)

type interviewFixture struct {
	f        *promptFixture
	files    *assets.Service
	ctx      context.Context
	input    InterviewMethodInvocationRequestV1
	proposal domain.InterviewMethodProposalV1
	calls    *atomic.Int32
}

// Only the remote ASR response is synthetic. The original durable job,
// physical WAV normalizer, complete receipt and author commands are executed.
type interviewMockASR struct {
	t     *testing.T
	calls atomic.Int32
}

func (p *interviewMockASR) ValidateTranscription(in gateway.TranscriptionInput) error {
	if in.DurationMillis != 8000 || len(in.Data) < 256000 || string(in.Data[:4]) != "RIFF" || in.MIME != "audio/wav" || in.Granularity != "sentence" {
		p.t.Errorf("original ASR did not receive the complete normalized source: duration=%d bytes=%d mime=%s", in.DurationMillis, len(in.Data), in.MIME)
	}
	return nil
}
func (p *interviewMockASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls.Add(1)
	p.ValidateTranscription(in)
	d := gateway.Transcript{Text: "合成四句技术转录", Duration: 8, Speakers: 1, ProviderRequestID: "synthetic-asr-complete"}
	for i, text := range []string{"结论仅适用于本次测试。", "这段重复说明可删除。", "条件是先核对原录音。", "在这个条件下可以采用结论。"} {
		d.Segments = append(d.Segments, gateway.TranscriptSegment{ID: i, Start: float64(i * 2), End: float64((i + 1) * 2), Text: text, Speaker: "speaker1"})
	}
	return d, nil
}

func interviewBusinessHashes(t *testing.T, f *promptFixture) map[string]string {
	t.Helper()
	out := comicBusinessHashes(t, f)
	for _, table := range []string{"interview_method_admissions", "interview_method_invocations", "interview_method_actions", "interview_method_audio_actions", "interview_method_audio_reviews", "interview_method_cover_jobs", "interview_method_cover_reviews", "interview_method_packages", "media_exports", "branches", "boards", "timelines", "briefs", "transcripts", "paper_edits", "tracks", "clips", "captions", "entity_revisions", "domain_events", "outbox"} {
		var hash string
		if e := f.s.Pool.QueryRow(context.Background(), `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&hash); e != nil {
			t.Fatal(e)
		}
		out[table] = hash
	}
	return out
}
func interviewTestWire(t *testing.T, label string, v any) {
	t.Helper()
	if out := os.Getenv("ORAFO_INTERVIEW_WIRE"); out != "" {
		dir := filepath.Join(out, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, label+".json"), marshal(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func newInterviewFixture(t *testing.T, unknown bool) interviewFixture {
	return newInterviewMediaFixture(t, unknown, false)
}
func newInterviewMediaFixture(t *testing.T, unknown, video bool) interviewFixture {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	entity := domain.ID()
	entityKind := "audio"
	name, mime := "synthetic-original.wav", "audio/wav"
	if video {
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
	if video {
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
	tr := domain.ID()
	start := domain.Command{SchemaVersion: 1, CommandID: tr, CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "transcript.start", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{entity: rev, take.ID: take.Revision}, Payload: marshal(domain.Row{"entityId": entity, "takeId": take.ID, "startTick": 0, "endTick": 8000, "language": "zh", "granularity": "sentence"})}
	if _, e = f.s.Execute(ctx, f.p, start); e != nil {
		t.Fatal(e)
	}
	asr := &interviewMockASR{t: t}
	activity := &transcription.Activities{Store: f.s, Assets: files, Gateway: asr, SpoolRoot: t.TempDir()}
	if e = activity.Execute(ctx, tr); e != nil {
		t.Fatal(e)
	}
	if e = activity.Execute(ctx, tr); e != nil || asr.calls.Load() != 1 {
		t.Fatal("original ASR receipt recovery repeated provider", e, asr.calls.Load())
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, tr).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var document domain.TranscriptDocument
	if e = json.Unmarshal(raw, &document); e != nil || len(document.Segments) != 4 {
		t.Fatal(e, document)
	}
	verify := media.InterviewSourceVerifier(files)
	ctx = data.WithInterviewMethodMediaVerifier(ctx, verify)
	unchecked, e := f.s.PreviewInterviewMethodSource(ctx, f.p, f.project.ID, data.InterviewSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.scope.BranchID, TranscriptID: tr})
	if e != nil || unchecked.Ready || len(unchecked.Issues) != 8 {
		t.Fatal("provider cannot approve timing or speakers", e, unchecked)
	}
	interviewTestWire(t, "original-asr-before-author-check", unchecked)
	patches := []domain.TranscriptSegmentPatch{}
	for _, segment := range document.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: segment.ID, ConfirmTiming: true})
	}
	correct := start
	correct.CommandID = domain.ID()
	correct.Type = "transcript.correct"
	correct.ExpectedRevisions = map[string]int64{tr: 1}
	correct.Payload = marshal(domain.Row{"id": tr, "patches": patches, "reason": "合成夹具显式作者校时命令，不代表真实回听验收"})
	if _, e = f.s.Execute(ctx, f.p, correct); e != nil {
		t.Fatal(e)
	}
	speakers := document.Speakers
	for i := range speakers {
		speakers[i].Label = "合成受访者"
		speakers[i].Confirmed = true
	}
	correct.CommandID = domain.ID()
	correct.Type = "transcript.speakers"
	correct.ExpectedRevisions = map[string]int64{tr: 2}
	correct.Payload = marshal(domain.Row{"id": tr, "speakers": speakers, "reason": "合成夹具显式作者身份核对命令"})
	if _, e = f.s.Execute(ctx, f.p, correct); e != nil {
		t.Fatal(e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, tr).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, &document); e != nil {
		t.Fatal(e)
	}
	f.a.Repo.InterviewMediaVerifier = verify
	f.svc.Repo.InterviewMediaVerifier = verify
	ctx = data.WithInterviewMethodMediaVerifier(ctx, verify)
	actual, e := f.s.PreviewInterviewMethodSource(ctx, f.p, f.project.ID, data.InterviewSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.scope.BranchID, TranscriptID: tr})
	if e != nil || !actual.Ready {
		t.Fatal(e, actual)
	}
	if actual.Source.Selection.Revision != 3 || actual.Source.OriginalDocument.Segments[0].Alignment != "provider" || actual.Source.Document.Segments[0].Alignment != "human_checked" || actual.Source.OriginalDocument.Speakers[0].Confirmed {
		t.Fatal("original ASR provenance was rewritten", actual)
	}
	interviewTestWire(t, "source-preview", actual)
	seg := document.Segments
	proposal := domain.InterviewMethodProposalV1{SchemaVersion: 1, Title: "合成采访节目", Chapters: []domain.InterviewChapterV1{{Key: "c1", Title: "边界与条件", Synopsis: "保留原始边界和条件。", SegmentIDs: []string{seg[0].ID, seg[2].ID}}, {Key: "c2", Title: "结论", Synopsis: "有条件的结论。", SegmentIDs: []string{seg[3].ID}}}, Decisions: []domain.InterviewDecisionV1{}, Excerpts: []domain.InterviewExcerptV1{{Key: "e1", Title: "保留完整条件的节目片段", ChapterKeys: []string{"c1"}, ContextNote: "首章保留边界和必要条件。"}}, Cover: domain.InterviewCoverV1{Title: "原语境仍在", Subtitle: "合成技术验收 · 非真实节目品质确认"}}
	for i, s := range seg {
		action := "keep"
		if i == 1 {
			action = "remove"
		}
		proposal.Decisions = append(proposal.Decisions, domain.InterviewDecisionV1{SegmentID: s.ID, Action: action, Reason: "明确合成夹具作者选择。"})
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
		if len(body.Tools) != 1 || len(body.Messages) != 3 || body.Max != 4096 {
			t.Error("fixed tool request differs", len(body.Tools), len(body.Messages), body.Max)
		}
		interviewTestWire(t, "loopback-provider-request", body)
		if unknown {
			w.WriteHeader(502)
			return
		}
		call := gateway.ToolCall{ID: "synthetic-interview-call", Type: "function"}
		call.Function.Name = interviewMethodTool
		call.Function.Arguments = string(marshal(proposal))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 14, "completion_tokens": 40}})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	f.svc.Gateway = f.a.Gateway
	installed := methodEnabled(t, f, builtinInterviewProgramV1())
	in := InterviewMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: domain.InterviewMethodRefV1, MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.InterviewMethodInputV1{Source: actual.Source.Selection, Goal: "明确合成技术验收：保留条件与原语境。", Audience: "技术验收者", RequiredKeepIDs: []string{seg[3].ID}, ContextGuards: []domain.InterviewContextGuardV1{{SegmentID: seg[2].ID, RequiredSegmentIDs: []string{seg[0].ID}, Reason: "条件必须连同原适用边界出现。"}}, MaxProgramDurationTick: 6000, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}}
	return interviewFixture{f, files, ctx, in, proposal, calls}
}
func interviewCurrent(t *testing.T, v interviewFixture) data.InterviewMethodRecordV1 {
	t.Helper()
	r, e := v.f.s.InterviewMethodState(v.ctx, v.f.p, v.f.project.ID, v.input.BranchID, v.input.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	interviewTestWire(t, "current-state", r)
	return r
}
func interviewAction(r data.InterviewMethodRecordV1, kind string) domain.InterviewMethodActionV1 {
	return domain.InterviewMethodActionV1{SchemaVersion: 1, InvocationID: r.InvocationID, BranchID: r.Scope.BranchID, MessageID: domain.ID(), Kind: kind, ExpectedRevision: r.Revision, DraftRevision: r.DraftRevision, DraftDigest: r.DraftDigest}
}
func interviewAdmit(t *testing.T, v interviewFixture) InterviewMethodAdmissionV1 {
	t.Helper()
	p, e := v.f.a.Repo.PreviewInterviewMethodInvocation(v.ctx, v.f.scope, v.input, v.f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	r, e := v.f.a.Repo.CreateInterviewMethodInvocation(v.ctx, v.f.scope, CreateInterviewMethodInvocationV1{Request: v.input, ExpectedPreviewDigest: p.Digest}, v.f.a.Gateway)
	if e != nil || r.State != "accepted" {
		t.Fatal(e, r)
	}
	interviewTestWire(t, "admission", r)
	return r
}
func interviewComplete(t *testing.T, v interviewFixture) ProductionDispatch {
	t.Helper()
	f := v.f
	tick, e := f.a.ProductionReconcile(v.ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(v.ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ExecuteStep(v.ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || out.Outcome != "completed" || out.Result.Outcome != "interview_program_candidate" {
		t.Fatal(e, out)
	}
	if _, e = f.a.SetState(v.ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(v.ctx, d); e != nil {
		t.Fatal(e)
	}
	return d
}
func interviewSaveReview(t *testing.T, v interviewFixture) data.InterviewMethodRecordV1 {
	t.Helper()
	r := interviewCurrent(t, v)
	a := interviewAction(r, "save")
	a.Origin = "model-candidate"
	a.Draft = &v.proposal
	out, e := v.f.s.InterviewMethodAction(v.ctx, v.f.p, v.f.project.ID, a)
	if e != nil || out.State != "applied" {
		t.Fatal(e, out)
	}
	interviewTestWire(t, "save-receipt", out)
	r = interviewCurrent(t, v)
	a = interviewAction(r, "review")
	a.ChecksDigest = r.ChecksDigest
	a.AcknowledgedCheckIDs = []string{}
	for _, c := range r.ReviewChecks {
		a.AcknowledgedCheckIDs = append(a.AcknowledgedCheckIDs, c.ID)
	}
	out, e = v.f.s.InterviewMethodAction(v.ctx, v.f.p, v.f.project.ID, a)
	if e != nil || out.State != "applied" {
		t.Fatal(e, out)
	}
	interviewTestWire(t, "review-receipt", out)
	return interviewCurrent(t, v)
}

func TestInterviewMethodPGOriginalRunIndependentPaperEditAndCompleteRecovery(t *testing.T) {
	v := newInterviewFixture(t, false)
	f, ctx := v.f, v.ctx
	before := interviewBusinessHashes(t, f)
	preview, e := f.a.Repo.PreviewInterviewMethodInvocation(ctx, f.scope, v.input, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("read-only preview wrote business")
	}
	request := CreateInterviewMethodInvocationV1{Request: v.input, ExpectedPreviewDigest: preview.Digest}
	var wg sync.WaitGroup
	results := make([]InterviewMethodAdmissionV1, 2)
	errors := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errors[i] = f.a.Repo.CreateInterviewMethodInvocation(ctx, f.scope, request, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i, e := range errors {
		if e != nil || results[i].State != "accepted" {
			t.Fatal(e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) || v.calls.Load() != 0 {
		t.Fatal("double admission or provider call")
	}
	interviewTestWire(t, "admission", results[0])
	d := interviewComplete(t, v)
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil || v.calls.Load() != 1 {
		t.Fatal("original attempt repeated", e, v.calls.Load())
	}
	r := interviewCurrent(t, v)
	if r.Draft != nil || r.ReviewedDigest != "" {
		t.Fatal("model set author state")
	}
	r = interviewSaveReview(t, v)
	beforeSnap, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	businessBefore := interviewBusinessHashes(t, f)
	a := interviewAction(r, "adopt")
	plan, e := f.s.PreviewInterviewMethodAdoption(ctx, f.p, f.project.ID, a)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(businessBefore, interviewBusinessHashes(t, f)) {
		t.Fatal("adoption preview committed any resource")
	}
	if plan.Interview.ProgramBranchID == f.scope.BranchID || plan.Interview.Paper.EndTick != 6000 || len(plan.Interview.Paper.Clips) != 3 || len(plan.Interview.CheckLinks) != 2 {
		t.Fatal("wrong independent real paper plan", plan.Interview)
	}
	if len(plan.Interview.Excerpts) != 1 || plan.Interview.Excerpts[0].Key != "e1" || plan.Interview.Excerpts[0].BranchID == plan.Interview.ProgramBranchID || plan.Interview.Excerpts[0].Paper.EndTick != 4000 || len(plan.Interview.Excerpts[0].Paper.Clips) != 2 {
		t.Fatal("excerpt is not an independent reviewed source cut", plan.Interview.Excerpts)
	}
	interviewTestWire(t, "adoption-preview", plan)
	if _, e = f.s.Execute(ctx, f.p, plan.Interview.Command); e == nil {
		t.Fatal("generic entry bypassed author review")
	}
	receipt, e := f.s.AdoptInterviewMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || receipt.State != "applied" || receipt.Result == nil {
		t.Fatal(e, receipt)
	}
	replay, e := f.s.AdoptInterviewMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(receipt, replay) {
		t.Fatal("lost reply original recovery differs", e)
	}
	interviewTestWire(t, "adoption-receipt", receipt)
	full, e := f.s.CommandReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, receipt.Result.CommandID)
	if e != nil || full.State != "accepted" || full.RequestHash != data.Hash(full.CanonicalRequest) || !reflect.DeepEqual(full.Result, receipt.Result) {
		t.Fatal("original full command unavailable", e, full)
	}
	interviewTestWire(t, "original-command-receipt", full)
	unchanged, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(beforeSnap.Clips, unchanged.Clips) || !reflect.DeepEqual(beforeSnap.Captions, unchanged.Captions) || !reflect.DeepEqual(beforeSnap.Transcripts, unchanged.Transcripts) || !reflect.DeepEqual(beforeSnap.Takes, unchanged.Takes) || !reflect.DeepEqual(beforeSnap.Entities, unchanged.Entities) {
		t.Fatal("original sequence/source modified")
	}
	program, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.Interview.ProgramBranchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(program.Clips) != 3 || len(program.Captions) != 3 || len(program.Transcripts) != 1 || len(program.PaperEdits) != 1 {
		t.Fatal("rough cut resources incomplete")
	}
	if !reflect.DeepEqual(program.Transcripts[0]["originalDocument"], beforeSnap.Transcripts[0]["originalDocument"]) {
		t.Fatal("independent program lost original pre-correction ASR", program.Transcripts[0])
	}
	if e = data.ValidateCaptionSources(program); e != nil {
		t.Fatal(e)
	}
	seenStarts := map[int64]bool{}
	for _, row := range program.Clips {
		start := int64(domain.Number(row, "startTick"))
		sourceStart, ok := map[int64]int64{0: 0, 2000: 4000, 4000: 6000}[start]
		if !ok || seenStarts[start] || int64(domain.Number(row, "sourceInTick")) != sourceStart {
			t.Fatal("wrong real source/program time", row)
		}
		seenStarts[start] = true
	}
	if _, e = data.ValidateArchiveGraph(program); e != nil {
		t.Fatal(e)
	}
	interviewTestWire(t, "independent-program", program)
	excerpt, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.Interview.Excerpts[0].BranchID)
	if e != nil || len(excerpt.Clips) != 2 || len(excerpt.Captions) != 2 || len(excerpt.PaperEdits) != 1 || len(excerpt.Transcripts) != 1 {
		t.Fatal("independent excerpt graph incomplete", e, excerpt)
	}
	if _, e = data.ValidateArchiveGraph(excerpt); e != nil {
		t.Fatal(e)
	}
	if e = data.ValidateCaptionSources(excerpt); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(excerpt.Transcripts[0]["originalDocument"], beforeSnap.Transcripts[0]["originalDocument"]) {
		t.Fatal("excerpt lost original ASR")
	}
	for _, clip := range excerpt.Clips {
		start := int64(domain.Number(clip, "startTick"))
		want, ok := map[int64]int64{0: 0, 2000: 4000}[start]
		if !ok || int64(domain.Number(clip, "sourceInTick")) != want {
			t.Fatal("excerpt changed actual source interval", clip)
		}
	}
	interviewTestWire(t, "independent-excerpt", excerpt)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("rough cut falsely completed production", e, tick)
	}
	if v.calls.Load() != 1 {
		t.Fatal("adoption repeated model")
	}
	for _, kind := range []string{"pause", "resume", "cancel"} {
		current := interviewCurrent(t, v)
		action := interviewAction(current, kind)
		control, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, action)
		if e != nil || control.State != "applied" || control.DraftDigest != current.DraftDigest || control.Revision != current.Revision+1 {
			t.Fatal("adopted programme control lost source or draft", kind, e, control)
		}
		kept, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.Interview.ProgramBranchID)
		if e != nil || !reflect.DeepEqual(kept.Clips, program.Clips) || !reflect.DeepEqual(kept.Transcripts, program.Transcripts) {
			t.Fatal("programme control modified adopted original graph", e)
		}
		interviewTestWire(t, "adopted-"+kind+"-receipt", control)
	}
	stopped, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || !stopped.Done || len(stopped.Dispatch) != 0 {
		t.Fatal("cancel after rough cut did not finish only the original control", e, stopped)
	}
}

func TestInterviewMethodPGSourceBytesScopeAuthorCASAndReviewInvalidation(t *testing.T) {
	v := newInterviewFixture(t, false)
	f, ctx := v.f, v.ctx
	interviewAdmit(t, v)
	interviewComplete(t, v)
	r := interviewCurrent(t, v)
	a := interviewAction(r, "save")
	a.Origin = "model-candidate"
	bad := v.proposal
	bad.Decisions = append([]domain.InterviewDecisionV1{}, bad.Decisions...)
	bad.Decisions[3].Action = "remove"
	a.Draft = &bad
	if _, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, a); e == nil {
		t.Fatal("protected removal accepted")
	}
	r = interviewSaveReview(t, v)
	a = interviewAction(r, "save")
	a.Origin = "model-candidate"
	changed := v.proposal
	changed.Cover.Title = "作者改稿后须重新核对"
	a.Draft = &changed
	out, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || out.State != "applied" {
		t.Fatal(e, out)
	}
	r = interviewCurrent(t, v)
	if r.ReviewedDigest != "" || r.ReviewedActor != nil || r.ReviewedChecksDigest != "" {
		t.Fatal("old review survived changed author draft")
	}
	if _, e = f.s.PreviewInterviewMethodAdoption(ctx, f.p, f.project.ID, interviewAction(r, "adopt")); e == nil {
		t.Fatal("unreviewed changed draft adopted")
	}
	review := interviewAction(r, "review")
	review.ChecksDigest = r.ChecksDigest
	review.AcknowledgedCheckIDs = []string{"cover"}
	denied, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, review)
	if e != nil || denied.State != "rejected" || denied.Code != "interview_review_required" {
		t.Fatal("missing original cut acknowledgements accepted", e, denied)
	}
	before, e := f.s.PreviewInterviewMethodSource(ctx, f.p, f.project.ID, data.InterviewSourcePreviewRequestV1{SchemaVersion: 1, BranchID: v.input.BranchID, TranscriptID: v.input.Input.Source.TranscriptID})
	if e != nil {
		t.Fatal(e)
	}
	file, e := v.files.Resolve(ctx, f.p, before.Source.Media.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	raw[len(raw)-1] ^= 1
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.PreviewInterviewMethodSource(ctx, f.p, f.project.ID, data.InterviewSourcePreviewRequestV1{SchemaVersion: 1, BranchID: v.input.BranchID, TranscriptID: v.input.Input.Source.TranscriptID}); e == nil {
		t.Fatal("replaced actual recording accepted")
	}
	// Historical recovery and stopping preserve originals despite changed bytes.
	if old, e := f.s.InterviewMethodReceipt(ctx, f.p, f.project.ID, r.Scope.BranchID, r.InvocationID, out.MessageID); e != nil || !reflect.DeepEqual(old, out) {
		t.Fatal("changed source erased author receipt", e)
	}
	a = interviewAction(r, "cancel")
	stopped, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || stopped.State != "applied" || stopped.DraftRevision != r.DraftRevision || stopped.DraftDigest != r.DraftDigest {
		t.Fatal("cannot stop original production after source loss", e, stopped)
	}
}

func TestInterviewMethodPGUnknownAttemptNoRedoNoRefundAndOriginalCancel(t *testing.T) {
	v := newInterviewFixture(t, false)
	f, ctx := v.f, v.ctx
	admission := interviewAdmit(t, v)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	run, e := f.a.Repo.Transition(ctx, admission.Preview.RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Status: "dispatching", Render: admission.Preview.Render, MethodConfigurationID: admission.Preview.Selection.ConfigurationID, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "text", Messages: admission.Preview.Render.Messages, Tools: interviewMethodTools(), Count: 1, MaxOutputTokens: 4096}}
	owned, e := f.a.Repo.PrepareAttempt(ctx, run, attempt)
	if e != nil || !owned {
		t.Fatal(e, owned)
	}
	// Injected synthetic lost-result state, never claimed as a real provider call.
	attempt.Status = "unknown_outcome"
	attempt.Error = &gateway.Error{Code: "SYNTHETIC_LOST_RESPONSE", Message: "明确合成未知结果", Certainty: "unknown_outcome"}
	if e = f.a.Repo.Settle(ctx, attempt); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || out.Outcome != "unknown_outcome" || v.calls.Load() != 0 {
		t.Fatal("unknown auto redid provider", e, out, v.calls.Load())
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || tick.Done {
		t.Fatal("unknown parent false complete or redispatch", e, tick)
	}
	r := interviewCurrent(t, v)
	a := interviewAction(r, "save")
	a.Origin = "manual-after-failed"
	a.Draft = &v.proposal
	receipt, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || receipt.State != "rejected" {
		t.Fatal("unknown relabeled confirmed failure", e, receipt)
	}
	a = interviewAction(r, "cancel")
	receipt, e = f.s.InterviewMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("cancel discarded unknown", e, tick)
	}
	var count int
	var status string
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),max(status) FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&count, &status); e != nil || count != 1 || status == "released" {
		t.Fatal("unknown reservation refunded", e, count, status)
	}
	if e = f.a.Repo.Create(ctx, run); e == nil {
		t.Fatal("generic runtime admitted protected program run")
	}
	interviewTestWire(t, "unknown-original-run", run)
	interviewTestWire(t, "unknown-cancel-receipt", receipt)
}

func interviewPCM24(t *testing.T, file string) []byte {
	t.Helper()
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if len(raw) < 44 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		t.Fatal("not an actual WAV")
	}
	format := false
	for at := 12; at+8 <= len(raw); {
		length := int(binary.LittleEndian.Uint32(raw[at+4 : at+8]))
		if length < 0 || length > len(raw)-at-8 {
			t.Fatal("truncated WAV")
		}
		body := raw[at+8 : at+8+length]
		switch string(raw[at : at+4]) {
		case "fmt ":
			if len(body) < 16 || binary.LittleEndian.Uint16(body[2:4]) != 2 || binary.LittleEndian.Uint32(body[4:8]) != 48000 || binary.LittleEndian.Uint16(body[14:16]) != 24 {
				t.Fatal("actual output is not stereo 48k PCM24")
			}
			format = true
		case "data":
			if !format || len(body)%6 != 0 {
				t.Fatal("invalid PCM frame layout")
			}
			return body
		}
		at += 8 + length + (length % 2)
	}
	t.Fatal("no actual PCM")
	return nil
}
func interviewSample(pcm []byte, frame int) int32 {
	at := frame * 6
	v := int32(pcm[at]) | int32(pcm[at+1])<<8 | int32(pcm[at+2])<<16
	if v&0x800000 != 0 {
		v -= 1 << 24
	}
	return v
}
func interviewCheckActualRegions(t *testing.T, pcm []byte) {
	t.Helper()
	if len(pcm) != 6000*48*6 {
		t.Fatal("actual program is not six seconds", len(pcm))
	}
	for region, want := range []float64{330, 550, 660} {
		start, end := region*96000+4800, (region+1)*96000-4800
		crossings := 0
		last := interviewSample(pcm, start)
		for frame := start + 1; frame < end; frame++ {
			v := interviewSample(pcm, frame)
			if last <= 0 && v > 0 {
				crossings++
			}
			last = v
		}
		actual := float64(crossings) * 48000 / float64(end-start)
		if math.Abs(actual-want) > 2 {
			t.Fatal("render used a wrong original source interval", region, actual, want)
		}
	}
}
func TestInterviewMethodPGActualOriginalAudioJobImportReopenAndGainEdit(t *testing.T) {
	v := newInterviewFixture(t, false)
	f, ctx := v.f, v.ctx
	interviewAdmit(t, v)
	interviewComplete(t, v)
	r := interviewSaveReview(t, v)
	adopt := interviewAction(r, "adopt")
	preview, e := f.s.PreviewInterviewMethodAdoption(ctx, f.p, f.project.ID, adopt)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.s.AdoptInterviewMethod(ctx, f.p, f.project.ID, preview, nil)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	service := media.NewPlanService(f.s, v.files)
	t.Cleanup(service.Close)
	snap, plan, e := service.CompileAudioDelivery(ctx, f.p, f.project.ID, preview.Interview.ProgramBranchID)
	if e != nil {
		t.Fatal(e)
	}
	methodAudio, e := f.s.PreviewInterviewMethodAudio(ctx, f.p, f.project.ID, data.InterviewMethodAudioPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID(), SequenceKey: "program"}, service.CompileAudioDelivery)
	if e != nil || methodAudio.Render.PlanDigest != plan.PlanDigest {
		t.Fatal("method original audio preview", e)
	}
	id := methodAudio.OriginalRequest.ID
	queued, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, methodAudio, service.CompileAudioDelivery)
	if e != nil || queued.State != "accepted" || queued.Audio == nil || queued.Audio.Status != "queued" {
		t.Fatal("original audio admission", e, queued)
	}
	interviewTestWire(t, "method-audio-admission", queued)
	activity := media.AudioDeliveryActivitiesV1{Store: f.s, Assets: v.files}
	if e = activity.Execute(ctx, id, domain.ID()); e != nil {
		t.Fatal("original audio worker actual execution", e)
	}
	audio, e := f.s.AudioDelivery(ctx, f.p, f.project.ID, id)
	if e != nil || audio.Status != "succeeded" || audio.AssetID == "" || len(audio.Report) == 0 {
		t.Fatal("actual original audio receipt", e, audio)
	}
	file, e := v.files.Resolve(ctx, f.p, audio.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	pcm := interviewPCM24(t, file)
	interviewCheckActualRegions(t, pcm)
	interviewTestWire(t, "original-audio-job", audio)
	// Each excerpt is its own original timeline and original audio job. Its
	// output must contain precisely its two retained recording intervals.
	if len(preview.Interview.Excerpts) != 1 {
		t.Fatal("actual excerpt absent")
	}
	exSnap, exPlan, e := service.CompileAudioDelivery(ctx, f.p, f.project.ID, preview.Interview.Excerpts[0].BranchID)
	if e != nil {
		t.Fatal(e)
	}
	exMethod, e := f.s.PreviewInterviewMethodAudio(ctx, f.p, f.project.ID, data.InterviewMethodAudioPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID(), SequenceKey: "e1"}, service.CompileAudioDelivery)
	if e != nil || exMethod.Render.PlanDigest != exPlan.PlanDigest {
		t.Fatal("method excerpt preview", e)
	}
	exID := exMethod.OriginalRequest.ID
	if q, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, exMethod, service.CompileAudioDelivery); e != nil || q.State != "accepted" || q.Audio == nil || q.Audio.Status != "queued" {
		t.Fatal("excerpt original admission", e, q)
	}
	if e = activity.Execute(ctx, exID, domain.ID()); e != nil {
		t.Fatal("excerpt actual worker", e)
	}
	exAudio, e := f.s.AudioDelivery(ctx, f.p, f.project.ID, exID)
	if e != nil || exAudio.Status != "succeeded" || exAudio.AssetID == "" {
		t.Fatal(e, exAudio)
	}
	exFile, e := v.files.Resolve(ctx, f.p, exAudio.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	exPCM := interviewPCM24(t, exFile)
	if len(exPCM) != 4000*48*6 || !bytes.Equal(exPCM, pcm[:4000*48*6]) {
		t.Fatal("independent excerpt changed full retained PCM", len(exPCM))
	}
	interviewTestWire(t, "original-excerpt-audio-job", exAudio)
	// Technical fixture declarations exercise the separate review transaction.
	// They are not evidence of a human or assistant actually hearing this tone.
	interviewSyntheticAudioReview(t, v, service, methodAudio.Request.OperationID)
	interviewSyntheticAudioReview(t, v, service, exMethod.Request.OperationID)
	// Import the original editable cut with each actual hash/size checked again.
	prepareAssets := func(source domain.Snapshot) map[string]domain.Row {
		prepared := map[string]domain.Row{}
		for _, row := range source.Assets {
			assetID := domain.String(row, "id")
			file, e := v.files.Resolve(ctx, f.p, assetID)
			if e != nil {
				t.Fatal(e)
			}
			sum, size, e := objectstore.HashFileContext(ctx, file)
			if e != nil || sum != domain.String(row, "sha256") || size != int64(domain.Number(row, "size")) {
				t.Fatal("original import bytes", e)
			}
			asset, e := f.s.Asset(ctx, f.p, assetID)
			if e != nil {
				t.Fatal(e)
			}
			prepared[assetID] = asset
		}
		return prepared
	}
	prepared := prepareAssets(snap)
	imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), domain.InterviewMethodHash(snap), "合成节目可编辑工程回开", snap, prepared, json.RawMessage(`{"syntheticTranscript":true,"realProviderCalls":0,"humanListeningApproved":false}`))
	if e != nil {
		t.Fatal(e)
	}
	reopened, e := f.s.SnapshotBranch(ctx, f.p, imported.Project.ID, imported.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(reopened.Clips) != 3 || len(reopened.Captions) != 3 || len(reopened.PaperEdits) != 1 {
		t.Fatal("source edit graph lost on reopen")
	}
	_, replan, e := service.CompileAudioDelivery(ctx, f.p, imported.Project.ID, imported.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	refile := filepath.Join(t.TempDir(), "reopened.wav")
	report, e := media.RenderAudioDeliveryV1(ctx, replan, service.Resolver(f.p), refile)
	if e != nil {
		t.Fatal(e)
	}
	rePCM := interviewPCM24(t, refile)
	if !bytes.Equal(pcm, rePCM) {
		t.Fatal("complete actual reopened PCM differs")
	}
	interviewTestWire(t, "reopened-program", reopened)
	interviewTestWire(t, "reopened-audio-report", report)
	exImported, e := f.s.ImportProject(ctx, f.p, domain.ID(), domain.InterviewMethodHash(exSnap), "合成独立片段工程回开", exSnap, prepareAssets(exSnap), json.RawMessage(`{"syntheticTranscript":true,"realProviderCalls":0,"humanListeningApproved":false}`))
	if e != nil {
		t.Fatal(e)
	}
	exReopened, e := f.s.SnapshotBranch(ctx, f.p, exImported.Project.ID, exImported.Project.BranchID)
	if e != nil || len(exReopened.Clips) != 2 || len(exReopened.Captions) != 2 || len(exReopened.PaperEdits) != 1 {
		t.Fatal("excerpt editable reopen", e)
	}
	_, exRePlan, e := service.CompileAudioDelivery(ctx, f.p, exImported.Project.ID, exImported.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	exReFile := filepath.Join(t.TempDir(), "excerpt-reopened.wav")
	if _, e = media.RenderAudioDeliveryV1(ctx, exRePlan, service.Resolver(f.p), exReFile); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(exPCM, interviewPCM24(t, exReFile)) {
		t.Fatal("actual reopened excerpt PCM differs")
	}
	interviewTestWire(t, "reopened-excerpt", exReopened)
	var first domain.Row
	for _, clip := range reopened.Clips {
		if domain.Number(clip, "startTick") == 0 {
			first = clip
		}
	}
	if first == nil {
		t.Fatal("first reopened clip absent")
	}
	patch := domain.Row{}
	for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate"} {
		patch[key] = first[key]
	}
	patch["volume"] = 0.5
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: imported.Project.ID, BranchID: imported.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "clip.upsert", Scope: domain.Scope{EntityIDs: []string{domain.String(first, "entityId")}, UsageIDs: []string{domain.String(first, "id")}}, ExpectedRevisions: map[string]int64{domain.String(first, "id"): int64(domain.Number(first, "revision"))}, Payload: marshal(patch)}
	needs, e := f.s.RequiredEditLeases(ctx, f.p, command)
	if e != nil {
		t.Fatal(e)
	}
	client, secret, token := domain.ID(), data.Hash(domain.ID()), data.Hash(domain.ID())
	if _, e = f.s.HeartbeatPresence(ctx, f.p, command.ProjectID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: command.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "timeline", Activity: "viewing", Selection: []string{}}}); e != nil {
		t.Fatal(e)
	}
	for _, need := range needs.Required {
		current, e := f.s.EditLease(ctx, f.p, command.ProjectID, need.ResourceKind, need.ResourceID)
		if e != nil {
			t.Fatal(e)
		}
		got, e := f.s.ApplyLeaseAction(ctx, f.p, command.ProjectID, need.ResourceKind, need.ResourceID, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: token, ExpectedGeneration: current.Generation})
		if e != nil || got.Proof == nil {
			t.Fatal(e, got)
		}
		command.EditLeases = append(command.EditLeases, *got.Proof)
	}
	if _, e = f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal("reopened source gain edit", e)
	}
	_, changed, e := service.CompileAudioDelivery(ctx, f.p, command.ProjectID, command.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	changedFile := filepath.Join(t.TempDir(), "changed.wav")
	changedReport, e := media.RenderAudioDeliveryV1(ctx, changed, service.Resolver(f.p), changedFile)
	if e != nil {
		t.Fatal(e)
	}
	changedPCM := interviewPCM24(t, changedFile)
	if len(changedPCM) != len(pcm) || !bytes.Equal(changedPCM[96000*6:], pcm[96000*6:]) {
		t.Fatal("gain edit changed duration or unrelated original intervals")
	}
	var oldEnergy, newEnergy float64
	for frame := 4800; frame < 91200; frame++ {
		a, b := float64(interviewSample(pcm, frame)), float64(interviewSample(changedPCM, frame))
		oldEnergy += a * a
		newEnergy += b * b
	}
	ratio := math.Sqrt(newEnergy / oldEnergy)
	if math.Abs(ratio-0.5) > 0.001 {
		t.Fatal("actual reopened gain did not change PCM", ratio)
	}
	interviewTestWire(t, "reopened-gain-edit-report", changedReport)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || tick.Done {
		t.Fatal("actual audio bypassed remaining programme delivery review", e, tick)
	}
	if v.calls.Load() != 1 {
		t.Fatal("local sound/import edit called model", v.calls.Load())
	}
}
