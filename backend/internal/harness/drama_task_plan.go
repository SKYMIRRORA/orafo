package harness

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// A proposal is an intention with finite dependencies. It is never a scheduler,
// an approval, or proof that an upstream task has produced an artifact.
type DramaTaskPlanProposal struct {
	ProjectID              string              `json:"projectId"`
	BranchID               string              `json:"branchId"`
	SchemaVersion          int                 `json:"schemaVersion"`
	TargetObjectID         string              `json:"targetObjectId"`
	ExpectedObjectRevision int64               `json:"expectedObjectRevision"`
	Goal                   string              `json:"goal"`
	PlanID                 string              `json:"planId,omitempty"`
	ExpectedPlanRevision   int64               `json:"expectedPlanRevision,omitempty"`
	Steps                  []DramaTaskPlanStep `json:"steps"`
}
type DramaTaskPlanStep struct {
	LocalID   string                  `json:"localId"`
	TaskType  string                  `json:"taskType"`
	Goal      string                  `json:"goal"`
	DependsOn []string                `json:"dependsOn"`
	OutputRef *DramaTaskPlanOutputRef `json:"outputRef,omitempty"`
}
type DramaTaskPlanOutputRef struct {
	TaskID     string `json:"taskId"`
	Generation int    `json:"generation"`
	ArtifactID string `json:"artifactId"`
}
type DramaTaskPlanSelection struct {
	Proposal         DramaTaskPlanProposal `json:"proposal"`
	SelectedLocalID  string                `json:"selectedLocalId"`
	ValidationDigest string                `json:"validationDigest"`
}

// Stored inside the original prepare/task binding. No second task state exists.
type DramaTaskPlanOrigin struct {
	SchemaVersion    int    `json:"schemaVersion"`
	IntentDigest     string `json:"intentDigest"`
	ProposalDigest   string `json:"proposalDigest"`
	ValidationDigest string `json:"validationDigest"`
	LocalID          string `json:"localId"`
}
type DramaTaskPlanIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type DramaTaskPlanStepReport struct {
	LocalID             string               `json:"localId"`
	TaskType            string               `json:"taskType"`
	DependsOn           []string             `json:"dependsOn"`
	Status              string               `json:"status"`
	CandidateArtifactID string               `json:"candidateArtifactId,omitempty"`
	Policy              *DramaPreparePolicy  `json:"policy,omitempty"`
	Issues              []DramaTaskPlanIssue `json:"issues"`
}
type DramaTaskPlanReport struct {
	SchemaVersion    int                       `json:"schemaVersion"`
	ProjectID        string                    `json:"projectId"`
	BranchID         string                    `json:"branchId"`
	TargetObjectID   string                    `json:"targetObjectId"`
	ObjectRevision   int64                     `json:"objectRevision"`
	ProposalDigest   string                    `json:"proposalDigest"`
	IntentDigest     string                    `json:"intentDigest"`
	ValidationDigest string                    `json:"validationDigest"`
	ConfigurationID  string                    `json:"configurationId"`
	MaxConcurrent    int                       `json:"maxConcurrent"`
	MaxTasks         int                       `json:"maxTasks"`
	Steps            []DramaTaskPlanStepReport `json:"steps"`
}

var dramaPlanLocalID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
var dramaPlanHash = regexp.MustCompile(`^[a-f0-9]{64}$`)

func dramaPlanText(value string) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" && len(value) <= 8000 && !strings.ContainsRune(value, 0)
}

func validateDramaTaskPlanProposal(p DramaTaskPlanProposal) error {
	invalid := func() error {
		return invocationError("DRAMA_PLAN_PROPOSAL_INVALID", "计划需固定范围、1至16步、唯一工序身份和无环依赖；每项目标限8000 UTF-8字节")
	}
	if p.SchemaVersion != 1 || !domain.ValidID(p.ProjectID) || !domain.ValidID(p.BranchID) || !domain.ValidID(p.TargetObjectID) || p.ExpectedObjectRevision < 1 || p.ExpectedObjectRevision > 9007199254740991 || !dramaPlanText(p.Goal) || len(p.Steps) < 1 || len(p.Steps) > 16 {
		return invalid()
	}
	if (p.PlanID == "") != (p.ExpectedPlanRevision == 0) || p.PlanID != "" && (!domain.ValidID(p.PlanID) || p.ExpectedPlanRevision < 1 || p.ExpectedPlanRevision > 9007199254740991) {
		return invalid()
	}
	steps := map[string]DramaTaskPlanStep{}
	outputs := map[string]bool{}
	for _, step := range p.Steps {
		if !dramaPlanLocalID.MatchString(step.LocalID) || step.TaskType == "" || len(step.TaskType) > 120 || !dramaPlanText(step.Goal) || len(step.DependsOn) > 16 || step.DependsOn == nil {
			return invalid()
		}
		if _, ok := steps[step.LocalID]; ok {
			return invalid()
		}
		steps[step.LocalID] = step
		if ref := step.OutputRef; ref != nil {
			if p.PlanID == "" || !domain.ValidID(ref.TaskID) || !domain.ValidID(ref.ArtifactID) || ref.Generation < 1 || ref.Generation > 2147483647 || outputs[ref.TaskID] {
				return invalid()
			}
			outputs[ref.TaskID] = true
		}
	}
	for _, step := range p.Steps {
		seen := map[string]bool{}
		for _, id := range step.DependsOn {
			if _, ok := steps[id]; !ok || id == step.LocalID || seen[id] {
				return invalid()
			}
			seen[id] = true
		}
	}
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if visiting[id] {
			return false
		}
		if done[id] {
			return true
		}
		visiting[id] = true
		for _, dep := range steps[id].DependsOn {
			if !visit(dep) {
				return false
			}
		}
		visiting[id], done[id] = false, true
		return true
	}
	for id := range steps {
		if !visit(id) {
			return invalid()
		}
	}
	return nil
}

func validateDramaTaskPlanSelection(in DramaPrepareRequest) error {
	if in.PlanSelection == nil {
		return nil
	}
	s := in.PlanSelection
	if err := validateDramaTaskPlanProposal(s.Proposal); err != nil {
		return err
	}
	if !dramaPlanHash.MatchString(s.ValidationDigest) {
		return invocationError("DRAMA_PLAN_SELECTION_INVALID", "所选工序缺少原计划校验摘要")
	}
	for _, step := range s.Proposal.Steps {
		if step.LocalID == s.SelectedLocalID && step.OutputRef == nil && step.TaskType == in.TaskType && step.Goal == in.Goal && s.Proposal.TargetObjectID == in.TargetObjectID && s.Proposal.ExpectedObjectRevision == in.ExpectedObjectRevision && s.Proposal.PlanID == in.PlanID && s.Proposal.ExpectedPlanRevision == in.ExpectedPlanRevision && in.ReplaceTaskID == "" && in.ReworkReceiptID == "" && len(in.RecheckFindingIDs) == 0 {
			return nil
		}
	}
	return invocationError("DRAMA_PLAN_SELECTION_INVALID", "准备目标、工序、原计划或要求与明确选择不符")
}

// Output identities and the current source/plan revision may be attached later;
// they cannot rewrite the original goals, graph, actor, or target.
func dramaTaskPlanIntentDigest(scope Scope, p DramaTaskPlanProposal) string {
	steps := make([]map[string]any, 0, len(p.Steps))
	for _, step := range p.Steps {
		steps = append(steps, map[string]any{"localId": step.LocalID, "taskType": step.TaskType, "goal": step.Goal, "dependsOn": step.DependsOn})
	}
	return dramaHash(map[string]any{"schemaVersion": 1, "scope": invocationIdentity(scope), "targetObjectId": p.TargetObjectID, "goal": p.Goal, "steps": steps})
}

func (r *Repository) ValidateDramaTaskPlan(ctx context.Context, scope Scope, p DramaTaskPlanProposal, configuration string) (DramaTaskPlanReport, error) {
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return DramaTaskPlanReport{}, err
	}
	defer tx.Rollback(ctx)
	out, err := r.validateDramaTaskPlanTx(ctx, tx, scope, p, configuration)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func dramaTaskPlanKnownIssue(err error) (DramaTaskPlanIssue, bool) {
	var runtime *RuntimeError
	if errors.As(err, &runtime) {
		return DramaTaskPlanIssue{runtime.Code, runtime.Message}, true
	}
	var contract *drama.Error
	if errors.As(err, &contract) {
		return DramaTaskPlanIssue{contract.Code, contract.Message}, true
	}
	var unavailable *domain.Error
	if errors.As(err, &unavailable) && (unavailable.Code == "conflict" || unavailable.Code == "revision_conflict") {
		return DramaTaskPlanIssue{"DRAMA_PLAN_TASK_UNAVAILABLE", "当前岗位配置已停用或不可核验，请从原团队配置核对"}, true
	}
	return DramaTaskPlanIssue{}, false
}

func (r *Repository) validateDramaTaskPlanTx(ctx context.Context, tx pgx.Tx, scope Scope, p DramaTaskPlanProposal, configuration string) (DramaTaskPlanReport, error) {
	out := DramaTaskPlanReport{}
	if err := validateDramaTaskPlanProposal(p); err != nil {
		return out, err
	}
	if scope.ProjectID != p.ProjectID || scope.BranchID != p.BranchID || !dramaPlanHash.MatchString(configuration) {
		return out, invocationError("DRAMA_PLAN_SCOPE_INVALID", "计划范围或当前文字配置不符")
	}
	if err := productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return out, err
	}
	frozen, sourceResources, err := dramaSourceResourcesTx(ctx, tx, scope, p.TargetObjectID, p.ExpectedObjectRevision)
	if err != nil {
		return out, err
	}
	if frozen.ObjectRevision != p.ExpectedObjectRevision {
		return out, invocationError("DRAMA_SOURCE_CONFLICT", "计划正文已换版，请保留要求重新校验")
	}
	plan := ProductionPlan{}
	if p.PlanID != "" {
		plan, err = scanProductionPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, p.PlanID))
		if err != nil {
			return out, err
		}
		if err = dramaPlanOwner(plan, scope); err != nil {
			return out, err
		}
		if plan.Revision != p.ExpectedPlanRevision || plan.Control != "" || plan.State.Terminal() || plan.Spec.MaxConcurrent != 1 || len(plan.Spec.Tasks) >= 16 {
			return out, invocationError("DRAMA_PLAN_CONFLICT", "原计划已换版、停止、结束或达到十六项上限")
		}
		if plan.DomainProfile == nil || plan.DomainProfile.Kind != drama.Profile {
			return out, invocationError("DRAMA_PLAN_SCOPE_INVALID", "仅能接续原短剧文字计划")
		}
	}
	out = DramaTaskPlanReport{SchemaVersion: 1, ProjectID: p.ProjectID, BranchID: p.BranchID, TargetObjectID: p.TargetObjectID, ObjectRevision: frozen.ObjectRevision, ProposalDigest: dramaHash(p), IntentDigest: dramaTaskPlanIntentDigest(scope, p), ConfigurationID: configuration, MaxConcurrent: 1, MaxTasks: 16, Steps: []DramaTaskPlanStepReport{}}
	completed := map[string]bool{}
	proofs := map[string]string{}
	for _, step := range p.Steps {
		row := DramaTaskPlanStepReport{LocalID: step.LocalID, TaskType: step.TaskType, DependsOn: step.DependsOn, Status: "ready", Issues: []DramaTaskPlanIssue{}}
		if step.OutputRef != nil {
			digest, proofErr := r.dramaTaskPlanOutputTx(ctx, tx, scope, p, step, out.IntentDigest)
			if proofErr != nil {
				return out, proofErr
			}
			// Completed artifacts keep their original immutable definition. A
			// producer stop forbids future sends, not review of an existing result.
			row.Status = "completed"
			completed[step.LocalID] = true
			proofs[step.LocalID] = digest
			out.Steps = append(out.Steps, row)
			continue
		}
		if isPrivateCreativeTextTask(step.TaskType) {
			row.Status = "unavailable"
			row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_TASK_UNAVAILABLE", "此计划入口尚未接入专业岗位，请使用原开发者岗位入口"})
		} else {
			policy, policyErr := resolveDramaPreparePolicyTx(ctx, tx, scope, p.TargetObjectID, step.TaskType)
			if policyErr != nil {
				issue, known := dramaTaskPlanKnownIssue(policyErr)
				if !known {
					return out, policyErr
				}
				row.Status = "unavailable"
				row.Issues = append(row.Issues, issue)
			} else {
				policy.ConfigurationID = configuration
				row.Policy = &policy
			}
		}
		if p.PlanID != "" && row.Status == "ready" {
			var original bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id WHERE t.plan_id=$1 AND b.binding->'planOrigin'->>'intentDigest'=$2 AND b.binding->'planOrigin'->>'localId'=$3)`, p.PlanID, out.IntentDigest, step.LocalID).Scan(&original); err != nil {
				return out, err
			}
			if original {
				row.Status = "needs_input"
				row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_ORIGINAL_TASK_REQUIRED", "这一步已有原任务，请先核对原身份并附入其真实产物，不能重新派发"})
			}
		}
		out.Steps = append(out.Steps, row)
	}
	for i, step := range p.Steps {
		row := &out.Steps[i]
		if row.Status == "completed" {
			for _, dep := range step.DependsOn {
				if !completed[dep] {
					return out, invocationError("DRAMA_PLAN_OUTPUT_INVALID", "已完成工序仍须保留其原上游真实产物")
				}
			}
		}
		if row.Status != "ready" {
			continue
		}
		waiting := false
		for _, dep := range step.DependsOn {
			if !completed[dep] {
				waiting = true
			}
		}
		if waiting {
			row.Status = "waiting_dependency"
			row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_DEPENDENCY_PENDING", "上游需提供本计划原工序当前代次的真实产物"})
			continue
		}
		switch step.TaskType {
		case "episode.draft", "episode.revise":
			if len(step.DependsOn) > 0 {
				row.Status = "needs_input"
				row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_REWORK_INPUT_REQUIRED", "依赖审核的返工须从原问题与返工回执入口继续"})
			}
		case "script.audit":
			if len(step.DependsOn) != 1 {
				row.Status = "needs_input"
				row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_CANDIDATE_REQUIRED", "审核须明确依赖一个已完成写作工序"})
				continue
			}
			var producer *DramaTaskPlanStep
			for j := range p.Steps {
				if p.Steps[j].LocalID == step.DependsOn[0] {
					producer = &p.Steps[j]
				}
			}
			if producer == nil || producer.OutputRef == nil || (producer.TaskType != "episode.draft" && producer.TaskType != "episode.revise") {
				row.Status = "needs_input"
				row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_CANDIDATE_REQUIRED", "审核只读取上游原写作候选"})
				continue
			}
			if _, err = r.MaterializeDramaCandidateTx(ctx, tx, plan, producer.OutputRef.ArtifactID); err != nil {
				return out, err
			}
			row.CandidateArtifactID = producer.OutputRef.ArtifactID
		case "shot.plan":
			// Current policy resolution already proves a real structured script
			// and freezes the same director capability/source as the dedicated
			// entry. A proposed upstream candidate is never adopted implicitly.
			if len(step.DependsOn) > 0 {
				row.Status = "needs_input"
				row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_ADOPTED_SOURCE_REQUIRED", "导演规划只读取当前结构化原稿；请先从原入口审核并明确采用上游结果，再重新核对计划"})
			}
		default:
			row.Status = "needs_input"
			row.Issues = append(row.Issues, DramaTaskPlanIssue{"DRAMA_PLAN_DEDICATED_INPUT_REQUIRED", "此工序还需原复验问题或已采用来源，请从对应原入口继续"})
		}
	}
	// CapturedAt is observation time, not source identity. Constraints and source
	// properties still participate, including edits that did not bump revision.
	sourceDigest := dramaHash(map[string]any{"objectId": frozen.ObjectID, "revision": frozen.ObjectRevision, "type": frozen.Type, "content": frozen.Content, "properties": frozen.Properties, "constraints": frozen.Constraints, "resources": sourceResources})
	if !dramaPlanHash.MatchString(sourceDigest) || !dramaPlanHash.MatchString(out.ProposalDigest) || !dramaPlanHash.MatchString(out.IntentDigest) {
		return out, invocationError("DRAMA_PLAN_SOURCE_UNSUPPORTED", "当前来源不能形成完整可靠摘要，请保留要求从原入口核对")
	}
	out.ValidationDigest = dramaHash(map[string]any{"scope": invocationIdentity(scope), "report": out, "sourceDigest": sourceDigest, "outputProofs": proofs})
	return out, nil
}

func (r *Repository) dramaTaskPlanOutputTx(ctx context.Context, tx pgx.Tx, scope Scope, p DramaTaskPlanProposal, step DramaTaskPlanStep, intent string) (string, error) {
	ref := step.OutputRef
	var raw, report, frozenJSON []byte
	var taskType, target, goal, control, state, runState string
	err := tx.QueryRow(ctx, `SELECT b.binding,a.report,b.task_type,t.spec->>'targetObjectId',t.spec->>'goal',t.control,t.state,r.state,t.frozen FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id AND t.generation=a.generation AND t.run_id=a.run_id JOIN runtime_runs r ON r.id=a.run_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=t.generation WHERE a.id=$1 AND a.task_id=$2 AND a.generation=$3 AND t.plan_id=$4 AND a.kind='drama.role.result' AND a.contract_passed AND a.disposition IN('delivered','accepted')`, ref.ArtifactID, ref.TaskID, ref.Generation, p.PlanID).Scan(&raw, &report, &taskType, &target, &goal, &control, &state, &runState, &frozenJSON)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		return "", invocationError("DRAMA_PLAN_OUTPUT_INVALID", "上游产物缺少本计划当前代次的真实完成记录")
	}
	var binding DramaTaskBinding
	if err = json.Unmarshal(raw, &binding); err != nil {
		return "", err
	}
	if binding.PlanOrigin == nil || binding.PlanOrigin.SchemaVersion != 1 || binding.PlanOrigin.IntentDigest != intent || binding.PlanOrigin.LocalID != step.LocalID || binding.TaskID != ref.TaskID || binding.Generation != ref.Generation || taskType != step.TaskType || target != p.TargetObjectID || goal != step.Goal || control != "" || state == "blocked" || state == "cancelled" || State(runState) != Succeeded {
		return "", invocationError("DRAMA_PLAN_OUTPUT_INVALID", "产物不是所提工序原计划意图下的有效当前结果")
	}
	var original ProductionFrozen
	if err = json.Unmarshal(frozenJSON, &original); err != nil {
		return "", err
	}
	current, resources, err := dramaSourceResourcesTx(ctx, tx, scope, p.TargetObjectID, p.ExpectedObjectRevision)
	if err != nil {
		return "", err
	}
	if !sameProductionSource(original, current) || len(binding.Resources) == 0 || len(resources) == 0 || dramaHash(binding.Resources[0]) != dramaHash(resources[0]) {
		return "", invocationError("DRAMA_PLAN_OUTPUT_INVALID", "上游产物所用正文或保护项已经变化，请沿原任务核对")
	}
	digest := dramaHash(map[string]any{"ref": ref, "inputDigest": binding.InputDigest, "report": json.RawMessage(report)})
	if !dramaPlanHash.MatchString(digest) {
		return "", invocationError("DRAMA_PLAN_OUTPUT_INVALID", "原产物缺少可靠摘要，不能证明上游完成")
	}
	return digest, nil
}

func (r *Repository) checkDramaTaskPlanSelectionTx(ctx context.Context, tx pgx.Tx, scope Scope, in DramaPrepareRequest, configuration string) (*DramaTaskPlanOrigin, error) {
	if in.PlanSelection == nil {
		return nil, nil
	}
	if err := validateDramaTaskPlanSelection(in); err != nil {
		return nil, err
	}
	selection := in.PlanSelection
	report, err := r.validateDramaTaskPlanTx(ctx, tx, scope, selection.Proposal, configuration)
	if err != nil {
		return nil, err
	}
	if report.ValidationDigest != selection.ValidationDigest {
		return nil, invocationError("DRAMA_PLAN_VALIDATION_STALE", "计划、来源或当前能力已变化，请保留要求重新校验")
	}
	for _, step := range report.Steps {
		if step.LocalID == selection.SelectedLocalID && step.Status == "ready" && step.Policy != nil && step.Policy.PolicyDigest == in.ExpectedPolicyDigest && step.CandidateArtifactID == in.CandidateArtifactID {
			return &DramaTaskPlanOrigin{SchemaVersion: 1, IntentDigest: report.IntentDigest, ProposalDigest: report.ProposalDigest, ValidationDigest: report.ValidationDigest, LocalID: step.LocalID}, nil
		}
	}
	return nil, invocationError("DRAMA_PLAN_SELECTION_INVALID", "所选工序还不满足原任务准备条件")
}
