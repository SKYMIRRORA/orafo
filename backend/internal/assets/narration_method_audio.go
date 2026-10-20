package assets

import (
	"context"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
)

// Only method-owned PCM render output may use the existing 1 GiB audio bound.
// There is no upload route to this capability and ordinary import limits stay
// unchanged. The Store resolves the original parent/Run/Attempt transactionally.
func (s *Service) RegisterNarrationMixOutputV1(ctx context.Context, p data.Principal, proof data.NarrationAudioPublicationV1, entityID, name, file string) (domain.Asset, domain.Take, error) {
	var asset domain.Asset
	var take domain.Take
	if e := data.ValidateNarrationAudioPublicationV1(proof); e != nil {
		return asset, take, e
	}
	if p.WorkspaceID != proof.Plan.Render.Scope.WorkspaceID {
		return asset, take, domain.E("scope_mismatch", "混音工作区不一致")
	}
	stat, e := os.Lstat(file)
	if e != nil {
		return asset, take, e
	}
	if !stat.Mode().IsRegular() || stat.Size() != proof.Size {
		return asset, take, domain.E("narration_audio_publication_invalid", "混音必须为完整普通文件")
	}
	f, e := os.Open(file)
	if e != nil {
		return asset, take, e
	}
	defer f.Close()
	ctx = data.WithNarrationAudioPublication(ctx, proof)
	provenance := domain.Row{"kind": "narration_mix", "invocationId": proof.InvocationID, "runId": proof.RunID, "operationId": proof.OperationID, "planDigest": proof.Plan.Digest, "renderPlanDigest": proof.Plan.Render.PlanDigest, "subtitleDigest": proof.Plan.SubtitleDigest, "adoption": "candidate_only", "padding": proof.Plan.Padding}
	asset, take, e = s.registerBounded(ctx, p, proof.Plan.Render.Scope.ProjectID, proof.Plan.Render.Scope.BranchID, entityID, proof.RunID+"-step-0001-output-0", name, "audio/wav", audioDeliveryContextReader{ctx, f}, provenance, AudioDeliveryMaxBytesV1, proof.SHA256, "audio")
	if e == nil {
		e = s.Store.NarrationAudioPublication(ctx, p, proof, asset.ID, take.ID)
	}
	return asset, take, e
}
func narrationAudioAssetMetadata(ctx context.Context, mime string, width, height int, duration int64, meta domain.Row) (int64, error) {
	proof, ok := data.NarrationAudioPublicationFromContext(ctx)
	if !ok {
		return duration, nil
	}
	if e := data.ValidateNarrationAudioPublicationV1(proof); e != nil {
		return 0, e
	}
	// Reuse the strict physical WAV checker only. This temporary context never
	// enters Store.Execute and does not manufacture an audio-export admission.
	checked := data.AudioDeliveryPublication{ExportID: proof.InvocationID, AttemptID: proof.OperationID, Plan: proof.Plan.Render, Report: proof.Report, SHA256: proof.SHA256, Size: proof.Size}
	return audioDeliveryAssetMetadata(data.WithAudioDeliveryPublication(ctx, checked), mime, width, height, duration, meta)
}

// Method sound loading retains the image loader's separate small limit. Every
// source is authorized, size-bounded and subsequently hash/PCM checked by the
// exact original method operation; this cannot read arbitrary filesystem paths.
func (s *Service) LoadNarrationAudio(ctx context.Context, p data.Principal, project, id string) ([]byte, error) {
	row, e := s.Store.Asset(ctx, p, id)
	if e != nil {
		return nil, e
	}
	if domain.String(row, "project_id") != project || domain.Number(row, "size") <= 0 || domain.Number(row, "size") > 100<<20 {
		return nil, domain.E("narration_audio_invalid", "旁白原声音超出当前完整解码范围")
	}
	file, e := s.Resolve(ctx, p, id)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(audioDeliveryContextReader{ctx, f}, (100<<20)+1))
	if e != nil {
		return nil, e
	}
	if int64(len(raw)) != int64(domain.Number(row, "size")) {
		return nil, domain.E("narration_audio_invalid", "旁白原声音字节数不一致")
	}
	return raw, nil
}

func (s *Service) VerifyNarrationMixFile(ctx context.Context, p data.Principal, id, expectedSHA string, expectedSize int64) error {
	file, e := s.Resolve(ctx, p, id)
	if e != nil {
		return e
	}
	hash, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return e
	}
	if hash != expectedSHA || size != expectedSize {
		return domain.E("narration_source_unavailable", "固定声音文件缺失或字节摘要不匹配")
	}
	return nil
}
