package domain

const (
	RenderCompilerVersionV6   = "orafo-render-plan-v6"
	RenderEngineVersionV6     = "orafo-ffmpeg-plan-v6"
	RenderProfileIDV6         = "ffmpeg-timeline-v6"
	ProgramPreviewKindV6      = "program-v6"
	ProgramPreviewRenditionV6 = "program-mp4-original-v6"
	GraphicPixelPolicyV6      = "canvas-straight-rgba-linear-tick-alpha-v1"
)

// Both fixed Canvas implementations are retained. The complete profile digest
// selects executable bytes; accepting a version never permits a substitution.
func SupportedGraphicCanvasRendererV6(version string) bool {
	return version == "orafo-graphic-canvas-v1" || version == "orafo-graphic-canvas-v2"
}

type GraphicCanvasFontV6 struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}
type GraphicCanvasProfileV6 struct {
	SchemaVersion     int                   `json:"schemaVersion"`
	RendererVersion   string                `json:"rendererVersion"`
	Digest            string                `json:"digest"`
	BaseProfileDigest string                `json:"baseProfileDigest"`
	NodeVersion       string                `json:"nodeVersion"`
	BrowserVersion    string                `json:"browserVersion"`
	ModuleSHA256      string                `json:"moduleSHA256"`
	Fonts             []GraphicCanvasFontV6 `json:"fonts"`
}
type RenderExecutionProfileV6 struct {
	RenderExecutionProfileV5
	GraphicMotionModel string                 `json:"graphicMotionModel"`
	GraphicPixelPolicy string                 `json:"graphicPixelPolicy"`
	GraphicCanvas      GraphicCanvasProfileV6 `json:"graphicCanvas"`
}
type GraphicRasterProofV6 struct {
	InputDigest string `json:"inputDigest"`
	SHA256      string `json:"sha256"`
	Bytes       int    `json:"bytes"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}
type RenderGraphicV6 struct {
	UsageID           string               `json:"usageId"`
	UsageRevision     int64                `json:"usageRevision"`
	TrackID           string               `json:"trackId"`
	TrackRevision     int64                `json:"trackRevision"`
	Program           RenderTickRange      `json:"program"`
	FrameStart        int64                `json:"frameStart"`
	FrameEndExclusive int64                `json:"frameEndExclusive"`
	Graphic           GraphicClipV1        `json:"graphic"`
	Raster            GraphicRasterProofV6 `json:"raster"`
}
type RenderLayerV6 struct {
	Kind    string `json:"kind"`
	UsageID string `json:"usageId"`
}

// V6 has its own wire identity, queue, renderer and complete proof. Older
// accepted plans never acquire optional graphic fields or a changed digest.
type RenderPlanV6 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	CompilerVersion  string                   `json:"compilerVersion"`
	PlanDigest       string                   `json:"planDigest"`
	Scope            RenderScope              `json:"scope"`
	ExecutionProfile RenderExecutionProfileV6 `json:"executionProfile"`
	Output           RenderOutput             `json:"output"`
	Tracks           []RenderTrack            `json:"tracks"`
	Sources          []RenderSource           `json:"sources"`
	Usages           []RenderUsage            `json:"usages"`
	Visuals          []RenderVisualV5         `json:"visuals"`
	Graphics         []RenderGraphicV6        `json:"graphics"`
	Layers           []RenderLayerV6          `json:"layers"`
	Audio            RenderAudioV4            `json:"audio"`
	Captions         []RenderCaption          `json:"captions"`
	Fonts            []RenderFont             `json:"fonts"`
	Placeholders     []RenderPlaceholder      `json:"placeholders"`
	Capabilities     RenderCapabilities       `json:"capabilities"`
}
type RenderPlanLimitsV6 struct {
	RenderPlanLimitsV5
	MaxGraphics int `json:"maxGraphics"`
}
type RenderPlanResponseV6 struct {
	Scope     RenderReadScope    `json:"scope"`
	CheckedAt string             `json:"checkedAt"`
	Plan      RenderPlanV6       `json:"plan"`
	Access    []RenderAccess     `json:"access"`
	Limits    RenderPlanLimitsV6 `json:"limits"`
}

func RenderPlanDigestV6(p RenderPlanV6) string                { p.PlanDigest = ""; return RenderDigest(p) }
func RenderProfileDigestV6(p RenderExecutionProfileV6) string { p.Digest = ""; return RenderDigest(p) }
func RenderProbeDigestV6(s RenderSource) string {
	return RenderDigest(struct {
		SchemaVersion int
		Direction     string
		Streams       []RenderStream
		Image         *RenderImage
	}{6, "identity-square-pixels-only", s.Streams, s.Image})
}
func RenderPlanSummaryV6(p RenderPlanV6) AudioPreviewPlan {
	return AudioPreviewPlan{SchemaVersion: 6, PlanDigest: p.PlanDigest, SnapshotDigest: p.Scope.SnapshotDigest, ProjectRevision: p.Scope.ProjectRevision, BranchHeadRevision: p.Scope.BranchHeadRevision, TimelineID: p.Scope.TimelineID, TimelineRevision: p.Scope.TimelineRevision, CompilerVersion: p.CompilerVersion, RendererVersion: p.ExecutionProfile.RendererVersion, ExecutionProfileDigest: p.ExecutionProfile.Digest, AudioPolicyDigest: p.Audio.PolicyDigest, SourceDigest: RenderDigest(p.Sources)}
}

// Private data views for unchanged timing, audio, probe and caption routines.
// Their version/digest remains V6 and must never be sent to a V5 executor.
func RenderPlanCommonV6(p RenderPlanV6) RenderPlanV5 {
	return RenderPlanV5{SchemaVersion: 6, CompilerVersion: p.CompilerVersion, PlanDigest: p.PlanDigest, Scope: p.Scope, ExecutionProfile: p.ExecutionProfile.RenderExecutionProfileV5, Output: p.Output, Tracks: p.Tracks, Sources: p.Sources, Usages: p.Usages, Visuals: p.Visuals, Audio: p.Audio, Captions: p.Captions, Fonts: p.Fonts, Placeholders: p.Placeholders, Capabilities: p.Capabilities}
}
func RenderPlanBasisV6(p RenderPlanV6) RenderPlan { return RenderPlanBasisV5(RenderPlanCommonV6(p)) }
func RenderPlanAudioProjectionV6(p RenderPlanV6) RenderPlanV4 {
	return RenderPlanAudioProjectionV5(RenderPlanCommonV6(p))
}
