package harness

import (
	"bytes"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"time"
)

type StoryMethodMediaGenerationV1 struct {
	ReferenceSet *domain.StoryReferenceSelectionV1 `json:"referenceSet,omitempty"`
	Kind         string                            `json:"kind"`
	Prompt       string                            `json:"prompt"`
	Size         string                            `json:"size"`
	ImageBinding *domain.FilmRevisionRefV1         `json:"imageBinding"`
	Video        *gateway.VideoInput               `json:"video"`
}
type StoryMethodMediaRequestV1 struct {
	Action     domain.StoryMethodActionIdentityV1 `json:"action"`
	SessionID  string                             `json:"sessionId"`
	Target     domain.FilmEntityRefV1             `json:"target"`
	Generation StoryMethodMediaGenerationV1       `json:"generation"`
	Budget     Budget                             `json:"budget"`
}
type StoryMethodMediaSelectionV1 struct {
	ReferenceProviderPlan *gateway.ImageReferenceProviderPlanV1 `json:"referenceProviderPlan,omitempty"`
	SchemaVersion         int                                   `json:"schemaVersion"`
	Kind                  string                                `json:"kind"`
	Scope                 SkillInvocationScopeV1                `json:"scope"`
	Request               StoryMethodMediaRequestV1             `json:"request"`
	Source                domain.StoryMethodMediaSourceV1       `json:"source"`
	ConfigurationID       string                                `json:"configurationId"`
	ExecutionDigest       string                                `json:"executionDigest"`
	Digest                string                                `json:"digest"`
}
type StoryMethodMediaPreviewV1 struct {
	SchemaVersion int                         `json:"schemaVersion"`
	Kind          string                      `json:"kind"`
	Selection     StoryMethodMediaSelectionV1 `json:"selection"`
	RunID         string                      `json:"runId"`
	OperationID   string                      `json:"operationId"`
	Digest        string                      `json:"digest"`
}
type CreateStoryMethodMediaV1 struct {
	Request               StoryMethodMediaRequestV1 `json:"request"`
	ExpectedPreviewDigest string                    `json:"expectedPreviewDigest"`
}
type StoryMethodMediaReceiptV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	ActionType       string                     `json:"actionType"`
	State            string                     `json:"state"`
	Scope            SkillInvocationScopeV1     `json:"scope"`
	InvocationID     string                     `json:"invocationId"`
	MessageID        string                     `json:"messageId"`
	Request          *CreateStoryMethodMediaV1  `json:"request"`
	CanonicalRequest string                     `json:"canonicalRequest"`
	RequestHash      string                     `json:"requestHash"`
	Preview          *StoryMethodMediaPreviewV1 `json:"preview"`
	Code             string                     `json:"code"`
	Message          string                     `json:"message"`
	RecordedAt       *time.Time                 `json:"recordedAt"`
}

func (in StoryMethodMediaRequestV1) validate(scope Scope) error {
	invalid := func(msg string) error { return invocationError("STORY_METHOD_MEDIA_INVALID", msg) }
	if e := in.Action.Validate(); e != nil {
		return e
	}
	if scope.BranchID != in.Action.BranchID || !domain.ValidProjectRecipeID(in.SessionID) || !domain.ValidProjectRecipeID(in.Target.EntityID) || in.Target.Revision < 1 {
		return invalid("本次媒体制作身份与目标不完整")
	}
	g, b := in.Generation, in.Budget
	if e := b.Validate(); e != nil {
		return e
	}
	if b.MaxSteps != 1 || b.MaxAudio != 0 || strings.TrimSpace(g.Prompt) == "" || len(g.Prompt) > 32000 {
		return invalid("每次制作只授权一个明确候选")
	}
	switch g.Kind {
	case "image":
		if b.MaxImages != 1 || b.MaxVideos != 0 || g.Size == "" || g.Video != nil {
			return invalid("图片参数和预算不完整")
		}
	case "video":
		if g.ReferenceSet != nil || b.MaxVideos != 1 || b.MaxImages != 0 || g.Video == nil || g.ImageBinding == nil || g.Size != "" {
			return invalid("视频必须固定首帧和实际视频参数")
		}
	default:
		return invalid("此入口只制作图片或视频，声音有独立的原稿控制")
	}
	if g.ReferenceSet != nil {
		if e := g.ReferenceSet.Validate(); e != nil {
			return e
		}
		if g.ImageBinding != nil {
			return invalid("不能混用单参考和多参考合同")
		}
	}
	if g.ImageBinding != nil && (!domain.ValidProjectRecipeID(g.ImageBinding.ID) || g.ImageBinding.Revision < 1) {
		return invalid("固定图像参考身份无效")
	}
	return nil
}
func (v *StoryMethodMediaRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodMediaRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "sessionId", "target", "generation", "budget"}); e != nil {
		return e
	}
	*v = StoryMethodMediaRequestV1(p)
	return nil
}
func validateStoryMethodMediaRun(run Run) error {
	f, d := run.StoryMethodMedia, run.ProductionDomain
	if f == nil || d == nil {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体没有固定方法来源")
	}
	if e := f.Request.validate(run.Scope); e != nil {
		return e
	}
	if e := domain.ValidateStoryImageContext(f.Source.ImageContext); e != nil {
		return e
	}
	copy := *f
	copy.Digest = ""
	source := f.Source
	sourceDigest := source.Digest
	source.Digest = ""
	a := f.Request.Action
	if f.SchemaVersion != 1 || f.Kind != "story-method-media-selection" || f.Scope != invocationIdentity(run.Scope) || textRevisionHash(copy) != f.Digest || textRevisionHash(source) != sourceDigest || f.Source.SourceDigest != a.SourceDigest || f.Source.Target.ID != f.Request.Target.EntityID || f.Source.Target.Revision != f.Request.Target.Revision || f.Source.Identity != (domain.FilmIdentityV1{WorkspaceID: run.Scope.WorkspaceID, ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID}) || d.SchemaVersion != 1 || d.Kind != "story-short-v1" || d.InvocationID != a.InvocationID || d.ItemID != a.ItemID || d.Generation != a.Generation || d.SourceDigest != a.SourceDigest || d.OperationID != domain.StoryMethodDerivedID(a.MessageID, "operation", "media") || run.ID != domain.StoryMethodDerivedID(a.MessageID, "run", "media") || run.SessionID != f.Request.SessionID || run.Budget != f.Request.Budget || run.Modality != f.Request.Generation.Kind || run.Mode != "delegate" || !run.Scope.AllowGeneration || !reflect.DeepEqual(run.Scope.ObjectIDs, []string{f.Request.Target.EntityID}) || len(run.Scope.AllowedTools) != 0 || run.PlanRevision != 1 || run.Brief != nil || run.FrozenPrompt != nil || run.Method != nil || run.ImageEdit != nil || run.Experiment != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.FilmSelection != nil || run.StoryMethodSound != nil || run.StoryMethodIdea != nil || run.SkillRef != "" || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly != nil || f.ExecutionDigest != filmExecutionDigest(run) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体的完整固定身份不一致")
	}
	return validateStoryReferenceSelection(run)
}

func (v *StoryMethodMediaGenerationV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodMediaGenerationV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"kind", "prompt", "size"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	for _, k := range []string{"imageBinding", "video"} {
		if _, ok := fields[k]; !ok {
			return invocationError("STORY_METHOD_MEDIA_INVALID", "媒体请求缺少原字段 "+k)
		}
	}
	if b, ok := fields["referenceSet"]; ok && bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return invocationError("STORY_METHOD_MEDIA_INVALID", "参考集合不能为null；空集合需明确bindings=[]")
	}
	*v = StoryMethodMediaGenerationV1(p)
	return nil
}
