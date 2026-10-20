package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func longVideoHTTPFixedDelivery(t *testing.T, f assetSearchHTTPFixture, live *longVideoHTTPTemporal, v domain.LongVideoOutputV1, cover harness.LongVideoCoverReceiptV1) string {
	t.Helper()
	ctx := context.Background()
	if live == nil {
		t.Fatal("complete package requires original real Temporal media workflow")
	}
	if f.api.Media.Assets != f.api.Assets {
		f.api.Media.Close()
		f.api.Media = media.NewPlanService(f.store, f.api.Assets)
		t.Cleanup(f.api.Media.Close)
	}
	// Same V3 compile/admission primitives as cmd/api.configureMedia, through
	// the original authenticated /render route. The media worker is production.
	f.api.RenderHandler = func(w http.ResponseWriter, r *http.Request) {
		p, ok := Principal(r)
		if !ok {
			return
		}
		if !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "需要编辑权限"))
			return
		}
		var body struct {
			ID string `json:"id"`
			data.RenderRequestIdentity
		}
		if e := decode(w, r, &body); e != nil {
			fail(w, r, e)
			return
		}
		project := chi.URLParam(r, "projectID")
		old, e := f.store.FindRenderRequestV3(r.Context(), p, project, body.ID, body.RenderRequestIdentity)
		if e != nil {
			fail(w, r, e)
			return
		}
		if old != nil {
			respond(w, 202, old)
			return
		}
		if _, e = live.tc.CheckHealth(r.Context(), &client.CheckHealthRequest{}); e != nil {
			fail(w, r, e)
			return
		}
		snapshot, plan, e := f.api.Media.CompileV3(r.Context(), p, project, body.BranchID, media.Options{Mode: body.Mode, Width: body.Width, Height: body.Height})
		if e != nil {
			fail(w, r, e)
			return
		}
		accepted, e := f.store.AcceptRenderPlanV3(r.Context(), p, body.ID, snapshot, plan, body.RenderRequestIdentity)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 202, accepted)
	}
	width, height := 1080, 1920
	if v.Format == "horizontal" {
		width, height = 1920, 1080
	}
	url := "/api/v1/projects/" + f.project.ID
	planURL := fmt.Sprintf("%s/render-plan/v3?branchId=%s&mode=final&width=%d&height=%d", url, v.BranchID, width, height)
	w := request(f.api, "GET", planURL, nil, f.cookie, "")
	asRow(t, w, 200)
	var plan domain.RenderPlanResponseV3
	if e := json.Unmarshal(w.Body.Bytes(), &plan); e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	identity := data.RenderRequestIdentity{BranchID: v.BranchID, Mode: "final", Width: width, Height: height, ExpectedPlanDigest: plan.Plan.PlanDigest}
	input := domain.DecodeRow(identity)
	input["id"] = id
	asRow(t, request(f.api, "POST", url+"/render", input, f.cookie, f.csrf), 202)
	mw := worker.New(live.tc, media.PlanTaskQueueV3, worker.Options{MaxConcurrentActivityExecutionSize: 1, MaxConcurrentWorkflowTaskExecutionSize: 2})
	media.RegisterPlanV3(mw, f.store, f.api.Assets)
	if e := mw.Start(); e != nil {
		t.Fatal(e)
	}
	defer mw.Stop()
	if e := media.Dispatch(live.ctx, f.store, live.tc); e != nil {
		t.Fatal(e)
	}
	if e := live.tc.GetWorkflow(live.ctx, "orafo-export-"+id, "").Get(live.ctx, nil); e != nil {
		t.Fatal("actual final media workflow", e)
	}
	result := asRow(t, request(f.api, "POST", url+"/render", input, f.cookie, f.csrf), 202)
	if domain.String(result, "status") != "succeeded" {
		t.Fatal("actual final output not succeeded", result)
	}
	live.exports = append(live.exports, id)
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, v.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var brief domain.BriefDocument
	if e = json.Unmarshal(mustLongVideoHTTPJSON(snap.Brief["document"]), &brief); e != nil || len(brief.Deliverables) != 4 {
		t.Fatal("adopted branch lacks complete original delivery requirements", e, snap.Brief)
	}
	bindings := []domain.DeliveryBinding{}
	for _, req := range brief.Deliverables {
		b := domain.DeliveryBinding{RequirementID: req.ID, Kind: req.Role, RenderID: id, Language: "zh"}
		if req.Role == "cover" {
			b.AssetID = cover.Candidate.AssetID
		}
		bindings = append(bindings, b)
	}
	command := func(kind string, payload any, revs map[string]int64) domain.Command {
		return domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: v.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: kind, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revs, Payload: mustLongVideoHTTPJSON(payload)}
	}
	briefID := domain.String(snap.Brief, "id")
	briefRevision := int64(domain.Number(snap.Brief, "revision"))
	draftID, deliveryID := domain.ID(), domain.ID()
	save := command("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": bindings}, map[string]int64{briefID: briefRevision, draftID: 0})
	asRow(t, request(f.api, "POST", url+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, save), f.cookie, f.csrf), 200)
	contextRow := asRow(t, request(f.api, "GET", url+"/delivery?branchId="+v.BranchID, nil, f.cookie, ""), 200)
	freeze := command("delivery.freeze", domain.Row{"id": deliveryID, "draftId": draftID}, map[string]int64{briefID: briefRevision, draftID: 1, f.project.ID: int64(domain.Number(contextRow, "projectRevision"))})
	asRow(t, request(f.api, "POST", url+"/delivery/freeze", httpLeaseCommand(t, f.api, f.cookie, f.csrf, freeze), f.cookie, f.csrf), 200)
	fixed := asRow(t, request(f.api, "GET", url+"/delivery/"+deliveryID+"?branchId="+v.BranchID, nil, f.cookie, ""), 200)
	round := domain.DecodeRow(fixed["round"])
	roundID := domain.String(round, "id")
	approve := command("review.decide", domain.Row{"roundId": roundID, "decision": "approved", "note": "合成技术固定交付核对，不代表真实内容创作或人类听感验收"}, map[string]int64{roundID: 1})
	asRow(t, request(f.api, "POST", url+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, approve), f.cookie, f.csrf), 200)
	seal := command("delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": deliveryID}, map[string]int64{deliveryID: 1, roundID: 2})
	asRow(t, request(f.api, "POST", url+"/delivery/seal", httpLeaseCommand(t, f.api, f.cookie, f.csrf, seal), f.cookie, f.csrf), 200)
	download := request(f.api, "GET", url+"/delivery/"+deliveryID+"/download?branchId="+v.BranchID, nil, f.cookie, "")
	if download.Code != 200 {
		t.Fatal(download.Code, download.Body.String())
	}
	deliveryURL := url + "/delivery?branchId=" + v.BranchID
	deliveryContext := request(f.api, "GET", deliveryURL, nil, f.cookie, "")
	asRow(t, deliveryContext, 200)
	if base := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "fixed-"+v.ShortKey+"-"+v.Format+".zip"), download.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "delivery-context-"+v.ShortKey+"-"+v.Format+".json"), deliveryContext.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return deliveryID
}

func longVideoHTTPCompletePackage(t *testing.T, f assetSearchHTTPFixture, live *longVideoHTTPTemporal, in harness.LongVideoMethodInvocationRequestV1, selections []data.LongVideoPackageSelectionV1, outputs []domain.LongVideoOutputV1, covers []harness.LongVideoCoverReceiptV1) {
	t.Helper()
	ctx := context.Background()
	run := "/api/v1/projects/" + f.project.ID + "/long-video-methods/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	decode := func(method, path string, input, out any) {
		t.Helper()
		w := request(f.api, method, path, input, f.cookie, f.csrf)
		asRow(t, w, 200)
		if out != nil {
			reflect.ValueOf(out).Elem().Set(reflect.Zero(reflect.ValueOf(out).Elem().Type()))
			if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		longVideoMethodHTTPWire(t, method, path, input, json.RawMessage(w.Body.Bytes()))
	}
	var state data.LongVideoMethodRecordV1
	decode("GET", run+q, nil, &state)
	input := data.LongVideoPackageRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID(), ExpectedRevision: state.Revision, Name: "合成技术完整六版包", Variants: selections}
	var plan data.LongVideoPackagePlanV1
	decode("POST", run+"/package-preview", input, &plan)
	if len(plan.Manifest.Variants) != 6 || plan.ArchiveBytes <= 0 {
		t.Fatal("actual six versions missing")
	}
	var absent data.LongVideoPackageReceiptV1
	decode("GET", run+"/packages/"+input.OperationID+q, nil, &absent)
	if absent.State != "not_found" {
		t.Fatal("preview falsely registered complete package")
	}
	// The private import primitive cannot be submitted through the ordinary command route.
	bypass := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", plan.Command, f.cookie, f.csrf)
	if bypass.Code < 400 {
		t.Fatal("ordinary command bypassed complete package gates")
	}
	_, e := f.store.Pool.Exec(ctx, `CREATE FUNCTION synthetic_long_video_package_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.message_id='`+input.OperationID+`' THEN RAISE EXCEPTION 'synthetic final outbox fault'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_long_video_package_fail BEFORE INSERT ON production_outbox FOR EACH ROW EXECUTE FUNCTION synthetic_long_video_package_fail()`)
	if e != nil {
		t.Fatal(e)
	}
	body := LongVideoPackagePublishHTTPV1{Plan: plan}
	failed := request(f.api, "POST", run+"/packages", body, f.cookie, f.csrf)
	if failed.Code != 500 {
		t.Fatal("request did not reach synthetic final outbox failure", failed.Code, failed.Body.String())
	}
	var count int
	var parentState string
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets WHERE id=$1)+(SELECT count(*) FROM takes WHERE id=$2)+(SELECT count(*) FROM commands WHERE id=$3)+(SELECT count(*) FROM long_video_method_packages WHERE invocation_id=$4),r.state FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$4`, domain.LongVideoMethodID(in.InvocationID, "package-asset"), domain.LongVideoMethodID(in.InvocationID, "package-take"), plan.Command.CommandID, in.InvocationID).Scan(&count, &parentState); e != nil {
		t.Fatal(e)
	}
	if count != 0 || parentState == "succeeded" {
		t.Fatal("final outbox failure did not roll back complete original transaction", count, parentState)
	}
	if _, e = f.store.Pool.Exec(ctx, `DROP TRIGGER synthetic_long_video_package_fail ON production_outbox; DROP FUNCTION synthetic_long_video_package_fail()`); e != nil {
		t.Fatal(e)
	}
	var receipt, recovered data.LongVideoPackageReceiptV1
	decode("POST", run+"/packages", body, &receipt)
	decode("POST", run+"/packages", body, &recovered)
	if receipt.State != "applied" || !reflect.DeepEqual(receipt, recovered) {
		t.Fatal("original fixed package repeat differs")
	}
	decode("GET", run+"/packages/"+input.OperationID+q, nil, &recovered)
	if !reflect.DeepEqual(receipt, recovered) {
		t.Fatal("original package lookup differs")
	}
	decode("GET", run+q, nil, &state)
	if state.Package == nil || !reflect.DeepEqual(*state.Package, receipt) {
		t.Fatal("new session state omitted original complete package")
	}
	if live == nil {
		t.Fatal("complete parent requires real Temporal")
	}
	live.start(t)
	if e = live.tc.GetWorkflow(live.ctx, "orafo-plan-"+in.InvocationID, "").Get(live.ctx, nil); e != nil {
		t.Fatal("actual original parent did not finish", e)
	}
	download := request(f.api, "GET", run+"/packages/"+input.OperationID+"/download"+q, nil, f.cookie, "")
	if download.Code != 200 {
		t.Fatal(download.Code, download.Body.String())
	}
	actual := download.Body.Bytes()
	if data.Hash(string(actual)) != plan.ArchiveSHA256 || int64(len(actual)) != plan.ArchiveBytes {
		t.Fatal("download changed actual fixed package")
	}
	second := request(f.api, "GET", run+"/packages/"+input.OperationID+"/download"+q, nil, f.cookie, "")
	if !bytes.Equal(actual, second.Body.Bytes()) {
		t.Fatal("repeated archive changed bytes")
	}
	z, e := zip.NewReader(bytes.NewReader(actual), int64(len(actual)))
	if e != nil {
		t.Fatal(e)
	}
	files := map[string]*zip.File{}
	for _, file := range z.File {
		files[file.Name] = file
	}
	for i, v := range outputs {
		entry := files[v.ShortKey+"/"+v.Format+"/source.orafo.zip"]
		if entry == nil {
			t.Fatal("complete source missing")
		}
		raw, e := readArchiveFile(entry, 100<<20)
		if e != nil {
			t.Fatal(e)
		}
		longVideoHTTPArchiveBytesRoundtrip(t, f, v, covers[i], raw)
	}
	if base := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		if e = os.WriteFile(filepath.Join(dir, "actual-six-version-package.zip"), actual, 0600); e != nil {
			t.Fatal(e)
		}
	}
	live.packageCompleted = true
}
