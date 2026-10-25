package harness

import (
	"context"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
)

// Every existing drama plan path, including settlement and acceptance, takes
// the knowledge scope before the production advisory and Run locks. This is a
// lock-order helper, not an authorization gate: a completed original receipt
// must still settle as metadata after the author's access is withdrawn.
func lockDramaKnowledgePlanTx(ctx context.Context, tx pgx.Tx, plan string) error {
	var workspace, actor, kind string
	err := tx.QueryRow(ctx, `SELECT workspace_id,actor_id,COALESCE(spec#>>'{domainProfile,kind}','') FROM production_plans WHERE id=$1`, plan).Scan(&workspace, &actor, &kind)
	if err != nil || kind != "drama-agents-v1" {
		return err
	}
	var member int
	err = tx.QueryRow(ctx, `SELECT 1 FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 FOR SHARE`, workspace, actor).Scan(&member)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	return data.LockKnowledgeWorkspaceTx(ctx, tx, workspace)
}
