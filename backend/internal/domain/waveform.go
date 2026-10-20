package domain

import "regexp"

const (
	WaveformAlgorithm   = "ffmpeg-pcm-f32le-minmax-v1"
	WaveformSampleRate  = 48000
	WaveformBaseSamples = 256
	WaveformMaxLevel    = 10
	WaveformMaxBins     = 4096
	WaveformMaxSamples  = 1800 * WaveformSampleRate
	WaveformMaxBytes    = 256 << 20
)

type WaveformSource struct {
	AssetID string `json:"assetId"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}
type WaveformRequest struct {
	Source      WaveformSource
	StreamIndex *int
	Level       int
	StartBin    int
	BinCount    int
}

var waveformSHA = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (r WaveformRequest) Validate() error {
	if !ValidID(r.Source.AssetID) || !waveformSHA.MatchString(r.Source.SHA256) || r.Source.Size < 1 || r.Level < 0 || r.Level > WaveformMaxLevel || r.StartBin < 0 || r.StartBin >= WaveformMaxSamples/WaveformBaseSamples || r.BinCount < 1 || r.BinCount > WaveformMaxBins || (r.StreamIndex != nil && (*r.StreamIndex < 0 || *r.StreamIndex > 63)) {
		return E("invalid_waveform_request", "波形原件身份、音轨或读取范围不合法")
	}
	if r.Source.Size > WaveformMaxBytes {
		return E("waveform_limit", "素材超过波形读取的 256 MiB 上限")
	}
	return nil
}

type WaveformScope struct {
	WorkspaceID string `json:"workspaceId"`
	ActorID     string `json:"actorId"`
}
type WaveformAlgorithmInfo struct {
	ID                 string `json:"id"`
	SampleRate         int    `json:"sampleRate"`
	BaseSamplesPerBin  int    `json:"baseSamplesPerBin"`
	FFmpegBuildDigest  string `json:"ffmpegBuildDigest"`
	FFprobeBuildDigest string `json:"ffprobeBuildDigest"`
}
type WaveformAudioStream struct {
	StreamIndex int `json:"streamIndex"`
	Channels    int `json:"channels"`
	SampleRate  int `json:"sampleRate"`
}
type WaveformLevel struct {
	Level         int `json:"level"`
	SamplesPerBin int `json:"samplesPerBin"`
	BinCount      int `json:"binCount"`
}
type WaveformWindow struct {
	Level              int   `json:"level"`
	StartBin           int   `json:"startBin"`
	BinCount           int   `json:"binCount"`
	StartSample        int64 `json:"startSample"`
	EndSampleExclusive int64 `json:"endSampleExclusive"`
}
type WaveformChannel struct {
	Index int       `json:"index"`
	Min   []float32 `json:"min"`
	Max   []float32 `json:"max"`
}
type WaveformResponse struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Kind          string                `json:"kind"`
	Scope         WaveformScope         `json:"scope"`
	Source        WaveformSource        `json:"source"`
	Algorithm     WaveformAlgorithmInfo `json:"algorithm"`
	State         string                `json:"state"`
	AudioStreams  []WaveformAudioStream `json:"audioStreams"`
	StreamIndex   *int                  `json:"streamIndex"`
	ChannelCount  int                   `json:"channelCount"`
	SampleCount   int64                 `json:"sampleCount"`
	Levels        []WaveformLevel       `json:"levels"`
	Window        WaveformWindow        `json:"window"`
	Channels      []WaveformChannel     `json:"channels"`
}
