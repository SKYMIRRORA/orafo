package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	"orafo/internal/captionfonts"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type PlanResolver func(context.Context, domain.RenderSource) (string, error)

var PlanLimits = domain.RenderPlanLimits{Clips: 150, MaxDurationTick: 3600000, MaxSourceBytes: 4 << 30, MaxProbeCount: 150, DeadlineMs: 20000}

func planError(id, message string) error {
	e := domain.E("render_plan_unsupported", message)
	if id != "" {
		e.Details = domain.Row{"usageId": id}
	}
	return e
}
func planInt(r domain.Row, k string) (int64, error) {
	n, ok := r[k].(float64)
	if !ok {
		switch v := r[k].(type) {
		case int:
			n = float64(v)
			ok = true
		case int64:
			n = float64(v)
			ok = true
		case json.Number:
			n, _ = v.Float64()
			ok = true
		}
	}
	if !ok || !domain.RenderSafeInteger(n) {
		return 0, planError(domain.String(r, "id"), "计划需要可精确表示的整数："+k)
	}
	return int64(n), nil
}
func planRows(rows []domain.Row, scope domain.Project, asset bool) (map[string]domain.Row, error) {
	m := map[string]domain.Row{}
	for _, r := range rows {
		id := domain.String(r, "id")
		if !domain.ValidID(id) || m[id] != nil || domain.String(r, "projectId") != scope.ID || domain.String(r, "workspaceId") != scope.WorkspaceID {
			return nil, planError(id, "固定来源包含重复或跨项目身份")
		}
		if !asset {
			rev, e := planInt(r, "revision")
			if e != nil || rev < 1 || domain.String(r, "branchId") != scope.BranchID {
				return nil, planError(id, "固定来源包含错误方案或修订")
			}
		}
		m[id] = r
	}
	return m, nil
}
func integerRat(n int64) domain.RenderRational {
	return domain.RenderRational{Numerator: n, Denominator: 1}
}
func sourceEnd(start, duration int64, rate domain.RenderRational) (domain.RenderRational, error) {
	r := new(big.Rat).Add(new(big.Rat).SetInt64(start), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), ratValue(rate)))
	if !r.Num().IsInt64() || !r.Denom().IsInt64() {
		return domain.RenderRational{}, fmt.Errorf("source range overflow")
	}
	v := domain.RenderRational{Numerator: r.Num().Int64(), Denominator: r.Denom().Int64()}
	if !domain.RenderSafeInteger(float64(v.Numerator)) || !domain.RenderSafeInteger(float64(v.Denominator)) {
		return v, fmt.Errorf("source range unsafe")
	}
	return v, nil
}
func tempoStages(r domain.RenderRational) []domain.RenderRational {
	v := ratValue(r)
	two := big.NewRat(2, 1)
	half := big.NewRat(1, 2)
	out := []domain.RenderRational{}
	for v.Cmp(two) > 0 {
		out = append(out, integerRat(2))
		v.Quo(v, two)
	}
	for v.Cmp(half) < 0 {
		out = append(out, domain.RenderRational{Numerator: 1, Denominator: 2})
		v.Quo(v, half)
	}
	out = append(out, domain.RenderRational{Numerator: v.Num().Int64(), Denominator: v.Denom().Int64()})
	return out
}
func PlanAudioPolicy() domain.RenderAudio {
	return domain.RenderAudio{PolicyVersion: domain.RenderAudioPolicyVersion, SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", SampleFormat: "float64", Mix: "sum", Normalize: false, Gap: "zero", GainRange: [2]int{0, 4}, Contributors: []domain.RenderAudioContributor{}, Limiter: domain.RenderLimiter{Engine: "ffmpeg-alimiter-v2", Limit: .95, InputGain: 1, OutputGain: 1, AutoLevel: false, AttackMs: 5, ReleaseMs: 50, AutoRelease: false, AutoReleaseLevel: .5, LatencyCompensation: true}, Tail: "flush-then-trim-pad-to-output-sample-count"}
}

func (c *PlanCompiler) Compile(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver) (domain.RenderPlan, error) {
	if err := domain.ValidateLegacyRenderPictureMotionSnapshot(snap); err != nil {
		return domain.RenderPlan{}, err
	}
	for _, clip := range snap.Clips {
		if clip["visual"] != nil {
			return domain.RenderPlan{}, planError(domain.String(clip, "id"), "此作品含静态画面设置，必须明确使用 v3 计划")
		}
	}
	return c.compileBasis(ctx, snap, opt, resolve)
}

// The V2 algorithm remains fixed; V3 uses its time/audio/caption compilation
// as a private basis, then replaces and validates its own visual contract.
func (c *PlanCompiler) compileBasis(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver) (domain.RenderPlan, error) {
	return c.compileBasisWithAudioFades(ctx, snap, opt, resolve, false)
}

// V4 and V5 may opt into persisted audio envelopes. This does not change the
// common timing, stream selection, captions, or legacy audio policy.
func (c *PlanCompiler) compileBasisWithAudioFades(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver, allowAudioFades bool) (domain.RenderPlan, error) {
	return c.compileTimingBasis(ctx, snap, opt, resolve, allowAudioFades, false)
}

func (c *PlanCompiler) compileTimingBasis(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver, allowAudioFades, allowGraphic bool) (domain.RenderPlan, error) {
	if !allowAudioFades {
		if e := domain.ValidateLegacyRenderAudioSnapshot(snap); e != nil {
			return domain.RenderPlan{}, e
		}
	}
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var p domain.RenderPlan
	if e := validateMediaSnapshot(snap, opt, allowGraphic); e != nil {
		return p, planError("", e.Error())
	}
	if e := data.ValidateCaptionSources(snap); e != nil {
		return p, e
	}
	pr := snap.Project
	if !domain.ValidID(pr.ID) || !domain.ValidID(pr.WorkspaceID) || !domain.ValidID(pr.BranchID) || !domain.ValidID(pr.TimelineID) || pr.Revision < 1 || pr.BranchHeadRevision < 1 {
		return p, planError("", "计划范围不完整")
	}
	timeline := snap.Timeline
	tr, e := planInt(timeline, "revision")
	if e != nil {
		return p, e
	}
	if domain.String(timeline, "id") != pr.TimelineID || domain.String(timeline, "branchId") != pr.BranchID || domain.String(timeline, "projectId") != pr.ID || domain.Number(timeline, "timebase") != 1000 {
		return p, planError("", "时间线身份或时间基准不支持")
	}
	fr := domain.DecodeRow(timeline["frameRate"])
	if domain.Number(fr, "numerator") != 25 || domain.Number(fr, "denominator") != 1 {
		return p, planError("", "本版权威计划仅支持 25 fps，不能静默转换")
	}
	profile, e := c.Profile(ctx)
	if e != nil {
		return p, e
	}
	snapshotDigest, e := domain.RenderSnapshotDigest(snap)
	if e != nil {
		return p, planError("", "固定快照无法生成精确摘要")
	}
	p = domain.RenderPlan{SchemaVersion: 2, CompilerVersion: domain.RenderCompilerVersion, Scope: domain.RenderScope{WorkspaceID: pr.WorkspaceID, ProjectID: pr.ID, ProjectRevision: pr.Revision, BranchID: pr.BranchID, BranchHeadRevision: pr.BranchHeadRevision, TimelineID: pr.TimelineID, TimelineRevision: tr, SnapshotDigest: snapshotDigest}, ExecutionProfile: profile, Output: domain.RenderOutput{Mode: opt.Mode, Width: opt.Width, Height: opt.Height, FrameRate: domain.RenderRational{Numerator: 25, Denominator: 1}, PixelFormat: "yuv420p", Container: "mp4", VideoCodec: "h264", Timebase: 1000}, Tracks: []domain.RenderTrack{}, Sources: []domain.RenderSource{}, Usages: []domain.RenderUsage{}, Visuals: []domain.RenderVisual{}, Audio: PlanAudioPolicy(), Captions: []domain.RenderCaption{}, Fonts: []domain.RenderFont{}, Placeholders: []domain.RenderPlaceholder{}, Capabilities: domain.RenderCapabilities{AudioPreview: "server-proxy", VisualPreview: "supported-subset", FullPreviewExportParity: false}}
	tracks, e := planRows(snap.Tracks, pr, false)
	if e != nil {
		return p, e
	}
	takes, e := planRows(snap.Takes, pr, false)
	if e != nil {
		return p, e
	}
	entities, e := planRows(snap.Entities, pr, false)
	if e != nil {
		return p, e
	}
	assets, e := planRows(snap.Assets, pr, true)
	if e != nil {
		return p, e
	}
	if _, e = planRows(snap.Clips, pr, false); e != nil {
		return p, e
	}
	if _, e = planRows(snap.Captions, pr, false); e != nil {
		return p, e
	}
	for id, t := range tracks {
		rev, _ := planInt(t, "revision")
		order, er := planInt(t, "order")
		if er != nil {
			return p, er
		}
		if domain.String(t, "timelineId") != pr.TimelineID {
			return p, planError(id, "轨道不属于目标时间线")
		}
		muted, mutedOK := t["muted"].(bool)
		locked, lockedOK := t["locked"].(bool)
		if !mutedOK || !lockedOK {
			return p, planError(id, "轨道静音或锁定状态无效")
		}
		p.Tracks = append(p.Tracks, domain.RenderTrack{ID: id, Revision: rev, Kind: domain.String(t, "kind"), Order: order, Muted: muted, Locked: locked})
	}
	sort.Slice(p.Tracks, func(i, j int) bool {
		if p.Tracks[i].Order != p.Tracks[j].Order {
			return p.Tracks[i].Order < p.Tracks[j].Order
		}
		return p.Tracks[i].ID < p.Tracks[j].ID
	})
	needed := map[string]domain.RenderSource{}
	var total int64
	for _, row := range snap.Clips {
		id := domain.String(row, "id")
		track := tracks[domain.String(row, "trackId")]
		if track == nil || domain.String(row, "timelineId") != pr.TimelineID {
			return p, planError(id, "片段轨道或时间线身份损坏")
		}
		if domain.String(track, "kind") == "caption" {
			return p, planError(id, "字幕轨不能承载媒体片段")
		}
		for _, field := range []string{"keyframes", "transitions", "automation"} {
			if v, ok := row[field]; ok {
				b, _ := json.Marshal(v)
				if string(b) != "[]" && string(b) != "null" {
					return p, planError(id, "本版未支持曲线或转场："+field)
				}
			}
		}
		if domain.Number(row, "fadeInTick") != 0 || domain.Number(row, "fadeOutTick") != 0 {
			return p, planError(id, "本版未支持淡入淡出曲线")
		}
		start, er := planInt(row, "startTick")
		if er != nil {
			return p, er
		}
		duration, er := planInt(row, "durationTick")
		if er != nil {
			return p, er
		}
		sourceIn, er := planInt(row, "sourceInTick")
		if er != nil {
			return p, er
		}
		if start < 0 || duration <= 0 || start+duration > 3600000 || sourceIn < 0 {
			return p, planError(id, "片段时间范围无效")
		}
		p.Output.ProgramDurationTick = max(p.Output.ProgramDurationTick, start+duration)
		program := domain.RenderTickRange{StartTick: start, EndTick: start + duration, Timebase: 1000}
		ent := entities[domain.String(row, "entityId")]
		if ent == nil {
			return p, planError(id, "片段对象缺失")
		}
		if allowGraphic && domain.String(row, "kind") == "graphic" {
			continue
		}
		if domain.String(row, "kind") == "placeholder" {
			p.Placeholders = append(p.Placeholders, domain.RenderPlaceholder{UsageID: id, Program: program, Title: domain.String(ent, "title")})
			continue
		}
		if domain.String(row, "kind") != "media" {
			return p, planError(id, "片段种类未支持")
		}
		take := takes[domain.String(row, "takeId")]
		if take == nil || domain.String(take, "entityId") != domain.String(ent, "id") {
			return p, planError(id, "固定 Take 不属于此对象")
		}
		asset := assets[domain.String(take, "assetId")]
		if asset == nil {
			return p, planError(id, "固定原件缺失")
		}
		aid := domain.String(asset, "id")
		size, er := planInt(asset, "size")
		if er != nil || size <= 0 || !domain.ValidSHA256(domain.String(asset, "sha256")) {
			return p, planError(id, "原件缺少精确字节身份")
		}
		rateRow := domain.DecodeRow(row["playbackRate"])
		num, er := planInt(rateRow, "numerator")
		if er != nil {
			return p, er
		}
		den, er := planInt(rateRow, "denominator")
		if er != nil || den <= 0 || num <= 0 {
			return p, planError(id, "变速比无效")
		}
		rate, er := parseRenderRatio(fmt.Sprintf("%d/%d", num, den))
		if er != nil || float64(num)/float64(den) < .125 || float64(num)/float64(den) > 8 {
			return p, planError(id, "变速比不在支持范围")
		}
		end, er := sourceEnd(sourceIn, duration, rate)
		if er != nil {
			return p, planError(id, er.Error())
		}
		gain, ok := row["volume"].(float64)
		if !ok {
			switch v := row["volume"].(type) {
			case int:
				gain = float64(v)
				ok = true
			}
		}
		if !ok || math.IsNaN(gain) || math.IsInf(gain, 0) || gain < 0 || gain > 4 {
			return p, planError(id, "线性增益须在 0 至 4")
		}
		rev, _ := planInt(row, "revision")
		takeRev, _ := planInt(take, "revision")
		entRev, _ := planInt(ent, "revision")
		trackRev, _ := planInt(track, "revision")
		p.Usages = append(p.Usages, domain.RenderUsage{UsageID: id, UsageRevision: rev, EntityID: domain.String(ent, "id"), EntityRevision: entRev, TakeID: domain.String(take, "id"), TakeRevision: takeRev, AssetID: aid, TrackID: domain.String(track, "id"), TrackRevision: trackRev, Program: program, Source: domain.RenderSourceRange{Start: integerRat(sourceIn), End: end, Timebase: 1000}, PlaybackRate: rate, GainLinear: gain})
		if _, ok := needed[aid]; !ok {
			total += size
			needed[aid] = domain.RenderSource{AssetID: aid, ProjectID: pr.ID, SHA256: domain.String(asset, "sha256"), Size: size, MIMEType: domain.String(asset, "mimeType")}
		}
	}
	if total > PlanLimits.MaxSourceBytes || len(needed) > 150 {
		return p, domain.E("render_plan_limit", "实际原件超过本次完整核验预算，未返回部分计划")
	}
	ids := []string{}
	for id := range needed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// Resolve once per AssetID. Probes are shared only after that actor's exact
	// asset identity and actual bytes have been validated by the resolver.
	for _, id := range ids {
		s := needed[id]
		file, er := resolve(ctx, s)
		if er != nil {
			return p, er
		}
		streams, image, er := c.ProbeSource(ctx, pr.WorkspaceID+":"+s.SHA256+fmt.Sprint(":", s.Size)+":"+profile.FFprobeBuildDigest, file, s.MIMEType)
		if er != nil {
			return p, er
		}
		s.Streams = streams
		s.Image = image
		s.ProbeDigest = domain.RenderDigest(struct {
			Streams []domain.RenderStream
			Image   *domain.RenderImage
		}{streams, image})
		needed[id] = s
		p.Sources = append(p.Sources, s)
	}
	order := map[string]int{}
	for i, t := range p.Tracks {
		order[t.ID] = i
	}
	sort.Slice(p.Usages, func(i, j int) bool {
		a, b := p.Usages[i], p.Usages[j]
		if order[a.TrackID] != order[b.TrackID] {
			return order[a.TrackID] < order[b.TrackID]
		}
		if a.Program.StartTick != b.Program.StartTick {
			return a.Program.StartTick < b.Program.StartTick
		}
		return a.UsageID < b.UsageID
	})
	for _, u := range p.Usages {
		s := needed[u.AssetID]
		var video, audio *domain.RenderStream
		for i := range s.Streams {
			st := &s.Streams[i]
			if video == nil && st.Type == "video" {
				video = st
			}
			if audio == nil && st.Type == "audio" {
				audio = st
			}
		}
		// v2 separates visual tracks from all audio contributions. A video
		// original placed on an audio track is not an extra picture layer.
		trackKind := domain.String(tracks[u.TrackID], "kind")
		if trackKind != "video" && trackKind != "image" {
			video = nil
		}
		for _, st := range []*domain.RenderStream{video, audio} {
			if st != nil && s.Image == nil {
				seconds := new(big.Rat).Quo(ratValue(u.Source.End), big.NewRat(1000, 1))
				maxSource := new(big.Rat).Mul(new(big.Rat).SetInt64(st.DurationPTS), ratValue(st.Timebase))
				if seconds.Cmp(maxSource) > 0 {
					return p, planError(u.UsageID, "片段源范围超过实际媒体流时长")
				}
			}
		}
		if video != nil {
			ix := video.Index
			p.Visuals = append(p.Visuals, domain.RenderVisual{UsageID: u.UsageID, StreamIndex: &ix, ZOrder: len(p.Visuals), FrameStart: (u.Program.StartTick + 39) / 40, FrameEndExclusive: (u.Program.EndTick + 39) / 40, Fit: "contain", Pad: "#11151b", SampleAspectRatio: integerRat(1), Opacity: 1, Transform: "identity", Transition: "none"})
		}
		if audio != nil {
			matrix := [][]float64{{1, 0}, {0, 1}}
			if audio.Channels == 1 {
				matrix = [][]float64{{1}, {1}}
			}
			muted, _ := tracks[u.TrackID]["muted"].(bool)
			p.Audio.Contributors = append(p.Audio.Contributors, domain.RenderAudioContributor{UsageID: u.UsageID, SourceAssetID: u.AssetID, StreamIndex: audio.Index, ProgramStartSample: u.Program.StartTick * 48, ProgramEndSampleExclusive: u.Program.EndTick * 48, GainLinear: u.GainLinear, Muted: muted, ChannelMatrix: matrix, Tempo: domain.RenderTempo{Engine: "ffmpeg-atempo-v1", Stages: tempoStages(u.PlaybackRate)}})
		}
	}
	fontSet := map[string]bool{}
	if len(p.Placeholders) > 0 {
		fontID := domain.DefaultCaptionStyle().FontID
		fontSet[fontID] = true
		for _, v := range p.Placeholders {
			if er := captionfonts.CheckText(fontID, "ANIMATIC / PLACEHOLDER "+v.Title); er != nil {
				return p, er
			}
		}
	}
	captionRows := []domain.Row{}
	for _, r := range snap.Captions {
		if domain.String(r, "timelineId") != pr.TimelineID {
			return p, planError(domain.String(r, "id"), "字幕不属于目标时间线")
		}
		style, er := captionStyle(r)
		if er != nil {
			return p, er
		}
		if style == nil {
			st := domain.DefaultCaptionStyle()
			style = &st
		}
		start, er := planInt(r, "startTick")
		if er != nil {
			return p, er
		}
		end, er := planInt(r, "endTick")
		if er != nil {
			return p, er
		}
		rev, er := planInt(r, "revision")
		if er != nil {
			return p, er
		}
		if domain.Number(r, "timebase") != 1000 || start < 0 || end <= start {
			return p, planError(domain.String(r, "id"), "字幕范围无效")
		}
		outputEnd := (p.Output.ProgramDurationTick + 39) / 40 * 40
		if end > outputEnd {
			err := domain.E("render_plan_unsupported", "字幕超出节目最后一帧，请在字幕排版中调整范围或明确延长片段；没有裁切字幕或延长作品")
			err.Details = domain.Row{"captionId": domain.String(r, "id"), "startTick": start, "endTick": end, "outputDurationTick": outputEnd, "timebase": 1000}
			return p, err
		}
		if e = captionfonts.CheckText(style.FontID, domain.String(r, "text")); e != nil {
			return p, e
		}
		fontSet[style.FontID] = true
		anchor := domain.DecodeRow(r["sourceAnchor"])
		if anchor == nil {
			anchor = domain.Row{}
		}
		p.Captions = append(p.Captions, domain.RenderCaption{ID: domain.String(r, "id"), Revision: rev, StartTick: start, EndTick: end, Timebase: 1000, Text: domain.String(r, "text"), Style: style, SourceAnchor: anchor})
		copy := domain.Row{}
		for k, v := range r {
			copy[k] = v
		}
		b, _ := json.Marshal(style)
		var st domain.Row
		json.Unmarshal(b, &st)
		copy["style"] = st
		captionRows = append(captionRows, copy)
	}
	sort.Slice(p.Captions, func(i, j int) bool { return p.Captions[i].ID < p.Captions[j].ID })
	fontIDs := []string{}
	for id := range fontSet {
		fontIDs = append(fontIDs, id)
	}
	sort.Strings(fontIDs)
	for _, id := range fontIDs {
		font, _, er := captionfonts.Resolve(id)
		if er != nil {
			return p, er
		}
		p.Fonts = append(p.Fonts, domain.RenderFont{ID: id, SHA256: font.SHA256, RendererVersion: profile.CaptionEngineVersion})
	}
	if opt.Mode == "final" {
		validation := snap
		validation.Captions = captionRows
		if e = ValidateStyledCaptionLayouts(ctx, validation, opt); e != nil {
			return p, e
		}
	}
	p.Output.FrameCount = (p.Output.ProgramDurationTick + 39) / 40
	p.Output.OutputDurationTick = p.Output.FrameCount * 40
	p.Output.AudioSampleCount = p.Output.OutputDurationTick * 48
	p.Audio.PolicyDigest = domain.RenderAudioDigest(p.Audio)
	p.PlanDigest = domain.RenderPlanDigest(p)
	if e = domain.ValidateRenderPlanIdentity(p); e != nil {
		return p, e
	}
	b, _ := json.Marshal(p)
	if len(b) > 2<<20 {
		return p, domain.E("render_plan_limit", "完整计划超过 2 MiB 上限")
	}
	if e = ctx.Err(); e != nil {
		return p, e
	}
	return p, nil
}

func PlanCaptionRows(p domain.RenderPlan) []domain.Row {
	out := []domain.Row{}
	for _, v := range p.Captions {
		b, _ := json.Marshal(v)
		var r domain.Row
		json.Unmarshal(b, &r)
		out = append(out, r)
	}
	return out
}
func PlanMode(opt Options) string { return strings.ToLower(opt.Mode) }
