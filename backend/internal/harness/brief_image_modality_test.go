package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// This reference is historical frame guidance. Its old composition must not
// become a fourth Seedream input or override a newly requested camera action.
const oldFirstFrameText = "OLD_FIXED_FRAME_COMPOSITION_ONLY\nOLD_FIXED_FRAME_FAST_ACTION_ONLY"
const oldFirstFrameName = "OLD_FIXED_FRAME_BINDING_ONLY"

func fixedVideoModalityFixture(t *testing.T) *refRuntimeFixture {
	t.Helper()
	f := newRefRuntimeFixture(t, "fixed")
	ctx := context.Background()
	var sourceRevision int64
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.source).Scan(&sourceRevision); err != nil {
		t.Fatal(err)
	}
	f.command(t, "entity.update", domain.Row{"id": f.source, "content": oldFirstFrameText}, map[string]int64{f.source: sourceRevision})
	// Use a real shot target rather than the generic note fixture.
	f.target = uuid.NewString()
	f.command(t, "entity.create", domain.Row{"id": f.target, "type": "shot", "title": "第三镜", "content": "当前镜头正文，保持已采用人物", "properties": domain.Row{"durationSeconds": 5}}, nil)
	var raw []byte
	var spec domain.ReferenceSpec
	if err := f.s.Pool.QueryRow(ctx, `SELECT spec FROM reference_bindings WHERE id=$1`, f.binding).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.source).Scan(&sourceRevision); err != nil {
		t.Fatal(err)
	}
	spec.Role, spec.Name, spec.TargetEntityID, spec.SourceRevision = "firstFrame", oldFirstFrameName, f.target, sourceRevision
	f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 1, f.source: sourceRevision})
	return f
}

func TestFixedVideoFrameDoesNotPolluteRepaintPlanningOrNewVideoAction(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	f := fixedVideoModalityFixture(t)
	ctx := context.Background()
	// The generic reference fixture's output sink assumes one target. Give its
	// project-level text output an explicit fixture destination only after the
	// real empty-scope prompt has compiled and reached the provider.
	sink := f.a.Sink
	f.a.Sink = func(c context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		if len(run.Scope.ObjectIDs) == 0 {
			run.Scope.ObjectIDs = []string{f.target}
		}
		return sink(c, run, op, file)
	}
	var bindingBefore string
	if err := f.s.Pool.QueryRow(ctx, `SELECT row_to_json(b)::text FROM reference_bindings b WHERE id=$1`, f.binding).Scan(&bindingBefore); err != nil {
		t.Fatal(err)
	}
	var mutex sync.Mutex
	var imageBodies, textBodies, videoBodies []domain.Row
	output := coloredPNG(t, 1024, 1024, color.NRGBA{R: 20, G: 90, B: 30, A: 255})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v2/query/") {
			json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": "same-frame-new-action", "status": "running"}})
			return
		}
		var body domain.Row
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "bad fixture request", 400)
			return
		}
		mutex.Lock()
		switch {
		case r.URL.Path == "/v2/video_generation":
			videoBodies = append(videoBodies, body)
		case strings.Contains(r.URL.Path, "chat/completions"):
			textBodies = append(textBodies, body)
		default:
			imageBodies = append(imageBodies, body)
		}
		mutex.Unlock()
		switch {
		case r.URL.Path == "/v2/video_generation":
			json.NewEncoder(w).Encode(domain.Row{"task_id": "same-frame-new-action"})
		case strings.Contains(r.URL.Path, "chat/completions"):
			json.NewEncoder(w).Encode(domain.Row{"id": "text-fixture", "choices": []any{domain.Row{"message": domain.Row{"content": "MOCK revised shot plan"}, "finish_reason": "stop"}}})
		default:
			json.NewEncoder(w).Encode(domain.Row{"model": gateway.SeedreamEditModel, "data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
		}
	}))
	t.Cleanup(server.Close)
	*f.a.Gateway = *seedreamLoopbackGateway(server)
	f.a.Gateway.Image = gateway.Channel{Endpoint: server.URL + "/minimax", Model: "image-01", APIKey: "fixture-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL + "/v1/chat/completions", Model: "fixture-text", APIKey: "fixture-only", AllowHTTP: true}
	f.a.Gateway.Video = gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "fixture-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	f.a.Gateway.PollInterval, f.a.Gateway.VideoRetrievalTimeout = time.Millisecond, 30*time.Millisecond
	base := func(modality, goal string) CreateRunRequest {
		return CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target, Goal: goal, Modality: modality, Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
	}
	t.Run("ordinary_seedream_uses_exactly_three_selected_images_and_new_prompt", func(t *testing.T) {
		var assetIDs, expected []string
		for i := 0; i < 3; i++ {
			raw := coloredPNG(t, 32+i, 40+i, color.NRGBA{R: uint8(40 + i*60), G: 12, B: 90, A: 255})
			asset, _, err := f.assetStore.RegisterOperationInBranch(ctx, f.p, f.project.ID, f.project.BranchID, "", uuid.NewString(), "explicit-ref.png", "image/png", bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			assetIDs, expected = append(assetIDs, asset.ID), append(expected, dataURI(raw))
		}
		request := base("image", "NEW_REPAINT_GOAL 只重画第三镜，机器人缓慢俯身")
		request.Size, request.ReferenceAssetIDs, request.Budget.MaxImages = "1024x1024", assetIDs, 1
		run := f.start(t, request)
		step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "completed" {
			t.Fatalf("ordinary repaint blocked by old frame: %+v %v", step, err)
		}
		mutex.Lock()
		defer mutex.Unlock()
		if len(imageBodies) != 1 {
			t.Fatalf("image POST count=%d", len(imageBodies))
		}
		got := []string{}
		for _, value := range imageBodies[0]["image"].([]any) {
			got = append(got, value.(string))
		}
		if !reflect.DeepEqual(got, expected) {
			t.Fatal("old frame added, reordered or replaced explicit Seedream images")
		}
		prompt := domain.String(imageBodies[0], "prompt")
		if !strings.Contains(prompt, request.Goal) || strings.Contains(prompt, "OLD_FIXED_FRAME_") {
			t.Fatalf("repaint prompt lost new goal or consumed historical frame text: %s", prompt)
		}
	})
	for _, target := range []string{f.target, ""} {
		t.Run("text_target_"+target, func(t *testing.T) {
			request := base("text", "NEW_TEXT_PLAN_GOAL 请按当前对白改第三镜")
			request.TargetObjectID = target
			run := f.start(t, request)
			step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || step.Outcome != "completed" {
				t.Fatalf("text planning blocked by video-only frame: %+v %v", step, err)
			}
			mutex.Lock()
			defer mutex.Unlock()
			if len(textBodies) == 0 {
				t.Fatal("text request absent")
			}
			body := string(marshal(textBodies[len(textBodies)-1]))
			if !strings.Contains(body, request.Goal) || strings.Contains(body, "OLD_FIXED_FRAME_") {
				t.Fatalf("text planning consumed old video frame body: %s", body)
			}
		})
	}
	t.Run("explicit_image_selection_rejects_video_role", func(t *testing.T) {
		request := base("image", "Explicit wrong-modality frame")
		request.Size, request.Budget.MaxImages = "1024x1024", 1
		request.ReferenceInputs = []ReferenceInputSelection{{BindingID: f.binding, ExpectedRevision: 2}}
		request.ExpectedReferenceModel = "image-01"
		brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{f.target}})
		if err != nil {
			t.Fatal(err)
		}
		request.ExpectedBriefDigest = ReferenceBriefDigest(brief)
		if response := f.send(request); response.Code < 400 {
			t.Fatal("explicit image first-frame selection silently ignored")
		}
	})
	t.Run("video_must_explicitly_select_frame_and_new_action_wins", func(t *testing.T) {
		request := base("video", "NEW_VIDEO_SLOW_GOAL 机器人缓慢俯身，动作比上一版慢")
		request.Video, request.Budget.MaxVideos = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "16:9"}, 1
		unselected := f.start(t, request)
		blocked, err := f.a.ExecuteStep(ctx, StepInput{RunID: unselected.ID, Step: 1})
		if err != nil || blocked.Outcome != "requires_input" || !strings.Contains(blocked.Reason, "CONTROL_UNSUPPORTED") {
			t.Fatalf("video silently dropped unconsumed frame: %+v %v", blocked, err)
		}
		request.ID, request.ReferenceInputs, request.ExpectedReferenceModel = uuid.NewString(), []ReferenceInputSelection{{BindingID: f.binding, ExpectedRevision: 2}}, "MiniMax-H3"
		request.Video.Ratio = "adaptive"
		brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{f.target}})
		if err != nil {
			t.Fatal(err)
		}
		request.ExpectedBriefDigest = ReferenceBriefDigest(brief)
		run := f.start(t, request)
		step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "PROVIDER_RETRIEVAL_PENDING") {
			t.Fatalf("video did not preserve accepted original ticket: %+v %v", step, err)
		}
		mutex.Lock()
		defer mutex.Unlock()
		if len(videoBodies) != 1 {
			t.Fatalf("video POST count=%d", len(videoBodies))
		}
		body := string(marshal(videoBodies[0]))
		if !strings.Contains(body, request.Goal) || strings.Contains(body, "OLD_FIXED_FRAME_COMPOSITION") || strings.Contains(body, "OLD_FIXED_FRAME_FAST_ACTION") {
			t.Fatalf("new slow action polluted by original frame content: %s", body)
		}
	})
	var bindingAfter string
	if err := f.s.Pool.QueryRow(ctx, `SELECT row_to_json(b)::text FROM reference_bindings b WHERE id=$1`, f.binding).Scan(&bindingAfter); err != nil || bindingAfter != bindingBefore {
		t.Fatal("modality consumption mutated original binding", err)
	}
	if f.calls.Load() != 0 {
		t.Fatal("unexpected original image provider dispatch")
	}
}
