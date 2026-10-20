package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

// These two paths only retain original outcomes or stop unstarted tasks. They
// require persisted parent/child identity, but do not grant authoring rights
// after revocation and cannot render, adopt, read media, or dispatch a provider.
func seriesOriginalLocalTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch) (Run, string, error) {
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || p.DomainProfile.InvocationID != p.ID || in.Domain == nil || in.Domain.InvocationID != p.ID {
		return Run{}, "", invocationError("SERIES_RENDER_UNVERIFIABLE", "原父任务证明不完整")
	}
	var raw []byte
	var state, runID, kind string
	if e := tx.QueryRow(ctx, `SELECT pin,state,run_id,kind FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND kind IN('board','video','assembly')`, p.ID, in.Domain.OperationID).Scan(&raw, &state, &runID, &kind); e != nil {
		return Run{}, "", e
	}
	dispatch, digest, e := seriesLocalDispatch(kind, raw)
	var identity struct {
		Scope SkillInvocationScopeV1 `json:"scope"`
	}
	if e != nil || json.Unmarshal(raw, &identity) != nil || identity.Scope != invocationIdentity(p.Scope) || !reflect.DeepEqual(dispatch, in) || runID != in.RunID {
		return Run{}, "", invocationError("SERIES_RENDER_UNVERIFIABLE", "原代次与完整派发证明不一致")
	}
	r, e := scanRun(tx.QueryRow(ctx, "SELECT "+runColumns+" FROM runtime_runs WHERE id=$1", runID))
	if e != nil {
		return r, state, e
	}
	want := ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: p.ID, OperationID: in.Domain.OperationID, ItemID: in.TaskID, Generation: in.Generation, SourceDigest: digest}
	if r.ProductionDomain == nil || *r.ProductionDomain != want || r.Modality != "local" || invocationIdentity(r.Scope) != invocationIdentity(p.Scope) {
		return Run{}, "", invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地任务范围不一致")
	}
	return r, state, nil
}
func settleSeriesInterruptedTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, reason string) (ProductionTick, error) {
	r, state, e := seriesOriginalLocalTx(ctx, tx, p, in)
	if e != nil {
		return ProductionTick{}, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	if e = productionRunState(ctx, tx, r.ID, Interrupted, reason); e != nil {
		return ProductionTick{}, e
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='unknown',reason=$2,updated_at=now() WHERE operation_id=$1`, in.Domain.OperationID, reason); e != nil {
		return ProductionTick{}, e
	}
	return ProductionTick{}, tx.Commit(ctx)
}
func (a *Activities) reconcileSeriesEndingTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	v, e := seriesInvocationTx(ctx, tx, p.ID)
	if e != nil {
		return out, e
	}
	if v.Scope != invocationIdentity(p.Scope) || (v.Control != "ending" && v.Control != "ended") {
		return out, invocationError("SERIES_CONTROL_UNVERIFIABLE", "原结束意图与父任务不一致")
	}
	if _, e = reconcileSeriesASRTx(ctx, tx, p); e != nil {
		return out, e
	}
	if _, e = a.reconcileSeriesTranslationsTx(ctx, tx, p, in); e != nil {
		return out, e
	}
	if _, e = a.reconcileSeriesSoundsTx(ctx, tx, p, in); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT kind,pin FROM series_adaptation_generations WHERE invocation_id=$1 AND kind IN('board','video','assembly') AND state='queued'`, p.ID)
	if e != nil {
		return out, e
	}
	queued := []ProductionDispatch{}
	for rows.Next() {
		var raw []byte
		var kind string
		if e = rows.Scan(&kind, &raw); e != nil {
			rows.Close()
			return out, e
		}
		dispatch, _, e := seriesLocalDispatch(kind, raw)
		if e != nil {
			rows.Close()
			return out, e
		}
		queued = append(queued, dispatch)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	for _, dispatch := range queued {
		run, _, e := seriesOriginalLocalTx(ctx, tx, p, dispatch)
		if e != nil {
			return out, e
		}
		if active[run.ID] || run.State != Queued {
			continue
		}
		var external bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&external); e != nil {
			return out, e
		}
		if external {
			return out, invocationError("SERIES_CONTROL_UNVERIFIABLE", "原本地任务含不能丢弃的外部记录")
		}
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='cancelled',reason='用户结束制作，原任务尚未派发',updated_at=now() WHERE operation_id=$1`, dispatch.Domain.OperationID); e != nil {
			return out, e
		}
		if e = productionRunState(ctx, tx, run.ID, Cancelled, "本次制作已明确结束；未派发"); e != nil {
			return out, e
		}
	}
	var unresolved bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown')) OR EXISTS(SELECT 1 FROM series_adaptation_actions WHERE invocation_id=$1 AND state='received') OR EXISTS(SELECT 1 FROM runtime_attempts a JOIN series_adaptation_generations g ON g.run_id=a.run_id WHERE g.invocation_id=$1 AND a.status IN('dispatching','accepted_pending','unknown_outcome')) OR EXISTS(SELECT 1 FROM runtime_budget b JOIN series_adaptation_generations g ON g.run_id=b.run_id WHERE g.invocation_id=$1 AND b.status='reserved')`, p.ID).Scan(&unresolved); e != nil {
		return out, e
	}
	if unresolved || len(in.ActiveRuns) > 0 {
		out.Reason = "结束请求已受理，原任务仍需核对；已有成果保留"
		if e = productionRunState(ctx, tx, p.RunID, WaitingExternal, out.Reason); e != nil {
			return out, e
		}
	} else {
		out.Done = true
		out.Reason = "本次制作已结束，已有成果与全部原记录保留"
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_invocations SET control='ended',updated_at=now() WHERE invocation_id=$1`, p.ID); e != nil {
			return out, e
		}
		if e = productionRunState(ctx, tx, p.RunID, Cancelled, out.Reason); e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}
