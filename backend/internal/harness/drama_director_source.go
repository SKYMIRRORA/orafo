package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Director planning must be able to return to the original structured script.
// The writer's raw-entity compatibility view is not a director source. This
// check runs before a new prepare/admission, never while reconciling an already
// dispatched attempt or replacing its immutable input.
func validateDramaDirectorSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, resources []DramaFrozenResource) error {
	var id, entityType string
	var revision int64
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `SELECT d.id::text,d.revision,d.document,e.type FROM script_documents d JOIN creative_entities e ON e.id=d.entity_id WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4 AND d.workspace_id=e.workspace_id AND d.project_id=e.project_id AND d.branch_id=e.branch_id FOR SHARE OF d,e`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&id, &revision, &raw, &entityType)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && entityType != "script" {
		return invocationError("DRAMA_DIRECTOR_SOURCE_REQUIRED", "请先在原剧本建立含真实场次与正文的结构化稿，再准备导演规划")
	}
	if err != nil {
		return err
	}
	var doc domain.ScriptDocument
	if json.Unmarshal(raw, &doc) != nil || domain.ValidateScript(doc) != nil {
		return invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "原结构化剧本的场次、正文或身份无法核对")
	}
	var source *DramaFrozenResource
	for i := range resources {
		if resources[i].InputRefID == "script-source" {
			if source != nil {
				return invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "导演原剧本资源身份重复")
			}
			source = &resources[i]
		}
	}
	var view dramaBlockRead
	if source == nil || source.Kind != "script" || source.ID != id || source.Revision != revision || source.Digest != dramaStoreDigest(source.Data) || json.Unmarshal(source.Data, &view) != nil || view.ScriptRefID != "script-source" || view.ScriptRevision != revision || view.DocumentDigest != textRevisionHash(raw) {
		return invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "导演固定来源与当前完整结构化稿的身份、修订或摘要不符")
	}
	registered := map[string]bool{}
	scenes := []string{}
	for _, scene := range doc.Scenes {
		registered[scene.ID] = true
		scenes = append(scenes, scene.ID)
	}
	blocks := []dramaScriptBlock{}
	hasBody := false
	for _, block := range doc.Blocks {
		if strings.TrimSpace(block.Text) == "" {
			continue
		}
		if !registered[block.SceneID] {
			return invocationError("DRAMA_DIRECTOR_SOURCE_REQUIRED", "导演正文须归属于真实场次，未分场占位不能作为原场景")
		}
		kind := block.Kind
		if !strings.Contains("|heading|action|character|dialogue|parenthetical|transition|section|synopsis|note|", "|"+kind+"|") {
			kind = "note"
		}
		var speaker *string
		if block.SpeakerEntityID != "" {
			value := block.SpeakerEntityID
			speaker = &value
		}
		blocks = append(blocks, dramaScriptBlock{BlockID: block.ID, Kind: kind, SceneID: block.SceneID, SpeakerID: speaker, Text: block.Text})
		if block.Kind != "scene" {
			hasBody = true
		}
	}
	if !hasBody || !reflect.DeepEqual(view.Blocks, blocks) || !reflect.DeepEqual(view.SceneIDs, scenes) {
		return invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "导演须固定真实场次的完整正文，不能只凭场次标题或替换后的读取视图开跑")
	}
	return nil
}
