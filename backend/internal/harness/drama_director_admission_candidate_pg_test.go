package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

// The prior delivered artifact is an explicit storage/control precondition,
// not a claim of supplier generation or creative acceptance. Both tasks use
// real PostgreSQL prepare/admission, frozen bindings and original child Runs.
func directorCandidateAdmissionFixture(t *testing.T) (*Activities, *data.Store, data.Principal, Scope, DramaPrepareRequest, *atomic.Int32) {
	t.Helper()
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	calls := &atomic.Int32{}
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "MiniMax-M3", APIKey: "director-control-fixture", AllowHTTP: true}, Client: &http.Client{Transport: directorSourceTrapTransport{calls: calls}}}
	blocks, scenes := directorSourceTestBlocks()
	target, _, revision := directorSourceTestEntity(t, s, p, project, "script", blocks, scenes)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	prior := dramaE2EPrepare(target, "shot.plan")
	prior.ExpectedObjectRevision = revision
	admitted := dramaGuardAdmit(t, a, scope, prior)
	artifact := dramaGuardSeedDelivered(t, a, admitted)
	plan, err := a.Repo.Production(ctx, admitted.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	revise := dramaE2EPrepare(target, "shot.revise")
	revise.ExpectedObjectRevision = revision
	revise.PlanID = plan.ID
	revise.ExpectedPlanRevision = plan.Revision
	revise.CandidateArtifactID = artifact.ID
	return a, s, p, scope, revise, calls
}

func TestDramaDirectorCandidatePGPrepareDigestMatchesActualChildTools(t *testing.T) {
	a, _, _, scope, in, calls := directorCandidateAdmissionFixture(t)
	ctx := context.Background()
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := a.Repo.DramaContext(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	if !run.Scope.AllowsTool(drama.DirectorInputReadOperation) {
		t.Fatal("fresh candidate task omitted required read")
	}
	schemas, err := dramaBindingSchemas(binding, run.Scope)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(schemas)
	if err != nil || !strings.Contains(string(wire), "drama_director_input_read") {
		t.Fatal("actual model tool wire omitted frozen candidate reader", err)
	}
	// Supply a local model-intent fixture so the actual bounded tool handler
	// persists a read receipt under this original operation, without HTTP.
	operation := run.ID + "-step-0001"
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'response_received',$3,'{}')`, operation, run.ID, marshal(gateway.Request{OperationID: operation, Modality: "text"})); err != nil {
		t.Fatal(err)
	}
	call := gateway.ToolCall{ID: "read-original-candidate", Type: "function"}
	call.Function.Name = "drama_director_input_read"
	call.Function.Arguments = `{"inputRefId":"candidate-source"}`
	message, err := a.executeDramaAgentTool(ctx, run, 1, call)
	if err != nil {
		t.Fatal(err)
	}
	var read professionalRead
	if json.Unmarshal([]byte(message.Content), &read) != nil || !read.Coverage.Complete || read.SourceDigest != dramaDirectorCandidateResource(binding).Digest {
		t.Fatal("actual original read receipt mismatched", message)
	}
	if prepared.InputVector["operationCatalogDigest"] != dramaHash(run.Scope.AllowedTools) {
		t.Fatal("prepared operation digest differs from actual admitted tool list", prepared.InputVector["operationCatalogDigest"], dramaHash(run.Scope.AllowedTools), run.Scope.AllowedTools)
	}
	if calls.Load() != 0 {
		t.Fatal("local candidate read dispatched a provider")
	}
}

func TestDramaDirectorCandidatePGCustomMissingReadRejectedBeforePrepare(t *testing.T) {
	a, s, p, scope, in, calls := directorCandidateAdmissionFixture(t)
	ctx := context.Background()
	definition := creativeTeamTestDefinition("director", "固定导演定义，保原显式工具权限。")
	allowed := []string{}
	for _, operation := range definition.OperationIDs {
		if operation != drama.DirectorInputReadOperation {
			allowed = append(allowed, operation)
		}
	}
	definition.OperationIDs = allowed
	creativeTeamTestPublish(t, s, p, definition, 0, 0)
	before := directorSourceTestCounts(t, a)
	_, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err == nil || !strings.Contains(err.Error(), "DRAMA_DIRECTOR_CANDIDATE_CAPABILITY_UNAVAILABLE") {
		t.Fatal("missing frozen director read permission admitted a preparation", err)
	}
	if after := directorSourceTestCounts(t, a); after != before || calls.Load() != 0 {
		t.Fatal("denied capability created preparation/run/attempt or called provider", before, after, calls.Load())
	}
}

func TestDramaDirectorCandidatePGLegacyUnknownKeepsOriginalScopeWithoutResend(t *testing.T) {
	a, _, _, scope, in, calls := directorCandidateAdmissionFixture(t)
	ctx := context.Background()
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	original := []string{}
	for _, op := range run.Scope.AllowedTools {
		if op != drama.DirectorInputReadOperation {
			original = append(original, op)
		}
	}
	// Reproduce a stored pre-upgrade Run and its already dispatched uncertain
	// model intent. No new capability may be added to repair its old Scope.
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{scope,allowedTools}',$2::jsonb) WHERE id=$1`, run.ID, marshal(original)); err != nil {
		t.Fatal(err)
	}
	operation := run.ID + "-step-0001"
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,error) VALUES($1,$2,1,'unknown_outcome',$3,'{}',$4)`, operation, run.ID, marshal(gateway.Request{OperationID: operation, Modality: "text"}), marshal(gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Certainty: "unknown_outcome"})); err != nil {
		t.Fatal(err)
	}
	before := directorSourceTestCounts(t, a)
	if _, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	afterRun, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterRun.Scope.AllowsTool(drama.DirectorInputReadOperation) || !dramaJSONEqual(marshal(original), marshal(afterRun.Scope.AllowedTools)) || directorSourceTestCounts(t, a) != before || calls.Load() != 0 {
		t.Fatal("legacy unknown identity or frozen tool authority was replaced", afterRun.Scope.AllowedTools, calls.Load())
	}
}

func TestDramaDirectorCandidatePGLegacyPreparedDigestCannotGainNewToolAtAdmit(t *testing.T) {
	a, _, _, scope, in, calls := directorCandidateAdmissionFixture(t)
	ctx := context.Background()
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := dramaBindingOperations(DramaTaskBinding{TaskType: in.TaskType, Resources: prepared.Resources, WritingPlan: prepared.WritingPlan})
	if err != nil {
		t.Fatal(err)
	}
	originalOps := []string{}
	for _, operation := range ops {
		if operation.OperationID != drama.DirectorInputReadOperation {
			originalOps = append(originalOps, operation.OperationID)
		}
	}
	// Reproduce the previous release's exact missing-read operation approval.
	// The request and original prepare ID remain unchanged; no live Run exists.
	prepared.InputVector["operationCatalogDigest"] = dramaHash(originalOps)
	prepared.InputDigest = dramaHash(prepared.InputVector)
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_prepares SET snapshot=$2 WHERE command_id=$1`, prepared.CommandID, marshal(prepared)); err != nil {
		t.Fatal(err)
	}
	before := directorSourceTestCounts(t, a)
	_, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: in.Budget.MaxSteps, ApproveOutputTokensPerCall: in.Budget.MaxOutputTokens}, dramaGuardConfiguration)
	if err == nil || !strings.Contains(err.Error(), "DRAMA_DIRECTOR_CANDIDATE_CATALOG_CHANGED") {
		t.Fatal("old prepared approval silently acquired a new tool", err)
	}
	if directorSourceTestCounts(t, a) != before || calls.Load() != 0 {
		t.Fatal("stale prepare created a Run/Attempt or sent provider")
	}
	var saved []byte
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1`, prepared.CommandID).Scan(&saved); err != nil || !dramaJSONEqual(saved, marshal(prepared)) {
		t.Fatal("original prepared snapshot was overwritten", err)
	}
}

func TestDramaDirectorCandidatePGOriginalScopeMissingReadStopsBeforeModel(t *testing.T) {
	a, _, _, scope, in, calls := directorCandidateAdmissionFixture(t)
	ctx := context.Background()
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	original := []string{}
	for _, operation := range run.Scope.AllowedTools {
		if operation != drama.DirectorInputReadOperation {
			original = append(original, operation)
		}
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{scope,allowedTools}',$2::jsonb) WHERE id=$1`, run.ID, marshal(original)); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	before := directorSourceTestCounts(t, a)
	out, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	// Existing checkDramaRunTx already compares the exact original Scope to
	// the current bound contract before compilation/admission. Keep that gate
	// rather than inventing a second guard or widening this old Run.
	if err != nil || out.Outcome != "requires_input" || !strings.Contains(out.Reason, "DRAMA_BINDING_INVALID") || calls.Load() != 0 || directorSourceTestCounts(t, a) != before {
		t.Fatal("old candidate Scope reached a model/attempt instead of an explicit original-task stop", out, err, calls.Load(), before, directorSourceTestCounts(t, a))
	}
	saved, err := a.Repo.Get(ctx, run.ID)
	if err != nil || !dramaJSONEqual(marshal(saved.Scope.AllowedTools), marshal(original)) {
		t.Fatal("old original Scope was expanded", err)
	}
}
