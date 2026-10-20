package media

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"time"
)

type ReferenceVideoInspectionV1 struct {
	SchemaVersion int                           `json:"schemaVersion"`
	Source        domain.ReferenceVideoSourceV1 `json:"source"`
	Profile       ReferenceVideoProfileV1       `json:"profile"`
	Width         int                           `json:"width"`
	Height        int                           `json:"height"`
	TimeBase      domain.RenderRational         `json:"timeBase"`
	StartPTS      int64                         `json:"startPTS"`
	EndPTS        int64                         `json:"endPTS"`
	FrameCount    int                           `json:"frameCount"`
	AudioStreams  int                           `json:"audioStreams"`
	Digest        string                        `json:"digest"`
}

func ReferenceVideoExecutionProfile(ctx context.Context) (ReferenceVideoProfileV1, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "orafo-reference-profile-")
	if e != nil {
		return ReferenceVideoProfileV1{}, e
	}
	defer os.RemoveAll(dir)
	r, e := referenceInspectionRunner(ctx, dir, domain.ReferenceVideoBudgetV1{CPUSeconds: 10})
	if e != nil {
		return ReferenceVideoProfileV1{}, e
	}
	return r.profile()
}
func referenceInspectionRunner(ctx context.Context, dir string, budget domain.ReferenceVideoBudgetV1) (*referenceRunner, error) {
	r := &referenceRunner{ctx: ctx, dir: dir, budget: budget}
	var e error
	if r.ffmpeg, e = referenceExecutable(env("ORAFO_FFMPEG", "ffmpeg")); e != nil {
		return nil, e
	}
	if r.ffprobe, e = referenceExecutable(env("ORAFO_FFPROBE", "ffprobe")); e != nil {
		return nil, e
	}
	if r.limiter, e = referenceExecutable("prlimit"); e != nil {
		return nil, e
	}
	return r, nil
}
func InspectReferenceVideoAsset(ctx context.Context, s ReferenceVideoSourceStore, a ReferenceVideoAssetResolver, p data.Principal, pin domain.ReferenceVideoSourceV1, budget domain.ReferenceVideoBudgetV1) (ReferenceVideoInspectionV1, error) {
	var out ReferenceVideoInspectionV1
	if e := budget.Validate(); e != nil {
		return out, e
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(budget.WallSeconds)*time.Second)
	defer cancel()
	select {
	case referenceSlots <- struct{}{}:
		defer func() { <-referenceSlots }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	raw, e := referenceReadAsset(ctx, s, a, p, pin, budget)
	if e != nil {
		return out, e
	}
	dir, e := os.MkdirTemp("", "orafo-reference-inspect-")
	if e != nil {
		return out, e
	}
	defer os.RemoveAll(dir)
	r, e := referenceInspectionRunner(ctx, dir, budget)
	if e != nil {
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
	if e = r.probeFrames(file, &facts); e != nil {
		return out, e
	}
	if e = referenceSourceCurrent(ctx, s, p, pin); e != nil {
		return out, e
	}
	out = ReferenceVideoInspectionV1{SchemaVersion: 1, Source: pin, Profile: profile, Width: facts.Width, Height: facts.Height, TimeBase: facts.TimeBase, StartPTS: facts.OriginPTS, EndPTS: facts.EndPTS, FrameCount: len(facts.Frames), AudioStreams: facts.AudioStreams}
	out.Digest = referenceDigest(out)
	return out, nil
}

// Result recovery checks the same typed and byte invariants without pretending
// to invoke a new decoder or to grant permission for the original source.
func ValidateReferenceVideoEvidence(v ReferenceVideoAnalysisV1) error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	digest := v.Digest
	v.Digest = ""
	if digest == "" || referenceDigest(v) != digest || v.FrameManifestDigest != referenceDigest(v.Facts) {
		return referenceError("evidence_changed", "分析原件摘要不一致")
	}
	profile := v.Profile
	sum := profile.Digest
	profile.Digest = ""
	if sum == "" || referenceDigest(profile) != sum {
		return referenceError("evidence_changed", "原工具profile摘要不一致")
	}
	raw, _ := json.Marshal(v)
	total := int64(len(raw))
	if v.SchemaVersion != 1 || v.Kind != "reference-video-algorithm-candidates" || v.Facts.Width < 1 || v.Facts.Height < 1 || len(v.Facts.Frames) < 1 || v.Facts.TimeBase != v.Request.Range.TimeBase || v.Request.Range.StartPTS < v.Facts.OriginPTS || v.Request.Range.EndPTS > v.Facts.EndPTS {
		return referenceError("evidence_changed", "原分析类型或实际范围不一致")
	}
	for i, f := range v.Facts.Frames {
		if f.Index != i || f.DisplayDurationTick < 1 || !domain.ValidSHA256(f.RGBSHA256) || f.CutScorePPM < 0 || f.CutScorePPM > 1000000 || (i > 0 && f.PTS <= v.Facts.Frames[i-1].PTS) {
			return referenceError("evidence_changed", "原逐帧映射无效")
		}
	}
	for i, s := range v.Segments {
		ev := s.Evidence
		if ev.FrameIndex < 0 || ev.FrameIndex >= len(v.Facts.Frames) || ev.ActualFramePTS != v.Facts.Frames[ev.FrameIndex].PTS || ev.RGBSHA256 != v.Facts.Frames[ev.FrameIndex].RGBSHA256 || referenceSHA(ev.PNG) != ev.PNGSHA256 || int64(len(ev.PNG)) != ev.PNGBytes {
			return referenceError("evidence_changed", "实际帧字节与分析manifest不一致")
		}
		if s.Origin != "algorithm-candidate" || s.HumanContentConfirmed || s.StartPTS != ev.RequestedBoundaryPTS || s.EndPTS <= s.StartPTS || (i == 0 && s.StartPTS != v.Request.Range.StartPTS) || (i > 0 && s.StartPTS != v.Segments[i-1].EndPTS) || (i == len(v.Segments)-1 && s.EndPTS != v.Request.Range.EndPTS) || ev.ActualFramePTS > s.StartPTS || (ev.FrameIndex+1 < len(v.Facts.Frames) && v.Facts.Frames[ev.FrameIndex+1].PTS <= s.StartPTS) {
			return referenceError("evidence_changed", "算法候选边界或人工状态被改变")
		}
		config, e := png.DecodeConfig(bytes.NewReader(ev.PNG))
		if e != nil || config.Width != v.Facts.Width || config.Height != v.Facts.Height {
			return referenceError("evidence_changed", "关键帧PNG尺寸无效")
		}
		decoded, e := png.Decode(bytes.NewReader(ev.PNG))
		if e != nil {
			return referenceError("evidence_changed", "关键帧PNG不可解码")
		}
		rgb := make([]byte, 0, config.Width*config.Height*3)
		for y := 0; y < config.Height; y++ {
			for x := 0; x < config.Width; x++ {
				r, g, b, a := decoded.At(x, y).RGBA()
				if a != 65535 {
					return referenceError("evidence_changed", "关键帧不得包含透明像素")
				}
				rgb = append(rgb, byte(r>>8), byte(g>>8), byte(b>>8))
			}
		}
		if referenceSHA(rgb) != ev.RGBSHA256 {
			return referenceError("evidence_changed", "PNG像素与实际RGB摘要不一致")
		}
		total += ev.PNGBytes
	}
	if len(v.Segments) < 1 || len(v.Segments) > v.Request.Budget.MaxSegments || total > v.Request.Budget.MaxOutputBytes {
		return referenceError("budget_exceeded", "分析原件超过固定输出预算")
	}
	return nil
}
