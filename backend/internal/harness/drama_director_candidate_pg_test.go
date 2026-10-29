package harness

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/drama"
)

// Explicit synthetic prior output; actual prepare/admit/frozen binding and input
// read are exercised. No supplier, observation, adoption or quality is implied.
func TestDramaDirectorCandidatePGOriginalPrepareAdmitAndRead(t *testing.T) {
	a, store, principal, project, _ := productionFixture(t)
	ctx := context.Background()
	blocks, scenes := directorSourceTestBlocks()
	target, _, revision := directorSourceTestEntity(t, store, principal, project, "script", blocks, scenes)
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	initial := dramaE2EPrepare(target, "shot.plan")
	initial.ExpectedObjectRevision = revision
	first := dramaGuardAdmit(t, a, scope, initial)
	_, _, _, _, shotPlan := directorEvidenceFixture(t)
	var payload map[string]any
	if err := json.Unmarshal(shotPlan, &payload); err != nil {
		t.Fatal(err)
	}
	artifact, _ := dramaMaterializeSeedReport(t, a, first, payload)
	revise := dramaE2EPrepare(target, "shot.revise")
	revise.ExpectedObjectRevision = revision
	revise.PlanID, revise.CandidateArtifactID = first.PlanID, artifact.ID
	if err := store.Pool.QueryRow(ctx, `SELECT revision FROM production_plans WHERE id=$1`, first.PlanID).Scan(&revise.ExpectedPlanRevision); err != nil {
		t.Fatal(err)
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, revise, dramaGuardConfiguration)
	if err != nil {
		t.Fatal("original director candidate did not prepare", err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	var raw []byte
	if err = store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=1`, admitted.TaskID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var binding DramaTaskBinding
	if err = json.Unmarshal(raw, &binding); err != nil {
		t.Fatal(err)
	}
	source := dramaDirectorCandidateResource(binding)
	if source == nil || source.ID != artifact.ID || source.Revision != 1 {
		t.Fatal("admission lost the original candidate", source)
	}
	ops, err := dramaBindingOperations(binding)
	if err != nil {
		t.Fatal(err)
	}
	registered := false
	for _, op := range ops {
		if op.OperationID == drama.DirectorInputReadOperation {
			registered = true
		}
	}
	if !registered {
		t.Fatal("fixed candidate has no actual read operation")
	}
	read, err := dramaDirectorInputRead(binding, marshal(map[string]any{"inputRefId": "candidate-source"}), "original-director-read")
	if err != nil || drama.ValidateResult(drama.DirectorInputReadOperation, read) != nil {
		t.Fatal("actual director input read failed its contract", string(read), err)
	}
	var receipt professionalRead
	if json.Unmarshal(read, &receipt) != nil || receipt.SourceDigest != source.Digest || receipt.Coverage.ReadReceiptID != "original-director-read" || !receipt.Coverage.Complete || dramaHash(receipt.Data) != source.Digest {
		t.Fatal("read substituted a candidate or receipt")
	}
	if _, err = dramaDirectorInputRead(binding, marshal(map[string]any{"inputRefId": "script-source"}), "wrong-source"); err == nil {
		t.Fatal("read operation expanded to another source")
	}
	var attempts, adoptions int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM drama_director_adoptions)`).Scan(&attempts, &adoptions); err != nil || attempts != 0 || adoptions != 0 {
		t.Fatal("preparation/read dispatched or adopted", attempts, adoptions, err)
	}
}
