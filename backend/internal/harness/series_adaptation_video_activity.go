package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
)

type seriesVideoSpool struct {
	PreviewDigest string           `json:"previewDigest"`
	Report        media.PlanReport `json:"report"`
}

func seriesVideoReportValid(p SeriesVideoRenderPreviewV1, r media.PlanReport) bool {
	return r.RenderPlan == domain.RenderPlanSummaryV3(p.RenderPlan) && r.Toolchain == p.RenderPlan.ExecutionProfile && r.Width == p.Width && r.Height == p.Height && int64(r.Frames) == p.RenderPlan.Output.FrameCount && r.DurationSeconds == float64(p.VideoMilliseconds)/1000 && r.PlaceholderCount == 0 && r.Format == "mp4/h264/aac" && r.Output.Size > 0 && r.Output.Size <= 1<<30 && domain.ValidSHA256(r.Output.SHA256) && r.Audio.SampleRate == 48000 && r.Audio.Channels == 2 && r.Audio.IntendedSamples == p.RenderPlan.Output.AudioSampleCount && r.Audio.DecodedSamples >= r.Audio.IntendedSamples
}
func (a *Activities) seriesVideoRoot(id string) (string, error) {
	if a.SpoolRoot == "" || !domain.ValidProjectRecipeID(id) {
		return "", invocationError("SERIES_RENDER_UNAVAILABLE", "本地原任务存储未配置")
	}
	root, e := filepath.Abs(filepath.Join(a.SpoolRoot, "series-video-"+id))
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return "", e
	}
	real, e := filepath.EvalSymlinks(root)
	if e != nil || real != root {
		return "", invocationError("SERIES_RENDER_UNVERIFIABLE", "本地原件目录身份不一致")
	}
	return root, nil
}
func (a *Activities) readSeriesVideoSpool(ctx context.Context, id string, p SeriesVideoRenderPreviewV1) ([]byte, media.PlanReport, bool, error) {
	root, e := a.seriesVideoRoot(id)
	if e != nil {
		return nil, media.PlanReport{}, false, e
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, media.PlanReport{}, false, e
	}
	if len(entries) > 64 {
		return nil, media.PlanReport{}, false, invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地尝试记录超过恢复范围")
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasPrefix(entry.Name(), "attempt-") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		marker := filepath.Join(dir, "proof.json")
		info, e := os.Lstat(marker)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, media.PlanReport{}, false, e
		}
		if !info.Mode().IsRegular() || info.Size() > 4<<20 {
			return nil, media.PlanReport{}, false, invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地输出证明无效")
		}
		raw, e := os.ReadFile(marker)
		if e != nil {
			return nil, media.PlanReport{}, false, e
		}
		var proof seriesVideoSpool
		if json.Unmarshal(raw, &proof) != nil || proof.PreviewDigest != p.Digest || !seriesVideoReportValid(p, proof.Report) {
			return nil, media.PlanReport{}, false, invocationError("SERIES_RENDER_UNVERIFIABLE", "原输出证明与完整计划不一致")
		}
		file := filepath.Join(dir, "output.mp4")
		info, e = os.Lstat(file)
		if e != nil {
			return nil, media.PlanReport{}, false, e
		}
		if !info.Mode().IsRegular() {
			return nil, media.PlanReport{}, false, invocationError("SERIES_RENDER_UNVERIFIABLE", "原视频必须是本地固定文件")
		}
		hash, size, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return nil, media.PlanReport{}, false, e
		}
		if hash != proof.Report.Output.SHA256 || size != proof.Report.Output.Size {
			return nil, media.PlanReport{}, false, invocationError("SERIES_RENDER_UNVERIFIABLE", "原视频字节已改变")
		}
		raw, e = os.ReadFile(file)
		return raw, proof.Report, true, e
	}
	return nil, media.PlanReport{}, false, nil
}
func (a *Activities) renderSeriesVideo(ctx context.Context, run Run, p seriesVideoPrepared) ([]byte, media.PlanReport, error) {
	if raw, r, found, e := a.readSeriesVideoSpool(ctx, run.ID, p.preview); e != nil || found {
		return raw, r, e
	}
	root, e := a.seriesVideoRoot(run.ID)
	if e != nil {
		return nil, media.PlanReport{}, e
	}
	dir, e := os.MkdirTemp(root, "attempt-")
	if e != nil {
		return nil, media.PlanReport{}, e
	}
	report, e := media.RenderFromPlanV3(ctx, p.compiled.Plan, func(ctx context.Context, source domain.RenderSource) (string, error) {
		return a.SeriesLocal.resolveSeriesEditableMedia(ctx, run.Scope, p.source.Project.ID, source)
	}, filepath.Join(dir, "output.mp4"), a.SeriesLocal.Compiler)
	if e != nil {
		return nil, report, e
	}
	if !seriesVideoReportValid(p.preview, report) {
		return nil, report, invocationError("SERIES_RENDER_UNVERIFIABLE", "实际视频结果不符合固定计划")
	}
	file := filepath.Join(dir, "proof.tmp")
	f, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return nil, report, e
	}
	_, e = f.Write(marshal(seriesVideoSpool{PreviewDigest: p.preview.Digest, Report: report}))
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return nil, report, e
	}
	if e = os.Rename(file, filepath.Join(dir, "proof.json")); e != nil {
		return nil, report, e
	}
	raw, r, found, e := a.readSeriesVideoSpool(ctx, run.ID, p.preview)
	if e == nil && !found {
		e = invocationError("SERIES_RENDER_UNVERIFIABLE", "实际视频证明未能保存")
	}
	return raw, r, e
}
func seriesVideoFacts(p SeriesVideoRenderPreviewV1, r media.PlanReport) *domain.SeriesVideoCandidateFactsV1 {
	audible := false
	for _, v := range p.RenderPlan.Audio.Contributors {
		if !v.Muted && v.GainLinear > 0 {
			audible = true
		}
	}
	return &domain.SeriesVideoCandidateFactsV1{PlanDigest: p.RenderPlan.PlanDigest, ReportDigest: domain.RenderDigest(r), DurationMS: p.VideoMilliseconds, FrameCount: p.RenderPlan.Output.FrameCount, AudioSampleCount: p.RenderPlan.Output.AudioSampleCount, HasAudio: audible}
}
func (a *Activities) executeSeriesVideo(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if a.SeriesLocal == nil || a.Repo == nil || a.Sink == nil {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNAVAILABLE", "固定视频与原件存储未配置")
	}
	local, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer local.Rollback(context.WithoutCancel(ctx))
	if _, e = local.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-local:"+in.RunID); e != nil {
		return ProductionTick{}, e
	}
	prepared, run, state, e := a.SeriesLocal.videoGate(ctx, in)
	if e != nil {
		return ProductionTick{}, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	raw, report, e := a.renderSeriesVideo(ctx, run, prepared)
	if e != nil {
		return ProductionTick{}, e
	}
	if _, _, _, e = a.SeriesLocal.videoGate(ctx, in); e != nil {
		return ProductionTick{}, e
	}
	ref, e := a.Sink(ctx, run, run.ID+"-series-video-v1", gateway.Artifact{Name: prepared.variant.Spec.Title + ".mp4", MIME: "video/mp4", Data: raw, Provenance: map[string]any{"execution": "deterministic_local_video", "seriesInvocationId": in.Domain.InvocationID, "seriesOperationId": in.Domain.OperationID, "previewDigest": prepared.preview.Digest, "sourceProjectSha256": prepared.preview.SourceProjectSHA256, "planDigest": prepared.compiled.Plan.PlanDigest, "reportDigest": domain.RenderDigest(report), "sha256": report.Output.SHA256}})
	if e != nil {
		return ProductionTick{}, e
	}
	if !strings.HasPrefix(ref, "take:") {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "实际视频未返回原候选")
	}
	candidate := SeriesBoardCandidateV1{RunID: run.ID, TakeID: strings.TrimPrefix(ref, "take:"), SHA256: report.Output.SHA256, Bytes: report.Output.Size, Width: report.Width, Height: report.Height, PreviewDigest: prepared.preview.Digest, SourceProjectSHA256: prepared.preview.SourceProjectSHA256, Video: seriesVideoFacts(prepared.preview, report)}
	return a.settleSeriesVideo(ctx, in, candidate)
}
func (a *Activities) settleSeriesVideo(ctx context.Context, in ProductionDispatch, c SeriesBoardCandidateV1) (ProductionTick, error) {
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.Domain.InvocationID); e != nil {
		return ProductionTick{}, e
	}
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return ProductionTick{}, e
	}
	prepared, run, state, e := a.SeriesLocal.videoGateTx(ctx, tx, p, in)
	if e != nil {
		return ProductionTick{}, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	var hash, mime string
	var size int64
	var provenance []byte
	e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id=$5`, c.TakeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0]).Scan(&c.AssetID, &hash, &size, &mime, &provenance)
	if e != nil {
		return ProductionTick{}, e
	}
	var proof domain.Row
	if c.Validate() != nil || c.RunID != run.ID || c.PreviewDigest != prepared.preview.Digest || c.SourceProjectSHA256 != prepared.preview.SourceProjectSHA256 || hash != c.SHA256 || size != c.Bytes || mime != "video/mp4" || json.Unmarshal(provenance, &proof) != nil || domain.String(proof, "operationId") != run.ID+"-series-video-v1" {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "保存的视频与原任务不一致")
	}
	file, e := a.SeriesLocal.ResolveMedia(ctx, run.Scope, domain.RenderSource{AssetID: c.AssetID, ProjectID: run.Scope.ProjectID, SHA256: c.SHA256, Size: c.Bytes, MIMEType: "video/mp4"})
	if e != nil {
		return ProductionTick{}, e
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		return ProductionTick{}, e
	}
	spool, report, found, e := a.readSeriesVideoSpool(ctx, run.ID, prepared.preview)
	if e != nil {
		return ProductionTick{}, e
	}
	if !found || !bytes.Equal(raw, spool) || imageHash(raw) != c.SHA256 || int64(len(raw)) != c.Bytes || c.Video == nil || *c.Video != *seriesVideoFacts(prepared.preview, report) {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "完整视频与实际渲染证明不一致")
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='delivered',result=$2,reason='实际视频已保存，尚未人审或采用',updated_at=now() WHERE operation_id=$1`, in.Domain.OperationID, marshal(c)); e != nil {
		return ProductionTick{}, e
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_variants SET candidate=$3,review=NULL WHERE invocation_id=$1 AND variant_key=$2`, p.ID, prepared.preview.Request.VariantKey, marshal(c)); e != nil {
		return ProductionTick{}, e
	}
	if e = productionRunState(ctx, tx, run.ID, Succeeded, ""); e != nil {
		return ProductionTick{}, e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, run.ID, marshal(productionResult([]string{"take:" + c.TakeID}))); e != nil {
		return ProductionTick{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, domain.SeriesAdaptationDerivedIDV1(in.Domain.OperationID, "signal", "video-delivered")); e != nil {
		return ProductionTick{}, e
	}
	return ProductionTick{Done: true}, tx.Commit(ctx)
}
