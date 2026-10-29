package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/sandbox"
)

type workspaceFixtureClient struct {
	sandboxPythonFixtureClient
	before func(sandbox.Request)
}

func (f *workspaceFixtureClient) Start(ctx context.Context, req sandbox.Request) (sandbox.Operation, error) {
	if f.before != nil {
		f.before(req)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	op := sandboxPythonFixtureOutput(req)
	var report sandbox.PythonReport
	_ = json.Unmarshal(op.Report, &report)
	for _, file := range req.ContextFiles {
		report.ContextInputs = append(report.ContextInputs, sandbox.PythonContextReport{Slot: file.Slot, MediaType: file.MediaType, Bytes: len(file.Data), SHA256: file.SHA256})
	}
	op.Report = marshal(report)
	op.ReportSHA256 = sandbox.Sum(op.Report)
	if f.operations == nil {
		f.operations = map[string]sandbox.Operation{}
	}
	f.operations[op.OperationID] = op
	return op, nil
}
func workspaceFixture(t *testing.T) (*Activities, *workspaceFixtureClient, SandboxPythonRequest, Scope, ExecutionWorkspace) {
	t.Helper()
	a, _, in, scope := sandboxPythonFixture(t)
	f := &workspaceFixtureClient{}
	a.PythonSandboxClient = f
	work, e := a.Repo.CreateExecutionWorkspace(context.Background(), scope, CreateExecutionWorkspaceRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, Name: "真实文件检查点"}, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	return a, f, in, scope, work
}
func workspaceAcquire(t *testing.T, a *Activities, scope Scope, work ExecutionWorkspace, owner string) ExecutionWorkspace {
	t.Helper()
	out, e := a.Repo.AcquireExecutionWorkspaceLease(context.Background(), scope, work.ID, ExecutionWorkspaceLeaseRequest{ID: uuid.NewString(), OwnerID: owner, ExpectedRevision: work.Revision, ExpectedEpoch: work.LeaseEpoch})
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func workspaceBind(in *SandboxPythonRequest, work ExecutionWorkspace) {
	in.Workspace = &SandboxWorkspaceBinding{ID: work.ID, CheckpointID: work.ActiveCheckpointID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch, OwnerID: in.ID}
}
func workspaceComplete(t *testing.T, a *Activities, scope Scope, in SandboxPythonRequest) Run {
	t.Helper()
	ctx := context.Background()
	run, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, a.PythonSandboxProfileDigest)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	step, e := a.SandboxStep(ctx, run.ID)
	if e != nil || step.Outcome != "completed" {
		t.Fatal("Python did not complete", step, e)
	}
	run, e = a.Repo.Transition(ctx, run.ID, Succeeded, "")
	if e != nil {
		t.Fatal(e)
	}
	return run
}
func workspaceSave(t *testing.T, a *Activities, scope Scope, work ExecutionWorkspace, run Run) ExecutionCheckpoint {
	t.Helper()
	cp, e := a.Repo.SaveExecutionCheckpoint(context.Background(), scope, work.ID, SaveExecutionCheckpointRequest{ID: uuid.NewString(), RunID: run.ID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch}, a.PythonSandboxProfileDigest)
	if e != nil {
		t.Fatal(e)
	}
	return cp
}
func workspaceExpireLease(t *testing.T, a *Activities, work ExecutionWorkspace) ExecutionWorkspace {
	t.Helper()
	ctx := context.Background()
	if _, e := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_execution_workspaces SET lease_expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, work.ID); e != nil {
		t.Fatal(e)
	}
	v, e := a.Repo.ReadExecutionWorkspace(ctx, work.Scope, work.ID)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func workspaceCode(e error) string {
	var re *RuntimeError
	if errors.As(e, &re) {
		return re.Code
	}
	return ""
}

func TestWorkspacePGLifecycleImmutableCASRestoreAndLegacy(t *testing.T) {
	a, f, in, scope, work := workspaceFixture(t)
	ctx := context.Background()
	work = workspaceAcquire(t, a, scope, work, in.ID)
	workspaceBind(&in, work)
	run := workspaceComplete(t, a, scope, in)
	cp := workspaceSave(t, a, scope, work, run)
	if cp.ParentCheckpointID != "" || cp.SourceRunID != run.ID || len(cp.Files) != 3 || cp.SHA256 != checkpointDigest(cp) {
		t.Fatal(cp)
	}
	files, e := a.Repo.ExecutionCheckpointFiles(ctx, scope, work.ID, cp.ID)
	if e != nil || len(files) != 3 {
		t.Fatal(files, e)
	}
	for _, file := range files {
		if sandbox.Sum(file.Data) != file.SHA256 {
			t.Fatal("byte hash")
		}
	}
	// The exact save command replays its original checkpoint after revision moved.
	savedRequest := SaveExecutionCheckpointRequest{ID: cp.ID, RunID: run.ID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch}
	replay, e := a.Repo.SaveExecutionCheckpoint(ctx, scope, work.ID, savedRequest, sandboxPythonTestDigest)
	if e != nil || replay.SHA256 != cp.SHA256 {
		t.Fatal("save replay", e)
	}
	work, e = a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	if e != nil || work.Revision != 3 || work.ActiveCheckpointID != cp.ID {
		t.Fatal(work, e)
	}
	in2 := in
	in2.ID, in2.SessionID = uuid.NewString(), uuid.NewString()
	// A successful explicitly saved writer can hand off immediately. Its old
	// epoch stays readable but no longer has write/send authority.
	work = workspaceAcquire(t, a, scope, work, in2.ID)
	workspaceBind(&in2, work)
	f.before = func(req sandbox.Request) {
		if len(req.ContextFiles) != 3 {
			t.Fatal("base not loaded", req.ContextFiles)
		}
	}
	run2 := workspaceComplete(t, a, scope, in2)
	cp2 := workspaceSave(t, a, scope, work, run2)
	if cp2.ParentCheckpointID != cp.ID || len(cp2.Sources) != len(cp.Sources) {
		t.Fatal("source union/parent lost")
	}
	// Old valid Run resources remain readable when the writer lease advances.
	if _, _, e = a.Repo.sandboxArtifact(ctx, run, "result-json"); e != nil {
		t.Fatal("lease rotation hid old result", e)
	}
	work, _ = a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	before := f.starts
	restored, e := a.Repo.RestoreExecutionCheckpoint(ctx, scope, work.ID, RestoreExecutionCheckpointRequest{ID: uuid.NewString(), CheckpointID: cp.ID, OwnerID: in2.ID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch}, sandboxPythonTestDigest)
	if e != nil || restored.ActiveCheckpointID != cp.ID || restored.Revision != work.Revision+1 || f.starts != before {
		t.Fatal("restore executed effects", restored, e)
	}
	if _, e = a.Repo.RestoreExecutionCheckpoint(ctx, scope, work.ID, RestoreExecutionCheckpointRequest{ID: uuid.NewString(), CheckpointID: cp2.ID, OwnerID: in2.ID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch}, sandboxPythonTestDigest); workspaceCode(e) != "WORKSPACE_LEASE_STALE" {
		t.Fatal("stale restore admitted", e)
	}
	if receipt, e := a.Repo.ReadExecutionWorkspaceCommand(ctx, scope, work.ID, cp.ID); e != nil || receipt.Kind != "checkpoint" || !bytes.Contains(receipt.Response, []byte(cp.SHA256)) {
		t.Fatal("original save receipt", receipt, e)
	}
	list, e := a.Repo.ListExecutionCheckpoints(ctx, scope, work.ID)
	if e != nil || len(list) != 2 {
		t.Fatal(list, e)
	}
	// Legacy request/binding stay byte identical when no workspace is supplied.
	in.Workspace = nil
	raw := marshal(in)
	if bytes.Contains(raw, []byte("workspace")) {
		t.Fatal("legacy optional wire changed")
	}
}

func TestWorkspacePGAdmissionRejectsCrossScopeSourceOmissionAndProfile(t *testing.T) {
	a, _, in, scope, work := workspaceFixture(t)
	ctx := context.Background()
	work = workspaceAcquire(t, a, scope, work, in.ID)
	run := workspaceComplete(t, a, scope, in)
	cp := workspaceSave(t, a, scope, work, run)
	work, _ = a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	in.ID, in.SessionID = uuid.NewString(), uuid.NewString()
	work = workspaceAcquire(t, a, scope, workspaceExpireLease(t, a, work), in.ID)
	workspaceBind(&in, work)
	for _, tc := range []struct {
		name   string
		change func(*SandboxPythonRequest)
	}{
		{"wrong-profile", func(v *SandboxPythonRequest) { v.Workspace.ProfileDigest = strings.Repeat("b", 64) }},
		{"wrong-digest", func(v *SandboxPythonRequest) { v.Workspace.CheckpointSHA256 = strings.Repeat("b", 64) }},
		{"source-omitted", func(v *SandboxPythonRequest) { v.AssetIDs = v.AssetIDs[:1] }},
		{"wrong-base", func(v *SandboxPythonRequest) { v.Workspace.CheckpointID = uuid.NewString() }},
		{"wrong-owner", func(v *SandboxPythonRequest) { v.Workspace.OwnerID = uuid.NewString() }},
		{"old-epoch", func(v *SandboxPythonRequest) { v.Workspace.LeaseEpoch-- }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := in
			b := *in.Workspace
			copy.Workspace = &b
			tc.change(&copy)
			if _, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, copy, sandboxPythonTestDigest); e == nil {
				t.Fatal("invalid workspace binding admitted")
			}
		})
	}
	other := scope
	other.ActorID = uuid.NewString()
	if _, e := a.Repo.ReadExecutionCheckpoint(ctx, other, work.ID, cp.ID); e == nil {
		t.Fatal("cross actor read")
	}
	other = scope
	other.BranchID = uuid.NewString()
	if _, e := a.Repo.ReadExecutionCheckpoint(ctx, other, work.ID, cp.ID); e == nil {
		t.Fatal("cross branch read")
	}
}

func TestWorkspacePGSingleWriterAndLeaseReceipt(t *testing.T) {
	a, _, _, scope, work := workspaceFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := a.Repo.AcquireExecutionWorkspaceLease(ctx, scope, work.ID, ExecutionWorkspaceLeaseRequest{ID: uuid.NewString(), OwnerID: uuid.NewString(), ExpectedRevision: 1, ExpectedEpoch: 0})
			results <- e
		}()
	}
	wg.Wait()
	close(results)
	ok := 0
	for e := range results {
		if e == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatal("more than one writer", ok)
	}
	current, _ := a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	req := ExecutionWorkspaceLeaseRequest{ID: uuid.NewString(), OwnerID: current.LeaseOwner, ExpectedRevision: current.Revision, ExpectedEpoch: current.LeaseEpoch}
	lease, e := a.Repo.AcquireExecutionWorkspaceLease(ctx, scope, work.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := a.Repo.AcquireExecutionWorkspaceLease(ctx, scope, work.ID, req)
	if e != nil || replay.Revision != lease.Revision || replay.LeaseEpoch != lease.LeaseEpoch || !replay.LeaseExpiresAt.Equal(*lease.LeaseExpiresAt) {
		t.Fatal("retry renewed lease", e)
	}
	if receipt, e := a.Repo.ReadExecutionWorkspaceCommand(ctx, scope, work.ID, req.ID); e != nil || receipt.Kind != "lease" || receipt.RequestHash != sandbox.Sum(marshal(req)) {
		t.Fatal("lease receipt", receipt, e)
	}
	req.OwnerID = uuid.NewString()
	if _, e = a.Repo.AcquireExecutionWorkspaceLease(ctx, scope, work.ID, req); workspaceCode(e) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(e)
	}
}

func TestWorkspacePGStaleEpochBeforeSendAndPublication(t *testing.T) {
	for _, when := range []string{"before-send", "during-execution"} {
		t.Run(when, func(t *testing.T) {
			a, f, in, scope, work := workspaceFixture(t)
			ctx := context.Background()
			work = workspaceAcquire(t, a, scope, work, in.ID)
			workspaceBind(&in, work)
			run, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, sandboxPythonTestDigest)
			if e != nil {
				t.Fatal(e)
			}
			_, _ = a.Repo.Transition(ctx, run.ID, Running, "")
			rotate := func() {
				current := workspaceExpireLease(t, a, work)
				_ = workspaceAcquire(t, a, scope, current, uuid.NewString())
			}
			if when == "before-send" {
				rotate()
			} else {
				f.before = func(sandbox.Request) { rotate() }
			}
			step, e := a.SandboxStep(ctx, run.ID)
			if e != nil || step.Outcome != "requires_input" {
				t.Fatal("stale epoch accepted", step, e)
			}
			var n int
			_ = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_artifacts WHERE run_id=$1`, run.ID).Scan(&n)
			if n != 0 || when == "before-send" && f.starts != 0 {
				t.Fatal("old writer dispatched/published", n, f.starts)
			}
		})
	}
}

func TestWorkspacePGRejectsUnsealedProofTamperExpiryAndRevocation(t *testing.T) {
	for _, mode := range []string{"unsealed", "termination", "file-tamper", "manifest-tamper", "expiry", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			a, _, in, scope, work := workspaceFixture(t)
			ctx := context.Background()
			work = workspaceAcquire(t, a, scope, work, in.ID)
			run := workspaceComplete(t, a, scope, in)
			if mode == "unsealed" || mode == "termination" {
				field := "sealed"
				if mode == "termination" {
					field = "terminationProven"
				}
				_, e := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_artifacts SET verification=jsonb_set(verification,ARRAY[$2::text],'false') WHERE run_id=$1`, run.ID, field)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = a.Repo.SaveExecutionCheckpoint(ctx, scope, work.ID, SaveExecutionCheckpointRequest{ID: uuid.NewString(), RunID: run.ID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch}, sandboxPythonTestDigest); e == nil {
					t.Fatal("unproven output saved")
				}
				return
			}
			cp := workspaceSave(t, a, scope, work, run)
			// Produce a descendant, then ensure checkpoint invalidation also blocks its
			// original resources, rather than merely blocking the direct checkpoint URL.
			work, _ = a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
			in.ID, in.SessionID = uuid.NewString(), uuid.NewString()
			work = workspaceAcquire(t, a, scope, workspaceExpireLease(t, a, work), in.ID)
			workspaceBind(&in, work)
			child := workspaceComplete(t, a, scope, in)
			var e error
			switch mode {
			case "file-tamper":
				_, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_execution_checkpoint_files SET data=set_byte(data,0,get_byte(data,0)#1) WHERE checkpoint_id=$1`, cp.ID)
			case "manifest-tamper":
				_, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_execution_checkpoints SET manifest=jsonb_set(manifest,'{codeSHA256}',to_jsonb($2::text)) WHERE id=$1`, cp.ID, strings.Repeat("b", 64))
			case "expiry":
				_, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_execution_workspaces SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, work.ID)
			case "revoked":
				_, e = a.Repo.Pool.Exec(ctx, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, in.AssetIDs[0])
			}
			if e != nil {
				t.Fatal(e)
			}
			if _, e = a.Repo.ReadExecutionCheckpoint(ctx, scope, work.ID, cp.ID); e == nil {
				t.Fatal("invalid checkpoint read")
			}
			if _, _, e = a.Repo.sandboxArtifact(ctx, child, "result-json"); e == nil {
				t.Fatal("invalid base descendant read")
			}
		})
	}
}

func TestWorkspacePGHTTPUsesOriginalIDsAndSafeFiles(t *testing.T) {
	a, _, in, scope, work := workspaceFixture(t)
	work = workspaceAcquire(t, a, scope, work, in.ID)
	run := workspaceComplete(t, a, scope, in)
	cp := workspaceSave(t, a, scope, work, run)
	svc := NewService(a.Repo.Pool, nil, nil)
	svc.PythonSandboxProfileDigest = sandboxPythonTestDigest
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, scope.ActorID, nil })
	call := func(method, path string, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
		return w
	}
	for _, path := range []string{"/sandbox/workspaces/" + work.ID, "/sandbox/workspaces/" + work.ID + "/checkpoints", "/sandbox/workspaces/" + work.ID + "/checkpoints/" + cp.ID, "/sandbox/workspaces/" + work.ID + "/commands/" + cp.ID} {
		if w := call("GET", path, nil); w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	file := call("GET", "/sandbox/workspaces/"+work.ID+"/checkpoints/"+cp.ID+"/files/result-json", nil)
	if file.Code != 200 || file.Header().Get("X-Content-Type-Options") != "nosniff" || sandbox.Sum(file.Body.Bytes()) != cp.Files[1].SHA256 {
		t.Fatal(file.Code, file.Body.String())
	}
	if w := call("POST", "/sandbox/workspaces/"+work.ID+"/leases", []byte(`{"id":"x","ownerId":"x","expectedRevision":1,"expectedEpoch":0,"command":"bad"}`)); w.Code != 400 {
		t.Fatal("unknown command accepted", w.Code)
	}
}

func TestWorkspaceRealHTTPCheckpointRunRestore(t *testing.T) {
	if os.Getenv("ORAFO_WORKSPACE_REAL_HTTP") != "true" {
		t.Skip("explicit task-owned mTLS runner required")
	}
	a, _, in, scope, work := workspaceFixture(t)
	ctx := context.Background()
	profile := os.Getenv("ORAFO_PYTHON_SANDBOX_PROFILE_DIGEST")
	token, e := os.ReadFile(os.Getenv("ORAFO_WORKSPACE_REAL_TOKEN_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	a.PythonSandboxClient = sandbox.NewPythonHTTPClient(os.Getenv("ORAFO_PYTHON_SANDBOX_URL"), string(token))
	a.PythonSandboxProfileDigest = profile
	// Fixture creates a synthetic profile; this real test creates a separate
	// execution workspace pinned to the actual newly measured guest binary.
	work, e = a.Repo.CreateExecutionWorkspace(ctx, scope, CreateExecutionWorkspaceRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, Name: "actual runsc checkpoint"}, profile)
	if e != nil {
		t.Fatal(e)
	}
	in.Outputs = []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}}
	in.Code = "open('/output/result.json','w').write('{\"count\":41}')\n"
	work = workspaceAcquire(t, a, scope, work, in.ID)
	workspaceBind(&in, work)
	first := workspaceComplete(t, a, scope, in)
	cp := workspaceSave(t, a, scope, work, first)
	work, _ = a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	in.ID, in.SessionID = uuid.NewString(), uuid.NewString()
	work = workspaceAcquire(t, a, scope, work, in.ID)
	workspaceBind(&in, work)
	in.Code = "import json\nwith open('/input/workspace/result.json') as f:v=json.load(f)\nv['count']+=1\nwith open('/output/result.json','w') as f:json.dump(v,f)\n"
	second := workspaceComplete(t, a, scope, in)
	cp2 := workspaceSave(t, a, scope, work, second)
	files, e := a.Repo.ExecutionCheckpointFiles(ctx, scope, work.ID, cp2.ID)
	if e != nil || string(files[0].Data) != "{\"count\": 42}" {
		t.Fatal(files, e)
	}
	work, _ = a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	work, e = a.Repo.RestoreExecutionCheckpoint(ctx, scope, work.ID, RestoreExecutionCheckpointRequest{ID: uuid.NewString(), CheckpointID: cp.ID, OwnerID: in.ID, ExpectedRevision: work.Revision, LeaseEpoch: work.LeaseEpoch}, profile)
	if e != nil {
		t.Fatal(e)
	}
	in.ID, in.SessionID = uuid.NewString(), uuid.NewString()
	work = workspaceAcquire(t, a, scope, work, in.ID)
	workspaceBind(&in, work)
	third := workspaceComplete(t, a, scope, in)
	b, _, e := a.Repo.sandboxArtifact(ctx, third, "result-json")
	if e != nil || string(b) != "{\"count\": 42}" {
		t.Fatal("restore did not use original 41", string(b), e)
	}
	t.Logf("real mTLS checkpoints %s/%s; original operations %s %s %s", cp.ID, cp2.ID, first.SandboxInspection.OperationID, second.SandboxInspection.OperationID, third.SandboxInspection.OperationID)
}

func TestWorkspacePGExpiredCheckpointRetentionKeepsOriginalManifest(t *testing.T) {
	a, _, in, scope, work := workspaceFixture(t)
	ctx := context.Background()
	work = workspaceAcquire(t, a, scope, work, in.ID)
	run := workspaceComplete(t, a, scope, in)
	cp := workspaceSave(t, a, scope, work, run)
	// Move only the test clock-bound fixture metadata into the past while
	// preserving a valid digest. This exercises expiry rather than corruption.
	cp.ExpiresAt = cp.CreatedAt.Add(-time.Second)
	cp.SHA256 = checkpointDigest(cp)
	if _, e := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_execution_checkpoints SET expires_at=$2,manifest=$3,sha256=$4 WHERE id=$1`, cp.ID, cp.ExpiresAt, marshal(cp), cp.SHA256); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Repo.ReadExecutionCheckpoint(ctx, scope, work.ID, cp.ID); workspaceCode(e) != "WORKSPACE_EXPIRED" {
		t.Fatal("expired checkpoint read", e)
	}
	n, e := a.Repo.CollectExpiredExecutionCheckpointFiles(ctx)
	if e != nil || n != 3 {
		t.Fatal("retention collector", n, e)
	}
	var manifests, files int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_execution_checkpoints WHERE id=$1`, cp.ID).Scan(&manifests); e != nil {
		t.Fatal(e)
	}
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_execution_checkpoint_files WHERE checkpoint_id=$1`, cp.ID).Scan(&files); e != nil {
		t.Fatal(e)
	}
	if manifests != 1 || files != 0 {
		t.Fatal("retention replaced original identity", manifests, files)
	}
}

func TestWorkspaceIndependentContextProofRejectsSubstitution(t *testing.T) {
	id := uuid.NewString()
	source := []byte("fixed source")
	contextData := []byte(`{"count":41}`)
	req := sandbox.Request{OperationID: uuid.NewString(), Profile: sandbox.PythonProfile, Manifest: sandbox.Manifest{SchemaVersion: 1, Files: []sandbox.InputFile{{AssetID: uuid.NewString(), MediaType: "image/png", Data: source, SHA256: sandbox.Sum(source)}}}, Program: &sandbox.PythonProgram{Code: "print('fixed')"}, Outputs: []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}}, ContextFiles: []sandbox.PythonContextFile{{Slot: "result-json", MediaType: "application/json", Data: contextData, SHA256: sandbox.Sum(contextData)}}}
	req.Program.SHA256 = sandbox.Sum([]byte(req.Program.Code))
	hash, e := sandbox.Validate(req)
	if e != nil {
		t.Fatal(e)
	}
	run := Run{ID: id, SandboxInspection: &SandboxBinding{SchemaVersion: 1, Purpose: SandboxPythonPurpose, OperationID: req.OperationID, Sources: []SandboxSource{{AssetID: req.Manifest.Files[0].AssetID, MediaType: "image/png", Size: int64(len(source)), SHA256: sandbox.Sum(source)}}, Python: &SandboxPythonBinding{Profile: sandbox.PythonProfile, ProfileDigest: sandboxPythonTestDigest, CodeSHA256: req.Program.SHA256, Outputs: req.Outputs, Workspace: &SandboxWorkspaceBinding{ID: uuid.NewString(), CheckpointID: uuid.NewString(), CheckpointSHA256: strings.Repeat("b", 64), ProfileDigest: sandboxPythonTestDigest, OwnerID: id, LeaseEpoch: 1, ExpectedRevision: 2}}}}
	f := &workspaceFixtureClient{}
	op, e := f.Start(context.Background(), req)
	if e != nil {
		t.Fatal(e)
	}
	if e = verifySandboxPythonResult(run, req, op, hash, sandboxPythonTestDigest); e != nil {
		t.Fatal("valid context proof", e)
	}
	for _, mode := range []string{"missing", "hash", "size", "slot", "type", "duplicate", "bytes"} {
		t.Run(mode, func(t *testing.T) {
			copy := sandboxPythonClone(op)
			localReq := req
			localReq.ContextFiles = append([]sandbox.PythonContextFile{}, req.ContextFiles...)
			var report sandbox.PythonReport
			_ = json.Unmarshal(copy.Report, &report)
			switch mode {
			case "missing":
				report.ContextInputs = nil
			case "hash":
				report.ContextInputs[0].SHA256 = strings.Repeat("c", 64)
			case "size":
				report.ContextInputs[0].Bytes++
			case "slot":
				report.ContextInputs[0].Slot = "result-text"
			case "type":
				report.ContextInputs[0].MediaType = "text/html"
			case "duplicate":
				report.ContextInputs = append(report.ContextInputs, report.ContextInputs[0])
			case "bytes":
				localReq.ContextFiles[0].Data = []byte(`{"count":42}`)
			}
			copy.Report = marshal(report)
			copy.ReportSHA256 = sandbox.Sum(copy.Report)
			if verifySandboxPythonResult(run, localReq, copy, hash, sandboxPythonTestDigest) == nil {
				t.Fatal("substituted context proof accepted")
			}
		})
	}
}

type workspaceRotateRealClient struct {
	sandbox.Client
	afterStart func()
}

func (c *workspaceRotateRealClient) Start(ctx context.Context, req sandbox.Request) (sandbox.Operation, error) {
	op, e := c.Client.Start(ctx, req)
	if e == nil {
		c.afterStart()
	}
	return op, e
}

func TestWorkspaceRealHTTPStaleEpochRejectsActualGuestOutput(t *testing.T) {
	if os.Getenv("ORAFO_WORKSPACE_REAL_HTTP") != "true" {
		t.Skip("explicit task-owned mTLS runner required")
	}
	a, _, in, scope, _ := workspaceFixture(t)
	ctx := context.Background()
	profile := os.Getenv("ORAFO_PYTHON_SANDBOX_PROFILE_DIGEST")
	token, e := os.ReadFile(os.Getenv("ORAFO_WORKSPACE_REAL_TOKEN_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	realClient := sandbox.NewPythonHTTPClient(os.Getenv("ORAFO_PYTHON_SANDBOX_URL"), string(token))
	a.PythonSandboxProfileDigest = profile
	work, e := a.Repo.CreateExecutionWorkspace(ctx, scope, CreateExecutionWorkspaceRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, Name: "real guest old epoch rejected"}, profile)
	if e != nil {
		t.Fatal(e)
	}
	work = workspaceAcquire(t, a, scope, work, in.ID)
	workspaceBind(&in, work)
	in.Outputs = []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}}
	in.Code = "import time\ntime.sleep(2)\nopen('/output/result.json','w').write('{\"oldWriter\":true}')\n"
	a.PythonSandboxClient = &workspaceRotateRealClient{Client: realClient, afterStart: func() {
		expired := workspaceExpireLease(t, a, work)
		_ = workspaceAcquire(t, a, scope, expired, uuid.NewString())
	}}
	run, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, profile)
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	step, e := a.SandboxStep(ctx, run.ID)
	if e != nil || step.Outcome != "requires_input" || !strings.HasPrefix(step.Reason, "SANDBOX_RESULT_NOT_PUBLISHED") {
		t.Fatal("old real writer published", step, e)
	}
	op, e := realClient.Get(ctx, run.SandboxInspection.OperationID)
	if e != nil || op.State != "succeeded" || !op.Sealed || !op.TerminationProven || len(op.Outputs) != 1 {
		t.Fatal("actual old guest did not finish", op.State, e)
	}
	var artifacts, dispatches int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_artifacts WHERE run_id=$1`, run.ID).Scan(&artifacts); e != nil {
		t.Fatal(e)
	}
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&dispatches); e != nil {
		t.Fatal(e)
	}
	if artifacts != 0 || dispatches != 1 {
		t.Fatal("old epoch published or duplicated", artifacts, dispatches)
	}
	t.Logf("actual old-epoch operation %s succeeded sealed but publication rejected; no new operation", op.OperationID)
}

func TestWorkspacePGCancelledCollaborationClaimCannotAdvanceLease(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	ctx := context.Background()
	parent := collaborationActivate(t, a, plan)
	work, e := a.Repo.CreateExecutionWorkspace(ctx, scope, CreateExecutionWorkspaceRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, Name: "cancelled child lease fence"}, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	childID := ""
	a.CollaborationTools = &CollaborationToolExecutor{Execute: func(_ context.Context, _ Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
		childID = intent.ChildRunID
		return nil, collaborationError("COLLABORATION_TOOL_PENDING", "fixture stops after durable original claim")
	}}
	if _, e = a.executeCollaborationTool(ctx, parent, 1, collaborationCall("lease-fence-original", "web_read", `{"index":0}`)); e == nil || childID == "" {
		t.Fatal("fixture did not persist original child claim", e)
	}
	plan, e = a.Repo.Production(ctx, plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "cancel", ExpectedPlanRevision: plan.Revision}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.AcquireExecutionWorkspaceLease(ctx, scope, work.ID, ExecutionWorkspaceLeaseRequest{ID: uuid.NewString(), OwnerID: childID, ExpectedRevision: work.Revision, ExpectedEpoch: work.LeaseEpoch}); e == nil {
		t.Fatal("cancelled collaboration child advanced workspace lease")
	}
	unchanged, e := a.Repo.ReadExecutionWorkspace(ctx, scope, work.ID)
	if e != nil || unchanged.Revision != work.Revision || unchanged.LeaseEpoch != work.LeaseEpoch || unchanged.LeaseOwner != "" {
		t.Fatal("rejected child changed workspace", unchanged, e)
	}
}
