package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"image"
	"image/png"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
	"sync"
	"testing"
	"time"
)

type sandboxFixtureClient struct {
	mu            sync.Mutex
	starts        int
	lost          bool
	cancelError   bool
	cancelRunning bool
	operations    map[string]sandbox.Operation
}

func sandboxFixtureOutput(req sandbox.Request) sandbox.Operation {
	hash, _ := sandbox.Validate(req)
	n := len(req.Manifest.Files)
	cols := n
	if cols > 3 {
		cols = 3
	}
	rows := (n + 2) / 3
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, cols*240, rows*136)))
	files := []map[string]any{}
	for _, f := range req.Manifest.Files {
		files = append(files, map[string]any{"assetId": f.AssetID, "sha256": f.SHA256, "mediaType": f.MediaType, "bytes": len(f.Data), "durationMs": 0, "width": 2, "height": 2, "videoStreams": 1, "audioStreams": 0})
	}
	report := marshal(map[string]any{"schemaVersion": 1, "profile": sandbox.Profile, "files": files, "contactSheet": map[string]any{"width": cols * 240, "height": rows * 136, "columns": cols, "rows": rows, "frames": n}})
	return sandbox.Operation{OperationID: req.OperationID, RequestHash: hash, State: "succeeded", ProfileDigest: "fixture-profile-v1", Sealed: true, TerminationProven: true, Report: report, ContactSheet: pngBytes.Bytes(), ReportSHA256: sandbox.Sum(report), ContactSheetSHA256: sandbox.Sum(pngBytes.Bytes())}
}

func TestSandboxReportAcceptsAudioOnlyPlaceholder(t *testing.T) {
	id, operation := uuid.NewString(), uuid.NewString()
	raw := []byte("fixed-fixture-audio")
	source := SandboxSource{AssetID: id, MediaType: "audio/wav", SHA256: sandbox.Sum(raw), Size: int64(len(raw))}
	run := Run{SandboxInspection: &SandboxBinding{OperationID: operation, Sources: []SandboxSource{source}}}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 240, 136)))
	report := marshal(map[string]any{"schemaVersion": 1, "profile": sandbox.Profile, "files": []any{map[string]any{"assetId": id, "sha256": source.SHA256, "mediaType": source.MediaType, "bytes": source.Size, "durationMs": 700, "width": 0, "height": 0, "videoStreams": 0, "audioStreams": 1}}, "contactSheet": map[string]any{"width": 240, "height": 136, "columns": 1, "rows": 1, "frames": 0}})
	op := sandbox.Operation{OperationID: operation, RequestHash: "fixture-request", State: "succeeded", ProfileDigest: "fixture-profile", Sealed: true, TerminationProven: true, Report: report, ContactSheet: b.Bytes(), ReportSHA256: sandbox.Sum(report), ContactSheetSHA256: sandbox.Sum(b.Bytes())}
	if e := verifySandboxResult(run, op, "fixture-request", "fixture-profile"); e != nil {
		t.Fatal(e)
	}
	op.ReportSHA256 = "wrong"
	if e := verifySandboxResult(run, op, "fixture-request", "fixture-profile"); e == nil {
		t.Fatal("wrong report digest accepted")
	}
}

func TestSandboxReportAcceptsWideFrameWithinPixelBudget(t *testing.T) {
	id, operation := uuid.NewString(), uuid.NewString()
	raw := []byte("wide-fixture-image")
	source := SandboxSource{AssetID: id, MediaType: "image/png", SHA256: sandbox.Sum(raw), Size: int64(len(raw))}
	run := Run{SandboxInspection: &SandboxBinding{OperationID: operation, Sources: []SandboxSource{source}}}
	var sheet bytes.Buffer
	_ = png.Encode(&sheet, image.NewRGBA(image.Rect(0, 0, 240, 136)))
	opFor := func(width, height int) sandbox.Operation {
		report := marshal(map[string]any{"schemaVersion": 1, "profile": sandbox.Profile, "files": []any{map[string]any{"assetId": id, "sha256": source.SHA256, "mediaType": source.MediaType, "bytes": source.Size, "durationMs": 0, "width": width, "height": height, "videoStreams": 1, "audioStreams": 0}}, "contactSheet": map[string]any{"width": 240, "height": 136, "columns": 1, "rows": 1, "frames": 1}})
		return sandbox.Operation{OperationID: operation, RequestHash: "fixture-request", State: "succeeded", ProfileDigest: "fixture-profile", Sealed: true, TerminationProven: true, Report: report, ContactSheet: append([]byte{}, sheet.Bytes()...), ReportSHA256: sandbox.Sum(report), ContactSheetSHA256: sandbox.Sum(sheet.Bytes())}
	}
	if e := verifySandboxResult(run, opFor(20000, 1600), "fixture-request", "fixture-profile"); e != nil {
		t.Fatal(e)
	}
	if e := verifySandboxResult(run, opFor(20000, 2000), "fixture-request", "fixture-profile"); e == nil {
		t.Fatal("frame over the shared pixel budget was published")
	}
}
func (f *sandboxFixtureClient) Start(_ context.Context, r sandbox.Request) (sandbox.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.operations == nil {
		f.operations = map[string]sandbox.Operation{}
	}
	if old, ok := f.operations[r.OperationID]; ok {
		return old, nil
	}
	f.starts++
	op := sandboxFixtureOutput(r)
	f.operations[r.OperationID] = op
	if f.lost {
		f.lost = false
		return sandbox.Operation{}, &sandbox.Error{Code: "operation_unknown", Message: "fixture dropped reply"}
	}
	return op, nil
}
func (f *sandboxFixtureClient) Get(_ context.Context, id string) (sandbox.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	op, ok := f.operations[id]
	if !ok {
		return op, &sandbox.Error{Code: "operation_unknown", Message: "no durable proof"}
	}
	return op, nil
}
func (f *sandboxFixtureClient) Cancel(_ context.Context, id string) (sandbox.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	op := f.operations[id]
	if f.cancelError {
		return sandbox.Operation{}, &sandbox.Error{Code: "operation_unknown", Message: "lost cancel reply"}
	}
	if f.cancelRunning {
		op.State = "running"
		op.TerminationProven = false
		return op, nil
	}
	op.State = "cancelled"
	op.TerminationProven = true
	f.operations[id] = op
	return op, nil
}

func TestSandboxPGCancelNeedsOriginalTerminationProof(t *testing.T) {
	a, f, in, scope := sandboxDBFixture(t)
	ctx := context.Background()
	f.lost = true
	run, _, e := a.Repo.CreateSandboxInspection(ctx, scope, in, "", "")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = a.Repo.Transition(ctx, run.ID, Running, "")
	if out, e := a.SandboxStep(ctx, run.ID); e != nil || out.Outcome != "requires_input" {
		t.Fatal(out, e)
	}
	f.mu.Lock()
	op := f.operations[run.SandboxInspection.OperationID]
	op.State = "running"
	op.TerminationProven = false
	f.operations[op.OperationID] = op
	f.cancelError = true
	f.mu.Unlock()
	if _, e = a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "cancel", ExpectedPlanRevision: 1}); e != nil {
		t.Fatal(e)
	}
	_, _ = a.Repo.ApplyInputs(ctx, run.ID)
	if e = a.SandboxStop(ctx, run.ID); e != nil {
		t.Fatal(e)
	}
	var state string
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&state)
	if state != "stopping" {
		t.Fatal("lost Cancel claimed stopped", state)
	}
	f.mu.Lock()
	f.cancelError = false
	f.cancelRunning = true
	f.mu.Unlock()
	if e = a.SandboxStop(ctx, run.ID); e != nil {
		t.Fatal(e)
	}
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&state)
	if state != "stopping" {
		t.Fatal("running Cancel claimed stopped", state)
	}
	f.mu.Lock()
	op.State = "cancelled"
	op.TerminationProven = true
	f.operations[op.OperationID] = op
	f.mu.Unlock()
	recoverCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go a.SandboxStopRecoveryLoop(recoverCtx)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&state)
		if state == "cancelled" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if state != "cancelled" || f.starts != 1 {
		t.Fatal("original proof did not reconcile", state, f.starts)
	}
}

func TestSandboxPGStopCollectorDoesNotStarveAfterTwentyLostJournals(t *testing.T) {
	a, f, in, scope := sandboxDBFixture(t)
	ctx := context.Background()
	var last Run
	for i := 0; i < 21; i++ {
		in.ID = uuid.NewString()
		run, _, e := a.Repo.CreateSandboxInspection(ctx, scope, in, "", "")
		if e != nil {
			t.Fatal(e)
		}
		last = run
		if _, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET state='stopping',dispatch_count=1,exec_hash='fixture-hash',profile_digest='fixture-profile',updated_at=clock_timestamp()+($2::int*interval '1 millisecond') WHERE run_id=$1`, run.ID, i); e != nil {
			t.Fatal(e)
		}
	}
	f.operations = map[string]sandbox.Operation{last.SandboxInspection.OperationID: {OperationID: last.SandboxInspection.OperationID, RequestHash: "fixture-hash", ProfileDigest: "fixture-profile", State: "cancelled", TerminationProven: true}}
	recoverCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go a.SandboxStopRecoveryLoop(recoverCtx)
	var state string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, last.ID).Scan(&state)
		if state == "cancelled" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if state != "cancelled" || f.starts != 0 {
		t.Fatal("first twenty errors starved later termination proof", state, f.starts)
	}
}
func sandboxDBFixture(t *testing.T) (*Activities, *sandboxFixtureClient, SandboxInspectionRequest, Scope) {
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	if e := s.GrantTier(ctx, p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	files := map[string][]byte{}
	ids := []string{}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	for i := 0; i < 2; i++ {
		id := uuid.NewString()
		ids = append(ids, id)
		files[id] = append([]byte{}, b.Bytes()...)
		if _, e := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'fixture.png','image/png',$4,$5,'test-only/no-host-read',2,2)`, id, p.WorkspaceID, project.ID, len(b.Bytes()), sandbox.Sum(b.Bytes())); e != nil {
			t.Fatal(e)
		}
	}
	f := &sandboxFixtureClient{}
	a.SandboxClient = f
	a.SandboxProfileDigest = "fixture-profile-v1"
	a.SandboxLoadAsset = func(_ context.Context, _ Scope, id string) ([]byte, error) { return files[id], nil }
	return a, f, SandboxInspectionRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, AssetIDs: ids, Purpose: "technical-inspect"}, Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID}
}
func TestSandboxPGOriginalIdentityReportNoTakeAndSourceRevocation(t *testing.T) {
	a, f, in, scope := sandboxDBFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _, e := a.Repo.CreateSandboxInspection(ctx, scope, in, "", ""); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	run, e := a.Repo.Get(ctx, in.ID)
	if e != nil || run.SandboxInspection == nil {
		t.Fatal(run, e)
	}
	altered := in
	altered.AssetIDs = altered.AssetIDs[:1]
	if _, _, e = a.Repo.CreateSandboxInspection(ctx, scope, altered, "", ""); e == nil {
		t.Fatal("same identity different input accepted")
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		result, e := a.SandboxStep(ctx, run.ID)
		if e != nil || result.Outcome != "completed" {
			t.Fatal(result, e)
		}
	}
	if f.starts != 1 {
		t.Fatal("duplicate execution", f.starts)
	}
	v, e := a.Repo.SandboxInspection(ctx, run)
	if e != nil || len(v.Resources) != 2 || v.State != "succeeded" {
		t.Fatal(v, e)
	}
	body, mime, e := a.Repo.sandboxArtifact(ctx, run, "contact-sheet")
	if e != nil || mime != "image/png" || len(body) == 0 {
		t.Fatal(mime, e)
	}
	// JSON reports are downloadable artifacts: clients must receive the exact
	// sealed bytes rather than treating them as control JSON to reserialize.
	op, e := f.Get(ctx, run.SandboxInspection.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	service := personalTestService(t, a, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"})
	response := personalHTTP(t, service, http.MethodGet, "/runs/"+run.ID+"/sandbox/resources/report", nil, "")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Content-Disposition") != `attachment; filename="inspection-report.json"` {
		t.Fatal("report download contract", response.Code, response.Header(), response.Body.String())
	}
	if !bytes.Equal(response.Body.Bytes(), op.Report) || sandbox.Sum(response.Body.Bytes()) != op.ReportSHA256 {
		t.Fatal("report handler changed sealed artifact bytes")
	}
	var takes, pins, edges, dispatch int
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, in.ProjectID).Scan(&takes)
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_source_pins WHERE run_id=$1`, in.ID).Scan(&pins)
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_artifact_sources WHERE run_id=$1`, in.ID).Scan(&edges)
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count FROM sandbox_inspections WHERE run_id=$1`, in.ID).Scan(&dispatch)
	if takes != 0 || pins != 2 || edges != 4 || dispatch != 1 {
		t.Fatal(takes, pins, edges, dispatch)
	}
	// Same source lock/generation used at dispatch, materialization and reads.
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, in.AssetIDs[0]); e != nil {
		t.Fatal(e)
	}
	if _, _, e = a.Repo.sandboxArtifact(ctx, run, "report"); e == nil {
		t.Fatal("revoked source report readable")
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET state='cancelled' WHERE run_id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	status, e := a.Repo.SandboxInspection(ctx, run)
	if e != nil || status.State != "cancelled" || status.ErrorCode != "SANDBOX_SOURCE_REVOKED" || len(status.Sources) != 0 || len(status.Resources) != 0 {
		t.Fatal("source withdrawal hid safe stop status or exposed payload", status, e)
	}
	op, _ = f.Get(ctx, run.SandboxInspection.OperationID)
	if e = a.publishSandboxResult(ctx, run, op); e == nil {
		t.Fatal("late materialization after revocation")
	}
	if _, _, e = a.Repo.CreateSandboxInspection(ctx, scope, in, "", ""); e != nil {
		t.Fatal("idempotent original identity should remain queryable", e)
	}
}
func TestSandboxPGDroppedReplyResumeAndCancellation(t *testing.T) {
	a, f, in, scope := sandboxDBFixture(t)
	ctx := context.Background()
	f.lost = true
	run, _, e := a.Repo.CreateSandboxInspection(ctx, scope, in, "", "")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = a.Repo.Transition(ctx, run.ID, Running, "")
	result, e := a.SandboxStep(ctx, run.ID)
	if e != nil || result.Outcome != "requires_input" {
		t.Fatal(result, e)
	}
	_, _ = a.Repo.Transition(ctx, run.ID, WaitingInput, result.Reason)
	// Recovery uses the first committed profile and operation even after the
	// dispatch deadline or a worker configuration upgrade.
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '1000 seconds' WHERE id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	a.SandboxProfileDigest = "new-worker-profile-v2"
	input := Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: 1}
	if _, e = a.Repo.AcceptInput(ctx, input); e != nil {
		t.Fatal(e)
	}
	_, _ = a.Repo.ApplyInputs(ctx, run.ID)
	_, _ = a.Repo.Transition(ctx, run.ID, Running, "")
	result, e = a.SandboxStep(ctx, run.ID)
	if e != nil || result.Outcome != "completed" || f.starts != 1 {
		t.Fatal(result, f.starts, e)
	}
	in.ID = uuid.NewString()
	second, _, e := a.Repo.CreateSandboxInspection(ctx, scope, in, "", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: second.ID, Kind: "cancel", ExpectedPlanRevision: 1}); e != nil {
		t.Fatal(e)
	}
	result, e = a.SandboxStep(ctx, second.ID)
	if e != nil || result.Outcome != "controlled" || f.starts != 1 {
		t.Fatal(result, f.starts, e)
	}
}
func TestSandboxPGPersonalToolCurrentIntentVisibleAssetsAndReplay(t *testing.T) {
	a, _, in, scope := sandboxDBFixture(t)
	ctx := context.Background()
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	_, parent := personalTestTurn(t, a, p, "检查当前项目素材的视频和配音", in.ProjectID, in.BranchID, "")
	parent, e := a.Repo.Transition(ctx, parent.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	call := gateway.ToolCall{ID: "inspect-call-original", Type: "function"}
	call.Function.Name = "sandbox_inspect"
	call.Function.Arguments = string(marshal(map[string]any{"assetIds": in.AssetIDs}))
	var identity string
	for i := 0; i < 2; i++ {
		msg, e := a.executePersonalTool(ctx, parent, call)
		if e != nil {
			t.Fatal(e)
		}
		var out map[string]any
		if e = json.Unmarshal([]byte(msg.Content), &out); e != nil {
			t.Fatal(e)
		}
		id := out["runId"].(string)
		if identity != "" && identity != id {
			t.Fatal("tool replay created another child")
		}
		identity = id
	}
	wrong := parent
	wrong.Goal = "讨论一下故事"
	if _, e = a.personalSandboxInspect(ctx, wrong, call); e == nil {
		t.Fatal("discussion caused inspection")
	}
	wrong.Goal = "不要检查素材，只讨论视频"
	if _, e = a.personalSandboxInspect(ctx, wrong, call); e == nil {
		t.Fatal("negative instruction caused inspection")
	}
	var count int
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_inspections WHERE parent_run_id=$1 AND tool_call_id=$2`, parent.ID, call.ID).Scan(&count)
	if count != 1 {
		t.Fatal(count)
	}
}

func TestSandboxAssetPageDoesNotHideLaterMedia(t *testing.T) {
	a, _, in, scope := sandboxDBFixture(t)
	ctx := context.Background()
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	insert := func(name, mime, created string) string {
		t.Helper()
		id := uuid.NewString()
		if _, e := a.Repo.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,'test-only/no-host-read',2,2,$8)`, id, scope.WorkspaceID, in.ProjectID, name, mime, len(pngBytes.Bytes()), sandbox.Sum(pngBytes.Bytes()), created); e != nil {
			t.Fatal(e)
		}
		return id
	}
	oldest := insert("oldest.png", "image/png", "2000-01-01T00:00:00Z")
	for i := 0; i < 15; i++ {
		insert("page.png", "image/png", "2020-01-01T00:00:00Z")
	}
	note := insert("notes.txt", "text/plain", "2026-10-18T00:00:00Z")
	// Two fixture assets are newest. Fifteen share one older timestamp, then the oldest file.
	first, total, e := a.Repo.sandboxVisibleAssets(ctx, scope, in.ProjectID, 0)
	if e != nil || total != 18 || len(first) != sandboxAssetPageSize {
		t.Fatal(total, len(first), e)
	}
	for _, asset := range first {
		if asset["assetId"] == oldest || asset["assetId"] == note {
			t.Fatal("first page included a hidden or non-media asset", asset["assetId"])
		}
	}
	second, total, e := a.Repo.sandboxVisibleAssets(ctx, scope, in.ProjectID, sandboxAssetPageSize)
	if e != nil || total != 18 || len(second) != 2 {
		t.Fatal(total, len(second), e)
	}
	seenOldest := false
	for _, asset := range second {
		if asset["assetId"] == oldest {
			seenOldest = true
		}
	}
	if !seenOldest {
		t.Fatal("older media missing from the next page")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	_, parent := personalTestTurn(t, a, p, "检查当前项目素材的视频和配音", in.ProjectID, in.BranchID, "")
	if parent, e = a.Repo.Transition(ctx, parent.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	read := gateway.ToolCall{ID: "read-assets", Type: "function"}
	read.Function.Name = "current_project_read"
	read.Function.Arguments = `{}`
	msg, e := a.executePersonalTool(ctx, parent, read)
	if e != nil {
		t.Fatal(e)
	}
	var overview map[string]any
	if e = json.Unmarshal([]byte(msg.Content), &overview); e != nil || overview["assetCount"] != float64(18) || overview["assetsTruncated"] != true {
		t.Fatal(overview, e)
	}
	read.Function.Arguments = `{"assetOffset":16}`
	msg, e = a.executePersonalTool(ctx, parent, read)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal([]byte(msg.Content), &overview); e != nil || overview["assetsTruncated"] != false || overview["assetOffset"] != float64(16) {
		t.Fatal(overview, e)
	}
	read.Function.Arguments = `{"assetOffset":-1}`
	if _, e = a.executePersonalTool(ctx, parent, read); e == nil {
		t.Fatal("negative asset page accepted")
	}
	call := gateway.ToolCall{ID: "inspect-older-media", Type: "function"}
	call.Function.Name = "sandbox_inspect"
	call.Function.Arguments = string(marshal(map[string]any{"assetIds": []string{oldest}}))
	if _, e = a.executePersonalTool(ctx, parent, call); e != nil {
		t.Fatal(e)
	}
	call.ID = "inspect-note"
	call.Function.Arguments = string(marshal(map[string]any{"assetIds": []string{note}}))
	if _, e = a.executePersonalTool(ctx, parent, call); e == nil {
		t.Fatal("non-media asset accepted")
	}
	call.ID = "inspect-foreign"
	call.Function.Arguments = string(marshal(map[string]any{"assetIds": []string{uuid.NewString()}}))
	if _, e = a.executePersonalTool(ctx, parent, call); e == nil {
		t.Fatal("foreign asset accepted")
	}
}
