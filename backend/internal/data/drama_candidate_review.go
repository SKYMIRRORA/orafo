package data

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// VerifyDramaCandidateReviewTx uses the canonical adopter's complete proof and
// patch compilation without reserving or applying a command. It takes the same
// row locks as adoption, so this is non-mutating business data access, not a
// PostgreSQL READ ONLY transaction. The caller must already hold the original
// plan's knowledge/memory/production locks and authorize its actor/scope.
func VerifyDramaCandidateReviewTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, plan, artifact, review string) error {
	var raw json.RawMessage
	var entityRevision, documentRevision int64
	err := tx.QueryRow(ctx, `SELECT e.revision,d.revision,d.document FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN creative_entities e ON e.id::text=t.spec->>'targetObjectId' JOIN script_documents d ON d.entity_id=e.id AND d.workspace_id=e.workspace_id AND d.project_id=e.project_id AND d.branch_id=e.branch_id WHERE a.id=$1 AND t.plan_id=$2 AND e.workspace_id=$3 AND e.project_id=$4 AND e.branch_id=$5 AND e.type='script'`, artifact, plan, p.WorkspaceID, project, branch).Scan(&entityRevision, &documentRevision, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return dramaAdoptionError("drama_script_document_required", "复验资格须对应原范围的完整结构化剧本")
	}
	if err != nil {
		return err
	}
	_, err = compileDramaAdoptionTx(ctx, tx, p, project, plan, artifact, DramaScriptAdoptionRequest{ReviewArtifactID: review, ExpectedEntityRevision: entityRevision, ExpectedDocumentRevision: documentRevision, ExpectedDocumentDigest: dramaAdoptionDocumentDigest(raw)}, branch)
	return err
}
