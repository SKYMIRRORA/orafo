package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/drama"
)

type DramaReworkCommand struct {
	CommandID            string   `json:"commandId"`
	TargetTaskID         string   `json:"targetTaskId"`
	Generation           int      `json:"generation"`
	ExpectedPlanRevision int64    `json:"expectedPlanRevision"`
	ExpectedTaskRevision int64    `json:"expectedTaskRevision"`
	InputDigest          string   `json:"inputDigest"`
	FindingIDs           []string `json:"findingIds"`
	Reason               string   `json:"reason"`
}
type DramaReworkReceipt struct {
	WritingPlan       *data.DramaWritingPlanPin `json:"writingPlan,omitempty"`
	ID                string                    `json:"id"`
	TargetTaskID      string                    `json:"targetTaskId"`
	Generation        int                       `json:"generation"`
	InputDigest       string                    `json:"inputDigest"`
	TargetTaskType    string                    `json:"targetTaskType"`
	FindingIDs        []string                  `json:"findingIds"`
	RetainTaskIDs     []string                  `json:"retainTaskIds"`
	InvalidateTaskIDs []string                  `json:"invalidateTaskIds"`
	RequiresAdmission bool                      `json:"requiresAdmission"`
	Reason            string                    `json:"reason"`
}

type dramaStoredFinding struct {
	FindingID      string   `json:"findingId"`
	Code           string   `json:"code"`
	Classification string   `json:"classification"`
	Severity       string   `json:"severity"`
	AnchorIDs      []string `json:"anchorIds"`
	EvidenceIDs    []string `json:"evidenceIds"`
	ExpectedChange string   `json:"expectedChange"`
	OwnerTaskType  string   `json:"ownerTaskType"`
	RecheckRule    string   `json:"recheckRule"`
}

// RecordDramaFindingsTx only accepts the already validated final reviewer report.
// It appends findings/rechecks; neither a writer nor a review changes canon.
func (r *Repository) RecordDramaFindingsTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, artifactID string, result json.RawMessage) ([]string, error) {
	ids := []string{}
	if b.TaskType == professionalReviewerTask {
		return r.recordProfessionalFindingsTx(ctx, tx, b, artifactID, result)
	}
	if b.RoleID != "script_reviewer" || (b.TaskType != "script.audit" && b.TaskType != "script.recheck") {
		return ids, nil
	}
	var envelope struct {
		Payload struct {
			Findings      []dramaStoredFinding `json:"findings"`
			Resolved      []string             `json:"resolvedFindingIds"`
			ReviewedRefID string               `json:"reviewedRefId"`
			Coverage      json.RawMessage      `json:"coverage"`
		} `json:"payload"`
	}
	if e := json.Unmarshal(result, &envelope); e != nil {
		return nil, e
	}
	if len(envelope.Payload.Resolved) > 0 {
		if e := r.validateDramaResolutionTx(ctx, tx, b, artifactID, result); e != nil {
			return nil, e
		}
	}
	for _, finding := range envelope.Payload.Findings {
		if finding.FindingID == "" || finding.Code == "" || finding.RecheckRule == "" || len(finding.AnchorIDs) == 0 {
			return nil, dramaStoreError("DRAMA_FINDING_INVALID", "问题必须有稳定身份、定位和复验条件")
		}
		id := dramaStoreID("finding", b.TaskID, fmt.Sprint(b.Generation), finding.FindingID)
		digest := dramaStoreDigest(finding)
		var old string
		e := tx.QueryRow(ctx, `SELECT finding_digest FROM drama_agent_findings WHERE id=$1`, id).Scan(&old)
		if e == nil {
			if old != digest {
				return nil, dramaStoreError("DRAMA_IDEMPOTENCY_CONFLICT", "同一问题身份不能改写旧判断")
			}
			ids = append(ids, id)
			continue
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO drama_agent_findings(id,task_id,generation,artifact_id,local_id,finding,finding_digest) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, b.TaskID, b.Generation, artifactID, finding.FindingID, marshal(finding), digest)
		if e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	for _, findingID := range envelope.Payload.Resolved {
		var sourceTask string
		if e := tx.QueryRow(ctx, `SELECT task_id FROM drama_agent_findings WHERE id=$1`, findingID).Scan(&sourceTask); e != nil {
			return nil, e
		}
		if sourceTask == b.TaskID {
			return nil, dramaStoreError("DRAMA_REVIEW_SELF_ACCEPTANCE", "作者任务不能签自己的语义复验")
		}
		// The original finding must be an explicit fixed diagnostic resource.
		bound := false
		for _, resource := range b.Resources {
			if resource.Kind == "drama_finding" && resource.ID == findingID {
				bound = true
			}
		}
		if !bound {
			return nil, dramaStoreError("DRAMA_REVIEW_FINDING_UNBOUND", "复验只接受本任务明确冻结的问题")
		}
		decision := map[string]any{"disposition": "resolved", "findingId": findingID, "reviewedInputDigest": b.InputDigest, "reviewedRefId": envelope.Payload.ReviewedRefID, "coverage": envelope.Payload.Coverage, "sourceArtifactId": artifactID, "quality": "professional_suggestion_not_user_adoption"}
		_, e := tx.Exec(ctx, `INSERT INTO drama_agent_finding_reviews(id,finding_id,reviewer_task_id,reviewer_generation,artifact_id,decision) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, dramaStoreID("review", findingID, b.TaskID, fmt.Sprint(b.Generation)), findingID, b.TaskID, b.Generation, artifactID, marshal(decision))
		if e != nil {
			return nil, e
		}
	}
	return ids, nil
}

func (r *Repository) PrepareDramaRework(ctx context.Context, scope Scope, in DramaReworkCommand) (DramaReworkReceipt, error) {
	out := DramaReworkReceipt{}
	if !dramaNonempty(in.FindingIDs) || len(in.FindingIDs) > 200 || in.Reason == "" {
		return out, dramaStoreError("DRAMA_REWORK_FINDINGS_REQUIRED", "返工必须指明真实问题和原因")
	}
	task, e := r.ProductionTask(ctx, in.TargetTaskID)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, task.PlanID)
	if e != nil {
		return out, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != "drama-agents-v1" || !dramaScopeMatches(p.Scope, scope) {
		return out, dramaStoreError("DRAMA_SCOPE_DENIED", "返工只限原作者和当前制作范围")
	}
	if e = productionAuthority(ctx, tx, p.Scope, scope.ActorID, true); e != nil {
		return out, e
	}
	if raw, replay, err := dramaCommandReplayTx(ctx, tx, p, in.CommandID, "rework.prepare", in); err != nil {
		return out, err
	} else if replay {
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	if p.Control != "" || p.Revision != in.ExpectedPlanRevision {
		return out, dramaStoreError("DRAMA_PLAN_CONFLICT", "计划已变化")
	}
	task, e = scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, in.TargetTaskID, p.ID))
	if e != nil {
		return out, e
	}
	if task.Revision != in.ExpectedTaskRevision || task.Generation != in.Generation || task.Control != "" {
		return out, dramaStoreError("DRAMA_TASK_CONFLICT", "返工目标代次或控制状态已变化")
	}
	var rawBinding []byte
	var target DramaTaskBinding
	if e = tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task.ID, task.Generation).Scan(&rawBinding); e != nil {
		return out, e
	}
	if e = json.Unmarshal(rawBinding, &target); e != nil {
		return out, e
	}
	if target.InputDigest != in.InputDigest {
		return out, dramaStoreError("DRAMA_CONTEXT_STALE", "返工基线输入不匹配")
	}
	targetType := ""
	seen := map[string]bool{}
	for _, id := range in.FindingIDs {
		if seen[id] {
			return out, dramaStoreError("DRAMA_REWORK_DUPLICATE_FINDING", "返工问题重复")
		}
		seen[id] = true
		var raw []byte
		var sourceTask, sourcePlan, sourceArtifact string
		var sourceGeneration int
		e = tx.QueryRow(ctx, `SELECT f.finding,f.task_id,f.generation,t.plan_id,f.artifact_id FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id WHERE f.id=$1`, id).Scan(&raw, &sourceTask, &sourceGeneration, &sourcePlan, &sourceArtifact)
		if e != nil {
			return out, e
		}
		if sourcePlan != p.ID {
			return out, dramaStoreError("DRAMA_SCOPE_DENIED", "返工问题不属于本计划")
		}
		var finding dramaStoredFinding
		if e = json.Unmarshal(raw, &finding); e != nil {
			return out, e
		}
		var resolved bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_finding_reviews WHERE finding_id=$1)`, id).Scan(&resolved); e != nil {
			return out, e
		}
		if resolved {
			return out, dramaStoreError("DRAMA_FINDING_ALREADY_RECHECKED", "该问题已有复验决定，不能沿旧问题再开一轮")
		}
		if sourceTask == task.ID && finding.Classification != "structural" {
			return out, dramaStoreError("DRAMA_REVIEW_SELF_ACCEPTANCE", "语义返工需独立审阅问题")
		}
		to, ok := drama.ReworkTarget(target.RoleID, finding.Code)
		if target.TaskType == professionalWriterTask && finding.Code == professionalFindingCode && finding.OwnerTaskType == professionalWriterTask {
			to, ok = professionalWriterTask, true
		} else if isProfessionalTask(target.TaskType) {
			return out, dramaStoreError("DRAMA_REWORK_CODE_UNKNOWN", "当前专业任务不支持该问题的原任务返工合同")
		}
		if !ok {
			// Independent reviewers may emit their own registered finding codes.
			// Their route is usable only if it resolves back to this target role;
			// a REVIEW_* repair must never turn a writer into a reviewer task.
			var sourceRole string
			if e = tx.QueryRow(ctx, `SELECT role_id FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, sourceTask, sourceGeneration).Scan(&sourceRole); e != nil {
				return out, e
			}
			if candidate, exists := drama.ReworkTarget(sourceRole, finding.Code); exists {
				definition, routeErr := drama.Task(candidate)
				if routeErr == nil && definition.RoleID == target.RoleID {
					to, ok = candidate, true
				}
			}
		}
		if !ok {
			return out, dramaStoreError("DRAMA_REWORK_CODE_UNKNOWN", "该问题原因尚无已登记返工路由")
		}
		if targetType != "" && targetType != to {
			return out, dramaStoreError("DRAMA_REWORK_SCOPE_UNCLEAR", "问题需要不同专业任务，请拆分返工")
		}
		targetType = to
		// Possessing a candidate is not proof that this finding reviewed it.
		// Resolve the actual subject of the report that emitted this finding.
		var reviewerRaw []byte
		var reviewer DramaTaskBinding
		if e = tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, sourceTask, sourceGeneration).Scan(&reviewerRaw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(reviewerRaw, &reviewer); e != nil {
			return out, e
		}
		if target.TaskType == professionalWriterTask && reviewer.TaskType != professionalReviewerTask {
			return out, dramaStoreError("DRAMA_REVIEW_SELF_ACCEPTANCE", "专业文字返工须来自明确候选合同的独立文字审阅")
		}
		covered, err := dramaReviewTargetsTx(ctx, tx, reviewer, sourceArtifact, task)
		if err != nil {
			return out, err
		}
		if !covered {
			return out, dramaStoreError("DRAMA_REWORK_SUBJECT_MISMATCH", "审阅证据没有覆盖该返工目标")
		}
	}
	rows, e := tx.Query(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE plan_id=$1 ORDER BY id`, p.ID)
	if e != nil {
		return out, e
	}
	tasks := []ProductionTask{}
	for rows.Next() {
		v, err := scanProductionTask(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		tasks = append(tasks, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	invalid := map[string]bool{task.Spec.LocalID: true}
	currentBindings := map[string]DramaTaskBinding{}
	for _, v := range tasks {
		var raw []byte
		var bound DramaTaskBinding
		if e = tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, v.ID, v.Generation).Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &bound); e != nil {
			return out, e
		}
		currentBindings[v.ID] = bound
	}
	changed := true
	for changed {
		changed = false
		for _, v := range tasks {
			if invalid[v.Spec.LocalID] {
				continue
			}
			for _, dep := range v.Spec.DependsOn {
				if invalid[dep] {
					invalid[v.Spec.LocalID] = true
					changed = true
					break
				}
			}
			if invalid[v.Spec.LocalID] {
				continue
			}
			for _, resource := range currentBindings[v.ID].Resources {
				if resource.Kind != "production_artifact" {
					continue
				}
				var owner string
				if e = tx.QueryRow(ctx, `SELECT task_id FROM production_artifacts WHERE id=$1`, resource.ID).Scan(&owner); e != nil {
					return out, e
				}
				for _, up := range tasks {
					if up.ID == owner && invalid[up.Spec.LocalID] {
						invalid[v.Spec.LocalID] = true
						changed = true
						break
					}
				}
				if invalid[v.Spec.LocalID] {
					break
				}
			}
		}
	}
	out = DramaReworkReceipt{ID: dramaStoreID("rework", in.CommandID), TargetTaskID: task.ID, Generation: task.Generation, InputDigest: target.InputDigest, TargetTaskType: targetType, FindingIDs: append([]string{}, in.FindingIDs...), RetainTaskIDs: []string{}, InvalidateTaskIDs: []string{}, RequiresAdmission: true, Reason: in.Reason}
	if target.WritingPlan != nil && targetType == "episode.revise" {
		if e = validateWritingPlanPinTx(ctx, tx, scope, p.ID, task.Spec.TargetObjectID, target.WritingPlan); e != nil {
			return out, e
		}
		out.WritingPlan = target.WritingPlan
	}
	for _, v := range tasks {
		if invalid[v.Spec.LocalID] {
			out.InvalidateTaskIDs = append(out.InvalidateTaskIDs, v.ID)
		} else {
			out.RetainTaskIDs = append(out.RetainTaskIDs, v.ID)
		}
	}
	sort.Strings(out.RetainTaskIDs)
	sort.Strings(out.InvalidateTaskIDs)
	if e = saveDramaCommandTx(ctx, tx, p, in.CommandID, "rework.prepare", in, out); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO drama_agent_reworks(id,command_id,task_id,generation,input_digest,finding_ids,receipt) VALUES($1,$2,$3,$4,$5,$6,$7)`, out.ID, in.CommandID, task.ID, task.Generation, target.InputDigest, marshal(in.FindingIDs), marshal(out))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func dramaReviewTargetsTx(ctx context.Context, tx pgx.Tx, reviewer DramaTaskBinding, reviewArtifactID string, target ProductionTask) (bool, error) {
	var reviewRaw []byte
	e := tx.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1 AND task_id=$2 AND generation=$3 AND contract_passed`, reviewArtifactID, reviewer.TaskID, reviewer.Generation).Scan(&reviewRaw)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	var report struct {
		InputDigest string `json:"inputDigest"`
		Payload     struct {
			ReviewedRefID   string                       `json:"reviewedRefId"`
			CandidateReview *professionalCandidateReview `json:"candidateReview"`
		} `json:"payload"`
	}
	if e = json.Unmarshal(reviewRaw, &report); e != nil {
		return false, e
	}
	if reviewer.TaskType == professionalReviewerTask && report.Payload.CandidateReview != nil {
		report.Payload.ReviewedRefID = report.Payload.CandidateReview.ReviewedRefID
	}
	if report.InputDigest != reviewer.InputDigest || report.Payload.ReviewedRefID == "" {
		return false, nil
	}
	var subject DramaFrozenResource
	for _, resource := range reviewer.Resources {
		if resource.InputRefID == report.Payload.ReviewedRefID {
			subject = resource
			break
		}
	}
	if subject.Kind != "production_artifact" && subject.Kind != "candidate_script" {
		return false, nil
	}
	var targetRaw []byte
	e = tx.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1 AND task_id=$2 AND generation=$3 AND run_id=$4 AND contract_passed`, subject.ID, target.ID, target.Generation, target.RunID).Scan(&targetRaw)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	targetDigest := dramaStoreDigest(json.RawMessage(targetRaw))
	if subject.Revision != int64(target.Generation) || !dramaFindResource(reviewer, "production_artifact", subject.ID, targetDigest) {
		return false, nil
	}
	if subject.Kind == "production_artifact" {
		return subject.Digest == targetDigest, nil
	}
	var read dramaBlockRead
	if e = json.Unmarshal(subject.Data, &read); e != nil {
		return false, e
	}
	return read.DocumentDigest == targetDigest && read.ScriptRevision == int64(target.Generation) && dramaStoreDigest(subject.Data) == subject.Digest, nil
}
