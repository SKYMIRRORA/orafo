package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

// Saved text is not a capability to read a revoked original. Recovery verifies
// the source pins of the requested historical operation as well as today's plan.
func VerifyResearchMethodReadPlanTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, plan domain.ResearchMethodInitialPlanV1) error {
	actual, e := ResolveResearchMethodSourcesTx(ctx, tx, p, project, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: branch, Sources: plan.Input.Sources, NoSources: plan.Input.NoSources})
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual.Sources, plan.Sources) {
		return domain.E("research_source_changed", "原资料版本或选区已无法核对，不能显示缓存正文")
	}
	return nil
}
func (s *Store) CheckResearchMethodReadSources(ctx context.Context, p Principal, project, branch, id string, revision int64) error {
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	record, e := ResearchMethodRecordTx(ctx, tx, p, project, branch, id, false)
	if e != nil {
		return e
	}
	plans := []domain.ResearchMethodInitialPlanV1{record.InitialPlan, record.CurrentPlan}
	if revision > 0 && revision != record.Revision {
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT current_plan FROM research_method_revisions WHERE invocation_id=$1 AND revision=$2`, id, revision).Scan(&raw); e != nil {
			return researchSourceLookupError(e)
		}
		var plan domain.ResearchMethodInitialPlanV1
		if e = json.Unmarshal(raw, &plan); e != nil {
			return e
		}
		plans = append(plans, plan)
	}
	seen := map[string]bool{}
	for _, plan := range plans {
		if seen[plan.Digest] {
			continue
		}
		seen[plan.Digest] = true
		if e = VerifyResearchMethodReadPlanTx(ctx, tx, p, project, branch, plan); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return researchMethodSourceAccess(ctx, s.Pool, p, project, branch)
}
