package harness

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

const writingPlanPurpose = "reviewed_writing_plan_v1"

type DramaWritingPlanContext struct {
	SchemaVersion    int    `json:"schemaVersion"`
	ArtifactID       string `json:"artifactId"`
	ReviewArtifactID string `json:"reviewArtifactId"`
}

func validateWritingPlanSelection(in DramaPrepareRequest) error {
	p := in.WritingPlanContext
	if p == nil {
		return nil
	}
	if p.SchemaVersion != 1 || !domain.ValidID(p.ArtifactID) || !domain.ValidID(p.ReviewArtifactID) || p.ArtifactID == p.ReviewArtifactID || in.TaskType != "episode.revise" || !domain.ValidID(in.PlanID) || in.CandidateArtifactID != "" || in.ReplaceTaskID != "" || len(in.RecheckFindingIDs) > 0 || in.ReworkReceiptID != "" || in.PlanSelection != nil {
		return invocationError("DRAMA_WRITING_PLAN_INVALID", "已审方案只可明确作为同计划原生修稿的新上下文；不能替代正文或返工身份")
	}
	return nil
}
func writingPlanResource(r DramaFrozenResource) bool {
	return r.Kind == "production_artifact" && (r.InputRefID == "writing-plan" || r.InputRefID == "writing-plan-review")
}
func writingPlanResourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, plan, target string, selection DramaWritingPlanContext) (*data.DramaWritingPlanPin, []DramaFrozenResource, error) {
	pin, writer, reviewer, err := data.LoadDramaWritingPlanTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}, scope.ProjectID, scope.BranchID, plan, target, selection.ArtifactID, selection.ReviewArtifactID)
	if err != nil {
		return nil, nil, err
	}
	return &pin, []DramaFrozenResource{{InputRefID: "writing-plan", Kind: "production_artifact", ID: selection.ArtifactID, Revision: int64(pin.Writer.Generation), Digest: pin.Writer.ReportDigest, Data: writer}, {InputRefID: "writing-plan-review", Kind: "production_artifact", ID: selection.ReviewArtifactID, Revision: int64(pin.Reviewer.Generation), Digest: pin.Reviewer.ReportDigest, Data: reviewer}}, nil
}
func validateWritingPlanPinTx(ctx context.Context, tx pgx.Tx, scope Scope, plan, target string, pin *data.DramaWritingPlanPin) error {
	if pin == nil {
		return invocationError("DRAMA_WRITING_PLAN_INVALID", "缺少原已审方案证明")
	}
	fresh, _, _, err := data.LoadDramaWritingPlanTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}, scope.ProjectID, scope.BranchID, plan, target, pin.ArtifactID, pin.ReviewArtifactID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(fresh, *pin) {
		return invocationError("DRAMA_WRITING_PLAN_STALE", "原方案或完整复验已变化")
	}
	return nil
}
func inheritWritingPlanTx(ctx context.Context, tx pgx.Tx, scope Scope, plan, target, artifact string, existing *data.DramaWritingPlanPin) (*data.DramaWritingPlanPin, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id AND t.generation=a.generation JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2`, artifact, plan).Scan(&raw); err != nil {
		return nil, err
	}
	var binding DramaTaskBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		return nil, err
	}
	if binding.WritingPlan == nil {
		return existing, nil
	}
	if existing != nil && !reflect.DeepEqual(existing, binding.WritingPlan) {
		return nil, invocationError("DRAMA_WRITING_PLAN_CONFLICT", "候选来源包含不同已审方案")
	}
	if err := validateWritingPlanPinTx(ctx, tx, scope, plan, target, binding.WritingPlan); err != nil {
		return nil, err
	}
	return binding.WritingPlan, nil
}

func inheritWritingPlanReworkTx(ctx context.Context, tx pgx.Tx, scope Scope, in DramaPrepareRequest) (*data.DramaWritingPlanPin, []DramaFrozenResource, error) {
	if in.ReplaceTaskID == "" || in.TaskType != "episode.revise" {
		return nil, nil, nil
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT b.binding FROM production_tasks t JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation WHERE t.id=$1 AND t.plan_id=$2 AND t.revision=$3`, in.ReplaceTaskID, in.PlanID, in.ExpectedTaskRevision).Scan(&raw); err != nil {
		return nil, nil, err
	}
	var old DramaTaskBinding
	if err := json.Unmarshal(raw, &old); err != nil {
		return nil, nil, err
	}
	if old.WritingPlan == nil {
		return nil, nil, nil
	}
	pin, resources, err := writingPlanResourcesTx(ctx, tx, scope, in.PlanID, in.TargetObjectID, DramaWritingPlanContext{SchemaVersion: 1, ArtifactID: old.WritingPlan.ArtifactID, ReviewArtifactID: old.WritingPlan.ReviewArtifactID})
	if err != nil {
		return nil, nil, err
	}
	if !reflect.DeepEqual(pin, old.WritingPlan) {
		return nil, nil, invocationError("DRAMA_WRITING_PLAN_STALE", "原任务的已审方案证明已经变化，不能在返工时替换来源")
	}
	return pin, resources, nil
}
func dramaBindingOperations(binding DramaTaskBinding) ([]drama.OperationDefinition, error) {
	ops, err := drama.OperationsForTask(binding.TaskType)
	if err != nil {
		return nil, err
	}
	if binding.WritingPlan != nil && binding.TaskType == "episode.revise" {
		for _, op := range drama.Catalog().Operations {
			if op.OperationID == drama.WritingPlanReadOperation {
				in, e := drama.SchemaForOperation(op.OperationID, "input")
				if e != nil {
					return nil, e
				}
				out, e := drama.SchemaForOperation(op.OperationID, "output")
				if e != nil {
					return nil, e
				}
				op.InputSchema, op.OutputSchema = in, out
				ops = append(ops, op)
			}
		}
	}
	if resource := dramaDirectorCandidateResource(binding); resource != nil && binding.TaskType == "shot.revise" {
		for _, op := range drama.Catalog().Operations {
			if op.OperationID == drama.DirectorInputReadOperation {
				in, e := drama.SchemaForOperation(op.OperationID, "input")
				if e != nil {
					return nil, e
				}
				out, e := drama.SchemaForOperation(op.OperationID, "output")
				if e != nil {
					return nil, e
				}
				op.InputSchema, op.OutputSchema = in, out
				ops = append(ops, op)
			}
		}
	}
	return ops, nil
}
func dramaWritingPlanRead(b DramaTaskBinding, args json.RawMessage, callID string) (json.RawMessage, error) {
	var in struct {
		InputRefID string `json:"inputRefId"`
	}
	if err := drama.StrictDecode(args, &in); err != nil {
		return nil, err
	}
	if b.WritingPlan == nil || b.TaskType != "episode.revise" {
		return nil, invocationError("DRAMA_WRITING_PLAN_UNBOUND", "原任务没有已审方案上下文")
	}
	for _, r := range b.Resources {
		if r.InputRefID == in.InputRefID && writingPlanResource(r) {
			read := professionalRead{InputRefID: r.InputRefID, SourceDigest: r.Digest, Data: r.Data}
			read.Coverage.ReadReceiptID = callID
			read.Coverage.Complete = true
			return marshal(read), nil
		}
	}
	return nil, invocationError("DRAMA_RESOURCE_DENIED", "方案工具只读取本任务固定的两份完整方案与复验")
}
func validateWritingPlanReadsTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding) error {
	if b.WritingPlan == nil || b.TaskType != "episode.revise" {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT result FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND operation_id=$3 AND status='succeeded' AND input_digest=$4`, b.TaskID, b.Generation, drama.WritingPlanReadOperation, b.InputDigest)
	if err != nil {
		return err
	}
	defer rows.Close()
	covered := map[string]bool{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		var read professionalRead
		if json.Unmarshal(raw, &read) != nil || !read.Coverage.Complete || read.Coverage.ReadReceiptID == "" {
			continue
		}
		for _, r := range b.Resources {
			if writingPlanResource(r) && r.InputRefID == read.InputRefID && r.Digest == read.SourceDigest && dramaHash(read.Data) == r.Digest {
				covered[r.InputRefID] = true
			}
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if !covered["writing-plan"] || !covered["writing-plan-review"] {
		return invocationError("DRAMA_WRITING_PLAN_READ_REQUIRED", "原生修稿提交前必须真实完整读取固定方案与独立复验")
	}
	return nil
}

// New ordinary writing preparations are versioned. Historical professional Runs
// retain the developer gate; a same-named role never upgrades old approval.
func ordinaryProfessionalSource(task, candidate string, resources []DramaFrozenResource) bool {
	if task != professionalWriterTask && (task != professionalReviewerTask || candidate == "") {
		return false
	}
	for _, r := range resources {
		if r.InputRefID != "professional-source" || r.Kind != "entity" {
			continue
		}
		var source struct {
			Type               string `json:"type"`
			ScriptDocumentJSON string `json:"scriptDocumentJson"`
		}
		if json.Unmarshal(r.Data, &source) == nil && source.Type == "script" && source.ScriptDocumentJSON != "" {
			return true
		}
	}
	return false
}
func ordinaryProfessionalBinding(b DramaTaskBinding) bool {
	candidate := ""
	for _, r := range b.Resources {
		if r.InputRefID == "candidate-source" && r.Kind == "production_artifact" {
			candidate = r.ID
		}
	}
	return b.OrdinaryWritingWorkflow == 1 && ordinaryProfessionalSource(b.TaskType, candidate, b.Resources)
}
