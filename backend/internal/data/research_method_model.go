package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// The caller owns the original Production parent before project/member locks.
// Only the persisted action's exact Run may be excluded from the pending fence.
func ResearchMethodModelMaterialTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.ResearchMethodModelRequestV1, originalRun string) (ResearchMethodRecordV1, domain.ResearchMethodModelMaterialV1, error) {
	var r ResearchMethodRecordV1
	var material domain.ResearchMethodModelMaterialV1
	if e := in.Validate(); e != nil {
		return r, material, e
	}
	if originalRun != "" {
		var matches bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_generations WHERE run_id=$1 AND invocation_id=$2 AND action_id=$3 AND source_digest=$4 AND state IN('queued','running'))`, originalRun, in.Action.InvocationID, in.Action.MessageID, in.Action.SourcesDigest).Scan(&matches); e != nil {
			return r, material, e
		}
		if !matches {
			return r, material, domain.E("research_model_changed", "原运行不属于此模型请求，不能排除其他未决结果")
		}
	}
	action := in.Action
	if originalRun != "" {
		current, e := ResearchMethodRecordTx(ctx, tx, p, project, in.Action.BranchID, in.Action.InvocationID, true)
		if e != nil {
			return r, material, e
		}
		if current.WorkingDigest != in.WorkingDigest || current.CurrentPlan.SourcesDigest != in.Action.SourcesDigest {
			return r, material, domain.E("research_model_changed", "原模型内容或来源已变化")
		}
		action.ExpectedRevision = current.Revision
	}
	r, e := researchMethodReadyExceptRunTx(ctx, tx, p, project, action, originalRun)
	if e != nil {
		return r, material, e
	}
	if e = researchActualDraftTx(ctx, tx, p, project, in.Action.BranchID, r.Working); e != nil {
		return r, material, e
	}
	material, e = domain.CompileResearchMethodModelMaterialV1(r.CurrentPlan, r.Working, in)
	return r, material, e
}
