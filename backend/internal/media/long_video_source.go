package media

import (
	"context"
	"encoding/json"
	"math/big"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"time"
)

func LongVideoSourceVerifier(s *assets.Service) data.LongVideoMethodMediaVerifier {
	return func(ctx context.Context, p data.Principal, pin domain.TranscriptSource, size int64) (domain.LongVideoMethodMediaProofV1, error) {
		var out domain.LongVideoMethodMediaProofV1
		if s == nil || s.Store == nil {
			return out, domain.E("long_video_source_unavailable", "实际视频服务尚未接入")
		}
		file, e := s.Resolve(ctx, p, pin.AssetID)
		if e != nil {
			return out, e
		}
		return CheckLongVideoSourceFile(ctx, pin, size, file)
	}
}
func CheckLongVideoSourceFile(ctx context.Context, pin domain.TranscriptSource, size int64, file string) (domain.LongVideoMethodMediaProofV1, error) {
	var out domain.LongVideoMethodMediaProofV1
	if !domain.ValidID(pin.AssetID) || !domain.ValidSHA256(pin.SHA256) || size < 1 || size > 4<<30 || pin.StartTick < 0 || pin.EndTick <= pin.StartTick || pin.EndTick > 3600000 {
		return out, domain.E("long_video_source_invalid", "原片固定范围或预算无效")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	match := func() error {
		h, n, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return e
		}
		if h != pin.SHA256 || n != size {
			return domain.E("checksum_mismatch", "原片文件已变化，旧选择保留")
		}
		return nil
	}
	if e := match(); e != nil {
		return out, e
	}
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", "mov,matroska,webm", "-i", file, "-show_streams", "-of", "json")
	if e != nil {
		return out, domain.E("long_video_source_unavailable", "实际原片探测失败，不授予采用权限")
	}
	var result struct {
		Streams []struct {
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Duration int64  `json:"duration_ts"`
			Start    int64  `json:"start_pts"`
			Timebase string `json:"time_base"`
			Rotation []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
			Disposition struct {
				Attached int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return out, domain.E("long_video_source_unverifiable", "实际媒体探测结果无效")
	}
	out = domain.LongVideoMethodMediaProofV1{SHA256: pin.SHA256, Size: size, ProbeSHA256: domain.ScriptHash(string(raw))}
	video, audio := 0, 0
	for _, s := range result.Streams {
		if s.Type != "video" && s.Type != "audio" {
			continue
		}
		tb, ok := new(big.Rat).SetString(s.Timebase)
		if !ok || tb.Sign() <= 0 || s.Start != 0 || s.Duration <= 0 {
			return out, domain.E("long_video_source_unverifiable", "原片流起点或精确时间基不可核对")
		}
		ms := new(big.Rat).Mul(tb, new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(s.Duration), big.NewInt(1000))))
		if ms.Cmp(new(big.Rat).SetInt64(pin.EndTick)) < 0 || !new(big.Int).Quo(ms.Num(), ms.Denom()).IsInt64() {
			return out, domain.E("long_video_source_unverifiable", "实际原片流不足固定转录范围或时间溢出")
		}
		if s.Type == "video" {
			video++
			if s.Disposition.Attached != 0 || s.Width < 1 || s.Height < 1 || s.Width > 8192 || s.Height > 8192 {
				return out, domain.E("long_video_source_invalid", "原片画面规格未支持")
			}
			for _, r := range s.Rotation {
				if r.Rotation != 0 {
					return out, domain.E("long_video_source_invalid", "请先使用已校正方向的原片")
				}
			}
			out.Width, out.Height, out.VideoCodec = s.Width, s.Height, s.Codec
			out.DurationTick = new(big.Int).Quo(ms.Num(), ms.Denom()).Int64()
		} else {
			audio++
			out.AudioCodec = s.Codec
		}
	}
	if video != 1 || audio != 1 || out.VideoCodec == "" || out.AudioCodec == "" {
		return out, domain.E("long_video_source_invalid", "首批支持一条视频流和一条原声流，不自动丢弃额外流")
	}
	if e = match(); e != nil {
		return out, e
	}
	return out, nil
}
