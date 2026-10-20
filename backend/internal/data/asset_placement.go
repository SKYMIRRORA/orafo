package data

import "orafo/internal/domain"

// placeImportedEntity only places the new object created by asset.import. Execute
// holds the project aggregate lock, so concurrent outputs see prior committed
// placements. Existing objects and idempotent replays never reach this helper.
func (x *commandTx) placeImportedEntity(entityID string) error {
	xpos, e := x.nextBoardPlacementX()
	if e != nil {
		return e
	}
	return x.insert("boardItem", domain.Row{"board_id": x.project["board_id"], "entity_id": entityID, "x": xpos, "y": 0})
}

// All callers hold the original project lock. Research previews also use this
// query inside their rollback-only original Command trial, so the real position
// is part of the reviewed changes and is rechecked before any durable write.
func (x *commandTx) nextBoardPlacementX() (float64, error) {
	var xpos float64
	// Append beyond the actual right edge, including resized/negative-position
	// objects. This leaves every user placement intact and avoids guessing a grid.
	if e := x.tx.QueryRow(x.ctx, `SELECT GREATEST(0, COALESCE(MAX(x + width) + 48, 0))
		FROM board_items WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND board_id=$4`,
		x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, x.project["board_id"]).Scan(&xpos); e != nil {
		return 0, e
	}
	return xpos, nil
}
