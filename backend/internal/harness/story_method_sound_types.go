package harness

import (
	"orafo/internal/domain"
	"reflect"
	"time"
)

type StoryMethodSoundRequestV1 struct {
	Action              domain.StoryMethodActionIdentityV1 `json:"action"`
	SessionID           string                             `json:"sessionId"`
	Kind                string                             `json:"kind"`
	Document            domain.FilmRevisionRefV1           `json:"document"`
	Segment             *SpeechSegmentSelection            `json:"segment"`
	ExpectedAudioDigest string                             `json:"expectedAudioDigest"`
	Budget              Budget                             `json:"budget"`
}
type StoryMethodSoundSelectionV1 struct {
	SchemaVersion   int                             `json:"schemaVersion"`
	Kind            string                          `json:"kind"`
	Scope           SkillInvocationScopeV1          `json:"scope"`
	Request         StoryMethodSoundRequestV1       `json:"request"`
	Source          domain.StoryMethodSoundSourceV1 `json:"source"`
	ExecutionDigest string                          `json:"executionDigest"`
	Digest          string                          `json:"digest"`
}
type StoryMethodSoundPreviewV1 struct {
	Selection   StoryMethodSoundSelectionV1 `json:"selection"`
	RunID       string                      `json:"runId"`
	OperationID string                      `json:"operationId"`
	Digest      string                      `json:"digest"`
}
type CreateStoryMethodSoundV1 struct {
	Request               StoryMethodSoundRequestV1 `json:"request"`
	ExpectedPreviewDigest string                    `json:"expectedPreviewDigest"`
}
type StoryMethodSoundReceiptV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	ActionType       string                     `json:"actionType"`
	State            string                     `json:"state"`
	Scope            SkillInvocationScopeV1     `json:"scope"`
	InvocationID     string                     `json:"invocationId"`
	MessageID        string                     `json:"messageId"`
	Request          *CreateStoryMethodSoundV1  `json:"request"`
	CanonicalRequest string                     `json:"canonicalRequest"`
	RequestHash      string                     `json:"requestHash"`
	Preview          *StoryMethodSoundPreviewV1 `json:"preview"`
	Code             string                     `json:"code"`
	Message          string                     `json:"message"`
	RecordedAt       *time.Time                 `json:"recordedAt"`
}

func (in StoryMethodSoundRequestV1) validate(scope Scope) error {
	if e := in.Action.Validate(); e != nil {
		return e
	}
	if !domain.ValidProjectRecipeID(in.SessionID) || scope.BranchID != in.Action.BranchID || !domain.ValidProjectRecipeID(in.Document.ID) || in.Document.Revision < 1 {
		return invocationError("STORY_METHOD_SOUND_INVALID", "请核对原声音文稿与本次身份")
	}
	if e := in.Budget.Validate(); e != nil {
		return e
	}
	if in.Budget.MaxSteps != 1 || in.Budget.MaxImages != 0 || in.Budget.MaxVideos != 0 {
		return invocationError("STORY_METHOD_SOUND_INVALID", "一次声音操作只授权一个明确结果")
	}
	if in.Kind == "speech-segment" && in.Segment != nil && in.Segment.DocumentID == in.Document.ID && domain.ValidSHA256(in.ExpectedAudioDigest) && in.Budget.MaxAudio == 1 {
		return nil
	}
	if in.Kind == "speech-assembly" && in.Segment == nil && in.ExpectedAudioDigest == "" && in.Budget.MaxAudio == 0 {
		return nil
	}
	return invocationError("STORY_METHOD_SOUND_INVALID", "请明确选择单句制作或本地拼接，不混合两种操作")
}
func (v *StoryMethodSoundRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodSoundRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "sessionId", "kind", "document", "expectedAudioDigest", "budget"}); e != nil {
		return e
	}
	*v = StoryMethodSoundRequestV1(p)
	return nil
}
func validateStoryMethodSoundRun(run Run) error {
	f, d := run.StoryMethodSound, run.ProductionDomain
	if f == nil || d == nil {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原声音缺少固定方法来源")
	}
	if e := f.Request.validate(run.Scope); e != nil {
		return e
	}
	copy := *f
	copy.Digest = ""
	source := f.Source
	pin := source.Digest
	source.Digest = ""
	a := f.Request.Action
	if d.SchemaVersion != 1 || source.SchemaVersion != 1 || source.Identity != (domain.FilmIdentityV1{WorkspaceID: run.Scope.WorkspaceID, ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID}) || source.Document.ID != f.Request.Document.ID || source.Document.Revision != f.Request.Document.Revision || source.Document.EntityID != source.Entity.EntityID || source.Entity.Type != "audio" || !run.Scope.AllowGeneration || run.PlanRevision != 1 || run.Experiment != nil || run.ContextPolicy != nil || run.ProtectedImageAdmissionVersion != 0 || run.Video != nil || run.Size != "" || len(run.ReferenceInputs) != 0 || run.ReferenceModel != "" || run.ReferenceConfigurationID != "" || run.ExpectedBriefDigest != "" || run.ProductionTaskID != "" || run.ProductionGeneration != 0 || !reflect.DeepEqual(run.Prompt, PromptDefinition{}) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原声音包含未授权的输入或运行方式")
	}
	if f.SchemaVersion != 1 || f.Kind != "story-method-sound-selection" || f.Scope != invocationIdentity(run.Scope) || textRevisionHash(copy) != f.Digest || textRevisionHash(source) != pin || source.SourceDigest != a.SourceDigest || d.Kind != "story-short-v1" || d.InvocationID != a.InvocationID || d.ItemID != a.ItemID || d.Generation != a.Generation || d.SourceDigest != a.SourceDigest || d.OperationID != domain.StoryMethodDerivedID(a.MessageID, "operation", "sound") || run.ID != domain.StoryMethodDerivedID(a.MessageID, "run", "sound") || run.SessionID != f.Request.SessionID || run.Budget != f.Request.Budget || !reflect.DeepEqual(run.Scope.ObjectIDs, []string{f.Source.Entity.EntityID}) || len(run.Scope.AllowedTools) != 0 || run.Mode != "delegate" || run.FilmSelection != nil || run.StoryMethodMedia != nil || run.StoryMethodIdea != nil || run.FrozenPrompt != nil || run.Brief != nil || run.Method != nil || run.ImageEdit != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.SkillRef != "" || f.ExecutionDigest != filmExecutionDigest(run) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原声音完整输入身份不一致")
	}
	if f.Request.Kind == "speech-segment" && (run.Modality != "speech" || run.Speech == nil || run.SpeechSegment == nil || run.SpeechAssembly != nil || run.SpeechSegment.Digest != f.Request.ExpectedAudioDigest) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原单句声音输入不一致")
	}
	if f.Request.Kind == "speech-assembly" && (run.Modality != "audio_assembly" || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly == nil) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原本地拼接输入不一致")
	}
	return nil
}
