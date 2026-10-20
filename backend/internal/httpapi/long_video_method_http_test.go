package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

type longVideoHTTPASR struct {
	t     *testing.T
	calls atomic.Int32
}

func (p *longVideoHTTPASR) ValidateTranscription(in gateway.TranscriptionInput) error {
	if in.DurationMillis != 4000 || in.MIME != "audio/wav" || len(in.Data) < 128000 || string(in.Data[:4]) != "RIFF" {
		p.t.Errorf("whole original normalization differs: %d %s %d", in.DurationMillis, in.MIME, len(in.Data))
	}
	return nil
}
func (p *longVideoHTTPASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.ValidateTranscription(in)
	p.calls.Add(1)
	return gateway.Transcript{Text: "合成连续区间", Duration: 4, Speakers: 1, ProviderRequestID: "synthetic-part", Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0, End: 2, Text: "保留完整条件。", Speaker: "speaker1"}, {ID: 1, Start: 2, End: 4, Text: "在条件内采用结论。", Speaker: "speaker1"}}}, nil
}
func TestLongVideoHTTPOriginalSourceAdmissionReviewAdoptionRecoveryAndRevocation(t *testing.T) {
	longVideoHTTPFullChain(t, false)
}
func TestLongVideoHTTPSixVersionsFixedPackageActualTemporalAndReedit(t *testing.T) {
	longVideoHTTPFullChain(t, true)
}
func longVideoHTTPFullChain(t *testing.T, completePackage bool, packageHooks ...longVideoPackageHTTPHook) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	entity := domain.ID()
	entityKind := "video"
	name, mime := "synthetic-original.mp4", "video/mp4"
	if true {
		entityKind = "video"
		name, mime = "synthetic-original.mp4", "video/mp4"
	}
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: mustLongVideoHTTPJSON(domain.Row{"id": entity, "type": entityKind, "title": "合成八秒原录音", "content": "", "x": 0, "y": 0})}
	if _, e := f.store.Execute(ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	wav := make([]byte, 44+8000*48)
	copy(wav[:4], "RIFF")
	copy(wav[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], 24000)
	binary.LittleEndian.PutUint32(wav[28:32], 48000)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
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
	files := &assets.Service{Store: f.store, Root: t.TempDir()}
	asset, take, e := files.RegisterOperationInBranch(ctx, f.actor, f.project.ID, f.project.BranchID, entity, domain.ID(), name, mime, bytes.NewReader(wav))
	if e != nil {
		t.Fatal(e)
	}
	if asset.SHA256 == "" || asset.Size != int64(len(wav)) {
		t.Fatal("physical source asset differs", asset)
	}
	row, e := f.store.Pool.Query(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity)
	if e != nil {
		t.Fatal(e)
	}
	var rev int64
	row.Next()
	if e = row.Scan(&rev); e != nil {
		t.Fatal(e)
	}
	row.Close()

	asr := &longVideoHTTPASR{t: t}
	activity := &transcription.Activities{Store: f.store, Assets: files, Gateway: asr, SpoolRoot: t.TempDir()}
	verify := media.LongVideoSourceVerifier(files)
	ctx = data.WithLongVideoMethodMediaVerifier(ctx, verify)
	ids := []string{}
	for part := 0; part < 2; part++ {
		tr := domain.ID()
		ids = append(ids, tr)
		command := domain.Command{SchemaVersion: 1, CommandID: tr, CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "transcript.start", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{entity: rev, take.ID: take.Revision}, Payload: mustLongVideoHTTPJSON(domain.Row{"entityId": entity, "takeId": take.ID, "startTick": part * 4000, "endTick": (part + 1) * 4000, "language": "zh", "granularity": "sentence"})}
		if _, e = f.store.Execute(ctx, f.actor, command); e != nil {
			t.Fatal(e)
		}
		if e = activity.Execute(ctx, tr); e != nil {
			t.Fatal(e)
		}
		if e = activity.Execute(ctx, tr); e != nil || asr.calls.Load() != int32(part+1) {
			t.Fatal("ASR replay dispatched again", e, asr.calls.Load())
		}
		var raw []byte
		if e = f.store.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, tr).Scan(&raw); e != nil {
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
		command.Payload = mustLongVideoHTTPJSON(domain.Row{"id": tr, "patches": patches, "reason": "合成作者校时命令，不代表真实听感"})
		if _, e = f.store.Execute(ctx, f.actor, command); e != nil {
			t.Fatal(e)
		}
		for i := range doc.Speakers {
			doc.Speakers[i].Label = "合成说话人"
			doc.Speakers[i].Confirmed = true
		}
		command.CommandID = domain.ID()
		command.Type = "transcript.speakers"
		command.ExpectedRevisions = map[string]int64{tr: 2}
		command.Payload = mustLongVideoHTTPJSON(domain.Row{"id": tr, "speakers": doc.Speakers, "reason": "合成身份核对"})
		if _, e = f.store.Execute(ctx, f.actor, command); e != nil {
			t.Fatal(e)
		}
	}
	f.api.Assets = files
	if _, e = f.store.PreviewLongVideoMethodSource(ctx, f.actor, f.project.ID, domain.LongVideoMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, TranscriptIDs: ids[:1]}); e == nil {
		t.Fatal("incomplete source accepted")
	}
	actual, e := f.store.PreviewLongVideoMethodSource(ctx, f.actor, f.project.ID, domain.LongVideoMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, TranscriptIDs: ids})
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
	entries := []domain.LongVideoMethodEntryV1{}
	for _, i := range []int{0, 2, 3} {
		s := actual.Document.Segments[i]
		entries = append(entries, domain.LongVideoMethodEntryV1{Key: fmt.Sprintf("e%d", len(entries)+1), SegmentID: s.ID, SourceStartTick: s.StartTick, SourceEndTick: s.EndTick, CaptionText: s.Text, Reason: "保留完整边界和结论"})
	}
	proposal := domain.LongVideoMethodProposalV1{SchemaVersion: 1, Title: "合成短片", Shorts: []domain.LongVideoMethodShortV1{{Key: "s1", Title: "完整条件", Hook: "先明确条件", Reason: "包含适用条件与结论", Entries: entries, Variants: []domain.LongVideoMethodVariantV1{{Format: "vertical", Visual: domain.DefaultClipVisual()}, {Format: "horizontal", Visual: domain.DefaultClipVisual()}}, CoverSourceTick: 4500, CoverTitle: "条件与结论", BRollSuggestions: []string{"建议补拍现场资料；尚未插入"}}}}
	if completePackage {
		for n := 2; n <= 3; n++ {
			s := proposal.Shorts[0]
			s.Key = fmt.Sprintf("s%d", n)
			s.Title = fmt.Sprintf("完整条件第%d条", n)
			proposal.Shorts = append(proposal.Shorts, s)
		}
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := json.Marshal(proposal)
		call := gateway.ToolCall{ID: "synthetic-long-video-http", Type: "function"}
		call.Function.Name = "long_video_recut_candidate"
		call.Function.Arguments = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}}}, "usage": domain.Row{"prompt_tokens": 12, "completion_tokens": 33}})
	}))
	t.Cleanup(provider.Close)
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	svc.Repo.LongVideoMediaVerifier = verify
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	install := domain.ID()
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, domain.LongVideoMethodRefV1, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: kind, TargetRef: domain.LongVideoMethodRefV1, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.LongVideoMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: domain.LongVideoMethodRefV1, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.LongVideoMethodInputV1{Source: actual.Selection, Goal: "合成HTTP完整语境拆剪", TargetAudience: "技术验收者", Count: 1, MinDurationTick: 5000, MaxDurationTick: 6000, Formats: []string{"vertical", "horizontal"}, ProtectedRanges: []domain.LongVideoMethodProtectedRangeV1{{ID: domain.ID(), StartTick: 4000, EndTick: 8000, Reason: "条件与结论完整保留"}}, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}}
	if completePackage {
		in.Input.Count = 3
	}
	base := "/api/v1/projects/" + f.project.ID + "/long-video-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	decode := func(method, path string, input, out any) {
		t.Helper()
		w := request(f.api, method, path, input, f.cookie, f.csrf)
		asRow(t, w, 200)
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("private long-video content cacheable")
		}
		if out != nil {
			v := reflect.ValueOf(out).Elem()
			v.Set(reflect.Zero(v.Type()))
			if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		longVideoMethodHTTPWire(t, method, path, input, json.RawMessage(w.Body.Bytes()))
	}
	var selectedSource domain.LongVideoMethodSourceV1
	decode("POST", base+"/source-preview", domain.LongVideoMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: in.BranchID, TranscriptIDs: ids}, &selectedSource)
	if !reflect.DeepEqual(selectedSource.Selection, in.Input.Source) || len(selectedSource.Parts) != 2 || calls.Load() != 0 {
		t.Fatal("actual original transcript selector differs")
	}
	in.Input.Source = selectedSource.Selection
	var preview harness.LongVideoMethodPreviewV1
	decode("POST", base+"/preview", in, &preview)
	var admission, get harness.LongVideoMethodAdmissionV1
	decode("POST", base+"/invocations", harness.CreateLongVideoMethodInvocationV1{Request: in, ExpectedPreviewDigest: preview.Digest}, &admission)
	decode("GET", run+"/admission"+q, nil, &get)
	if admission.State != "accepted" || !reflect.DeepEqual(admission, get) || calls.Load() != 0 {
		t.Fatal("original admission recovery differs", admission.State)
	}
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir(), Authorize: func(ctx context.Context, ws, actor, project string) error {
		return f.store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}}
	live := startLongVideoHTTPTemporal(t, a, in.InvocationID)
	var tick harness.ProductionTick
	if live != nil {
		live.wait(t, func() bool {
			r, e := f.store.LongVideoMethodState(ctx, f.actor, f.project.ID, in.BranchID, in.InvocationID)
			return e == nil && len(r.Candidate) > 0 && string(r.Candidate) != "null"
		})
		live.pauseAfter(t, 1)
	} else {
		tick, e = a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
		if e != nil || len(tick.Dispatch) != 1 {
			t.Fatal(e, tick)
		}
		d := tick.Dispatch[0]
		if _, e = a.SetState(ctx, harness.StateChange{RunID: d.RunID, State: harness.Running}); e != nil {
			t.Fatal(e)
		}
		out, e := a.ExecuteStep(ctx, harness.StepInput{RunID: d.RunID, Step: 1})
		if e != nil || out.Outcome != "completed" {
			t.Fatal(e, out)
		}
		if _, e = a.SetState(ctx, harness.StateChange{RunID: d.RunID, State: harness.Succeeded}); e != nil {
			t.Fatal(e)
		}
		if _, e = a.ProductionFinish(ctx, d); e != nil {
			t.Fatal(e)
		}
	}
	var state data.LongVideoMethodRecordV1
	decode("GET", run+q, nil, &state)
	action := func(kind string) domain.LongVideoMethodActionV1 {
		return domain.LongVideoMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, MessageID: domain.ID(), Kind: kind, ExpectedRevision: state.Revision, DraftRevision: state.DraftRevision, DraftDigest: state.DraftDigest}
	}
	save := action("save")
	save.Origin = "model-candidate"
	save.Draft = &proposal
	var receipt data.LongVideoMethodReceiptV1
	decode("POST", run+"/actions", save, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	decode("GET", run+q, nil, &state)
	review := action("review")
	review.Review = &domain.LongVideoMethodReviewV1{SourceDigest: state.DraftPreview.SourceDigest, PreviewDigest: state.DraftPreview.Digest, AcknowledgedDiagnosticIDs: state.DraftPreview.DiagnosticIDs, CutListeningConfirmed: true, ContextConfirmed: true}
	decode("POST", run+"/actions", review, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	decode("GET", run+q, nil, &state)
	adopt := action("adopt")
	var plan data.LongVideoMethodAdoptionPlanV1
	decode("POST", run+"/adoption-preview", adopt, &plan)
	decode("POST", run+"/adopt", LongVideoMethodAdoptHTTPV1{Plan: plan}, &receipt)
	if receipt.State != "applied" || receipt.Result == nil {
		t.Fatal(receipt)
	}
	var recovered data.LongVideoMethodReceiptV1
	decode("GET", run+"/receipts/"+adopt.MessageID+q, nil, &recovered)
	if !reflect.DeepEqual(receipt, recovered) {
		t.Fatal("HTTP original receipt differs")
	}
	decode("POST", run+"/adopt", LongVideoMethodAdoptHTTPV1{Plan: plan}, &recovered)
	if !reflect.DeepEqual(receipt, recovered) || calls.Load() != 1 {
		t.Fatal("explicit same operation recovery resubmitted", calls.Load())
	}
	directory := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if directory == "" {
		t.Fatal("complete long-video HTTP cover chain requires actual fixed Canvas")
	}
	local := &harness.LongVideoLocal{Repo: svc.Repo, Store: f.store, Assets: files, Renderer: artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: directory}}
	f.api.LongVideoMethods = local
	a.LongVideoLocal = local
	selections := []data.LongVideoPackageSelectionV1{}
	actualCovers := []harness.LongVideoCoverReceiptV1{}
	if live != nil {
		live.expectedCovers = len(plan.LongVideo.Outputs)
	}
	for variantIndex, variant := range plan.LongVideo.Outputs {
		input := harness.LongVideoCoverRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, VariantBranchID: variant.BranchID, OperationID: domain.ID(), UsageID: variant.UsageIDs[1], SourceTick: variant.CoverSourceTick, Title: variant.CoverTitle}
		var cp harness.LongVideoCoverPlanV1
		decode("POST", run+"/cover-preview", input, &cp)
		var cover, repeat harness.LongVideoCoverReceiptV1
		decode("POST", run+"/covers", cp, &cover)
		decode("GET", run+"/covers/"+input.OperationID+q, nil, &repeat)
		if !reflect.DeepEqual(cover, repeat) || cover.JobState != "queued" {
			t.Fatal("original cover HTTP admission differs")
		}
		decode("POST", run+"/covers", cp, &repeat)
		if !reflect.DeepEqual(cover, repeat) {
			t.Fatal("original cover HTTP replay changed")
		}
		if live != nil {
			live.start(t)
			live.wait(t, func() bool {
				c, e := local.Cover(ctx, harness.Scope{WorkspaceID: cp.Scope.WorkspaceID, ProjectID: cp.Scope.ProjectID, BranchID: cp.Scope.BranchID, ActorID: cp.Scope.ActorID}, in.InvocationID, input.OperationID)
				return e == nil && c.JobState == "delivered"
			})
			live.pauseAfter(t, 2+variantIndex)
		} else {
			tick, e = a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal("original HTTP cover production", e, tick)
			}
			if _, e = a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
				t.Fatal(e)
			}
			if _, e = a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
				t.Fatal(e)
			}
		}
		decode("GET", run+"/covers/"+input.OperationID+q, nil, &cover)
		if cover.Candidate == nil || cover.JobState != "delivered" {
			t.Fatal("HTTP actual cover missing")
		}
		var rp harness.LongVideoCoverReviewPlanV1
		decode("POST", run+"/cover-review-preview", harness.LongVideoCoverReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, CoverOperationID: input.OperationID, OperationID: domain.ID()}, &rp)
		rr := harness.LongVideoCoverReviewRequestV1{Plan: rp, ViewedActualImage: true, AcknowledgedCheckIDs: []string{"actual-source-frame", "current-crop", "complete-readable-title"}}
		invalid := rr
		invalid.ViewedActualImage = false
		if w := request(f.api, "POST", run+"/cover-reviews", invalid, f.cookie, f.csrf); w.Code != 409 {
			t.Fatal("unviewed HTTP cover accepted", w.Code, w.Body.String())
		}
		var approved harness.LongVideoCoverReviewReceiptV1
		decode("POST", run+"/cover-reviews", rr, &approved)
		var read harness.LongVideoCoverReviewLookupV1
		decode("GET", run+"/cover-reviews/"+rp.Request.OperationID+q, nil, &read)
		if read.State != "found" || read.Receipt == nil || !reflect.DeepEqual(*read.Receipt, approved) {
			t.Fatal("original cover review recovery differs")
		}
		decode("GET", run+"/cover-reviews/"+domain.ID()+q, nil, &read)
		if read.State != "not_found" || read.Receipt != nil {
			t.Fatal("absent cover review falsely found")
		}
		var history harness.LongVideoCoverCollectionV1
		decode("GET", run+"/covers"+q, nil, &history)
		if len(history.Covers) < 1 || len(history.Reviews) < 1 {
			t.Fatal("original cover history missing after new browser read")
		}
		if completePackage {
			deliveryID := longVideoHTTPFixedDelivery(t, f, live, variant, cover)
			selections = append(selections, data.LongVideoPackageSelectionV1{VariantBranchID: variant.BranchID, DeliveryRevisionID: deliveryID, CoverReviewID: approved.Request.Plan.Request.OperationID})
			actualCovers = append(actualCovers, cover)
		} else {
			longVideoHTTPArchiveRoundtrip(t, f, variant, cover)
		}
		badCover := domain.DecodeRow(input)
		badCover["humanReviewed"] = true
		if w := request(f.api, "POST", run+"/cover-preview", badCover, f.cookie, f.csrf); w.Code != 400 {
			t.Fatal("cover unknown authority field accepted", w.Code)
		}
		if w := request(f.api, "POST", run+"/covers", cp, f.cookie, ""); w.Code == 200 {
			t.Fatal("cover write accepted without CSRF")
		}
	}
	if completePackage {
		if len(packageHooks) > 0 {
			packageHooks[0](t, f, live, in, selections, plan.LongVideo.Outputs, actualCovers)
		} else {
			longVideoHTTPCompletePackage(t, f, live, in, selections, plan.LongVideo.Outputs, actualCovers)
		}
	}
	if live != nil {
		live.prove(t)
	}
	if completePackage && len(packageHooks) == 0 {
		longVideoHTTPHistory(t, f, in, decode)
	}
	decode("GET", run+"/receipts/"+domain.ID()+q, nil, &recovered)
	if recovered.State != "not_found" {
		t.Fatal("missing original receipt relabelled terminal")
	}
	if w := request(f.api, "POST", run+"/adoption-preview", adopt, f.cookie, f.csrf); w.Code != 409 {
		t.Fatal("adopted source conflict not explicit", w.Code, w.Body.String())
	}
	bad := domain.DecodeRow(save)
	bad["humanReviewed"] = true
	if w := request(f.api, "POST", run+"/actions", bad, f.cookie, f.csrf); w.Code != 400 {
		t.Fatal("unknown authority field accepted", w.Code)
	}
	if w := request(f.api, "POST", run+"/actions", save, f.cookie, ""); w.Code == 200 {
		t.Fatal("write accepted without CSRF")
	}
	if w := request(f.api, "GET", run+q, nil, nil, ""); w.Code == 200 {
		t.Fatal("anonymous source read")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if w := request(f.api, "GET", run+"/receipts/"+adopt.MessageID+q, nil, f.cookie, f.csrf); w.Code == 200 {
		t.Fatal("revoked original receipt exposed")
	}
	for _, p := range []string{base + "/invocations", run + "/summary", run + "/records"} {
		if w := request(f.api, "GET", p+q, nil, f.cookie, ""); w.Code == 200 {
			t.Fatal("revoked history exposed", p)
		}
	}
	if w := request(f.api, "GET", run+"/covers"+q, nil, f.cookie, f.csrf); w.Code == 200 {
		t.Fatal("revoked cover history exposed")
	}
}

func longVideoHTTPArchiveRoundtrip(t *testing.T, f assetSearchHTTPFixture, variant domain.LongVideoOutputV1, cover harness.LongVideoCoverReceiptV1) {
	t.Helper()
	url := "/api/v1/projects/" + f.project.ID + "/export?format=zip&branchId=" + variant.BranchID
	w := request(f.api, "GET", url, nil, f.cookie, "")
	if w.Code != 200 {
		t.Fatal("independent original source ZIP", w.Code, w.Body.String())
	}
	longVideoHTTPArchiveBytesRoundtrip(t, f, variant, cover, append([]byte(nil), w.Body.Bytes()...))
}
func longVideoHTTPArchiveBytesRoundtrip(t *testing.T, f assetSearchHTTPFixture, variant domain.LongVideoOutputV1, cover harness.LongVideoCoverReceiptV1, zipBytes []byte) {
	t.Helper()
	if base := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "actual-source-"+variant.ShortKey+"-"+variant.Format+".orafo.zip"), zipBytes, 0600); e != nil {
			t.Fatal(e)
		}
	}
	z, e := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if e != nil {
		t.Fatal(e)
	}
	var snap domain.Snapshot
	var manifest archiveManifest
	hasSRT := false
	for _, entry := range z.File {
		switch entry.Name {
		case "project.orafo.json":
			raw, err := readArchiveFile(entry, maxArchiveJSON)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(raw, &snap); err != nil {
				t.Fatal(err)
			}
		case "manifest.json":
			raw, err := readArchiveFile(entry, maxArchiveJSON)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(raw, &manifest); err != nil {
				t.Fatal(err)
			}
		case "captions.srt":
			hasSRT = true
		}
	}
	if snap.Project.BranchID != variant.BranchID || len(snap.Clips) != 3 || len(snap.Captions) != 3 || len(snap.Transcripts) != 1 || len(manifest.Assets) < 4 || !hasSRT {
		t.Fatal("ZIP is not full independent editable source")
	}
	if cover.Candidate == nil || cover.Plan == nil {
		t.Fatal("actual cover proof missing before original ZIP")
	}
	assetHashes := map[string]string{}
	for _, row := range snap.Assets {
		assetHashes[domain.String(row, "id")] = domain.String(row, "sha256")
	}
	for _, item := range []struct{ id, sha string }{{cover.Candidate.AssetID, cover.Candidate.SHA256}, {cover.Candidate.FrameAssetID, cover.Candidate.Frame.SHA256}, {cover.Candidate.CropAssetID, cover.Candidate.Crop.SHA256}} {
		if assetHashes[item.id] != item.sha {
			t.Fatal("original source ZIP omitted cover or retained actual frame", item.id)
		}
	}
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	part, e := m.CreateFormFile("file", "independent-"+variant.Format+".zip")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = part.Write(zipBytes); e != nil {
		t.Fatal(e)
	}
	if e = m.Close(); e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "/api/v1/projects/import", &body)
	req.AddCookie(f.cookie)
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.Header.Set("Idempotency-Key", domain.ID())
	out := httptest.NewRecorder()
	f.api.ServeHTTP(out, req)
	project := domain.DecodeRow(asRow(t, out, 201)["project"])
	pid, bid := domain.String(project, "id"), domain.String(project, "branchId")
	imported, e := f.store.SnapshotBranch(context.Background(), f.actor, pid, bid)
	if e != nil {
		t.Fatal(e)
	}
	if pid == f.project.ID || bid == variant.BranchID || len(imported.Clips) != 3 || len(imported.Captions) != 3 || len(imported.Transcripts) != 1 || len(imported.Assets) != len(manifest.Assets) {
		t.Fatal("original HTTP import lost source graph")
	}
	importedHashes := map[string]int{}
	for _, row := range imported.Assets {
		importedHashes[domain.String(row, "sha256")]++
	}
	for _, item := range manifest.Assets {
		if importedHashes[item.SHA256] < 1 {
			t.Fatal("imported full original bytes mismatch")
		}
		importedHashes[item.SHA256]--
	}
	hasDesign := false
	for _, row := range imported.Entities {
		if domain.String(row, "type") == "design" {
			hasDesign = true
			properties := domain.DecodeRow(row["properties"])
			if domain.Number(properties, "width") != float64(cover.Plan.Width) || domain.Number(properties, "height") != float64(cover.Plan.Height) {
				t.Fatal("imported native cover design size differs")
			}
		}
	}
	if !hasDesign {
		t.Fatal("actual source ZIP lost editable Canvas graph")
	}
	if _, e = data.ValidateArchiveGraph(imported); e != nil {
		t.Fatal(e)
	}
	caption := imported.Captions[0]
	id := domain.String(caption, "id")
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: pid, BranchID: bid, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "caption.upsert", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{id: int64(domain.Number(caption, "revision"))}, Payload: mustLongVideoHTTPJSON(domain.Row{"id": id, "startTick": caption["startTick"], "endTick": caption["endTick"], "timebase": 1000, "text": "真实 ZIP 回开后的作者字幕。"})}
	command := httpLeaseCommand(t, f.api, f.cookie, f.csrf, cmd)
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+pid+"/commands", command, f.cookie, f.csrf), 200)
	changed, e := f.store.SnapshotBranch(context.Background(), f.actor, pid, bid)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, c := range changed.Captions {
		if domain.String(c, "id") == id {
			found = domain.String(c, "text") == "真实 ZIP 回开后的作者字幕。"
		}
	}
	if !found || !reflect.DeepEqual(imported.Clips, changed.Clips) || !reflect.DeepEqual(imported.Transcripts, changed.Transcripts) {
		t.Fatal("reopened caption edit affected retained source media")
	}
	longVideoHTTPSourceReedit(t, f, variant, changed)
	if dir := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		proof := domain.Row{"format": variant.Format, "sourceZIPBytes": len(zipBytes), "sourceZIPSHA256": data.Hash(string(zipBytes)), "sourceBranchId": variant.BranchID, "originalAssetSHA256": manifest.Assets[0].SHA256, "importedProjectId": pid, "importedBranchId": bid, "originalCaptionCommandId": cmd.CommandID, "editableCaptionChanged": true, "mediaClipsUnchanged": true, "actualZIPHTTP": true, "humanListeningApproved": false}
		if e = os.WriteFile(filepath.Join(dir, "archive-"+variant.ShortKey+"-"+variant.Format+"-proof.json"), mustLongVideoHTTPJSON(proof), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

// Retain actual HTTP JSON from the original route, without headers/cookies or
// credentials, for independent frontend JSON Schema validation and fixtures.
func longVideoMethodHTTPWire(t *testing.T, method, path string, input any, response json.RawMessage) {
	t.Helper()
	base := os.Getenv("ORAFO_LONG_VIDEO_WIRE")
	if base == "" {
		return
	}
	dir := filepath.Join(base, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	indexPath := filepath.Join(dir, "http-wire-index.json")
	index := []domain.Row{}
	if prior, e := os.ReadFile(indexPath); e == nil {
		if e = json.Unmarshal(prior, &index); e != nil {
			t.Fatal(e)
		}
	} else if !os.IsNotExist(e) {
		t.Fatal(e)
	}
	requestRoot, responseRoot := "", "LongVideoMethodRecordV1"
	plain := strings.Split(path, "?")[0]
	switch {
	case strings.HasSuffix(plain, "/invocations") && method == "GET":
		responseRoot = "LongVideoHistoryPageV1"
	case strings.HasSuffix(plain, "/summary"):
		responseRoot = "LongVideoHistorySummaryV1"
	case strings.HasSuffix(plain, "/records"):
		responseRoot = "LongVideoHistoryRecordsV1"
	case strings.HasSuffix(plain, "/package-preview"):
		requestRoot, responseRoot = "LongVideoPackageRequestV1", "LongVideoPackagePlanV1"
	case strings.HasSuffix(plain, "/packages"):
		requestRoot, responseRoot = "LongVideoPackagePublishHTTPV1", "LongVideoPackageReceiptV1"
	case strings.Contains(plain, "/packages/"):
		responseRoot = "LongVideoPackageReceiptV1"
	case strings.HasSuffix(plain, "/cover-preview"):
		requestRoot, responseRoot = "LongVideoCoverRequestV1", "LongVideoCoverPlanV1"
	case strings.HasSuffix(plain, "/covers") && method == "POST":
		requestRoot, responseRoot = "LongVideoCoverPlanV1", "LongVideoCoverReceiptV1"
	case strings.HasSuffix(plain, "/covers"):
		responseRoot = "LongVideoCoverCollectionV1"
	case strings.Contains(plain, "/covers/"):
		responseRoot = "LongVideoCoverReceiptV1"
	case strings.HasSuffix(plain, "/cover-review-preview"):
		requestRoot, responseRoot = "LongVideoCoverReviewPreviewRequestV1", "LongVideoCoverReviewPlanV1"
	case strings.HasSuffix(plain, "/cover-reviews"):
		requestRoot, responseRoot = "LongVideoCoverReviewRequestV1", "LongVideoCoverReviewReceiptV1"
	case strings.Contains(plain, "/cover-reviews/"):
		responseRoot = "LongVideoCoverReviewLookupV1"
	case strings.HasSuffix(plain, "/source-preview"):
		requestRoot, responseRoot = "LongVideoMethodSourcePreviewRequestV1", "LongVideoMethodSourceV1"
	case strings.HasSuffix(plain, "/adoption-preview"):
		requestRoot, responseRoot = "LongVideoMethodActionV1", "LongVideoMethodAdoptionPlanV1"
	case strings.HasSuffix(plain, "/adopt"):
		requestRoot, responseRoot = "LongVideoMethodAdoptHTTPV1", "LongVideoMethodReceiptV1"
	case strings.HasSuffix(plain, "/actions"):
		requestRoot, responseRoot = "LongVideoMethodActionV1", "LongVideoMethodReceiptV1"
	case strings.Contains(plain, "/receipts/"):
		responseRoot = "LongVideoMethodReceiptV1"
	case strings.HasSuffix(plain, "/admission"):
		responseRoot = "LongVideoMethodAdmissionV1"
	case strings.HasSuffix(plain, "/invocations"):
		requestRoot, responseRoot = "CreateLongVideoMethodInvocationV1", "LongVideoMethodAdmissionV1"
	case strings.HasSuffix(plain, "/preview"):
		requestRoot, responseRoot = "LongVideoMethodInvocationRequestV1", "LongVideoMethodPreviewV1"
	}
	ordinal := len(index) + 1
	if input != nil {
		name := fmt.Sprintf("%03d-%s-request.json", ordinal, strings.ToLower(method))
		if e := os.WriteFile(filepath.Join(dir, name), mustLongVideoHTTPJSON(input), 0600); e != nil {
			t.Fatal(e)
		}
		index = append(index, domain.Row{"path": name, "root": requestRoot, "direction": "request", "method": method, "route": plain})
	}
	name := fmt.Sprintf("%03d-%s-response.json", ordinal, strings.ToLower(method))
	if e := os.WriteFile(filepath.Join(dir, name), response, 0600); e != nil {
		t.Fatal(e)
	}
	index = append(index, domain.Row{"path": name, "root": responseRoot, "direction": "response", "method": method, "route": plain})
	if e := os.WriteFile(indexPath, mustLongVideoHTTPJSON(index), 0600); e != nil {
		t.Fatal(e)
	}
}

func mustLongVideoHTTPJSON(v any) json.RawMessage {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
