package domain

import (
	"encoding/json"
	"time"
)

// The server derives business object IDs from the admitted plan. These inputs
// cannot select an arbitrary project object or inject a generic command.
type NarrationStepOperationV1 struct {
	Pronunciation *NarrationPronunciationEditV1   `json:"pronunciation,omitempty"`
	Package       *NarrationPackageAcceptanceV1   `json:"package,omitempty"`
	Mix           *NarrationMixAcceptanceV1       `json:"mix,omitempty"`
	Revise        *NarrationSpeechRevisionV1      `json:"revise,omitempty"`
	Edit          *NarrationAlignmentEditV1       `json:"edit,omitempty"`
	Alignment     *NarrationAlignmentSelectionV1  `json:"alignment,omitempty"`
	Pause         *NarrationPauseEditV1           `json:"pause,omitempty"`
	Accept        *NarrationAudioAcceptanceV1     `json:"accept,omitempty"`
	Kind          string                          `json:"kind"`
	Voice         *VoiceVersion                   `json:"voice,omitempty"`
	Segments      []FilmSpeechSegmentEditV1       `json:"segments,omitempty"`
	Reading       *NarrationReadingConfirmationV1 `json:"reading,omitempty"`
}
type NarrationReadingConfirmationV1 struct {
	DictionaryID  string `json:"dictionaryId"`
	SegmentID     string `json:"segmentId"`
	PreviewDigest string `json:"previewDigest"`
}

func (v NarrationStepOperationV1) Validate() error {
	valid := false
	if v.Kind != "pronunciation-save" && v.Kind != "pronunciation-withdraw" && v.Pronunciation != nil {
		return E("narration_action_invalid", "单次操作不能混用发音词典修改")
	}
	if v.Kind != "package-publish" && v.Package != nil {
		return E("narration_action_invalid", "单次操作不能混用结果包发布")
	}
	if v.Kind != "mix-adopt" && v.Mix != nil {
		return E("narration_action_invalid", "单次操作不能混用混音采用")
	}
	if v.Kind != "speech-revise" && v.Revise != nil {
		return E("narration_action_invalid", "单次操作不能混用改句操作")
	}
	if v.Kind != "alignment-correct" && v.Kind != "alignment-resegment" && v.Kind != "alignment-speakers" && v.Edit != nil {
		return E("narration_action_invalid", "单次操作不能混用转录修改")
	}
	if v.Kind != "sentence-transcribe" && v.Alignment != nil {
		return E("narration_action_invalid", "单次操作不能混用对齐任务")
	}
	if v.Kind != "pause-edit" && v.Pause != nil {
		return E("narration_action_invalid", "单次操作不能混用停顿修改")
	}
	if v.Kind != "speech-adopt" && v.Accept != nil {
		return E("narration_action_invalid", "单次操作不能混用试听采用")
	}
	switch v.Kind {
	case "pronunciation-save", "pronunciation-withdraw":
		valid = v.Pronunciation != nil && v.Voice == nil && v.Segments == nil && v.Reading == nil
		if valid {
			if e := v.Pronunciation.Validate(v.Kind); e != nil {
				return e
			}
		}
	case "package-publish":
		valid = v.Package != nil && v.Package.Validate() == nil && v.Voice == nil && v.Segments == nil && v.Reading == nil
	case "mix-adopt":
		valid = v.Mix != nil && v.Mix.Validate() == nil && v.Voice == nil && v.Segments == nil && v.Reading == nil
	case "speech-revise":
		valid = v.Revise != nil && v.Revise.Confirmed && len(v.Revise.Segments) > 0 && len(v.Revise.Segments) <= 120 && v.Voice == nil && v.Segments == nil && v.Reading == nil
	case "alignment-correct", "alignment-resegment", "alignment-speakers":
		valid = v.Voice == nil && v.Segments == nil && v.Reading == nil && v.Edit != nil
		if valid {
			if e := v.Edit.Validate(v.Kind); e != nil {
				return e
			}
		}
	case "output-create", "speech-initialize", "source-transcribe":
		valid = v.Voice == nil && v.Segments == nil && v.Reading == nil
	case "voice-create":
		valid = v.Voice != nil && v.Segments == nil && v.Reading == nil
		if valid {
			x := *v.Voice
			if x.Version != 0 {
				valid = false
			} else {
				x.Version = 1
				if e := ValidateVoice(x); e != nil {
					return e
				}
			}
		}
	case "speech-save":
		valid = v.Voice == nil && len(v.Segments) > 0 && len(v.Segments) <= 120 && v.Reading == nil
	case "sentence-transcribe":
		valid = v.Voice == nil && v.Segments == nil && v.Reading == nil && v.Accept == nil && v.Pause == nil && v.Alignment != nil && ValidProjectRecipeID(v.Alignment.OperationID) && ValidProjectRecipeID(v.Alignment.SegmentID) && ValidProjectRecipeID(v.Alignment.TakeID) && ValidSHA256(v.Alignment.CandidateDigest)
	case "pause-edit":
		valid = v.Voice == nil && v.Segments == nil && v.Reading == nil && v.Accept == nil && v.Pause != nil && v.Pause.Confirmed && ValidProjectRecipeID(v.Pause.SegmentID) && v.Pause.PauseAfterMS >= 0 && v.Pause.PauseAfterMS <= 5000
	case "speech-adopt":
		valid = v.Voice == nil && v.Segments == nil && v.Reading == nil && v.Accept != nil && v.Accept.Listened && ValidProjectRecipeID(v.Accept.OperationID) && ValidProjectRecipeID(v.Accept.SegmentID) && ValidProjectRecipeID(v.Accept.TakeID) && ValidSHA256(v.Accept.CandidateDigest)
	case "reading-confirm":
		valid = v.Voice == nil && v.Segments == nil && v.Reading != nil && ValidProjectRecipeID(v.Reading.DictionaryID) && ValidProjectRecipeID(v.Reading.SegmentID) && ValidSHA256(v.Reading.PreviewDigest)
	}
	if !valid {
		return E("narration_action_invalid", "请选择一个完整的声音修改，并保留原身份")
	}
	if v.Segments != nil {
		seen := map[string]bool{}
		for _, s := range v.Segments {
			if !ValidProjectRecipeID(s.ID) || !ValidProjectRecipeID(s.VoiceVersionID) || seen[s.ID] || s.PauseAfterMS < 0 || s.PauseAfterMS > 5000 {
				return E("narration_action_invalid", "句段、声线或停顿无效，停顿范围为 0 至 5000 毫秒")
			}
			seen[s.ID] = true
		}
	}
	return nil
}
func (v *NarrationStepOperationV1) UnmarshalJSON(raw []byte) error {
	var h struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(raw, &h) != nil {
		return E("narration_action_invalid", "声音操作无效")
	}
	keys := []string{"kind"}
	switch h.Kind {
	case "pronunciation-save", "pronunciation-withdraw":
		keys = append(keys, "pronunciation")
	case "package-publish":
		keys = append(keys, "package")
	case "mix-adopt":
		keys = append(keys, "mix")
	case "speech-revise":
		keys = append(keys, "revise")
	case "alignment-correct", "alignment-resegment", "alignment-speakers":
		keys = append(keys, "edit")
	case "voice-create":
		keys = append(keys, "voice")
	case "speech-save":
		keys = append(keys, "segments")
	case "sentence-transcribe":
		keys = append(keys, "alignment")
	case "pause-edit":
		keys = append(keys, "pause")
	case "speech-adopt":
		keys = append(keys, "accept")
	case "reading-confirm":
		keys = append(keys, "reading")
	case "output-create", "speech-initialize", "source-transcribe":
	default:
		return E("narration_action_invalid", "不支持此声音操作")
	}
	type plain NarrationStepOperationV1
	var p plain
	if e := narrationMethodJSON(raw, &p, keys, nil); e != nil {
		return e
	}
	*v = NarrationStepOperationV1(p)
	return v.Validate()
}
func (v *NarrationReadingConfirmationV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationReadingConfirmationV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"dictionaryId", "segmentId", "previewDigest"}, nil); e != nil {
		return e
	}
	*v = NarrationReadingConfirmationV1(p)
	return nil
}

type NarrationStepRequestV1 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	InvocationID     string                   `json:"invocationId"`
	MessageID        string                   `json:"messageId"`
	BranchID         string                   `json:"branchId"`
	ExpectedRevision int64                    `json:"expectedRevision"`
	SourceDigest     string                   `json:"sourceDigest"`
	Operation        NarrationStepOperationV1 `json:"operation"`
}

func (v NarrationStepRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.InvocationID) || !ValidProjectRecipeID(v.MessageID) || !ValidProjectRecipeID(v.BranchID) || v.ExpectedRevision < 1 || !ValidSHA256(v.SourceDigest) {
		return E("narration_action_invalid", "原制作身份与修订不完整")
	}
	return v.Operation.Validate()
}
func (v *NarrationStepRequestV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationStepRequestV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"schemaVersion", "invocationId", "messageId", "branchId", "expectedRevision", "sourceDigest", "operation"}, nil); e != nil {
		return e
	}
	*v = NarrationStepRequestV1(p)
	return v.Validate()
}

type NarrationStepPlanV1 struct {
	PronunciationImpact *NarrationPronunciationImpactV1 `json:"pronunciationImpact,omitempty"`
	SpeechImpact        *NarrationMethodSpeechImpactV1  `json:"speechImpact,omitempty"`
	SchemaVersion       int                             `json:"schemaVersion"`
	Kind                string                          `json:"kind"`
	Scope               NarrationMethodScopeV1          `json:"scope"`
	Request             NarrationStepRequestV1          `json:"request"`
	Command             Command                         `json:"command"`
	Changes             []Change                        `json:"changes"`
	ReadResources       []FilmResourceVersionV1         `json:"readResources"`
	RequiredEditLeases  []LeaseResource                 `json:"requiredEditLeases"`
	DraftDigest         string                          `json:"draftDigest"`
	Digest              string                          `json:"digest"`
}
type NarrationExecuteStepV1 struct {
	Plan       NarrationStepPlanV1 `json:"plan"`
	EditLeases []EditLeaseProof    `json:"editLeases,omitempty"`
}
type NarrationStepReceiptV1 struct {
	SchemaVersion    int                    `json:"schemaVersion"`
	Kind             string                 `json:"kind"`
	Scope            NarrationMethodScopeV1 `json:"scope"`
	InvocationID     string                 `json:"invocationId"`
	MessageID        string                 `json:"messageId"`
	State            string                 `json:"state"`
	Request          *NarrationStepPlanV1   `json:"request"`
	CanonicalRequest string                 `json:"canonicalRequest"`
	RequestHash      string                 `json:"requestHash"`
	Result           *Result                `json:"result"`
	Revision         int64                  `json:"revision"`
	Code             string                 `json:"code"`
	Message          string                 `json:"message"`
	RecordedAt       *time.Time             `json:"recordedAt"`
	AppliedAt        *time.Time             `json:"appliedAt"`
}

type NarrationSpeechRevisionV1 struct {
	Segments  []FilmSpeechSegmentEditV1 `json:"segments"`
	Confirmed bool                      `json:"confirmed"`
}

func (v *NarrationSpeechRevisionV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSpeechRevisionV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"segments", "confirmed"}, nil); e != nil {
		return e
	}
	*v = NarrationSpeechRevisionV1(p)
	return nil
}
