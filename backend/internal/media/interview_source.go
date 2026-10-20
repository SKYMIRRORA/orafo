package media

import (
	"context"
	"math/big"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// The current authorized object-store file, never a client path, supplies the
// recording proof. Metadata alone cannot admit an absent or replaced recording.
func InterviewSourceVerifier(s *assets.Service) data.InterviewMethodMediaVerifier {
	return func(ctx context.Context, p data.Principal, project string, source domain.InterviewMethodSourceV1) error {
		if s == nil || s.Store == nil {
			return domain.E("interview_source_unavailable", "实际原录音服务尚不可用")
		}
		if e := s.Store.CheckProject(ctx, p, project); e != nil {
			return e
		}
		row, e := s.Store.Asset(ctx, p, source.Media.AssetID)
		if e != nil {
			return e
		}
		if domain.String(row, "project_id") != project || domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "sha256") != source.Media.SHA256 || domain.String(row, "mime_type") != source.Media.MIME || int64(domain.Number(row, "duration_ms")) != source.Media.DurationTick {
			return domain.E("interview_source_changed", "原录音资产范围或字节已经变化")
		}
		file, e := s.Resolve(ctx, p, source.Media.AssetID)
		if e != nil {
			return e
		}
		pin := domain.RenderSource{AssetID: source.Media.AssetID, ProjectID: project, SHA256: source.Media.SHA256, Size: int64(domain.Number(row, "size")), MIMEType: source.Media.MIME}
		actual, e := ProbeAudioDeliverySourceV1(ctx, pin, file)
		if e != nil {
			return e
		}
		if len(actual.Streams) != 1 || source.Media.Timebase != 1000 {
			return domain.E("interview_source_unavailable", "本版需要一条明确的原录音流")
		}
		st := actual.Streams[0]
		end := new(big.Rat).Mul(new(big.Rat).SetFrac64(st.Timebase.Numerator, st.Timebase.Denominator), new(big.Rat).SetInt64(st.DurationPTS))
		end.Mul(end, new(big.Rat).SetInt64(1000))
		if end.Cmp(new(big.Rat).SetInt64(source.Media.EndTick)) < 0 {
			return domain.E("interview_source_changed", "原转录范围超过实际录音时长")
		}
		// Replacement during probe cannot borrow the preceding file hash.
		sum, size, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return e
		}
		if sum != pin.SHA256 || size != pin.Size {
			return domain.E("interview_source_changed", "原录音在核验期间发生变化")
		}
		return nil
	}
}
