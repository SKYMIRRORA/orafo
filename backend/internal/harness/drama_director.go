package harness

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
)

func dramaDirectorTask(b DramaTaskBinding) bool {
	return b.RoleID == "director" && (b.TaskType == "shot.plan" || b.TaskType == "shot.revise")
}

func dramaDirectorReadSource(b DramaTaskBinding, receipts []json.RawMessage) (dramaBlockRead, error) {
	var source dramaBlockRead
	n := 0
	for _, r := range b.Resources {
		if r.InputRefID != "script-source" {
			continue
		}
		n++
		if r.Kind != "script" || r.Digest != dramaStoreDigest(r.Data) || json.Unmarshal(r.Data, &source) != nil || source.ScriptRefID != "script-source" || source.ScriptRevision != r.Revision || len(source.Blocks) == 0 {
			return source, invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "导演须固定可核对的原结构化剧本")
		}
	}
	if n != 1 {
		return source, invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "导演须有且只有一个固定原剧本")
	}
	wanted, covered := map[string]dramaScriptBlock{}, map[string]bool{}
	for _, block := range source.Blocks {
		if _, ok := wanted[block.BlockID]; ok {
			return source, invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "固定正文块身份重复")
		}
		wanted[block.BlockID] = block
	}
	for _, raw := range receipts {
		var read dramaBlockRead
		if json.Unmarshal(raw, &read) != nil {
			return source, invocationError("DRAMA_READ_RECEIPT_INVALID", "原实际读取回执无法核对")
		}
		if read.ScriptRefID != source.ScriptRefID || read.ScriptRevision != source.ScriptRevision || read.DocumentDigest != source.DocumentDigest {
			continue
		}
		actual := map[string]dramaScriptBlock{}
		for _, block := range read.Blocks {
			if _, ok := actual[block.BlockID]; ok {
				return source, invocationError("DRAMA_READ_RECEIPT_INVALID", "实际读取回执块身份重复")
			}
			actual[block.BlockID] = block
		}
		for _, id := range read.Coverage.CoveredIDs {
			expected, ok := wanted[id]
			if !ok || !reflect.DeepEqual(actual[id], expected) {
				return source, invocationError("DRAMA_READ_RECEIPT_INVALID", "实际读取正文与固定原稿不同")
			}
			covered[id] = true
		}
	}
	if len(covered) != len(wanted) {
		return source, invocationError("DRAMA_READ_COVERAGE_INCOMPLETE", "导演提交前须实际读完固定原剧本")
	}
	return source, nil
}

func dramaDirectorProposalTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, id, operation string, out any) error {
	var raw json.RawMessage
	var digest string
	err := tx.QueryRow(ctx, `SELECT payload,payload_digest FROM drama_agent_proposals WHERE id=$1 AND task_id=$2 AND generation=$3 AND input_digest=$4 AND operation_id=$5`, id, b.TaskID, b.Generation, b.InputDigest, operation).Scan(&raw, &digest)
	if err != nil {
		return err
	}
	if digest != dramaStoreDigest(raw) || json.Unmarshal(raw, out) != nil {
		return invocationError("DRAMA_DIRECTOR_PROPOSAL_INVALID", "原场面或覆盖工具提案摘要不符")
	}
	return nil
}

func dramaDirectorCapabilityReadTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding) error {
	var resource *DramaFrozenResource
	for i := range b.Resources {
		r := &b.Resources[i]
		if r.InputRefID == "director-capabilities" {
			if resource != nil {
				return invocationError("DRAMA_DIRECTOR_CAPABILITY_INVALID", "能力资料键重复")
			}
			resource = r
		}
	}
	if resource == nil || resource.Kind != "capabilities" || resource.ID != "director-text-planning-v1" || resource.Digest != dramaStoreDigest(resource.Data) {
		return invocationError("DRAMA_DIRECTOR_CAPABILITY_INVALID", "导演没有原任务固定能力资料")
	}
	if err := data.ValidateDramaDirectorCapabilities(resource.Data); err != nil {
		return err
	}
	var read bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.capabilities.read' AND status='succeeded' AND result=$4::jsonb)`, b.TaskID, b.Generation, b.InputDigest, resource.Data).Scan(&read); err != nil {
		return err
	}
	if !read {
		return invocationError("DRAMA_DIRECTOR_CAPABILITY_READ_REQUIRED", "须实际读取原任务能力回执，媒体执行仍不可用")
	}
	return nil
}

// Every local ref is resolved from the original proposal table under this
// task/generation/input. A plausible UUID or another task's report is not proof.
// The caller first validates the closed operation/result JSON schema.
func validateDramaDirectorEvidenceTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, operation string, payload json.RawMessage, receipts []json.RawMessage) error {
	if !dramaDirectorTask(b) {
		return invocationError("DRAMA_DIRECTOR_TASK_DENIED", "导演工具只属于已准入的镜头规划任务")
	}
	source, err := dramaDirectorReadSource(b, receipts)
	if err != nil {
		return err
	}
	if err = dramaDirectorCapabilityReadTx(ctx, tx, b); err != nil {
		return err
	}
	if err = validateDramaDirectorCandidateReadTx(ctx, tx, b); err != nil {
		return err
	}
	var scene data.DramaDirectorScene
	var coverage data.DramaDirectorCoverage
	var plan data.DramaDirectorShotPlan
	switch operation {
	case "drama.scene.design.propose":
		if err = json.Unmarshal(payload, &scene); err != nil {
			return err
		}
	case "drama.scene.coverage.propose":
		if err = json.Unmarshal(payload, &coverage); err != nil {
			return err
		}
		if err = dramaDirectorProposalTx(ctx, tx, b, coverage.SceneDesignRefID, "drama.scene.design.propose", &scene); err != nil {
			return err
		}
	case "drama.shots.plan.propose", "drama.role.result":
		if err = json.Unmarshal(payload, &plan); err != nil {
			return err
		}
		if err = dramaDirectorProposalTx(ctx, tx, b, plan.SceneDesignRefID, "drama.scene.design.propose", &scene); err != nil {
			return err
		}
		if err = dramaDirectorProposalTx(ctx, tx, b, plan.CoverageRefID, "drama.scene.coverage.propose", &coverage); err != nil {
			return err
		}
		if coverage.SceneDesignRefID != plan.SceneDesignRefID {
			return invocationError("DRAMA_DIRECTOR_PROPOSAL_INVALID", "最终镜头与覆盖没有引用同一真实场面")
		}
		if operation == "drama.role.result" {
			var stored bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND input_digest=$3 AND operation_id='drama.shots.plan.propose' AND payload_digest=$4 AND payload=$5::jsonb)`, b.TaskID, b.Generation, b.InputDigest, dramaStoreDigest(payload), payload).Scan(&stored); err != nil {
				return err
			}
			if !stored {
				return invocationError("DRAMA_DIRECTOR_PROPOSAL_REQUIRED", "最终结果须精确引用已保存镜头提案，不能在最终回复静默换稿")
			}
		}
	default:
		return invocationError("DRAMA_DIRECTOR_OPERATION_DENIED", "此操作不是本批导演文字规划工具")
	}
	sceneFound := false
	for _, block := range source.Blocks {
		if block.SceneID == scene.SceneID {
			sceneFound = true
		}
	}
	if scene.ScriptRefID != "script-source" || !sceneFound {
		return invocationError("DRAMA_DIRECTOR_SOURCE_INVALID", "场面必须对应已实际读取的原剧本场景")
	}
	if err = data.ValidateDramaDirectorScene(scene); err != nil {
		return err
	}
	if operation == "drama.scene.design.propose" {
		return nil
	}
	if err = data.ValidateDramaDirectorCoverage(scene, coverage); err != nil {
		return err
	}
	if operation == "drama.scene.coverage.propose" {
		return nil
	}
	return data.ValidateDramaDirectorPlan(scene, coverage, plan)
}
