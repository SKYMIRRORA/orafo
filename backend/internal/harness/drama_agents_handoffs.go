package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
)

type DramaHandoffCommand struct {
	CommandID                 string `json:"commandId"`
	Action                    string `json:"action"`
	OfferID                   string `json:"offerId,omitempty"`
	ProducerTaskID            string `json:"producerTaskId"`
	ProducerGeneration        int    `json:"producerGeneration"`
	ArtifactID                string `json:"artifactId"`
	RecipientTaskID           string `json:"recipientTaskId"`
	RecipientGeneration       int    `json:"recipientGeneration"`
	Purpose                   string `json:"purpose"`
	ExpectedPlanRevision      int64  `json:"expectedPlanRevision"`
	ExpectedRecipientRevision int64  `json:"expectedRecipientRevision"`
	ExpectedInputDigest       string `json:"expectedInputDigest"`
}
type DramaHandoffReceipt struct {
	OfferID             string `json:"offerId"`
	Action              string `json:"action"`
	Purpose             string `json:"purpose"`
	ArtifactID          string `json:"artifactId"`
	ArtifactDigest      string `json:"artifactDigest"`
	RecipientTaskID     string `json:"recipientTaskId"`
	RecipientGeneration int    `json:"recipientGeneration"`
	InputDigest         string `json:"inputDigest"`
	ValidationPassed    bool   `json:"validationPassed"`
}

func DramaArtifactDigest(a ProductionArtifact) string { return dramaStoreDigest(a.Report) }

func (r *Repository) DramaHandoff(ctx context.Context, scope Scope, in DramaHandoffCommand) (DramaHandoffReceipt, error) {
	out := DramaHandoffReceipt{}
	if in.Action != "offer" && in.Action != "validate" && in.Action != "accept_for_context" && in.Action != "reject" {
		return out, dramaStoreError("DRAMA_HANDOFF_ACTION_INVALID", "交接动作无效")
	}
	if in.Purpose != "candidate_for_review" && in.Purpose != "diagnostic_reference" && in.Purpose != writingPlanPurpose {
		return out, dramaStoreError("DRAMA_HANDOFF_PURPOSE_UNSUPPORTED", "首批仅支持候选审阅和诊断参考；不签发采用输入")
	}
	task, e := r.ProductionTask(ctx, in.RecipientTaskID)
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
		return out, dramaStoreError("DRAMA_SCOPE_DENIED", "交接仅限原作者和当前制作范围")
	}
	if e = productionAuthority(ctx, tx, p.Scope, scope.ActorID, true); e != nil {
		return out, e
	}
	if raw, replay, err := dramaCommandReplayTx(ctx, tx, p, in.CommandID, "handoff", in); err != nil {
		return out, err
	} else if replay {
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	if p.Control != "" || p.Revision != in.ExpectedPlanRevision {
		return out, dramaStoreError("DRAMA_PLAN_CONFLICT", "计划版本或控制状态已变化")
	}
	ids := []string{in.ProducerTaskID, in.RecipientTaskID}
	sort.Strings(ids)
	for _, id := range ids {
		if _, e = tx.Exec(ctx, `SELECT id FROM production_tasks WHERE id=$1 FOR UPDATE`, id); e != nil {
			return out, e
		}
	}
	producer, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2`, in.ProducerTaskID, p.ID))
	if e != nil {
		return out, e
	}
	recipient, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2`, in.RecipientTaskID, p.ID))
	if e != nil {
		return out, e
	}
	if recipient.Generation != in.RecipientGeneration || recipient.Revision != in.ExpectedRecipientRevision || recipient.Control != "" {
		return out, dramaStoreError("DRAMA_TASK_CONFLICT", "接收任务已变更")
	}
	if in.ProducerTaskID == in.RecipientTaskID {
		return out, dramaStoreError("DRAMA_HANDOFF_SELF", "同一任务不能签收自己的候选审阅交接")
	}
	if producer.Generation != in.ProducerGeneration && in.Purpose != "diagnostic_reference" {
		return out, dramaStoreError("DRAMA_HANDOFF_STALE", "旧代产物仅能作为明确诊断参考")
	}
	var artifact ProductionArtifact
	var report []byte
	e = tx.QueryRow(ctx, `SELECT id,task_id,generation,run_id,report,contract_passed,disposition FROM production_artifacts WHERE id=$1 AND task_id=$2 AND generation=$3`, in.ArtifactID, in.ProducerTaskID, in.ProducerGeneration).Scan(&artifact.ID, &artifact.TaskID, &artifact.Generation, &artifact.RunID, &report, &artifact.ContractPassed, &artifact.Disposition)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(report, &artifact.Report); e != nil {
		return out, e
	}
	if !artifact.ContractPassed || (artifact.Disposition == "retained_previous_direction" && in.Purpose != "diagnostic_reference") {
		return out, dramaStoreError("DRAMA_HANDOFF_CONTRACT_FAILED", "该产物不满足交接合同")
	}
	var rawBinding []byte
	var binding DramaTaskBinding
	e = tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, recipient.ID, recipient.Generation).Scan(&rawBinding)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(rawBinding, &binding); e != nil {
		return out, e
	}
	digest := DramaArtifactDigest(artifact)
	if binding.InputDigest != in.ExpectedInputDigest || !dramaFindResource(binding, "production_artifact", artifact.ID, digest) {
		return out, dramaStoreError("DRAMA_HANDOFF_INPUT_UNBOUND", "候选未按相同摘要冻结到本任务上下文；须重新准备接收任务")
	}
	if purpose, err := dramaResourcePurpose(binding, artifact.ID, digest); err != nil || purpose != in.Purpose {
		return out, dramaStoreError("DRAMA_HANDOFF_PURPOSE_CONFLICT", "交接用途必须与固定上下文一致，不能将诊断参考升为受审或采用输入")
	}
	if e = validateProfessionalHandoffTx(ctx, tx, p.Scope, p.ID, recipient.Spec.TargetObjectID, binding, artifact.ID, in.Purpose); e != nil {
		return out, e
	}
	offer := dramaStoreID("handoff", producer.ID, fmt.Sprint(in.ProducerGeneration), artifact.ID, recipient.ID, fmt.Sprint(recipient.Generation), in.Purpose)
	if in.Action != "offer" && in.OfferID != offer {
		return out, dramaStoreError("DRAMA_HANDOFF_IDENTITY_CONFLICT", "交接身份与原offer不一致")
	}
	if in.Action != "offer" {
		var offered bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_handoff_events WHERE offer_id=$1 AND action='offer')`, offer).Scan(&offered); e != nil {
			return out, e
		}
		if !offered {
			return out, dramaStoreError("DRAMA_HANDOFF_NOT_OFFERED", "先登记原产物交接")
		}
	}
	if in.Action == "accept_for_context" {
		var valid, rejected, started bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_handoff_events WHERE offer_id=$1 AND action='validate'),EXISTS(SELECT 1 FROM drama_agent_handoff_events WHERE offer_id=$1 AND action='reject'),EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$2)`, offer, recipient.RunID).Scan(&valid, &rejected, &started)
		if e != nil {
			return out, e
		}
		if !valid || rejected || started || recipient.State != "queued" {
			return out, dramaStoreError("DRAMA_HANDOFF_NOT_ACCEPTABLE", "交接未验证、已拒绝或接收任务已派发，不能更换本代上下文")
		}
	}
	out = DramaHandoffReceipt{OfferID: offer, Action: in.Action, Purpose: in.Purpose, ArtifactID: artifact.ID, ArtifactDigest: digest, RecipientTaskID: recipient.ID, RecipientGeneration: recipient.Generation, InputDigest: binding.InputDigest, ValidationPassed: in.Action == "validate" || in.Action == "accept_for_context"}
	if e = saveDramaCommandTx(ctx, tx, p, in.CommandID, "handoff", in, out); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO drama_agent_handoff_events(id,offer_id,plan_id,producer_task_id,producer_generation,recipient_task_id,recipient_generation,artifact_id,purpose,action,command_id,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`, dramaStoreID("handoff-command", in.CommandID), offer, p.ID, producer.ID, in.ProducerGeneration, recipient.ID, recipient.Generation, artifact.ID, in.Purpose, in.Action, in.CommandID, marshal(out))
	if e != nil {
		return out, e
	}
	if in.Action == "accept_for_context" {
		_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,message_id,workflow_id,kind) VALUES($1,$2,$3,'signal') ON CONFLICT DO NOTHING`, p.ID, in.CommandID, "orafo-plan-"+p.ID)
		if e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}

// This is a consumption gate only; it does not grant media or text adoption.
func CheckDramaHandoffsTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding) error {
	for _, resource := range b.Resources {
		if resource.Kind != "production_artifact" {
			continue
		}
		// A signed offer cannot convert another professional role's output to
		// this narrow pair or preserve authority after the producer changes.
		var scope Scope
		var planID string
		var specRaw []byte
		if err := tx.QueryRow(ctx, `SELECT p.id,p.workspace_id,p.project_id,p.branch_id,p.actor_id,g.spec FROM production_tasks t JOIN production_plans p ON p.id=t.plan_id JOIN production_task_runs g ON g.task_id=t.id AND g.generation=$2 WHERE t.id=$1`, b.TaskID, b.Generation).Scan(&planID, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &specRaw); err != nil {
			return err
		}
		var spec ProductionTaskSpec
		if err := json.Unmarshal(specRaw, &spec); err != nil {
			return err
		}
		purpose, err := dramaResourcePurpose(b, resource.ID, resource.Digest)
		if err != nil {
			return err
		}
		if err = validateProfessionalHandoffTx(ctx, tx, scope, planID, spec.TargetObjectID, b, resource.ID, purpose); err != nil {
			return err
		}
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT receipt FROM drama_agent_handoff_events WHERE recipient_task_id=$1 AND recipient_generation=$2 AND artifact_id=$3 AND action='accept_for_context' ORDER BY created_at DESC LIMIT 1`, b.TaskID, b.Generation, resource.ID).Scan(&raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return dramaStoreError("DRAMA_HANDOFF_REQUIRED", "本任务引用的候选尚未完成角色交接签收")
		}
		if e != nil {
			return e
		}
		var receipt DramaHandoffReceipt
		if e = json.Unmarshal(raw, &receipt); e != nil {
			return e
		}
		if receipt.ArtifactDigest != resource.Digest || receipt.InputDigest != b.InputDigest || !receipt.ValidationPassed {
			return dramaStoreError("DRAMA_HANDOFF_STALE", "原签收不匹配当前冻结输入")
		}
		if purpose, err := dramaResourcePurpose(b, resource.ID, resource.Digest); err != nil || purpose != receipt.Purpose {
			return dramaStoreError("DRAMA_HANDOFF_PURPOSE_CONFLICT", "原签收用途与本代固定上下文不同")
		}
		var rejected bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_handoff_events WHERE offer_id=$1 AND action='reject')`, receipt.OfferID).Scan(&rejected); e != nil {
			return e
		}
		if rejected {
			return dramaStoreError("DRAMA_HANDOFF_REJECTED", "该交接已明确拒绝")
		}
	}
	return nil
}

func validateProfessionalHandoffTx(ctx context.Context, tx pgx.Tx, scope Scope, planID, target string, binding DramaTaskBinding, artifactID, purpose string) error {
	if purpose == writingPlanPurpose {
		if binding.TaskType != "episode.revise" || binding.WritingPlan == nil {
			return invocationError("DRAMA_HANDOFF_PURPOSE_UNSUPPORTED", "已审方案只可作为原生修稿的明确上下文")
		}
		matched := false
		for _, resource := range binding.Resources {
			if writingPlanResource(resource) && resource.ID == artifactID {
				matched = true
			}
		}
		if !matched {
			return invocationError("DRAMA_HANDOFF_INPUT_UNBOUND", "方案交接须匹配本代固定的两份原产物")
		}
		return validateWritingPlanPinTx(ctx, tx, scope, planID, target, binding.WritingPlan)
	}
	var producerType string
	if err := tx.QueryRow(ctx, `SELECT b.task_type FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2`, artifactID, planID).Scan(&producerType); err != nil {
		return err
	}
	if !isProfessionalTask(binding.TaskType) && !isProfessionalTask(producerType) {
		return nil
	}
	if binding.TaskType != professionalHandoffRecipient || producerType != professionalHandoffProducer || purpose != "candidate_for_review" {
		return dramaStoreError("DRAMA_HANDOFF_PURPOSE_UNSUPPORTED", "专业交接仅支持同作者分集编剧候选交给剧本审校；不支持诊断、返工或采用输入")
	}
	refs, err := professionalReadSources(binding)
	if err != nil {
		return err
	}
	fixed, exists := refs["candidate-source"]
	if !exists || fixed.ID != artifactID {
		return dramaStoreError("DRAMA_HANDOFF_INPUT_UNBOUND", "专业受审候选未固定为本代独立读取来源")
	}
	fresh, err := professionalCandidateResourceTx(ctx, tx, scope, planID, target, artifactID)
	if err != nil {
		return err
	}
	if dramaHash(fresh) != dramaHash(fixed) {
		return dramaStoreError("DRAMA_HANDOFF_STALE", "专业候选的原代次、输入或完整产物已经变化")
	}
	return nil
}

func dramaResourcePurpose(b DramaTaskBinding, artifactID, digest string) (string, error) {
	var manifest struct {
		Items []struct {
			Purpose string `json:"purpose"`
			Source  struct {
				ID     string `json:"id"`
				Digest string `json:"digest"`
			} `json:"sourceRef"`
		} `json:"items"`
	}
	if e := json.Unmarshal(b.Manifest, &manifest); e != nil {
		return "", e
	}
	for _, item := range manifest.Items {
		if item.Source.ID == artifactID && item.Source.Digest == digest {
			return item.Purpose, nil
		}
	}
	return "", dramaStoreError("DRAMA_HANDOFF_INPUT_UNBOUND", "固定上下文没有声明该交接产物的用途")
}

func (r *Repository) DramaReadReceiptsTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding) ([]json.RawMessage, error) {
	operation := "drama.script.revision.read"
	if isSpecialtyTask(b.TaskType) {
		operation = drama.SpecialtyReadOperation
	}
	if isProfessionalTask(b.TaskType) {
		operation = "drama.professional.input.read"
	}
	rows, e := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND operation_id=$3 AND status='succeeded' ORDER BY created_at,call_id`, b.TaskID, b.Generation, operation)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		out = append(out, json.RawMessage(raw))
	}
	return out, rows.Err()
}
