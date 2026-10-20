package harness

import (
	"orafo/internal/domain"
	"orafo/internal/media"
)

type NarrationMixInputV1 struct {
	AssemblyOperationID string                              `json:"assemblyOperationId"`
	Choices             domain.NarrationMixChoicesV1        `json:"choices"`
	Subtitles           domain.NarrationSubtitleSelectionV1 `json:"subtitles"`
}

func (v NarrationMixInputV1) validate() error {
	if e := v.Choices.Validate(); e != nil {
		return e
	}
	if v.Choices.Mode == "dub" && !domain.ValidProjectRecipeID(v.AssemblyOperationID) || v.Choices.Mode == "preserve-audio" && v.AssemblyOperationID != "" {
		return invocationError("NARRATION_SOUND_INVALID", "请固定实际已采用句段的原拼接，或明确保留原声")
	}
	if len(v.Subtitles.Tracks) < 1 || len(v.Subtitles.Tracks) > 120 {
		return invocationError("NARRATION_SOUND_INVALID", "混音前需核对全部真实字幕")
	}
	return v.Subtitles.Style.Validate()
}
func (v *NarrationMixInputV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMixInputV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"assemblyOperationId", "choices", "subtitles"}); e != nil {
		return e
	}
	*v = NarrationMixInputV1(p)
	return v.validate()
}

type NarrationMixOutputV1 struct {
	TakeID  string                      `json:"takeId"`
	AssetID string                      `json:"assetId"`
	SHA256  string                      `json:"sha256"`
	Bytes   int64                       `json:"bytes"`
	Report  media.AudioDeliveryReportV1 `json:"report"`
}
