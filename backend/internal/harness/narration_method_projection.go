package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type NarrationMethodWorkspaceV1 struct {
	AcceptedMix        *domain.NarrationAcceptedMixV1              `json:"acceptedMix,omitempty"`
	Alignments         []NarrationSentenceAlignmentV1              `json:"alignments,omitempty"`
	OriginalTranscript *domain.NarrationMethodTranscriptSnapshotV1 `json:"originalTranscript,omitempty"`
	Text               *domain.NarrationTextDraftV1                `json:"text"`
	TextAcceptedDigest string                                      `json:"textAcceptedDigest"`
}
type NarrationSentenceAlignmentV1 = domain.NarrationSentenceAlignmentV1
type NarrationMethodInvocationV1 struct {
	Usage             NarrationBudgetUsageV1               `json:"usage"`
	Generations       []NarrationGenerationV1              `json:"generations"`
	Packages          []NarrationPackageResultV1           `json:"packages"`
	CurrentAlignments []domain.NarrationCurrentAlignmentV1 `json:"currentAlignments"`
	SchemaVersion     int                                  `json:"schemaVersion"`
	Kind              string                               `json:"kind"`
	InvocationID      string                               `json:"invocationId"`
	Revision          int64                                `json:"revision"`
	Stage             string                               `json:"stage"`
	Plan              domain.NarrationMethodInitialPlanV1  `json:"plan"`
	Workspace         NarrationMethodWorkspaceV1           `json:"workspace"`
	RunID             string                               `json:"runId"`
	RunState          State                                `json:"runState"`
	Control           string                               `json:"control"`
	ReadOnly          bool                                 `json:"readOnly"`
	Admission         *NarrationMethodAdmissionV1          `json:"admission"`
}

func (r *Repository) NarrationMethodInvocation(ctx context.Context, scope Scope, id string) (NarrationMethodInvocationV1, error) {
	var out NarrationMethodInvocationV1
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("NARRATION_METHOD_INVALID", "原制作身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor, role string
	var plan, draft []byte
	e = tx.QueryRow(ctx, `SELECT n.actor_id::text,n.revision,n.stage,n.plan,n.draft,p.run_id,r.state,p.control,m.role FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id JOIN runtime_runs r ON r.id=p.run_id JOIN memberships m ON m.workspace_id=n.workspace_id AND m.user_id=$5 AND m.disabled_at IS NULL WHERE n.invocation_id=$1 AND n.workspace_id=$2 AND n.project_id=$3 AND n.branch_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&actor, &out.Revision, &out.Stage, &plan, &draft, &out.RunID, &out.RunState, &out.Control, &role)
	if e != nil {
		return out, e
	}
	if json.Unmarshal(plan, &out.Plan) != nil || json.Unmarshal(draft, &out.Workspace) != nil || out.Plan.InvocationID != id || out.Plan.Source.Scope.ProjectID != scope.ProjectID || out.Plan.Source.Scope.BranchID != scope.BranchID || out.Plan.Source.Scope.WorkspaceID != scope.WorkspaceID || out.Plan.Source.Scope.ActorID != actor {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白来源或草稿记录不完整")
	}
	verified, e := domain.CompileNarrationMethodInitialPlanV1(id, out.Plan.Input, out.Plan.Source, out.Plan.Budget, out.Plan.MaxConcurrent)
	if e != nil || verified.Digest != out.Plan.Digest {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白计划无法核对")
	}
	if out.Workspace.Text != nil && out.Workspace.Text.SourceDigest != out.Plan.SourceDigest {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原文字稿来源不一致")
	}
	out.SchemaVersion, out.Kind, out.InvocationID = 1, "narration-method-invocation", id
	out.ReadOnly = actor != scope.ActorID || (role != "owner" && role != "editor")
	if actor == scope.ActorID {
		v, e := scanNarrationAdmission(tx.QueryRow(ctx, `SELECT `+narrationAdmissionColumns+` FROM narration_method_admissions WHERE invocation_id=$1`, id))
		if e != nil {
			return out, e
		}
		if v.Scope != invocationIdentity(scope) || v.State != "accepted" {
			return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原制作没有完整受理证明")
		}
		out.Admission = &v
	}
	out.CurrentAlignments, e = data.ReadNarrationCurrentAlignmentsTx(ctx, tx, out.Plan, out.Workspace.OriginalTranscript, out.Workspace.Alignments)
	if e != nil {
		return out, e
	}
	if e = readNarrationResultsTx(ctx, tx, &out); e != nil {
		return out, e
	}
	// Authorized collaborators see the work but never another actor's admission
	// canonical request. Deleted/currently inaccessible projects were checked first.
	if e = tx.Commit(ctx); e != nil && !errors.Is(e, pgx.ErrTxClosed) {
		return NarrationMethodInvocationV1{}, e
	}
	return out, nil
}
