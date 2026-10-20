package media

import (
	"context"
	"encoding/json"
	"image"
	"image/png"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// AnalyzeReferenceVideo consumes already-authorized immutable bytes. It grants
// no project permission and publishes no Asset, Shot or human-confirmed fact.
func AnalyzeReferenceVideo(ctx context.Context, raw []byte, in domain.ReferenceVideoAnalysisRequestV1) (ReferenceVideoAnalysisV1, error) {
	out, e := analyzeReferenceVideo(ctx, raw, in, nil)
	if e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	return out, nil
}

// ReextractReferenceVideoBoundaries keeps the original analysis immutable. A
// confirmation acknowledges boundary input, not successful content/QC review.
func ReextractReferenceVideoBoundaries(ctx context.Context, raw []byte, prior ReferenceVideoAnalysisV1, in domain.ReferenceVideoBoundariesV1) (ReferenceVideoSelectionV1, error) {
	var out ReferenceVideoSelectionV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	profile := prior.Profile
	profileDigest := profile.Digest
	profile.Digest = ""
	if profileDigest == "" || referenceDigest(profile) != profileDigest {
		return out, referenceError("evidence_changed", "原工具profile自身摘要不一致")
	}
	digest := prior.Digest
	prior.Digest = ""
	if digest == "" || referenceDigest(prior) != digest || in.AnalysisDigest != digest || prior.Kind != "reference-video-algorithm-candidates" || prior.SchemaVersion != 1 {
		return out, referenceError("evidence_changed", "原分析digest或类型不一致")
	}
	prior.Digest = digest
	if len(in.Boundaries)-1 > prior.Request.Budget.MaxSegments || in.Boundaries[0] != prior.Request.Range.StartPTS || in.Boundaries[len(in.Boundaries)-1] != prior.Request.Range.EndPTS {
		return out, referenceError("invalid", "人工边界必须完整覆盖原范围并遵守原预算")
	}
	fresh, e := analyzeReferenceVideo(ctx, raw, prior.Request, &in)
	if e != nil {
		return out, e
	}
	if fresh.Profile.Digest != prior.Profile.Digest || fresh.FrameManifestDigest != prior.FrameManifestDigest {
		return out, referenceError("evidence_changed", "原工具profile或逐帧原件证据发生变化")
	}
	out = ReferenceVideoSelectionV1{SchemaVersion: 1, Kind: "reference-video-human-boundary-selection", ParentAnalysisDigest: digest, Request: in, FrameManifestDigest: fresh.FrameManifestDigest, Segments: fresh.Segments}
	out.Digest = referenceDigest(out)
	return out, nil
}
func analyzeReferenceVideo(ctx context.Context, raw []byte, in domain.ReferenceVideoAnalysisRequestV1, manual *domain.ReferenceVideoBoundariesV1) (out ReferenceVideoAnalysisV1, err error) {
	if e := in.Validate(); e != nil {
		return out, e
	}
	if e := ctx.Err(); e != nil {
		return out, e
	}
	if int64(len(raw)) != in.Source.Size || int64(len(raw)) > in.Budget.MaxInputBytes || referenceSHA(raw) != in.Source.SHA256 {
		return out, referenceError("source_changed", "真实视频字节与固定来源大小或SHA不一致")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(in.Budget.WallSeconds)*time.Second)
	defer cancel()
	select {
	case referenceSlots <- struct{}{}:
		defer func() { <-referenceSlots }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	dir, e := os.MkdirTemp("", "orafo-reference-video-")
	if e != nil {
		return out, e
	}
	defer os.RemoveAll(dir)
	r := &referenceRunner{ctx: ctx, budget: in.Budget, dir: dir}
	if r.ffmpeg, e = referenceExecutable(env("ORAFO_FFMPEG", "ffmpeg")); e != nil {
		return out, e
	}
	if r.ffprobe, e = referenceExecutable(env("ORAFO_FFPROBE", "ffprobe")); e != nil {
		return out, e
	}
	if r.limiter, e = referenceExecutable("prlimit"); e != nil {
		return out, e
	}
	profile, e := r.profile()
	if e != nil {
		return out, e
	}
	file := filepath.Join(dir, "source.bin")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		return out, e
	}
	facts, e := r.metadata(file)
	if e != nil {
		return out, e
	}
	if in.Range.TimeBase != facts.TimeBase {
		return out, referenceError("source_changed", "请求时间基准不是原视频流的实际时间基准")
	}
	if e = r.probeFrames(file, &facts); e != nil {
		return out, e
	}
	if in.Range.StartPTS < facts.OriginPTS || in.Range.EndPTS > facts.EndPTS {
		return out, referenceError("invalid", "分析范围超出真实视频画面范围")
	}
	if e = r.frameHashes(file, &facts); e != nil {
		return out, e
	}
	segments, e := r.decodeFrames(file, &facts, in, manual)
	if e != nil {
		return out, e
	}
	again, e := r.profile()
	if e != nil {
		return out, e
	}
	if again.Digest != profile.Digest {
		return out, referenceError("evidence_changed", "解码工具在分析过程中发生变化")
	}
	out = ReferenceVideoAnalysisV1{SchemaVersion: 1, Kind: "reference-video-algorithm-candidates", Request: in, Profile: profile, Facts: facts, FrameManifestDigest: referenceDigest(facts), Segments: segments}
	out.Digest = referenceDigest(out)
	b, e := json.Marshal(out)
	if e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	size := int64(len(b))
	for _, s := range segments {
		size += s.Evidence.PNGBytes
	}
	if size > in.Budget.MaxOutputBytes {
		return ReferenceVideoAnalysisV1{}, referenceError("budget_exceeded", "PNG与JSON证据总字节数超过固定输出预算")
	}
	if e = ctx.Err(); e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	return out, nil
}

// Samples a fixed spatial grid. This is pixel change, not semantic confidence:
// camera movement, fades and flashing can create false-positive candidates.
func referenceScore(before, after []byte, width, height int) int {
	var total, count int64
	stepX, stepY := (width+159)/160, (height+89)/90
	for y := 0; y < height; y += stepY {
		for x := 0; x < width; x += stepX {
			at := (y*width + x) * 3
			for c := 0; c < 3; c++ {
				d := int64(after[at+c]) - int64(before[at+c])
				if d < 0 {
					d = -d
				}
				total += d
				count++
			}
		}
	}
	return int(total * 1000000 / (count * 255))
}
func referencePNG(raw []byte, width, height int, limit int64) ([]byte, error) {
	im := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i, j := 0, 0; i < len(raw); i, j = i+3, j+4 {
		copy(im.Pix[j:j+3], raw[i:i+3])
		im.Pix[j+3] = 255
	}
	b := &boundedOutput{limit: int(limit)}
	if e := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(b, im); e != nil {
		return nil, referenceError("budget_exceeded", "代表帧PNG超过剩余输出预算")
	}
	return append([]byte(nil), b.Bytes()...), nil
}

type referenceFrameWriter struct {
	frame     []byte
	at, index int
	each      func(int, []byte) error
}

func (w *referenceFrameWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		k := copy(w.frame[w.at:], p)
		w.at += k
		p = p[k:]
		if w.at == len(w.frame) {
			if e := w.each(w.index, w.frame); e != nil {
				return 0, e
			}
			w.index++
			w.at = 0
		}
	}
	return n, nil
}
func (r *referenceRunner) decodeFrames(file string, facts *ReferenceVideoFactsV1, in domain.ReferenceVideoAnalysisRequestV1, manual *domain.ReferenceVideoBoundariesV1) ([]ReferenceVideoSegmentV1, error) {
	segments := []ReferenceVideoSegmentV1{}
	previous := make([]byte, facts.Width*facts.Height*3)
	outputBytes := int64(0)
	firstIndex := sort.Search(len(facts.Frames), func(i int) bool { return facts.Frames[i].PTS > in.Range.StartPTS }) - 1
	if firstIndex < 0 {
		return nil, referenceError("invalid", "起点没有对应显示帧")
	}
	manualAt := map[int][]int64{}
	if manual != nil {
		for _, point := range manual.Boundaries[:len(manual.Boundaries)-1] {
			i := sort.Search(len(facts.Frames), func(i int) bool { return facts.Frames[i].PTS > point }) - 1
			if i < 0 || point >= facts.EndPTS {
				return nil, referenceError("invalid", "人工边界没有真实画面")
			}
			manualAt[i] = append(manualAt[i], point)
		}
	}
	writer := &referenceFrameWriter{frame: make([]byte, len(previous)), each: func(index int, raw []byte) error {
		if e := r.ctx.Err(); e != nil {
			return e
		}
		if index >= len(facts.Frames) || referenceSHA(raw) != facts.Frames[index].RGBSHA256 {
			return referenceError("evidence_changed", "真实RGB字节与逐帧PTS/hash证据不一致")
		}
		frame := &facts.Frames[index]
		if index > 0 {
			frame.CutScorePPM = referenceScore(previous, raw, facts.Width, facts.Height)
		}
		copy(previous, raw)
		points := []int64{}
		origin := "algorithm-candidate"
		if manual != nil {
			points = manualAt[index]
			origin = "human-boundary-input"
		} else if index == firstIndex {
			points = append(points, in.Range.StartPTS)
		} else if index > firstIndex && frame.PTS < in.Range.EndPTS && frame.CutScorePPM >= in.CutThresholdPPM && frame.PTS-segments[len(segments)-1].StartPTS >= in.MinimumSegmentTicks && in.Range.EndPTS-frame.PTS >= in.MinimumSegmentTicks {
			points = append(points, frame.PTS)
		}
		for _, point := range points {
			if len(segments) >= in.Budget.MaxSegments {
				return referenceError("budget_exceeded", "切点候选超过固定段数预算，请明确调整阈值或预算")
			}
			pngBytes, e := referencePNG(raw, facts.Width, facts.Height, in.Budget.MaxOutputBytes-outputBytes)
			if e != nil {
				return e
			}
			outputBytes += int64(len(pngBytes))
			ev := ReferenceVideoEvidenceV1{RequestedBoundaryPTS: point, FrameIndex: index, ActualFramePTS: frame.PTS, RGBSHA256: frame.RGBSHA256, PNGSHA256: referenceSHA(pngBytes), PNGBytes: int64(len(pngBytes)), PNG: pngBytes}
			if len(segments) > 0 {
				segments[len(segments)-1].EndPTS = point
			}
			segments = append(segments, ReferenceVideoSegmentV1{StartPTS: point, EndPTS: in.Range.EndPTS, Origin: origin, HumanContentConfirmed: false, Evidence: ev})
		}
		return nil
	}}
	args := append(referenceDecodeArgs(file), "-f", "rawvideo", "pipe:1")
	if e := r.run(r.ffmpeg, args, writer); e != nil {
		return nil, e
	}
	if writer.at != 0 || writer.index != len(facts.Frames) {
		return nil, referenceError("invalid_media", "RGB解码未完整结束")
	}
	if len(segments) == 0 {
		return nil, referenceError("invalid_media", "没有代表帧")
	}
	return segments, nil
}
