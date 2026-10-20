package media

import (
	"context"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func NarrationSourceVerifier(s *assets.Service) data.NarrationMethodAudioVerifier {
	return func(ctx context.Context, p data.Principal, pin domain.NarrationMethodMediaPinV1) (domain.NarrationMethodAudioProofV1, error) {
		var zero domain.NarrationMethodAudioProofV1
		if s == nil || s.Store == nil {
			return zero, domain.E("narration_source_unavailable", "实际音轨服务尚不可用")
		}
		// Resolve performs current project authorization and confines the path to
		// the object store. Neither browser filenames nor MIME metadata are paths.
		file, e := s.Resolve(ctx, p, pin.AssetID)
		if e != nil {
			return zero, e
		}
		return CheckNarrationSourceFile(ctx, pin, file)
	}
}
