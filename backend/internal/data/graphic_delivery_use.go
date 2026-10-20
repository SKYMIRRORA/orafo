package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

// A graphic has no Take. Its fixed design and raster belong to the accepted V6
// plan, and only actual image layer originals are media dependencies. An old
// renderer cannot gain graphic support merely by placing a graphic in its JSON.
func validateGraphicDeliveryRender(render domain.Row, snap domain.Snapshot, output domain.Row) error {
	var opt StoredRenderOptionsV6
	if strictValue(render["options"], &opt) != nil || validateStoredRenderV6(snap, opt) != nil {
		return domain.E("delivery_use_unavailable", "包装交付缺少完整的原V6固定计划")
	}
	raw, err := json.Marshal(render["report"])
	if err != nil || ValidateRenderReportV6(opt.RenderPlan, raw, domain.String(output, "sha256"), int64(domain.Number(output, "size"))) != nil {
		return domain.E("delivery_use_unavailable", "包装交付的实际成片报告与固定计划不同")
	}
	return nil
}

func addGraphicDeliveryUse(g *deliveryUseGraph, f domain.DeliveryFile, snap domain.Snapshot, clip domain.Row, snapshotDigest string, assets, entities, tracks map[string]domain.Row) ([]string, error) {
	bad := func() ([]string, error) {
		return nil, domain.E("delivery_use_unavailable", "包装固定设计、轨道或图片原件身份链损坏")
	}
	if ValidateGraphicSnapshot(snap, clip) != nil {
		return bad()
	}
	graphic, err := domain.GraphicClipFrom(clip["graphic"])
	if err != nil || graphic == nil {
		return bad()
	}
	entity, track := entities[graphic.Design.EntityID], tracks[domain.String(clip, "trackId")]
	if !deliveryUseScoped(clip, snap.Project, false) || !deliveryUseScoped(entity, snap.Project, false) || !deliveryUseScoped(track, snap.Project, false) || domain.String(track, "timelineId") != snap.Project.TimelineID {
		return bad()
	}
	ids := domain.GraphicImageAssetIDsV1(*graphic)
	for _, id := range ids {
		a := assets[id]
		if !deliveryUseScoped(a, snap.Project, true) || (domain.String(a, "mimeType") != "image/png" && domain.String(a, "mimeType") != "image/jpeg") {
			return bad()
		}
		d := deliveryUseAsset(f, a, "graphic_image", false)
		d.RenderSnapshotDigest = snapshotDigest
		d.SourceProjectionDigest = graphic.Design.DocumentDigest
		d.EntityID = graphic.Design.EntityID
		d.ResourceID = domain.String(clip, "id")
		d.ResourceRevision = int64(domain.Number(clip, "revision"))
		d.TrackID = domain.String(clip, "trackId")
		d.TimelineID = snap.Project.TimelineID
		d.StartTick = graphic.Resolution.StartTick
		d.DurationTick = graphic.Timing.DurationTick
		d.Timebase = 1000
		if err = g.add(d); err != nil {
			return nil, err
		}
	}
	g.note(f.RequirementID, "graphic_font_scope", "包装文字使用固定Canvas字体；字体不属于Asset使用记录覆盖范围", false)
	return ids, nil
}
