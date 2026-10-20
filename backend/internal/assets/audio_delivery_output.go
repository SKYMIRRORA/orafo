package assets

import (
	"context"
	"encoding/json"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

const AudioDeliveryMaxBytesV1 int64 = 1 << 30

// No public upload route calls this method. The output must carry a complete
// fixed-plan proof and still win the transactional publication fence.
func (s *Service) RegisterAudioDeliveryOutputV1(ctx context.Context, p data.Principal, proof data.AudioDeliveryPublication, name, file string) (domain.Asset, domain.Take, error) {
	var asset domain.Asset
	var take domain.Take
	if e := data.ValidateAudioDeliveryPublication(proof); e != nil {
		return asset, take, e
	}
	if proof.Plan.Scope.WorkspaceID != p.WorkspaceID {
		return asset, take, domain.E("scope_mismatch", "音频成品工作区身份不一致")
	}
	info, e := os.Lstat(file)
	if e != nil {
		return asset, take, e
	}
	if !info.Mode().IsRegular() || info.Size() != proof.Size {
		return asset, take, domain.E("audio_publication_invalid", "音频成品必须为完整普通文件")
	}
	f, e := os.Open(file)
	if e != nil {
		return asset, take, e
	}
	defer f.Close()
	ctx = data.WithAudioDeliveryPublication(ctx, proof)
	provenance := domain.Row{"source": "audio-delivery", "audioRenderId": proof.ExportID, "planDigest": proof.Plan.PlanDigest, "profileDigest": proof.Plan.ExecutionProfile.Digest, "snapshotDigest": proof.Plan.Scope.SnapshotDigest}
	return s.registerBounded(ctx, p, proof.Plan.Scope.ProjectID, proof.Plan.Scope.BranchID, "", "audio-delivery:"+proof.ExportID, name, "audio/wav", audioDeliveryContextReader{ctx, f}, provenance, AudioDeliveryMaxBytesV1, proof.SHA256, "audio")
}

type audioDeliveryContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r audioDeliveryContextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}

// Called after probing the staged copy, before local/object storage publication.
// All generic imports have no capability and pass through unchanged.
func audioDeliveryAssetMetadata(ctx context.Context, mime string, width, height int, duration int64, meta domain.Row) (int64, error) {
	proof, ok := data.AudioDeliveryPublicationFromContext(ctx)
	if !ok {
		return duration, nil
	}
	bad := func() (int64, error) {
		return 0, domain.E("audio_publication_invalid", "真实WAV参数与固定音频成品不一致")
	}
	if data.ValidateAudioDeliveryPublication(proof) != nil || mime != "audio/wav" || width != 0 || height != 0 {
		return bad()
	}
	b, e := json.Marshal(meta["probe"])
	if e != nil {
		return bad()
	}
	var probe struct {
		Streams []struct {
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Rate     string `json:"sample_rate"`
			Channels int    `json:"channels"`
			Layout   string `json:"channel_layout"`
			Bits     int    `json:"bits_per_sample"`
			RawBits  string `json:"bits_per_raw_sample"`
			Timebase string `json:"time_base"`
			Duration int64  `json:"duration_ts"`
			Start    int64  `json:"start_pts"`
		} `json:"streams"`
		Format struct {
			Name string `json:"format_name"`
		} `json:"format"`
	}
	if json.Unmarshal(b, &probe) != nil || len(probe.Streams) != 1 || probe.Format.Name != "wav" {
		return bad()
	}
	a := probe.Streams[0]
	if a.Type != "audio" || a.Codec != "pcm_s24le" || a.Rate != "48000" || a.Channels != 2 || (a.Layout != "" && a.Layout != "stereo") || a.Bits != 24 || (a.RawBits != "" && a.RawBits != "24") || a.Timebase != "1/48000" || a.Duration != proof.Plan.Output.AudioSampleCount || a.Start != 0 {
		return bad()
	}
	return proof.Plan.Output.ProgramDurationTick, nil
}
