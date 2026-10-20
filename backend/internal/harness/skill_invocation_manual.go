package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Manual text uses the existing production handoff and return. It cannot change
// an accepted stage, dispatch a provider, or turn an unknown attempt into a retry.
func validateInvocationManualText(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask, in SkillInvocationInputV1, actor string) error {
	if t.Spec.Recipe != "provider.text" {
		return invocationError("METHOD_MANUAL_TEXT_ONLY", "此操作仅用于人工修改文字候选")
	}
	if in.Kind == "takeover" && t.State != "delivered" {
		return invocationError("METHOD_ARTIFACT_NOT_DELIVERED", "先核对已完成的原文字候选")
	}
	if in.Kind == "return" && (t.State != "human_owned" || t.AssigneeID != actor) {
		return invocationError("HANDOFF_OWNER_REQUIRED", "先由当前操作者接管此阶段")
	}
	var state State
	if e := tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR SHARE`, t.RunID).Scan(&state); e != nil {
		return e
	}
	if !state.Terminal() {
		return invocationError("METHOD_STAGE_NOT_SETTLED", "原制作尚未明确结束，请先核对原任务")
	}
	a, e := scanInvocationAdmission(tx.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, p.ID))
	if e != nil {
		return e
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, a.Request.Request.MethodSelection.InstallID, p.Scope.WorkspaceID, p.Scope.ProjectID))
	if e != nil {
		return e
	}
	if install.Status != "enabled" {
		return invocationError("METHOD_NOT_ENABLED", "方法已停用，原记录保持")
	}
	skill, e := methodSkillTx(ctx, tx, p.Scope, a.Request.Request.SkillRef, true)
	if e != nil {
		return e
	}
	if methodSkillHash(skill) != a.Preview.Compilation.SkillHash {
		return invocationError("METHOD_SOURCE_CONFLICT", "原固定方法内容不匹配")
	}
	if in.Kind == "return" {
		_, e = checkProductionRefs(ctx, tx, p.Scope, t.Spec, []string{in.Ref})
	}
	return e
}
