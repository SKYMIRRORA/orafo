package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// These private references live only in the original author's authoring
// operation. A shared method definition contains only the opaque reference.
type MethodLearningSourcePin struct {
	EvaluationID  string           `json:"evaluationId"`
	TaskID        string           `json:"taskId"`
	Generation    int              `json:"generation"`
	RunID         string           `json:"runId"`
	DefinitionRef creativeteam.Ref `json:"definitionRef"`
	InputDigest   string           `json:"inputDigest"`
	SourceDigest  string           `json:"sourceDigest"`
	ArtifactID    string           `json:"artifactId,omitempty"`
}
type MethodLearningEvidence struct {
	SchemaVersion         int                       `json:"schemaVersion"`
	Scope                 string                    `json:"scope"`
	AuthorID              string                    `json:"authorId"`
	ProjectID             string                    `json:"projectId"`
	BranchID              string                    `json:"branchId"`
	Sources               []MethodLearningSourcePin `json:"sources"`
	DeidentifiedConfirmed bool                      `json:"deidentifiedConfirmed"`
	ReuseRightsConfirmed  bool                      `json:"reuseRightsConfirmed"`
}
type MethodLearningEvidenceRef struct {
	SchemaVersion int    `json:"schemaVersion"`
	OperationID   string `json:"operationId"`
	Digest        string `json:"digest"`
}
type MethodLearningCheck struct {
	Verification     string `json:"verification"`
	SourceCount      int    `json:"sourceCount"`
	EvidenceDigest   string `json:"evidenceDigest"`
	ValidationDigest string `json:"validationDigest"`
}

func methodLearningInvalid() error {
	return invocationError("METHOD_LEARNING_INVALID", "学习来源须明确原作者、同工程固定评价和版本，并确认去敏及本项目复用权利")
}
func methodLearningUnavailable() error {
	return invocationError("METHOD_LEARNING_UNAVAILABLE", "原学习来源或本次复用条件暂不可核对；保留原版本和操作编号，不派发新的请求")
}
func (e MethodLearningEvidence) Validate() error {
	if e.SchemaVersion != 1 || e.Scope != "original_author_project" || !domain.ValidProjectRecipeID(e.AuthorID) || !domain.ValidProjectRecipeID(e.ProjectID) || !domain.ValidProjectRecipeID(e.BranchID) || len(e.Sources) < 1 || len(e.Sources) > 4 || !e.DeidentifiedConfirmed || !e.ReuseRightsConfirmed {
		return methodLearningInvalid()
	}
	seen := map[string]bool{}
	for _, s := range e.Sources {
		if !domain.ValidProjectRecipeID(s.EvaluationID) || seen[s.EvaluationID] || !domain.ValidProjectRecipeID(s.TaskID) || s.Generation < 1 || s.Generation > 9007199254740991 || !domain.ValidProjectRecipeID(s.RunID) || s.DefinitionRef.Kind != creativeteam.DefinitionKind || !creativeteam.ValidRef(s.DefinitionRef) || !domain.ValidSHA256(s.InputDigest) || !domain.ValidSHA256(s.SourceDigest) || s.ArtifactID != "" && !domain.ValidProjectRecipeID(s.ArtifactID) {
			return methodLearningInvalid()
		}
		seen[s.EvaluationID] = true
	}
	return nil
}

// The cross-language digest contract is JSON with recursively sorted object
// keys, original array order and no absent/omitempty members. It is independent
// of Go struct declaration order and never asserts current source availability.
func methodLearningDigest(value any) string {
	var tree any
	if json.Unmarshal(marshal(value), &tree) != nil {
		return ""
	}
	return imageHash(marshal(tree))
}
func MethodLearningEvidenceReference(operationID string, e *MethodLearningEvidence) (*MethodLearningEvidenceRef, error) {
	if e == nil {
		return nil, nil
	}
	if !domain.ValidProjectRecipeID(operationID) {
		return nil, methodLearningInvalid()
	}
	if err := e.Validate(); err != nil {
		return nil, err
	}
	return &MethodLearningEvidenceRef{1, operationID, methodLearningDigest(e)}, nil
}

func methodLearningValidation(skill Skill, validation MethodValidation) error {
	positive, negative := false, false
	for _, example := range skill.Examples {
		positive = positive || example.ExpectValid
		negative = negative || !example.ExpectValid
	}
	if skill.DomainExecution != nil || skill.Execution != nil || !positive || !negative || len(skill.WhenNotToUse) == 0 || strings.TrimSpace(skill.Description) == "" || validation.ProviderCalls != 0 || !validation.Valid || len(validation.Checks) == 0 {
		return invocationError("METHOD_LEARNING_VALIDATION_REQUIRED", "来源晋升只支持有适用边界和实际正反例编译通过的普通方法；此检查不代表创作品质或因果提升")
	}
	for _, check := range validation.Checks {
		if !check.Passed {
			return invocationError("METHOD_LEARNING_VALIDATION_REQUIRED", "方法的确定性检查尚未全部通过，原来源与草稿保留")
		}
	}
	return nil
}

func PrepareMethodLearningEvidenceTx(ctx context.Context, tx pgx.Tx, scope Scope, operationID string, e *MethodLearningEvidence, skill Skill, validation MethodValidation) (*MethodLearningEvidenceRef, *MethodLearningCheck, error) {
	ref, err := MethodLearningEvidenceReference(operationID, e)
	if err != nil || ref == nil {
		return ref, nil, err
	}
	if e.AuthorID != scope.ActorID || e.ProjectID != scope.ProjectID {
		return nil, nil, methodLearningInvalid()
	}
	if err = methodLearningValidation(skill, validation); err != nil {
		return nil, nil, err
	}
	if err = checkMethodLearningSourcesTx(ctx, tx, scope.WorkspaceID, e); err != nil {
		return nil, nil, methodLearningUnavailable()
	}
	return ref, &MethodLearningCheck{Verification: "zero_provider_deterministic_contract_validation_only", SourceCount: len(e.Sources), EvidenceDigest: ref.Digest, ValidationDigest: methodLearningDigest(validation)}, nil
}

func checkMethodLearningSourcesTx(ctx context.Context, tx pgx.Tx, workspace string, e *MethodLearningEvidence) error {
	if err := e.Validate(); err != nil {
		return err
	}
	// A method caller may already hold its target project/plan rows. Never wait
	// for the earlier workspace/source advisory locks from that position. Use
	// exactly the original keys, and release partial acquisitions on refusal by
	// rolling back this savepoint. Successful locks survive to the real commit.
	guard, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer guard.Rollback(ctx)
	if err = checkMethodLearningSourcesLockedTx(ctx, guard, workspace, e); err != nil {
		return err
	}
	return guard.Commit(ctx)
}

func checkMethodLearningSourcesLockedTx(ctx context.Context, tx pgx.Tx, workspace string, e *MethodLearningEvidence) error {
	principal := data.Principal{WorkspaceID: workspace, UserID: e.AuthorID}
	var obtained bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,87711))`, workspace).Scan(&obtained); err != nil || !obtained {
		return methodLearningUnavailable()
	}
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, "memory-scope:"+workspace+":"+e.ProjectID).Scan(&obtained); err != nil || !obtained {
		return methodLearningUnavailable()
	}
	var status, role, branch string
	if err := tx.QueryRow(ctx, `SELECT p.status,m.role,b.id::text FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id AND b.workspace_id=p.workspace_id WHERE p.id::text=$1 AND p.workspace_id::text=$2 AND b.id::text=$3 AND m.user_id::text=$4 AND m.disabled_at IS NULL FOR SHARE OF p,m,b NOWAIT`, e.ProjectID, workspace, e.BranchID, e.AuthorID).Scan(&status, &role, &branch); err != nil || status != "active" || role != "owner" && role != "editor" || branch != e.BranchID {
		return methodLearningUnavailable()
	}
	// Re-entrant original guards authorize the already locked origin identity.
	if err := data.LockKnowledgeReferencesTx(ctx, tx, principal); err != nil {
		return err
	}
	if err := lockMemoryProjectTx(ctx, tx, workspace, e.ProjectID); err != nil {
		return err
	}
	ids := make([]string, 0, len(e.Sources))
	for _, pin := range e.Sources {
		ids = append(ids, pin.EvaluationID)
	}
	originals, err := data.SpecialtyEvaluationEvidenceTx(ctx, tx, principal, e.ProjectID, e.BranchID, ids, false)
	if err != nil || len(originals) != len(e.Sources) {
		return methodLearningUnavailable()
	}
	for i, original := range originals {
		pin := e.Sources[i]
		if original.EvaluationID != pin.EvaluationID || original.TaskID != pin.TaskID || original.Generation != pin.Generation || original.RunID != pin.RunID || original.DefinitionRef != pin.DefinitionRef || original.InputDigest != pin.InputDigest || original.SourceDigest != pin.SourceDigest || original.RunState != "succeeded" && original.RunState != "failed" {
			return methodLearningUnavailable()
		}
		if err = CheckDramaMemoryStateTx(ctx, tx, pin.TaskID, pin.Generation); err != nil {
			return err
		}
		var artifact string
		var unknown int
		var bindingRaw, runRaw []byte
		err = tx.QueryRow(ctx, `SELECT COALESCE(e.artifact_id::text,''),b.binding,r.data,(SELECT count(*) FROM runtime_attempts a WHERE a.run_id=r.id AND a.status IN('unknown_outcome','accepted_pending')) FROM creative_team_evaluations e JOIN drama_agent_task_bindings b ON b.task_id=e.task_id::text AND b.generation=e.generation JOIN runtime_runs r ON r.id=e.run_id::text WHERE e.id::text=$1`, pin.EvaluationID).Scan(&artifact, &bindingRaw, &runRaw, &unknown)
		if err != nil || artifact != pin.ArtifactID || unknown != 0 {
			return methodLearningUnavailable()
		}
		var binding DramaTaskBinding
		var run Run
		if json.Unmarshal(bindingRaw, &binding) != nil || json.Unmarshal(runRaw, &run) != nil || binding.TaskID != pin.TaskID || binding.Generation != pin.Generation || binding.InputDigest != pin.InputDigest || run.ID != pin.RunID || run.Scope.WorkspaceID != workspace || run.Scope.ActorID != e.AuthorID || run.Scope.ProjectID != e.ProjectID || run.Scope.BranchID != e.BranchID || len(run.Scope.ObjectIDs) != 1 {
			return methodLearningUnavailable()
		}
		if err = ValidateDramaKnowledgeSelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], binding.TaskType, run.Goal, binding.KnowledgeSelections, binding.CreativeTeam); err != nil {
			return err
		}
		if err = ValidateDramaMemorySelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], run.Goal, binding.MemorySelections, binding.CreativeTeam); err != nil {
			return err
		}
	}
	return nil
}

// Called by the original method use resolver, including the last Attempt gate.
// This service-only lookup validates the original author's evidence internally;
// it returns no private pins, comments, source bodies or privileged read grant.
func CheckMethodLearningUseTx(ctx context.Context, tx pgx.Tx, scope Scope, skill Skill, ref *MethodLearningEvidenceRef) error {
	if ref == nil {
		return nil
	}
	if ref.SchemaVersion != 1 || !domain.ValidProjectRecipeID(ref.OperationID) || !domain.ValidSHA256(ref.Digest) {
		return methodLearningUnavailable()
	}
	var workspace, project, actor, hash string
	var requestRaw, resultRaw []byte
	err := tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,actor_id::text,request_hash,request,result FROM runtime_skill_authoring_operations WHERE id=$1 FOR SHARE`, ref.OperationID).Scan(&workspace, &project, &actor, &hash, &requestRaw, &resultRaw)
	if err != nil || workspace != scope.WorkspaceID || project != scope.ProjectID {
		return methodLearningUnavailable()
	}
	// Parse the full declared operation to verify its original hash. The small
	// envelope below reads the private extension without leaking it into Skill.
	var original SkillAuthoringOperation
	var result SkillAuthoringResult
	var extension struct {
		Save *struct {
			LearningEvidence *MethodLearningEvidence `json:"learningEvidence"`
		} `json:"save"`
	}
	if json.Unmarshal(requestRaw, &original) != nil || json.Unmarshal(requestRaw, &extension) != nil || json.Unmarshal(resultRaw, &result) != nil || imageHash(marshal(original)) != hash || original.OperationID != ref.OperationID || original.WorkspaceID != workspace || original.ProjectID != project || original.ActorID != actor || original.Kind != "version.save" || original.Save == nil || extension.Save == nil || extension.Save.LearningEvidence == nil {
		return methodLearningUnavailable()
	}
	e := extension.Save.LearningEvidence
	expected, err := MethodLearningEvidenceReference(original.OperationID, e)
	if err != nil || *expected != *ref || e.AuthorID != actor || e.ProjectID != project || original.Save.Skill.ID != skill.ID || original.Save.Skill.Version != skill.Version || result.OperationID != original.OperationID || result.Kind != original.Kind || result.Version.ID != skill.ID || result.Version.Version != skill.Version || result.Version.DefinitionSHA256 != methodSkillHash(skill) || result.Source != nil {
		return methodLearningUnavailable()
	}
	if err = checkMethodLearningSourcesTx(ctx, tx, workspace, e); err != nil {
		return methodLearningUnavailable()
	}
	return nil
}

// Meter can wait after PrepareAttempt. Recheck the fixed method and its current
// source at the final local gate, releasing SQL locks before provider I/O.
func (r *Repository) CheckMethodLearningDispatch(ctx context.Context, run Run, attempt Attempt) error {
	if run.Method == nil || run.Method.DependencyLock.Skill.LearningEvidenceRef == nil {
		return nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = projectAuthoringAuthority(ctx, tx, run.Scope); err != nil {
		return methodLearningUnavailable()
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE NOWAIT`, run.ID))
	if err != nil || current.State != Running || current.Control != "" || current.PlanRevision != run.PlanRevision || !reflect.DeepEqual(current.Scope, run.Scope) || !reflect.DeepEqual(current.Method, run.Method) || attempt.RunID != current.ID {
		return methodLearningUnavailable()
	}
	if err = r.admitMethodAttempt(ctx, tx, current, attempt); err != nil {
		return methodLearningUnavailable()
	}
	return tx.Commit(ctx)
}
