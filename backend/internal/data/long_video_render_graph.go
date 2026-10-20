package data

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// A successful render imports its output as a new unselected library item.
// Compare the editable input without that exact publication's unchanged item.
// The original command receipt, not a user-editable provenance label, proves
// which entity and take were created. All other additions and edits remain.
func longVideoCurrentRenderGraph(ctx context.Context, tx pgx.Tx, render domain.Row, current domain.Snapshot) (domain.Snapshot, error) {
	operation := "media-export:" + domain.String(render, "id")
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+current.Project.WorkspaceID+":"+current.Project.ID+":"+operation)).String()
	var result, changes []byte
	e := tx.QueryRow(ctx, `SELECT result,changes FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='asset.import' AND correlation_id=$5`, command, current.Project.WorkspaceID, current.Project.ID, current.Project.BranchID, operation).Scan(&result, &changes)
	if e != nil {
		return current, e
	}
	var receipt domain.Result
	if json.Unmarshal(result, &receipt) != nil || receipt.CommandID != command || !sameTextRevisionJSON(changes, marshalJSON(receipt.Changes)) {
		return current, domain.E("long_video_package_unverifiable", "原成片保存记录无法完整核对")
	}
	return longVideoExcludeRenderOutput(current, domain.String(render, "asset_id"), command, receipt.Changes)
}

func longVideoExcludeRenderOutput(current domain.Snapshot, assetID, commandID string, changes []domain.Change) (domain.Snapshot, error) {
	entityID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":entity")).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":take")).String()
	if assetID != uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":asset")).String() {
		return current, domain.E("long_video_package_unverifiable", "原成片与保存命令身份不同")
	}
	var entity, take domain.Row
	assetFound := false
	for _, change := range changes {
		switch {
		case change.ResourceType == "asset" && change.ResourceID == assetID && change.Before == nil:
			assetFound = domain.String(change.After, "id") == assetID
		case change.ResourceType == "entity" && change.ResourceID == entityID && change.Before == nil:
			entity = API(change.After)
		case change.ResourceType == "take" && change.ResourceID == takeID && change.Before == nil:
			take = API(change.After)
		}
	}
	if !assetFound || entity == nil || take == nil || domain.String(entity, "id") != entityID || domain.String(take, "id") != takeID || domain.String(take, "entityId") != entityID || domain.String(take, "assetId") != assetID || take["selected"] != false {
		return current, domain.E("long_video_package_unverifiable", "原成片保存记录缺少完整新素材对象")
	}
	without := func(rows []domain.Row, id string, original domain.Row) ([]domain.Row, error) {
		out := make([]domain.Row, 0, len(rows))
		found := false
		for _, row := range rows {
			if domain.String(row, "id") != id {
				out = append(out, row)
				continue
			}
			if found || !sameTextRevisionJSON(marshalJSON(row), marshalJSON(original)) {
				return nil, domain.E("long_video_package_changed", "导出后保存的成片素材已修改，请重新核对并导出")
			}
			found = true
		}
		if !found {
			return nil, domain.E("long_video_package_changed", "原成片素材对象已移除，请重新核对并导出")
		}
		return out, nil
	}
	var e error
	current.Entities, e = without(current.Entities, entityID, entity)
	if e != nil {
		return current, e
	}
	current.Takes, e = without(current.Takes, takeID, take)
	return current, e
}
