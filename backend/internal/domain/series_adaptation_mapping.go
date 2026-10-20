package domain

import (
	"math/big"
	"sort"
)

// Each piece is an explicit relation between frozen source time and variant
// time, not one global offset. Output time is continuous; source may be cut,
// reordered or repeated. Rate changes require a separate explicit decision.
type SeriesTimePieceV1 struct {
	ID                  string            `json:"id"`
	Source              SeriesTimeRangeV1 `json:"source"`
	Target              SeriesTimeRangeV1 `json:"target"`
	RateChangeConfirmed bool              `json:"rateChangeConfirmed"`
}
type SeriesMappedTimeV1 struct {
	PieceID  string         `json:"pieceId"`
	Tick     RenderRational `json:"tick"`
	Timebase int64          `json:"timebase"`
}

func ValidateSeriesTimeMapV1(master SeriesTimeRangeV1, targetMS int64, pieces []SeriesTimePieceV1) error {
	if e := seriesSourceRange(master); e != nil {
		return e
	}
	if targetMS < 1 || targetMS > SeriesAdaptationMaxMillisecondsV1 || len(pieces) < 1 || len(pieces) > 480 {
		return seriesInvalid("本版须明确完整的源片段与目标时间对应")
	}
	seen := map[string]bool{}
	end := int64(0)
	for _, p := range pieces {
		if !ValidProjectRecipeID(p.ID) || seen[p.ID] {
			return seriesInvalid("片段对应身份重复或无效")
		}
		seen[p.ID] = true
		if e := seriesSourceRange(p.Source); e != nil {
			return e
		}
		if e := seriesSourceRange(p.Target); e != nil {
			return e
		}
		if p.Source.StartTick < master.StartTick || p.Source.EndTick > master.EndTick || p.Target.StartTick != end {
			return seriesInvalid("对应范围越出固定原件，或本版存在重叠/未说明的空缺")
		}
		if p.Source.EndTick-p.Source.StartTick != p.Target.EndTick-p.Target.StartTick && !p.RateChangeConfirmed {
			return seriesInvalid("时长变化需要明确决定，不会自动加速或拉长")
		}
		end = p.Target.EndTick
	}
	if end != targetMS {
		return seriesInvalid("片段对应不覆盖本版完整时长")
	}
	return nil
}
func seriesMapPoint(from, to SeriesTimeRangeV1, tick int64) (RenderRational, error) {
	// Big integers prevent large absolute source offsets from overflowing during
	// multiplication. Millisecond rounding is deferred to the actual renderer.
	n := new(big.Int).Mul(big.NewInt(tick-from.StartTick), big.NewInt(to.EndTick-to.StartTick))
	d := big.NewInt(from.EndTick - from.StartTick)
	n.Add(n, new(big.Int).Mul(big.NewInt(to.StartTick), d))
	r := new(big.Rat).SetFrac(n, d)
	if !r.Num().IsInt64() || !r.Denom().IsInt64() {
		return RenderRational{}, seriesInvalid("时间映射超出可表示范围")
	}
	return RenderRational{Numerator: r.Num().Int64(), Denominator: r.Denom().Int64()}, nil
}
func SeriesTargetToSourceV1(master SeriesTimeRangeV1, targetMS int64, pieces []SeriesTimePieceV1, tick int64) (SeriesMappedTimeV1, error) {
	if e := ValidateSeriesTimeMapV1(master, targetMS, pieces); e != nil {
		return SeriesMappedTimeV1{}, e
	}
	if tick < 0 || tick > targetMS {
		return SeriesMappedTimeV1{}, seriesInvalid("播放位置越出本版范围")
	}
	for i, p := range pieces {
		if tick >= p.Target.StartTick && (tick < p.Target.EndTick || i == len(pieces)-1 && tick == p.Target.EndTick) {
			r, e := seriesMapPoint(p.Target, p.Source, tick)
			return SeriesMappedTimeV1{p.ID, r, p.Source.Timebase}, e
		}
	}
	return SeriesMappedTimeV1{}, seriesInvalid("本版没有该位置的来源")
}
func SeriesSourceToTargetsV1(master SeriesTimeRangeV1, targetMS int64, pieces []SeriesTimePieceV1, tick int64) ([]SeriesMappedTimeV1, error) {
	if e := ValidateSeriesTimeMapV1(master, targetMS, pieces); e != nil {
		return nil, e
	}
	if tick < master.StartTick || tick > master.EndTick {
		return nil, seriesInvalid("原片位置越出本次固定范围")
	}
	out := []SeriesMappedTimeV1{}
	for _, p := range pieces {
		if tick >= p.Source.StartTick && tick < p.Source.EndTick {
			r, e := seriesMapPoint(p.Source, p.Target, tick)
			if e != nil {
				return nil, e
			}
			out = append(out, SeriesMappedTimeV1{p.ID, r, p.Target.Timebase})
		}
	}
	return out, nil
}

// Every point of a protected interval must remain. Merely intersecting one
// frame is not protection, and two covered pieces with a one-ms gap fail.
func CheckSeriesProtectedIntervalsV1(master SeriesTimeRangeV1, targetMS int64, pieces []SeriesTimePieceV1, protected []SeriesTimeRangeV1) error {
	if e := ValidateSeriesTimeMapV1(master, targetMS, pieces); e != nil {
		return e
	}
	for _, required := range protected {
		if e := seriesSourceRange(required); e != nil {
			return e
		}
		if required.StartTick < master.StartTick || required.EndTick > master.EndTick {
			return seriesInvalid("保护范围不属于固定原件")
		}
		segments := []SeriesTimeRangeV1{}
		for _, p := range pieces {
			if p.Source.EndTick > required.StartTick && p.Source.StartTick < required.EndTick {
				segments = append(segments, p.Source)
			}
		}
		sort.Slice(segments, func(i, j int) bool { return segments[i].StartTick < segments[j].StartTick })
		covered := required.StartTick
		for _, r := range segments {
			if r.StartTick > covered {
				break
			}
			if r.EndTick > covered {
				covered = r.EndTick
			}
			if covered >= required.EndTick {
				break
			}
		}
		if covered < required.EndTick {
			return E("series_protection_conflict", "本版删减了必须保留的原片内容，请调整选段或明确修改要求")
		}
	}
	return nil
}
func (v *SeriesTimePieceV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTimePieceV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "source", "target", "rateChangeConfirmed"}, nil); e != nil {
		return e
	}
	*v = SeriesTimePieceV1(p)
	return nil
}
