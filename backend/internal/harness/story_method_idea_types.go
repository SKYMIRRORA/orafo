package harness

import (
	"orafo/internal/domain"
	"reflect"
	"time"
)

type StoryMethodIdeaRequestV1 struct {
	Action    domain.StoryMethodActionIdentityV1 `json:"action"`
	SessionID string                             `json:"sessionId"`
	Budget    domain.StoryOutlineBudget          `json:"budget"`
}
type StoryMethodIdeaSelectionV1 struct {
	AdmittedGoal    *StoryMethodAdmittedGoalV1 `json:"admittedGoal,omitempty"`
	SchemaVersion   int                        `json:"schemaVersion"`
	Request         StoryMethodIdeaRequestV1   `json:"request"`
	ConfigurationID string                     `json:"configurationId"`
	ExecutionDigest string                     `json:"executionDigest"`
	Digest          string                     `json:"digest"`
}
type StoryMethodIdeaPreviewV1 struct {
	Render      *PromptRender              `json:"render,omitempty"`
	Scope       SkillInvocationScopeV1     `json:"scope"`
	Selection   StoryMethodIdeaSelectionV1 `json:"selection"`
	Original    StoryOutlineSelectionV1    `json:"original"`
	RunID       string                     `json:"runId"`
	OperationID string                     `json:"operationId"`
	Digest      string                     `json:"digest"`
}
type CreateStoryMethodIdeaV1 struct {
	Request               StoryMethodIdeaRequestV1 `json:"request"`
	ExpectedPreviewDigest string                   `json:"expectedPreviewDigest"`
}
type StoryMethodIdeaReceiptV1 struct {
	SchemaVersion    int                       `json:"schemaVersion"`
	Kind             string                    `json:"kind"`
	ActionType       string                    `json:"actionType"`
	State            string                    `json:"state"`
	Scope            SkillInvocationScopeV1    `json:"scope"`
	InvocationID     string                    `json:"invocationId"`
	MessageID        string                    `json:"messageId"`
	Request          *CreateStoryMethodIdeaV1  `json:"request"`
	CanonicalRequest string                    `json:"canonicalRequest"`
	RequestHash      string                    `json:"requestHash"`
	Preview          *StoryMethodIdeaPreviewV1 `json:"preview"`
	Code             string                    `json:"code"`
	Message          string                    `json:"message"`
	RecordedAt       *time.Time                `json:"recordedAt"`
}

func (v *StoryMethodIdeaRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodIdeaRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "sessionId", "budget"}); e != nil {
		return e
	}
	*v = StoryMethodIdeaRequestV1(p)
	return nil
}
func (in StoryMethodIdeaRequestV1) validate(scope Scope) error {
	if e := in.Action.Validate(); e != nil {
		return e
	}
	if e := Budget(in.Budget).Validate(); e != nil {
		return e
	}
	if in.Action.BranchID != scope.BranchID || !domain.ValidProjectRecipeID(in.SessionID) || in.Budget.MaxSteps != 1 || in.Budget.MaxImages != 0 || in.Budget.MaxVideos != 0 || in.Budget.MaxAudio != 0 {
		return invocationError("STORY_METHOD_IDEA_INVALID", "故事结构只授权本次原话的一次建议")
	}
	return nil
}
func validateStoryMethodIdeaRun(run Run) error {
	f, d := run.StoryMethodIdea, run.ProductionDomain
	if f == nil || d == nil || run.StoryOutlineSelection == nil {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "故事结构缺少原方法归属")
	}
	if e := f.Request.validate(run.Scope); e != nil {
		return e
	}
	if e := validateStoryOutlineRun(run); e != nil {
		return e
	}
	if f.AdmittedGoal != nil {
		if e := f.AdmittedGoal.validate(); e != nil {
			return e
		}
	}
	a := f.Request.Action
	copy := *f
	copy.Digest = ""
	if f.SchemaVersion != 1 || d.SchemaVersion != 1 || d.Kind != "story-short-v1" || d.InvocationID != a.InvocationID || d.ItemID != a.ItemID || d.Generation != a.Generation || d.SourceDigest != a.SourceDigest || d.OperationID != domain.StoryMethodDerivedID(a.MessageID, "operation", "idea") || run.ID != domain.StoryMethodDerivedID(a.MessageID, "run", "idea") || run.SessionID != f.Request.SessionID || run.Budget != Budget(f.Request.Budget) || textRevisionHash(copy) != f.Digest || !domain.ValidSHA256(f.ConfigurationID) || f.ExecutionDigest != filmExecutionDigest(run) || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.FilmSelection != nil || run.ProtectedImageAdmissionVersion != 0 || run.ContextPolicy != nil || run.Experiment != nil || run.ProductionTaskID != "" || run.ProductionGeneration != 0 || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly != nil || run.Video != nil || run.ImageEdit != nil || run.Size != "" || run.ReferenceModel != "" || run.ReferenceConfigurationID != "" || run.ExpectedBriefDigest != "" || !reflect.DeepEqual(run.Prompt, PromptDefinition{}) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "故事结构的完整原意图不一致")
	}
	return nil
}
