package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"unicode/utf8"
)

// This is frozen authoring provenance, not provider prompt content. The actual
// attempt guard resolves it under Production/source/Run locks before dispatch.
type ProductVisualBackgroundSelectionV1 struct {
	SchemaVersion   int                                `json:"schemaVersion"`
	InvocationID    string                             `json:"invocationId"`
	OperationID     string                             `json:"operationId"`
	RunID           string                             `json:"runId"`
	SessionID       string                             `json:"sessionId"`
	DirectionID     string                             `json:"directionId"`
	Generation      int                                `json:"generation"`
	RedoNote        string                             `json:"redoNote"`
	Source          domain.FrozenProductVisualSourceV1 `json:"source"`
	Plan            domain.ProductVisualPlanV1         `json:"plan"`
	ConfigurationID string                             `json:"configurationId"`
	Digest          string                             `json:"digest"`
}

func productVisualBackgroundDigest(v ProductVisualBackgroundSelectionV1) string {
	v.Digest = ""
	return domain.ProductVisualHash(v)
}
func validateProductVisualBackgroundSelection(v ProductVisualBackgroundSelectionV1) error {
	for _, id := range []string{v.InvocationID, v.OperationID, v.RunID, v.SessionID, v.DirectionID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "原背景生成身份无效")
		}
	}
	if v.SchemaVersion != 1 || v.Generation < 1 || v.Generation > 5 || !domain.ValidSHA256(v.ConfigurationID) || v.Digest != productVisualBackgroundDigest(v) {
		return invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景生成来源不可核对")
	}
	if (v.Generation == 1 && v.RedoNote != "") || (v.Generation > 1 && (strings.TrimSpace(v.RedoNote) == "" || utf8.RuneCountInString(v.RedoNote) > 400 || !utf8.ValidString(v.RedoNote) || strings.ContainsRune(v.RedoNote, 0))) {
		return invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "初次生成不带重做意见；重做需明确新画面说明")
	}
	compiled, e := domain.CompileProductVisualPlanV1(v.Source, v.Plan.Input)
	if e != nil {
		return runtimeDomainError(e)
	}
	if !reflect.DeepEqual(compiled, v.Plan) || v.Generation-1 > v.Plan.Input.Budget.MaxRedoImages {
		return invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "原计划或单槽代次超出冻结预算")
	}
	return nil
}

// One visual-only message intentionally bypasses generic goal, Brief and
// operational-rule framing. Sources remain in PromptRender metadata. No binary
// product image, title, fact values, document text, tools or implicit memory is
// sent. The provider adapter's final JSON is tested, not merely this string.
func compileProductVisualBackground(v ProductVisualBackgroundSelectionV1) (PromptRender, gateway.Request, error) {
	var render PromptRender
	var request gateway.Request
	if e := validateProductVisualBackgroundSelection(v); e != nil {
		return render, request, e
	}
	var direction *domain.ProductVisualPlannedDirectionV1
	for i := range v.Plan.Directions {
		if v.Plan.Directions[i].ID == v.DirectionID {
			direction = &v.Plan.Directions[i]
		}
	}
	if direction == nil {
		return render, request, invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "背景方向不在固定计划内")
	}
	prompt := direction.Prompt
	if v.Generation > 1 {
		prompt += "\n本次背景调整：" + v.RedoNote
	}
	render = PromptRender{Compiler: "orafo-product-visual-background-v1", DefinitionID: domain.ProductVisualMethodProfileV1, Version: 1, Messages: []gateway.Message{{Role: "user", Content: prompt}}, Sources: []SourceMap{{MessageIndex: 0, Source: "product-visual-plan:" + v.Plan.Digest, Revision: 1, Variable: "directions." + v.DirectionID}, {MessageIndex: 0, Source: "product-visual-source:" + v.Source.Digest, Revision: 1, Variable: "backgroundColorOnly"}}, MemoryIDs: []string{}, Excluded: []string{"product-original:not-provider-material", "product-facts:not-provider-material", "product-title-and-body:not-provider-material", "brief-and-runtime-rules:not-provider-prompt"}}
	if v.Generation > 1 {
		render.Sources = append(render.Sources, SourceMap{MessageIndex: 0, Source: "product-visual-operation:" + v.OperationID, Revision: int64(v.Generation), Variable: "redoNote"})
	}
	render.EstimatedTokens = (utf8.RuneCountInString(prompt) + 2) / 3
	RefreshRenderHash(&render)
	request = gateway.Request{OperationID: v.RunID + "-step-0001", Modality: "image", Messages: append([]gateway.Message{}, render.Messages...), Count: 1, Size: "1024x1024", MaxOutputTokens: 1000}
	return render, request, nil
}
