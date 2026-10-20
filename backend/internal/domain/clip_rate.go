package domain

import (
	"encoding/json"
	"math/big"
)

// ClipRate is a constant source-time/timeline-time ratio. This editing contract
// is deliberately narrower than the existing RenderPlan ratio contract.
type ClipRate struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

func ClipRateFrom(value any) (ClipRate, error) {
	var rate ClipRate
	b, err := json.Marshal(value)
	var fields map[string]json.RawMessage
	if err != nil || json.Unmarshal(b, &fields) != nil || len(fields) != 2 || fields["numerator"] == nil || fields["denominator"] == nil || json.Unmarshal(b, &rate) != nil {
		return rate, E("invalid_clip_rate", "播放速率必须是完整的正整数比，不能包含未知字段")
	}
	if rate.Numerator < 1 || rate.Denominator < 1 || rate.Numerator > 1000000 || rate.Denominator > 1000000 {
		return rate, E("invalid_clip_rate", "播放速率分子、分母须为 1 至 1000000 的整数")
	}
	r := new(big.Rat).SetFrac64(rate.Numerator, rate.Denominator)
	if r.Cmp(big.NewRat(1, 4)) < 0 || r.Cmp(big.NewRat(4, 1)) > 0 || !new(big.Rat).Mul(r, big.NewRat(100, 1)).IsInt() {
		return rate, E("invalid_clip_rate", "播放速率须为 0.25 至 4 倍，最多两位小数")
	}
	return ClipRate{r.Num().Int64(), r.Denom().Int64()}, nil
}
