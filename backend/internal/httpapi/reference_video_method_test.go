package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/media"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type referenceHTTPFixture struct {
	s          *Server
	store      *data.Store
	a          *harness.Activities
	p          data.Principal
	project    domain.Project
	cookie     *http.Cookie
	csrf, base string
	scope      harness.Scope
	in         harness.CreateReferenceVideoAnalysisV1
	raw        []byte
}

func referenceHTTPFixtureNew(t *testing.T) *referenceHTTPFixture {
	return referenceHTTPFixtureAudio(t, false)
}
func referenceHTTPFixtureAudio(t *testing.T, audio bool) *referenceHTTPFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("fixed Linux ffmpeg/prlimit required")
	}
	a, store, p, project, s, cookie, csrf := productHTTPProductionFixture(t)
	a.Gateway = &gateway.Gateway{}
	a.ConfigureReferenceVideoLocal(store, s.Assets)
	s.DomainMethods = harness.NewService(store.Pool, nil, a.Gateway)
	file := filepath.Join(t.TempDir(), "reference.mp4")
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc2=size=64x48:rate=4:duration=2"}
	if audio {
		args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:a", "aac", "-ar", "16000", "-ac", "1")
	}
	args = append(args, "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-y", file)
	cmd := exec.Command("ffmpeg", args...)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("clip: %v %s", e, b)
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	asset, take, e := s.Assets.Register(context.Background(), p, project.ID, "", "reference.mp4", "video/mp4", bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	budget := domain.ReferenceVideoBudgetV1{MaxInputBytes: 1 << 20, MaxFrames: 20, MaxDecodedPixels: 1000000, MaxOutputBytes: 1 << 20, MaxSegments: 8, CPUSeconds: 20, WallSeconds: 30}
	f := &referenceHTTPFixture{s: s, store: store, a: a, p: p, project: project, cookie: cookie, csrf: csrf, scope: harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}, raw: raw}
	f.base = "/api/v1/projects/" + project.ID + "/reference-video-methods"
	var rev int64
	if e = store.Pool.QueryRow(context.Background(), `SELECT revision FROM creative_entities WHERE id=$1 AND branch_id=$2`, take.EntityID, project.BranchID).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	selection := domain.ReferenceVideoSourceSelectionV1{SchemaVersion: 1, BranchID: project.BranchID, EntityID: take.EntityID, EntityRevision: rev, TakeID: take.ID, TakeRevision: take.Revision, Budget: budget}
	var preview media.ReferenceVideoInspectionV1
	f.call(t, "POST", f.base+"/source-preview", selection, &preview)
	if preview.Source.AssetID != asset.ID || preview.FrameCount != 8 || preview.AudioStreams != map[bool]int{false: 0, true: 1}[audio] {
		t.Fatalf("real preview %+v", preview)
	}
	referenceWire(t, "source-request", selection)
	referenceWire(t, "source-preview", preview)
	f.in = harness.CreateReferenceVideoAnalysisV1{SchemaVersion: 1, OperationID: domain.ID(), Request: domain.ReferenceVideoAnalysisRequestV1{SchemaVersion: 1, Source: preview.Source, Range: domain.ReferenceVideoRangeV1{TimeBase: preview.TimeBase, StartPTS: preview.StartPTS, EndPTS: preview.EndPTS}, Budget: budget, CutThresholdPPM: 1, MinimumSegmentTicks: 4096}, ExpectedProfileDigest: preview.Profile.Digest, MaxDurationSeconds: 180}
	return f
}
func referenceWire(t *testing.T, name string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_REFERENCE_METHOD_WIRE_DIR"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		raw, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		file := filepath.Join(dir, t.Name()+"-"+name+".json")
		if e = os.MkdirAll(filepath.Dir(file), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(file, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func (f *referenceHTTPFixture) path() string  { return f.base + "/analyses/" + f.in.OperationID }
func (f *referenceHTTPFixture) query() string { return "?branchId=" + f.project.BranchID }
func (f *referenceHTTPFixture) call(t *testing.T, method, path string, in, out any) []byte {
	t.Helper()
	r := request(f.s, method, path, in, f.cookie, f.csrf)
	if r.Code != 200 {
		t.Fatalf("%s %s: %d %s", method, path, r.Code, r.Body.String())
	}
	if out != nil {
		if e := json.Unmarshal(r.Body.Bytes(), out); e != nil {
			t.Fatal(e)
		}
	}
	return r.Body.Bytes()
}
func (f *referenceHTTPFixture) admit(t *testing.T) harness.ReferenceVideoAdmissionV1 {
	var ad harness.ReferenceVideoAdmissionV1
	raw := f.call(t, "POST", f.base+"/analyses", f.in, &ad)
	if ad.State != "accepted" {
		t.Fatalf("admission %s", raw)
	}
	referenceWire(t, "admission-request", f.in)
	referenceWire(t, "admission", ad)
	return ad
}
func (f *referenceHTTPFixture) execute(t *testing.T, ad harness.ReferenceVideoAdmissionV1) {
	t.Helper()
	tick, e := f.a.ProductionReconcile(context.Background(), harness.ProductionTickInput{PlanID: ad.PlanID})
	if e != nil {
		t.Fatal(e)
	}
	if len(tick.Dispatch) != 1 {
		t.Fatalf("dispatch %+v", tick)
	}
	if tick.Dispatch[0].Provider {
		t.Fatal("local recipe became provider")
	}
	if _, e = f.a.ProductionExecuteLocal(context.Background(), tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionReconcile(context.Background(), harness.ProductionTickInput{PlanID: ad.PlanID}); e != nil {
		t.Fatal(e)
	}
}
func TestReferenceVideoHTTPActualSourceDurablePNGAndReplay(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ctx := context.Background()
	ad := f.admit(t)
	var recovered harness.ReferenceVideoAdmissionV1
	f.call(t, "GET", f.path()+"/admission"+f.query(), nil, &recovered)
	if string(productHTTPJSON(ad)) != string(productHTTPJSON(recovered)) {
		t.Fatal("lost admission reply changed")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.a.ReferenceVideoLocal.Admit(ctx, f.scope, f.in)
			if e == nil && v.RequestHash != ad.RequestHash {
				e = fmt.Errorf("different original")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var plans, bindings, starts int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&plans)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM reference_video_bindings`).Scan(&bindings)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_outbox WHERE kind='start'`).Scan(&starts)
	if plans != 1 || bindings != 1 || starts != 1 {
		t.Fatalf("duplicated %d %d %d", plans, bindings, starts)
	}
	var before int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities`).Scan(&before)
	f.execute(t, ad)
	var view harness.ReferenceVideoViewV1
	f.call(t, "GET", f.path()+f.query(), nil, &view)
	if view.Run.State != harness.Succeeded || view.Result == nil || view.CurrentUseState != "current" || len(view.Result.Segments) < 2 {
		t.Fatalf("view %+v", view)
	}
	referenceWire(t, "completed", view)
	for i, seg := range view.Result.Segments {
		r := request(f.s, "GET", fmt.Sprintf("%s/frames/%d%s", f.path(), i, f.query()), nil, f.cookie, f.csrf)
		if r.Code != 200 || r.Header().Get("ETag") != `"`+seg.Evidence.PNGSHA256+`"` || len(r.Body.Bytes()) != int(seg.Evidence.PNGBytes) || seg.HumanContentConfirmed || seg.Origin != "algorithm-candidate" {
			t.Fatal("real PNG or human state", r.Code, r.Body.String())
		}
	}
	if _, e := f.a.ProductionExecuteLocal(ctx, harness.ProductionDispatch{TaskID: ad.TaskID, RunID: ad.RunID, Generation: 1}); e != nil {
		t.Fatal(e)
	}
	var results, artifacts, attempts, entities int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM reference_video_results`).Scan(&results)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_artifacts`).Scan(&artifacts)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities`).Scan(&entities)
	if results != 1 || artifacts != 1 || attempts != 0 || entities != before {
		t.Fatalf("side effects %d %d %d %d/%d", results, artifacts, attempts, entities, before)
	}
	// A harmless object revision change invalidates new use, not the original receipt.
	_, e := f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1 AND branch_id=$2`, f.in.Request.Source.EntityID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	f.call(t, "GET", f.path()+f.query(), nil, &view)
	if view.CurrentUseState != "source_changed" {
		t.Fatal("stale not shown")
	}
	referenceWire(t, "source-changed", view)
	f.call(t, "GET", f.path()+"/admission"+f.query(), nil, &recovered)
	if recovered.RequestHash != ad.RequestHash {
		t.Fatal("historic mutated")
	}
	_, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	f.call(t, "GET", f.path()+"/admission"+f.query(), nil, &recovered)
	if r := request(f.s, "POST", f.base+"/analyses", f.in, f.cookie, f.csrf); r.Code != 403 {
		t.Fatal("reader edit", r.Code)
	}
	_, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{f.path() + f.query(), f.path() + "/admission" + f.query(), f.path() + "/frames/0" + f.query()} {
		r := request(f.s, "GET", path, nil, f.cookie, f.csrf)
		if r.Code != 401 && r.Code != 403 {
			t.Fatal("revoked read", r.Code, r.Body.String())
		}
	}
}
func TestReferenceVideoHTTPControlsRejectedAndStrict(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ctx := context.Background()
	bad := domain.DecodeRow(f.in)
	bad["provider"] = true
	r := request(f.s, "POST", f.base+"/analyses", bad, f.cookie, f.csrf)
	if r.Code != 400 {
		t.Fatal("strict", r.Code)
	}
	ad := f.admit(t)
	var view harness.ReferenceVideoViewV1
	f.call(t, "GET", f.path()+f.query(), nil, &view)
	control := harness.ReferenceVideoControlV1{MessageID: domain.ID(), BranchID: f.project.BranchID, ExpectedPlanRevision: view.Production.Revision, ExpectedTaskRevision: view.Production.Tasks[0].Revision, Kind: "pause"}
	var receipt harness.ReferenceVideoControlReceiptV1
	f.call(t, "POST", f.path()+"/controls", control, &receipt)
	var again harness.ReferenceVideoControlReceiptV1
	f.call(t, "GET", f.path()+"/controls/"+control.MessageID+f.query(), nil, &again)
	if string(productHTTPJSON(receipt)) != string(productHTTPJSON(again)) || receipt.ProductionInput == nil || receipt.ProductionInput.Receipt != "received" {
		t.Fatalf("control receipt %s %s", productHTTPJSON(receipt), productHTTPJSON(again))
	}
	referenceWire(t, "pause-request", control)
	referenceWire(t, "pause-receipt", again)
	if _, e := f.a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: ad.PlanID}); e != nil {
		t.Fatal(e)
	}
	f.call(t, "GET", f.path()+f.query(), nil, &view)
	control.MessageID = domain.ID()
	control.Kind = "resume"
	control.ExpectedPlanRevision = view.Production.Revision
	control.ExpectedTaskRevision = view.Production.Tasks[0].Revision
	f.call(t, "POST", f.path()+"/controls", control, &receipt)
	if _, e := f.a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: ad.PlanID}); e != nil {
		t.Fatal(e)
	}
	// Ending the original task prevents a late local child from publishing evidence.
	f.call(t, "GET", f.path()+f.query(), nil, &view)
	control.MessageID = domain.ID()
	control.Kind = "cancel"
	control.ExpectedPlanRevision = view.Production.Revision
	control.ExpectedTaskRevision = view.Production.Tasks[0].Revision
	f.call(t, "POST", f.path()+"/controls", control, &receipt)
	if _, e := f.a.ProductionExecuteLocal(ctx, harness.ProductionDispatch{TaskID: ad.TaskID, RunID: ad.RunID, Generation: 1}); e != nil {
		t.Fatal(e)
	}
	var count int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM reference_video_results`).Scan(&count)
	if count != 0 {
		t.Fatal("cancelled child published")
	}
	// Fixed profile mismatch is durable, transient unavailability is not.
	f.in.OperationID = domain.ID()
	f.in.ExpectedProfileDigest = strings.Repeat("a", 64)
	var reject harness.ReferenceVideoAdmissionV1
	f.call(t, "POST", f.base+"/analyses", f.in, &reject)
	if reject.State != "rejected" {
		t.Fatal("profile rejection")
	}
	referenceWire(t, "rejected", reject)
	f.call(t, "GET", f.path()+"/admission"+f.query(), nil, &againJSON{Want: reject.RequestHash, t: t})
	f.in.ExpectedProfileDigest = strings.Repeat("b", 64)
	if _, e := f.a.ReferenceVideoLocal.Admit(ctx, f.scope, f.in); e == nil {
		t.Fatal("same ID request mutated")
	}
	spec := harness.ProductionSpec{Goal: "generic", MaxConcurrent: 1, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 180}, Tasks: []harness.ProductionTaskSpec{{LocalID: "inspect", RoleID: "technical_reviewer", RoleRevision: 1, Recipe: "asset.inspect", TargetObjectID: f.in.Request.Source.EntityID, SourceAssetID: f.in.Request.Source.AssetID, Goal: "inspect", DependsOn: []string{}, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 180}}}}
	_, e := f.a.Repo.CreateProduction(ctx, f.in.OperationID, f.scope, spec)
	if e == nil || !strings.Contains(e.Error(), "METHOD_INVOCATION_ID_CONFLICT") {
		t.Fatalf("generic rejected ID fence: %v", e)
	}
	f.in.OperationID = domain.ID()
	var absent harness.ReferenceVideoAdmissionV1
	f.call(t, "GET", f.path()+"/admission"+f.query(), nil, &absent)
	if absent.State != "not_found" || absent.Request != nil {
		t.Fatal("absence")
	}
	referenceWire(t, "not-found", absent)
}

type againJSON struct {
	Want string
	t    *testing.T
}

func (a *againJSON) UnmarshalJSON(b []byte) error {
	var v harness.ReferenceVideoAdmissionV1
	if e := json.Unmarshal(b, &v); e != nil {
		return e
	}
	if v.RequestHash != a.Want {
		a.t.Fatal("rejected original changed")
	}
	return nil
}

func TestReferenceVideoHTTPTransientReadErrorsAndTamper(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ctx := context.Background()
	original := os.Getenv("ORAFO_FFMPEG")
	t.Setenv("ORAFO_FFMPEG", "/missing/reference-video-ffmpeg")
	r := request(f.s, "POST", f.base+"/analyses", f.in, f.cookie, f.csrf)
	if r.Code != 503 {
		t.Fatalf("tool unavailable %d %s", r.Code, r.Body.String())
	}
	var n int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM reference_video_admissions`).Scan(&n)
	if n != 0 {
		t.Fatal("transient became durable")
	}
	t.Setenv("ORAFO_FFMPEG", original)
	ad := f.admit(t)
	f.execute(t, ad)
	if _, e := f.store.Pool.Exec(ctx, `ALTER TABLE reference_video_admissions RENAME TO reference_video_admissions_unavailable`); e != nil {
		t.Fatal(e)
	}
	r = request(f.s, "GET", f.path()+"/admission"+f.query(), nil, f.cookie, f.csrf)
	if r.Code != 503 {
		t.Fatalf("SQL read must retain unknown %d %s", r.Code, r.Body.String())
	}
	if _, e := f.store.Pool.Exec(ctx, `ALTER TABLE reference_video_admissions_unavailable RENAME TO reference_video_admissions`); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE reference_video_frames SET png=set_byte(png,0,0) WHERE plan_id=$1 AND frame_index=0`, ad.PlanID); e != nil {
		t.Fatal(e)
	}
	r = request(f.s, "GET", f.path()+"/frames/0"+f.query(), nil, f.cookie, f.csrf)
	if r.Code != 409 || strings.Contains(r.Header().Get("Content-Type"), "image/png") {
		t.Fatal("tampered PNG disclosed", r.Code)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE reference_video_admissions SET receipt=jsonb_set(receipt,'{runId}',to_jsonb($2::text)) WHERE operation_id=$1`, ad.OperationID, domain.ID()); e != nil {
		t.Fatal(e)
	}
	r = request(f.s, "GET", f.path()+"/admission"+f.query(), nil, f.cookie, f.csrf)
	if r.Code != 409 {
		t.Fatal("changed receipt run ID trusted", r.Code)
	}
	second, e := f.store.CreateProject(ctx, f.p, "unrelated", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	foreign := f.scope
	foreign.ProjectID = second.ID
	foreign.BranchID = second.BranchID
	if _, e = f.a.ReferenceVideoLocal.Admission(ctx, foreign, ad.OperationID); e == nil {
		t.Fatal("cross project receipt disclosed")
	}
}
func TestReferenceVideoHTTPSourceChangedBeforeDispatchAndControlGuard(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ctx := context.Background()
	ad := f.admit(t)
	plan, e := f.a.Repo.Production(ctx, ad.PlanID)
	if e != nil {
		t.Fatal(e)
	}
	input := harness.ProductionInput{MessageID: domain.ID(), PlanID: ad.PlanID, ActorID: f.p.UserID, Kind: "accept", TaskIDs: []string{ad.TaskID}, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevisions: map[string]int64{ad.TaskID: plan.Tasks[0].Revision}}
	if _, e = f.a.Repo.AcceptProductionInput(ctx, input); e == nil || !strings.Contains(e.Error(), "REFERENCE_VIDEO_INPUT_REQUIRED") {
		t.Fatal("generic accept changed analysis", e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1 AND branch_id=$2`, f.in.Request.Source.EntityID, f.project.BranchID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, harness.ProductionDispatch{TaskID: ad.TaskID, RunID: ad.RunID, Generation: 1}); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Get(ctx, ad.RunID)
	if e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Failed || !strings.Contains(run.Reason, "reference_video_source_changed") {
		t.Fatal("source fence", run.State, run.Reason)
	}
	var count int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM reference_video_results`).Scan(&count)
	if count != 0 {
		t.Fatal("stale analysis published")
	}
	f.in.OperationID = domain.ID()
	var reject harness.ReferenceVideoAdmissionV1
	f.call(t, "POST", f.base+"/analyses", f.in, &reject)
	if reject.State != "rejected" || reject.Code != "REFERENCE_VIDEO_SOURCE_CHANGED" {
		t.Fatal("source rejection", reject)
	}
	referenceWire(t, "source-rejected", reject)
}

func TestReferenceVideoOpenAPIFixedContract(t *testing.T) {
	spec := OpenAPI()
	raw, e := json.Marshal(spec)
	if e != nil {
		t.Fatal(e)
	}
	var all map[string]any
	if e = json.Unmarshal(raw, &all); e != nil {
		t.Fatal(e)
	}
	schemas := all["components"].(map[string]any)["schemas"].(map[string]any)
	for _, name := range []string{"CreateReferenceVideoAnalysisV1", "ReferenceVideoAdmissionV1", "ReferenceVideoControlReceiptV1", "ReferenceVideoViewV1"} {
		if schemas[name] == nil {
			t.Fatal(name)
		}
	}
	paths := all["paths"].(map[string]any)
	if paths["/projects/{projectID}/reference-video-methods/analyses/{analysisID}/admission"] == nil {
		t.Fatal("receipt route missing")
	}
}
