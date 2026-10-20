package media

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"time"
)

// CompileAudioDelivery probes only the originals actually selected by media
// usages. It never calls the video compiler or mutates domain/asset records.
func (s *PlanService) CompileAudioDelivery(ctx context.Context, p data.Principal, project, branch string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
	if !data.ValidAudioDeliveryID(project) || !data.ValidAudioDeliveryID(branch) || !data.ValidAudioDeliveryID(p.UserID) || !data.ValidAudioDeliveryID(p.WorkspaceID) {
		return domain.Snapshot{}, domain.AudioRenderPlanV1{}, domain.E("invalid_argument", "音频计划范围必须使用规范UUID")
	}
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var plan domain.AudioRenderPlanV1
	snap, e := s.Store.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return snap, plan, e
	}
	if len(snap.Clips) < 1 || len(snap.Clips) > 150 {
		return snap, plan, domain.E("audio_render_unsupported", "音频时间线需要 1 至 150 个片段")
	}
	profile, e := AudioDeliveryProfileV1(ctx)
	if e != nil {
		return snap, plan, e
	}
	takes := map[string]domain.Row{}
	for _, r := range snap.Takes {
		takes[domain.String(r, "id")] = r
	}
	assets := map[string]domain.Row{}
	for _, r := range snap.Assets {
		assets[domain.String(r, "id")] = r
	}
	seen := map[string]bool{}
	facts := []domain.RenderSource{}
	var total int64
	for _, clip := range snap.Clips {
		if domain.String(clip, "kind") != "media" {
			continue
		}
		take := takes[domain.String(clip, "takeId")]
		asset := assets[domain.String(take, "assetId")]
		if asset == nil {
			continue
		} // The pure compiler returns the usage-local error.
		aid, mime := domain.String(asset, "id"), domain.String(asset, "mimeType")
		if seen[aid] || strings.HasPrefix(mime, "image/") {
			continue
		}
		seen[aid] = true
		size := domain.Number(asset, "size")
		if !domain.RenderSafeInteger(size) || size <= 0 || size > 4<<30 {
			return snap, plan, domain.E("audio_render_unsupported", "音频来源字节数超出限制")
		}
		total += int64(size)
		if total > 4<<30 {
			return snap, plan, domain.E("audio_render_unsupported", "音频来源总字节数超出限制")
		}
		source := domain.RenderSource{AssetID: aid, ProjectID: project, SHA256: domain.String(asset, "sha256"), Size: int64(size), MIMEType: mime}
		file, er := s.Resolver(p)(ctx, source)
		if er != nil {
			return snap, plan, er
		}
		source, er = ProbeAudioDeliverySourceV1(ctx, source, file)
		if er != nil {
			return snap, plan, er
		}
		facts = append(facts, source)
	}
	plan, e = CompileAudioRenderPlanV1(snap, profile, facts)
	if e != nil {
		return snap, plan, e
	}
	if e = ValidateAudioRenderSnapshotV1(snap, plan); e != nil {
		return snap, plan, e
	}
	if e = s.Store.RecheckRenderPlan(ctx, p, plan.Scope); e != nil {
		return snap, plan, e
	}
	return snap, plan, nil
}
