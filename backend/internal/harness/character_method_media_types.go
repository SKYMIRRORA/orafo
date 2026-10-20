package harness

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type CharacterMethodMediaRequestV1 struct {
	Action     domain.CharacterMethodActionV1 `json:"action"`
	SessionID  string                         `json:"sessionId"`
	ItemID     string                         `json:"itemId"`
	Generation int                            `json:"generation"`
}

func (v CharacterMethodMediaRequestV1) validate(scope Scope) error {
	if e := v.Action.Validate(); e != nil {
		return runtimeDomainError(e)
	}
	if v.Action.BranchID != scope.BranchID || !domain.ValidProjectRecipeID(v.SessionID) || !domain.ValidProjectRecipeID(v.ItemID) || v.Generation < 1 {
		return invocationError("CHARACTER_METHOD_MEDIA_INVALID", "明确原方法、图像槽、代次与会话")
	}
	return nil
}
func (v *CharacterMethodMediaRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodMediaRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "sessionId", "itemId", "generation"}); e != nil {
		return e
	}
	*v = CharacterMethodMediaRequestV1(p)
	return nil
}

type CharacterMethodMediaSelectionV1 struct {
	SchemaVersion   int                               `json:"schemaVersion"`
	Kind            string                            `json:"kind"`
	Scope           SkillInvocationScopeV1            `json:"scope"`
	Request         CharacterMethodMediaRequestV1     `json:"request"`
	Source          data.CharacterMethodMediaSourceV1 `json:"source"`
	ConfigurationID string                            `json:"configurationId"`
	ExecutionDigest string                            `json:"executionDigest"`
	Digest          string                            `json:"digest"`
}
type CharacterMethodMediaPreviewV1 struct {
	SchemaVersion int                             `json:"schemaVersion"`
	Kind          string                          `json:"kind"`
	Selection     CharacterMethodMediaSelectionV1 `json:"selection"`
	RunID         string                          `json:"runId"`
	OperationID   string                          `json:"operationId"`
	Prompt        string                          `json:"prompt"`
	Budget        Budget                          `json:"budget"`
	Digest        string                          `json:"digest"`
}
type CreateCharacterMethodMediaV1 struct {
	Request               CharacterMethodMediaRequestV1 `json:"request"`
	ExpectedPreviewDigest string                        `json:"expectedPreviewDigest"`
}
type CharacterMethodMediaReceiptV1 struct {
	SchemaVersion    int                            `json:"schemaVersion"`
	Kind             string                         `json:"kind"`
	State            string                         `json:"state"`
	Scope            SkillInvocationScopeV1         `json:"scope"`
	InvocationID     string                         `json:"invocationId"`
	MessageID        string                         `json:"messageId"`
	Request          *CreateCharacterMethodMediaV1  `json:"request,omitempty"`
	CanonicalRequest string                         `json:"canonicalRequest"`
	RequestHash      string                         `json:"requestHash"`
	Preview          *CharacterMethodMediaPreviewV1 `json:"preview,omitempty"`
	Code             string                         `json:"code"`
	Message          string                         `json:"message"`
	RecordedAt       *time.Time                     `json:"recordedAt,omitempty"`
}

func validateCharacterMethodMediaRun(run Run) error {
	f, d := run.CharacterMethodMedia, run.ProductionDomain
	if f == nil || d == nil {
		return invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原媒体没有完整角色来源")
	}
	if e := f.Request.validate(run.Scope); e != nil {
		return e
	}
	if e := domain.ValidateDomainImageContext(f.Source.ImageContext); e != nil {
		return e
	}
	cp := *f
	cp.Digest = ""
	src := f.Source
	digest := src.Digest
	src.Digest = ""
	req := f.Request
	a := req.Action
	if f.SchemaVersion != 1 || f.Kind != "character-method-media-selection" || f.Scope != invocationIdentity(run.Scope) || imageHash(marshal(cp)) != f.Digest || imageHash(marshal(src)) != digest || f.Source.SourceDigest != a.SourceDigest || src.InvocationID != a.InvocationID || src.ItemID != req.ItemID || src.Generation != req.Generation || d.SchemaVersion != 1 || d.Kind != domain.CharacterMethodProfileV1 || d.InvocationID != a.InvocationID || d.ItemID != req.ItemID || d.Generation != req.Generation || d.SourceDigest != a.SourceDigest || d.OperationID != domain.CharacterMethodDerivedID(a.MessageID, "operation", "media") || run.ID != domain.CharacterMethodDerivedID(a.MessageID, "run", "media") || run.SessionID != req.SessionID || run.Mode != "delegate" || !run.Scope.AllowGeneration || !reflect.DeepEqual(run.Scope.ObjectIDs, []string{src.Source.Character.ID}) || len(run.Scope.AllowedTools) != 0 || run.PlanRevision != 1 || run.Brief != nil || run.FrozenPrompt != nil || run.Method != nil || run.ImageEdit != nil || run.Experiment != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.FilmSelection != nil || run.SkillRef != "" || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly != nil || run.Video != nil || run.ContextPolicy != nil || run.ProductionTaskID != "" || f.ExecutionDigest != filmExecutionDigest(run) {
		return invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原角色候选的固定输入无法完整核对")
	}
	return nil
}
