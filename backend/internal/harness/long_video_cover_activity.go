package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
)

func (s *LongVideoLocal) coverGateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, d ProductionDispatch) (out LongVideoCoverReceiptV1, run Run, e error) {
	if s == nil || d.Domain == nil || d.Domain.Kind != domain.LongVideoMethodProfileV1 || d.Domain.InvocationID != p.ID || d.ExecutionKind != "local-recipe" || d.Provider || p.DomainProfile == nil || p.DomainProfile.Kind != domain.LongVideoMethodProfileV1 {
		return out, run, invocationError("LONG_VIDEO_COVER_INVALID", "原封面派发身份无效")
	}
	if e = longVideoCoverReadAuthority(ctx, tx, p.Scope, p.ID); e != nil {
		return
	}
	out, e = scanLongVideoCover(tx.QueryRow(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.operation_id=$1 AND j.invocation_id=$2`, d.Domain.OperationID, p.ID))
	if e != nil {
		return
	}
	if out.Plan == nil || !reflect.DeepEqual(longVideoCoverDispatch(*out.Plan), d) || out.Scope != longVideoCoverScope(p.Scope) {
		return out, run, invocationError("LONG_VIDEO_COVER_INVALID", "原封面与完整请求不同")
	}
	run, e = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, d.RunID))
	if e != nil {
		return
	}
	want := Scope{WorkspaceID: p.Scope.WorkspaceID, ProjectID: p.Scope.ProjectID, BranchID: out.Plan.Request.VariantBranchID, ActorID: p.Scope.ActorID, ObjectIDs: []string{out.Plan.DesignID}}
	marker := ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.LongVideoMethodProfileV1, InvocationID: p.ID, OperationID: d.Domain.OperationID, ItemID: d.TaskID, Generation: 1, SourceDigest: out.Plan.Digest}
	if run.ProductionDomain == nil || *run.ProductionDomain != marker || !reflect.DeepEqual(run.Scope, want) || run.Modality != "local" || run.ProductionTaskID != "" || run.ProductionGeneration != 0 {
		return out, run, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面本地子任务标记不同")
	}
	var attempted bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&attempted); e != nil {
		return
	}
	if attempted {
		return out, run, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "本地封面不能带外部模型请求")
	}
	if out.JobState == "delivered" {
		if run.State != Succeeded {
			return out, run, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面完成与原任务状态不同")
		}
		return
	}
	if out.JobState == "cancelled" {
		return out, run, invocationError("LONG_VIDEO_COVER_STOPPED", "原封面任务已取消")
	}
	if out.JobState == "unknown" || run.State == Interrupted {
		return out, run, invocationError("LONG_VIDEO_COVER_UNKNOWN", "原封面结果待核对，请保留原任务身份")
	}
	if e = projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return
	}
	if p.Control != "" && out.JobState != "running" {
		return out, run, invocationError("LONG_VIDEO_COVER_STOPPED", "原制作已暂停或结束")
	}
	actual, e := PreviewLongVideoCoverTx(s.sourceContext(ctx), tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID, Role: "editor"}, p.Scope.ProjectID, out.Plan.Request, out.Plan.Profile, false)
	if e != nil {
		return out, run, e
	}
	if !SameLongVideoCoverIntent(actual, *out.Plan) {
		return out, run, invocationError("LONG_VIDEO_COVER_CHANGED", "原片切口或该版本构图已变化")
	}
	return
}
func (s *LongVideoLocal) coverGate(ctx context.Context, d ProductionDispatch) (out LongVideoCoverReceiptV1, run Run, e error) {
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return out, run, e
	}
	return s.coverGateTx(ctx, tx, p, d)
}
func (a *Activities) executeLongVideoCover(ctx context.Context, d ProductionDispatch) (out ProductionTick, e error) {
	s := a.LongVideoLocal
	if s == nil || s.Assets == nil || s.Store == nil || s.Renderer == nil || a.SpoolRoot == "" {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "实际取帧、固定Canvas与原素材保存尚未配置")
	}
	local, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer local.Rollback(context.WithoutCancel(ctx))
	if _, e = local.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "long-video-cover-local:"+d.RunID); e != nil {
		return
	}
	admitted, _, e := s.coverGate(ctx, d)
	if e != nil {
		return out, e
	}
	if admitted.JobState == "delivered" {
		return ProductionTick{Done: true}, nil
	}
	plan := *admitted.Plan
	p := data.Principal{WorkspaceID: admitted.Scope.WorkspaceID, UserID: admitted.Scope.ActorID, Role: "editor"}
	spool, found, e := a.readLongVideoCoverSpool(d.RunID, plan)
	if e != nil {
		return out, e
	}
	if !found {
		file, err := s.Assets.Resolve(ctx, p, plan.Media.AssetID)
		if err != nil {
			return out, err
		}
		source := domain.LongVideoMethodSourceV1{Media: plan.Media, Proof: plan.Proof}
		frame, err := media.ExtractLongVideoCoverFrame(ctx, file, source, plan.Request.SourceTick, plan.SourceStartTick, plan.SourceEndTick)
		if err != nil {
			return out, err
		}
		crop, err := media.CropLongVideoCoverFrame(frame, plan.Visual, plan.Width, plan.Height)
		if err != nil {
			return out, err
		}
		request, design, err := longVideoCoverRender(plan, frame, crop)
		if err != nil {
			return out, err
		}
		result, err := s.Renderer.Render(ctx, request)
		if err != nil {
			return out, err
		}
		spool = longVideoCoverSpool{PlanDigest: plan.Digest, Frame: frame, FramePNG: frame.PNG, Crop: crop, CropPNG: crop.PNG, Render: request, Design: design, Result: result}
		spool.Frame.PNG = nil
		spool.Crop.PNG = nil
		spool.Digest = longVideoCoverSpoolDigest(spool)
		if e = a.saveLongVideoCoverSpool(d.RunID, plan, spool); e != nil {
			return out, e
		}
	}
	if _, _, e = s.coverGate(ctx, d); e != nil {
		return out, e
	}
	proof := func(kind, op string) domain.Row {
		return domain.Row{"kind": kind, "invocationId": admitted.InvocationID, "operationId": op, "planDigest": plan.Digest, "sourceDigest": plan.SourceDigest, "inputDigest": spool.Result.InputDigest, "profileDigest": spool.Result.ProfileDigest, "sourceSHA256": plan.Media.SHA256, "requestedSourceTick": plan.Request.SourceTick, "actualFramePTS": spool.Frame.ActualFramePTS, "timebase": spool.Frame.Timebase, "frameSHA256": spool.Frame.SHA256, "cropSHA256": spool.Crop.SHA256}
	}
	register := func(label, name string, png []byte) (domain.Asset, domain.Take, error) {
		op := domain.LongVideoMethodID(plan.Request.OperationID, label)
		a, t, err := s.Assets.RegisterOperationInBranchWithProvenance(ctx, p, plan.Scope.ProjectID, plan.Request.VariantBranchID, "", op, name, "image/png", bytes.NewReader(png), proof(label, op))
		if err != nil {
			return a, t, err
		}
		asset, take, entity := longVideoArtifactIDs(plan.Scope.WorkspaceID, plan.Scope.ProjectID, op)
		if a.ID != asset || t.ID != take || t.EntityID != entity {
			return a, t, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原素材登记身份不同")
		}
		return a, t, nil
	}
	frameAsset, frameTake, e := register("cover-frame", "封面原片截图.png", spool.FramePNG)
	if e != nil {
		return out, e
	}
	cropAsset, cropTake, e := register("cover-crop", "封面当前构图.png", spool.CropPNG)
	if e != nil {
		return out, e
	}
	if _, _, e = s.coverGate(ctx, d); e != nil {
		return out, e
	}
	createID := domain.LongVideoMethodID(plan.Request.OperationID, "cover-design-command")
	create := domain.Command{SchemaVersion: 1, CommandID: createID, CorrelationID: createID, WorkspaceID: plan.Scope.WorkspaceID, ProjectID: plan.Scope.ProjectID, BranchID: plan.Request.VariantBranchID, Actor: domain.Actor{Kind: "user", ID: plan.Scope.ActorID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: marshal(domain.Row{"id": plan.DesignID, "type": "design", "title": plan.Request.Title, "content": "", "x": 0, "y": 0, "properties": spool.Design})}
	if _, e = s.Store.Execute(ctx, p, create); e != nil {
		return out, e
	}
	op := domain.LongVideoMethodID(plan.Request.OperationID, "cover-publication")
	asset, take, e := s.Assets.RegisterOperationInBranchWithProvenance(ctx, p, plan.Scope.ProjectID, plan.Request.VariantBranchID, plan.DesignID, op, "短片封面.png", "image/png", bytes.NewReader(spool.Result.PNG), proof("long-video-original-cover", op))
	if e != nil {
		return out, e
	}
	candidate := LongVideoCoverCandidateV1{RunID: d.RunID, AssetID: asset.ID, TakeID: take.ID, FrameAssetID: frameAsset.ID, FrameTakeID: frameTake.ID, CropAssetID: cropAsset.ID, CropTakeID: cropTake.ID, SHA256: spool.Result.SHA256, Bytes: int64(spool.Result.Bytes), Width: spool.Result.Width, Height: spool.Result.Height, PlanDigest: plan.Digest, InputDigest: spool.Result.InputDigest, ProfileDigest: spool.Result.ProfileDigest, DesignDigest: domain.LongVideoMethodHash(spool.Design), Frame: spool.Frame, Crop: spool.Crop}
	return a.settleLongVideoCover(ctx, d, candidate)
}
func (a *Activities) settleLongVideoCover(ctx context.Context, d ProductionDispatch, c LongVideoCoverCandidateV1) (out ProductionTick, e error) {
	s := a.LongVideoLocal
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	admitted, run, e := s.coverGateTx(ctx, tx, p, d)
	if e != nil {
		return out, e
	}
	if admitted.JobState == "delivered" {
		return ProductionTick{Done: true}, nil
	}
	plan := *admitted.Plan
	spool, found, e := a.readLongVideoCoverSpool(run.ID, plan)
	if e != nil {
		return out, e
	}
	if !found || c.SHA256 != spool.Result.SHA256 || c.Bytes != int64(spool.Result.Bytes) || c.Width != spool.Result.Width || c.Height != spool.Result.Height || c.InputDigest != spool.Result.InputDigest || c.ProfileDigest != spool.Result.ProfileDigest || c.DesignDigest != domain.LongVideoMethodHash(spool.Design) || c.PlanDigest != plan.Digest || c.RunID != run.ID || !reflect.DeepEqual(c.Frame, spool.Frame) || !reflect.DeepEqual(c.Crop, spool.Crop) {
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "完整封面原件与实际保存候选不同")
	}
	for _, item := range []struct {
		asset, take, entity, op, sha string
		size                         int64
	}{
		{c.FrameAssetID, c.FrameTakeID, "", domain.LongVideoMethodID(admitted.OperationID, "cover-frame"), spool.Frame.SHA256, int64(spool.Frame.Size)},
		{c.CropAssetID, c.CropTakeID, "", domain.LongVideoMethodID(admitted.OperationID, "cover-crop"), spool.Crop.SHA256, int64(spool.Crop.Size)},
		{c.AssetID, c.TakeID, plan.DesignID, domain.LongVideoMethodID(admitted.OperationID, "cover-publication"), c.SHA256, c.Bytes},
	} {
		expectedAsset, expectedTake, expectedEntity := longVideoArtifactIDs(p.Scope.WorkspaceID, p.Scope.ProjectID, item.op)
		if item.entity != "" {
			expectedEntity = item.entity
		}
		if item.asset != expectedAsset || item.take != expectedTake {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面原素材命令身份不同")
		}
		var sha, mime string
		var size int64
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.asset_id=$2 AND t.entity_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 FOR SHARE OF t,a`, item.take, item.asset, expectedEntity, p.Scope.WorkspaceID, p.Scope.ProjectID, plan.Request.VariantBranchID).Scan(&sha, &size, &mime, &raw); e != nil {
			return
		}
		var provenance domain.Row
		if json.Unmarshal(raw, &provenance) != nil || domain.String(provenance, "operationId") != item.op || domain.String(provenance, "planDigest") != plan.Digest || domain.String(provenance, "inputDigest") != c.InputDigest || sha != item.sha || size != item.size || mime != "image/png" {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原帧、裁片或封面登记内容不同")
		}
		file, err := s.Assets.Resolve(ctx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID, Role: "editor"}, item.asset)
		if err != nil {
			return out, err
		}
		actual, n, err := objectstore.HashFileContext(ctx, file)
		if err != nil {
			return out, err
		}
		if actual != sha || n != size {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面完整物理文件与保存内容不同")
		}
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND type='design' FOR SHARE`, plan.DesignID, p.Scope.ProjectID, plan.Request.VariantBranchID).Scan(&raw); e != nil {
		return
	}
	var design domain.Row
	if json.Unmarshal(raw, &design) != nil || !reflect.DeepEqual(design, spool.Design) {
		return out, invocationError("LONG_VIDEO_COVER_CHANGED", "可编辑封面图层已变化，旧PNG不能当成当前封面")
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_cover_jobs SET state='delivered',candidate=$2 WHERE operation_id=$1`, admitted.OperationID, marshal(c)); e != nil {
		return
	}
	if e = productionRunState(ctx, tx, run.ID, Succeeded, ""); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, run.ID, marshal(productionResult([]string{"take:" + c.TakeID}))); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, domain.LongVideoMethodID(admitted.OperationID, "cover-delivered")); e != nil {
		return
	}
	out.Done = true
	return out, tx.Commit(ctx)
}
func (a *Activities) longVideoCoverFailed(ctx context.Context, d ProductionDispatch) error {
	if e := validateProductionDomainDispatch(d); e != nil {
		return e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.LongVideoMethodProfileV1 {
		return invocationError("LONG_VIDEO_COVER_INVALID", "原封面父计划不同")
	}
	old, e := scanLongVideoCover(tx.QueryRow(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.operation_id=$1 AND j.invocation_id=$2`, d.Domain.OperationID, p.ID))
	if e != nil {
		return e
	}
	if old.Plan == nil || !reflect.DeepEqual(longVideoCoverDispatch(*old.Plan), d) {
		return invocationError("LONG_VIDEO_COVER_INVALID", "原封面子任务身份不同")
	}
	if old.JobState == "delivered" || old.JobState == "unknown" || old.JobState == "cancelled" {
		return nil
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_cover_jobs SET state='unknown' WHERE operation_id=$1`, old.OperationID); e != nil {
		return e
	}
	if e = productionRunState(ctx, tx, old.RunID, Interrupted, "实际封面任务中断，保留原件与原身份核对"); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
