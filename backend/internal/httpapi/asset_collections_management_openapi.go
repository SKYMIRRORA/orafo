package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerAssetCollectionManagementOpenAPI(paths, schemas domain.Row) {
	schemas["AssetCollectionUndoPreview"] = briefTypeSchema(reflect.TypeOf(domain.AssetCollectionUndoPreview{}))
	params := []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/collections/{collectionID}/history"] = domain.Row{"get": domain.Row{
		"summary":    "Read paged v2 asset collection management and membership-batch history in one consistent snapshot; v1 and cross-branch identities rejected",
		"parameters": append(append([]domain.Row{}, params...), domain.Row{"name": "cursor", "in": "query", "schema": StringSchema()}),
		"responses":  domain.Row{"200": domain.Row{"description": "Current collection, up to50 scoped changes with original command, actor, revision, source and undoneBy; opaque nextCursor. Membership batches keep their separate precise undo contract."}, "400": domain.Row{"description": "Invalid cursor or v1 collection identity"}, "403": domain.Row{"description": "Current project read authority unavailable"}, "404": domain.Row{"description": "Collection not visible in requested project/branch"}},
	}}
	paths["/projects/{projectID}/collections/{collectionID}/undo-preview"] = domain.Row{"get": domain.Row{
		"summary":    "Read-only v2 management inverse proposal; current revision must still equal original post-command revision. Includes same-value ABA conflict. Execute rechecks digest and current state under the aggregate lock.",
		"parameters": append(append([]domain.Row{}, params...), domain.Row{"name": "commandId", "in": "query", "required": true, "schema": UUIDSchema()}),
		"responses":  domain.Row{"200": domain.Row{"description": "A proposal or explicit conflict; reading does not grant write authority to viewers or archived projects", "content": domain.Row{"application/json": domain.Row{"schema": ref("AssetCollectionUndoPreview")}}}, "403": domain.Row{"description": "Current project read authority unavailable"}, "404": domain.Row{"description": "Original scoped command not confirmed; no retry write"}},
	}}
}
