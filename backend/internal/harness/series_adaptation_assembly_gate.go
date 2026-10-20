package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

func seriesAssemblyDispatch(preview SeriesAssemblyRenderPreviewV1) ProductionDispatch {
	r := preview.Request
	item := domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "assembly", r.VariantKey)
	return ProductionDispatch{TaskID: item, RunID: domain.SeriesAdaptationDerivedIDV1(r.OperationID, "run", "assembly"), Generation: r.Generation, ExecutionKind: "local-recipe", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: r.InvocationID, OperationID: r.OperationID, ItemID: item}}
}

func (s *SeriesLocal) assemblyGateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch) (out seriesAssemblyPrepared, run Run, state string, e error) {
	if s == nil || p.DomainProfile == nil || p.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || p.DomainProfile.InvocationID != p.ID || in.Domain == nil || in.Domain.InvocationID != p.ID || in.Domain.Kind != domain.SeriesAdaptationProfileV1 || in.ExecutionKind != "local-recipe" || in.Provider {
		return out, run, state, invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地制作身份不一致")
	}
	if e = projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return
	}
	if e = validateBranch(ctx, tx, p.Scope, true); e != nil {
		return
	}
	var raw []byte
	var runID, item, digest string
	var generation int
	e = tx.QueryRow(ctx, `SELECT pin,run_id,item_id::text,generation,state,source_digest FROM series_adaptation_generations WHERE operation_id=$1 AND invocation_id=$2 AND kind='assembly'`, in.Domain.OperationID, p.ID).Scan(&raw, &runID, &item, &generation, &state, &digest)
	if e != nil {
		return
	}
	var preview SeriesAssemblyRenderPreviewV1
	if json.Unmarshal(raw, &preview) != nil || validateSeriesAssemblyRenderPreview(preview) != nil || !reflect.DeepEqual(seriesAssemblyDispatch(preview), in) || runID != in.RunID || item != in.TaskID || generation != in.Generation || digest != preview.Digest || preview.Scope != invocationIdentity(p.Scope) {
		e = invocationError("SERIES_RENDER_UNVERIFIABLE", "原代次与固定完整预览不一致")
		return
	}
	run, e = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.RunID))
	if e != nil {
		return
	}
	if run.ProductionDomain == nil || *run.ProductionDomain != (ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: p.ID, OperationID: in.Domain.OperationID, ItemID: in.TaskID, Generation: in.Generation, SourceDigest: digest}) || run.Modality != "local" || invocationIdentity(run.Scope) != invocationIdentity(p.Scope) {
		e = invocationError("SERIES_RENDER_UNVERIFIABLE", "原任务不属于此本地代次")
		return
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return
	}
	if (p.Control != "" && state != "running") || run.Control != "" {
		e = invocationError("SERIES_RENDER_CONTROLLED", "原本地制作已暂停或结束；未创建新候选")
		return
	}
	out, e = s.prepareSeriesAssemblyModeTx(ctx, tx, p.Scope, preview.Request, true)
	if e != nil {
		return
	}
	if !reflect.DeepEqual(out.preview, preview) {
		e = invocationError("SERIES_RENDER_CONFLICT", "原固定渲染资料改变，不能替换原输入")
		return
	}
	output := ""
	for _, v := range out.record.Plan.Variants {
		if v.Key == preview.Request.VariantKey {
			output = domain.SeriesSpeechEntityIDV1(p.ID, preview.Request.VariantKey)
		}
	}
	if len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != output {
		e = invocationError("SERIES_RENDER_UNVERIFIABLE", "原输出位置不一致")
		return
	}
	var attempt bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&attempt)
	if e == nil && attempt {
		e = invocationError("SERIES_RENDER_UNVERIFIABLE", "本地制作不能消费外部请求")
	}
	return
}
func (s *SeriesLocal) assemblyGate(ctx context.Context, in ProductionDispatch) (seriesAssemblyPrepared, Run, string, error) {
	var empty seriesAssemblyPrepared
	if s == nil {
		return empty, Run{}, "", invocationError("SERIES_RENDER_UNAVAILABLE", "固定本地渲染未配置")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return empty, Run{}, "", e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.Domain.InvocationID); e != nil {
		return empty, Run{}, "", e
	}
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return empty, Run{}, "", e
	}
	return s.assemblyGateTx(ctx, tx, p, in)
}
