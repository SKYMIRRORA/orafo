package domain

import "encoding/json"

// These operations build this version's own audio document. They never select
// an arbitrary output object and do not authorize a speech provider request.
type SeriesSpeechOperationV1 struct {
	Kind       string                      `json:"kind"`
	Voice      *VoiceVersion               `json:"voice,omitempty"`
	Segments   []FilmSpeechSegmentEditV1   `json:"segments,omitempty"`
	Accept     *SeriesAudioAcceptanceV1    `json:"accept,omitempty"`
	Transcribe *SeriesTranscribeSentenceV1 `json:"transcribe,omitempty"`
	Alignment  *SeriesAlignmentEditV1      `json:"alignment,omitempty"`
}

func (v SeriesSpeechOperationV1) Validate() error {
	if v.Kind != "alignment-correct" && v.Alignment != nil {
		return seriesInvalid("校时不能混用其他声音修改")
	}
	if v.Kind != "transcribe" && v.Transcribe != nil {
		return seriesInvalid("转录不能混用其他声音修改")
	}
	switch v.Kind {
	case "alignment-correct":
		if v.Voice == nil && v.Segments == nil && v.Accept == nil && v.Transcribe == nil && v.Alignment != nil {
			return v.Alignment.Validate()
		}
	case "transcribe":
		if v.Voice == nil && v.Segments == nil && v.Accept == nil && v.Transcribe != nil {
			return v.Transcribe.Validate()
		}
	case "output-create", "initialize":
		if v.Voice == nil && v.Segments == nil && v.Accept == nil {
			return nil
		}
	case "voice-create":
		if v.Voice != nil && v.Segments == nil && v.Accept == nil && v.Voice.Version == 0 {
			voice := *v.Voice
			voice.Version = 1
			return ValidateVoice(voice)
		}
	case "save":
		if v.Voice == nil && v.Accept == nil && len(v.Segments) > 0 && len(v.Segments) <= 120 {
			seen := map[string]bool{}
			for _, s := range v.Segments {
				if !ValidProjectRecipeID(s.ID) || !ValidProjectRecipeID(s.VoiceVersionID) || seen[s.ID] || !seriesText(s.Text, 1, 8000) || s.PauseAfterMS < 0 || s.PauseAfterMS > 5000 {
					return seriesInvalid("请保留完整句稿、声线和 0 至 5000 毫秒的停顿")
				}
				seen[s.ID] = true
			}
			return nil
		}
	case "adopt":
		if v.Voice == nil && v.Segments == nil && v.Accept != nil {
			return v.Accept.Validate()
		}
	}
	return seriesInvalid("请选择一个完整的本版声音修改")
}
func (v *SeriesSpeechOperationV1) UnmarshalJSON(raw []byte) error {
	var head struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &head); e != nil {
		return e
	}
	keys := []string{"kind"}
	switch head.Kind {
	case "output-create", "initialize":
	case "voice-create":
		keys = append(keys, "voice")
	case "save":
		keys = append(keys, "segments")
	case "adopt":
		keys = append(keys, "accept")
	case "transcribe":
		keys = append(keys, "transcribe")
	case "alignment-correct":
		keys = append(keys, "alignment")
	default:
		return seriesInvalid("不支持此声音修改")
	}
	type plain SeriesSpeechOperationV1
	var out plain
	if e := seriesJSON(raw, &out, keys, nil); e != nil {
		return e
	}
	*v = SeriesSpeechOperationV1(out)
	return v.Validate()
}
func SeriesSpeechEntityIDV1(parent, variant string) string {
	return SeriesAdaptationDerivedIDV1(parent, "speech-entity", variant)
}
func SeriesSpeechDocumentIDV1(parent, variant string) string {
	return SeriesAdaptationDerivedIDV1(parent, "speech-document", variant)
}
func SeriesSpeechRoleIDV1(parent, variant string) string {
	return SeriesAdaptationDerivedIDV1(parent, "speech-role", variant)
}

// Speech can begin before subtitle alignment/render review. Only this gate is
// earlier: every spoken target must already have a current human meaning
// decision and every omitted original needs its explicit recorded decision.
func CheckSeriesSpeechTextV1(plan SeriesAdaptationInitialPlanV1, rules []SeriesProtectionV1, d SeriesVariantDraftV1) (string, error) {
	check, e := CheckSeriesVariantPlanV1(plan, rules, d)
	if e != nil {
		return "", e
	}
	var spec *SeriesVariantSpecV1
	for i := range plan.Input.Variants {
		if plan.Input.Variants[i].Key == d.VariantKey {
			spec = &plan.Input.Variants[i]
		}
	}
	if spec == nil || spec.Kind != "video" || spec.AudioPolicy != "dub" || !d.AudioTradeoffConfirmed || len(d.TargetText) == 0 || len(d.TargetText) > 120 {
		return "", seriesInvalid("请明确选择本版配音，并核对 1 至 120 句完整译稿；不会截断")
	}
	if d.EmbeddedText == "preserve-bilingual" && (!d.EmbeddedTextConfirmed || !d.BilingualTradeoffConfirmed) {
		return "", seriesInvalid("请先明确接受保留原画内语言并独立制作本版配音")
	}
	source := []SeriesTextUnitV1{}
	for _, u := range plan.TextUnits {
		source = append(source, u.Unit)
	}
	mapping, e := CheckSeriesAlignmentV1(source, d.TargetText, d.Alignment)
	if e != nil {
		return "", e
	}
	if !mapping.Ready {
		return "", seriesInvalid("请逐段确认当前源文与译文，再保存配音稿")
	}
	accounted := map[string]bool{}
	for _, link := range d.Alignment {
		for _, ref := range link.Source {
			accounted[ref.ID] = true
		}
	}
	for _, omission := range d.Omitted {
		if !omission.Confirmed {
			return "", seriesInvalid("未采用原文的取舍尚未确认")
		}
		accounted[omission.Unit.ID] = true
	}
	for _, u := range source {
		if !accounted[u.ID] {
			return "", seriesInvalid("原文还有未核对的内容")
		}
	}
	return check.PlanDigest, nil
}
