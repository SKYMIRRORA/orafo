package harness

import (
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

type CharacterMethodStageRequestV1 struct {
	Action             domain.CharacterMethodActionV1  `json:"action"`
	Kind               string                          `json:"kind"`
	ItemID             string                          `json:"itemId,omitempty"`
	Generation         int                             `json:"generation,omitempty"`
	ImageSHA256        string                          `json:"imageSHA256,omitempty"`
	ExpectedPlanDigest string                          `json:"expectedPlanDigest,omitempty"`
	Review             *domain.CharacterMethodReviewV1 `json:"review,omitempty"`
	Reason             string                          `json:"reason"`
	RedoNote           string                          `json:"redoNote,omitempty"`
}

func (v *CharacterMethodStageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodStageRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "kind", "reason"}); e != nil {
		return e
	}
	*v = CharacterMethodStageRequestV1(p)
	return v.Validate()
}
func (v CharacterMethodStageRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return runtimeDomainError(e)
	}
	if strings.TrimSpace(v.Reason) == "" || !utf8.ValidString(v.Reason) || utf8.RuneCountInString(v.Reason) > 1000 {
		return invocationError("CHARACTER_METHOD_ACTION_INVALID", "请给出本次明确操作的具体理由")
	}
	invalid := false
	switch v.Kind {
	case "direction.select":
		invalid = !domain.ValidProjectRecipeID(v.ItemID) || v.Generation < 1 || !domain.ValidSHA256(v.ImageSHA256) || v.ExpectedPlanDigest != "" || v.Review != nil || v.RedoNote != ""
	case "view-plan.confirm":
		invalid = v.ItemID != "" || v.Generation != 0 || v.ImageSHA256 != "" || !domain.ValidSHA256(v.ExpectedPlanDigest) || v.Review != nil || v.RedoNote != ""
	case "view.review":
		invalid = !domain.ValidProjectRecipeID(v.ItemID) || v.Generation < 1 || v.ImageSHA256 != "" || v.ExpectedPlanDigest != "" || v.Review == nil || v.RedoNote != ""
	case "image.redo":
		invalid = !domain.ValidProjectRecipeID(v.ItemID) || v.Generation < 1 || v.ImageSHA256 != "" || v.ExpectedPlanDigest != "" || v.Review != nil || strings.TrimSpace(v.RedoNote) == "" || !utf8.ValidString(v.RedoNote) || utf8.RuneCountInString(v.RedoNote) > 400
	default:
		invalid = true
	}
	if invalid {
		return invocationError("CHARACTER_METHOD_ACTION_INVALID", "本阶段动作字段不完整或混入其他动作")
	}
	return nil
}

type CharacterMethodStageReceiptV1 struct {
	SchemaVersion    int                                   `json:"schemaVersion"`
	Kind             string                                `json:"kind"`
	State            string                                `json:"state"`
	Scope            SkillInvocationScopeV1                `json:"scope"`
	InvocationID     string                                `json:"invocationId"`
	MessageID        string                                `json:"messageId"`
	Request          *CharacterMethodStageRequestV1        `json:"request,omitempty"`
	CanonicalRequest string                                `json:"canonicalRequest"`
	RequestHash      string                                `json:"requestHash"`
	Revision         int64                                 `json:"revision"`
	Stage            string                                `json:"stage"`
	Direction        *domain.CharacterMethodDirectionPinV1 `json:"direction,omitempty"`
	Plan             *domain.CharacterMethodViewPlanV1     `json:"plan,omitempty"`
	Review           *domain.CharacterMethodReviewV1       `json:"review,omitempty"`
	NextGeneration   int                                   `json:"nextGeneration,omitempty"`
	Code             string                                `json:"code"`
	Message          string                                `json:"message"`
}
