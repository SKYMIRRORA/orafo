package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

func seriesLocalDispatch(kind string, raw []byte) (ProductionDispatch, string, error) {
	switch kind {
	case "assembly":
		var p SeriesAssemblyRenderPreviewV1
		if json.Unmarshal(raw, &p) == nil && validateSeriesAssemblyRenderPreview(p) == nil {
			return seriesAssemblyDispatch(p), p.Digest, nil
		}
	case "board":
		var p SeriesBoardRenderPreviewV1
		if json.Unmarshal(raw, &p) == nil && validateSeriesBoardRenderPreview(p) == nil {
			return seriesDispatch(p), p.Digest, nil
		}
	case "video":
		var p SeriesVideoRenderPreviewV1
		if json.Unmarshal(raw, &p) == nil && validateSeriesVideoRenderPreview(p) == nil {
			return seriesVideoDispatch(p), p.Digest, nil
		}
	}
	return ProductionDispatch{}, "", invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地制作类型与完整计划不一致")
}
func (s *SeriesLocal) localGateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, kind string) (Run, string, error) {
	switch kind {
	case "assembly":
		_, run, state, e := s.assemblyGateTx(ctx, tx, p, in)
		return run, state, e
	case "board":
		_, run, state, e := s.boardGateTx(ctx, tx, p, in)
		return run, state, e
	case "video":
		_, run, state, e := s.videoGateTx(ctx, tx, p, in)
		return run, state, e
	}
	return Run{}, "", invocationError("SERIES_RENDER_UNVERIFIABLE", "本地制作类型无法核验")
}
func (a *Activities) executeSeriesLocal(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if in.Domain == nil {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地制作身份缺失")
	}
	var kind string
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT kind FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND run_id=$3`, in.Domain.InvocationID, in.Domain.OperationID, in.RunID).Scan(&kind); e != nil {
		return ProductionTick{}, e
	}
	switch kind {
	case "assembly":
		return a.executeSeriesAssembly(ctx, in)
	case "board":
		return a.executeSeriesBoard(ctx, in)
	case "video":
		return a.executeSeriesVideo(ctx, in)
	}
	return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地制作类型不受支持")
}
