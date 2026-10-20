package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"go.temporal.io/sdk/testsuite"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fadesPlanHTTPFixture(t *testing.T) (assetSearchHTTPFixture, domain.RenderPlanV4) {
	t.Helper()
	f := planHTTPFixture(t)
	clip := httpFadesMoveToAudio(t, f)
	c := httpFadesCommand(t, f, clip, domain.Row{"fadeInTick": 250, "fadeOutTick": 500})
	base := "/api/v1/projects/" + f.project.ID
	asRow(t, request(f.api, "POST", base+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	w := request(f.api, "GET", base+"/render-plan/v4?branchId="+f.project.BranchID+"&width=160&height=160", nil, f.cookie, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var response domain.RenderPlanResponseV4
	if e := json.Unmarshal(w.Body.Bytes(), &response); e != nil {
		t.Fatal(e)
	}
	if e := domain.ValidateRenderPlanIdentityV4(response.Plan); e != nil {
		t.Fatal(e)
	}
	return f, response.Plan
}
func fadesPreviewResponse(t *testing.T, w *httptest.ResponseRecorder) domain.ProgramPreviewResponse {
	t.Helper()
	if w.Code != 200 && w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var v domain.ProgramPreviewResponse
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if v.SchemaVersion != 4 || v.Kind != domain.ProgramPreviewKindV4 || v.Rendition != domain.ProgramPreviewRenditionV4 || v.Plan.SchemaVersion != 4 || !strings.Contains(v.StatusURL, "/program-v4/") {
		t.Fatal("wrong V4 preview identity", v)
	}
	return v
}
func fadesPrepareReady(t *testing.T, f assetSearchHTTPFixture, p domain.RenderPlanV4) (domain.ProgramPreviewResponse, domain.Row) {
	t.Helper()
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": p.PlanDigest, "requestId": domain.ID()}
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/program-v4"
	v := fadesPreviewResponse(t, request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf))
	deadline := time.Now().Add(20 * time.Second)
	for v.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
		v = fadesPreviewResponse(t, request(f.api, "GET", v.StatusURL, nil, f.cookie, ""))
	}
	if v.Status != "ready" || v.Proxy == nil {
		t.Fatal(v.Status, v.Reason)
	}
	return v, body
}
func TestFadesV4HTTPVersionIsolationBoundedLifecycleAndAccess(t *testing.T) {
	f, p := fadesPlanHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID
	q := "?branchId=" + f.project.BranchID
	before := programHTTPState(t, f)
	for _, route := range []string{"/render-plan", "/render-plan/v3"} {
		asRow(t, request(f.api, "GET", base+route+q, nil, f.cookie, ""), 422)
	}
	v, body := fadesPrepareReady(t, f, p)
	again := fadesPreviewResponse(t, request(f.api, "POST", base+"/render-preview/program-v4/prepare", body, f.cookie, f.csrf))
	if again.TicketID != v.TicketID {
		t.Fatal("duplicate intent replaced")
	}
	for _, version := range []string{"audio", "program", "program-v3"} {
		old := base + "/render-preview/" + version
		asRow(t, request(f.api, "GET", old+"/tickets/"+v.TicketID+q, nil, f.cookie, ""), 404)
		asRow(t, request(f.api, "GET", old+"/requests/"+domain.String(body, "requestId")+q, nil, f.cookie, ""), 404)
		asRow(t, request(f.api, "POST", old+"/prepare", body, f.cookie, f.csrf), 409)
	}
	full := request(f.api, "GET", v.Proxy.URL, nil, f.cookie, "")
	if full.Code != 200 || int64(full.Body.Len()) != v.Proxy.Size {
		t.Fatal("actual proxy")
	}
	for _, test := range []struct {
		headers map[string]string
		status  int
	}{{map[string]string{"Range": "bytes=0-15"}, 206}, {map[string]string{"If-None-Match": full.Header().Get("ETag")}, 304}, {map[string]string{"Range": "bytes=999999999-"}, 416}} {
		w := programRangeRequest(f, v.Proxy.URL, f.cookie, test.headers)
		if w.Code != test.status || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("V4 range/conditional", w.Code)
		}
	}
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("readonly preview wrote domain")
	}
	invite := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "v4-reader", "password": "v4-reader-password"}, nil, "")
	session := asRow(t, joined, 201)
	viewer := joined.Result().Cookies()[0]
	asRow(t, request(f.api, "GET", v.StatusURL, nil, viewer, ""), 404)
	body["requestId"] = domain.ID()
	own := fadesPreviewResponse(t, request(f.api, "POST", base+"/render-preview/program-v4/prepare", body, viewer, domain.String(session, "csrfToken")))
	if own.TicketID == v.TicketID {
		t.Fatal("cross actor ticket")
	}
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET disabled_at=now() WHERE user_id=$1", user); e != nil {
		t.Fatal(e)
	}
	if w := request(f.api, "GET", own.StatusURL, nil, viewer, ""); w.Code != 401 && w.Code != 403 {
		t.Fatal("revoked V4 remains accessible", w.Code)
	}
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE projects SET revision=revision+1 WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	asRow(t, programRangeRequest(f, v.Proxy.URL, f.cookie, map[string]string{"If-None-Match": full.Header().Get("ETag")}), 409)
	asRow(t, request(f.api, "DELETE", base+"/render-preview/program-v4/tickets/"+v.TicketID+q, nil, f.cookie, f.csrf), 200)
}

func TestFadesV4AdmissionActualActivityPublicationAndCrashRecovery(t *testing.T) {
	f, p := fadesPlanHTTPFixture(t)
	ctx := context.Background()
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	v, _ := fadesPrepareReady(t, f, p)
	proxy := request(f.api, "GET", v.Proxy.URL, nil, f.cookie, "")
	if proxy.Code != 200 {
		t.Fatal(proxy.Code)
	}
	id := domain.ID()
	identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160, ExpectedPlanDigest: p.PlanDigest}
	raw, _ := json.Marshal(p)
	var forged domain.RenderPlanV4
	_ = json.Unmarshal(raw, &forged)
	forged.Audio.Contributors[0].Envelope.AudioFades.FadeInTick = 200
	forged.Audio.Contributors[0].Envelope.Samples.FadeInSamples = 9600
	forged.PlanDigest = domain.RenderPlanDigestV4(forged)
	forgedRequest := identity
	forgedRequest.ExpectedPlanDigest = forged.PlanDigest
	if _, e = f.store.AcceptRenderPlanV4(ctx, f.actor, domain.ID(), snap, forged, forgedRequest); e == nil {
		t.Fatal("rehash bypassed saved intent")
	}
	if _, e = f.store.AcceptRenderPlanV4(ctx, f.actor, id, snap, p, identity); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.FindRenderRequest(ctx, f.actor, f.project.ID, id, identity); e == nil {
		t.Fatal("V2 rebound V4 ID")
	}
	if _, e = f.store.FindRenderRequestV3(ctx, f.actor, f.project.ID, id, identity); e == nil {
		t.Fatal("V3 rebound V4 ID")
	}
	prior, e := f.store.FindRenderRequestV4(ctx, f.actor, f.project.ID, id, identity)
	if e != nil || prior == nil || prior.PlanDigest != p.PlanDigest {
		t.Fatal("original V4 receipt", e)
	}
	if e = (&media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}).Execute(ctx, id); e == nil {
		t.Fatal("V2 executed V4")
	}
	if e = (&media.PlanActivitiesV3{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}).Execute(ctx, id); e == nil {
		t.Fatal("V3 executed V4")
	}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	act := &media.PlanActivitiesV4{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	env.RegisterActivity(act.Execute)
	if _, e = env.ExecuteActivity(act.Execute, id); e != nil {
		t.Fatal("actual V4 activity", e)
	}
	var state, asset string
	var reportRaw []byte
	if e = f.store.Pool.QueryRow(ctx, "SELECT state,asset_id,report FROM media_exports WHERE id=$1", id).Scan(&state, &asset, &reportRaw); e != nil {
		t.Fatal(e)
	}
	var report media.PlanReport
	if json.Unmarshal(reportRaw, &report) != nil || state != "succeeded" || report.RenderPlan != domain.RenderPlanSummaryV4(p) || report.Toolchain != p.ExecutionProfile {
		t.Fatal("V4 publication identity", state, string(reportRaw))
	}
	output := request(f.api, "GET", "/api/v1/assets/"+asset+"/file", nil, f.cookie, "")
	if output.Code != 200 || !bytes.Equal(proxy.Body.Bytes(), output.Body.Bytes()) {
		t.Fatal("HTTP proxy/final whole MP4 differs", output.Code)
	}
	after, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil || domain.RenderDigest(after.Clips) != domain.RenderDigest(snap.Clips) {
		t.Fatal("publication changed clip intent", e)
	}
	if _, e = os.Stat(filepath.Join(f.api.Assets.Root, "exports", id+".v4")); e != nil {
		t.Fatal("V4 spool absent", e)
	}
	for _, suffix := range []string{".v2", ".v3"} {
		if _, e = os.Stat(filepath.Join(f.api.Assets.Root, "exports", id+suffix)); !os.IsNotExist(e) {
			t.Fatal("wrong spool written")
		}
	}
	if _, e = f.store.Pool.Exec(ctx, "UPDATE media_exports SET state='running',asset_id=NULL,report=NULL WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	if _, e = env.ExecuteActivity(act.Execute, id); e != nil {
		t.Fatal("V4 spool recovery", e)
	}
	latest, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil || len(latest.Assets) != len(after.Assets) {
		t.Fatal("recovery duplicated output", e)
	}
}
