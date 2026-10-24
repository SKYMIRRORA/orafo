package harness

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AuthorizeShotPropAsset is the narrow exception to a loader's project boundary.
// It does not grant access from an arbitrary child Take: the current complete
// confirmed shot bindings and their adopted props must still verify. The data
// verifier behind shotPropReferencesTx checks the server-recorded parent link.
func AuthorizeShotPropAsset(ctx context.Context, pool *pgxpool.Pool, scope Scope, assetID string) (string, error) {
	if pool == nil || len(scope.ObjectIDs) != 1 || !personalID(scope.ObjectIDs[0]) || !personalID(assetID) {
		return "", referenceFenceError()
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if err = projectAuthoringAuthority(ctx, tx, scope); err != nil {
		return "", err
	}
	if err = validateBranch(ctx, tx, scope, true); err != nil {
		return "", err
	}
	// A video-style projection validates props without requiring an image
	// request's fence. Admission separately checks the exact submitted fence;
	// the loader can only read an actual current shot edge, never a raw grant.
	props, err := shotPropReferencesTx(ctx, tx, Run{Scope: scope, Modality: "video"})
	if err != nil {
		return "", err
	}
	for _, prop := range props {
		if prop.AssetID != assetID || prop.assetProjectID == "" || prop.assetProjectID == scope.ProjectID {
			continue
		}
		if err = tx.Commit(ctx); err != nil {
			return "", err
		}
		return prop.assetProjectID, nil
	}
	return "", referenceFenceError()
}

func referenceAssetIdentityTx(ctx context.Context, tx pgx.Tx, run Run, assetID string) (string, string, error) {
	var sha, mime string
	err := tx.QueryRow(ctx, `SELECT sha256,mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, assetID, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&sha, &mime)
	if !errors.Is(err, pgx.ErrNoRows) {
		return sha, mime, err
	}
	props, err := shotPropReferencesTx(ctx, tx, run)
	if err != nil {
		return "", "", err
	}
	for _, prop := range props {
		if prop.AssetID == assetID && prop.AssetOrigin != nil && prop.assetProjectID != "" {
			// Its foreign original is already held by the shared verifier's
			// NOWAIT row lock in this transaction.
			err = tx.QueryRow(ctx, `SELECT sha256,mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, assetID, run.Scope.WorkspaceID, prop.assetProjectID).Scan(&sha, &mime)
			return sha, mime, err
		}
	}
	return "", "", referenceFenceError()
}
