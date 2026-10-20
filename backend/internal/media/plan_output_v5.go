package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"

	"orafo/internal/domain"
)

// Count decoded video frames, rather than trusting only the container's stored
// nb_frames. This also makes a completed crash marker insufficient on its own.
func validateVideoOutputV5(ctx context.Context, p domain.RenderPlanV5, file string) error {
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-count_frames", "-show_streams", "-of", "json", file)
	if e != nil {
		return e
	}
	var out struct {
		Streams []struct {
			Type          string `json:"codec_type"`
			Codec         string `json:"codec_name"`
			Width         int    `json:"width"`
			Height        int    `json:"height"`
			PixelFormat   string `json:"pix_fmt"`
			FrameRate     string `json:"avg_frame_rate"`
			Frames        string `json:"nb_frames"`
			DecodedFrames string `json:"nb_read_frames"`
			StartPTS      int64  `json:"start_pts"`
			DurationPTS   int64  `json:"duration_ts"`
			Timebase      string `json:"time_base"`
		} `json:"streams"`
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return e
	}
	video, audio := 0, 0
	for _, s := range out.Streams {
		switch s.Type {
		case "video":
			video++
			frames, er := strconv.ParseInt(s.Frames, 10, 64)
			decoded, de := strconv.ParseInt(s.DecodedFrames, 10, 64)
			rate, re := parseRenderRatio(s.FrameRate)
			tb, te := parseRenderRatio(s.Timebase)
			if er != nil || de != nil || re != nil || te != nil || s.Codec != "h264" || s.PixelFormat != "yuv420p" || s.Width != p.Output.Width || s.Height != p.Output.Height || s.StartPTS != 0 || s.DurationPTS <= 0 || frames != p.Output.FrameCount || decoded != p.Output.FrameCount || rate != (domain.RenderRational{Numerator: 25, Denominator: 1}) || tb.Numerator <= 0 {
				return fmt.Errorf("v5 decoded video facts differ from fixed plan")
			}
			duration := new(big.Rat).Mul(ratValue(tb), new(big.Rat).SetInt64(s.DurationPTS))
			duration.Mul(duration, big.NewRat(1000, 1))
			if duration.Cmp(new(big.Rat).SetInt64(p.Output.OutputDurationTick)) != 0 {
				return fmt.Errorf("v5 video duration differs from fixed frame window")
			}
		case "audio":
			audio++
			if s.Codec != "aac" {
				return fmt.Errorf("v5 audio codec differs")
			}
		default:
			return fmt.Errorf("v5 output has unexpected stream")
		}
	}
	if video != 1 || audio != 1 {
		return fmt.Errorf("v5 output needs exactly one video and one audio stream")
	}
	return ctx.Err()
}
