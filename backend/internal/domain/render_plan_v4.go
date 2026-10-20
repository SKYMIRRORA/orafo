package domain

// V4 is a distinct fixed contract. V2 remains byte-for-byte unchanged, including
// its opaque contain padding. These plans never mutate or upgrade stored V2 jobs.
const RenderPlanVersionV4 = 4
const RenderCompilerVersionV4 = "orafo-render-plan-v4"
const RenderEngineVersionV4 = "orafo-ffmpeg-plan-v4"
const RenderProfileIDV4 = "ffmpeg-timeline-v4"
const RenderLegacyLayerV4 = RenderLegacyLayerV3
const RenderStaticLayerV4 = RenderStaticLayerV3
const ProgramPreviewKindV4 = "program-v4"
const ProgramPreviewRenditionV4 = "program-mp4-original-v4"

type RenderVisualV4 struct {
	UsageID           string              `json:"usageId"`
	StreamIndex       *int                `json:"streamIndex"`
	ZOrder            int                 `json:"zOrder"`
	FrameStart        int64               `json:"frameStart"`
	FrameEndExclusive int64               `json:"frameEndExclusive"`
	LayerMode         string              `json:"layerMode"`
	Visual            *ClipVisual         `json:"visual"`
	Geometry          *ClipVisualGeometry `json:"geometry"`
}
type RenderPlanV4 struct {
	SchemaVersion    int                    `json:"schemaVersion"`
	CompilerVersion  string                 `json:"compilerVersion"`
	PlanDigest       string                 `json:"planDigest"`
	Scope            RenderScope            `json:"scope"`
	ExecutionProfile RenderExecutionProfile `json:"executionProfile"`
	Output           RenderOutput           `json:"output"`
	Tracks           []RenderTrack          `json:"tracks"`
	Sources          []RenderSource         `json:"sources"`
	Usages           []RenderUsage          `json:"usages"`
	Visuals          []RenderVisualV4       `json:"visuals"`
	Audio            RenderAudioV4          `json:"audio"`
	Captions         []RenderCaption        `json:"captions"`
	Fonts            []RenderFont           `json:"fonts"`
	Placeholders     []RenderPlaceholder    `json:"placeholders"`
	Capabilities     RenderCapabilities     `json:"capabilities"`
}
type RenderPlanResponseV4 struct {
	Scope     RenderReadScope  `json:"scope"`
	CheckedAt string           `json:"checkedAt"`
	Plan      RenderPlanV4     `json:"plan"`
	Access    []RenderAccess   `json:"access"`
	Limits    RenderPlanLimits `json:"limits"`
}

func RenderPlanDigestV4(p RenderPlanV4) string { p.PlanDigest = ""; return RenderDigest(p) }
func RenderProbeDigestV4(s RenderSource) string {
	return RenderDigest(struct {
		SchemaVersion int
		Direction     string
		Streams       []RenderStream
		Image         *RenderImage
	}{4, "identity-square-pixels-only", s.Streams, s.Image})
}
func RenderPlanSummaryV4(p RenderPlanV4) AudioPreviewPlan {
	return AudioPreviewPlan{4, p.PlanDigest, p.Scope.SnapshotDigest, p.Scope.ProjectRevision, p.Scope.BranchHeadRevision, p.Scope.TimelineID, p.Scope.TimelineRevision, p.CompilerVersion, p.ExecutionProfile.RendererVersion, p.ExecutionProfile.Digest, p.Audio.PolicyDigest, RenderDigest(p.Sources)}
}

// RenderPlanBasisV4 exposes only the shared time/audio/caption fields to helpers.
// It is not a V2 executable plan and must never enter a V2 executor or cache.
func RenderPlanBasisV4(p RenderPlanV4) RenderPlan {
	return RenderPlan{SchemaVersion: p.SchemaVersion, CompilerVersion: p.CompilerVersion, PlanDigest: p.PlanDigest, Scope: p.Scope, ExecutionProfile: p.ExecutionProfile, Output: p.Output, Tracks: p.Tracks, Sources: p.Sources, Usages: p.Usages, Visuals: []RenderVisual{}, Audio: RenderAudioBasisV4(p.Audio), Captions: p.Captions, Fonts: p.Fonts, Placeholders: p.Placeholders, Capabilities: p.Capabilities}
}
func RenderPlanV4FromBasis(p RenderPlan) RenderPlanV4 {
	return RenderPlanV4{SchemaVersion: 4, CompilerVersion: RenderCompilerVersionV4, Scope: p.Scope, ExecutionProfile: p.ExecutionProfile, Output: p.Output, Tracks: p.Tracks, Sources: p.Sources, Usages: p.Usages, Visuals: []RenderVisualV4{}, Audio: RenderAudioV4FromBasis(p.Audio), Captions: p.Captions, Fonts: p.Fonts, Placeholders: p.Placeholders, Capabilities: p.Capabilities}
}
func ValidateRenderPlanIdentityV4(p RenderPlanV4) error {
	bad := func() error {
		return E("render_plan_unsupported", "v4 画面计划的版本、固定几何或来源关系无效")
	}
	if p.SchemaVersion != 4 || p.CompilerVersion != RenderCompilerVersionV4 || p.ExecutionProfile.ID != RenderProfileIDV4 || p.ExecutionProfile.RendererVersion != RenderEngineVersionV4 || p.ExecutionProfile.ProbeSchemaVersion != 4 || p.ExecutionProfile.Digest != RenderProfileDigest(p.ExecutionProfile) || !ValidSHA256(p.PlanDigest) || p.PlanDigest != RenderPlanDigestV4(p) || p.Visuals == nil {
		return bad()
	}
	// Reuse the immutable V2 relationship checker on an ephemeral projection.
	// Source/profile digests are projected solely for that checker; P is untouched.
	q := RenderPlanBasisV4(p)
	q.SchemaVersion = 2
	q.CompilerVersion = RenderCompilerVersion
	q.ExecutionProfile.ID = "ffmpeg-timeline-v2"
	q.ExecutionProfile.RendererVersion = RenderEngineVersion
	q.ExecutionProfile.ProbeSchemaVersion = 1
	q.ExecutionProfile.Digest = RenderProfileDigest(q.ExecutionProfile)
	q.Sources = append([]RenderSource{}, p.Sources...)
	for i, s := range p.Sources {
		if s.ProbeDigest != RenderProbeDigestV4(s) {
			return bad()
		}
		q.Sources[i].ProbeDigest = RenderDigest(struct {
			Streams []RenderStream
			Image   *RenderImage
		}{s.Streams, s.Image})
	}
	usages := map[string]RenderUsage{}
	sources := map[string]RenderSource{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	var rasterPixels int64
	for _, v := range p.Visuals {
		u, ok := usages[v.UsageID]
		if !ok || v.StreamIndex == nil {
			return bad()
		}
		q.Visuals = append(q.Visuals, RenderVisual{UsageID: v.UsageID, StreamIndex: v.StreamIndex, ZOrder: v.ZOrder, FrameStart: v.FrameStart, FrameEndExclusive: v.FrameEndExclusive, Fit: "contain", Pad: "#11151b", SampleAspectRatio: RenderRational{1, 1}, Opacity: 1, Transform: "identity", Transition: "none"})
		width, height := 0, 0
		for _, st := range sources[u.AssetID].Streams {
			if st.Index == *v.StreamIndex && st.Type == "video" {
				width, height = st.Width, st.Height
			}
		}
		// Every actual V4 visual input is decoded, including legacy padding and
		// zero-opacity layers. A small explicit layer cannot bypass these bounds.
		if width <= 0 || height <= 0 {
			return bad()
		}
		if width > 16384 || height > 16384 || int64(width)*int64(height) > 32<<20 {
			return E("render_plan_limit", "静态画面来源栅格超过执行预算")
		}
		if v.LayerMode == RenderLegacyLayerV4 {
			if v.Visual != nil || v.Geometry != nil {
				return bad()
			}
			if p.Output.Width <= 0 || p.Output.Height <= 0 || p.Output.Width > 16384 || p.Output.Height > 16384 || int64(p.Output.Width)*int64(p.Output.Height) > 16<<20 {
				return E("render_plan_limit", "旧布局画面栅格超过执行预算")
			}
			rasterPixels += int64(p.Output.Width) * int64(p.Output.Height)
			continue
		}
		if v.LayerMode != RenderStaticLayerV4 || v.Visual == nil || v.Geometry == nil || v.Visual.Validate() != nil {
			return bad()
		}
		g, e := ResolveClipVisualGeometry(*v.Visual, width, height, p.Output.Width, p.Output.Height)
		if e != nil || g != *v.Geometry {
			return bad()
		}
		// At most 16M pixels per transformed layer / 64M for the fixed plan. Bound
		// decoded source rasters as well; a large crop does not shrink decoder memory.
		if g.ScaledPixels.Width > 16384 || g.ScaledPixels.Height > 16384 || int64(g.ScaledPixels.Width)*int64(g.ScaledPixels.Height) > 16<<20 {
			return E("render_plan_limit", "静态画面栅格超过执行预算")
		}
		rasterPixels += int64(g.ScaledPixels.Width) * int64(g.ScaledPixels.Height)
	}
	if rasterPixels > 64<<20 {
		return E("render_plan_limit", "静态画面总栅格超过执行预算")
	}
	if e := ValidateRenderAudioV4(p); e != nil {
		return e
	}
	q.Audio.PolicyVersion = RenderAudioPolicyVersion
	q.Audio.PolicyDigest = RenderAudioDigest(q.Audio)
	q.PlanDigest = RenderPlanDigest(q)
	return ValidateRenderPlanIdentity(q)
}

// A valid rehashed plan must still represent the frozen per-usage intent. The
// snapshot digest alone cannot prove that a renderer consumed its visual field.
func ValidateRenderVisualSnapshotV4(snapshot Snapshot, p RenderPlanV4) error {
	clips := map[string]Row{}
	for _, r := range snapshot.Clips {
		clips[String(r, "id")] = r
	}
	explicit := map[string]bool{}
	for _, layer := range p.Visuals {
		row, ok := clips[layer.UsageID]
		if !ok {
			return E("render_plan_unsupported", "固定画面使用不属于保存快照")
		}
		v, e := ClipVisualFrom(row["visual"])
		if e != nil {
			return e
		}
		if v == nil {
			if layer.LayerMode != RenderLegacyLayerV4 || layer.Visual != nil {
				return E("render_plan_unsupported", "固定旧片段画面意图不一致")
			}
		} else {
			if layer.LayerMode != RenderStaticLayerV4 || layer.Visual == nil || *layer.Visual != *v {
				return E("render_plan_unsupported", "固定片段画面参数与保存快照不一致")
			}
			explicit[layer.UsageID] = true
		}
	}
	for id, row := range clips {
		if row["visual"] != nil && !explicit[id] {
			return E("render_plan_unsupported", "固定画面计划遗漏显式片段设置")
		}
	}
	return nil
}
