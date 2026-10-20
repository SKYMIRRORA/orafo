package domain

import (
	"math"
)

// Resolved layers refer to actual, authorized immutable Asset/Take pairs. This
// read-only audio projection does not create or claim project timeline clips.
type NarrationMixLayerV1 struct {
	Role           string                    `json:"role"`
	Source         NarrationMethodMediaPinV1 `json:"source"`
	ProgramStartMS int64                     `json:"programStartMs"`
	GainLinear     float64                   `json:"gainLinear"`
	FadeInMS       int64                     `json:"fadeInMs"`
	FadeOutMS      int64                     `json:"fadeOutMs"`
}
type NarrationMixChoicesV1 struct {
	Mode          string                `json:"mode"`
	OriginalSound string                `json:"originalSound"`
	Layers        []NarrationMixLayerV1 `json:"layers"`
}

func (v NarrationMixChoicesV1) Validate() error {
	bad := func() error {
		return E("narration_mix_invalid", "请明确核对旁白、原声与背景音乐的固定范围、音量和淡变")
	}
	if v.Mode != "dub" && v.Mode != "preserve-audio" || len(v.Layers) < 1 || len(v.Layers) > 3 {
		return bad()
	}
	if v.Mode == "dub" && (v.OriginalSound != "excluded" && v.OriginalSound != "included") || v.Mode == "preserve-audio" && v.OriginalSound != "primary" {
		return bad()
	}
	roles := map[string]bool{}
	duration := int64(0)
	for i, l := range v.Layers {
		s := l.Source
		if (l.Role != "primary" && l.Role != "music" && l.Role != "original") || roles[l.Role] || math.IsNaN(l.GainLinear) || math.IsInf(l.GainLinear, 0) || l.GainLinear < 0 || l.GainLinear > 4 || l.ProgramStartMS < 0 || l.FadeInMS < 0 || l.FadeOutMS < 0 {
			return bad()
		}
		roles[l.Role] = true
		for _, id := range []string{s.EntityID, s.TakeID, s.AssetID} {
			if !ValidProjectRecipeID(id) {
				return bad()
			}
		}
		if s.EntityRevision < 1 || s.TakeRevision < 1 || !ValidSHA256(s.SHA256) || s.Size < 1 || s.StartMS < 0 || s.EndMS <= s.StartMS || s.EndMS > s.DurationMS || s.EndMS-s.StartMS > 1800000 || l.FadeInMS > s.EndMS-s.StartMS || l.FadeOutMS > s.EndMS-s.StartMS {
			return bad()
		}
		if i == 0 {
			if l.Role != "primary" || l.ProgramStartMS != 0 {
				return bad()
			}
			duration = s.EndMS - s.StartMS
		} else if l.Role == "primary" || l.ProgramStartMS > duration || s.EndMS-s.StartMS > duration-l.ProgramStartMS {
			return bad()
		}
	}
	if (v.OriginalSound == "included") != roles["original"] {
		return bad()
	}
	return nil
}
func (v *NarrationMixChoicesV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMixChoicesV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"mode", "originalSound", "layers"}); e != nil {
		return e
	}
	*v = NarrationMixChoicesV1(p)
	return v.Validate()
}

type NarrationMixPlanV1 struct {
	SchemaVersion      int                            `json:"schemaVersion"`
	Kind               string                         `json:"kind"`
	InvocationID       string                         `json:"invocationId"`
	InvocationRevision int64                          `json:"invocationRevision"`
	SourceDigest       string                         `json:"sourceDigest"`
	SubtitleDigest     string                         `json:"subtitleDigest"`
	Choices            NarrationMixChoicesV1          `json:"choices"`
	Padding            *NarrationMillisecondPaddingV1 `json:"padding"`
	Projection         Snapshot                       `json:"projection"`
	Render             AudioRenderPlanV1              `json:"render"`
	Digest             string                         `json:"digest"`
}
