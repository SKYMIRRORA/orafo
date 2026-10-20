package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"time"
)

type SeriesAssemblyGenerationV1 struct {
	OperationID string                        `json:"operationId"`
	VariantKey  string                        `json:"variantKey"`
	ItemID      string                        `json:"itemId"`
	Generation  int                           `json:"generation"`
	RunID       string                        `json:"runId"`
	RunState    State                         `json:"runState"`
	State       string                        `json:"state"`
	Reason      string                        `json:"reason"`
	Preview     SeriesAssemblyRenderPreviewV1 `json:"preview"`
	Candidate   *SeriesAssemblyCandidateV1    `json:"candidate"`
	CreatedAt   time.Time                     `json:"createdAt"`
}

func seriesAssemblyGenerationsTx(ctx context.Context, tx pgx.Tx, parent seriesInvocationRecord) ([]SeriesAssemblyGenerationV1, error) {
	out := []SeriesAssemblyGenerationV1{}
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.variant_key::text,g.item_id::text,g.generation,g.run_id,r.state,g.state,g.reason,g.pin,g.result,g.created_at FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.kind='assembly' ORDER BY g.created_at,g.operation_id`, parent.Plan.InvocationID)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var v SeriesAssemblyGenerationV1
		var raw, result []byte
		if e = rows.Scan(&v.OperationID, &v.VariantKey, &v.ItemID, &v.Generation, &v.RunID, &v.RunState, &v.State, &v.Reason, &raw, &result, &v.CreatedAt); e != nil {
			rows.Close()
			return nil, e
		}
		if json.Unmarshal(raw, &v.Preview) != nil || validateSeriesAssemblyRenderPreview(v.Preview) != nil || v.Preview.Scope != parent.Scope || v.Preview.Request.InvocationID != parent.Plan.InvocationID || v.Preview.Request.OperationID != v.OperationID || v.Preview.Request.VariantKey != v.VariantKey || v.Preview.Request.Generation != v.Generation || seriesAssemblyDispatch(v.Preview).RunID != v.RunID || seriesAssemblyDispatch(v.Preview).TaskID != v.ItemID {
			rows.Close()
			return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "原拼接代次无法完整核对")
		}
		if len(result) > 0 && string(result) != "null" {
			if json.Unmarshal(result, &v.Candidate) != nil || v.Candidate == nil {
				rows.Close()
				return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "原拼接结果无法核验")
			}
		}
		v.CreatedAt = v.CreatedAt.UTC()
		out = append(out, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	for i, v := range out {
		if v.State == "delivered" {
			c, e := seriesAssemblyCandidateTx(ctx, tx, invocationScope(parent.Scope), parent.Plan.InvocationID, v.VariantKey, v.OperationID)
			if e != nil {
				return nil, e
			}
			out[i].Candidate = &c
		}
	}
	return out, nil
}
