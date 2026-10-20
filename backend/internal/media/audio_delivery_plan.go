package media

import (
	"encoding/json"
	"math"
	"orafo/internal/domain"
	"sort"
	"strings"
)

// CompileAudioRenderPlanV1 is pure: facts must be probed from already authorized,
// hash-verified originals by the future service boundary. It never reads files,
// probes FFmpeg, writes domain data, or changes a saved video plan.
func CompileAudioRenderPlanV1(snap domain.Snapshot, profile domain.AudioRenderProfile, facts []domain.RenderSource) (domain.AudioRenderPlanV1, error) {
	var p domain.AudioRenderPlanV1
	if e := domain.ValidateAudioRenderProfileV1(profile); e != nil {
		return p, e
	}
	fail := func(id, msg string) (domain.AudioRenderPlanV1, error) {
		e := domain.E("audio_render_unsupported", msg)
		if id != "" {
			e.Details = domain.Row{"usageId": id}
		}
		return domain.AudioRenderPlanV1{}, e
	}
	pr := snap.Project
	for _, id := range []string{pr.ID, pr.WorkspaceID, pr.BranchID, pr.TimelineID} {
		if !domain.ValidID(id) {
			return fail("", "音频计划范围不完整")
		}
	}
	if pr.Revision < 1 || pr.BranchHeadRevision < 1 || len(snap.Clips) == 0 || len(snap.Clips) > 150 {
		return fail("", "音频时间线需要 1 至 150 个片段")
	}
	timelines, e := planRows([]domain.Row{snap.Timeline}, pr, false)
	if e != nil {
		return p, e
	}
	timeline := timelines[pr.TimelineID]
	tr, e := planInt(timeline, "revision")
	if e != nil || domain.Number(timeline, "timebase") != 1000 {
		return fail("", "音频时间线身份或时基无效")
	}
	tracks, e := planRows(snap.Tracks, pr, false)
	if e != nil {
		return p, e
	}
	entities, e := planRows(snap.Entities, pr, false)
	if e != nil {
		return p, e
	}
	takes, e := planRows(snap.Takes, pr, false)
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
	digest, e := domain.RenderSnapshotDigest(snap)
	if e != nil {
		return p, e
	}
	p = domain.AudioRenderPlanV1{Kind: domain.AudioRenderKindV1, SchemaVersion: 1, CompilerVersion: domain.AudioRenderCompilerV1, Scope: domain.RenderScope{WorkspaceID: pr.WorkspaceID, ProjectID: pr.ID, ProjectRevision: pr.Revision, BranchID: pr.BranchID, BranchHeadRevision: pr.BranchHeadRevision, TimelineID: pr.TimelineID, TimelineRevision: tr, SnapshotDigest: digest}, ExecutionProfile: profile, Output: domain.AudioRenderOutputV1{Mode: "final", Container: "wav", Codec: "pcm_s24le", SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", BitsPerSample: 24, Timebase: 1000, Normalization: "none", DitherPolicy: "none-v1", DurationPolicy: "timeline-program-exact-ms-v1"}, Tracks: []domain.RenderTrack{}, Sources: []domain.RenderSource{}, Usages: []domain.RenderUsage{}, Audio: domain.AudioRenderAudioPolicyV1(), Exclusions: []domain.AudioRenderExclusionV1{}}
	for id, t := range tracks {
		rev, _ := planInt(t, "revision")
		order, er := planInt(t, "order")
		muted, mok := t["muted"].(bool)
		locked, lok := t["locked"].(bool)
		if er != nil || !mok || !lok || domain.String(t, "timelineId") != pr.TimelineID {
			return fail(id, "音轨身份、顺序或状态无效")
		}
		p.Tracks = append(p.Tracks, domain.RenderTrack{ID: id, Revision: rev, Kind: domain.String(t, "kind"), Order: order, Muted: muted, Locked: locked})
	}
	sort.Slice(p.Tracks, func(i, j int) bool {
		a, b := p.Tracks[i], p.Tracks[j]
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return a.ID < b.ID
	})
	probes := map[string]domain.RenderSource{}
	for _, src := range facts {
		if !domain.ValidID(src.AssetID) || probes[src.AssetID].AssetID != "" {
			return fail("", "音频探测身份重复或无效")
		}
		src.Streams = append([]domain.RenderStream{}, src.Streams...)
		for i := range src.Streams {
			if src.Streams[i].FrameRate != nil {
				rate := *src.Streams[i].FrameRate
				src.Streams[i].FrameRate = &rate
			}
		}
		probes[src.AssetID] = src
	}
	needed := map[string]domain.RenderSource{}
	for _, row := range snap.Clips {
		id := domain.String(row, "id")
		track := tracks[domain.String(row, "trackId")]
		kind := domain.String(track, "kind")
		if track == nil || kind == "caption" || domain.String(row, "timelineId") != pr.TimelineID {
			return fail(id, "片段轨道与时间线关系无效")
		}
		start, e1 := planInt(row, "startTick")
		duration, e2 := planInt(row, "durationTick")
		if e1 != nil || e2 != nil || start < 0 || duration < 1 || duration > 3600000 || start > 3600000-duration || domain.Number(row, "timebase") != 1000 {
			return fail(id, "音频节目区间无效")
		}
		p.Output.ProgramDurationTick = max(p.Output.ProgramDurationTick, start+duration)
		program := domain.RenderTickRange{StartTick: start, EndTick: start + duration, Timebase: 1000}
		ent := entities[domain.String(row, "entityId")]
		if ent == nil {
			return fail(id, "片段对象缺失")
		}
		if domain.String(row, "kind") == "placeholder" {
			if kind != "video" && kind != "image" {
				return fail(id, "声音占位尚无实际来源")
			}
			if row["audioFades"] != nil {
				return fail(id, "声音包络不能附于占位")
			}
			p.Exclusions = append(p.Exclusions, domain.AudioRenderExclusionV1{UsageID: id, TrackID: domain.String(track, "id"), Program: program, Reason: "visual-placeholder"})
			continue
		}
		if domain.String(row, "kind") != "media" {
			return fail(id, "不支持的音频片段类型")
		}
		take := takes[domain.String(row, "takeId")]
		if take == nil || domain.String(take, "entityId") != domain.String(ent, "id") {
			return fail(id, "固定版本不属于此对象")
		}
		asset := assets[domain.String(take, "assetId")]
		if asset == nil {
			return fail(id, "音频原件缺失")
		}
		aid := domain.String(asset, "id")
		size, er := planInt(asset, "size")
		mime := domain.String(asset, "mimeType")
		if er != nil || size <= 0 || !domain.ValidSHA256(domain.String(asset, "sha256")) {
			return fail(id, "原件字节身份无效")
		}
		src, exists := needed[aid]
		if !exists {
			if strings.HasPrefix(mime, "image/") {
				src = domain.RenderSource{AssetID: aid, ProjectID: pr.ID, SHA256: domain.String(asset, "sha256"), Size: size, MIMEType: mime, Streams: []domain.RenderStream{}}
				src.ProbeDigest = domain.AudioRenderProbeDigestV1(src)
			} else {
				var ok bool
				src, ok = probes[aid]
				if !ok {
					return fail(id, "尚无已核验音频来源的探测事实")
				}
			}
			if src.ProjectID != pr.ID || src.SHA256 != domain.String(asset, "sha256") || src.Size != size || src.MIMEType != mime || src.ProbeDigest != domain.AudioRenderProbeDigestV1(src) {
				return fail(id, "探测事实与固定原件不一致")
			}
			needed[aid] = src
		}
		var stream *domain.RenderStream
		for i := range src.Streams {
			if src.Streams[i].Type == "audio" && (stream == nil || src.Streams[i].Index < stream.Index) {
				stream = &src.Streams[i]
			}
		}
		if stream == nil {
			if kind == "audio" || kind == "dialogue" || kind == "music" || kind == "sfx" || strings.HasPrefix(mime, "audio/") || row["audioFades"] != nil {
				return fail(id, "声音使用没有可执行音频流")
			}
			p.Exclusions = append(p.Exclusions, domain.AudioRenderExclusionV1{UsageID: id, AssetID: aid, TrackID: domain.String(track, "id"), Program: program, Reason: "no-audio-stream"})
			continue
		}
		for _, field := range []string{"keyframes", "transitions", "automation"} {
			if v, ok := row[field]; ok {
				b, er := json.Marshal(v)
				if er != nil || (string(b) != "null" && string(b) != "[]") {
					return fail(id, "音频计划暂不支持曲线或转场："+field)
				}
			}
		}
		if domain.Number(row, "fadeInTick") != 0 || domain.Number(row, "fadeOutTick") != 0 {
			return fail(id, "旧式声音淡变字段不受支持")
		}
		in, e1 := planInt(row, "sourceInTick")
		rateRow := domain.DecodeRow(row["playbackRate"])
		num, e2 := planInt(rateRow, "numerator")
		den, e3 := planInt(rateRow, "denominator")
		if e1 != nil || e2 != nil || e3 != nil || in < 0 || num <= 0 || den <= 0 || domain.Number(row, "sourceTimebase") != 1000 {
			return fail(id, "音频源时间或变速无效")
		}
		rate, er := parseRenderRatio(strings.Join([]string{jsonInteger(num), jsonInteger(den)}, "/"))
		if er != nil || float64(num)/float64(den) < .125 || float64(num)/float64(den) > 8 {
			return fail(id, "音频变速超出支持范围")
		}
		end, er := sourceEnd(in, duration, rate)
		if er != nil {
			return fail(id, "音频源区间溢出")
		}
		gain, ok := audioGainV1(row["volume"])
		if !ok {
			return fail(id, "音频增益须在 0 至 4")
		}
		rev, _ := planInt(row, "revision")
		eriv, _ := planInt(ent, "revision")
		trev, _ := planInt(take, "revision")
		trackrev, _ := planInt(track, "revision")
		u := domain.RenderUsage{UsageID: id, UsageRevision: rev, EntityID: domain.String(ent, "id"), EntityRevision: eriv, TakeID: domain.String(take, "id"), TakeRevision: trev, AssetID: aid, TrackID: domain.String(track, "id"), TrackRevision: trackrev, Program: program, Source: domain.RenderSourceRange{Start: integerRat(in), End: end, Timebase: 1000}, PlaybackRate: rate, GainLinear: gain}
		p.Usages = append(p.Usages, u)
		matrix := [][]float64{{1, 0}, {0, 1}}
		if stream.Channels == 1 {
			matrix = [][]float64{{1}, {1}}
		}
		muted, _ := track["muted"].(bool)
		a := domain.RenderAudioContributorV4{RenderAudioContributor: domain.RenderAudioContributor{UsageID: id, SourceAssetID: aid, StreamIndex: stream.Index, ProgramStartSample: start * 48, ProgramEndSampleExclusive: (start + duration) * 48, GainLinear: gain, Muted: muted, ChannelMatrix: matrix, Tempo: domain.RenderTempo{Engine: "ffmpeg-atempo-v1", Stages: tempoStages(rate)}}}
		fades, er := domain.ClipAudioFadesFrom(row["audioFades"])
		if er != nil {
			return p, er
		}
		if fades != nil {
			if er = domain.ValidateClipAudioFadesUse(fades, "media", kind, duration, 1000, 1000); er != nil {
				return p, er
			}
			samples, er := domain.ResolveClipAudioFadesSamples(fades, duration)
			if er != nil {
				return p, er
			}
			a.Envelope = &domain.RenderAudioEnvelopeV4{AudioFades: *fades, Samples: *samples}
		}
		p.Audio.Contributors = append(p.Audio.Contributors, a)
	}
	for id := range probes {
		if _, ok := needed[id]; !ok {
			return fail("", "探测事实包含范围外来源")
		}
	}
	for _, src := range needed {
		p.Sources = append(p.Sources, src)
	}
	sort.Slice(p.Sources, func(i, j int) bool { return p.Sources[i].AssetID < p.Sources[j].AssetID })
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
	uorder := map[string]int{}
	for i, u := range p.Usages {
		uorder[u.UsageID] = i
	}
	sort.Slice(p.Audio.Contributors, func(i, j int) bool {
		return uorder[p.Audio.Contributors[i].UsageID] < uorder[p.Audio.Contributors[j].UsageID]
	})
	sort.Slice(p.Exclusions, func(i, j int) bool { return p.Exclusions[i].UsageID < p.Exclusions[j].UsageID })
	p.Output.AudioSampleCount = p.Output.ProgramDurationTick * 48
	p.PlanDigest = domain.AudioRenderPlanDigestV1(p)
	if e = domain.ValidateAudioRenderPlanV1(p); e != nil {
		return domain.AudioRenderPlanV1{}, e
	}
	raw, e := json.Marshal(p)
	if e != nil || len(raw) > 2<<20 {
		return fail("", "完整音频计划超过 2 MiB")
	}
	return p, nil
}
func jsonInteger(n int64) string { b, _ := json.Marshal(n); return string(b) }
func audioGainV1(v any) (float64, bool) {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case json.Number:
		var e error
		n, e = x.Float64()
		if e != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 4
}

func ValidateAudioRenderSnapshotV1(snap domain.Snapshot, p domain.AudioRenderPlanV1) error {
	if e := domain.ValidateAudioRenderPlanV1(p); e != nil {
		return e
	}
	compiled, e := CompileAudioRenderPlanV1(snap, p.ExecutionProfile, p.Sources)
	if e != nil {
		return e
	}
	if compiled.PlanDigest != p.PlanDigest {
		return domain.E("audio_render_changed", "音频计划与固定快照意图不同")
	}
	return nil
}
