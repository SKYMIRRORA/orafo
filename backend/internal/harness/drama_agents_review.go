package harness

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Resolution is an independent recheck decision about a fixed candidate, never
// a writer operation or a permission to adopt prose.
func validateDramaRecheckResolution(b DramaTaskBinding, payload json.RawMessage, receipts []json.RawMessage) error {
	var v struct {
		ReviewedRefID string            `json:"reviewedRefId"`
		Resolved      []string          `json:"resolvedFindingIds"`
		Unresolved    []string          `json:"unresolved"`
		Findings      []json.RawMessage `json:"findings"`
		Criteria      []struct {
			Outcome string `json:"outcome"`
		} `json:"criteria"`
		ReviewScope struct {
			BlockIDs []string `json:"blockIds"`
		} `json:"reviewScope"`
		Coverage struct {
			ReadReceiptIDs []string `json:"readReceiptIds"`
			OmittedTargets []string `json:"omittedTargets"`
		} `json:"coverage"`
	}
	if json.Unmarshal(payload, &v) != nil || b.RoleID != "script_reviewer" || b.TaskType != "script.recheck" {
		return invocationError("DRAMA_REVIEW_RESOLUTION_REQUIRED", "仅独立复验任务可以处置明确冻结的问题")
	}
	if len(v.Resolved) == 0 {
		return nil
	}
	if len(v.Unresolved) > 0 || len(v.Coverage.OmittedTargets) > 0 || len(v.Findings) > 0 || len(v.Criteria) == 0 {
		return invocationError("DRAMA_RECHECK_INCOMPLETE", "复验仍有缺口或新问题，不能关闭原问题")
	}
	for _, c := range v.Criteria {
		if c.Outcome != "supported" {
			return invocationError("DRAMA_RECHECK_INCOMPLETE", "复验准则尚未得到正文证据支持")
		}
	}
	bound := map[string]bool{}
	var subject DramaFrozenResource
	for _, r := range b.Resources {
		if r.Kind == "drama_finding" {
			bound[r.ID] = true
		}
		if r.InputRefID == v.ReviewedRefID {
			subject = r
		}
	}
	if subject.Kind == "production_artifact" {
		for _, r := range b.Resources {
			if r.Kind == "candidate_script" && r.ID == subject.ID {
				subject = r
				break
			}
		}
	}
	var view dramaBlockRead
	if subject.Kind != "candidate_script" || json.Unmarshal(subject.Data, &view) != nil || len(view.Blocks) == 0 {
		return invocationError("DRAMA_RECHECK_CANDIDATE_REQUIRED", "复验必须实际审阅原返工候选")
	}
	seen := map[string]bool{}
	for _, id := range v.Resolved {
		if !bound[id] || seen[id] {
			return invocationError("DRAMA_REVIEW_FINDING_UNBOUND", "复验不能处置未冻结或重复的问题")
		}
		seen[id] = true
	}
	if len(seen) != len(bound) {
		return invocationError("DRAMA_RECHECK_INCOMPLETE", "本批独立复验须一次覆盖全部原返工问题；未关闭任何问题")
	}
	// Full candidate coverage must be attested by the receipts cited in this
	// report, rather than borrowing a read of the baseline with the same IDs.
	cited := map[string]bool{}
	covered := map[string]bool{}
	scope := map[string]bool{}
	for _, id := range v.Coverage.ReadReceiptIDs {
		cited[id] = true
	}
	for _, id := range v.ReviewScope.BlockIDs {
		if scope[id] {
			return invocationError("DRAMA_RECHECK_INCOMPLETE", "复验正文范围重复")
		}
		scope[id] = true
	}
	for _, raw := range receipts {
		var r dramaBlockRead
		if json.Unmarshal(raw, &r) == nil && cited[r.Coverage.ReadReceiptID] && r.ScriptRefID == view.ScriptRefID && r.ScriptRevision == view.ScriptRevision && r.DocumentDigest == view.DocumentDigest {
			for _, id := range r.Coverage.CoveredIDs {
				covered[id] = true
			}
		}
	}
	if len(scope) != len(view.Blocks) {
		return invocationError("DRAMA_RECHECK_INCOMPLETE", "复验范围必须覆盖完整候选")
	}
	for _, block := range view.Blocks {
		if !covered[block.BlockID] || !scope[block.BlockID] {
			return invocationError("DRAMA_RECHECK_INCOMPLETE", "复验缺少本候选的实际读取与范围覆盖")
		}
	}
	return nil
}

func (r *Repository) validateDramaResolutionTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, artifactID string, result json.RawMessage) error {
	var report struct {
		InputDigest string          `json:"inputDigest"`
		Payload     json.RawMessage `json:"payload"`
	}
	if json.Unmarshal(result, &report) != nil || report.InputDigest != b.InputDigest {
		return invocationError("DRAMA_RECHECK_STALE", "复验结果输入身份不同")
	}
	receipts, err := r.DramaReadReceiptsTx(ctx, tx, b)
	if err != nil {
		return err
	}
	if isProfessionalTask(b.TaskType) {
		err = validateProfessionalEvidence(b, report.Payload, receipts)
	} else {
		err = validateDramaEvidence(b, report.Payload, receipts)
	}
	if err != nil {
		return err
	}
	var proposal []byte
	if err = tx.QueryRow(ctx, `SELECT payload FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND operation_id='drama.role.result'`, b.TaskID, b.Generation).Scan(&proposal); err != nil {
		return err
	}
	if !dramaJSONEqual(proposal, result) {
		return invocationError("DRAMA_RECHECK_STALE", "复验结果不是原运行持久化的最终回复")
	}
	var planID string
	if err = tx.QueryRow(ctx, `SELECT t.plan_id FROM production_tasks t JOIN production_task_runs g ON g.task_id=t.id AND g.generation=t.generation JOIN runtime_runs r ON r.id=g.run_id WHERE t.id=$1 AND t.generation=$2 AND t.run_id=g.run_id AND t.control='' AND r.state='succeeded'`, b.TaskID, b.Generation).Scan(&planID); err != nil {
		return err
	}
	// Findings are scoped to this original plan. The candidate may legitimately
	// replace or retire their old anchors; ancestry is frozen at admission.
	for _, resource := range b.Resources {
		if resource.Kind != "drama_finding" {
			continue
		}
		var raw []byte
		var owner, sourcePlan string
		var resolved bool
		err = tx.QueryRow(ctx, `SELECT f.finding,f.task_id,t.plan_id,EXISTS(SELECT 1 FROM drama_agent_finding_reviews v WHERE v.finding_id=f.id AND NOT(v.reviewer_task_id=$2 AND v.reviewer_generation=$3)) FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id WHERE f.id=$1 FOR UPDATE OF f`, resource.ID, b.TaskID, b.Generation).Scan(&raw, &owner, &sourcePlan, &resolved)
		if err != nil {
			return err
		}
		if owner == b.TaskID || sourcePlan != planID || resolved || dramaHash(json.RawMessage(raw)) != resource.Digest {
			return invocationError("DRAMA_RECHECK_STALE", fmt.Sprintf("原问题%s已变化或被其他复验处置", resource.ID))
		}
	}
	_ = artifactID
	return nil
}
