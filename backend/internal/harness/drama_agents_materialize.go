package harness

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

type DramaScriptPatch struct {
	Op                      string             `json:"op"`
	BlockID                 string             `json:"blockId"`
	ExpectedContentRevision int64              `json:"expectedContentRevision"`
	NewBlocks               []dramaScriptBlock `json:"newBlocks"`
}

type DramaCandidateBaseSource struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}

type DramaScriptChange struct {
	Op             string   `json:"op"`
	BlockID        string   `json:"blockId"`
	ResultBlockIDs []string `json:"resultBlockIds"`
}

// This is a derived review projection. It cannot reconstruct a ScriptDocument:
// empty blocks, scenes, subject references and other canonical metadata are not
// present in the original model context. Adoption must compare the complete
// canonical source to BaseDocumentDigest and apply the original patches there.
type DramaMaterializedCandidate struct {
	ArtifactID         string                   `json:"artifactId"`
	TaskID             string                   `json:"taskId"`
	Generation         int                      `json:"generation"`
	RunID              string                   `json:"runId"`
	InputDigest        string                   `json:"inputDigest"`
	ArtifactDigest     string                   `json:"artifactDigest"`
	Mode               string                   `json:"mode"`
	BaseRefID          string                   `json:"baseRefId"`
	BaseSource         DramaCandidateBaseSource `json:"baseSource"`
	BaseDocumentDigest string                   `json:"baseDocumentDigest"`
	ContentDigest      string                   `json:"contentDigest"`
	Payload            json.RawMessage          `json:"payload"`
	Patches            []DramaScriptPatch       `json:"patches"`
	Changes            []DramaScriptChange      `json:"changes"`
	BaseView           dramaBlockRead           `json:"baseView"`
	View               dramaBlockRead           `json:"view"`
}

type dramaScriptCandidatePayload struct {
	BaseRefID string             `json:"baseRefId"`
	Mode      string             `json:"mode"`
	Blocks    []dramaScriptBlock `json:"blocks"`
	Patches   []DramaScriptPatch `json:"patches"`
}

func dramaCandidateBase(b DramaTaskBinding, ref string) (DramaFrozenResource, dramaBlockRead, error) {
	var source DramaFrozenResource
	count := 0
	for _, r := range b.Resources {
		if r.InputRefID == ref {
			source = r
			count++
		}
	}
	var view dramaBlockRead
	if count != 1 || (source.Kind != "script" && source.Kind != "entity" && source.Kind != "script_document") || source.Digest != dramaStoreDigest(source.Data) || json.Unmarshal(source.Data, &view) != nil || view.ScriptRevision != source.Revision || !domain.ValidSHA256(view.DocumentDigest) || len(view.Blocks) == 0 || len(view.Blocks) > 200 || !view.Coverage.Complete || len(view.Coverage.OmittedIDs) != 0 || view.NextCursor != nil {
		return source, view, invocationError("DRAMA_PATCH_BASE_INVALID", "缺少原代次完整冻结基稿，不能从当前稿或其他候选重建")
	}
	if err := drama.ValidateResult("drama.script.revision.read", source.Data); err != nil {
		return source, view, err
	}
	seen := map[string]bool{}
	for _, block := range view.Blocks {
		if seen[block.BlockID] {
			return source, view, invocationError("DRAMA_BLOCK_ID_CONFLICT", "冻结基稿块编号重复")
		}
		seen[block.BlockID] = true
	}
	covered := map[string]bool{}
	for _, id := range view.Coverage.CoveredIDs {
		if !seen[id] || covered[id] {
			return source, view, invocationError("DRAMA_PATCH_BASE_INVALID", "冻结基稿读取范围与原块身份不符")
		}
		covered[id] = true
	}
	if len(covered) != len(seen) {
		return source, view, invocationError("DRAMA_PATCH_BASE_INVALID", "冻结基稿缺少完整块范围")
	}
	return source, view, nil
}

// Patches target only the frozen base. Their list order cannot make a newly
// inserted block become a later target, or let one operation consume another's
// output. Result order is the original base order plus each explicit newBlocks.
func materializeDramaScript(b DramaTaskBinding, raw json.RawMessage) (DramaFrozenResource, dramaBlockRead, []dramaScriptBlock, []DramaScriptChange, error) {
	var p dramaScriptCandidatePayload
	if json.Unmarshal(raw, &p) != nil {
		return DramaFrozenResource{}, dramaBlockRead{}, nil, nil, invocationError("DRAMA_PROPOSAL_INVALID", "正文提案无法读取")
	}
	source, base, err := dramaCandidateBase(b, p.BaseRefID)
	if err != nil {
		return source, base, nil, nil, err
	}
	if b.RoleID != "episode_writer" || (b.TaskType == "episode.draft" && p.Mode != "create") || (b.TaskType == "episode.revise" && p.Mode != "patch") || (b.TaskType != "episode.draft" && b.TaskType != "episode.revise") {
		return source, base, nil, nil, invocationError("DRAMA_TASK_PAYLOAD_MISMATCH", "原编剧任务与正文提案模式不符")
	}
	changes := []DramaScriptChange{}
	result := []dramaScriptBlock{}
	baseIDs := map[string]bool{}
	for _, block := range base.Blocks {
		baseIDs[block.BlockID] = true
	}
	if p.Mode == "create" {
		if len(p.Patches) != 0 {
			return source, base, nil, nil, invocationError("DRAMA_TASK_PAYLOAD_MISMATCH", "完整候选不能同时携带局部补丁")
		}
		result = append(result, p.Blocks...)
	} else {
		if len(p.Blocks) != 0 || len(p.Patches) == 0 || len(p.Patches) > 200 {
			return source, base, nil, nil, invocationError("DRAMA_PATCH_SCOPE_INVALID", "局部修订必须仅含非空有界补丁")
		}
		byID := map[string]DramaScriptPatch{}
		for _, patch := range p.Patches {
			_, duplicate := byID[patch.BlockID]
			if !baseIDs[patch.BlockID] || duplicate || patch.ExpectedContentRevision != base.ScriptRevision || (patch.Op != "replace_block" && patch.Op != "insert_after" && patch.Op != "retire_block") || (patch.Op == "retire_block" && len(patch.NewBlocks) != 0) || (patch.Op != "retire_block" && len(patch.NewBlocks) == 0) || len(patch.NewBlocks) > 200 {
				return source, base, nil, nil, invocationError("DRAMA_PATCH_SCOPE_INVALID", "补丁目标、修订、操作或新增块与原冻结基稿不符")
			}
			for _, block := range patch.NewBlocks {
				if baseIDs[block.BlockID] && !(patch.Op == "replace_block" && block.BlockID == patch.BlockID) {
					return source, base, nil, nil, invocationError("DRAMA_BLOCK_ID_CONFLICT", "新增或替换块不能借用其他原块身份")
				}
			}
			byID[patch.BlockID] = patch
		}
		for _, block := range base.Blocks {
			patch, changed := byID[block.BlockID]
			if !changed {
				result = append(result, block)
				continue
			}
			if patch.Op == "insert_after" {
				result = append(result, block)
			}
			result = append(result, patch.NewBlocks...)
			ids := []string{}
			for _, added := range patch.NewBlocks {
				ids = append(ids, added.BlockID)
			}
			changes = append(changes, DramaScriptChange{Op: patch.Op, BlockID: patch.BlockID, ResultBlockIDs: ids})
		}
	}
	if len(result) < 1 || len(result) > 200 {
		return source, base, nil, nil, invocationError("DRAMA_CANDIDATE_RANGE_UNSUPPORTED", "回套全文须为一至二百块，不能裁短后声称完整")
	}
	seen := map[string]bool{}
	for _, block := range result {
		if seen[block.BlockID] {
			return source, base, nil, nil, invocationError("DRAMA_BLOCK_ID_CONFLICT", "回套结果块编号重复")
		}
		seen[block.BlockID] = true
	}
	return source, base, result, changes, nil
}

// Called by the existing writer evidence validator. Reading a different source
// with equal block IDs/revisions cannot authorize a patch of this chosen base.
func validateDramaWriterPatch(b DramaTaskBinding, payload json.RawMessage, receipts []json.RawMessage) error {
	_, base, _, _, err := materializeDramaScript(b, payload)
	if err != nil {
		return err
	}
	var p dramaScriptCandidatePayload
	_ = json.Unmarshal(payload, &p)
	covered := map[string]bool{}
	for _, raw := range receipts {
		var read dramaBlockRead
		if json.Unmarshal(raw, &read) == nil && read.ScriptRefID == base.ScriptRefID && read.ScriptRevision == base.ScriptRevision && read.DocumentDigest == base.DocumentDigest {
			for _, id := range read.Coverage.CoveredIDs {
				covered[id] = true
			}
		}
	}
	for _, patch := range p.Patches {
		if !covered[patch.BlockID] {
			return invocationError("DRAMA_PATCH_SCOPE_INVALID", "补丁目标缺少所选冻结基稿的真实读取回执")
		}
	}
	return nil
}

func materializeDramaCandidate(b DramaTaskBinding, artifactID, runID string, report json.RawMessage) (DramaMaterializedCandidate, error) {
	out := DramaMaterializedCandidate{}
	if err := drama.ValidatePayload(b.TaskType, report); err != nil {
		return out, err
	}
	var envelope drama.RoleResult
	if err := json.Unmarshal(report, &envelope); err != nil {
		return out, err
	}
	if envelope.InputDigest != b.InputDigest {
		return out, invocationError("DRAMA_INPUT_DIGEST_MISMATCH", "原候选与生成它的固定输入不符")
	}
	source, base, blocks, changes, err := materializeDramaScript(b, envelope.Payload)
	if err != nil {
		return out, err
	}
	var payload dramaScriptCandidatePayload
	_ = json.Unmarshal(envelope.Payload, &payload)
	ids, scenes := []string{}, []string{}
	seenScenes := map[string]bool{}
	for _, block := range blocks {
		ids = append(ids, block.BlockID)
		if !seenScenes[block.SceneID] {
			scenes = append(scenes, block.SceneID)
			seenScenes[block.SceneID] = true
		}
	}
	digest := dramaStoreDigest(report)
	view := dramaBlockRead{ScriptRefID: "candidate-script", ScriptRevision: int64(b.Generation), DocumentDigest: digest, Blocks: blocks, SceneIDs: scenes, Coverage: dramaReadCoverage{ReadReceiptID: "candidate-read", Complete: true, CoveredIDs: ids, OmittedIDs: []string{}}}
	if err = drama.ValidateResult("drama.script.revision.read", marshal(view)); err != nil {
		return out, err
	}
	out = DramaMaterializedCandidate{ArtifactID: artifactID, TaskID: b.TaskID, Generation: b.Generation, RunID: runID, InputDigest: b.InputDigest, ArtifactDigest: digest, Mode: payload.Mode, BaseRefID: payload.BaseRefID, BaseSource: DramaCandidateBaseSource{Kind: source.Kind, ID: source.ID, Revision: source.Revision, Digest: source.Digest}, BaseDocumentDigest: base.DocumentDigest, ContentDigest: dramaStoreDigest(blocks), Payload: append(json.RawMessage(nil), envelope.Payload...), Patches: payload.Patches, Changes: changes, BaseView: base, View: view}
	if out.Patches == nil {
		out.Patches = []DramaScriptPatch{}
	}
	return out, nil
}

// The caller owns the plan lock, author authority and current-generation policy.
// Every input here comes from the artifact's original immutable generation,
// never the new review's currently visible source or client-supplied text.
func (r *Repository) MaterializeDramaCandidateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, artifactID string) (DramaMaterializedCandidate, error) {
	var report, rawBinding []byte
	var taskID, runID string
	var generation int
	err := tx.QueryRow(ctx, `SELECT a.task_id,a.generation,a.run_id,a.report,b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN production_task_runs g ON g.task_id=a.task_id AND g.generation=a.generation AND g.run_id=a.run_id JOIN drama_agent_task_bindings b ON b.task_id=a.task_id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2 AND a.kind='drama.role.result' AND a.contract_passed AND a.disposition IN('delivered','accepted')`, artifactID, p.ID).Scan(&taskID, &generation, &runID, &report, &rawBinding)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return DramaMaterializedCandidate{}, err
		}
		return DramaMaterializedCandidate{}, invocationError("DRAMA_CANDIDATE_UNAVAILABLE", "候选缺少同计划原任务、原代次或冻结输入")
	}
	var binding DramaTaskBinding
	if err = json.Unmarshal(rawBinding, &binding); err != nil {
		return DramaMaterializedCandidate{}, err
	}
	if binding.TaskID != taskID || binding.Generation != generation {
		return DramaMaterializedCandidate{}, invocationError("DRAMA_BINDING_INVALID", "候选与原代次绑定不符")
	}
	return materializeDramaCandidate(binding, artifactID, runID, report)
}

// A recheck must address a finding actually carried by this reworked writer
// generation, whose independent original report reviewed the same writer task.
func validateDramaRecheckFindingSet(writer DramaTaskBinding, ids []string) error {
	bound := map[string]bool{}
	for _, resource := range writer.Resources {
		if resource.Kind == "drama_finding" {
			if bound[resource.ID] {
				return invocationError("DRAMA_RECHECK_FINDING_INVALID", "原返工问题身份重复")
			}
			bound[resource.ID] = true
		}
	}
	if len(bound) == 0 || len(ids) != len(bound) {
		return invocationError("DRAMA_RECHECK_FINDING_INVALID", "本批独立复验须一次覆盖原返工候选的完整问题集")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !bound[id] || seen[id] {
			return invocationError("DRAMA_RECHECK_FINDING_INVALID", "复验必须保持原返工候选完整且唯一的问题集")
		}
		seen[id] = true
	}
	return nil
}

func (r *Repository) dramaRecheckResourcesTx(ctx context.Context, tx pgx.Tx, planID string, candidate DramaMaterializedCandidate, ids []string) ([]DramaFrozenResource, error) {
	out := []DramaFrozenResource{}
	seen := map[string]bool{}
	var rawBinding []byte
	if err := tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, candidate.TaskID, candidate.Generation).Scan(&rawBinding); err != nil {
		return nil, err
	}
	var writer DramaTaskBinding
	if err := json.Unmarshal(rawBinding, &writer); err != nil {
		return nil, err
	}
	if err := validateDramaRecheckFindingSet(writer, ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if seen[id] {
			return nil, invocationError("DRAMA_RECHECK_FINDING_INVALID", "复验问题身份重复")
		}
		seen[id] = true
		var raw, reviewerRaw []byte
		var sourceTask, sourcePlan, sourceArtifact string
		var sourceGeneration int
		var closed bool
		err := tx.QueryRow(ctx, `SELECT f.finding,f.task_id,f.generation,t.plan_id,f.artifact_id,b.binding,EXISTS(SELECT 1 FROM drama_agent_finding_reviews WHERE finding_id=f.id) FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id JOIN drama_agent_task_bindings b ON b.task_id=f.task_id AND b.generation=f.generation WHERE f.id=$1`, id).Scan(&raw, &sourceTask, &sourceGeneration, &sourcePlan, &sourceArtifact, &reviewerRaw, &closed)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err != nil || sourcePlan != planID || sourceTask == candidate.TaskID || closed || !dramaFindResource(writer, "drama_finding", id, dramaStoreDigest(json.RawMessage(raw))) {
			return nil, invocationError("DRAMA_RECHECK_FINDING_INVALID", "复验问题未随原返工代次冻结、已有决定或不属于同计划独立审阅")
		}
		var reviewer DramaTaskBinding
		if err = json.Unmarshal(reviewerRaw, &reviewer); err != nil {
			return nil, err
		}
		if reviewer.RoleID != "script_reviewer" || reviewer.TaskID != sourceTask || reviewer.Generation != sourceGeneration {
			return nil, invocationError("DRAMA_RECHECK_FINDING_INVALID", "问题来源不是原独立审校任务")
		}
		matched := false
		for _, resource := range reviewer.Resources {
			if resource.Kind != "production_artifact" {
				continue
			}
			var originalRun string
			var originalGeneration int
			err = tx.QueryRow(ctx, `SELECT run_id,generation FROM production_artifacts WHERE id=$1 AND task_id=$2 AND generation<$3 AND contract_passed`, resource.ID, candidate.TaskID, candidate.Generation).Scan(&originalRun, &originalGeneration)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			ok, err := dramaReviewTargetsTx(ctx, tx, reviewer, sourceArtifact, ProductionTask{ID: candidate.TaskID, Generation: originalGeneration, RunID: originalRun})
			if err != nil {
				return nil, err
			}
			if ok {
				matched = true
				break
			}
		}
		if !matched {
			return nil, invocationError("DRAMA_RECHECK_SUBJECT_MISMATCH", "原问题实际审阅对象未覆盖本次返工的原编剧任务")
		}
		out = append(out, DramaFrozenResource{InputRefID: "finding-" + id, Kind: "drama_finding", ID: id, Revision: 1, Digest: dramaStoreDigest(json.RawMessage(raw)), Data: raw})
	}
	return out, nil
}
