package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func storyItemAction(t *testing.T, f *promptFixture, parent string, index int) domain.StoryMethodActionIdentityV1 {
	t.Helper()
	v, e := f.a.Repo.StoryMethodInvocation(context.Background(), f.scope, parent)
	if e != nil {
		t.Fatal(e)
	}
	g := v.Groups[index]
	if len(g.Items) != 1 {
		t.Fatal("expected one actual test item", g)
	}
	i := g.Items[0]
	return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: parent, MessageID: domain.ID(), BranchID: f.scope.BranchID, GroupID: g.ID, ItemID: i.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: i.Revision, Generation: i.Generation, SourceDigest: v.SourceDigest}
}

// Runs the real Gateway, AssetSink and original Production completion adapter.
// SetState below is an explicit workflow-state fixture, not a Temporal claim.
func storyActualMediaAndAccept(t *testing.T, f *promptFixture, parent string, index int, request StoryMethodMediaRequestV1, role string) StoryMethodCandidateReceiptV1 {
	t.Helper()
	ctx := context.Background()
	preview, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
	if e != nil {
		t.Fatal("preview", e)
	}
	admitted, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: preview.Digest})
	if e != nil || admitted.State != "applied" {
		t.Fatal("admission", admitted, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: parent})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal("dispatch", tick, e)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running, Reason: "explicit workflow state fixture"}); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || len(result.Result.ArtifactRefs) != 1 {
		t.Fatal("actual provider fixture", result, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded, Reason: "original actual candidate stored"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	cr := StoryMethodCandidateRequestV1{Action: storyItemAction(t, f, parent, index), RunID: d.RunID, TakeID: strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")}
	check, e := f.svc.CheckStoryMethodCandidate(ctx, f.scope, cr)
	if e != nil || !check.Ready || check.Role != role {
		t.Fatal("actual candidate check", check, e)
	}
	accepted, e := f.svc.AcceptStoryMethodCandidate(ctx, f.scope, AcceptStoryMethodCandidateV1{Request: cr, ExpectedCheckerDigest: check.Digest, Reason: "明确核对这一份真实字节候选；合成媒体仅验证执行合同"})
	if e != nil || accepted.State != "applied" {
		t.Fatal(accepted, e)
	}
	original, e := f.a.Repo.StoryMethodCandidateReceipt(ctx, f.scope, parent, cr.Action.MessageID)
	if e != nil || !reflect.DeepEqual(accepted, original) {
		t.Fatal("original accept GET", e)
	}
	return accepted
}

func storyAcceptActualGroup(t *testing.T, f *promptFixture, parent string, index int) {
	t.Helper()
	ctx := context.Background()
	a := storyGroupAction(t, f, parent, index)
	check, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, a, false)
	if e != nil || !check.Ready {
		t.Fatal("group", check, e)
	}
	if _, e = f.svc.ApplyStoryMethodGroup(ctx, f.scope, StoryMethodGroupRequestV1{Action: a, Kind: "accept-group", CheckerDigest: check.Digest, Reason: "逐份核对本组实际输出并明确继续"}); e != nil {
		t.Fatal(e)
	}
}

func storyAdoptActualResult(t *testing.T, f *promptFixture, parent string, index int, result string) {
	t.Helper()
	ctx := context.Background()
	request := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, parent, index), Operation: domain.StoryMethodStructureOperationV1{Kind: "take-select", Adopt: &domain.StoryMethodAdoptV1{ResultID: result}}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil || plan.Command.Type != "take.select" {
		t.Fatal("explicit adoption plan", e)
	}
	accepted, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
	if e != nil || accepted.State != "applied" {
		t.Fatal("explicit adoption", accepted, e)
	}
	read, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, parent, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(accepted, read) {
		t.Fatal("adoption exact GET", e)
	}
}

func TestStoryMethodPGFirstFrameOriginalBindingActualVideoAndHumanGate(t *testing.T) {
	storyVisualEditChain(t, "voice")
}
func TestStoryMethodPGSilentRouteExplicitRealTimelineNoFakeAudio(t *testing.T) {
	storyVisualEditChain(t, "silent")
}
func storyVisualEditChain(t *testing.T, sound string, after ...func(*promptFixture, string)) {
	ctx := context.Background()
	videoPath := filepath.Join(t.TempDir(), "sample.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x192:rate=25:duration=4", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=4", "-map", "0:v:0", "-map", "1:a:0", "-c:v", "libx264", "-threads", "1", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", videoPath)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal("actual local FFmpeg required", e, string(b))
	}
	video, e := os.ReadFile(videoPath)
	if e != nil {
		t.Fatal(e)
	}
	var pngBytes bytes.Buffer
	if e = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1536, 1024))); e != nil {
		t.Fatal(e)
	}
	var images, videos, queries, speeches atomic.Int32
	wav := make([]byte, 44+3880*48)
	copy(wav, mediaTestWAV()[:44])
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	for i := 44; i+1 < len(wav); i += 2 {
		binary.LittleEndian.PutUint16(wav[i:i+2], uint16(i%4000))
	}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" {
			var body map[string]any
			if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
				t.Error(e)
			}
			if r.URL.Path == "/v2/video_generation" {
				videos.Add(1)
				if body["duration"] != float64(4) || body["resolution"] != "768P" || body["ratio"] != "adaptive" {
					t.Error("wrong actual video controls", body)
				}
				b, _ := json.Marshal(body)
				if !strings.Contains(string(b), "data:image/png;base64,") {
					t.Error("fixed first-frame actual bytes absent")
				}
				json.NewEncoder(w).Encode(map[string]any{"task_id": "12345"})
				return
			}
			if r.URL.Path == "/api/v1/services/aigc/multimodal-generation/generation" {
				speeches.Add(1)
				input, _ := body["input"].(map[string]any)
				if input["text"] != "她在渡口举起伞。" {
					t.Error("speech input was not original saved sentence", body)
				}
				json.NewEncoder(w).Encode(map[string]any{"request_id": "story-speech-fixture", "output": map[string]any{"audio": map[string]any{"url": server.URL + "/audio.wav"}}})
				return
			}
			images.Add(1)
			if images.Load() == 2 {
				b, _ := json.Marshal(body)
				if !strings.Contains(string(b), "data:image/png;base64,") {
					t.Error("accepted character direction bytes absent in first-frame input")
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v2/query/") {
			queries.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "12345", "status": "succeeded", "content": map[string]any{"url": server.URL + "/result.mp4"}, "usage": map[string]any{"output_seconds": 4}}})
			return
		}
		if r.URL.Path == "/result.mp4" {
			w.Header().Set("Content-Type", "video/mp4")
			w.Write(video)
			return
		}
		if r.URL.Path == "/audio.wav" {
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(wav)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	f, in, direction := storyDirectionReadyRouteFixture(t, sound, func(f *promptFixture) {
		f.a.Gateway.Image.Endpoint = server.URL
		f.a.Gateway.Video.Endpoint = server.URL + "/v1"
		f.a.Gateway.Speech.Endpoint = server.URL
		f.a.Gateway.Client = server.Client()
		f.a.Gateway.DownloadClient = server.Client()
		f.a.Gateway.PollInterval = time.Millisecond
	})
	directionResult := storyActualMediaAndAccept(t, f, in.InvocationID, 1, direction, "direction")
	storyAdoptActualResult(t, f, in.InvocationID, 1, directionResult.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	verifyStorySampleChoice(t, f, in.InvocationID)
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot := v.Source.OrderedShots[0].Entity
	directionBinding := domain.ID()
	directionRequest := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-direction", Direction: &domain.StoryMethodFirstFrameV1{BindingID: directionBinding, ResultID: directionResult.ResultID, Name: "原文角色已确认方向"}}}
	directionPlan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, directionRequest)
	if e != nil {
		t.Fatal("direction binding preview", e)
	}
	if receipt, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: directionPlan}); e != nil || receipt.State != "applied" {
		t.Fatal("direction binding apply", receipt, e)
	}
	first := StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "依人工原稿与已确认方向制作这一镜首帧，保持深蓝雨伞", Size: "1536x1024", ImageBinding: &domain.FilmRevisionRefV1{ID: directionBinding, Revision: 1}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
	accepted := storyActualMediaAndAccept(t, f, in.InvocationID, 2, first, "first-frame")
	v, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || v.Groups[2].Items[0].State != "waiting_input" || v.Groups[2].Items[0].SelectedResultID != nil {
		t.Fatal("first-frame was final video", v.Groups[2], e)
	}
	missing, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, storyGroupAction(t, f, in.InvocationID, 2), false)
	if e != nil || missing.Ready {
		t.Fatal("first-frame passed video group", missing, e)
	}
	secondImage := first
	secondImage.Action = storyItemAction(t, f, in.InvocationID, 2)
	if _, e = f.svc.PreviewStoryMethodMedia(ctx, f.scope, secondImage); e == nil {
		t.Fatal("accepted first-frame silently regenerated")
	}
	retire := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-retire", RetireReference: &domain.StoryMethodReferenceRetireV1{BindingID: directionBinding, Revision: 1, Reason: "本镜首帧已核对，下一次视频明确只使用该首帧；保留原人物方向引用记录"}}}
	retirePlan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, retire)
	if e != nil {
		t.Fatal("explicit prior reference retirement preview", e)
	}
	if receipt, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: retirePlan}); e != nil || receipt.State != "applied" {
		t.Fatal("explicit prior reference retirement", receipt, e)
	}
	bindingID := domain.ID()
	bind := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-first-frame", FirstFrame: &domain.StoryMethodFirstFrameV1{BindingID: bindingID, ResultID: accepted.ResultID, Name: "作者确认的本镜首帧"}}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, bind)
	if e != nil || plan.Command.Type != "reference.bind" {
		t.Fatal("original bind preview", plan, e)
	}
	received, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
	if e != nil || received.State != "applied" {
		t.Fatal("original bind apply", received, e)
	}
	original, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, in.InvocationID, bind.Action.MessageID)
	if e != nil || !reflect.DeepEqual(received, original) {
		t.Fatal("binding GET changed", e)
	}
	var binding domain.FilmRevisionRefV1
	binding.ID = bindingID
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM reference_bindings WHERE id=$1`, bindingID).Scan(&binding.Revision); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot = v.Source.OrderedShots[0].Entity
	movie := StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "video", Prompt: "按本镜已接收的真实首帧延续举伞动作", ImageBinding: &binding, Video: &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "adaptive"}}, Budget: Budget{MaxSteps: 1, MaxVideos: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
	final := storyActualMediaAndAccept(t, f, in.InvocationID, 2, movie, "shot")
	if final.Checker.DurationMS != 4000 || final.Checker.Width != 320 || final.Checker.Height != 192 || final.Checker.SHA256 != imageHash(video) {
		t.Fatal("actual decoded video facts lost", final.Checker)
	}
	missing, e = f.svc.CheckStoryMethodGroup(ctx, f.scope, storyGroupAction(t, f, in.InvocationID, 2), false)
	if e != nil || missing.Ready {
		t.Fatal("unadopted video passed", missing, e)
	}
	storyAdoptActualResult(t, f, in.InvocationID, 2, final.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 2)
	originalFrame, e := f.a.Repo.StoryMethodCandidateReceipt(ctx, f.scope, in.InvocationID, accepted.MessageID)
	if e != nil || !reflect.DeepEqual(originalFrame, accepted) {
		t.Fatal("video changed human first-frame acceptance", e)
	}
	if images.Load() != 2 || videos.Load() != 1 || queries.Load() != 1 {
		t.Fatal("extra provider operation", images.Load(), videos.Load(), queries.Load())
	}
	var operationCount, resultCount int
	if e = f.s.Pool.QueryRow(ctx, `SELECT jsonb_array_length(operation_ids),jsonb_array_length(result_ids) FROM story_method_item_generations WHERE item_id=$1 AND generation=1`, movie.Action.ItemID).Scan(&operationCount, &resultCount); e != nil || operationCount != 6 || resultCount != 2 {
		t.Fatal("first-frame/binding/video history lost", operationCount, resultCount, e)
	}
	var runsBefore, takesBefore int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM takes)`).Scan(&runsBefore, &takesBefore); e != nil {
		t.Fatal(e)
	}
	beforeReuse, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	reuse := domain.StoryMethodReuseRequestV1{Action: storyItemAction(t, f, in.InvocationID, 3), ResultID: accepted.ResultID, Reason: "明确将已核对样片用于原稿中同一镜头，保留原候选和采用"}
	if _, e = f.svc.ReuseStoryMethodSample(ctx, f.scope, reuse); e == nil {
		t.Fatal("first-frame reused as final shot")
	}
	reuse.ResultID = final.ResultID
	reused, e := f.svc.ReuseStoryMethodSample(ctx, f.scope, reuse)
	if e != nil || reused.State != "applied" || reused.Original.Request.RunID != final.Request.Request.RunID {
		t.Fatal("same actual sample reuse", reused, e)
	}
	readReuse, e := f.a.Repo.StoryMethodReuseReceipt(ctx, f.scope, in.InvocationID, reuse.Action.MessageID)
	if e != nil || !reflect.DeepEqual(readReuse, reused) {
		t.Fatal("reuse original GET", e)
	}
	replayed, e := f.svc.ReuseStoryMethodSample(ctx, f.scope, reuse)
	if e != nil || !reflect.DeepEqual(replayed, reused) {
		t.Fatal("reuse original retry", e)
	}
	changed := reuse
	changed.Reason = "changed"
	if _, e = f.svc.ReuseStoryMethodSample(ctx, f.scope, changed); e == nil {
		t.Fatal("same reuse ID changed body")
	}
	afterReuse, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(beforeReuse.Groups[:3], afterReuse.Groups[:3]) {
		t.Fatal("reuse changed confirmed upstream", e)
	}
	missing, e = f.svc.CheckStoryMethodGroup(ctx, f.scope, storyGroupAction(t, f, in.InvocationID, 3), false)
	if e != nil || missing.Ready {
		t.Fatal("no actual coverage confirmation passed", missing, e)
	}
	for _, link := range afterReuse.Source.OrderedShots[0].Links {
		if link.Deleted {
			continue
		}
		request := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 3), Operation: domain.StoryMethodStructureOperationV1{Kind: "coverage-confirm", Coverage: &domain.StoryMethodCoverageV1{ResultID: final.ResultID, LinkID: link.ID, Reason: "已回看实际样片，举伞动作对应这条真实原文要求"}}}
		plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if e != nil || plan.Command.Type != "coverage.confirm" {
			t.Fatal("actual coverage preview", e)
		}
		applied, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
		if e != nil || applied.State != "applied" {
			t.Fatal("actual coverage apply", applied, e)
		}
		read, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, in.InvocationID, request.Action.MessageID)
		if e != nil || !reflect.DeepEqual(applied, read) {
			t.Fatal("actual coverage GET", e)
		}
	}
	storyAcceptActualGroup(t, f, in.InvocationID, 3)
	var runsAfter, takesAfter int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM takes)`).Scan(&runsAfter, &takesAfter); e != nil || runsBefore != runsAfter || takesBefore != takesAfter || images.Load() != 2 || videos.Load() != 1 {
		t.Fatal("reuse or coverage generated extra work", runsBefore, runsAfter, takesBefore, takesAfter, e)
	}
	completeVisual, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || completeVisual.Groups[3].State != "accepted" || completeVisual.Groups[4].State != "waiting_input" || completeVisual.Source.CoverageReviewRequired || !reflect.DeepEqual(beforeReuse.Groups[:3], completeVisual.Groups[:3]) {
		t.Fatal("actual visual coverage not complete or upstream changed", completeVisual, e)
	}
	wantSpeech := int32(1)
	if sound == "silent" {
		wantSpeech = 0
		storyVerifySilentEdit(t, f, in.InvocationID, shot.ID, final.Checker.Request.TakeID)
	} else {
		storyVerifyEditPrimitives(t, f, in.InvocationID, shot.ID, final.Checker.Request.TakeID)
	}
	if speeches.Load() != wantSpeech || images.Load() != 2 || videos.Load() != 1 {
		t.Fatal("speech assembly replay invoked extra provider", speeches.Load(), images.Load(), videos.Load())
	}
	for _, next := range after {
		next(f, in.InvocationID)
	}
}
