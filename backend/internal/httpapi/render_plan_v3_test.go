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

func pictureHTTPFixture(t *testing.T) (assetSearchHTTPFixture, domain.Command) {
	t.Helper()
	f := planHTTPFixture(t)
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	row := snap.Clips[0]
	visual := domain.DefaultClipVisual()
	visual.ScaleBP = 7500
	visual.OpacityBP = 5000
	payload, _ := json.Marshal(domain.Row{"usageId": domain.String(row, "id"), "visual": visual})
	c := domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: "clip.visual.set", WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{domain.String(row, "entityId")}, UsageIDs: []string{domain.String(row, "id")}}, ExpectedRevisions: map[string]int64{domain.String(row, "id"): int64(domain.Number(row, "revision"))}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	return f, c
}
func picturePlanHTTP(t *testing.T, f assetSearchHTTPFixture) domain.RenderPlanV3 {
	t.Helper()
	w := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/render-plan/v3?branchId="+f.project.BranchID+"&width=160&height=160", nil, f.cookie, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var response domain.RenderPlanResponseV3
	if e := json.Unmarshal(w.Body.Bytes(), &response); e != nil {
		t.Fatal(e)
	}
	if e := domain.ValidateRenderPlanIdentityV3(response.Plan); e != nil {
		t.Fatal(e)
	}
	return response.Plan
}
func picturePreviewResponse(t *testing.T, w *httptest.ResponseRecorder) domain.ProgramPreviewResponse {
	t.Helper()
	if w.Code != 200 && w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var v domain.ProgramPreviewResponse
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if v.SchemaVersion != 3 || v.Kind != domain.ProgramPreviewKindV3 || v.Rendition != domain.ProgramPreviewRenditionV3 || v.Plan.SchemaVersion != 3 || !strings.Contains(v.StatusURL, "/program-v3/") {
		t.Fatal("wrong isolated v3 contract", v)
	}
	return v
}
func TestPictureV3HTTPReceiptPreviewIsolationRangeAndRevocation(t *testing.T) {
	f, command := pictureHTTPFixture(t)
	p := picturePlanHTTP(t, f)
	before := programHTTPState(t, f)
	base := "/api/v1/projects/" + f.project.ID
	query := "?branchId=" + f.project.BranchID
	receipt := base + "/clips/" + command.Scope.UsageIDs[0] + "/visual/commands/" + command.CommandID + query
	read := asRow(t, request(f.api, "GET", receipt, nil, f.cookie, ""), 200)
	if domain.String(read, "commandId") != command.CommandID || domain.String(domain.DecodeRow(read["result"]), "commandId") != command.CommandID {
		t.Fatal("receipt not exact original")
	}
	asRow(t, request(f.api, "GET", strings.Replace(receipt, command.Scope.UsageIDs[0], domain.ID(), 1), nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "GET", receipt+"&branchId="+f.project.BranchID, nil, f.cookie, ""), 400)
	asRow(t, request(f.api, "GET", base+"/render-plan"+query, nil, f.cookie, ""), 422)
	id := domain.ID()
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": p.PlanDigest, "requestId": id}
	route := base + "/render-preview/program-v3"
	asRow(t, request(f.api, "POST", route+"/prepare", body, f.cookie, "wrong"), 403)
	asRow(t, request(f.api, "GET", route+"/requests/"+id+query, nil, f.cookie, ""), 404)
	v := picturePreviewResponse(t, request(f.api, "POST", route+"/prepare", body, f.cookie, f.csrf))
	ticket := v.TicketID
	deadline := time.Now().Add(20 * time.Second)
	for v.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
		v = picturePreviewResponse(t, request(f.api, "GET", v.StatusURL, nil, f.cookie, ""))
	}
	if v.Status != "ready" || v.Proxy == nil {
		t.Fatal(v.Status, v.Reason)
	}
	duplicate := picturePreviewResponse(t, request(f.api, "POST", route+"/prepare", body, f.cookie, f.csrf))
	if duplicate.TicketID != ticket {
		t.Fatal("duplicate prepare replaced identity")
	}
	for _, version := range []string{"audio", "program"} {
		old := base + "/render-preview/" + version
		asRow(t, request(f.api, "GET", old+"/tickets/"+ticket+query, nil, f.cookie, ""), 404)
		asRow(t, request(f.api, "GET", old+"/requests/"+id+query, nil, f.cookie, ""), 404)
		asRow(t, request(f.api, "POST", old+"/prepare", body, f.cookie, f.csrf), 409)
	}
	full := request(f.api, "GET", v.Proxy.URL, nil, f.cookie, "")
	if full.Code != 200 || int64(full.Body.Len()) != v.Proxy.Size {
		t.Fatal("program bytes", full.Code)
	}
	for _, test := range []struct {
		headers map[string]string
		status  int
	}{{map[string]string{"Range": "bytes=0-15"}, 206}, {map[string]string{"If-None-Match": full.Header().Get("ETag")}, 304}, {map[string]string{"Range": "bytes=999999999-"}, 416}} {
		w := programRangeRequest(f, v.Proxy.URL, f.cookie, test.headers)
		if w.Code != test.status || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("v3 range/conditional", w.Code, w.Header())
		}
	}
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("v3 read/preview changed domain state")
	}
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "v3-reader", "password": "v3-read-test-password"}, nil, "")
	session := asRow(t, joined, 201)
	viewer := joined.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	asRow(t, request(f.api, "GET", receipt, nil, viewer, ""), 404)
	asRow(t, request(f.api, "GET", v.StatusURL, nil, viewer, ""), 404)
	body["requestId"] = domain.ID()
	own := picturePreviewResponse(t, request(f.api, "POST", route+"/prepare", body, viewer, csrf))
	if own.TicketID == ticket {
		t.Fatal("actor interest shared")
	}
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET disabled_at=now() WHERE user_id=$1", user); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", own.StatusURL, nil, viewer, "")
	if w.Code != 401 && w.Code != 403 {
		t.Fatal("revoked reader retained media", w.Code)
	}
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE projects SET revision=revision+1 WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	asRow(t, programRangeRequest(f, v.Proxy.URL, f.cookie, map[string]string{"If-None-Match": full.Header().Get("ETag")}), 409)
	asRow(t, request(f.api, "DELETE", route+"/requests/"+id+query, nil, f.cookie, f.csrf), 200)
	// The receipt survives later changes and is never itself a snapshot rewrite.
	asRow(t, request(f.api, "GET", receipt, nil, f.cookie, ""), 200)
}

func TestPictureV3AdmissionActualActivityAndVersionedSpool(t *testing.T) {
	f, _ := pictureHTTPFixture(t)
	p := picturePlanHTTP(t, f)
	ctx := context.Background()
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	requestID := domain.ID()
	identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160, ExpectedPlanDigest: p.PlanDigest}
	forged := p
	forged.Visuals = append([]domain.RenderVisualV3{}, p.Visuals...)
	visual := *p.Visuals[0].Visual
	visual.OpacityBP = 2500
	forged.Visuals[0].Visual = &visual
	forged.PlanDigest = domain.RenderPlanDigestV3(forged)
	forgedRequest := identity
	forgedRequest.ExpectedPlanDigest = forged.PlanDigest
	if _, e = f.store.AcceptRenderPlanV3(ctx, f.actor, domain.ID(), snap, forged, forgedRequest); e == nil {
		t.Fatal("rehashed visual ignored frozen snapshot intent")
	}
	if _, e = f.store.AcceptRenderPlanV3(ctx, f.actor, requestID, snap, p, identity); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.FindRenderRequest(ctx, f.actor, f.project.ID, requestID, identity); e == nil {
		t.Fatal("V2 read rebound v3 export ID")
	}
	prior, e := f.store.FindRenderRequestV3(ctx, f.actor, f.project.ID, requestID, identity)
	if e != nil || prior == nil || prior.PlanDigest != p.PlanDigest {
		t.Fatal("original V3 receipt not recovered", e)
	}
	if e = (&media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}).Execute(ctx, requestID); e == nil {
		t.Fatal("V2 activity executed V3")
	}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	act := &media.PlanActivitiesV3{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	env.RegisterActivity(act.Execute)
	if _, e = env.ExecuteActivity(act.Execute, requestID); e != nil {
		t.Fatal("actual V3 activity", e)
	}
	var state, asset string
	var raw []byte
	if e = f.store.Pool.QueryRow(ctx, "SELECT state,asset_id,report FROM media_exports WHERE id=$1", requestID).Scan(&state, &asset, &raw); e != nil {
		t.Fatal(e)
	}
	var report media.PlanReport
	if json.Unmarshal(raw, &report) != nil || state != "succeeded" || report.RenderPlan.SchemaVersion != 3 || report.RenderPlan != domain.RenderPlanSummaryV3(p) || report.Toolchain != p.ExecutionProfile {
		t.Fatal("publication not fixed V3", state, string(raw))
	}
	after, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil || domain.RenderDigest(after.Clips) != domain.RenderDigest(snap.Clips) {
		t.Fatal("publication changed saved clips", e)
	}
	for _, take := range after.Takes {
		if domain.String(take, "assetId") == asset && take["selected"] == true {
			t.Fatal("output adopted")
		}
	}
	if _, e = os.Stat(filepath.Join(f.api.Assets.Root, "exports", requestID+".v3")); e != nil {
		t.Fatal("v3 spool absent", e)
	}
	if _, e = os.Stat(filepath.Join(f.api.Assets.Root, "exports", requestID+".v2")); !os.IsNotExist(e) {
		t.Fatal("v3 wrote v2 spool")
	}
	// Simulate only this isolated test row's publication crash. Stable operation ID
	// and attempt fence must reuse exactly one asset on recovery.
	if _, e = f.store.Pool.Exec(ctx, "UPDATE media_exports SET state='running',asset_id=NULL,report=NULL WHERE id=$1", requestID); e != nil {
		t.Fatal(e)
	}
	if _, e = env.ExecuteActivity(act.Execute, requestID); e != nil {
		t.Fatal("v3 spool recovery", e)
	}
	latest, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil || len(latest.Assets) != len(after.Assets) {
		t.Fatal("recovery duplicated asset", e)
	}
}
