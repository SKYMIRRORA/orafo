package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
)

const RenderPlanVersion = 2
const RenderCompilerVersion = "orafo-render-plan-v2"
const RenderEngineVersion = "orafo-ffmpeg-plan-v2"
const RenderAudioPolicyVersion = "ffmpeg-audio-bus-v2"

type RenderRational struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}
type RenderScope struct {
	WorkspaceID        string `json:"workspaceId"`
	ProjectID          string `json:"projectId"`
	ProjectRevision    int64  `json:"projectRevision"`
	BranchID           string `json:"branchId"`
	BranchHeadRevision int64  `json:"branchHeadRevision"`
	TimelineID         string `json:"timelineId"`
	TimelineRevision   int64  `json:"timelineRevision"`
	SnapshotDigest     string `json:"snapshotDigest"`
}
type RenderExecutionProfile struct {
	ID                   string `json:"id"`
	RendererVersion      string `json:"rendererVersion"`
	Digest               string `json:"digest"`
	ProbeSchemaVersion   int    `json:"probeSchemaVersion"`
	FFmpegBuildDigest    string `json:"ffmpegBuildDigest"`
	FFprobeBuildDigest   string `json:"ffprobeBuildDigest"`
	CaptionEngineVersion string `json:"captionEngineVersion"`
}
type RenderOutput struct {
	Mode                string         `json:"mode"`
	Width               int            `json:"width"`
	Height              int            `json:"height"`
	FrameRate           RenderRational `json:"frameRate"`
	PixelFormat         string         `json:"pixelFormat"`
	Container           string         `json:"container"`
	VideoCodec          string         `json:"videoCodec"`
	ProgramDurationTick int64          `json:"programDurationTick"`
	Timebase            int64          `json:"timebase"`
	FrameCount          int64          `json:"frameCount"`
	OutputDurationTick  int64          `json:"outputDurationTick"`
	AudioSampleCount    int64          `json:"audioSampleCount"`
}
type RenderTrack struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Kind     string `json:"kind"`
	Order    int64  `json:"order"`
	Muted    bool   `json:"muted"`
	Locked   bool   `json:"locked"`
}
type RenderStream struct {
	Index         int             `json:"index"`
	Type          string          `json:"type"`
	Codec         string          `json:"codec"`
	Timebase      RenderRational  `json:"timebase"`
	StartPTS      int64           `json:"startPTS"`
	DurationPTS   int64           `json:"durationPTS"`
	SampleRate    int             `json:"sampleRate,omitempty"`
	Channels      int             `json:"channels,omitempty"`
	ChannelLayout string          `json:"channelLayout,omitempty"`
	Width         int             `json:"width,omitempty"`
	Height        int             `json:"height,omitempty"`
	FrameRate     *RenderRational `json:"frameRate,omitempty"`
}
type RenderImage struct {
	Format      string `json:"format"`
	Static      bool   `json:"static"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Orientation int    `json:"orientation"`
}
type RenderSource struct {
	AssetID     string         `json:"assetId"`
	ProjectID   string         `json:"projectId"`
	SHA256      string         `json:"sha256"`
	Size        int64          `json:"size"`
	MIMEType    string         `json:"mimeType"`
	ProbeDigest string         `json:"probeDigest"`
	Streams     []RenderStream `json:"streams"`
	Image       *RenderImage   `json:"image,omitempty"`
}
type RenderTickRange struct {
	StartTick int64 `json:"startTick"`
	EndTick   int64 `json:"endTick"`
	Timebase  int64 `json:"timebase"`
}
type RenderSourceRange struct {
	Start    RenderRational `json:"start"`
	End      RenderRational `json:"end"`
	Timebase int64          `json:"timebase"`
}
type RenderUsage struct {
	UsageID        string            `json:"usageId"`
	UsageRevision  int64             `json:"usageRevision"`
	EntityID       string            `json:"entityId"`
	EntityRevision int64             `json:"entityRevision"`
	TakeID         string            `json:"takeId"`
	TakeRevision   int64             `json:"takeRevision"`
	AssetID        string            `json:"assetId"`
	TrackID        string            `json:"trackId"`
	TrackRevision  int64             `json:"trackRevision"`
	Program        RenderTickRange   `json:"program"`
	Source         RenderSourceRange `json:"source"`
	PlaybackRate   RenderRational    `json:"playbackRate"`
	GainLinear     float64           `json:"gainLinear"`
}
type RenderVisual struct {
	UsageID           string         `json:"usageId"`
	StreamIndex       *int           `json:"streamIndex"`
	ZOrder            int            `json:"zOrder"`
	FrameStart        int64          `json:"frameStart"`
	FrameEndExclusive int64          `json:"frameEndExclusive"`
	Fit               string         `json:"fit"`
	Pad               string         `json:"pad"`
	SampleAspectRatio RenderRational `json:"sampleAspectRatio"`
	Opacity           float64        `json:"opacity"`
	Transform         string         `json:"transform"`
	Transition        string         `json:"transition"`
}
type RenderTempo struct {
	Engine string           `json:"engine"`
	Stages []RenderRational `json:"stages"`
}
type RenderAudioContributor struct {
	UsageID                   string      `json:"usageId"`
	SourceAssetID             string      `json:"sourceAssetId"`
	StreamIndex               int         `json:"streamIndex"`
	ProgramStartSample        int64       `json:"programStartSample"`
	ProgramEndSampleExclusive int64       `json:"programEndSampleExclusive"`
	GainLinear                float64     `json:"gainLinear"`
	Muted                     bool        `json:"muted"`
	ChannelMatrix             [][]float64 `json:"channelMatrix"`
	Tempo                     RenderTempo `json:"tempo"`
}
type RenderLimiter struct {
	Engine              string  `json:"engine"`
	Limit               float64 `json:"limit"`
	InputGain           float64 `json:"inputGain"`
	OutputGain          float64 `json:"outputGain"`
	AutoLevel           bool    `json:"autoLevel"`
	AttackMs            int     `json:"attackMs"`
	ReleaseMs           int     `json:"releaseMs"`
	AutoRelease         bool    `json:"autoRelease"`
	AutoReleaseLevel    float64 `json:"autoReleaseLevel"`
	LatencyCompensation bool    `json:"latencyCompensation"`
}
type RenderAudio struct {
	PolicyVersion string                   `json:"policyVersion"`
	PolicyDigest  string                   `json:"policyDigest"`
	SampleRate    int                      `json:"sampleRate"`
	Channels      int                      `json:"channels"`
	ChannelLayout string                   `json:"channelLayout"`
	SampleFormat  string                   `json:"sampleFormat"`
	Mix           string                   `json:"mix"`
	Normalize     bool                     `json:"normalize"`
	Gap           string                   `json:"gap"`
	GainRange     [2]int                   `json:"gainRange"`
	Contributors  []RenderAudioContributor `json:"contributors"`
	Limiter       RenderLimiter            `json:"limiter"`
	Tail          string                   `json:"tail"`
}
type RenderCaption struct {
	ID           string        `json:"id"`
	Revision     int64         `json:"revision"`
	StartTick    int64         `json:"startTick"`
	EndTick      int64         `json:"endTick"`
	Timebase     int64         `json:"timebase"`
	Text         string        `json:"text"`
	Style        *CaptionStyle `json:"style"`
	SourceAnchor Row           `json:"sourceAnchor"`
}
type RenderFont struct {
	ID              string `json:"id"`
	SHA256          string `json:"sha256"`
	RendererVersion string `json:"rendererVersion"`
}
type RenderPlaceholder struct {
	UsageID string          `json:"usageId"`
	Program RenderTickRange `json:"program"`
	Title   string          `json:"title"`
}
type RenderCapabilities struct {
	AudioPreview            string `json:"audioPreview"`
	VisualPreview           string `json:"visualPreview"`
	FullPreviewExportParity bool   `json:"fullPreviewExportParity"`
}
type RenderPlan struct {
	SchemaVersion    int                    `json:"schemaVersion"`
	CompilerVersion  string                 `json:"compilerVersion"`
	PlanDigest       string                 `json:"planDigest"`
	Scope            RenderScope            `json:"scope"`
	ExecutionProfile RenderExecutionProfile `json:"executionProfile"`
	Output           RenderOutput           `json:"output"`
	Tracks           []RenderTrack          `json:"tracks"`
	Sources          []RenderSource         `json:"sources"`
	Usages           []RenderUsage          `json:"usages"`
	Visuals          []RenderVisual         `json:"visuals"`
	Audio            RenderAudio            `json:"audio"`
	Captions         []RenderCaption        `json:"captions"`
	Fonts            []RenderFont           `json:"fonts"`
	Placeholders     []RenderPlaceholder    `json:"placeholders"`
	Capabilities     RenderCapabilities     `json:"capabilities"`
}
type RenderPlanLimits struct {
	Clips           int   `json:"clips"`
	MaxDurationTick int64 `json:"maxDurationTick"`
	MaxSourceBytes  int64 `json:"maxSourceBytes"`
	MaxProbeCount   int   `json:"maxProbeCount"`
	DeadlineMs      int   `json:"deadlineMs"`
}
type RenderReadScope struct {
	WorkspaceID string `json:"workspaceId"`
	UserID      string `json:"userId"`
}
type RenderAccess struct {
	AssetID string `json:"assetId"`
	URL     string `json:"url"`
}
type RenderPlanResponse struct {
	Scope     RenderReadScope  `json:"scope"`
	CheckedAt string           `json:"checkedAt"`
	Plan      RenderPlan       `json:"plan"`
	Access    []RenderAccess   `json:"access"`
	Limits    RenderPlanLimits `json:"limits"`
}
type PreviewScope struct {
	WorkspaceID string `json:"workspaceId"`
	UserID      string `json:"userId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
}
type AudioPreviewPlan struct {
	SchemaVersion          int    `json:"schemaVersion"`
	PlanDigest             string `json:"planDigest"`
	SnapshotDigest         string `json:"snapshotDigest"`
	ProjectRevision        int64  `json:"projectRevision"`
	BranchHeadRevision     int64  `json:"branchHeadRevision"`
	TimelineID             string `json:"timelineId"`
	TimelineRevision       int64  `json:"timelineRevision"`
	CompilerVersion        string `json:"compilerVersion"`
	RendererVersion        string `json:"rendererVersion"`
	ExecutionProfileDigest string `json:"executionProfileDigest"`
	AudioPolicyDigest      string `json:"audioPolicyDigest"`
	SourceDigest           string `json:"sourceDigest"`
}
type PreviewReason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type AudioProxy struct {
	URL                 string `json:"url"`
	SHA256              string `json:"sha256"`
	Size                int64  `json:"size"`
	MIMEType            string `json:"mimeType"`
	Codec               string `json:"codec"`
	Container           string `json:"container"`
	BitRate             int    `json:"bitRate"`
	SampleRate          int    `json:"sampleRate"`
	Channels            int    `json:"channels"`
	DurationSamples     int64  `json:"durationSamples"`
	ProgramZeroSample   int64  `json:"programZeroSample"`
	EncoderDelaySamples int64  `json:"encoderDelaySamples"`
	PaddingSamples      int64  `json:"paddingSamples"`
}
type AudioPreviewResponse struct {
	SchemaVersion int              `json:"schemaVersion"`
	Scope         PreviewScope     `json:"scope"`
	RequestID     string           `json:"requestId"`
	TicketID      string           `json:"ticketId"`
	Status        string           `json:"status"`
	Plan          AudioPreviewPlan `json:"plan"`
	CreatedAt     string           `json:"createdAt"`
	ExpiresAt     string           `json:"expiresAt"`
	StatusURL     string           `json:"statusUrl"`
	RetryAfterMs  int              `json:"retryAfterMs"`
	Reason        *PreviewReason   `json:"reason"`
	Proxy         *AudioProxy      `json:"proxy"`
}

func RenderDigest(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func RenderPlanDigest(v RenderPlan) string   { v.PlanDigest = ""; return RenderDigest(v) }
func RenderSourceDigest(v RenderPlan) string { return RenderDigest(v.Sources) }
func RenderAudioDigest(v RenderAudio) string {
	v.PolicyDigest = ""
	v.Contributors = []RenderAudioContributor{}
	return RenderDigest(v)
}
func RenderProfileDigest(v RenderExecutionProfile) string { v.Digest = ""; return RenderDigest(v) }
func RenderSafeInteger(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Trunc(v) == v && math.Abs(v) <= 9007199254740991
}
func RenderPlanSummary(v RenderPlan) AudioPreviewPlan {
	return AudioPreviewPlan{2, v.PlanDigest, v.Scope.SnapshotDigest, v.Scope.ProjectRevision, v.Scope.BranchHeadRevision, v.Scope.TimelineID, v.Scope.TimelineRevision, v.CompilerVersion, v.ExecutionProfile.RendererVersion, v.ExecutionProfile.Digest, v.Audio.PolicyDigest, RenderSourceDigest(v)}
}

// ValidateRenderPlanIdentity also protects persisted plans and spool files. The
// compiler additionally validates every fixed source relationship and feature.
func ValidateRenderPlanIdentity(v RenderPlan) error {
	bad := func() error { return E("render_plan_unsupported", "渲染计划身份、版本或摘要无效") }
	if v.SchemaVersion != 2 || v.CompilerVersion != RenderCompilerVersion || v.ExecutionProfile.RendererVersion != RenderEngineVersion || v.PlanDigest != RenderPlanDigest(v) || !ValidSHA256(v.PlanDigest) || v.ExecutionProfile.Digest != RenderProfileDigest(v.ExecutionProfile) || v.Audio.PolicyDigest != RenderAudioDigest(v.Audio) {
		return bad()
	}
	s := v.Scope
	for _, id := range []string{s.WorkspaceID, s.ProjectID, s.BranchID, s.TimelineID} {
		if !ValidID(id) {
			return bad()
		}
	}
	if s.ProjectRevision < 1 || s.BranchHeadRevision < 1 || s.TimelineRevision < 1 || !ValidSHA256(s.SnapshotDigest) {
		return bad()
	}
	o := v.Output
	if o.Timebase != 1000 || o.FrameRate != (RenderRational{25, 1}) || o.ProgramDurationTick <= 0 || o.ProgramDurationTick > 3600000 || o.FrameCount != (o.ProgramDurationTick+39)/40 || o.OutputDurationTick != o.FrameCount*40 || o.AudioSampleCount != o.OutputDurationTick*48 || len(v.Usages)+len(v.Placeholders) > 150 {
		return bad()
	}
	if v.Audio.SampleRate != 48000 || v.Audio.Channels != 2 || !v.Audio.Limiter.LatencyCompensation || v.Audio.Normalize {
		return bad()
	}
	seen := map[string]bool{}
	sources := map[string]bool{}
	for _, a := range v.Sources {
		if !ValidID(a.AssetID) || sources[a.AssetID] || a.ProjectID != s.ProjectID || !ValidSHA256(a.SHA256) || a.Size <= 0 || !ValidSHA256(a.ProbeDigest) {
			return bad()
		}
		sources[a.AssetID] = true
	}
	for _, u := range v.Usages {
		if !ValidID(u.UsageID) || seen[u.UsageID] || !sources[u.AssetID] || u.Program.Timebase != 1000 || u.Source.Timebase != 1000 || u.Program.StartTick < 0 || u.Program.EndTick <= u.Program.StartTick || u.Program.EndTick > o.ProgramDurationTick || u.GainLinear < 0 || u.GainLinear > 4 || math.IsNaN(u.GainLinear) || u.PlaybackRate.Numerator <= 0 || u.PlaybackRate.Denominator <= 0 {
			return bad()
		}
		seen[u.UsageID] = true
	}
	audioSeen := map[string]bool{}
	for _, a := range v.Audio.Contributors {
		if !seen[a.UsageID] || audioSeen[a.UsageID] || !sources[a.SourceAssetID] || a.StreamIndex < 0 {
			return bad()
		}
		audioSeen[a.UsageID] = true
	}
	return validateRenderRelationships(v)
}
