package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/artboard"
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

func TestInterviewMethodHTTPOriginalSourceAdmissionReviewAdoptionRecoveryAndRevocation(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	source, segments := interviewHTTPOriginalSource(t, f)
	proposal := domain.InterviewMethodProposalV1{SchemaVersion: 1, Title: "合成采访HTTP验收", Chapters: []domain.InterviewChapterV1{{Key: "c1", Title: "完整条件", Synopsis: "保留原适用边界与条件", SegmentIDs: []string{segments[0].ID, segments[2].ID}}, {Key: "c2", Title: "结论", Synopsis: "条件下的结论", SegmentIDs: []string{segments[3].ID}}}, Decisions: []domain.InterviewDecisionV1{}, Excerpts: []domain.InterviewExcerptV1{{Key: "e1", Title: "完整条件片段", ChapterKeys: []string{"c1", "c2"}, ContextNote: "完整条件保留"}}, Cover: domain.InterviewCoverV1{Title: "原语境仍在", Subtitle: "合成HTTP技术验收"}}
	for i, seg := range segments {
		action := "keep"
		if i == 1 {
			action = "remove"
		}
		proposal.Decisions = append(proposal.Decisions, domain.InterviewDecisionV1{SegmentID: seg.ID, Action: action, Reason: "合成夹具显式取舍"})
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := json.Marshal(proposal)
		call := gateway.ToolCall{ID: "synthetic-interview-http", Type: "function"}
		call.Function.Name = "interview_program_candidate"
		call.Function.Arguments = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}}}, "usage": domain.Row{"prompt_tokens": 12, "completion_tokens": 33}})
	}))
	t.Cleanup(provider.Close)
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
	svc := harness.NewService(f.store.Pool, nil, g)
	svc.Repo.InterviewMediaVerifier = media.InterviewSourceVerifier(f.api.Assets)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	install := domain.ID()
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, domain.InterviewMethodRefV1, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: kind, TargetRef: domain.InterviewMethodRefV1, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.InterviewMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: domain.InterviewMethodRefV1, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.InterviewMethodInputV1{Source: source, Goal: "保留语境的合成技术验收", Audience: "测试者", RequiredKeepIDs: []string{segments[3].ID}, ContextGuards: []domain.InterviewContextGuardV1{{SegmentID: segments[2].ID, RequiredSegmentIDs: []string{segments[0].ID}, Reason: "条件需要原边界"}}, MaxProgramDurationTick: 6000, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}}
	base := "/api/v1/projects/" + f.project.ID + "/interview-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	decode := func(method, path string, input, out any) {
		t.Helper()
		w := request(f.api, method, path, input, f.cookie, f.csrf)
		asRow(t, w, 200)
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("private interview content cacheable")
		}
		if out != nil {
			v := reflect.ValueOf(out).Elem()
			v.Set(reflect.Zero(v.Type()))
			if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		interviewMethodHTTPWire(t, method, path, input, json.RawMessage(w.Body.Bytes()))
	}
	var selectedSource data.InterviewSourcePreviewV1
	decode("POST", base+"/source-preview", data.InterviewSourcePreviewRequestV1{SchemaVersion: 1, BranchID: in.BranchID, TranscriptID: source.TranscriptID}, &selectedSource)
	if !selectedSource.Ready || selectedSource.Source.Selection != source || calls.Load() != 0 {
		t.Fatal("actual original source selector differs", selectedSource)
	}
	var preview harness.InterviewMethodPreviewV1
	decode("POST", base+"/preview", in, &preview)
	var admission, get harness.InterviewMethodAdmissionV1
	decode("POST", base+"/invocations", harness.CreateInterviewMethodInvocationV1{Request: in, ExpectedPreviewDigest: preview.Digest}, &admission)
	decode("GET", run+"/admission"+q, nil, &get)
	if admission.State != "accepted" || !reflect.DeepEqual(admission, get) || calls.Load() != 0 {
		t.Fatal("original admission recovery differs", admission.State)
	}
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir(), Authorize: func(ctx context.Context, ws, actor, project string) error {
		return f.store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}}
	driver := startInterviewHTTPTemporal(t, f, a, in.InvocationID)
	var e error
	if driver != nil {
		driver.pauseAfter(t, 1)
	} else {
		tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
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
	var state data.InterviewMethodRecordV1
	decode("GET", run+q, nil, &state)
	action := func(kind string) domain.InterviewMethodActionV1 {
		return domain.InterviewMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, MessageID: domain.ID(), Kind: kind, ExpectedRevision: state.Revision, DraftRevision: state.DraftRevision, DraftDigest: state.DraftDigest}
	}
	save := action("save")
	save.Origin = "model-candidate"
	save.Draft = &proposal
	var receipt data.InterviewMethodReceiptV1
	decode("POST", run+"/actions", save, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	decode("GET", run+q, nil, &state)
	review := action("review")
	review.ChecksDigest = state.ChecksDigest
	review.AcknowledgedCheckIDs = []string{}
	for _, check := range state.ReviewChecks {
		review.AcknowledgedCheckIDs = append(review.AcknowledgedCheckIDs, check.ID)
	}
	decode("POST", run+"/actions", review, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	decode("GET", run+q, nil, &state)
	adopt := action("adopt")
	var plan data.InterviewMethodAdoptionPlanV1
	decode("POST", run+"/adoption-preview", adopt, &plan)
	decode("POST", run+"/adopt", InterviewMethodAdoptHTTPV1{Plan: plan}, &receipt)
	if receipt.State != "applied" || receipt.Result == nil {
		t.Fatal(receipt)
	}
	var recovered data.InterviewMethodReceiptV1
	decode("GET", run+"/receipts/"+adopt.MessageID+q, nil, &recovered)
	if !reflect.DeepEqual(receipt, recovered) {
		t.Fatal("HTTP original receipt differs")
	}
	decode("POST", run+"/adopt", InterviewMethodAdoptHTTPV1{Plan: plan}, &recovered)
	if !reflect.DeepEqual(receipt, recovered) || calls.Load() != 1 {
		t.Fatal("explicit same operation recovery resubmitted", calls.Load())
	}
	decode("GET", run+"/receipts/"+domain.ID()+q, nil, &recovered)
	if recovered.State != "not_found" {
		t.Fatal("missing original receipt relabelled terminal")
	}
	if w := request(f.api, "POST", run+"/adoption-preview", adopt, f.cookie, f.csrf); w.Code != 409 {
		t.Fatal("adopted source conflict not explicit", w.Code, w.Body.String())
	}
	f.api.AudioDeliveryReady = func(context.Context) error { return nil }
	audioWorker := media.AudioDeliveryActivitiesV1{Store: f.store, Assets: f.api.Assets}
	packageAuditions := []data.InterviewPackageAudioSelectionV1{}
	for _, sequence := range []string{"program", "e1"} {
		var soundPlan data.InterviewMethodAudioPlanV1
		decode("POST", run+"/audio-preview", data.InterviewMethodAudioPreviewRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID(), SequenceKey: sequence}, &soundPlan)
		var sound, restoredSound data.InterviewMethodAudioReceiptV1
		decode("POST", run+"/audio", soundPlan, &sound)
		if sound.State != "accepted" || sound.Audio == nil || sound.Audio.Status != "queued" {
			t.Fatal("actual HTTP audio admission", sound)
		}
		decode("GET", run+"/audio/"+sound.OperationID+q, nil, &restoredSound)
		if !reflect.DeepEqual(sound, restoredSound) {
			t.Fatal("original HTTP sound recovery differs")
		}
		if driver != nil {
			driver.renderAudio(t, f, sound.JobID)
		} else if e = audioWorker.Execute(ctx, sound.JobID, domain.ID()); e != nil {
			t.Fatal("actual HTTP-admitted sound worker", e)
		}
		decode("GET", run+"/audio/"+sound.OperationID+q, nil, &sound)
		if sound.Audio == nil || sound.Audio.Status != "succeeded" || sound.Audio.AssetID == "" {
			t.Fatal("actual completed WAV absent", sound)
		}
		var check data.InterviewAudioReviewPlanV1
		decode("POST", run+"/audio-review-preview", data.InterviewAudioReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID(), AudioOperationID: sound.OperationID}, &check)
		ack := data.InterviewAudioReviewRequestV1{Plan: check, HeardEntireAudio: true, AcknowledgedCheckIDs: []string{}}
		for _, c := range check.Checks {
			ack.AcknowledgedCheckIDs = append(ack.AcknowledgedCheckIDs, c.ID)
		}
		unheard := ack
		unheard.HeardEntireAudio = false
		if w := request(f.api, "POST", run+"/audio-reviews", unheard, f.cookie, f.csrf); w.Code != 409 {
			t.Fatal("unheard audio must remain unreviewed", w.Code, w.Body.String())
		}
		// This is an explicit synthetic author declaration, never a real audition.
		staleQuery := check.Request
		staleQuery.OperationID = domain.ID()
		var staleCheck data.InterviewAudioReviewPlanV1
		decode("POST", run+"/audio-review-preview", staleQuery, &staleCheck)
		staleAck := ack
		staleAck.Plan = staleCheck
		var audited, reopenedAudit data.InterviewAudioReviewReceiptV1
		decode("POST", run+"/audio-reviews", ack, &audited)
		if audited.State != "applied" {
			t.Fatal(audited)
		}
		packageAuditions = append(packageAuditions, data.InterviewPackageAudioSelectionV1{SequenceKey: sequence, ReviewOperationID: audited.OperationID})
		interviewHTTPRetainActualFile(t, f, sound.Audio.AssetID, sequence+"-actual-audio.wav")
		decode("GET", run+"/audio-reviews/"+check.Request.OperationID+q, nil, &reopenedAudit)
		if !reflect.DeepEqual(audited, reopenedAudit) {
			t.Fatal("original HTTP audition recovery differs")
		}
		decode("POST", run+"/audio-reviews", ack, &reopenedAudit)
		if !reflect.DeepEqual(audited, reopenedAudit) {
			t.Fatal("original HTTP audition replay changed")
		}
		var rejected, reopenedReject data.InterviewAudioReviewReceiptV1
		decode("POST", run+"/audio-reviews", staleAck, &rejected)
		decode("GET", run+"/audio-reviews/"+staleQuery.OperationID+q, nil, &reopenedReject)
		if rejected.State != "rejected" || rejected.Request == nil || !reflect.DeepEqual(*rejected.Request, staleAck) || rejected.RecordedAt == nil || rejected.Message == "" || !reflect.DeepEqual(rejected, reopenedReject) {
			t.Fatal("HTTP lost exact stale audition rejection", rejected, reopenedReject)
		}
		decode("POST", run+"/audio-reviews", staleAck, &reopenedReject)
		if !reflect.DeepEqual(rejected, reopenedReject) {
			t.Fatal("HTTP stale audition retry changed original receipt")
		}
		freshQuery := check.Request
		freshQuery.OperationID = domain.ID()
		var freshCheck data.InterviewAudioReviewPlanV1
		decode("POST", run+"/audio-review-preview", freshQuery, &freshCheck)
		freshAck := ack
		freshAck.Plan = freshCheck
		var freshApplied data.InterviewAudioReviewReceiptV1
		decode("POST", run+"/audio-reviews", freshAck, &freshApplied)
		if freshApplied.State != "applied" {
			t.Fatal("old rejection locked out a newly verified review", freshApplied)
		}
		packageAuditions[len(packageAuditions)-1].ReviewOperationID = freshApplied.OperationID
		decode("GET", run+"/audio-reviews/"+staleQuery.OperationID+q, nil, &reopenedReject)
		if !reflect.DeepEqual(rejected, reopenedReject) {
			t.Fatal("new applied review erased old rejection")
		}
	}
	if driver == nil {
		if pending, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID}); e != nil || pending.Done {
			t.Fatal("audio and synthetic audition bypassed cover/package completion", e, pending)
		}
	} else {
		if _, done := driver.children(t); done != 1 {
			t.Fatal("audio bypassed original parent review wait", done)
		}
	}
	if directory := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR"); directory != "" {
		renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: directory}
		f.api.InterviewLocal = &harness.InterviewLocal{Repo: svc.Repo, Store: f.store, Assets: f.api.Assets, Renderer: renderer, SourceArchiveBuilder: f.api.buildArchiveFile}
		a.InterviewLocal = f.api.InterviewLocal
		var coverPlan harness.InterviewCoverPlanV1
		decode("POST", run+"/cover-preview", harness.InterviewCoverRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID()}, &coverPlan)
		var admitted, completed harness.InterviewCoverReceiptV1
		decode("POST", run+"/covers", coverPlan, &admitted)
		decode("GET", run+"/covers/"+admitted.OperationID+q, nil, &completed)
		if !reflect.DeepEqual(admitted, completed) {
			t.Fatal("original HTTP cover recovery different")
		}
		if driver != nil {
			driver.start(t)
			driver.pauseAfter(t, 2)
		} else {
			tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal("HTTP Canvas dispatch", e, tick)
			}
			if _, e = a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
				t.Fatal("HTTP actual Canvas", e)
			}
		}
		decode("GET", run+"/covers/"+admitted.OperationID+q, nil, &completed)
		if completed.Candidate == nil || completed.JobState != "delivered" {
			t.Fatal("HTTP actual PNG missing")
		}
		var cp harness.InterviewCoverReviewPlanV1
		decode("POST", run+"/cover-review-preview", harness.InterviewCoverReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID(), CoverOperationID: admitted.OperationID}, &cp)
		ack := harness.InterviewCoverReviewRequestV1{Plan: cp, ViewedActualImage: false, AcknowledgedCheckIDs: []string{"copy-complete", "legibility", "appearance"}}
		if w := request(f.api, "POST", run+"/cover-reviews", ack, f.cookie, f.csrf); w.Code != 409 {
			t.Fatal("unviewed cover falsely confirmed", w.Code, w.Body.String())
		}
		// Synthetic author declaration only; this test has no human visual review.
		ack.ViewedActualImage = true
		staleQuery := cp.Request
		staleQuery.OperationID = domain.ID()
		var staleCheck harness.InterviewCoverReviewPlanV1
		decode("POST", run+"/cover-review-preview", staleQuery, &staleCheck)
		staleAck := ack
		staleAck.Plan = staleCheck
		var reviewed, restored harness.InterviewCoverReviewReceiptV1
		decode("POST", run+"/cover-reviews", ack, &reviewed)
		decode("GET", run+"/cover-reviews/"+cp.Request.OperationID+q, nil, &restored)
		if !reflect.DeepEqual(reviewed, restored) {
			t.Fatal("original HTTP cover review differs")
		}
		var rejected, reopenedReject harness.InterviewCoverReviewReceiptV1
		decode("POST", run+"/cover-reviews", staleAck, &rejected)
		decode("GET", run+"/cover-reviews/"+staleQuery.OperationID+q, nil, &reopenedReject)
		if rejected.State != "rejected" || rejected.Request == nil || !reflect.DeepEqual(*rejected.Request, staleAck) || rejected.RecordedAt == nil || rejected.Message == "" || !reflect.DeepEqual(rejected, reopenedReject) {
			t.Fatal("HTTP lost exact stale cover rejection", rejected, reopenedReject)
		}
		decode("POST", run+"/cover-reviews", staleAck, &reopenedReject)
		if !reflect.DeepEqual(rejected, reopenedReject) {
			t.Fatal("HTTP stale cover retry changed original receipt")
		}
		freshQuery := cp.Request
		freshQuery.OperationID = domain.ID()
		var freshCheck harness.InterviewCoverReviewPlanV1
		decode("POST", run+"/cover-review-preview", freshQuery, &freshCheck)
		freshAck := ack
		freshAck.Plan = freshCheck
		var freshApplied harness.InterviewCoverReviewReceiptV1
		decode("POST", run+"/cover-reviews", freshAck, &freshApplied)
		if freshApplied.State != "applied" {
			t.Fatal("old cover rejection locked out a newly verified review", freshApplied)
		}
		decode("GET", run+"/cover-reviews/"+staleQuery.OperationID+q, nil, &reopenedReject)
		if !reflect.DeepEqual(rejected, reopenedReject) {
			t.Fatal("new applied cover review erased old rejection")
		}
		for _, branch := range []string{plan.Interview.ProgramBranchID, plan.Interview.Excerpts[0].BranchID} {
			interviewHTTPActualArchiveRoundTrip(t, f, branch, branch == plan.Interview.ProgramBranchID, completed.Candidate.SHA256)
		}
		interviewHTTPRetainActualFile(t, f, completed.Candidate.AssetID, "actual-canvas-cover.png")
		interviewHTTPFixedPackage(t, f, a, in, packageAuditions, freshApplied.OperationID, decode)
		if driver != nil {
			driver.prove(t)
		}
		interviewHTTPHistory(t, f, in, decode)
		f.api.InterviewLocal = nil
		decode("POST", run+"/cover-reviews", ack, &restored)
		if !reflect.DeepEqual(reviewed, restored) {
			t.Fatal("unconfigured renderer blocked historical receipt")
		}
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
}

// This crosses the original HTTP ZIP writer, multipart reader, asset-byte
// validator and ImportProject, then renders the imported editable timeline.
func interviewHTTPActualArchiveRoundTrip(t *testing.T, f assetSearchHTTPFixture, branch string, coverExpected bool, coverSHA string) {
	t.Helper()
	ctx := context.Background()
	original, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	archive := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/export?format=zip&branchId="+branch, nil, f.cookie, f.csrf)
	if archive.Code != 200 || archive.Header().Get("Content-Type") != "application/zip" {
		t.Fatal("original complete branch ZIP", archive.Code, archive.Body.String())
	}
	loaded := asRow(t, importRequest(f.api, archive.Body.Bytes(), "合成访谈原ZIP回开", domain.ID(), f.cookie, f.csrf), 201)
	project := domain.DecodeRow(loaded["project"])
	id := domain.String(project, "id")
	if id == f.project.ID {
		t.Fatal("ZIP import reused project authority")
	}
	reopened, e := f.store.Snapshot(ctx, f.actor, id)
	if e != nil {
		t.Fatal(e)
	}
	if len(reopened.Clips) != len(original.Clips) || len(reopened.Captions) != len(original.Captions) || len(reopened.PaperEdits) != 1 || len(reopened.Transcripts) != len(original.Transcripts) {
		t.Fatal("actual ZIP lost editable graph")
	}
	captionText := map[int64]string{}
	for _, c := range original.Captions {
		captionText[int64(domain.Number(c, "startTick"))] = domain.String(c, "text")
	}
	for _, c := range reopened.Captions {
		if captionText[int64(domain.Number(c, "startTick"))] != domain.String(c, "text") {
			t.Fatal("actual ZIP changed timed caption")
		}
	}
	if coverExpected {
		found := false
		for _, asset := range reopened.Assets {
			found = found || domain.String(asset, "sha256") == coverSHA
		}
		if !found {
			t.Fatal("actual PNG omitted by original ZIP/import")
		}
	}
	service := media.NewPlanService(f.store, f.api.Assets)
	defer service.Close()
	pcm := func(project, branch, label string) []byte {
		_, plan, e := service.CompileAudioDelivery(ctx, f.actor, project, branch)
		if e != nil {
			t.Fatal(e)
		}
		file := filepath.Join(t.TempDir(), label+".wav")
		if _, e = media.RenderAudioDeliveryV1(ctx, plan, service.Resolver(f.actor), file); e != nil {
			t.Fatal(e)
		}
		raw, e := exec.Command("ffmpeg", "-v", "error", "-i", file, "-f", "s24le", "-acodec", "pcm_s24le", "-ac", "2", "-ar", "48000", "-").Output()
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	if !bytes.Equal(pcm(f.project.ID, branch, "original"), pcm(id, reopened.Project.BranchID, "reopened")) {
		t.Fatal("actual source ZIP changed full programme PCM")
	}
	if root := os.Getenv("ORAFO_INTERVIEW_WIRE"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		key := "excerpt"
		if coverExpected {
			key = "program"
		}
		if e = os.WriteFile(filepath.Join(dir, key+"-actual-source.orafo.zip"), archive.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

// Retain actual HTTP JSON from the original route, without headers/cookies or
// credentials, for independent frontend JSON Schema validation and fixtures.
func interviewMethodHTTPWire(t *testing.T, method, path string, input any, response json.RawMessage) {
	t.Helper()
	base := os.Getenv("ORAFO_INTERVIEW_WIRE")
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
	requestRoot, responseRoot := "", "InterviewMethodRecordV1"
	plain := strings.Split(path, "?")[0]
	switch {
	case strings.HasSuffix(plain, "/records"):
		responseRoot = "InterviewHistoryRecordsV1"
	case method == "GET" && strings.HasSuffix(plain, "/invocations"):
		responseRoot = "InterviewHistoryPageV1"
	case strings.HasSuffix(plain, "/package-preview"):
		requestRoot, responseRoot = "InterviewPackageRequestV1", "InterviewPackagePlanV1"
	case strings.HasSuffix(plain, "/packages"):
		requestRoot, responseRoot = "InterviewPackagePublishHTTPV1", "InterviewPackageReceiptV1"
	case strings.Contains(plain, "/packages/"):
		responseRoot = "InterviewPackageReceiptV1"
	case strings.HasSuffix(plain, "/cover-review-preview"):
		requestRoot, responseRoot = "InterviewCoverReviewPreviewRequestV1", "InterviewCoverReviewPlanV1"
	case strings.HasSuffix(plain, "/cover-reviews"):
		requestRoot, responseRoot = "InterviewCoverReviewRequestV1", "InterviewCoverReviewReceiptV1"
	case strings.Contains(plain, "/cover-reviews/"):
		responseRoot = "InterviewCoverReviewReceiptV1"
	case strings.HasSuffix(plain, "/cover-preview"):
		requestRoot, responseRoot = "InterviewCoverRequestV1", "InterviewCoverPlanV1"
	case strings.HasSuffix(plain, "/covers"):
		requestRoot, responseRoot = "InterviewCoverPlanV1", "InterviewCoverReceiptV1"
	case strings.Contains(plain, "/covers/"):
		responseRoot = "InterviewCoverReceiptV1"
	case strings.HasSuffix(plain, "/audio-review-preview"):
		requestRoot, responseRoot = "InterviewAudioReviewPreviewRequestV1", "InterviewAudioReviewPlanV1"
	case strings.HasSuffix(plain, "/audio-reviews"):
		requestRoot, responseRoot = "InterviewAudioReviewRequestV1", "InterviewAudioReviewReceiptV1"
	case strings.Contains(plain, "/audio-reviews/"):
		responseRoot = "InterviewAudioReviewReceiptV1"
	case strings.HasSuffix(plain, "/audio-preview"):
		requestRoot, responseRoot = "InterviewMethodAudioPreviewRequestV1", "InterviewMethodAudioPlanV1"
	case strings.HasSuffix(plain, "/audio"):
		requestRoot, responseRoot = "InterviewMethodAudioPlanV1", "InterviewMethodAudioReceiptV1"
	case strings.Contains(plain, "/audio/"):
		responseRoot = "InterviewMethodAudioReceiptV1"
	case strings.HasSuffix(plain, "/source-preview"):
		requestRoot, responseRoot = "InterviewSourcePreviewRequestV1", "InterviewSourcePreviewV1"
	case strings.HasSuffix(plain, "/adoption-preview"):
		requestRoot, responseRoot = "InterviewMethodActionV1", "InterviewMethodAdoptionPlanV1"
	case strings.HasSuffix(plain, "/adopt"):
		requestRoot, responseRoot = "InterviewMethodAdoptHTTPV1", "InterviewMethodReceiptV1"
	case strings.HasSuffix(plain, "/actions"):
		requestRoot, responseRoot = "InterviewMethodActionV1", "InterviewMethodReceiptV1"
	case strings.Contains(plain, "/receipts/"):
		responseRoot = "InterviewMethodReceiptV1"
	case strings.HasSuffix(plain, "/admission"):
		responseRoot = "InterviewMethodAdmissionV1"
	case strings.HasSuffix(plain, "/invocations"):
		requestRoot, responseRoot = "CreateInterviewMethodInvocationV1", "InterviewMethodAdmissionV1"
	case strings.HasSuffix(plain, "/preview"):
		requestRoot, responseRoot = "InterviewMethodInvocationRequestV1", "InterviewMethodPreviewV1"
	}
	ordinal := len(index) + 1
	if input != nil {
		name := fmt.Sprintf("%03d-%s-request.json", ordinal, strings.ToLower(method))
		if e := os.WriteFile(filepath.Join(dir, name), mustComicJSON(input), 0600); e != nil {
			t.Fatal(e)
		}
		index = append(index, domain.Row{"path": name, "root": requestRoot, "direction": "request", "method": method, "route": plain})
	}
	name := fmt.Sprintf("%03d-%s-response.json", ordinal, strings.ToLower(method))
	if e := os.WriteFile(filepath.Join(dir, name), response, 0600); e != nil {
		t.Fatal(e)
	}
	index = append(index, domain.Row{"path": name, "root": responseRoot, "direction": "response", "method": method, "route": plain})
	if e := os.WriteFile(indexPath, mustComicJSON(index), 0600); e != nil {
		t.Fatal(e)
	}
}

// The original ASR job/normalizer and author commands execute; the provider
// response and explicit author check operations are synthetic fixture data.
type interviewHTTPASR struct{ calls int }

func (*interviewHTTPASR) ValidateTranscription(in gateway.TranscriptionInput) error {
	if in.DurationMillis != 8000 || len(in.Data) < 256000 || string(in.Data[:4]) != "RIFF" {
		return domain.E("synthetic_fixture_invalid", "actual normalized source differs")
	}
	return nil
}
func (p *interviewHTTPASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls++
	d := gateway.Transcript{Text: "合成原始四句转录", Duration: 8, Speakers: 1, ProviderRequestID: "synthetic-interview-http-asr"}
	for i, text := range []string{"仅适用于本次合成测试。", "重复说明可以删除。", "必须先核对原录音。", "条件成立方可采用。"} {
		d.Segments = append(d.Segments, gateway.TranscriptSegment{ID: i, Start: float64(i * 2), End: float64((i + 1) * 2), Text: text, Speaker: "speaker1"})
	}
	return d, nil
}
func interviewHTTPOriginalSource(t *testing.T, f assetSearchHTTPFixture) (domain.InterviewMethodSourceSelectionV1, []domain.TranscriptSegment) {
	t.Helper()
	ctx := context.Background()
	entity := domain.ID()
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: mustComicJSON(domain.Row{"id": entity, "type": "audio", "title": "合成原录音"})}
	if _, e := f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	wav := make([]byte, 44+8000*48)
	copy(wav[:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], 24000)
	binary.LittleEndian.PutUint32(wav[28:32], 48000)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	for i := 44; i < len(wav); i += 2 {
		binary.LittleEndian.PutUint16(wav[i:], uint16(i%16000))
	}
	_, take, e := f.api.Assets.RegisterOperationInBranch(ctx, f.actor, f.project.ID, f.project.BranchID, entity, domain.ID(), "synthetic-original.wav", "audio/wav", bytes.NewReader(wav))
	if e != nil {
		t.Fatal(e)
	}
	var rev int64
	if e = f.store.Pool.QueryRow(ctx, "SELECT revision FROM creative_entities WHERE id=$1", entity).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	tr := domain.ID()
	c.CommandID = tr
	c.Type = "transcript.start"
	c.Scope.EntityIDs = []string{entity}
	c.ExpectedRevisions = map[string]int64{entity: rev, take.ID: take.Revision}
	c.Payload = mustComicJSON(domain.Row{"entityId": entity, "takeId": take.ID, "startTick": 0, "endTick": 8000, "language": "zh", "granularity": "sentence"})
	if _, e = f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	asr := &interviewHTTPASR{}
	worker := &transcription.Activities{Store: f.store, Assets: f.api.Assets, Gateway: asr, SpoolRoot: t.TempDir()}
	if e = worker.Execute(ctx, tr); e != nil {
		t.Fatal(e)
	}
	if e = worker.Execute(ctx, tr); e != nil || asr.calls != 1 {
		t.Fatal("original ASR replay repeated", e, asr.calls)
	}
	var raw []byte
	if e = f.store.Pool.QueryRow(ctx, "SELECT document FROM transcripts WHERE id=$1", tr).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var d domain.TranscriptDocument
	if e = json.Unmarshal(raw, &d); e != nil {
		t.Fatal(e)
	}
	patches := []domain.TranscriptSegmentPatch{}
	for _, seg := range d.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: seg.ID, ConfirmTiming: true})
	}
	c.CommandID = domain.ID()
	c.Type = "transcript.correct"
	c.ExpectedRevisions = map[string]int64{tr: 1}
	c.Payload = mustComicJSON(domain.Row{"id": tr, "patches": patches, "reason": "合成作者校时命令，非真实回听"})
	if _, e = f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	for i := range d.Speakers {
		d.Speakers[i].Confirmed = true
		d.Speakers[i].Label = "合成受访者"
	}
	c.CommandID = domain.ID()
	c.Type = "transcript.speakers"
	c.ExpectedRevisions = map[string]int64{tr: 2}
	c.Payload = mustComicJSON(domain.Row{"id": tr, "speakers": d.Speakers, "reason": "合成身份确认命令"})
	if _, e = f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	if e = f.store.Pool.QueryRow(ctx, "SELECT document FROM transcripts WHERE id=$1", tr).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, &d); e != nil {
		t.Fatal(e)
	}
	var hash string
	if e = f.store.Pool.QueryRow(ctx, "SELECT source->>'sha256' FROM transcripts WHERE id=$1", tr).Scan(&hash); e != nil {
		t.Fatal(e)
	}
	return domain.InterviewMethodSourceSelectionV1{TranscriptID: tr, Revision: 3, DocumentSHA256: domain.InterviewMethodHash(d), MediaSHA256: hash}, d.Segments
}
