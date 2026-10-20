package domain

const (
	RenderPlanVersionV5        = 5
	RenderCompilerVersionV5    = "orafo-render-plan-v5"
	RenderEngineVersionV5      = "orafo-ffmpeg-plan-v5"
	RenderProfileIDV5          = "ffmpeg-timeline-v5"
	RenderLegacyLayerV5        = RenderLegacyLayerV3
	RenderStaticLayerV5        = RenderStaticLayerV3
	RenderMotionLayerV5        = "rgba-picture-motion-v1"
	ProgramPreviewKindV5       = "program-v5"
	ProgramPreviewRenditionV5  = "program-mp4-original-v5"
	PictureMotionExecutorV1    = "ffmpeg-balanced-integer-lookup-v1"
	PictureMotionPixelPolicyV1 = "lanczos-straight-rgba-scale-then-opacity-v1"
)

// This is deliberately a new wire type. Adding fields to the V2/V3/V4 profile
// would change the identities of previously accepted, replayable plans.
type RenderExecutionProfileV5 struct {
	RenderExecutionProfile
	MotionSamplingPolicy string `json:"motionSamplingPolicy"`
	MotionExecutor       string `json:"motionExecutor"`
	MotionPixelPolicy    string `json:"motionPixelPolicy"`
	MaxMotionSamples     int64  `json:"maxMotionSamples"`
	MaxMotionGraphBytes  int64  `json:"maxMotionGraphBytes"`
}

type RenderVisualV5 struct {
	UsageID           string                   `json:"usageId"`
	StreamIndex       *int                     `json:"streamIndex"`
	ZOrder            int                      `json:"zOrder"`
	FrameStart        int64                    `json:"frameStart"`
	FrameEndExclusive int64                    `json:"frameEndExclusive"`
	LayerMode         string                   `json:"layerMode"`
	Visual            *ClipVisual              `json:"visual"`
	Geometry          *ClipVisualGeometry      `json:"geometry"`
	PictureMotion     *ClipPictureMotion       `json:"pictureMotion"`
	MotionSampling    *PictureMotionSamplingV1 `json:"motionSampling"`
}

type RenderPlanV5 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	CompilerVersion  string                   `json:"compilerVersion"`
	PlanDigest       string                   `json:"planDigest"`
	Scope            RenderScope              `json:"scope"`
	ExecutionProfile RenderExecutionProfileV5 `json:"executionProfile"`
	Output           RenderOutput             `json:"output"`
	Tracks           []RenderTrack            `json:"tracks"`
	Sources          []RenderSource           `json:"sources"`
	Usages           []RenderUsage            `json:"usages"`
	Visuals          []RenderVisualV5         `json:"visuals"`
	Audio            RenderAudioV4            `json:"audio"`
	Captions         []RenderCaption          `json:"captions"`
	Fonts            []RenderFont             `json:"fonts"`
	Placeholders     []RenderPlaceholder      `json:"placeholders"`
	Capabilities     RenderCapabilities       `json:"capabilities"`
}

type RenderPlanLimitsV5 struct {
	RenderPlanLimits
	MaxMotionSamples    int64 `json:"maxMotionSamples"`
	MaxMotionGraphBytes int64 `json:"maxMotionGraphBytes"`
}

type RenderPlanResponseV5 struct {
	Scope     RenderReadScope    `json:"scope"`
	CheckedAt string             `json:"checkedAt"`
	Plan      RenderPlanV5       `json:"plan"`
	Access    []RenderAccess     `json:"access"`
	Limits    RenderPlanLimitsV5 `json:"limits"`
}

func RenderPlanDigestV5(p RenderPlanV5) string                { p.PlanDigest = ""; return RenderDigest(p) }
func RenderProfileDigestV5(p RenderExecutionProfileV5) string { p.Digest = ""; return RenderDigest(p) }
func RenderProbeDigestV5(s RenderSource) string {
	return RenderDigest(struct {
		SchemaVersion int
		Direction     string
		Streams       []RenderStream
		Image         *RenderImage
	}{SchemaVersion: 5, Direction: "identity-square-pixels-only", Streams: s.Streams, Image: s.Image})
}
func RenderPlanSummaryV5(p RenderPlanV5) AudioPreviewPlan {
	return AudioPreviewPlan{SchemaVersion: 5, PlanDigest: p.PlanDigest, SnapshotDigest: p.Scope.SnapshotDigest, ProjectRevision: p.Scope.ProjectRevision, BranchHeadRevision: p.Scope.BranchHeadRevision, TimelineID: p.Scope.TimelineID, TimelineRevision: p.Scope.TimelineRevision, CompilerVersion: p.CompilerVersion, RendererVersion: p.ExecutionProfile.RendererVersion, ExecutionProfileDigest: p.ExecutionProfile.Digest, AudioPolicyDigest: p.Audio.PolicyDigest, SourceDigest: RenderDigest(p.Sources)}
}

// RenderPlanBasisV5 is only a private common-data projection for source/audio/
// caption helpers. Its profile/plan identity must never enter an older executor.
func RenderPlanBasisV5(p RenderPlanV5) RenderPlan {
	return RenderPlan{SchemaVersion: p.SchemaVersion, CompilerVersion: p.CompilerVersion, PlanDigest: p.PlanDigest, Scope: p.Scope, ExecutionProfile: p.ExecutionProfile.RenderExecutionProfile, Output: p.Output, Tracks: p.Tracks, Sources: p.Sources, Usages: p.Usages, Visuals: []RenderVisual{}, Audio: RenderAudioBasisV4(p.Audio), Captions: p.Captions, Fonts: p.Fonts, Placeholders: p.Placeholders, Capabilities: p.Capabilities}
}
func RenderPlanAudioProjectionV5(p RenderPlanV5) RenderPlanV4 {
	return RenderPlanV4{SchemaVersion: p.SchemaVersion, CompilerVersion: p.CompilerVersion, PlanDigest: p.PlanDigest, Scope: p.Scope, ExecutionProfile: p.ExecutionProfile.RenderExecutionProfile, Output: p.Output, Tracks: p.Tracks, Sources: p.Sources, Usages: p.Usages, Visuals: []RenderVisualV4{}, Audio: p.Audio, Captions: p.Captions, Fonts: p.Fonts, Placeholders: p.Placeholders, Capabilities: p.Capabilities}
}

func ValidateLegacyRenderPictureMotionSnapshot(snapshot Snapshot) error {
	for _, row := range snapshot.Clips {
		if row["pictureMotion"] != nil {
			return E("render_plan_unsupported", "此作品含图片运动，必须明确使用v5计划")
		}
	}
	return nil
}
