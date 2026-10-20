package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestFilmControlHTTPZeroAndThreeRefWireAndControlledStateGate(t *testing.T) {
	v := newExplicitImageFixture(t)
	x, f, ctx := v.x, v.x.f, context.Background()
	x.updateDesign(t, x.scene, filmControlScene())
	x.shotDesign = filmControlShot(x.robot, x.girl, x.scene)
	x.updateDesign(t, x.shot, x.shotDesign)
	reference := v.referenceRequest()
	reference.TargetObjectID = x.scene
	rRun := f.start(t, reference)
	if result, err := f.a.ExecuteStep(ctx, StepInput{RunID: rRun.ID, Step: 1}); err != nil || result.Outcome != "completed" {
		t.Fatal("scene reference", result, err)
	}
	var sceneTake, sceneAsset string
	if err := f.s.Pool.QueryRow(ctx, `SELECT id::text,asset_id::text FROM takes WHERE provenance->>'runId'=$1`, rRun.ID).Scan(&sceneTake, &sceneAsset); err != nil {
		t.Fatal(err)
	}
	x.selectTake(t, x.scene, sceneTake)
	x.reviewTake(t, x.scene, sceneTake, "approved")
	if len(v.bodies) != 1 {
		t.Fatal("scene did not dispatch exactly once")
	}
	if _, exists := v.bodies[0]["image"]; exists {
		t.Fatal("zero-reference scene invented reference input")
	}
	assertControlImage := func(prompt string) {
		t.Helper()
		for _, part := range []string{"控制器【switch】", "直接控制物件【lamp】", "门内侧右门框", "当前状态【off】", "当前状态【released】"} {
			if !strings.Contains(prompt, part) {
				t.Fatal("actual image lost state/topology", part, prompt)
			}
		}
		for _, future := range []string{"FUTURE_UNREQUESTED_FLASH", "allowedStates", "当前状态【on】", "当前状态【pressed】", "CONTROL_PRESS_ONCE", "END_ONLY_"} {
			if strings.Contains(prompt, future) {
				t.Fatal("actual image leaked action/future", future, prompt)
			}
		}
	}
	assertControlImage(domain.String(v.bodies[0], "prompt"))
	keyframe := x.request()
	keyframe.ImageCapabilityID = gateway.SeedreamReferenceCapability
	keyframe.ReferenceAssetIDs = []string{x.assets[1], sceneAsset, x.assets[0]}
	kRun := f.start(t, keyframe)
	if result, err := f.a.ExecuteStep(ctx, StepInput{RunID: kRun.ID, Step: 1}); err != nil || result.Outcome != "completed" {
		t.Fatal("keyframe", result, err)
	}
	if len(v.bodies) != 2 || v.ordinary != 0 {
		t.Fatal("wrong image routes", len(v.bodies), v.ordinary)
	}
	assertControlImage(domain.String(v.bodies[1], "prompt"))
	refs, ok := v.bodies[1]["image"].([]any)
	if !ok || len(refs) != 3 {
		t.Fatal("not exactly three actual references")
	}
	for i, id := range keyframe.ReferenceAssetIDs {
		raw, err := f.a.LoadAsset(ctx, kRun.Scope, id)
		if err != nil || refs[i] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw) {
			t.Fatal("reference order/bytes changed", i, err)
		}
	}
	var frame string
	if err := f.s.Pool.QueryRow(ctx, `SELECT id::text FROM takes WHERE provenance->>'runId'=$1`, kRun.ID).Scan(&frame); err != nil {
		t.Fatal(err)
	}
	x.selectTake(t, x.shot, frame)
	x.reviewTake(t, x.shot, frame, "approved")
	binding := uuid.NewString()
	revision := x.revision(t, "creative_entities", x.shot)
	x.command(t, "reference.bind", domain.Row{"id": binding, "spec": domain.ReferenceSpec{SourceEntityID: x.shot, TargetEntityID: x.shot, Name: "已过审控制动作首帧", Role: "firstFrame", VersionPolicy: "fixed", TakeID: frame, SourceRevision: revision, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{x.shot: revision})
	var videoPosts, queries atomic.Int32
	wire := make(chan domain.Row, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			queries.Add(1)
			json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": "control-original-ticket", "status": "running"}})
			return
		}
		videoPosts.Add(1)
		var body domain.Row
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		wire <- body
		json.NewEncoder(w).Encode(domain.Row{"task_id": "control-original-ticket"})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Video = gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	f.a.Gateway.PollInterval = time.Millisecond
	f.a.Gateway.VideoRetrievalTimeout = 20 * time.Millisecond
	video := x.request()
	video.Modality = "video"
	video.Size = ""
	video.ReferenceAssetIDs = nil
	video.Budget.MaxImages = 0
	video.Budget.MaxVideos = 1
	video.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}
	video.ReferenceInputs = []ReferenceInputSelection{{BindingID: binding, ExpectedRevision: 1}}
	video.ExpectedReferenceModel = "MiniMax-H3"
	refreshVideo := func() {
		t.Helper()
		brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{x.shot}})
		if err != nil {
			t.Fatal(err)
		}
		video.ExpectedBriefDigest = ReferenceBriefDigest(brief)
		video.ID = uuid.NewString()
	}
	refreshVideo()
	run := f.start(t, video)
	result, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || result.Outcome != "requires_input" || !strings.Contains(result.Reason, "PROVIDER_RETRIEVAL_PENDING") {
		t.Fatal("video accepted receipt", result, err)
	}
	body := <-wire
	content := filmRows(body["content"])
	if len(content) != 2 || content[1]["role"] != "first_frame" {
		t.Fatal("actual H3 first-frame body", body)
	}
	prompt := domain.String(content[0], "text")
	for _, part := range []string{"动作目标是此控制器，不是被控物件【lamp】本体", "操作后被控物件才从【off】变为【on】", "控制器自身从【released】至【pressed】"} {
		if !strings.Contains(prompt, part) {
			t.Fatal("actual H3 prompt lost causal target", part, prompt)
		}
	}
	// A valid queued second Run is admitted before a legacy/direct-writer
	// mutation; the prepare fence must still forbid its first provider send.
	refreshVideo()
	queued := f.start(t, video)
	var raw []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, x.shot).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var props domain.Row
	_ = json.Unmarshal(raw, &props)
	bad := domain.DecodeRow(props["filmContinuity"])
	action := domain.DecodeRow(bad["action"])
	action["target"] = domain.Row{"kind": "fixture", "id": "lamp"}
	bad["action"] = action
	props["filmContinuity"] = bad
	_, err = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, ExpectedRevisions: map[string]int64{x.shot: x.revision(t, "creative_entities", x.shot)}, Payload: marshal(domain.Row{"id": x.shot, "properties": props})})
	if err == nil {
		t.Fatal("formal command accepted operation on controlled lamp instead of switch", err)
	}
	var retained []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, x.shot).Scan(&retained); err != nil || !bytes.Equal(retained, raw) {
		t.Fatal("invalid controlled-state command partly changed the shot", err)
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2,revision=revision+1 WHERE id=$1`, x.shot, marshal(props)); err != nil {
		t.Fatal(err)
	}
	refreshVideo()
	denied := f.send(video)
	if denied.Code < 400 || !strings.Contains(denied.Body.String(), "FILM_CONTINUITY_INVALID") {
		t.Fatal("ordinary HTTP admitted invalid legacy controlled-state action", denied.Code, denied.Body.String())
	}
	result, err = f.a.ExecuteStep(ctx, StepInput{RunID: queued.ID, Step: 1})
	if err != nil || result.Outcome != "blocked" {
		t.Fatal("changed controlled-state canon reached dispatch", result, err)
	}
	var attempts int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id IN ($1,$2)`, queued.ID, video.ID).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("invalid controlled-state action reserved an attempt", attempts, err)
	}
	beforeQueries := queries.Load()
	result, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || result.Outcome != "requires_input" || queries.Load() <= beforeQueries || videoPosts.Load() != 1 || v.ordinary != 0 || len(v.bodies) != 2 {
		t.Fatal("new fence lost original receipt or created a second paid operation", result, err, queries.Load(), videoPosts.Load())
	}
}
