package harness

import (
	"orafo/internal/domain"
	"reflect"
	"time"
)

type NarrationSoundRequestV1 struct {
	Mix                 *NarrationMixInputV1            `json:"mix,omitempty"`
	SchemaVersion       int                             `json:"schemaVersion"`
	InvocationID        string                          `json:"invocationId"`
	MessageID           string                          `json:"messageId"`
	BranchID            string                          `json:"branchId"`
	ExpectedRevision    int64                           `json:"expectedRevision"`
	SourceDigest        string                          `json:"sourceDigest"`
	SessionID           string                          `json:"sessionId"`
	Kind                string                          `json:"kind"`
	Generation          int                             `json:"generation"`
	Document            domain.NarrationSoundDocumentV1 `json:"document"`
	Segment             *SpeechSegmentSelection         `json:"segment,omitempty"`
	ExpectedAudioDigest string                          `json:"expectedAudioDigest"`
	Budget              Budget                          `json:"budget"`
}

func (v NarrationSoundRequestV1) validate(scope Scope) error {
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.ExpectedRevision < 1 || v.Generation < 1 || !domain.ValidSHA256(v.SourceDigest) || (!domain.ValidProjectRecipeID(v.Document.ID) || v.Document.Revision < 1) && v.Kind != "mix" {
		return invocationError("NARRATION_SOUND_INVALID", "本次声音的原身份、来源与修订不完整")
	}
	for _, id := range []string{v.InvocationID, v.MessageID, v.SessionID, v.BranchID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("NARRATION_SOUND_INVALID", "原声音身份无效")
		}
	}
	if e := v.Budget.Validate(); e != nil {
		return e
	}
	if v.Budget.MaxSteps != 1 || v.Budget.MaxImages != 0 || v.Budget.MaxVideos != 0 {
		return invocationError("NARRATION_SOUND_INVALID", "一次操作只制作所选的一份声音")
	}
	if v.Kind == "mix" {
		if v.Mix == nil || v.Segment != nil || v.ExpectedAudioDigest != "" || v.Budget.MaxAudio != 0 {
			return invocationError("NARRATION_SOUND_INVALID", "混音只能使用明确固定的原声音与字幕")
		}
		if v.Mix.Choices.Mode == "preserve-audio" && v.Document != (domain.NarrationSoundDocumentV1{}) || v.Mix.Choices.Mode == "dub" && (!domain.ValidProjectRecipeID(v.Document.ID) || v.Document.Revision < 1) {
			return invocationError("NARRATION_SOUND_INVALID", "混音的文稿引用与所选来源不一致")
		}
		return v.Mix.validate()
	}
	if v.Mix != nil {
		return invocationError("NARRATION_SOUND_INVALID", "本次声音不能夹带混音操作")
	}
	if v.Kind == "sentence" && v.Segment != nil && v.Segment.DocumentID == v.Document.ID && domain.ValidProjectRecipeID(v.Segment.SegmentID) && domain.ValidProjectRecipeID(v.Segment.VoiceVersionID) && v.Segment.ExpectedContentRevision > 0 && domain.ValidSHA256(v.ExpectedAudioDigest) && v.Budget.MaxAudio == 1 {
		return nil
	}
	if v.Kind == "assembly" && v.Segment == nil && v.ExpectedAudioDigest == "" && v.Budget.MaxAudio == 0 {
		return nil
	}
	return invocationError("NARRATION_SOUND_INVALID", "请明确选择一句配音或已采用声音的本地拼接")
}
func (v *NarrationSoundRequestV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSoundRequestV1
	var p plain
	keys := []string{"schemaVersion", "invocationId", "messageId", "branchId", "expectedRevision", "sourceDigest", "sessionId", "kind", "generation", "document", "expectedAudioDigest", "budget"}
	if e := domain.StrictFilmJSON(raw, &p, keys); e != nil {
		return e
	}
	*v = NarrationSoundRequestV1(p)
	return v.validate(Scope{BranchID: v.BranchID})
}

type NarrationSoundSourceV1 struct {
	Mix            *domain.NarrationMixPlanV1      `json:"mix,omitempty"`
	Subtitles      *domain.NarrationSubtitlePlanV1 `json:"subtitles,omitempty"`
	SchemaVersion  int                             `json:"schemaVersion"`
	Scope          SkillInvocationScopeV1          `json:"scope"`
	PlanDigest     string                          `json:"planDigest"`
	SourceDigest   string                          `json:"sourceDigest"`
	TextDigest     string                          `json:"textDigest"`
	OutputEntityID string                          `json:"outputEntityId"`
	Document       domain.NarrationSoundDocumentV1 `json:"document"`
}
type NarrationSoundSelectionV1 struct {
	SchemaVersion   int                     `json:"schemaVersion"`
	Kind            string                  `json:"kind"`
	Scope           SkillInvocationScopeV1  `json:"scope"`
	Request         NarrationSoundRequestV1 `json:"request"`
	Source          NarrationSoundSourceV1  `json:"source"`
	ExecutionDigest string                  `json:"executionDigest"`
	Digest          string                  `json:"digest"`
}
type NarrationSoundPreviewV1 struct {
	Selection   NarrationSoundSelectionV1 `json:"selection"`
	RunID       string                    `json:"runId"`
	OperationID string                    `json:"operationId"`
	ItemID      string                    `json:"itemId"`
	Digest      string                    `json:"digest"`
}
type CreateNarrationSoundV1 struct {
	Request               NarrationSoundRequestV1 `json:"request"`
	ExpectedPreviewDigest string                  `json:"expectedPreviewDigest"`
}

func (v *CreateNarrationSoundV1) UnmarshalJSON(raw []byte) error {
	type plain CreateNarrationSoundV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request", "expectedPreviewDigest"}); e != nil {
		return e
	}
	*v = CreateNarrationSoundV1(p)
	if !domain.ValidSHA256(v.ExpectedPreviewDigest) {
		return invocationError("NARRATION_SOUND_INVALID", "请先核对实际声音输入")
	}
	return nil
}

type NarrationSoundReceiptV1 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	Kind             string                   `json:"kind"`
	State            string                   `json:"state"`
	Scope            SkillInvocationScopeV1   `json:"scope"`
	InvocationID     string                   `json:"invocationId"`
	MessageID        string                   `json:"messageId"`
	Request          *CreateNarrationSoundV1  `json:"request"`
	CanonicalRequest string                   `json:"canonicalRequest"`
	RequestHash      string                   `json:"requestHash"`
	Preview          *NarrationSoundPreviewV1 `json:"preview"`
	Revision         int64                    `json:"revision"`
	Code             string                   `json:"code"`
	Message          string                   `json:"message"`
	RecordedAt       *time.Time               `json:"recordedAt"`
}

func narrationSoundItem(v NarrationSoundRequestV1) string {
	if v.Segment != nil {
		return v.Segment.SegmentID
	}
	return domain.NarrationMethodDerivedID(v.InvocationID, "item", v.Kind)
}
func validateNarrationSoundRun(run Run) error {
	f, d := run.NarrationMethodSound, run.ProductionDomain
	bad := func() error {
		return invocationError("NARRATION_RUN_UNVERIFIABLE", "原旁白声音的完整执行身份无法核对")
	}
	if f == nil || d == nil || f.Request.validate(run.Scope) != nil {
		return bad()
	}
	copy := *f
	copy.Digest = ""
	r := f.Request
	s := f.Source
	if f.SchemaVersion != 1 || f.Kind != "narration-sound-selection" || f.Scope != invocationIdentity(run.Scope) || s.SchemaVersion != 1 || s.Scope != f.Scope || s.SourceDigest != r.SourceDigest || s.Document != r.Document || !domain.ValidSHA256(s.TextDigest) || !domain.ValidSHA256(s.PlanDigest) || !domain.ValidProjectRecipeID(s.OutputEntityID) || textRevisionHash(copy) != f.Digest || f.ExecutionDigest != filmExecutionDigest(run) {
		return bad()
	}
	if d.SchemaVersion != 1 || d.Kind != domain.NarrationMethodProfileV1 || d.InvocationID != r.InvocationID || d.ItemID != narrationSoundItem(r) || d.Generation != r.Generation || d.SourceDigest != r.SourceDigest || d.OperationID != domain.NarrationMethodDerivedID(r.MessageID, "operation", "sound") || run.ID != domain.NarrationMethodDerivedID(r.MessageID, "run", "sound") || run.SessionID != r.SessionID || run.Budget != r.Budget || run.Mode != "delegate" || run.PlanRevision != 1 || !run.Scope.AllowGeneration || !reflect.DeepEqual(run.Scope.ObjectIDs, []string{s.OutputEntityID}) || len(run.Scope.AllowedTools) != 0 {
		return bad()
	}
	if run.ResearchMethodModel != nil || run.ProductVisualBackground != nil || run.Experiment != nil || run.ContextPolicy != nil || run.ProtectedImageAdmissionVersion != 0 || run.Video != nil || run.Size != "" || len(run.ReferenceInputs) != 0 || run.ReferenceModel != "" || run.ReferenceConfigurationID != "" || run.ExpectedBriefDigest != "" || run.ProductionTaskID != "" || run.ProductionGeneration != 0 || !reflect.DeepEqual(run.Prompt, PromptDefinition{}) || run.FilmSelection != nil || run.CharacterMethodMedia != nil || run.StoryMethodIdea != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.FrozenPrompt != nil || run.Brief != nil || run.Method != nil || run.ImageEdit != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.SkillRef != "" {
		return bad()
	}
	if r.Kind == "mix" {
		if run.Modality != "audio_mix" || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly != nil || s.Mix == nil || s.Subtitles == nil || s.Mix.InvocationID != r.InvocationID || s.Mix.SourceDigest != r.SourceDigest || s.Mix.SubtitleDigest != s.Subtitles.Digest {
			return bad()
		}
	} else if s.Mix != nil || s.Subtitles != nil {
		return bad()
	} else if r.Kind == "sentence" {
		if run.Modality != "speech" || run.Speech == nil || run.SpeechSegment == nil || run.SpeechAssembly != nil || run.SpeechSegment.Digest != r.ExpectedAudioDigest || !reflect.DeepEqual(run.SpeechSegment.SpeechSegmentSelection, *r.Segment) {
			return bad()
		}
	} else if run.Modality != "audio_assembly" || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly == nil || run.SpeechAssembly.DocumentID != r.Document.ID || run.SpeechAssembly.Revision != r.Document.Revision {
		return bad()
	}
	return nil
}
