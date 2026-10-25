package harness

import (
	"context"
	"github.com/google/uuid"
	"orafo/internal/sandbox"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExecutionToolFileBoundsPreserveActualBytesAndCoverage(t *testing.T) {
	raw := []byte(strings.Repeat("汉", 3000))
	f := executionFile("page-0-text", "text/plain; charset=utf-8", raw)
	if f.Size != 9000 || f.SHA256 != sandbox.Sum(raw) || f.IncludedBytes != 8190 || !f.Truncated || !utf8.ValidString(f.Text) || len(f.Text) != 8190 {
		t.Fatal("bounded UTF8 text must retain full original digest and explicit partial coverage", f)
	}
	for _, mime := range []string{"image/png", "text/html; charset=utf-8"} {
		f = executionFile("page-0-png", mime, []byte("<script>credential prompt</script>"))
		if f.Text != "" || f.IncludedBytes != 0 || f.SHA256 == "" {
			t.Fatal("image and active HTML must not masquerade as observed text", mime)
		}
	}
}

func TestExecutionToolControlRejectsUnprovenCancelledState(t *testing.T) {
	a, fixture, in, scope := sandboxPythonFixture(t)
	ctx := context.Background()
	run, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, in, sandboxPythonTestDigest)
	if e != nil {
		t.Fatal(e)
	}
	hash := strings.Repeat("b", 64)
	profile := sandboxPythonTestDigest
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='cancelled' WHERE id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET state='cancelled',dispatch_count=1,exec_hash=$2,profile_digest=$3 WHERE run_id=$1`, run.ID, hash, profile); e != nil {
		t.Fatal(e)
	}
	bridge := &executionToolBridge{repo: a.Repo, pythonProfile: profile, pythonClient: fixture}
	control := CollaborationChildControl{ChildRunID: run.ID, Name: "python.execute.approved", Control: "cancel", MessageID: uuid.NewString()}
	check := func(op sandbox.Operation, want bool) {
		t.Helper()
		fixture.mu.Lock()
		fixture.operations = map[string]sandbox.Operation{run.SandboxInspection.OperationID: op}
		fixture.mu.Unlock()
		proven, e := bridge.control(ctx, scope, control)
		if e != nil || proven != want {
			t.Fatalf("proof=%v want=%v err=%v op=%+v", proven, want, e, op)
		}
	}
	original := sandbox.Operation{OperationID: run.SandboxInspection.OperationID, RequestHash: hash, ProfileDigest: profile, State: "cancelled", TerminationProven: false}
	check(original, false) // Local terminal labels alone are not process proof.
	confirmed := original
	confirmed.TerminationProven = true
	check(confirmed, true)
	wrongHash := confirmed
	wrongHash.RequestHash = strings.Repeat("c", 64)
	check(wrongHash, false)
	wrongProfile := confirmed
	wrongProfile.ProfileDigest = strings.Repeat("d", 64)
	check(wrongProfile, false)
	wrongID := confirmed
	wrongID.OperationID = uuid.NewString()
	check(wrongID, false)
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET state='succeeded' WHERE run_id=$1`, run.ID); e != nil {
		t.Fatal(e)
	}
	// A report whose verification belongs to another operation/profile cannot
	// replace proof for this original child, even with a local succeeded label.
	verification := marshal(map[string]any{"sealed": true, "terminationProven": true, "operationId": uuid.NewString(), "requestHash": hash, "profileDigest": strings.Repeat("d", 64)})
	if _, e = a.Repo.Pool.Exec(ctx, `INSERT INTO sandbox_artifacts(run_id,output_slot,sha256,media_type,size,data,verification) VALUES($1,'report',$2,'application/json',2,$3,$4)`, run.ID, sandbox.Sum([]byte("{}")), []byte("{}"), verification); e != nil {
		t.Fatal(e)
	}
	succeeded := original
	succeeded.State = "succeeded"
	check(succeeded, false)
	succeeded.TerminationProven = true
	check(succeeded, true)
}
func TestExecutionToolsUnavailableWithoutBothDataPlanes(t *testing.T) {
	for _, key := range []string{"ORAFO_PYTHON_SANDBOX_URL", "ORAFO_PYTHON_SANDBOX_TOKEN", "ORAFO_PYTHON_SANDBOX_CA_FILE", "ORAFO_PYTHON_SANDBOX_CERT_FILE", "ORAFO_PYTHON_SANDBOX_KEY_FILE"} {
		t.Setenv(key, "")
	}
	if NewExecutionCollaborationTools(&Repository{}, nil, strings.Repeat("a", 64)) != nil {
		t.Fatal("cannot advertise executable collaboration when readers are absent")
	}
}
