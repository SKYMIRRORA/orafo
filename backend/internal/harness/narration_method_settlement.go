package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only an already applied, original-actor end receipt permits internal cleanup
// after authoring permission changes. This grants neither HTTP reads, dispatch,
// publication nor adoption; those paths retain their current authority gates.
func narrationSettlementAuthority(ctx context.Context, tx pgx.Tx, p ProductionPlan) error {
	if p.Control != "cancel" {
		if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
			return e
		}
		return validateBranch(ctx, tx, p.Scope, true)
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.NarrationMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return invocationError("NARRATION_METHOD_UNVERIFIABLE", "原结束制作身份无法核验")
	}
	var project string
	if e := tx.QueryRow(ctx, `SELECT id::text FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, p.Scope.ProjectID, p.Scope.WorkspaceID).Scan(&project); e != nil {
		return e
	}
	if e := validateBranch(ctx, tx, p.Scope, true); e != nil {
		return e
	}
	admission, e := scanNarrationAdmission(tx.QueryRow(ctx, `SELECT `+narrationAdmissionColumns+` FROM narration_method_admissions WHERE invocation_id=$1`, p.ID))
	if e != nil {
		return e
	}
	if admission.State != "accepted" || admission.Scope != invocationIdentity(p.Scope) {
		return invocationError("NARRATION_METHOD_UNVERIFIABLE", "原结束制作的受理证明不一致")
	}
	end, e := scanNarrationControl(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE invocation_id=$1 AND kind='control.end' AND state='applied' ORDER BY recorded_at,message_id LIMIT 1`, p.ID))
	if e != nil {
		return e
	}
	if end.Scope != admission.Scope || end.InvocationID != p.ID || end.Control != "cancel" || end.Request == nil || end.Request.SourceDigest != admission.Preview.Plan.SourceDigest {
		return invocationError("NARRATION_METHOD_UNVERIFIABLE", "缺少本制作完整结束证明")
	}
	return nil
}
