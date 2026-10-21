package harness

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// Exercise the actual command, GET review, admission, dispatch and asset sink
// together. The local provider returns technical fixtures, never creative media.
func TestFilmFixedFirstFrameSurvivesVideoAdoptionAndMovementRetake(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	x := newFilmRuntimeFixture(t)
	f, ctx := x.f, context.Background()
	var schema string
	if err := f.s.Pool.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	t.Logf("isolated PostgreSQL schema=%s", schema)

	videoPath := filepath.Join(t.TempDir(), "local-provider-fixture.mp4")
	if output, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=320x180:r=25:d=5", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", videoPath).CombinedOutput(); err != nil {
		t.Fatalf("technical video fixture: %v %s", err, output)
	}
	videoBytes, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	frameBytes := coloredPNG(t, 1024, 1024, color.NRGBA{R: 20, G: 40, B: 80, A: 255})
	frameHash := sha256.Sum256(frameBytes)
	var mu sync.Mutex
	var videoBodies []domain.Row
	var imagePosts int
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.Path == "/fixture.mp4" {
				_, _ = w.Write(videoBytes)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/v2/query/video_generation/film-retake-") {
				_ = json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": filepath.Base(r.URL.Path), "status": "succeeded", "content": domain.Row{"url": server.URL + "/fixture.mp4"}, "usage": domain.Row{"output_seconds": 5}}})
				return
			}
			http.Error(w, "unexpected local provider GET", http.StatusNotFound)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "unexpected local provider method", http.StatusMethodNotAllowed)
			return
		}
		var body domain.Row
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "invalid fixture body", http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/v2/video_generation" {
			videoBodies = append(videoBodies, body)
			_ = json.NewEncoder(w).Encode(domain.Row{"task_id": fmt.Sprintf("film-retake-%d", len(videoBodies))})
			return
		}
		imagePosts++
		_ = json.NewEncoder(w).Encode(domain.Row{"model": gateway.SeedreamEditModel, "data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(frameBytes)}}})
	}))
	t.Cleanup(server.Close)
	*f.a.Gateway = *seedreamLoopbackGateway(server)
	f.a.Gateway.Image = gateway.Channel{Endpoint: server.URL + "/image", Model: "image-01", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Video = gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	f.a.Gateway.DownloadClient = server.Client()
	f.a.Gateway.PollInterval, f.a.Gateway.VideoRetrievalTimeout = time.Millisecond, time.Second

	execute := func(t *testing.T, run Run) string {
		t.Helper()
		step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "completed" || len(step.Result.ArtifactRefs) != 1 || !strings.HasPrefix(step.Result.ArtifactRefs[0], "take:") {
			t.Fatalf("typed media execution: %+v %v", step, err)
		}
		return strings.TrimPrefix(step.Result.ArtifactRefs[0], "take:")
	}
	frameRun := f.start(t, x.request())
	frameTake := execute(t, frameRun)
	x.selectTake(t, x.shot, frameTake)
	x.reviewTake(t, x.shot, frameTake, "approved")
	bind := uuid.NewString()
	rev := x.revision(t, "creative_entities", x.shot)
	x.command(t, "reference.bind", domain.Row{"id": bind, "spec": domain.ReferenceSpec{SourceEntityID: x.shot, TargetEntityID: x.shot, Name: "固定原首帧", Role: "firstFrame", VersionPolicy: "fixed", TakeID: frameTake, SourceRevision: rev, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{x.shot: rev})

	// Read the same public GET used by the UI/CLI; do not manufacture its digest
	// or silently bind the currently selected Take to a replacement image.
	prepare := func(t *testing.T) (CreateRunRequest, FrozenReferenceInput) {
		t.Helper()
		rec := httptest.NewRecorder()
		f.svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reference-inputs?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&targetObjectId="+x.shot+"&modality=video", nil))
		var review struct {
			Ready       bool   `json:"ready"`
			BriefDigest string `json:"briefDigest"`
			References  []struct {
				Selection ReferenceInputSelection `json:"selection"`
				SourceMap FrozenReferenceInput    `json:"sourceMap"`
			} `json:"references"`
			Unsupported []domain.Row `json:"unsupported"`
			Capability  struct {
				Model string `json:"model"`
			} `json:"capability"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &review) != nil || !review.Ready || len(review.References) != 1 || len(review.Unsupported) != 0 || review.Capability.Model != "MiniMax-H3" {
			t.Fatalf("fresh fixed-frame GET: %d %s", rec.Code, rec.Body.String())
		}
		request := x.request()
		request.Modality, request.Size, request.ReferenceAssetIDs = "video", "", nil
		request.Budget.MaxImages, request.Budget.MaxVideos = 0, 1
		request.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}
		request.ReferenceInputs = []ReferenceInputSelection{review.References[0].Selection}
		request.ExpectedReferenceModel, request.ExpectedBriefDigest = review.Capability.Model, review.BriefDigest
		return request, review.References[0].SourceMap
	}
	firstRequest, original := prepare(t)
	if original.TakeID != frameTake || original.SHA256 != hex.EncodeToString(frameHash[:]) || original.AssetID == "" || original.BindingID != bind {
		t.Fatalf("preflight lost original first frame: %+v", original)
	}
	firstVideo := execute(t, f.start(t, firstRequest))
	x.selectTake(t, x.shot, firstVideo)
	assertSelection := func(t *testing.T) {
		t.Helper()
		var imageSelected, videoSelected bool
		if err := f.s.Pool.QueryRow(ctx, `SELECT (SELECT selected FROM takes WHERE id=$1),(SELECT selected FROM takes WHERE id=$2)`, frameTake, firstVideo).Scan(&imageSelected, &videoSelected); err != nil || imageSelected || !videoSelected {
			t.Fatalf("formal video adoption did not preserve its default slot: image=%v video=%v err=%v", imageSelected, videoSelected, err)
		}
	}
	assertSelection(t)
	if liveRevision := x.revision(t, "takes", frameTake); liveRevision <= original.TakeRevision {
		t.Fatalf("fixture did not exercise deselection's historical Take revision: live=%d fixed=%d", liveRevision, original.TakeRevision)
	}
	clone := func(value domain.Row) domain.Row {
		var copied domain.Row
		if err := json.Unmarshal(marshal(value), &copied); err != nil {
			t.Fatal(err)
		}
		return copied
	}
	properties := func(t *testing.T) domain.Row {
		t.Helper()
		var raw []byte
		var props domain.Row
		if err := f.s.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, x.shot).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &props); err != nil {
			t.Fatal(err)
		}
		return props
	}

	t.Run("movement-only-retake-keeps-original-unselected-frame", func(t *testing.T) {
		beforeProps := properties(t)
		before := clone(x.shotDesign)
		changed := clone(before)
		changed["camera"].(map[string]any)["movement"] = "RETAKE_ONLY_CAMERA_MOVEMENT"
		x.updateDesign(t, x.shot, changed) // full properties, current entity CAS
		actual := clone(changed)
		actual["camera"].(map[string]any)["movement"] = before["camera"].(map[string]any)["movement"]
		if !reflect.DeepEqual(actual, before) {
			t.Fatal("retake changed more than camera.movement")
		}
		afterProps := properties(t)
		afterProps["filmContinuity"].(map[string]any)["camera"].(map[string]any)["movement"] = before["camera"].(map[string]any)["movement"]
		if !reflect.DeepEqual(afterProps, beforeProps) {
			t.Fatal("CAS did not preserve the complete property map outside camera.movement")
		}
		x.shotDesign = changed
		request, pinned := prepare(t)
		if !reflect.DeepEqual(pinned, original) {
			t.Fatalf("fresh review silently replaced the fixed frame: before=%+v after=%+v", original, pinned)
		}
		run := f.start(t, request)
		if run.FilmContinuity == nil || run.FilmContinuity.Policy != "video.from-to" || len(run.ReferenceInputs) != 1 || !reflect.DeepEqual(run.ReferenceInputs[0], original) {
			t.Fatalf("new typed Run did not freeze original input: %+v", run.ReferenceInputs)
		}
		retake := execute(t, run)
		var selected bool
		if err := f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, retake).Scan(&selected); err != nil || selected || retake == firstVideo {
			t.Fatalf("retake must stay an independent candidate: selected=%v err=%v", selected, err)
		}
		attempt, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
		if err != nil || attempt.Status != "succeeded" || attempt.Request.Modality != "video" {
			t.Fatalf("retake did not persist its successful original attempt: %v", err)
		}
		// Binary input is intentionally excluded from durable Request JSON.
		// Pin identity in the saved Run and verify actual bytes at the wire below.
		saved, err := f.a.Repo.Get(ctx, run.ID)
		if err != nil || len(saved.ReferenceInputs) != 1 || !reflect.DeepEqual(saved.ReferenceInputs[0], original) {
			t.Fatalf("durable Run lost the exact original first-frame source map: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		if imagePosts != 1 || len(videoBodies) != 2 {
			t.Fatalf("unexpected extra media dispatch: image=%d video=%d", imagePosts, len(videoBodies))
		}
		for i, body := range videoBodies {
			content := filmRows(body["content"])
			if len(content) != 2 || content[1]["role"] != "first_frame" || domain.DecodeRow(content[1]["image_url"])["url"] != dataURI(frameBytes) {
				t.Fatalf("video %d did not send exact original image bytes", i+1)
			}
		}
		if !strings.Contains(domain.String(filmRows(videoBodies[1]["content"])[0], "text"), "RETAKE_ONLY_CAMERA_MOVEMENT") || strings.Contains(domain.String(filmRows(videoBodies[0]["content"])[0], "text"), "RETAKE_ONLY_CAMERA_MOVEMENT") {
			t.Fatal("second video did not consume only the new movement")
		}
		assertSelection(t)
	})

	for _, tc := range []struct {
		name   string
		mutate func(domain.Row)
	}{
		{"framing-change-rejects-old-frame", func(design domain.Row) { design["camera"].(map[string]any)["framing"] = "全景" }},
		{"start-state-change-rejects-old-frame", func(design domain.Row) {
			design["startState"].(map[string]any)["actors"].([]any)[0].(map[string]any)["pose"] = "双手扶住门框"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A previously accepted but not dispatched Run must also stop after
			// the image-stage change; a fresh digest cannot bless the old frame.
			valid, _ := prepare(t)
			pending := f.start(t, valid)
			before := clone(x.shotDesign)
			changed := clone(before)
			tc.mutate(changed)
			x.updateDesign(t, x.shot, changed)
			t.Cleanup(func() { x.updateDesign(t, x.shot, before) })
			request, pinned := prepare(t)
			if !reflect.DeepEqual(pinned, original) {
				t.Fatal("negative case replaced the source instead of testing the old frame")
			}
			response := f.send(request)
			if response.Code == http.StatusAccepted || !strings.Contains(response.Body.String(), "FILM_CONTINUITY_INVALID") || !strings.Contains(response.Body.String(), "已过期") {
				t.Fatalf("stale frame admitted: %d %s", response.Code, response.Body.String())
			}
			step, err := f.a.ExecuteStep(ctx, StepInput{RunID: pending.ID, Step: 1})
			if err != nil || step.Outcome != "blocked" || !strings.Contains(step.Reason, "FILM_CONTINUITY_INVALID") {
				t.Fatalf("stale frame dispatched after admission: %+v %v", step, err)
			}
			var runs, attempts int
			if err := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM runtime_attempts WHERE run_id IN ($1,$2))`, request.ID, pending.ID).Scan(&runs, &attempts); err != nil || runs != 0 || attempts != 0 {
				t.Fatalf("stale source persisted new Run or attempt: runs=%d attempts=%d err=%v", runs, attempts, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if imagePosts != 1 || len(videoBodies) != 2 {
				t.Fatal("stale frame reached local provider")
			}
			assertSelection(t)
		})
	}
}
