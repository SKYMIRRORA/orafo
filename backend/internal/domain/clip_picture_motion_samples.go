package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

type ClipPictureMotionSampleInput struct {
	Visual                    ClipVisual
	Motion                    ClipPictureMotion
	SourceWidth, SourceHeight int
	OutputWidth, OutputHeight int
	StartTick, DurationTick   int64
}

type ClipPictureMotionSample struct {
	FrameIndex int64              `json:"frameIndex"`
	OffsetTick int64              `json:"offsetTick"`
	Visual     ClipVisual         `json:"visual"`
	Geometry   ClipVisualGeometry `json:"geometry"`
}

type PictureMotionSamplingV1 struct {
	Policy       string `json:"policy"`
	SampleCount  int64  `json:"sampleCount"`
	SampleDigest string `json:"sampleDigest"`
}

// ResolveClipPictureMotionVisual samples the original function, including its
// endpoint for explicit UI reset/stop actions. Program visibility is separate.
// With validated bounds the largest product is 40000*3600000=144e9, so int64
// arithmetic is exact; this does not depend on floating point or accumulation.
func ResolveClipPictureMotionVisual(visual ClipVisual, motion ClipPictureMotion, q int64) (ClipVisual, error) {
	if err := visual.Validate(); err != nil {
		return ClipVisual{}, err
	}
	if err := motion.Validate(); err != nil {
		return ClipVisual{}, err
	}
	if q < 0 || q > motion.BasisDurationTick {
		return ClipVisual{}, E("picture_motion_window_invalid", "图片运动采样超出原运动区间")
	}
	d := motion.BasisDurationTick
	interpolate := func(a, b int) int {
		n := int64(a)*(d-q) + int64(b)*q
		// floor(n/d + 1/2), including negative ties, with a positive divisor.
		n, divisor := 2*n+d, 2*d
		value := n / divisor
		if n%divisor < 0 {
			value--
		}
		return int(value)
	}
	out := visual
	out.Position.XBP = interpolate(visual.Position.XBP, motion.End.Position.XBP)
	out.Position.YBP = interpolate(visual.Position.YBP, motion.End.Position.YBP)
	out.ScaleBP = interpolate(visual.ScaleBP, motion.End.ScaleBP)
	return out, nil
}

func ClipPictureMotionFrameRange(start, duration int64, motion *ClipPictureMotion) (int64, int64, error) {
	if motion == nil {
		return 0, 0, pictureMotionInvalid()
	}
	if err := validatePictureMotionWindow(motion, duration); err != nil {
		return 0, 0, err
	}
	if start < 0 || start > MaxPictureMotionDurationTick || duration > MaxPictureMotionDurationTick-start {
		return 0, 0, E("picture_motion_window_invalid", "图片运动片段必须位于一小时节目范围内")
	}
	return (start + 39) / 40, (start + duration + 39) / 40, nil
}

func ResolveClipPictureMotionSample(in ClipPictureMotionSampleInput, k int64) (ClipPictureMotionSample, error) {
	var out ClipPictureMotionSample
	if err := validatePictureMotionRasterInput(in); err != nil {
		return out, err
	}
	if err := ValidateClipPictureMotion(&in.Motion, &in.Visual, in.DurationTick); err != nil {
		return out, err
	}
	f0, f1, err := ClipPictureMotionFrameRange(in.StartTick, in.DurationTick, &in.Motion)
	if err != nil {
		return out, err
	}
	if k < f0 || k >= f1 {
		return out, E("picture_motion_window_invalid", "该节目帧不属于图片运动可见窗口")
	}
	q := in.Motion.OffsetTick + 40*k - in.StartTick
	v, err := ResolveClipPictureMotionVisual(in.Visual, in.Motion, q)
	if err != nil {
		return out, err
	}
	g, err := ResolveClipVisualGeometry(v, in.SourceWidth, in.SourceHeight, in.OutputWidth, in.OutputHeight)
	if err != nil {
		return out, err
	}
	if g.ScaledPixels.Width > 16384 || g.ScaledPixels.Height > 16384 || int64(g.ScaledPixels.Width)*int64(g.ScaledPixels.Height) > 16*1024*1024 {
		return out, E("picture_motion_budget_exceeded", "图片运动超过源图、输出画布或单层变换栅格预算")
	}
	return ClipPictureMotionSample{FrameIndex: k, OffsetTick: q, Visual: v, Geometry: g}, nil
}

// WalkClipPictureMotionSamples produces a compact identity while streaming
// exact geometry. A visitor can cancel or enforce aggregate per-plan budgets.
// No unbounded sample array is stored in the accepted render plan.
func WalkClipPictureMotionSamples(in ClipPictureMotionSampleInput, visit func(ClipPictureMotionSample) error) (PictureMotionSamplingV1, error) {
	var zero PictureMotionSamplingV1
	if err := validatePictureMotionRasterInput(in); err != nil {
		return zero, err
	}
	if err := ValidateClipPictureMotion(&in.Motion, &in.Visual, in.DurationTick); err != nil {
		return zero, err
	}
	f0, f1, err := ClipPictureMotionFrameRange(in.StartTick, in.DurationTick, &in.Motion)
	if err != nil {
		return zero, err
	}
	if f1-f0 > MaxPictureMotionSamples {
		return zero, E("picture_motion_budget_exceeded", "图片运动采样数超过首批预算")
	}
	h := sha256.New()
	_, _ = h.Write([]byte("orafo-picture-motion-samples-v1\n"))
	for k := f0; k < f1; k++ {
		v, err := ResolveClipPictureMotionSample(in, k)
		if err != nil {
			return zero, err
		}
		g := v.Geometry
		_, _ = fmt.Fprintf(h, "[%d,%d,%d,%d,%d,%d,%d,%d,%d,%d]\n", k, g.CropPixels.X, g.CropPixels.Y, g.CropPixels.Width, g.CropPixels.Height, g.ScaledPixels.Width, g.ScaledPixels.Height, g.OverlayPixels.X, g.OverlayPixels.Y, v.Visual.OpacityBP)
		if visit != nil {
			if err := visit(v); err != nil {
				return zero, err
			}
		}
	}
	return PictureMotionSamplingV1{Policy: PictureMotionSamplingPolicy, SampleCount: f1 - f0, SampleDigest: hex.EncodeToString(h.Sum(nil))}, nil
}

func validatePictureMotionRasterInput(in ClipPictureMotionSampleInput) error {
	for _, n := range []int{in.SourceWidth, in.SourceHeight, in.OutputWidth, in.OutputHeight} {
		if n < 1 || n > 16384 {
			return E("picture_motion_budget_exceeded", "图片运动源图和画布各边须为1–16384像素")
		}
	}
	if int64(in.SourceWidth)*int64(in.SourceHeight) > 32*1024*1024 || int64(in.OutputWidth)*int64(in.OutputHeight) > 16*1024*1024 {
		return E("picture_motion_budget_exceeded", "图片运动源图或输出画布超过栅格预算")
	}
	return nil
}
