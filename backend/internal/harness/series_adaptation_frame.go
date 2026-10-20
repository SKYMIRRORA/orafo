package harness

import (
	"context"
	"reflect"

	"orafo/internal/domain"
	"orafo/internal/media"
)

// Only actual board image inputs enter its editable source. In particular, a
// video-frame board contains the decoded derived PNG rather than an unused MP4
// disguised as an image Asset. This helper never writes business records.
func (s *SeriesLocal) seriesBoardMaterials(ctx context.Context, scope Scope, plan domain.SeriesAdaptationInitialPlanV1, draft domain.SeriesVariantDraftV1, spec domain.SeriesVariantSpecV1) (frame *domain.SeriesFrozenAssetV1, originals []domain.SeriesFrozenAssetV1, derived map[string][]byte, load media.SeriesImageLoaderV1, e error) {
	originals = []domain.SeriesFrozenAssetV1{}
	derived = map[string][]byte{}
	if draft.Board == nil {
		e = invocationError("SERIES_RENDER_UNVERIFIABLE", "本版可编辑画板不存在")
		return
	}
	base := s.LoadImage
	if s.LoadScopedImage != nil {
		base = func(c context.Context, pin domain.SeriesAssetPinV1) ([]byte, error) {
			return s.LoadScopedImage(c, scope, pin)
		}
	}
	if plan.Master.Design == nil {
		var raw []byte
		var actual domain.SeriesFrozenAssetV1
		actual, raw, e = media.ExtractSeriesFrameV1(ctx, plan, draft, spec, s.Compiler, func(c context.Context, source domain.RenderSource) (string, error) {
			if s.ResolveMedia == nil {
				return "", invocationError("SERIES_RENDER_UNAVAILABLE", "原视频读取未配置")
			}
			return s.ResolveMedia(c, scope, source)
		})
		if e != nil {
			return
		}
		frame = &actual
		derived[actual.Pin.AssetID] = raw
	}
	used := map[string]bool{}
	for _, layer := range draft.Board.Elements {
		if layer.Type != "image" || used[layer.AssetID] {
			continue
		}
		used[layer.AssetID] = true
		if frame != nil && layer.AssetID == frame.Pin.AssetID {
			originals = append(originals, *frame)
			continue
		}
		found := false
		for _, a := range plan.Master.Assets {
			if a.Pin.AssetID == layer.AssetID && a.Proof.Image != nil {
				originals = append(originals, a)
				found = true
				break
			}
		}
		if !found {
			e = invocationError("SERIES_RENDER_UNVERIFIABLE", "图层没有属于本次原件的实际图像")
			return
		}
	}
	domain.SortSeriesAssetsV1(originals)
	load = func(c context.Context, pin domain.SeriesAssetPinV1) ([]byte, error) {
		if frame != nil && pin.AssetID == frame.Pin.AssetID {
			if !reflect.DeepEqual(pin, frame.Pin) {
				return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "派生取帧原件身份不同")
			}
			return append([]byte{}, derived[pin.AssetID]...), nil
		}
		if base == nil {
			return nil, invocationError("SERIES_RENDER_UNAVAILABLE", "原图读取未配置")
		}
		return base(c, pin)
	}
	return
}
