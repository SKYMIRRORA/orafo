package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type seriesProductionAdapter struct{ a *Activities }

func (s seriesProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	return s.a.reconcileSeriesTx(ctx, tx, p, in)
}
func (s seriesProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if in.ExecutionKind == "creative-run" {
		return s.a.finishSeriesCreative(ctx, in, false)
	}
	return ProductionTick{}, invocationError("SERIES_LOCAL_REQUIRED", "此原画板仅由已固定本地执行器收尾")
}
func (s seriesProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	if in.ExecutionKind == "creative-run" {
		_, e := s.a.finishSeriesCreative(ctx, in, true)
		return e
	}
	_, e := s.a.settleSeriesBoard(ctx, in, nil, "原本地任务中断，请核对保留的原任务", true)
	return e
}

func seriesDispatch(preview SeriesBoardRenderPreviewV1) ProductionDispatch {
	r := preview.Request
	item := domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "board", r.VariantKey)
	return ProductionDispatch{TaskID: item, RunID: domain.SeriesAdaptationDerivedIDV1(r.OperationID, "run", "board"), Generation: r.Generation, ExecutionKind: "local-recipe", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: r.InvocationID, OperationID: r.OperationID, ItemID: item}}
}

func (s *SeriesLocal) boardGateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch) (out seriesBoardPrepared, run Run, state string, e error) {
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
	e = tx.QueryRow(ctx, `SELECT pin,run_id,item_id::text,generation,state,source_digest FROM series_adaptation_generations WHERE operation_id=$1 AND invocation_id=$2 AND kind='board'`, in.Domain.OperationID, p.ID).Scan(&raw, &runID, &item, &generation, &state, &digest)
	if e != nil {
		return
	}
	var preview SeriesBoardRenderPreviewV1
	if json.Unmarshal(raw, &preview) != nil || validateSeriesBoardRenderPreview(preview) != nil || !reflect.DeepEqual(seriesDispatch(preview), in) || runID != in.RunID || item != in.TaskID || generation != in.Generation || digest != preview.Digest || preview.Scope != invocationIdentity(p.Scope) {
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
	out, e = s.prepareSeriesBoardModeTx(ctx, tx, p.Scope, preview.Request, true)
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
			output = v.OutputEntityID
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
func (s *SeriesLocal) boardGate(ctx context.Context, in ProductionDispatch) (seriesBoardPrepared, Run, string, error) {
	var empty seriesBoardPrepared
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
	return s.boardGateTx(ctx, tx, p, in)
}
func (a *Activities) reconcileSeriesTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.Control == "cancel" {
		return a.reconcileSeriesEndingTx(ctx, tx, p, in)
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("SERIES_PACKAGE_UNVERIFIABLE", "原制作父身份不一致")
	}
	var complete bool
	if e := tx.QueryRow(ctx, `SELECT stage='complete' AND EXISTS(SELECT 1 FROM series_adaptation_packages k JOIN commands c ON c.id=k.command_id AND c.undone_by IS NULL WHERE k.invocation_id=n.invocation_id AND k.state='complete') AND NOT EXISTS(SELECT 1 FROM series_adaptation_actions WHERE invocation_id=n.invocation_id AND state='received') AND NOT EXISTS(SELECT 1 FROM series_adaptation_generations WHERE invocation_id=n.invocation_id AND state IN('queued','running','unknown')) FROM series_adaptation_invocations n WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, p.ID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID, p.Scope.ActorID).Scan(&complete); e != nil {
		return out, e
	}
	if complete && len(in.ActiveRuns) == 0 {
		if e := productionRunState(ctx, tx, p.RunID, Succeeded, "全部采用版本与可编辑结果包已明确固定"); e != nil {
			return out, e
		}
		out.Done = true
		out.Reason = "全部采用版本与可编辑结果包已明确固定"
		return out, tx.Commit(ctx)
	}
	if a.SeriesLocal == nil {
		return out, invocationError("SERIES_RENDER_UNAVAILABLE", "固定本地制作未配置")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	if e := validateBranch(ctx, tx, p.Scope, true); e != nil {
		return out, e
	}
	asrActive, e := reconcileSeriesASRTx(ctx, tx, p)
	if e != nil {
		return out, e
	}
	originalActiveCount := len(in.ActiveRuns)
	claimedASR, e := seriesClaimedASRJobsTx(ctx, tx, p.ID)
	if e != nil {
		return out, e
	}
	in.ActiveRuns = append(append([]string{}, in.ActiveRuns...), claimedASR...)
	translations, e := a.reconcileSeriesTranslationsTx(ctx, tx, p, in)
	if e != nil {
		return out, e
	}
	out.Dispatch = append(out.Dispatch, translations...)
	soundInput := in
	soundInput.ActiveRuns = append(append([]string{}, in.ActiveRuns...), seriesDispatchRunIDs(translations)...)
	sounds, e := a.reconcileSeriesSoundsTx(ctx, tx, p, soundInput)
	if e != nil {
		return out, e
	}
	out.Dispatch = append(out.Dispatch, sounds...)
	rows, e := tx.Query(ctx, `SELECT kind,pin FROM series_adaptation_generations WHERE invocation_id=$1 AND kind IN('board','video','assembly') AND state IN('queued','running') ORDER BY created_at,operation_id`, p.ID)
	if e != nil {
		return out, e
	}
	list := []struct {
		kind     string
		dispatch ProductionDispatch
	}{}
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
		list = append(list, struct {
			kind     string
			dispatch ProductionDispatch
		}{kind, dispatch})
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
	capacity := p.Spec.MaxConcurrent - len(active) - len(translations) - len(sounds)
	for _, v := range list {
		d := v.dispatch
		if active[d.RunID] || capacity <= 0 || p.Control != "" {
			continue
		}
		run, state, e := a.SeriesLocal.localGateTx(ctx, tx, p, d, v.kind)
		if e != nil {
			return out, e
		}
		if state != "queued" && state != "running" {
			continue
		}
		if run.State == Interrupted || run.State == WaitingExternal {
			continue
		}
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='running',reason='',updated_at=now() WHERE operation_id=$1`, d.Domain.OperationID); e != nil {
			return out, e
		}
		if e = productionRunState(ctx, tx, d.RunID, Running, ""); e != nil {
			return out, e
		}
		out.Dispatch = append(out.Dispatch, d)
		capacity--
	}
	state, reason := WaitingInput, "等待逐版制作、人工核对与明确采用"
	if len(list) > 0 || originalActiveCount > 0 || len(translations) > 0 || len(sounds) > 0 || asrActive > 0 {
		state, reason = Running, "原制作任务进行中"
	}
	var unknown bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_generations WHERE invocation_id=$1 AND state='unknown')`, p.ID).Scan(&unknown); e != nil {
		return out, e
	}
	if unknown && len(list) == 0 && originalActiveCount == 0 && len(translations) == 0 && len(sounds) == 0 && asrActive == 0 {
		state, reason = WaitingExternal, "原任务结果尚未确认，请核对保留的原记录"
	}
	if p.Control == "pause" {
		state, reason = Paused, "原制作已暂停，已有输入与成果保留"
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}

func (a *Activities) seriesBoardSpool(id string) string {
	return filepath.Join(a.SpoolRoot, "series-board-"+id+".json")
}
func (a *Activities) readSeriesBoardSpool(id string, in artboard.Request) (out artboard.Result, found bool, e error) {
	raw, e := os.ReadFile(a.seriesBoardSpool(id))
	if errors.Is(e, os.ErrNotExist) {
		return out, false, nil
	}
	if e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || !productVisualOutputValid(out, in) {
		return out, false, invocationError("SERIES_RENDER_UNVERIFIABLE", "已有本地渲染原件与固定输入不一致")
	}
	return out, true, nil
}
func (a *Activities) saveSeriesBoardSpool(id string, in artboard.Request, out artboard.Result) error {
	if a.SpoolRoot == "" || !productVisualOutputValid(out, in) {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "实际渲染输出无法完整核验")
	}
	if old, found, e := a.readSeriesBoardSpool(id, in); e != nil {
		return e
	} else if found {
		if !bytes.Equal(old.PNG, out.PNG) {
			return invocationError("SERIES_RENDER_UNVERIFIABLE", "同一固定代次出现不同原件")
		}
		return nil
	}
	if e := os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(a.SpoolRoot, "series-board-atomic-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(marshal(out)); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), a.seriesBoardSpool(id))
}

type SeriesBoardCandidateV1 = domain.SeriesBoardCandidateV1

func (a *Activities) executeSeriesBoard(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if a.SeriesLocal == nil || a.Repo == nil {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNAVAILABLE", "固定本地制作未配置")
	}
	// This lock owns only the deterministic local activity, not business rows.
	// Timed-out/retried activities cannot race a second renderer for this Run.
	local, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer local.Rollback(context.WithoutCancel(ctx))
	if _, e = local.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-local:"+in.RunID); e != nil {
		return ProductionTick{}, e
	}
	prepared, run, state, e := a.SeriesLocal.boardGate(ctx, in)
	if e != nil {
		return ProductionTick{}, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	if a.Sink == nil || a.LoadAsset == nil || a.SpoolRoot == "" {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNAVAILABLE", "实际产物存储尚未配置")
	}
	actual, found, e := a.readSeriesBoardSpool(run.ID, prepared.compiled.Request)
	if e != nil {
		return ProductionTick{}, e
	}
	if !found {
		actual, e = a.SeriesLocal.Renderer.Render(ctx, prepared.compiled.Request)
		if e != nil {
			return ProductionTick{}, e
		}
		if e = a.saveSeriesBoardSpool(run.ID, prepared.compiled.Request, actual); e != nil {
			return ProductionTick{}, e
		}
	}
	if _, _, _, e = a.SeriesLocal.boardGate(ctx, in); e != nil {
		return ProductionTick{}, e
	}
	ref, e := a.Sink(ctx, run, run.ID+"-series-board-v1", gateway.Artifact{Name: prepared.variant.Spec.Title + ".png", MIME: "image/png", Data: actual.PNG, Provenance: map[string]any{"execution": "deterministic_local_canvas", "seriesInvocationId": in.Domain.InvocationID, "seriesOperationId": in.Domain.OperationID, "previewDigest": prepared.preview.Digest, "sourceProjectSha256": prepared.preview.SourceProjectSHA256, "sha256": actual.SHA256}})
	if e != nil {
		return ProductionTick{}, e
	}
	if !strings.HasPrefix(ref, "take:") {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "实际渲染未返回本版候选")
	}
	candidate := SeriesBoardCandidateV1{RunID: run.ID, TakeID: strings.TrimPrefix(ref, "take:"), SHA256: actual.SHA256, Bytes: int64(actual.Bytes), Width: actual.Width, Height: actual.Height, PreviewDigest: prepared.preview.Digest, SourceProjectSHA256: prepared.preview.SourceProjectSHA256}
	return a.settleSeriesBoard(ctx, in, &candidate, "", false)
}
func (a *Activities) settleSeriesBoard(ctx context.Context, in ProductionDispatch, c *SeriesBoardCandidateV1, reason string, interrupted bool) (ProductionTick, error) {
	out := ProductionTick{}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.Domain.InvocationID); e != nil {
		return out, e
	}
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	if interrupted {
		return settleSeriesInterruptedTx(ctx, tx, p, in, reason)
	}
	prepared, run, state, e := a.SeriesLocal.boardGateTx(ctx, tx, p, in)
	if e != nil {
		return out, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	if c == nil || c.RunID != run.ID || c.PreviewDigest != prepared.preview.Digest || c.SourceProjectSHA256 != prepared.preview.SourceProjectSHA256 {
		return out, invocationError("SERIES_RENDER_UNVERIFIABLE", "实际渲染候选与原任务不一致")
	}
	var hash, mime string
	var size int64
	var provenance []byte
	e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id=$5`, c.TakeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0]).Scan(&c.AssetID, &hash, &size, &mime, &provenance)
	if e != nil {
		return out, e
	}
	var proof map[string]any
	if json.Unmarshal(provenance, &proof) != nil || proof["operationId"] != run.ID+"-series-board-v1" || hash != c.SHA256 || size != c.Bytes || mime != "image/png" {
		return out, invocationError("SERIES_RENDER_UNVERIFIABLE", "实际保存原件与制作回执不一致")
	}
	raw, e := a.LoadAsset(ctx, run.Scope, c.AssetID)
	if e != nil {
		return out, e
	}
	spooled, found, e := a.readSeriesBoardSpool(run.ID, prepared.compiled.Request)
	if e != nil {
		return out, e
	}
	if !found || !bytes.Equal(raw, spooled.PNG) || imageHash(raw) != c.SHA256 || int64(len(raw)) != c.Bytes || c.Width != prepared.preview.Width || c.Height != prepared.preview.Height {
		return out, invocationError("SERIES_RENDER_UNVERIFIABLE", "保存后的完整图像字节无法核验")
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='delivered',result=$2,reason='实际候选已保存，尚未人审或采用',updated_at=now() WHERE operation_id=$1`, in.Domain.OperationID, marshal(c)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_variants SET candidate=$3,review=NULL WHERE invocation_id=$1 AND variant_key=$2`, in.Domain.InvocationID, prepared.preview.Request.VariantKey, marshal(c)); e != nil {
		return out, e
	}
	if e = productionRunState(ctx, tx, run.ID, Succeeded, ""); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, run.ID, marshal(productionResult([]string{"take:" + c.TakeID}))); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, domain.SeriesAdaptationDerivedIDV1(in.Domain.OperationID, "signal", "board-delivered")); e != nil {
		return out, e
	}
	out.Done = true
	return out, tx.Commit(ctx)
}
