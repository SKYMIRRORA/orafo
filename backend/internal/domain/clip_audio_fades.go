package domain

import (
	"bytes"
	"encoding/json"
)

const MaxAudioFadesDurationTick int64 = 3600000

// ClipAudioFades describes an original envelope and the retained per-usage
// window. The current window length is the clip duration, never another field.
type ClipAudioFades struct {
	SchemaVersion     int    `json:"schemaVersion"`
	Curve             string `json:"curve"`
	BasisDurationTick int64  `json:"basisDurationTick"`
	OffsetTick        int64  `json:"offsetTick"`
	FadeInTick        int64  `json:"fadeInTick"`
	FadeOutTick       int64  `json:"fadeOutTick"`
}
type ClipAudioFadesSamples struct {
	BasisSamples    int64 `json:"basisSamples"`
	OffsetSamples   int64 `json:"offsetSamples"`
	FadeInSamples   int64 `json:"fadeInSamples"`
	FadeOutSamples  int64 `json:"fadeOutSamples"`
	DurationSamples int64 `json:"durationSamples"`
}

func invalidAudioFades() error {
	return E("invalid_audio_fades", "淡入淡出需要完整的线性包络、有效整数时间和保留区间")
}
func decodeAudioFadesObject(value any, out any, names ...string) error {
	b, e := json.Marshal(value)
	if e != nil {
		return invalidAudioFades()
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || fields == nil || len(fields) != len(names) {
		return invalidAudioFades()
	}
	for _, name := range names {
		v, ok := fields[name]
		if !ok || bytes.Equal(v, []byte("null")) {
			return invalidAudioFades()
		}
	}
	if json.Unmarshal(b, out) != nil {
		return invalidAudioFades()
	}
	return nil
}
func ClipAudioFadesFrom(value any) (*ClipAudioFades, error) {
	if value == nil {
		return nil, nil
	}
	b, e := json.Marshal(value)
	if e != nil {
		return nil, invalidAudioFades()
	}
	if bytes.Equal(b, []byte("null")) {
		return nil, nil
	}
	var v ClipAudioFades
	if e = decodeAudioFadesObject(value, &v, "schemaVersion", "curve", "basisDurationTick", "offsetTick", "fadeInTick", "fadeOutTick"); e != nil {
		return nil, e
	}
	if v.SchemaVersion != 1 || v.Curve != "linear-amplitude" || v.BasisDurationTick <= 0 || v.BasisDurationTick > MaxAudioFadesDurationTick || v.OffsetTick < 0 || v.OffsetTick >= v.BasisDurationTick || v.FadeInTick < 0 || v.FadeOutTick < 0 || v.FadeInTick > v.BasisDurationTick || v.FadeOutTick > v.BasisDurationTick-v.FadeInTick {
		return nil, invalidAudioFades()
	}
	if v.FadeInTick == 0 && v.FadeOutTick == 0 {
		return nil, nil
	}
	return &v, nil
}

// NewClipAudioFades accepts only the two authored lengths, not a client chosen
// origin/window. All zero is the canonical legacy null representation.
func NewClipAudioFades(value any, duration int64) (*ClipAudioFades, error) {
	if value == nil {
		return nil, nil
	}
	var v struct {
		FadeInTick  int64 `json:"fadeInTick"`
		FadeOutTick int64 `json:"fadeOutTick"`
	}
	if e := decodeAudioFadesObject(value, &v, "fadeInTick", "fadeOutTick"); e != nil {
		return nil, e
	}
	if v.FadeInTick == 0 && v.FadeOutTick == 0 {
		return nil, nil
	}
	return ClipAudioFadesFrom(ClipAudioFades{1, "linear-amplitude", duration, 0, v.FadeInTick, v.FadeOutTick})
}
func ResolveClipAudioFadesSamples(v *ClipAudioFades, duration int64) (*ClipAudioFadesSamples, error) {
	if v == nil {
		return nil, nil
	}
	canonical, e := ClipAudioFadesFrom(v)
	if e != nil {
		return nil, e
	}
	if canonical == nil {
		return nil, nil
	}
	if duration <= 0 || duration > v.BasisDurationTick-v.OffsetTick {
		return nil, invalidAudioFades()
	}
	return &ClipAudioFadesSamples{v.BasisDurationTick * 48, v.OffsetTick * 48, v.FadeInTick * 48, v.FadeOutTick * 48, duration * 48}, nil
}
func ValidateClipAudioFadesUse(v *ClipAudioFades, kind, trackKind string, duration, timebase, sourceTimebase int64) error {
	if v == nil {
		return nil
	}
	if kind != "media" || trackKind != "audio" {
		return E("audio_fades_unsupported", "淡入淡出只用于独立音轨上的媒体片段；视频原声请先分离")
	}
	if timebase != 1000 || sourceTimebase != 1000 {
		return E("unsupported_timebase", "不支持此片段的时间基准，请先换算")
	}
	_, e := ResolveClipAudioFadesSamples(v, duration)
	return e
}
func CropClipAudioFades(v *ClipAudioFades, oldDuration, offset, newDuration int64) (*ClipAudioFades, error) {
	if v == nil {
		return nil, nil
	}
	if _, e := ResolveClipAudioFadesSamples(v, oldDuration); e != nil {
		return nil, e
	}
	if offset < 0 || newDuration <= 0 || offset > oldDuration || newDuration > oldDuration-offset {
		return nil, E("audio_fades_extend_required", "先清除淡入淡出，再延长并重新设置")
	}
	out := *v
	out.OffsetTick += offset
	if _, e := ResolveClipAudioFadesSamples(&out, newDuration); e != nil {
		return nil, e
	}
	return &out, nil
}
