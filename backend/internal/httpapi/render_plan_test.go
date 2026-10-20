package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"go.temporal.io/sdk/testsuite"
	"image"
	"image/png"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func planHTTPFixture(t *testing.T) assetSearchHTTPFixture {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	file := filepath.Join(t.TempDir(), "synthetic.mp4")
	out, e := exec.Command("ffmpeg", "-hide_banner", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=blue:s=160x160:r=25:d=1", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", file).CombinedOutput()
	if e != nil {
		t.Fatalf("synthetic fixture: %v %s", e, out)
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "明确合成声音.mp4", string(raw))
	return planHTTPAsset(t, f, a)
}
func planHTTPAsset(t *testing.T, f assetSearchHTTPFixture, a domain.Asset) assetSearchHTTPFixture {
	t.Helper()
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	var take, entity, track string
	for _, v := range snap.Takes {
		if domain.String(v, "assetId") == a.ID {
			take, entity = domain.String(v, "id"), domain.String(v, "entityId")
		}
	}
	for _, v := range snap.Tracks {
		if domain.String(v, "kind") == "video" {
			track = domain.String(v, "id")
			break
		}
	}
	id := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": id, "entityId": entity, "takeId": take, "trackId": track, "kind": "media", "startTick": 0, "sourceInTick": 0, "durationTick": 1000, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1})
	c := domain.Command{CommandID: domain.ID(), Type: "clip.upsert", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}, UsageIDs: []string{id}}, ExpectedRevisions: map[string]int64{id: 0}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	return f
}

func TestRenderPlanRealStaticImageDefaultCaptionAndUnsupportedCurves(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	var raw bytes.Buffer
	if e := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 160, 160))); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "合成静态图.png", raw.String())
	f = planHTTPAsset(t, f, a)
	id := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": id, "text": "固定字幕", "startTick": 0, "endTick": 1000, "timebase": 1000})
	c := domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: "caption.upsert", WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{id: 0}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	p := getPlanHTTP(t, f).Plan
	if len(p.Sources) != 1 || p.Sources[0].Image == nil || len(p.Audio.Contributors) != 0 || p.Audio.Contributors == nil || len(p.Fonts) != 1 || p.Captions[0].Style == nil || p.Captions[0].SourceAnchor == nil {
		t.Fatal("image/font/empty collection contract differs")
	}
	report, e := media.RenderFromPlan(context.Background(), p, f.api.Media.Resolver(f.actor), filepath.Join(t.TempDir(), "static.mp4"), f.api.Media.Compiler)
	if e != nil || report.Frames != 25 || len(report.Audio.ContributorUsageIDs) != 0 {
		t.Fatal("actual static render failed", e)
	}
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"keyframes", "transitions", "automation"} {
		copy := snap
		copy.Clips = append([]domain.Row{}, snap.Clips...)
		copy.Clips[0] = domain.DecodeRow(snap.Clips[0])
		copy.Clips[0][field] = []any{domain.Row{"value": 1}}
		_, e := f.api.Media.Compiler.Compile(context.Background(), copy, media.Options{Mode: "final", Width: 160, Height: 160}, f.api.Media.Resolver(f.actor))
		if de, ok := e.(*domain.Error); !ok || de.Code != "render_plan_unsupported" {
			t.Fatalf("%s silently ignored: %v", field, e)
		}
	}
	copy := snap
	copy.Captions = append([]domain.Row{}, snap.Captions...)
	copy.Captions[0] = domain.DecodeRow(snap.Captions[0])
	copy.Captions[0]["endTick"] = float64(1001)
	_, e = f.api.Media.Compiler.Compile(context.Background(), copy, media.Options{Mode: "final", Width: 160, Height: 160}, f.api.Media.Resolver(f.actor))
	if de, ok := e.(*domain.Error); !ok || de.Code != "render_plan_unsupported" || domain.String(domain.DecodeRow(de.Details), "captionId") != id || domain.Number(domain.DecodeRow(de.Details), "outputDurationTick") != 1000 {
		t.Fatalf("out-of-program caption silently clipped: %v", e)
	}
}

func TestRenderPlanActualV2ActivityFixedSourceSpoolAndLegacyIsolation(t *testing.T) {
	f := planHTTPFixture(t)
	ctx := context.Background()
	// Exercise the non-default scheme; source Asset is shared, usage/Take and
	// output candidate belong to the cloned exact branch, not project default.
	branch := domain.ID()
	initial, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	payload, _ := json.Marshal(domain.Row{"id": branch, "name": "固定渲染第二方案"})
	c := domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: "branch.create", WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: payload, CorrelationID: domain.ID()}
	c.ExpectedRevisions[f.project.BranchID] = initial.Project.BranchHeadRevision
	for _, entity := range initial.Entities {
		c.Scope.EntityIDs = append(c.Scope.EntityIDs, domain.String(entity, "id"))
	}
	for _, clip := range initial.Clips {
		c.Scope.UsageIDs = append(c.Scope.UsageIDs, domain.String(clip, "id"))
	}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	f.project.BranchID = branch
	p := getPlanHTTP(t, f).Plan
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160}
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, p, identity); e != nil {
		t.Fatal(e)
	}
	// Old clients may omit expectedDigest, yet newly stored job is v2. An old
	// activity refuses it instead of ignoring unknown options and using v1 DSP.
	old := &media.Activities{Store: f.store, Assets: f.api.Assets}
	if e = old.Execute(ctx, id); e == nil {
		t.Fatal("legacy activity consumed v2")
	}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	act := &media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	env.RegisterActivity(act.Execute)
	if _, e = env.ExecuteActivity(act.Execute, id); e != nil {
		t.Fatal("real v2 activity", e)
	}
	var state, asset string
	var raw []byte
	if e = f.store.Pool.QueryRow(ctx, "SELECT state,asset_id,report FROM media_exports WHERE id=$1", id).Scan(&state, &asset, &raw); e != nil {
		t.Fatal(e)
	}
	var report media.PlanReport
	if json.Unmarshal(raw, &report) != nil || state != "succeeded" || report.RenderPlan.PlanDigest != p.PlanDigest || report.Audio.PolicyDigest != p.Audio.PolicyDigest || report.Frames != 25 {
		t.Fatalf("unbound output: %s %s", state, raw)
	}
	after, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	if domain.RenderDigest(snap.Clips) != domain.RenderDigest(after.Clips) {
		t.Fatal("render replaced fixed Clip")
	}
	var adopted bool
	for _, take := range after.Takes {
		if domain.String(take, "assetId") == asset {
			adopted = take["selected"] == true
		}
	}
	if adopted {
		t.Fatal("render auto adopted generated Take")
	}
	count := len(after.Assets)
	// Simulate a crash between stable asset registration and status persistence.
	if _, e = f.store.Pool.Exec(ctx, "UPDATE media_exports SET state='running',asset_id=NULL,report=NULL WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	if _, e = env.ExecuteActivity(act.Execute, id); e != nil {
		t.Fatal("validated spool recovery", e)
	}
	latest, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, branch)
	if e != nil || len(latest.Assets) != count {
		t.Fatal("retry duplicated output", e)
	}
	var recovered string
	if e = f.store.Pool.QueryRow(ctx, "SELECT asset_id FROM media_exports WHERE id=$1", id).Scan(&recovered); e != nil || recovered != asset {
		t.Fatal("stable output identity changed", e)
	}
	// Mutating the saved plan while retaining its digest must not re-enter FFmpeg.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE media_exports SET state='running',options=jsonb_set(options,'{renderPlan,audio,contributors,0,gainLinear}','4') WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if _, e = env.ExecuteActivity(act.Execute, id); e == nil {
		t.Fatal("corrupt persisted plan accepted")
	}
}

func TestRenderPlanHTTPSharedInterestsActorRevocationAndRestart(t *testing.T) {
	f := planHTTPFixture(t)
	plan := getPlanHTTP(t, f).Plan
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/audio"
	invitation := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	accepted := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invitation["token"], "name": "proxy-viewer", "password": "preview-viewer-test-123"}, nil, "")
	session := asRow(t, accepted, 201)
	viewer := accepted.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	// Two actors explicitly request the same immutable plan; identities stay private.
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": plan.PlanDigest, "requestId": domain.ID()}
	first := request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf)
	asRow(t, first, 202)
	var owner domain.AudioPreviewResponse
	json.Unmarshal(first.Body.Bytes(), &owner)
	body["requestId"] = domain.ID()
	w := request(f.api, "POST", base+"/prepare", body, viewer, csrf)
	if w.Code != 200 && w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var other domain.AudioPreviewResponse
	json.Unmarshal(w.Body.Bytes(), &other)
	if owner.TicketID == other.TicketID {
		t.Fatal("actors share private identity")
	}
	asRow(t, request(f.api, "GET", owner.StatusURL, nil, viewer, ""), 404)
	asRow(t, request(f.api, "DELETE", owner.StatusURL, nil, viewer, csrf), 404)
	asRow(t, request(f.api, "DELETE", owner.StatusURL, nil, f.cookie, f.csrf), 200)
	deadline := time.Now().Add(20 * time.Second)
	for other.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		w = request(f.api, "GET", other.StatusURL, nil, viewer, "")
		asRow(t, w, 200)
		json.Unmarshal(w.Body.Bytes(), &other)
	}
	if other.Status != "ready" {
		t.Fatalf("cancelled unrelated caller: %+v", other)
	}
	// A cancelled request replays its original cancelled identity, even if the
	// separately bounded compiler cache is gone.
	f.api.Media.Compiler = media.NewPlanCompiler()
	cancelled := readPreviewHTTP(t, f, owner.StatusURL)
	if cancelled.Status != "cancelled" {
		t.Fatal(cancelled.Status)
	}
	originalBody := domain.Row{"branchId": f.project.BranchID, "planDigest": plan.PlanDigest, "requestId": owner.RequestID}
	replay := request(f.api, "POST", base+"/prepare", originalBody, f.cookie, f.csrf)
	asRow(t, replay, 200)
	var replayed domain.AudioPreviewResponse
	json.Unmarshal(replay.Body.Bytes(), &replayed)
	if replayed.Status != "cancelled" || replayed.TicketID != owner.TicketID {
		t.Fatal("cancel replay recreated")
	}
	// Same request ID with another valid cached output profile must conflict.
	_, newPlan, e := f.api.Media.Compile(context.Background(), f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 320, Height: 180})
	if e != nil {
		t.Fatal(e)
	}
	originalBody["planDigest"] = newPlan.PlanDigest
	asRow(t, request(f.api, "POST", base+"/prepare", originalBody, f.cookie, f.csrf), 409)
	if _, e = f.store.Pool.Exec(context.Background(), "UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2", f.actor.WorkspaceID, user); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{other.StatusURL, other.Proxy.URL} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(viewer)
		r.Header.Set("Range", "bytes=0-9")
		out := httptest.NewRecorder()
		f.api.ServeHTTP(out, r)
		asRow(t, out, 401)
		if !strings.Contains(out.Header().Get("Cache-Control"), "no-store") || out.Header().Get("Content-Type") == "audio/mp4" {
			t.Fatal("revoked media leaked")
		}
	}
	restarted := New(f.store, f.api.Assets)
	defer restarted.Media.Close()
	asRow(t, request(restarted, "GET", owner.StatusURL, nil, f.cookie, ""), 404)
}
func getPlanHTTP(t *testing.T, f assetSearchHTTPFixture) domain.RenderPlanResponse {
	t.Helper()
	w := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/render-plan?branchId="+f.project.BranchID+"&width=160&height=160", nil, f.cookie, "")
	asRow(t, w, 200)
	var v domain.RenderPlanResponse
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("plan cached")
	}
	return v
}
func readPreviewHTTP(t *testing.T, f assetSearchHTTPFixture, path string) domain.AudioPreviewResponse {
	t.Helper()
	w := request(f.api, "GET", path, nil, f.cookie, "")
	asRow(t, w, 200)
	var v domain.AudioPreviewResponse
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestRenderPlanHTTPProxyIdentityRangeStaleAndNoDomainWrites(t *testing.T) {
	f := planHTTPFixture(t)
	before := f.state(t)
	plan := getPlanHTTP(t, f)
	if len(plan.Plan.Audio.Contributors) != 1 || len(plan.Plan.Visuals) != 1 {
		t.Fatal("actual streams missing")
	}
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/audio"
	query := "?branchId=" + f.project.BranchID
	missing := request(f.api, "GET", base+"/requests/"+domain.ID()+query, nil, f.cookie, "")
	asRow(t, missing, 404)
	requestID := domain.ID()
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": plan.Plan.PlanDigest, "requestId": requestID}
	first := request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf)
	asRow(t, first, 202)
	var original domain.AudioPreviewResponse
	json.Unmarshal(first.Body.Bytes(), &original)
	replay := request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf)
	if replay.Code != 202 && replay.Code != 200 {
		t.Fatal(replay.Code, replay.Body.String())
	}
	var repeated domain.AudioPreviewResponse
	json.Unmarshal(replay.Body.Bytes(), &repeated)
	if original.TicketID != repeated.TicketID {
		t.Fatal("duplicate ticket")
	}
	current := readPreviewHTTP(t, f, base+"/requests/"+requestID+query)
	deadline := time.Now().Add(20 * time.Second)
	for current.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		current = readPreviewHTTP(t, f, original.StatusURL)
	}
	if current.Status != "ready" || current.Proxy == nil {
		t.Fatalf("real audio failed: %+v", current)
	}
	r := httptest.NewRequest("GET", current.Proxy.URL, nil)
	r.AddCookie(f.cookie)
	r.Header.Set("Range", "bytes=0-9")
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.Len() != 10 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("valid range", w.Code, w.Body.String())
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("plan/prepare/status/proxy changed domain or created Run/ASR")
	}
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE projects SET revision=revision+1 WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{original.StatusURL, current.Proxy.URL} {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(f.cookie)
		req.Header.Set("Range", "bytes=0-9")
		req.Header.Set("If-None-Match", w.Header().Get("ETag"))
		got := httptest.NewRecorder()
		f.api.ServeHTTP(got, req)
		v := asRow(t, got, 409)
		if domain.String(v, "code") != "render_plan_changed" || !strings.Contains(got.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("stale check bypass", got.Body.String())
		}
	}
	cancelled := request(f.api, "DELETE", base+"/requests/"+requestID+query, nil, f.cookie, f.csrf)
	asRow(t, cancelled, 200)
}
func TestRenderPlanAdmissionCASAndOriginalIdentity(t *testing.T) {
	f := planHTTPFixture(t)
	ctx := context.Background()
	plan := getPlanHTTP(t, f).Plan
	snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160, ExpectedPlanDigest: plan.PlanDigest}
	id := domain.ID()
	got, e := f.store.AcceptRenderPlan(ctx, f.actor, id, snap, plan, identity)
	if e != nil {
		t.Fatal(e)
	}
	if got.PlanDigest != plan.PlanDigest {
		t.Fatal("digest missing")
	}
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, plan, identity); e != nil {
		t.Fatal("replay", e)
	}
	var stored data.StoredRenderOptions
	var raw []byte
	if e = f.store.Pool.QueryRow(ctx, "SELECT options FROM media_exports WHERE id=$1", id).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(raw, &stored) != nil || stored.SchemaVersion != 2 || stored.RenderPlan.PlanDigest != plan.PlanDigest {
		t.Fatal("fixed plan not stored")
	}
	if _, e = f.store.Pool.Exec(ctx, "UPDATE projects SET revision=revision+1 WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, domain.ID(), snap, plan, identity); e == nil {
		t.Fatal("stale snapshot accepted")
	}
	prior, e := f.store.FindRenderRequest(ctx, f.actor, f.project.ID, id, identity)
	if e != nil || prior == nil || prior.PlanDigest != plan.PlanDigest {
		t.Fatal("original lost", e)
	}
	identity.Width = 320
	if _, e = f.store.FindRenderRequest(ctx, f.actor, f.project.ID, id, identity); e == nil {
		t.Fatal("identity rebinding accepted")
	}
	var count int
	if e = f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM media_exports").Scan(&count); e != nil || count != 1 {
		t.Fatal("duplicate domain job", e, count)
	}
}
