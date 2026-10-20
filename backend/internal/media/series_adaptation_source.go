package media

import (
	"context"
	"orafo/internal/captionfonts"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// Resolves scoped Asset IDs only, then hashes the complete file before probing.
// Probe memoization is safe only after the current bytes match the fixed hash.
func (s *PlanService) VerifySeriesAssetV1(ctx context.Context, p data.Principal, want domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
	out := domain.SeriesAssetProofV1{Streams: []domain.RenderStream{}}
	if s == nil || s.Store == nil || s.Assets == nil || s.Compiler == nil || !domain.ValidSHA256(want.SHA256) || want.Size <= 0 || want.Size > 1<<30 {
		return out, domain.E("series_source_unavailable", "原件校验服务或固定身份不可用")
	}
	a, e := s.Store.Asset(ctx, p, want.AssetID)
	if e != nil {
		return out, e
	}
	if domain.String(a, "mime_type") != want.MIMEType {
		return out, domain.E("series_source_unavailable", "原件实际媒体类型与固定记录不同")
	}
	file, e := s.Resolver(p)(ctx, domain.RenderSource{AssetID: want.AssetID, ProjectID: want.ProjectID, SHA256: want.SHA256, Size: want.Size, MIMEType: want.MIMEType})
	if e != nil {
		return out, e
	}
	return s.Compiler.VerifySeriesAssetFileV1(ctx, want, file)
}
func (c *PlanCompiler) VerifySeriesAssetFileV1(ctx context.Context, want domain.SeriesAssetPinV1, file string) (domain.SeriesAssetProofV1, error) {
	out := domain.SeriesAssetProofV1{Streams: []domain.RenderStream{}}
	hash, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return out, e
	}
	if hash != want.SHA256 || size != want.Size {
		return out, domain.E("series_source_unavailable", "固定原件的完整文件摘要不同")
	}
	streams, img, e := c.ProbeSource(ctx, hash, file, want.MIMEType)
	if e != nil {
		return out, e
	}
	// Even a memoized probe must not hide a file replacement during reading.
	currentHash, currentSize, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return out, e
	}
	if currentHash != hash || currentSize != size {
		return out, domain.E("series_source_unavailable", "读取期间固定原件字节已变化")
	}
	out.AssetSHA256, out.Size, out.Streams, out.Image = hash, size, append([]domain.RenderStream{}, streams...), img
	if e = (domain.SeriesFrozenAssetV1{Pin: want, Proof: out}).Validate(want.ProjectID); e != nil {
		return out, e
	}
	return out, nil
}
func VerifySeriesFontV1(ctx context.Context, id string) (domain.SeriesFontProofV1, error) {
	var out domain.SeriesFontProofV1
	font, file, e := captionfonts.Resolve(id)
	if e != nil {
		return out, e
	}
	hash, _, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return out, e
	}
	if hash != font.SHA256 {
		return out, domain.E("series_source_unavailable", "原字体文件摘要不同")
	}
	return domain.SeriesFontProofV1{FontID: id, SHA256: hash}, nil
}
func (s *PlanService) WithSeriesSourceVerificationV1(ctx context.Context) context.Context {
	return data.WithSeriesSourceVerifiersV1(ctx, s.VerifySeriesAssetV1, VerifySeriesFontV1)
}
