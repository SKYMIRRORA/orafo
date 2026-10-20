package harness

import (
	"orafo/internal/domain"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"
)

// A preview has no dispatch side effect. Starting this exact background requires
// its complete preview digest and one original author action identity.
type ProductVisualBackgroundRequestV1 struct {
	Action      domain.ProductVisualActionV1 `json:"action"`
	SessionID   string                       `json:"sessionId"`
	DirectionID string                       `json:"directionId"`
	Generation  int                          `json:"generation"`
	RedoNote    string                       `json:"redoNote"`
}

func (v ProductVisualBackgroundRequestV1) validate(scope Scope) error {
	if e := v.Action.Validate(); e != nil {
		return runtimeDomainError(e)
	}
	if v.Action.BranchID != scope.BranchID || !domain.ValidProjectRecipeID(v.SessionID) || !domain.ValidProjectRecipeID(v.DirectionID) || v.Generation < 1 || v.Generation > 5 || (v.Generation == 1 && v.RedoNote != "") || (v.Generation > 1 && (strings.TrimSpace(v.RedoNote) == "" || utf8.RuneCountInString(v.RedoNote) > 400 || !utf8.ValidString(v.RedoNote) || strings.ContainsRune(v.RedoNote, 0))) {
		return invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "明确原方向、代次与本次背景重做说明")
	}
	return nil
}
func (v *ProductVisualBackgroundRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualBackgroundRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "sessionId", "directionId", "generation", "redoNote"}); e != nil {
		return e
	}
	*v = ProductVisualBackgroundRequestV1(p)
	return nil
}

type ProductVisualBackgroundPreviewV1 struct {
	SchemaVersion int                                `json:"schemaVersion"`
	Kind          string                             `json:"kind"`
	Request       ProductVisualBackgroundRequestV1   `json:"request"`
	Selection     ProductVisualBackgroundSelectionV1 `json:"selection"`
	Prompt        string                             `json:"prompt"`
	Budget        Budget                             `json:"budget"`
	Digest        string                             `json:"digest"`
}
type CreateProductVisualBackgroundV1 struct {
	Request               ProductVisualBackgroundRequestV1 `json:"request"`
	ExpectedPreviewDigest string                           `json:"expectedPreviewDigest"`
}

func (v *CreateProductVisualBackgroundV1) UnmarshalJSON(raw []byte) error {
	type plain CreateProductVisualBackgroundV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request", "expectedPreviewDigest"}); e != nil {
		return e
	}
	*v = CreateProductVisualBackgroundV1(p)
	return nil
}

type ProductVisualBackgroundReceiptV1 struct {
	SchemaVersion    int                               `json:"schemaVersion"`
	Kind             string                            `json:"kind"`
	State            string                            `json:"state"`
	Scope            SkillInvocationScopeV1            `json:"scope"`
	InvocationID     string                            `json:"invocationId"`
	MessageID        string                            `json:"messageId"`
	Request          *CreateProductVisualBackgroundV1  `json:"request"`
	CanonicalRequest string                            `json:"canonicalRequest"`
	RequestHash      string                            `json:"requestHash"`
	Preview          *ProductVisualBackgroundPreviewV1 `json:"preview"`
	Revision         int64                             `json:"revision"`
	Code             string                            `json:"code"`
	Message          string                            `json:"message"`
	RecordedAt       *time.Time                        `json:"recordedAt"`
}

func productVisualBackgroundRun(v ProductVisualBackgroundSelectionV1) (Run, error) {
	render, _, e := compileProductVisualBackground(v)
	if e != nil {
		return Run{}, e
	}
	scope := Scope{WorkspaceID: v.Source.Scope.WorkspaceID, ProjectID: v.Source.Scope.ProjectID, BranchID: v.Source.Scope.BranchID, ActorID: v.Source.Scope.ActorID, ObjectIDs: []string{v.Source.Selection.Product.EntityID}, AllowedTools: []string{}, AllowGeneration: true}
	run := Run{ID: v.RunID, SessionID: v.SessionID, Scope: scope, Goal: render.Messages[0].Content, Modality: "image", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: v.Plan.Input.Budget.MaxDurationSeconds}, ProductVisualBackground: &v, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.ProductVisualMethodProfileV1, InvocationID: v.InvocationID, OperationID: v.OperationID, ItemID: v.DirectionID, Generation: v.Generation, SourceDigest: v.Source.Digest}}
	return run, nil
}
func validateProductVisualBackgroundRun(run Run) error {
	f := run.ProductVisualBackground
	if f == nil {
		return invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景缺少固定输入")
	}
	expected, e := productVisualBackgroundRun(*f)
	if e != nil {
		return e
	}
	if run.ID != expected.ID || run.SessionID != expected.SessionID || run.Mode != expected.Mode || run.PlanRevision != 1 || !reflect.DeepEqual(run.ProductionDomain, expected.ProductionDomain) || filmExecutionDigest(run) != filmExecutionDigest(expected) || run.Brief != nil || run.FrozenPrompt != nil || run.Method != nil || run.ImageEdit != nil || run.Experiment != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.FilmSelection != nil || run.SkillRef != "" || run.ContextPolicy != nil || run.ProductionTaskID != "" || run.StoryMethodIdea != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.CharacterMethodMedia != nil || run.ResearchMethodModel != nil || run.NarrationMethodSound != nil {
		return invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景只允许固定画面输入与一张输出")
	}
	return nil
}
func productVisualBackgroundPreview(in ProductVisualBackgroundRequestV1, run Run) ProductVisualBackgroundPreviewV1 {
	out := ProductVisualBackgroundPreviewV1{SchemaVersion: 1, Kind: "product-visual-background-preview", Request: in, Selection: *run.ProductVisualBackground, Prompt: run.Goal, Budget: run.Budget}
	out.Digest = imageHash(marshal(out))
	return out
}
