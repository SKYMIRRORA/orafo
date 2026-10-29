package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type LayerAnimationService struct {
	Store    *data.Store
	Assets   *assets.Service
	Renderer LayerAnimationRenderer
}

var layerAnimationSlots = make(chan struct{}, 1)

func (s *LayerAnimationService) Designs(ctx context.Context, p data.Principal, project, branch string) ([]domain.LayerAnimationDesignV1, error) {
	if err := s.authorized(ctx, p, project, branch, false); err != nil {
		return nil, err
	}
	snap, err := s.Store.SnapshotBranch(ctx, p, project, branch)
	if err != nil {
		return nil, err
	}
	out := []domain.LayerAnimationDesignV1{}
	for _, entity := range snap.Entities {
		if domain.String(entity, "type") != "design" {
			continue
		}
		entry := domain.LayerAnimationDesignV1{EntityID: domain.String(entity, "id"), Title: domain.String(entity, "title"), Revision: int64(domain.Number(entity, "revision")), Reason: "此设计没有本版本可读取的完整图层画板"}
		var doc domain.DesignDocumentV1
		raw, _ := json.Marshal(entity["properties"])
		if json.Unmarshal(raw, &doc) == nil {
			entry.Document = &doc
			entry.Digest = domain.RenderDigest(doc)
			entry.Reason = "画板最多64层、1920边长/2073600像素且尺寸须为偶数"
			if doc.Width <= 1920 && doc.Height <= 1920 && doc.Width*doc.Height <= 2073600 && doc.Width%2 == 0 && doc.Height%2 == 0 && len(doc.Elements) <= 64 {
				entry.Available = true
				entry.Reason = "可逐层设置位置、旋转与透明度关键帧"
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func (s *LayerAnimationService) authorized(ctx context.Context, p data.Principal, project, branch string, write bool) error {
	if !domain.ValidID(project) || !domain.ValidID(branch) {
		return domain.E("invalid_argument", "动画工程或分支无效")
	}
	if write {
		if err := s.Store.CheckVideoEnhancementWrite(ctx, p, project); err != nil {
			return err
		}
	}
	snap, err := s.Store.SnapshotBranch(ctx, p, project, branch)
	if err != nil {
		return err
	}
	if snap.Project.WorkspaceID != p.WorkspaceID || snap.Project.BranchID != branch {
		return domain.E("forbidden", "动画分支范围不符")
	}
	return nil
}
func (s *LayerAnimationService) source(ctx context.Context, p data.Principal, project string, in domain.LayerAnimationRequestV1) (domain.DesignDocumentV1, []domain.LayerAnimationAssetPinV1, error) {
	var doc domain.DesignDocumentV1
	snap, err := s.Store.SnapshotBranch(ctx, p, project, in.BranchID)
	if err != nil {
		return doc, nil, err
	}
	var entity domain.Row
	for _, row := range snap.Entities {
		if domain.String(row, "id") == in.DesignEntityID {
			entity = row
			break
		}
	}
	if entity == nil || domain.String(entity, "type") != "design" || int64(domain.Number(entity, "revision")) != in.DesignRevision {
		return doc, nil, domain.E("source_changed", "原画板身份或版本已改变")
	}
	raw, _ := json.Marshal(entity["properties"])
	if json.Unmarshal(raw, &doc) != nil || in.DesignDigest != domain.RenderDigest(doc) {
		return doc, nil, domain.E("source_changed", "完整画板与固定摘要不同")
	}
	if err = in.Validate(doc); err != nil {
		return doc, nil, err
	}
	pins := []domain.LayerAnimationAssetPinV1{}
	seen := map[string]bool{}
	for _, l := range doc.Elements {
		if l.AssetID == nil || seen[*l.AssetID] {
			continue
		}
		seen[*l.AssetID] = true
		var a domain.Row
		for _, row := range snap.Assets {
			if domain.String(row, "id") == *l.AssetID {
				a = row
				break
			}
		}
		if a == nil {
			return doc, nil, domain.E("source_changed", "画板图片原件不在本工程")
		}
		trash, err := s.Store.AssetTrashState(ctx, p, *l.AssetID)
		if err != nil {
			return doc, nil, err
		}
		if trash.Trashed {
			return doc, nil, domain.E("source_changed", "画板原件已在回收站")
		}
		pin := domain.LayerAnimationAssetPinV1{AssetID: *l.AssetID, SHA256: domain.String(a, "sha256"), MIMEType: domain.String(a, "mimeType"), Size: int64(domain.Number(a, "size"))}
		if !domain.ValidSHA256(pin.SHA256) || (pin.MIMEType != "image/png" && pin.MIMEType != "image/jpeg") || pin.Size < 1 || pin.Size > 32<<20 || len(pins) >= 16 {
			return doc, nil, domain.E("animation_invalid", "画板原图片格式、大小或数量超出范围")
		}
		pins = append(pins, pin)
	}
	return doc, pins, nil
}
func (s *LayerAnimationService) images(ctx context.Context, p data.Principal, pins []domain.LayerAnimationAssetPinV1) ([]artboard.Image, error) {
	out := []artboard.Image{}
	var total int64
	var pixels int64
	for _, pin := range pins {
		path, err := s.Assets.Resolve(ctx, p, pin.AssetID)
		if err != nil {
			return nil, err
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(f, pin.Size+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		total += int64(len(raw))
		if int64(len(raw)) != pin.Size || total > 64<<20 || graphicBytesHashV6(raw) != pin.SHA256 {
			return nil, domain.E("source_changed", "画板图片字节与原摘要不一致")
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		pixels += int64(config.Width) * int64(config.Height)
		if config.Width < 1 || config.Height < 1 || pixels > 32000000 {
			return nil, domain.E("animation_invalid", "画板原图片合计不得超过3200万像素")
		}
		orientation, err := assets.ImageOrientation(bytes.NewReader(raw), format)
		if err != nil || orientation != 1 {
			return nil, domain.E("animation_invalid", "请先在原编辑器明确图片方向")
		}
		out = append(out, artboard.Image{AssetID: pin.AssetID, SHA256: pin.SHA256, MIMEType: pin.MIMEType, Width: config.Width, Height: config.Height, Orientation: orientation, Bytes: raw})
	}
	return out, nil
}

func (s *LayerAnimationService) Prepare(ctx context.Context, p data.Principal, project string, in domain.LayerAnimationRequestV1) (domain.LayerAnimationRunV1, error) {
	if err := s.authorized(ctx, p, project, in.BranchID, true); err != nil {
		return domain.LayerAnimationRunV1{}, err
	}
	// Original identity wins before any new rendering or profile work.
	if old, err := s.Get(ctx, p, project, in.BranchID, in.OperationID); err == nil {
		if domain.RenderDigest(old.Spec.Request) != domain.RenderDigest(in) {
			return old, domain.E("conflict", "原动画任务ID已绑定另一份请求")
		}
		return old, nil
	} else if err != pgx.ErrNoRows {
		return domain.LayerAnimationRunV1{}, err
	}
	doc, pins, err := s.source(ctx, p, project, in)
	if err != nil {
		return domain.LayerAnimationRunV1{}, err
	}
	profile, err := s.Renderer.Profile(ctx)
	if err != nil {
		return domain.LayerAnimationRunV1{}, err
	}
	spec := domain.LayerAnimationSpecV1{Request: in, Design: doc, Assets: pins, ProfileDigest: domain.RenderDigest(profile)}
	images, err := s.images(ctx, p, pins)
	if err != nil {
		return domain.LayerAnimationRunV1{}, err
	}
	if _, err = animationCanvasRequest(spec, doc, profile.Canvas, images); err != nil {
		return domain.LayerAnimationRunV1{}, err
	}
	raw, _ := json.Marshal(spec)
	digest := domain.RenderDigest(spec)
	_, err = s.Store.Pool.Exec(ctx, `INSERT INTO layer_animation_runs(id,workspace_id,actor_id,project_id,branch_id,digest,state,spec) VALUES($1,$2,$3,$4,$5,$6,'prepared',$7::jsonb) ON CONFLICT(id) DO NOTHING`, in.OperationID, p.WorkspaceID, p.UserID, project, in.BranchID, digest, string(raw))
	if err != nil {
		return domain.LayerAnimationRunV1{}, err
	}
	op, err := s.Get(ctx, p, project, in.BranchID, in.OperationID)
	if err == nil && op.Digest != digest {
		return op, domain.E("conflict", "动画任务ID与原请求不符")
	}
	return op, err
}
func (s *LayerAnimationService) Get(ctx context.Context, p data.Principal, project, branch, id string) (domain.LayerAnimationRunV1, error) {
	var op domain.LayerAnimationRunV1
	if !domain.ValidID(id) {
		return op, domain.E("invalid_argument", "原动画任务ID无效")
	}
	if err := s.authorized(ctx, p, project, branch, false); err != nil {
		return op, err
	}
	var spec, output []byte
	err := s.Store.Pool.QueryRow(ctx, `SELECT id::text,workspace_id::text,actor_id::text,project_id::text,branch_id::text,state,digest,spec,output,error FROM layer_animation_runs WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND project_id=$4 AND branch_id=$5`, id, p.WorkspaceID, p.UserID, project, branch).Scan(&op.ID, &op.WorkspaceID, &op.ActorID, &op.ProjectID, &op.BranchID, &op.State, &op.Digest, &spec, &output, &op.Error)
	if err != nil {
		return op, err
	}
	if err = json.Unmarshal(spec, &op.Spec); err != nil {
		return op, err
	}
	if len(output) > 0 && string(output) != "null" {
		if err = json.Unmarshal(output, &op.Output); err != nil {
			return op, err
		}
	}
	op.SchemaVersion = 1
	if domain.RenderDigest(op.Spec) != op.Digest || op.Spec.Request.OperationID != op.ID || op.Spec.Request.BranchID != op.BranchID || op.Spec.Request.Validate(op.Spec.Design) != nil || !domain.ValidSHA256(op.Spec.ProfileDigest) {
		return op, domain.E("conflict", "动画持久请求摘要不能核对")
	}
	if op.State == "running" || op.State == "unknown" || op.State == "cancelled" {
		return s.reconcile(ctx, p, op)
	}
	return op, nil
}
func (s *LayerAnimationService) reconcile(ctx context.Context, p data.Principal, op domain.LayerAnimationRunV1) (domain.LayerAnimationRunV1, error) {
	snap, err := s.Store.SnapshotBranch(ctx, p, op.ProjectID, op.BranchID)
	if err != nil {
		return op, err
	}
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+p.WorkspaceID+":"+op.ProjectID+":"+op.ID)).String()
	assetID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":asset")).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":take")).String()
	var asset, take domain.Row
	for _, a := range snap.Assets {
		if domain.String(a, "id") == assetID {
			asset = a
		}
	}
	for _, t := range snap.Takes {
		if domain.String(t, "id") == takeID {
			take = t
		}
	}
	if asset == nil && take == nil {
		if op.State == "running" {
			tag, err := s.Store.Pool.Exec(ctx, `UPDATE layer_animation_runs SET state='unknown',error='原本地运行已超时或中断，只查询原任务，不重新处理',updated_at=now() WHERE id=$1 AND state='running' AND updated_at<now()-interval '6 minutes'`, op.ID)
			if err != nil {
				return op, err
			}
			if tag.RowsAffected() == 1 {
				op.State = "unknown"
				op.Error = "原本地运行已超时或中断，只查询原任务，不重新处理"
			}
		}
		return op, nil
	}
	provenance := domain.DecodeRow(take["provenance"])
	if asset == nil || take == nil || domain.String(take, "assetId") != assetID || domain.String(take, "entityId") != op.Spec.Request.DesignEntityID || domain.String(provenance, "tool") != "layer-animation" || domain.String(provenance, "engine") != domain.LayerAnimationEngineV1 || domain.String(provenance, "operationId") != op.ID || domain.String(provenance, "operationDigest") != op.Digest || domain.String(provenance, "profileDigest") != op.Spec.ProfileDigest || provenance["automaticallyAdopted"] != false {
		return op, domain.E("conflict", "原动画候选身份与来源无法核对")
	}
	path, err := s.Assets.Resolve(ctx, p, assetID)
	if err != nil {
		return op, err
	}
	sha, size, err := objectstore.HashFileContext(ctx, path)
	if err != nil {
		return op, err
	}
	if sha != domain.String(asset, "sha256") || size != int64(domain.Number(asset, "size")) || domain.String(asset, "mimeType") != "video/mp4" || int(domain.Number(asset, "width")) != op.Spec.Design.Width || int(domain.Number(asset, "height")) != op.Spec.Design.Height {
		return op, domain.E("conflict", "原动画实际文件不能核对")
	}
	output := &domain.LayerAnimationOutputV1{AssetID: assetID, TakeID: takeID, SHA256: sha, Bytes: size, URL: "/api/v1/assets/" + assetID + "/file", Width: op.Spec.Design.Width, Height: op.Spec.Design.Height, Frames: int(op.Spec.Request.DurationTick * int64(op.Spec.Request.FPS) / 1000), FPS: op.Spec.Request.FPS}
	raw, _ := json.Marshal(output)
	_, err = s.Store.Pool.Exec(ctx, `UPDATE layer_animation_runs SET state='succeeded',output=$2::jsonb,error='',updated_at=now() WHERE id=$1 AND state IN ('running','unknown','cancelled')`, op.ID, string(raw))
	if err != nil {
		return op, err
	}
	op.State = "succeeded"
	op.Output = output
	op.Error = ""
	return op, nil
}
func (s *LayerAnimationService) finish(ctx context.Context, p data.Principal, op domain.LayerAnimationRunV1, state, message string, output *domain.LayerAnimationOutputV1) (domain.LayerAnimationRunV1, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, _ := json.Marshal(output)
	_, err := s.Store.Pool.Exec(ctx, `UPDATE layer_animation_runs SET state=$2,error=$3,output=$4::jsonb,updated_at=now() WHERE id=$1 AND state='running'`, op.ID, state, message, string(raw))
	if err != nil {
		return op, err
	}
	return s.Get(ctx, p, op.ProjectID, op.BranchID, op.ID)
}
func (s *LayerAnimationService) Cancel(ctx context.Context, p data.Principal, project, branch, id string) (domain.LayerAnimationRunV1, error) {
	op, err := s.Get(ctx, p, project, branch, id)
	if err != nil {
		return op, err
	}
	if err = s.authorized(ctx, p, project, branch, true); err != nil {
		return op, err
	}
	_, err = s.Store.Pool.Exec(ctx, `UPDATE layer_animation_runs SET state='cancelled',error='本地动画已取消，原画板保持',updated_at=now() WHERE id=$1 AND state IN ('prepared','running')`, id)
	if err != nil {
		return op, err
	}
	return s.Get(ctx, p, project, branch, id)
}

func (s *LayerAnimationService) Execute(ctx context.Context, p data.Principal, project, branch, id, digest string) (domain.LayerAnimationRunV1, error) {
	op, err := s.Get(ctx, p, project, branch, id)
	if err != nil {
		return op, err
	}
	if op.Digest != digest {
		return op, domain.E("conflict", "动画执行摘要与原任务不符")
	}
	if err = s.authorized(ctx, p, project, branch, true); err != nil {
		return op, err
	}
	if op.State != "prepared" {
		return op, nil
	}
	select {
	case layerAnimationSlots <- struct{}{}:
		defer func() { <-layerAnimationSlots }()
	default:
		return op, domain.E("animation_busy", "另一条本地动画正在运行，本次尚未开始；请稍后明确确认原任务")
	}
	tag, err := s.Store.Pool.Exec(ctx, `UPDATE layer_animation_runs SET state='running',updated_at=now() WHERE id=$1 AND state='prepared'`, id)
	if err != nil {
		return op, err
	}
	if tag.RowsAffected() != 1 {
		return s.Get(ctx, p, project, branch, id)
	}
	op.State = "running"
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-run.Done():
				return
			case <-ticker.C:
				var state string
				if s.Store.Pool.QueryRow(run, `SELECT state FROM layer_animation_runs WHERE id=$1`, id).Scan(&state) == nil && state == "cancelled" {
					cancel()
					return
				}
			}
		}
	}()
	fail := func(message string) (domain.LayerAnimationRunV1, error) {
		return s.finish(context.WithoutCancel(ctx), p, op, "failed", message, nil)
	}
	doc, pins, err := s.source(run, p, project, op.Spec.Request)
	if err != nil || domain.RenderDigest(doc) != domain.RenderDigest(op.Spec.Design) || domain.RenderDigest(pins) != domain.RenderDigest(op.Spec.Assets) {
		return fail("原画板或素材已变化，未处理或登记候选")
	}
	images, err := s.images(run, p, op.Spec.Assets)
	if err != nil {
		return fail("固定图片原件无法读取")
	}
	work, err := os.MkdirTemp(s.Assets.Root, ".layer-animation-")
	if err != nil {
		return fail("本地动画临时空间无法准备")
	}
	defer os.RemoveAll(work)
	file, err := s.Renderer.Render(run, op.Spec, images, work)
	if err != nil {
		return fail("本地逐层动画渲染未完成，原画板保持")
	}
	f, err := os.Open(file)
	if err != nil {
		return fail("动画结果无法读取")
	}
	defer f.Close()
	publication := data.WithLayerAnimationPublication(run, data.LayerAnimationPublication{Run: op})
	asset, take, err := s.Assets.RegisterLocalOperationInBranchWithProvenance(publication, p, project, branch, op.Spec.Request.DesignEntityID, id, "画板分层关键帧动画.mp4", "video/mp4", f, domain.Row{"tool": "layer-animation", "engine": domain.LayerAnimationEngineV1, "profileDigest": op.Spec.ProfileDigest, "operationDigest": op.Digest, "execution": "deterministic_local_tool", "automaticallyAdopted": false})
	if err != nil {
		var refusal *domain.Error
		if errors.As(err, &refusal) && (refusal.Code == "storage_quota_exceeded" || refusal.Code == "source_changed" || refusal.Code == "forbidden") {
			return s.finish(context.WithoutCancel(ctx), p, op, "failed", refusal.Message, nil)
		}
		return s.finish(context.WithoutCancel(ctx), p, op, "unknown", "候选登记回执未确认，只查询原任务，不重新处理", nil)
	}
	if take.Selected || take.AssetID != asset.ID {
		return s.finish(context.WithoutCancel(ctx), p, op, "unknown", "动画候选身份待核对", nil)
	}
	output := &domain.LayerAnimationOutputV1{AssetID: asset.ID, TakeID: take.ID, SHA256: asset.SHA256, Bytes: asset.Size, URL: asset.URL, Width: op.Spec.Design.Width, Height: op.Spec.Design.Height, Frames: int(op.Spec.Request.DurationTick * int64(op.Spec.Request.FPS) / 1000), FPS: op.Spec.Request.FPS}
	return s.finish(context.WithoutCancel(ctx), p, op, "succeeded", "", output)
}
