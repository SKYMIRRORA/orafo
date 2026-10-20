package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func filmRuntimeCharacter(identity string) domain.Row {
	return domain.Row{"schemaVersion": 1, "kind": "character", "visualStyle": "二维手绘", "identity": identity, "silhouette": "圆角轮廓", "face": "两只圆眼", "palette": "蓝白", "clothing": "固定蓝衣", "distinctiveFeatures": []string{"左侧白色标记"}}
}
func filmRuntimeScene() domain.Row {
	return domain.Row{"schemaVersion": 1, "kind": "scene", "visualStyle": "二维手绘", "layout": "门在右，窗在左，灯在门框上方", "lighting": "雨夜蓝色环境光", "landmarks": []string{"木门"}, "fixtures": []domain.Row{{"id": "lamp", "description": "固定门灯", "placement": "门框正上方", "movable": false, "initialState": "off", "allowedStates": []string{"off", "on"}}}}
}
func filmRuntimeShot(robot, girl, scene string) domain.Row {
	frame := func(end bool) domain.Row {
		pose, light := "双手垂下", "off"
		if end {
			pose, light = "END_ONLY_RAISED_HAND", "on"
		}
		return domain.Row{"actors": []domain.Row{{"actorId": robot, "position": "画面左", "pose": "静立", "facing": "向右"}, {"actorId": girl, "position": "画面右", "pose": pose, "facing": "向左"}}, "fixtures": []domain.Row{{"fixtureId": "lamp", "state": light}}}
	}
	return domain.Row{"schemaVersion": 1, "kind": "shot", "visualStyle": "二维手绘", "sceneId": scene, "startState": frame(false), "endState": frame(true), "action": domain.Row{"actorId": girl, "verb": "END_ONLY_SWITCH_ON", "target": domain.Row{"kind": "fixture", "id": "lamp"}, "hand": "right", "phase": "perform"}, "camera": domain.Row{"framing": "中景", "movement": "END_ONLY_SLOW_PUSH"}, "screenDirection": "向右", "timeJump": false}
}

type filmRuntimeFixture struct {
	f                        *refRuntimeFixture
	robot, girl, scene, shot string
	assets                   []string
	shotDesign               domain.Row
}

func newFilmRuntimeFixture(t *testing.T) *filmRuntimeFixture {
	t.Helper()
	f := newRefRuntimeFixture(t, "fixed")
	x := &filmRuntimeFixture{f: f, robot: uuid.NewString(), girl: uuid.NewString(), scene: uuid.NewString(), shot: uuid.NewString()}
	for _, entity := range []struct {
		id, kind, title string
		design          domain.Row
	}{{x.robot, "character", "送货机器人", filmRuntimeCharacter("蓝白机器人")}, {x.girl, "character", "小女孩", filmRuntimeCharacter("穿蓝衣女孩")}, {x.scene, "location", "门廊", filmRuntimeScene()}} {
		x.command(t, "entity.create", domain.Row{"id": entity.id, "type": entity.kind, "title": entity.title, "properties": domain.Row{"filmContinuity": entity.design}}, nil)
		material, _, err := filmStageMaterial(filmContinuityEntity{ID: entity.id, Kind: entity.kind, Title: entity.title, Design: entity.design}, nil, "image")
		if err != nil {
			t.Fatal(err)
		}
		raw := coloredPNG(t, 32+len(x.assets), 40, color.NRGBA{R: uint8(30 + len(x.assets)*50), G: 40, B: 60, A: 255})
		asset, take, err := f.assetStore.RegisterOperationInBranchWithProvenance(context.Background(), f.p, f.project.ID, f.project.BranchID, entity.id, uuid.NewString(), "adopted-reference.png", "image/png", bytes.NewReader(raw), domain.Row{"filmStageSourceDigest": filmStageDigest(material), "filmProjectionVersion": 2})
		if err != nil {
			t.Fatal(err)
		}
		x.selectTake(t, entity.id, take.ID)
		x.reviewTake(t, entity.id, take.ID, "approved")
		x.assets = append(x.assets, asset.ID)
	}
	x.shotDesign = filmRuntimeShot(x.robot, x.girl, x.scene)
	x.command(t, "entity.create", domain.Row{"id": x.shot, "type": "shot", "title": "点灯第五镜", "content": "OLD_MIXED_CONTENT_ALREADY_LIT", "properties": domain.Row{"durationSeconds": 5, "filmContinuity": x.shotDesign}}, nil)
	for _, pair := range []struct{ id, kind string }{{x.robot, "character_in_shot"}, {x.girl, "character_in_shot"}, {x.scene, "location_in_shot"}} {
		x.command(t, "relation.create", domain.Row{"id": uuid.NewString(), "sourceId": pair.id, "targetId": x.shot, "type": pair.kind}, nil)
	}
	f.target = x.shot
	return x
}
func (x *filmRuntimeFixture) command(t *testing.T, kind string, payload domain.Row, revisions map[string]int64) {
	t.Helper()
	f := x.f
	_, err := f.s.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{x.robot, x.girl, x.scene, x.shot}}, ExpectedRevisions: revisions, Payload: marshal(payload)})
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
}
func (x *filmRuntimeFixture) revision(t *testing.T, table, id string) int64 {
	t.Helper()
	var revision int64
	if err := x.f.s.Pool.QueryRow(context.Background(), "SELECT revision FROM "+table+" WHERE id=$1", id).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	return revision
}
func (x *filmRuntimeFixture) selectTake(t *testing.T, entity, take string) {
	x.command(t, "take.select", domain.Row{"id": take}, map[string]int64{entity: x.revision(t, "creative_entities", entity), take: x.revision(t, "takes", take)})
}
func (x *filmRuntimeFixture) updateDesign(t *testing.T, entity string, design domain.Row) {
	t.Helper()
	var raw []byte
	if err := x.f.s.Pool.QueryRow(context.Background(), `SELECT properties FROM creative_entities WHERE id=$1`, entity).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var props domain.Row
	_ = json.Unmarshal(raw, &props)
	props["filmContinuity"] = design
	x.command(t, "entity.update", domain.Row{"id": entity, "properties": props}, map[string]int64{entity: x.revision(t, "creative_entities", entity)})
}
func (x *filmRuntimeFixture) reviewTake(t *testing.T, entity, take, decision string) {
	t.Helper()
	var asset, sha string
	var provenance, properties []byte
	if err := x.f.s.Pool.QueryRow(context.Background(), `SELECT t.asset_id::text,a.sha256,t.provenance,e.properties FROM takes t JOIN assets a ON a.id=t.asset_id JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1 AND t.entity_id=$2`, take, entity).Scan(&asset, &sha, &provenance, &properties); err != nil {
		t.Fatal(err)
	}
	var proof, props domain.Row
	_ = json.Unmarshal(provenance, &proof)
	_ = json.Unmarshal(properties, &props)
	reviews := filmRows(props["filmImageReviews"])
	kept := []domain.Row{}
	for _, review := range reviews {
		if domain.String(review, "takeId") != take || domain.String(review, "sourceDigest") != domain.String(proof, "filmStageSourceDigest") {
			kept = append(kept, review)
		}
	}
	issues := []string{}
	if decision == "rejected" {
		issues = []string{"TEST_VISUAL_REJECTED"}
	}
	reviews = append(kept, domain.Row{"schemaVersion": 1, "takeId": take, "assetId": asset, "sha256": sha, "sourceDigest": proof["filmStageSourceDigest"], "decision": decision, "issues": issues, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)})
	props["filmImageReviews"] = reviews
	x.command(t, "entity.update", domain.Row{"id": entity, "properties": props}, map[string]int64{entity: x.revision(t, "creative_entities", entity)})
}
func (x *filmRuntimeFixture) request() CreateRunRequest {
	f := x.f
	return CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: x.shot, Goal: "OLD_MIXED_GOAL_ALREADY_LIT", Modality: "image", Mode: "delegate", Size: "1024x1024", ReferenceAssetIDs: append([]string{}, x.assets...), Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
}

func TestFilmContinuityHTTPAdmissionAndActualStageWire(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	x := newFilmRuntimeFixture(t)
	f := x.f
	ctx := context.Background()
	var mu sync.Mutex
	var imageBodies, videoBodies []domain.Row
	ready, queries, downloads := false, 0, 0
	videoPath := filepath.Join(t.TempDir(), "original-ticket.mp4")
	if output, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=320x180:r=25:d=5", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", videoPath).CombinedOutput(); err != nil {
		t.Fatalf("local receipt technical media: %v %s", err, output)
	}
	videoBytes, err := os.ReadFile(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	output := coloredPNG(t, 1024, 1024, color.NRGBA{R: 10, G: 20, B: 60, A: 255})
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			mu.Lock()
			defer mu.Unlock()
			if r.URL.Path == "/fixtures/original.mp4" {
				downloads++
				w.Write(videoBytes)
				return
			}
			queries++
			if ready {
				json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": "film-original-ticket", "status": "succeeded", "content": domain.Row{"url": server.URL + "/fixtures/original.mp4"}, "usage": domain.Row{"output_seconds": 5}}})
				return
			}
			json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": "film-original-ticket", "status": "running"}})
			return
		}
		var body domain.Row
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/v2/video_generation" {
			videoBodies = append(videoBodies, body)
			json.NewEncoder(w).Encode(domain.Row{"task_id": "film-original-ticket"})
			return
		}
		imageBodies = append(imageBodies, body)
		json.NewEncoder(w).Encode(domain.Row{"model": gateway.SeedreamEditModel, "data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	}))
	t.Cleanup(server.Close)
	*f.a.Gateway = *seedreamLoopbackGateway(server)
	f.a.Gateway.Image = gateway.Channel{Endpoint: server.URL + "/minimax", Model: "image-01", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Video = gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	f.a.Gateway.DownloadClient = server.Client() // explicit local fixture, no production policy change
	f.a.Gateway.PollInterval, f.a.Gateway.VideoRetrievalTimeout = time.Millisecond, 20*time.Millisecond
	request := x.request()
	run := f.start(t, request)
	if run.FilmContinuity == nil || run.FilmContinuity.Policy != "image.start" {
		t.Fatalf("stage not persisted: %+v", run.FilmContinuity)
	}
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "completed" {
		t.Fatalf("image: %+v %v", step, err)
	}
	mu.Lock()
	if len(imageBodies) != 1 {
		t.Fatalf("image sends=%d", len(imageBodies))
	}
	prompt := domain.String(imageBodies[0], "prompt")
	if strings.Contains(prompt, "END_ONLY_") || strings.Contains(prompt, "OLD_MIXED_") || !strings.Contains(prompt, "off") || !strings.Contains(prompt, "蓝白机器人") || !strings.Contains(prompt, "穿蓝衣女孩") {
		t.Fatalf("not start-only: %s", prompt)
	}
	if len(imageBodies[0]["image"].([]any)) != 3 {
		t.Fatal("not actual three references")
	}
	mu.Unlock()
	var take string
	var proofBytes []byte
	if err := f.s.Pool.QueryRow(ctx, `SELECT id::text,provenance FROM takes WHERE entity_id=$1 ORDER BY created_at DESC LIMIT 1`, x.shot).Scan(&take, &proofBytes); err != nil {
		t.Fatal(err)
	}
	var proof domain.Row
	_ = json.Unmarshal(proofBytes, &proof)
	if proof["filmStageSourceDigest"] != run.FilmContinuity.SourceDigest || proof["filmStagePolicy"] != "image.start" {
		t.Fatalf("missing server source proof %s", proofBytes)
	}
	x.selectTake(t, x.shot, take)
	x.reviewTake(t, x.shot, take, "approved")
	// A new performance is allowed to reuse the same approved start image.
	// The image fingerprint excludes ending pose/action/camera movement.
	x.shotDesign["action"].(domain.Row)["verb"] = "VIDEO_NEW_SLOW_SWITCH"
	x.shotDesign["camera"].(domain.Row)["movement"] = "VIDEO_NEW_SLOW_PUSH"
	x.shotDesign["endState"].(domain.Row)["actors"].([]domain.Row)[1]["pose"] = "VIDEO_NEW_END_POSE"
	x.updateDesign(t, x.shot, x.shotDesign)
	bind := uuid.NewString()
	rev := x.revision(t, "creative_entities", x.shot)
	spec := domain.ReferenceSpec{SourceEntityID: x.shot, TargetEntityID: x.shot, Name: "固定本镜首帧", Role: "firstFrame", VersionPolicy: "fixed", TakeID: take, SourceRevision: rev, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	x.command(t, "reference.bind", domain.Row{"id": bind, "spec": spec}, map[string]int64{x.shot: rev})
	brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{x.shot}})
	if err != nil {
		t.Fatal(err)
	}
	video := x.request()
	video.Modality = "video"
	video.ReferenceAssetIDs = nil
	video.Size = ""
	video.Budget.MaxImages = 0
	video.Budget.MaxVideos = 1
	video.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}
	video.ReferenceInputs = []ReferenceInputSelection{{BindingID: bind, ExpectedRevision: 1}}
	video.ExpectedReferenceModel = "MiniMax-H3"
	video.ExpectedBriefDigest = ReferenceBriefDigest(brief)
	vRun := f.start(t, video)
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: vRun.ID, Step: 1}); err != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "PROVIDER_RETRIEVAL_PENDING") {
		t.Fatalf("video: %+v %v", step, err)
	}
	mu.Lock()
	if len(videoBodies) != 1 {
		t.Fatalf("video sends=%d", len(videoBodies))
	}
	content := filmRows(videoBodies[0]["content"])
	if len(content) != 2 {
		t.Fatalf("wrong H3 content %v", videoBodies[0])
	}
	actual := domain.String(content[0], "text")
	for _, marker := range []string{"VIDEO_NEW_END_POSE", "VIDEO_NEW_SLOW_SWITCH", "VIDEO_NEW_SLOW_PUSH", "蓝白机器人", "off", "on"} {
		if !strings.Contains(actual, marker) {
			t.Fatalf("video lost %s: %s", marker, actual)
		}
	}
	if strings.Contains(actual, "OLD_MIXED_") || strings.Contains(actual, "END_ONLY_") || content[1]["role"] != "first_frame" || domain.DecodeRow(content[1]["image_url"])["url"] != dataURI(output) {
		t.Fatalf("wrong actual video input %v", videoBodies[0])
	}
	previousQueries := queries
	mu.Unlock()
	// A paid request already accepted by the provider must remain retrievable
	// after a user edit. It retains the old design as a candidate; this is not
	// new authorization to Generate or to replace a timeline usage.
	x.reviewTake(t, x.shot, take, "rejected")
	x.updateDesign(t, x.robot, filmRuntimeCharacter("用户已改成红机器人"))
	mu.Lock()
	ready = true
	mu.Unlock()
	settled, err := f.a.ExecuteStep(ctx, StepInput{RunID: vRun.ID, Step: 1})
	if err != nil || settled.Outcome != "completed" {
		t.Fatalf("edited canon blocked original receipt: %+v %v", settled, err)
	}
	mu.Lock()
	if len(videoBodies) != 1 || queries <= previousQueries || downloads != 1 {
		t.Fatalf("recovery must only GET original ticket: posts=%d queries=%d downloads=%d", len(videoBodies), queries, downloads)
	}
	mu.Unlock()
	var selected bool
	var status string
	if err := f.s.Pool.QueryRow(ctx, `SELECT t.selected,t.status,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.entity_id=$1 AND a.mime_type='video/mp4'`, x.shot).Scan(&selected, &status, &proofBytes); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(proofBytes, &proof)
	if selected || status != "candidate" || proof["filmStageSourceDigest"] != vRun.FilmContinuity.SourceDigest {
		t.Fatalf("old receipt not retained independently: selected=%v status=%s proof=%s", selected, status, proofBytes)
	}
}

func TestFilmContinuityAdmissionAndDispatchFailBeforeProvider(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	x := newFilmRuntimeFixture(t)
	f := x.f
	ctx := context.Background()
	*f.a.Gateway = *seedreamLoopbackGateway(f.server)
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.server.URL, Model: "image-01", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Video = gateway.Channel{Endpoint: f.server.URL, Model: "MiniMax-H3", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	var unrelated string
	if err := f.s.Pool.QueryRow(ctx, `SELECT asset_id::text FROM takes WHERE id=$1`, f.take).Scan(&unrelated); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*CreateRunRequest)
		code   string
	}{
		{"missing-adopted-ref", func(r *CreateRunRequest) { r.ReferenceAssetIDs = r.ReferenceAssetIDs[:2] }, "FILM_CONTINUITY_INVALID"},
		{"duplicate-ref", func(r *CreateRunRequest) { r.ReferenceAssetIDs[2] = r.ReferenceAssetIDs[0] }, "IMAGE_REFERENCE_INPUT_INVALID"},
		{"unrelated-ref", func(r *CreateRunRequest) { r.ReferenceAssetIDs[2] = unrelated }, "FILM_CONTINUITY_INVALID"},
		{"video-without-fixed-frame", func(r *CreateRunRequest) {
			r.Modality = "video"
			r.Size = ""
			r.ReferenceAssetIDs = nil
			r.Budget.MaxImages = 0
			r.Budget.MaxVideos = 1
			r.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "16:9"}
		}, "FILM_CONTINUITY_INVALID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := x.request()
			tc.mutate(&request)
			rec := f.send(request)
			if rec.Code == 202 {
				t.Fatalf("admitted %s", rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.code) {
				t.Fatalf("rejected before intended film gate: %s", rec.Body.String())
			}
			var n int
			if err := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, request.ID).Scan(&n); err != nil || n != 0 {
				t.Fatalf("rejected run persisted %d %v", n, err)
			}
		})
	}
	// Admission is not enough: change a linked reference's design after the
	// accepted snapshot but before ExecuteStep. No attempt/provider is committed.
	run := f.start(t, x.request())
	design := filmRuntimeCharacter("已改为红机器人")
	x.updateDesign(t, x.robot, design)
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "blocked" || !strings.Contains(step.Reason, "FILM_CONTINUITY_INVALID") {
		t.Fatalf("changed canon dispatched: %+v %v", step, err)
	}
	var count int
	if err := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count); err != nil || count != 0 || f.calls.Load() != 0 {
		t.Fatalf("changed canon reached provider/attempt: %d %d %v", count, f.calls.Load(), err)
	}
	if rec := f.send(x.request()); rec.Code == 202 || !strings.Contains(rec.Body.String(), "已过期") {
		t.Fatalf("new run admitted stale adopted reference: %s", rec.Body.String())
	}
	// A legacy shot linked to typed subjects cannot fall back to the old
	// text-only stage merely because its own continuity plan is incomplete.
	x.shot = uuid.NewString()
	x.command(t, "entity.create", domain.Row{"id": x.shot, "type": "shot", "title": "缺结构化状态的镜头", "properties": domain.Row{"durationSeconds": 5}}, nil)
	x.command(t, "relation.create", domain.Row{"id": uuid.NewString(), "sourceId": x.robot, "targetId": x.shot, "type": "character_in_shot"}, nil)
	if rec := f.send(x.request()); rec.Code == 202 {
		t.Fatal("partial typed shot bypassed stage admission")
	}
}

func TestFilmStageFingerprintIgnoresArchiveUUIDRemapButRetainsDesignAndStart(t *testing.T) {
	robot, girl, scene := uuid.NewString(), uuid.NewString(), uuid.NewString()
	shot := filmContinuityEntity{ID: uuid.NewString(), Kind: "shot", Title: "第五镜", Design: filmRuntimeShot(robot, girl, scene)}
	subjects := []filmContinuityEntity{{ID: robot, Kind: "character", Title: "机器人", Design: filmRuntimeCharacter("机器人")}, {ID: girl, Kind: "character", Title: "女孩", Design: filmRuntimeCharacter("女孩")}, {ID: scene, Kind: "location", Title: "门廊", Design: filmRuntimeScene()}}
	a, p, _ := filmStageMaterial(shot, subjects, "image")
	if utf8.RuneCountInString(canonicalFilmPrompt(a, p)) > 1500 {
		t.Fatal("complete actual three-subject frame exceeds real provider limit")
	}
	ids := map[string]string{robot: uuid.NewString(), girl: uuid.NewString(), scene: uuid.NewString(), shot.ID: uuid.NewString()}
	raw := string(marshal(a))
	for old, replacement := range ids {
		raw = strings.ReplaceAll(raw, old, replacement)
	}
	var b domain.Row
	_ = json.Unmarshal([]byte(raw), &b)
	rows := filmRows(b["subjects"])
	rows[0], rows[2] = rows[2], rows[0]
	b["subjects"] = rows
	if filmStageDigest(a) != filmStageDigest(b) {
		t.Fatal("archive remap changed semantic frame identity")
	}
	shot.Design["action"] = domain.Row{"actorId": girl, "verb": "新动作", "hand": "none", "phase": "perform"}
	shot.Design["camera"] = domain.Row{"framing": "中景", "movement": "完全不同的运动"}
	c, _, _ := filmStageMaterial(shot, subjects, "image")
	if filmStageDigest(a) != filmStageDigest(c) {
		t.Fatal("video-only movement invalidated same first frame")
	}
	shot.Design["camera"] = domain.Row{"framing": "特写", "movement": "完全不同的运动"}
	d, _, _ := filmStageMaterial(shot, subjects, "image")
	if filmStageDigest(a) == filmStageDigest(d) {
		t.Fatal("changed first-frame composition was not stale")
	}
}
