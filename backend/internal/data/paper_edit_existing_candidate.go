package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only a current, authorized plan may produce a candidate snapshot. HTTP never
// accepts a snapshot. This transaction is read-only and shares one snapshot for
// source/plan verification and the candidate graph.
func (s *Store) PaperExistingCandidate(ctx context.Context, p Principal, project string, plan domain.PaperExistingPlan) (domain.Snapshot, error) {
	var snap domain.Snapshot
	if plan.Scope.ProjectID != project || plan.Scope.WorkspaceID != p.WorkspaceID || plan.Scope.ActorID != p.UserID || plan.Scope.BranchID != plan.Request.BranchID {
		return snap, domain.E("scope_mismatch", "候选计划不属于当前身份")
	}
	if e := domain.ValidatePaperExistingRequest(plan.Request); e != nil {
		return snap, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return snap, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return snap, e
	}
	defer tx.Rollback(ctx)
	in, e := loadPaperExisting(ctx, tx, p, project, plan.Request)
	if e != nil {
		return snap, e
	}
	current, e := buildPaperExisting(in, plan.Request)
	if e != nil {
		return snap, e
	}
	a, _ := json.Marshal(plan)
	b, _ := json.Marshal(current.Plan)
	if !sameTextRevisionJSON(a, b) {
		return snap, domain.E("paper_existing_changed", "候选计划已变化，请重新预览")
	}
	snap, e = snapshot(ctx, tx, project, plan.Request.BranchID)
	if e != nil {
		return snap, e
	}
	for _, pair := range []struct {
		kind string
		rr   *[]domain.Row
	}{{"clip", &snap.Clips}, {"caption", &snap.Captions}} {
		next := map[string]domain.Row{}
		for _, r := range *pair.rr {
			next[domain.String(r, "id")] = r
		}
		for _, ch := range current.Plan.Changes {
			if ch.ResourceType != pair.kind {
				continue
			}
			if ch.After == nil {
				delete(next, ch.ResourceID)
			} else {
				next[ch.ResourceID] = API(ch.After)
			}
		}
		*pair.rr = []domain.Row{}
		for _, id := range paperExistingKeys(next) {
			*pair.rr = append(*pair.rr, next[id])
		}
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.Snapshot{}, e
	}
	return snap, tx.Commit(ctx)
}
