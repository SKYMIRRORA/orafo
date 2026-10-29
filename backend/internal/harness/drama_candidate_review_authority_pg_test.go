package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/data"
)

// Called by the full bridge fixture only in its newly created private schema.
// Faults are transaction-local and rolled back; the original browser schema,
// completed Runs and artifacts are never altered by this test helper.
func assertDramaCandidateReviewAuthorityPG(t *testing.T, a *Activities, planID, candidateID, reviewID string) {
	t.Helper()
	ctx := context.Background()
	for _, kind := range []string{"wrong_selected_review", "stale_review_generation", "writer_generation_advanced", "unproved_rework_without_findings", "source_entity_revision_drift", "source_document_revision_drift"} {
		t.Run("review_authority_"+kind, func(t *testing.T) {
			tx, err := a.Repo.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			plan, err := lockProduction(ctx, tx, planID)
			if err != nil {
				t.Fatal(err)
			}
			plan.Artifacts, err = dramaCandidateArtifactsTx(ctx, tx, planID)
			if err != nil {
				t.Fatal(err)
			}
			candidate, err := a.Repo.MaterializeDramaCandidateTx(ctx, tx, plan, candidateID)
			if err != nil {
				t.Fatal(err)
			}
			principal := data.Principal{UserID: plan.Scope.ActorID, WorkspaceID: plan.Scope.WorkspaceID}
			verify := func(selected string) error {
				return data.VerifyDramaCandidateReviewTx(ctx, tx, principal, plan.Scope.ProjectID, plan.Scope.BranchID, planID, candidateID, selected)
			}
			if err = verify(reviewID); err != nil {
				t.Fatal("valid first-generation proof did not survive previous fault rollback", err)
			}
			var target, reviewerTask string
			if err = tx.QueryRow(ctx, `SELECT spec->>'targetObjectId' FROM production_tasks WHERE id=$1 AND plan_id=$2`, candidate.TaskID, planID).Scan(&target); err != nil {
				t.Fatal(err)
			}
			if err = tx.QueryRow(ctx, `SELECT task_id FROM production_artifacts WHERE id=$1`, reviewID).Scan(&reviewerTask); err != nil {
				t.Fatal(err)
			}
			selected := reviewID
			switch kind {
			case "wrong_selected_review":
				selected = candidateID
			case "stale_review_generation":
				_, err = tx.Exec(ctx, `UPDATE production_tasks SET generation=generation+1 WHERE id=$1`, reviewerTask)
			case "writer_generation_advanced":
				_, err = tx.Exec(ctx, `UPDATE production_tasks SET generation=generation+1 WHERE id=$1`, candidate.TaskID)
			case "unproved_rework_without_findings":
				_, err = tx.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{resources}',(binding->'resources')||$3::jsonb) WHERE task_id=$1 AND generation=$2`, candidate.TaskID, candidate.Generation, marshal([]DramaFrozenResource{{InputRefID: "fixture-unproved-rework", Kind: "rework_plan", ID: "fixture-no-approved-rework", Revision: 1, Digest: dramaHash(map[string]any{}), Data: json.RawMessage(`{}`)}}))
			case "source_entity_revision_drift":
				_, err = tx.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id::text=$1`, target)
			case "source_document_revision_drift":
				_, err = tx.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE entity_id::text=$1`, target)
			}
			if err != nil {
				t.Fatal("private fault injection failed", err)
			}
			snapshot := func() []byte {
				t.Helper()
				var raw []byte
				if err := tx.QueryRow(ctx, `SELECT jsonb_build_object('commands',(SELECT count(*) FROM commands),'adoptions',(SELECT count(*) FROM drama_script_adoptions),'attempts',(SELECT count(*) FROM runtime_attempts),'generations',(SELECT count(*) FROM production_task_runs),'dramaCommands',(SELECT count(*) FROM drama_agent_commands),'entityRevision',e.revision,'documentRevision',d.revision,'document',d.document) FROM creative_entities e JOIN script_documents d ON d.entity_id=e.id WHERE e.id::text=$1`, target).Scan(&raw); err != nil {
					t.Fatal(err)
				}
				return raw
			}
			before := snapshot()
			if err = verify(selected); err == nil || !dramaCandidateReviewProofDenied(err) {
				t.Fatalf("wrong, stale, noncurrent, unproved rework or source proof accepted: %v", err)
			}
			views, _, err := a.Repo.dramaCandidateReviewsTx(ctx, tx, plan, candidate)
			if err != nil {
				t.Fatal(err)
			}
			for _, view := range views {
				if view.ArtifactID == selected && view.Eligible {
					t.Fatal("GET eligibility contradicted the canonical adopter proof")
				}
			}
			if !bytes.Equal(before, snapshot()) {
				t.Fatal("qualification wrote a command, adoption, generation, attempt or canonical source")
			}
		})
	}
}
