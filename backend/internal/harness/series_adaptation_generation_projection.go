package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

// Current execution facts are separate from immutable creation receipts and
// from an author's later quality decision. A successful Run is not adoption.
type SeriesBoardGenerationV1 struct {
	OperationID string                     `json:"operationId"`
	VariantKey  string                     `json:"variantKey"`
	ItemID      string                     `json:"itemId"`
	Generation  int                        `json:"generation"`
	RunID       string                     `json:"runId"`
	RunState    State                      `json:"runState"`
	State       string                     `json:"state"`
	Reason      string                     `json:"reason"`
	Preview     SeriesBoardRenderPreviewV1 `json:"preview"`
	Candidate   *SeriesBoardCandidateV1    `json:"candidate"`
	CreatedAt   time.Time                  `json:"createdAt"`
}

func seriesBoardGenerationsTx(ctx context.Context, tx pgx.Tx, parent seriesInvocationRecord) ([]SeriesBoardGenerationV1, error) {
	out := []SeriesBoardGenerationV1{}
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.variant_key::text,g.item_id::text,g.generation,g.run_id,r.state,g.state,g.reason,g.pin,g.result,g.created_at FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.kind='board' ORDER BY g.created_at,g.operation_id`, parent.Plan.InvocationID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v SeriesBoardGenerationV1
		var preview, result []byte
		if e = rows.Scan(&v.OperationID, &v.VariantKey, &v.ItemID, &v.Generation, &v.RunID, &v.RunState, &v.State, &v.Reason, &preview, &result, &v.CreatedAt); e != nil {
			return nil, e
		}
		v.CreatedAt = v.CreatedAt.UTC()
		if json.Unmarshal(preview, &v.Preview) != nil || validateSeriesBoardRenderPreview(v.Preview) != nil || v.Preview.Scope != parent.Scope || v.Preview.Request.InvocationID != parent.Plan.InvocationID || v.Preview.Request.OperationID != v.OperationID || v.Preview.Request.VariantKey != v.VariantKey || v.Preview.Request.Generation != v.Generation || v.RunID != domain.SeriesAdaptationDerivedIDV1(v.OperationID, "run", "board") || v.ItemID != domain.SeriesAdaptationDerivedIDV1(parent.Plan.InvocationID, "board", v.VariantKey) {
			return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "原版次实际制作身份无法核对")
		}
		if len(result) > 0 && string(result) != "null" {
			if json.Unmarshal(result, &v.Candidate) != nil || v.Candidate == nil {
				return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "原画板候选记录无法核对")
			}
		}
		if v.State == "delivered" {
			c := v.Candidate
			if v.RunState != Succeeded || c == nil || c.RunID != v.RunID || !domain.ValidProjectRecipeID(c.TakeID) || !domain.ValidProjectRecipeID(c.AssetID) || !domain.ValidSHA256(c.SHA256) || c.Bytes <= 0 || c.Width != v.Preview.Width || c.Height != v.Preview.Height || c.PreviewDigest != v.Preview.Digest || c.SourceProjectSHA256 != v.Preview.SourceProjectSHA256 {
				return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "原成功候选与实际运行不一致")
			}
		} else if v.Candidate != nil {
			return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "未完成任务不能冒称已产生候选")
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
