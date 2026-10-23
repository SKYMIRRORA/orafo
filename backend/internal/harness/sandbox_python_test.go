package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
)

var sandboxPythonTestDigest = strings.Repeat("a", 64)

type sandboxPythonFixtureClient struct {
	mu                                         sync.Mutex
	starts, gets, cancels                      int
	lostStart, lostCancel, nonterminatedCancel bool
	operations                                 map[string]sandbox.Operation
	mutate                                     func(*sandbox.Operation)
}

func sandboxPythonFixtureOutput(req sandbox.Request) sandbox.Operation {
	hash, _ := sandbox.Validate(req)
	report := sandbox.PythonReport{SchemaVersion: 1, Profile: sandbox.PythonProfile, CodeSHA256: req.Program.SHA256, Inputs: []sandbox.PythonInputReport{}, ExitCode: 0, Stdout: "fixture stdout\n", Stderr: "", Outputs: []sandbox.PythonOutputReport{}}
	for _, f := range req.Manifest.Files {
		report.Inputs = append(report.Inputs, sandbox.PythonInputReport{AssetID: f.AssetID, SHA256: f.SHA256, MediaType: f.MediaType, Bytes: len(f.Data)})
	}
	outputs := []sandbox.PythonOutput{}
	for _, spec := range req.Outputs {
		data := []byte("actual text\n")
		if spec.Slot == "result-json" {
			data = []byte(`{"actual":true,"count":2}`)
		}
		if spec.Slot == "result-image" {
			var b bytes.Buffer
			_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 6)))
			data = b.Bytes()
		}
		o := sandbox.PythonOutput{Slot: spec.Slot, MediaType: spec.MediaType, Data: data, SHA256: sandbox.Sum(data)}
		outputs = append(outputs, o)
		report.Outputs = append(report.Outputs, sandbox.PythonOutputReport{Slot: o.Slot, MediaType: o.MediaType, Bytes: len(data), SHA256: o.SHA256})
	}
	raw := marshal(report)
	return sandbox.Operation{OperationID: req.OperationID, RequestHash: hash, State: "succeeded", ProfileDigest: sandboxPythonTestDigest, Sealed: true, TerminationProven: true, Report: raw, ReportSHA256: sandbox.Sum(raw), Outputs: outputs}
}

func sandboxPythonClone(op sandbox.Operation) sandbox.Operation {
	var copy sandbox.Operation
	_ = json.Unmarshal(marshal(op), &copy)
	return copy
}
func (f *sandboxPythonFixtureClient) Start(_ context.Context, req sandbox.Request) (sandbox.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.operations == nil {
		f.operations = map[string]sandbox.Operation{}
	}
	if old, ok := f.operations[req.OperationID]; ok {
		return sandboxPythonClone(old), nil
	}
	f.starts++
	op := sandboxPythonFixtureOutput(req)
	if f.mutate != nil {
		f.mutate(&op)
	}
	f.operations[req.OperationID] = sandboxPythonClone(op)
	if f.lostStart {
		f.lostStart = false
		return sandbox.Operation{}, &sandbox.Error{Code: "operation_unknown", Message: "fixture dropped original reply"}
	}
	return op, nil
}
func (f *sandboxPythonFixtureClient) Get(_ context.Context, id string) (sandbox.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	op, ok := f.operations[id]
	if !ok {
		return op, &sandbox.Error{Code: "operation_unknown", Message: "original proof missing"}
	}
	return sandboxPythonClone(op), nil
}
func (f *sandboxPythonFixtureClient) Cancel(_ context.Context, id string) (sandbox.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancels++
	if f.lostCancel {
		return sandbox.Operation{}, &sandbox.Error{Code: "operation_unknown", Message: "original cancel reply lost"}
	}
	op := f.operations[id]
	op.State = "cancelled"
	op.TerminationProven = !f.nonterminatedCancel
	f.operations[id] = op
	return sandboxPythonClone(op), nil
}

func sandboxPythonFixture(t *testing.T) (*Activities, *sandboxPythonFixtureClient, SandboxPythonRequest, Scope) {
	t.Helper()
	a, _, media, scope := sandboxDBFixture(t)
	f := &sandboxPythonFixtureClient{}
	a.PythonSandboxClient = f
	a.PythonSandboxProfileDigest = sandboxPythonTestDigest
	in := SandboxPythonRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: media.ProjectID, BranchID: media.BranchID, AssetIDs: append([]string{}, media.AssetIDs...), Code: "# explicit fixture code\nprint('ready')\n", Outputs: []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}, {Slot: "result-text", MediaType: "text/plain"}, {Slot: "result-image", MediaType: "image/png"}}}
	return a, f, in, scope
}

func TestSandboxPythonRequestStrictBounds(t *testing.T) {
	in := SandboxPythonRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), AssetIDs: []string{uuid.NewString()}, Code: "print('explicit')\n", Outputs: []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}}}
	if e := validSandboxPythonRequest(in); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name   string
		change func(*SandboxPythonRequest)
	}{
		{"empty-code", func(v *SandboxPythonRequest) { v.Code = " \n" }},
		{"byte-limit", func(v *SandboxPythonRequest) { v.Code = strings.Repeat("码", (32<<10)/3+1) }},
		{"invalid-utf8", func(v *SandboxPythonRequest) { v.Code = string([]byte{255}) }},
		{"nul", func(v *SandboxPythonRequest) { v.Code = "print(0)\x00" }},
		{"unknown-slot", func(v *SandboxPythonRequest) {
			v.Outputs = []sandbox.PythonOutputSpec{{Slot: "../../x", MediaType: "text/plain"}}
		}},
		{"wrong-mime", func(v *SandboxPythonRequest) {
			v.Outputs = []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "text/html"}}
		}},
		{"duplicate-slot", func(v *SandboxPythonRequest) { v.Outputs = append(v.Outputs, v.Outputs[0]) }},
		{"empty-inputs", func(v *SandboxPythonRequest) { v.AssetIDs = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := in
			copy.Outputs = append([]sandbox.PythonOutputSpec{}, in.Outputs...)
			tc.change(&copy)
			if validSandboxPythonRequest(copy) == nil {
				t.Fatal("invalid explicit program admitted")
			}
		})
	}
	for _, raw := range []string{`{"x":1,"x":2}`, `{"x":{"y":1,"y":2}}`, `{} {}`, strings.Repeat("[", 66) + "0" + strings.Repeat("]", 66)} {
		if validSandboxPythonJSON([]byte(raw)) {
			t.Fatal("ambiguous or excessive JSON accepted", raw)
		}
	}
	for _, raw := range []string{`{"x":1}`, `[1,{"a":true}]`, `null`, `"plain"`} {
		if !validSandboxPythonJSON([]byte(raw)) {
			t.Fatal("valid JSON rejected", raw)
		}
	}
}

func TestSandboxPythonIndependentResultVerifier(t *testing.T) {
	in := sandbox.InputFile{AssetID: uuid.NewString(), Data: []byte("source"), MediaType: "image/png"}
	in.SHA256 = sandbox.Sum(in.Data)
	req := sandbox.Request{OperationID: uuid.NewString(), Profile: sandbox.PythonProfile, Program: &sandbox.PythonProgram{Code: "print(1)\n"}, Manifest: sandbox.Manifest{SchemaVersion: 1, Files: []sandbox.InputFile{in}}, Outputs: []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}, {Slot: "result-text", MediaType: "text/plain"}, {Slot: "result-image", MediaType: "image/png"}}}
	req.Program.SHA256 = sandbox.Sum([]byte(req.Program.Code))
	run := Run{SandboxInspection: &SandboxBinding{SchemaVersion: 1, Purpose: SandboxPythonPurpose, OperationID: req.OperationID, Sources: []SandboxSource{{AssetID: in.AssetID, SHA256: in.SHA256, MediaType: in.MediaType, Size: int64(len(in.Data))}}, Python: &SandboxPythonBinding{Profile: sandbox.PythonProfile, ProfileDigest: sandboxPythonTestDigest, CodeSHA256: req.Program.SHA256, Outputs: req.Outputs}}}
	good := sandboxPythonFixtureOutput(req)
	if e := verifySandboxPythonResult(run, req, good, good.RequestHash, sandboxPythonTestDigest); e != nil {
		t.Fatal(e)
	}
	alterReport := func(op *sandbox.Operation, change func(map[string]any)) {
		var report map[string]any
		_ = json.Unmarshal(op.Report, &report)
		change(report)
		op.Report = marshal(report)
		op.ReportSHA256 = sandbox.Sum(op.Report)
	}
	for _, tc := range []struct {
		name   string
		change func(*sandbox.Operation)
	}{
		{"wrong-operation", func(v *sandbox.Operation) { v.OperationID = uuid.NewString() }},
		{"wrong-request", func(v *sandbox.Operation) { v.RequestHash = "wrong" }},
		{"wrong-profile", func(v *sandbox.Operation) { v.ProfileDigest = strings.Repeat("b", 64) }},
		{"unsealed", func(v *sandbox.Operation) { v.Sealed = false }},
		{"unterminated", func(v *sandbox.Operation) { v.TerminationProven = false }},
		{"bad-report-sha", func(v *sandbox.Operation) { v.ReportSHA256 = strings.Repeat("b", 64) }},
		{"missing-output", func(v *sandbox.Operation) { v.Outputs = v.Outputs[:2] }},
		{"extra-output", func(v *sandbox.Operation) { v.Outputs = append(v.Outputs, v.Outputs[0]) }},
		{"changed-bytes", func(v *sandbox.Operation) { v.Outputs[0].Data[0] = 'X' }},
		{"wrong-output-mime", func(v *sandbox.Operation) { v.Outputs[0].MediaType = "text/html" }},
		{"missing-exit", func(v *sandbox.Operation) { alterReport(v, func(r map[string]any) { delete(r, "exitCode") }) }},
		{"nonzero-exit", func(v *sandbox.Operation) { alterReport(v, func(r map[string]any) { r["exitCode"] = 1 }) }},
		{"wrong-input", func(v *sandbox.Operation) {
			alterReport(v, func(r map[string]any) { r["inputs"].([]any)[0].(map[string]any)["sha256"] = strings.Repeat("c", 64) })
		}},
		{"unbounded-log", func(v *sandbox.Operation) {
			alterReport(v, func(r map[string]any) { r["stdout"] = strings.Repeat("x", 3*sandbox.MaxPythonStdioBytes+1) })
		}},
		{"negative-drop", func(v *sandbox.Operation) { alterReport(v, func(r map[string]any) { r["stdoutDroppedBytes"] = -1 }) }},
		{"media-output-mixed", func(v *sandbox.Operation) { v.ContactSheet = []byte("fake") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := sandboxPythonClone(good)
			tc.change(&bad)
			if verifySandboxPythonResult(run, req, bad, good.RequestHash, sandboxPythonTestDigest) == nil {
				t.Fatal("forged result accepted")
			}
		})
	}
}

func TestSandboxPythonPGHTTPAdmissionResourcesSourceAndLegacyIsolation(t *testing.T) {
	a, f, in, scope := sandboxPythonFixture(t)
	ctx := context.Background()
	svc := NewService(a.Repo.Pool, nil, nil)
	svc.PythonSandboxClient = f
	svc.PythonSandboxProfileDigest = sandboxPythonTestDigest
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, scope.ActorID, nil })
	svc.SetProjectAccess(a.Authorize)
	h := svc.Handler()
	call := func(method, url string, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, url, bytes.NewReader(body)))
		return w
	}
	before := map[string]int{}
	for _, table := range []string{"takes", "creative_entities", "assets"} {
		var n int
		if e := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); e != nil {
			t.Fatal(e)
		}
		before[table] = n
	}
	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); responses <- call("POST", "/sandbox/python-executions", marshal(in)) }()
	}
	wg.Wait()
	close(responses)
	for w := range responses {
		if w.Code != 202 {
			t.Fatalf("admission %d %s", w.Code, w.Body.String())
		}
	}
	if f.starts != 0 {
		t.Fatal("HTTP admission executed code")
	}
	run, e := a.Repo.Get(ctx, in.ID)
	if e != nil {
		t.Fatal(e)
	}
	if run.SandboxInspection.Python.CodeSHA256 != sandbox.Sum([]byte(in.Code)) || run.SandboxInspection.Purpose != SandboxPythonPurpose || strings.Contains(string(marshal(run)), in.Code) {
		t.Fatal("public metadata leaked code or lost frozen identity")
	}
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"changed-code", marshal(func() SandboxPythonRequest { copy := in; copy.Code += "#changed"; return copy }())},
		{"changed-output", marshal(func() SandboxPythonRequest { copy := in; copy.Outputs = copy.Outputs[:1]; return copy }())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := call("POST", "/sandbox/python-executions", tc.body)
			if w.Code != 409 {
				t.Fatal("same ID replaced frozen input", w.Code, w.Body.String())
			}
		})
	}
	bad := map[string]any{}
	_ = json.Unmarshal(marshal(in), &bad)
	bad["command"] = "host command"
	if w := call("POST", "/sandbox/python-executions", marshal(bad)); w.Code != 400 {
		t.Fatal("arbitrary command field accepted", w.Code)
	}
	legacy := map[string]any{"id": uuid.NewString(), "sessionId": uuid.NewString(), "projectId": in.ProjectID, "branchId": in.BranchID, "assetIds": in.AssetIDs, "purpose": "technical-inspect", "code": in.Code}
	if w := call("POST", "/sandbox/inspections", marshal(legacy)); w.Code != 400 {
		t.Fatal("legacy inspection accepted code", w.Code)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	step, e := a.SandboxStep(ctx, run.ID)
	if e != nil || step.Outcome != "completed" {
		t.Fatal(step, e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&count); e != nil || count != 1 || f.starts != 1 {
		t.Fatal("not one original dispatch", count, f.starts, e)
	}
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_artifact_sources WHERE run_id=$1`, run.ID).Scan(&count); e != nil || count != len(in.AssetIDs)*4 {
		t.Fatal("missing provenance edges", count, e)
	}
	detail := call("GET", "/runs/"+run.ID+"/sandbox", nil)
	if detail.Code != 200 {
		t.Fatal(detail.Code, detail.Body.String())
	}
	var projected struct {
		Resources []SandboxResource `json:"resources"`
	}
	if e = json.Unmarshal(detail.Body.Bytes(), &projected); e != nil || len(projected.Resources) != 4 {
		t.Fatal("resource projection", e, detail.Body.String())
	}
	for _, resource := range projected.Resources {
		w := call("GET", "/runs/"+run.ID+"/sandbox/resources/"+resource.Slot, nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != resource.MediaType || sandbox.Sum(w.Body.Bytes()) != resource.SHA256 || int64(w.Body.Len()) != resource.Size || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") {
			t.Fatal("download not original bounded attachment", resource.Slot, w.Code)
		}
	}
	if w := call("GET", "/runs/"+run.ID+"/sandbox/resources/contact-sheet", nil); w.Code != 404 {
		t.Fatal("Python Run acquired legacy media slot", w.Code)
	}
	for table, n := range before {
		var after int
		_ = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&after)
		if after != n {
			t.Fatal("inspection changed project records", table, n, after)
		}
	}
	// Same-length corruption must fail resource reads, not just report-tool reads.
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_artifacts SET data=set_byte(data,0,88) WHERE run_id=$1 AND output_slot='result-text'`, run.ID); e != nil {
		t.Fatal(e)
	}
	if w := call("GET", "/runs/"+run.ID+"/sandbox/resources/result-text", nil); w.Code != 400 {
		t.Fatal("corrupt raw resource accepted", w.Code)
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, in.AssetIDs[0]); e != nil {
		t.Fatal(e)
	}
	w := call("GET", "/runs/"+run.ID+"/sandbox", nil)
	var revoked struct {
		Inspection SandboxInspection `json:"inspection"`
		Resources  []SandboxResource `json:"resources"`
	}
	if json.Unmarshal(w.Body.Bytes(), &revoked) != nil || w.Code != 200 || revoked.Inspection.ErrorCode != "SANDBOX_SOURCE_REVOKED" || len(revoked.Inspection.Sources) != 0 || len(revoked.Resources) != 0 || len(revoked.Inspection.Resources) != 0 {
		t.Fatal("revoked safe state leaked payload or vanished", w.Code, w.Body.String())
	}
	for _, slot := range []string{"report", "result-json", "result-text", "result-image"} {
		if w := call("GET", "/runs/"+run.ID+"/sandbox/resources/"+slot, nil); w.Code != http.StatusForbidden {
			t.Fatal("revoked artifact readable", slot, w.Code)
		}
	}
	if f.starts != 1 {
		t.Fatal("reading results reran Python")
	}
}

func TestSandboxPythonPGDroppedReplyOriginalResumeCancel(t *testing.T) {
	a, f, in, scope := sandboxPythonFixture(t)
	ctx := context.Background()
	f.lostStart = true
	run, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	step, e := a.SandboxStep(ctx, run.ID)
	if e != nil || step.Outcome != "requires_input" || f.starts != 1 {
		t.Fatal("unknown admission", step, e, f.starts)
	}
	_, e = a.Repo.Transition(ctx, run.ID, WaitingInput, step.Reason)
	if e != nil {
		t.Fatal(e)
	}
	message := Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: 1}
	if _, e = a.Repo.AcceptInput(ctx, message); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.ApplyInputs(ctx, run.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	step, e = a.SandboxStep(ctx, run.ID)
	if e != nil || step.Outcome != "completed" || f.starts != 1 || f.gets < 1 {
		t.Fatal("resume replaced original execution", step, e, f.starts, f.gets)
	}
	// Cancel loss never claims physical termination; collector uses Python Get.
	f.lostCancel = true
	if e = a.SandboxStop(ctx, run.ID); e != nil {
		t.Fatal(e)
	}
	var state string
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&state)
	// Already-published successful results remain successful; use a separate
	// unknown original operation to exercise a pending stop receipt.
	in.ID, in.SessionID = uuid.NewString(), uuid.NewString()
	f.lostStart = true
	other, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	_, _ = a.Repo.Transition(ctx, other.ID, Running, "")
	step, e = a.SandboxStep(ctx, other.ID)
	if e != nil || step.Outcome != "requires_input" {
		t.Fatal(step, e)
	}
	if e = a.SandboxStop(ctx, other.ID); e != nil {
		t.Fatal(e)
	}
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, other.ID).Scan(&state)
	if state != "stopping" {
		t.Fatal("lost Cancel was termination proof", state)
	}
	collector, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); a.SandboxStopRecoveryLoop(collector) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_ = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, other.ID).Scan(&state)
		if state == "cancelled" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	cancel()
	<-done
	if state != "cancelled" || f.starts != 2 {
		t.Fatal("original Python stop proof not recovered", state, f.starts)
	}
	// Config changes block a never-dispatched program rather than using media.
	in.ID, in.SessionID = uuid.NewString(), uuid.NewString()
	third, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	_, _ = a.Repo.Transition(ctx, third.ID, Running, "")
	a.PythonSandboxProfileDigest = strings.Repeat("b", 64)
	step, e = a.SandboxStep(ctx, third.ID)
	if e != nil || step.Outcome != "requires_input" || f.starts != 2 {
		t.Fatal("profile change executed replacement", step, e, f.starts)
	}
	var dispatch int
	_ = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count FROM sandbox_inspections WHERE run_id=$1`, third.ID).Scan(&dispatch)
	if dispatch != 0 {
		t.Fatal("profile mismatch consumed original send", dispatch)
	}
}

func TestSandboxPythonPGScopeQuarantineAndLegacyToolIsolation(t *testing.T) {
	a, f, in, scope := sandboxPythonFixture(t)
	ctx := context.Background()
	for _, change := range []func(*Scope, *SandboxPythonRequest){
		func(s *Scope, _ *SandboxPythonRequest) { s.ActorID = uuid.NewString() },
		func(s *Scope, _ *SandboxPythonRequest) { s.WorkspaceID = uuid.NewString() },
		func(_ *Scope, v *SandboxPythonRequest) { v.ProjectID = uuid.NewString() },
		func(_ *Scope, v *SandboxPythonRequest) { v.BranchID = uuid.NewString() },
		func(_ *Scope, v *SandboxPythonRequest) { v.AssetIDs = []string{uuid.NewString()} },
	} {
		wrongScope, wrongInput := scope, in
		wrongInput.ID = uuid.NewString()
		change(&wrongScope, &wrongInput)
		if _, _, e := a.Repo.CreateSandboxPythonExecution(ctx, wrongScope, wrongInput, sandboxPythonTestDigest); e == nil {
			t.Fatal("out-of-scope program admitted")
		}
	}
	var n int
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_inspections`).Scan(&n); e != nil || n != 0 || f.starts != 0 {
		t.Fatal("rejected authority left an execution", n, e)
	}
	f.mutate = func(op *sandbox.Operation) { op.Outputs[0].Data[0] ^= 1 }
	run, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := a.SandboxStep(ctx, run.ID)
	if e != nil || result.Outcome != "requires_input" {
		t.Fatal(result, e)
	}
	var state string
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT state FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&state); e != nil || state != "quarantined" {
		t.Fatal(state, e)
	}
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_artifacts WHERE run_id=$1`, run.ID).Scan(&n); e != nil || n != 0 || f.starts != 1 {
		t.Fatal("invalid output published or redispatched", n, f.starts, e)
	}
	// The existing personal media-report reader must not silently acquire
	// Python program/report authority when both use the same Run substrate.
	parent := Run{Scope: scope, PersonalAgent: &PersonalAgentBindingV1{ProjectID: in.ProjectID, BranchID: in.BranchID}}
	call := gateway.ToolCall{ID: "not-a-python-tool", Type: "function"}
	call.Function.Name = "sandbox_report_read"
	call.Function.Arguments = string(marshal(map[string]any{"runId": run.ID}))
	if _, e = a.personalSandboxReportRead(ctx, parent, call); e == nil {
		t.Fatal("media report tool expanded to Python")
	}
}

func TestSandboxPythonUnavailableNeverFallsBackToMedia(t *testing.T) {
	in := SandboxPythonRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), AssetIDs: []string{uuid.NewString()}, Code: "print(1)", Outputs: []sandbox.PythonOutputSpec{{Slot: "result-text", MediaType: "text/plain"}}}
	svc := NewService(nil, nil, nil)
	svc.SandboxClient = &sandboxFixtureClient{}
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return uuid.NewString(), uuid.NewString(), nil })
	w := httptest.NewRecorder()
	svc.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/sandbox/python-executions", bytes.NewReader(marshal(in))))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("missing Python client fell back", w.Code, w.Body.String())
	}
	a := &Activities{SandboxClient: svc.SandboxClient, SandboxProfileDigest: sandboxPythonTestDigest}
	if c, _ := a.sandboxRuntime(Run{SandboxInspection: &SandboxBinding{Purpose: SandboxPythonPurpose}}); c != nil {
		t.Fatal("Python selected media client")
	}
	if c, _ := a.sandboxRuntime(Run{SandboxInspection: &SandboxBinding{Purpose: "unrecognized"}}); c != nil {
		t.Fatal("unknown purpose selected media client")
	}
}
