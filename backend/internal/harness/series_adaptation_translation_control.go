package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func seriesTranslationDispatchesTx(ctx context.Context, tx pgx.Tx, id string) ([]ProductionDispatch, error) {
	rows, e := tx.Query(ctx, `SELECT pin FROM series_adaptation_generations WHERE invocation_id=$1 AND kind='translation' AND state IN('queued','running','unknown') ORDER BY created_at,operation_id`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []ProductionDispatch{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		var p SeriesTranslationPreviewV1
		if json.Unmarshal(raw, &p) != nil || validateSeriesTranslationPreview(p) != nil || p.Request.InvocationID != id {
			return nil, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿代次无法核对")
		}
		out = append(out, seriesTranslationDispatch(p))
	}
	return out, rows.Err()
}
func (a *Activities) reconcileSeriesTranslationsTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) ([]ProductionDispatch, error) {
	list, e := seriesTranslationDispatchesTx(ctx, tx, p.ID)
	if e != nil {
		return nil, e
	}
	out := []ProductionDispatch{}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	capacity := p.Spec.MaxConcurrent - len(active)
	for _, d := range list {
		run, _, e := originalSeriesTranslationTx(ctx, tx, p, d)
		if e != nil {
			return nil, e
		}
		run, e = applyRuntimeInputsTx(ctx, tx, run.ID)
		if e != nil {
			return nil, e
		}
		if _, e = a.settleSeriesTranslationTx(ctx, tx, p, d, false); e != nil {
			return nil, e
		}
		run, state, e := originalSeriesTranslationTx(ctx, tx, p, d)
		if e != nil {
			return nil, e
		}
		if active[run.ID] || capacity <= 0 || p.Control != "" || run.Control != "" || (state != "queued" && state != "running") || run.State.Terminal() || run.State == WaitingExternal || run.State == Interrupted || run.State == Paused || run.State == WaitingInput {
			continue
		}
		if e = a.Repo.checkSeriesTranslationSourceTx(ctx, tx, run); e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='running',reason='',updated_at=now() WHERE operation_id=$1`, d.Domain.OperationID); e != nil {
			return nil, e
		}
		if e = productionRunState(ctx, tx, run.ID, Running, ""); e != nil {
			return nil, e
		}
		out = append(out, d)
		capacity--
	}
	return out, nil
}

// Controls enter the existing Run input/outbox journal. They never change the
// original payload or allocate a new generation, and unknown cannot resume.
func (r *Repository) applySeriesTranslationControlTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in SeriesControlV1) error {
	if in.Kind == "recover-local" {
		return nil
	}
	list, e := seriesTranslationDispatchesTx(ctx, tx, p.ID)
	if e != nil {
		return e
	}
	for _, d := range list {
		run, _, e := originalSeriesTranslationTx(ctx, tx, p, d)
		if e != nil {
			return e
		}
		if run.State.Terminal() {
			continue
		}
		unknown, e := invocationUnresolved(ctx, tx, run.ID)
		if e != nil {
			return e
		}
		if in.Kind == "resume" {
			if unknown || run.State == WaitingExternal || run.State == Interrupted {
				return invocationError("SERIES_TRANSLATION_UNKNOWN", "原译稿外部结果仍待核对，不能重新派发")
			}
			if e = r.checkSeriesTranslationSourceTx(ctx, tx, run); e != nil {
				return e
			}
		}
		kind := in.Kind
		if kind == "end" {
			kind = "cancel"
		}
		message := domain.SeriesAdaptationDerivedIDV1(in.OperationID, "runtime-control", run.ID)
		input := Input{MessageID: message, RunID: run.ID, Kind: kind, Text: in.Reason, ExpectedPlanRevision: run.PlanRevision}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,$3,$4,$5)`, message, run.ID, kind, in.Reason, run.PlanRevision); e != nil {
			return e
		}
		if e = appendEvent(ctx, tx, run.ID, "input.received", input); e != nil {
			return e
		}
		if in.Kind != "resume" {
			if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET control=$2,revision=revision+1,updated_at=now() WHERE id=$1`, run.ID, kind); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, run.ID, message); e != nil {
			return e
		}
		if in.Kind == "end" && !unknown && (run.State == Queued || run.State == Paused) {
			if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET state='cancelled',reason=$2,revision=revision+1 WHERE id=$1 AND NOT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID, in.Reason); e != nil {
				return e
			}
		}
	}
	return nil
}
