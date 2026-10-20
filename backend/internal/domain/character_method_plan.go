package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

const CharacterMethodProfileV1 = "character-package-v1"

type CharacterMethodStageV1 struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	DependsOn      []string `json:"dependsOn"`
	RequiresReview bool     `json:"requiresReview"`
}

func CharacterMethodStagesV1() []CharacterMethodStageV1 {
	ids := []string{"identity", "direction", "view-plan", "images", "consistency", "package"}
	names := []string{"识别特征与身份确认", "方向候选与基准选择", "转面、表情与姿态计划", "逐图候选与局部重做", "逐图人物一致性检查", "命名、固定版本与可复用包"}
	out := []CharacterMethodStageV1{}
	for i, id := range ids {
		deps := []string{}
		if i > 0 {
			deps = append(deps, ids[i-1])
		}
		out = append(out, CharacterMethodStageV1{id, names[i], deps, true})
	}
	return out
}

type CharacterMethodBudgetV1 struct {
	MaxProviderOperations int `json:"maxProviderOperations"`
	MaxImages             int `json:"maxImages"`
	MaxOutputTokens       int `json:"maxOutputTokens"`
	MaxLocalOperations    int `json:"maxLocalOperations"`
	MaxDurationSeconds    int `json:"maxDurationSeconds"`
}

func (b CharacterMethodBudgetV1) Validate() error {
	if b.MaxProviderOperations < 1 || b.MaxProviderOperations > 64 || b.MaxImages < 1 || b.MaxImages > b.MaxProviderOperations || b.MaxOutputTokens < 0 || b.MaxOutputTokens > 262144 || b.MaxLocalOperations < 1 || b.MaxLocalOperations > 512 || b.MaxDurationSeconds < 60 || b.MaxDurationSeconds > 86400 {
		return E("character_method_budget_invalid", "请明确并核对本次外部制作、图像、文字、领域操作和时限上限")
	}
	return nil
}

type CharacterMethodDirectionV1 struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Instructions string `json:"instructions"`
}

func (v CharacterMethodDirectionV1) Validate() error {
	if !ValidProjectRecipeID(v.ID) || !boundedCharacterText(v.Title, 100) || !boundedCharacterText(v.Instructions, 600) {
		return E("character_method_direction_invalid", "方向需要固定身份、具体名称及1–600字符的视觉差异说明")
	}
	return nil
}
func boundedCharacterText(v string, n int) bool {
	return utf8.ValidString(v) && strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= n
}

type CharacterMethodDirectionPinV1 struct {
	Direction           CharacterMethodDirectionV1 `json:"direction"`
	SourceDigest        string                     `json:"sourceDigest"`
	IdentityVersionID   string                     `json:"identityVersionId"`
	IdentityContentHash string                     `json:"identityContentHash"`
	Candidate           CharacterMethodImagePinV1  `json:"candidate"`
	SelectionID         string                     `json:"selectionId"`
	SelectedBy          string                     `json:"selectedBy"`
}

func (d CharacterMethodDirectionPinV1) Validate(s CharacterMethodSourceV1) error {
	if e := d.Direction.Validate(); e != nil {
		return e
	}
	if e := d.Candidate.Validate(); e != nil {
		return e
	}
	if d.Candidate.Width != 1024 || d.Candidate.Height != 1024 {
		return E("character_method_direction_size_mismatch", "方向基准必须是实际解码后的1024×1024原图，不能用声明尺寸替代像素核验")
	}
	digest, e := CharacterMethodSourceDigest(s)
	if e != nil {
		return e
	}
	if s.Identity == nil || d.SourceDigest != digest || d.IdentityVersionID != s.Identity.VersionID || d.IdentityContentHash != s.Identity.ContentHash || !ValidProjectRecipeID(d.SelectionID) || !ValidProjectRecipeID(d.SelectedBy) {
		return E("character_method_direction_unconfirmed", "方向必须绑定原已确认身份、实际候选与明确人工选择")
	}
	return nil
}

type CharacterMethodViewSlotV1 struct {
	Key             string `json:"key"`
	Kind            string `json:"kind"`
	View            string `json:"view"`
	Title           string `json:"title"`
	Intent          string `json:"intent"`
	ProtectedTraits string `json:"protectedTraits"`
}

var characterSlotKey = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)

func (s CharacterMethodViewSlotV1) Validate() error {
	if !characterSlotKey.MatchString(s.Key) || !boundedCharacterText(s.Title, 100) || !boundedCharacterText(s.Intent, 400) || !boundedCharacterText(s.ProtectedTraits, 400) {
		return E("character_method_plan_invalid", "每张图需稳定标识、名称、明确变化与保留项")
	}
	switch s.Kind {
	case "turnaround":
		if s.View != "front" && s.View != "side" && s.View != "back" {
			return E("character_method_plan_invalid", "转面仅支持明确正面、侧面与背面")
		}
	case "expression", "pose":
		if s.View != "" {
			return E("character_method_plan_invalid", "表情和姿态不能夹带转面枚举")
		}
	default:
		return E("character_method_plan_invalid", "未知图像槽类型")
	}
	return nil
}

type CharacterMethodViewPlanRequestV1 struct {
	SchemaVersion          int                           `json:"schemaVersion"`
	InvocationID           string                        `json:"invocationId"`
	SourceDigest           string                        `json:"sourceDigest"`
	Direction              CharacterMethodDirectionPinV1 `json:"direction"`
	Directions             []CharacterMethodDirectionV1  `json:"directions"`
	IdentityProposalTokens int                           `json:"identityProposalTokens"`
	MaxRedoImages          int                           `json:"maxRedoImages"`
	Slots                  []CharacterMethodViewSlotV1   `json:"slots"`
	Size                   string                        `json:"size"`
	Budget                 CharacterMethodBudgetV1       `json:"budget"`
}

func (v *CharacterMethodViewPlanRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodViewPlanRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "invocationId", "sourceDigest", "direction", "directions", "identityProposalTokens", "maxRedoImages", "slots", "size", "budget"}); e != nil {
		return e
	}
	*v = CharacterMethodViewPlanRequestV1(p)
	return nil
}

type CharacterMethodPlanCostV1 struct {
	DirectionImages        int `json:"directionImages"`
	RequiredViewImages     int `json:"requiredViewImages"`
	RedoImages             int `json:"redoImages"`
	TotalImages            int `json:"totalImages"`
	ProviderOperations     int `json:"providerOperations"`
	IdentityProposalTokens int `json:"identityProposalTokens"`
	LocalOperations        int `json:"localOperations"`
	IdentityActions        int `json:"identityActions"`
	CandidateRegistrations int `json:"candidateRegistrations"`
	ViewReviews            int `json:"viewReviews"`
	RedoRequests           int `json:"redoRequests"`
	StageActions           int `json:"stageActions"`
}

// Each successful, uniquely identified action consumes its reservation once.
// Identity reserves one save and one separate confirmation even when an already
// confirmed source makes them unnecessary. Read-only polling consumes none.
func CharacterMethodPlannedCostV1(directions, views, redo, tokens int) CharacterMethodPlanCostV1 {
	c := CharacterMethodPlanCostV1{DirectionImages: directions, RequiredViewImages: views, RedoImages: redo, TotalImages: directions + views + redo, IdentityProposalTokens: tokens, IdentityActions: 2, ViewReviews: views + redo, RedoRequests: redo, StageActions: 3}
	c.ProviderOperations = c.TotalImages
	if tokens > 0 {
		c.ProviderOperations++
	}
	c.CandidateRegistrations = c.TotalImages
	if tokens > 0 {
		c.CandidateRegistrations++
	}
	// StageActions are direction selection, view-plan confirmation and the
	// final package registration. A later explicit reuse is a separate command.
	c.LocalOperations = c.IdentityActions + c.CandidateRegistrations + c.ViewReviews + c.RedoRequests + c.StageActions
	return c
}

type CharacterMethodPlannedSlotV1 struct {
	ID   string                    `json:"id"`
	Slot CharacterMethodViewSlotV1 `json:"slot"`
}
type CharacterMethodViewPlanV1 struct {
	SchemaVersion       int                              `json:"schemaVersion"`
	Profile             string                           `json:"profile"`
	Request             CharacterMethodViewPlanRequestV1 `json:"request"`
	Source              CharacterMethodSourceV1          `json:"source"`
	Slots               []CharacterMethodPlannedSlotV1   `json:"slots"`
	RequiredHumanChecks []string                         `json:"requiredHumanChecks"`
	Cost                CharacterMethodPlanCostV1        `json:"cost"`
	Digest              string                           `json:"digest"`
}

func CharacterMethodDerivedID(parent, purpose, key string) string {
	return FilmDerivedID(parent, "character-method-v1/"+purpose, key)
}
func CompileCharacterMethodViewPlanV1(s CharacterMethodSourceV1, r CharacterMethodViewPlanRequestV1) (CharacterMethodViewPlanV1, error) {
	out := CharacterMethodViewPlanV1{SchemaVersion: 1, Profile: CharacterMethodProfileV1, Request: r, Source: s, Slots: []CharacterMethodPlannedSlotV1{}, RequiredHumanChecks: CharacterMethodCheckKeysV1()}
	digest, e := CharacterMethodSourceDigest(s)
	if e != nil {
		return out, e
	}
	if r.SchemaVersion != 1 || !ValidProjectRecipeID(r.InvocationID) || r.SourceDigest != digest || r.Size != "1024x1024" || len(r.Slots) < 5 || len(r.Slots) > 12 {
		return out, E("character_method_plan_invalid", "核对原来源、1024×1024尺寸及5–12张明确图像计划")
	}
	if e = r.Direction.Validate(s); e != nil {
		return out, e
	}
	if e = r.Budget.Validate(); e != nil {
		return out, e
	}
	if len(r.Directions) < 1 || len(r.Directions) > 3 || r.MaxRedoImages < 0 || r.MaxRedoImages > 12 || r.IdentityProposalTokens < 0 || r.IdentityProposalTokens > 16384 {
		return out, E("character_method_budget_invalid", "需要1–3个明确方向和0–12张重做上限，身份提案文字上限为0–16384")
	}
	directionIDs := map[string]bool{}
	selected := false
	for _, d := range r.Directions {
		if e = d.Validate(); e != nil {
			return out, e
		}
		if directionIDs[d.ID] {
			return out, E("character_method_direction_invalid", "方向身份重复")
		}
		directionIDs[d.ID] = true
		if d == r.Direction.Direction {
			selected = true
		}
	}
	if !selected {
		return out, E("character_method_direction_unconfirmed", "所选基准不属于原明确方向列表")
	}
	out.Cost = CharacterMethodPlannedCostV1(len(r.Directions), len(r.Slots), r.MaxRedoImages, r.IdentityProposalTokens)
	if out.Cost.TotalImages > r.Budget.MaxImages || out.Cost.ProviderOperations > r.Budget.MaxProviderOperations || r.IdentityProposalTokens > r.Budget.MaxOutputTokens || out.Cost.LocalOperations > r.Budget.MaxLocalOperations {
		return out, E("character_method_budget_exceeded", "方向图、必需图、明确重做和身份提案的合计超过原预算；计划不会自动提高上限")
	}
	seen := map[string]bool{}
	views := map[string]bool{}
	expressions, poses := 0, 0
	for _, slot := range r.Slots {
		if e = slot.Validate(); e != nil {
			return out, e
		}
		if seen[slot.Key] {
			return out, E("character_method_plan_invalid", "图像槽标识重复")
		}
		seen[slot.Key] = true
		switch slot.Kind {
		case "turnaround":
			if views[slot.View] {
				return out, E("character_method_plan_invalid", "同一转面重复，不能冒充不同覆盖")
			}
			views[slot.View] = true
		case "expression":
			expressions++
		case "pose":
			poses++
		}
		out.Slots = append(out.Slots, CharacterMethodPlannedSlotV1{CharacterMethodDerivedID(r.InvocationID, "slot", slot.Key), slot})
	}
	if !views["front"] || !views["side"] || !views["back"] || expressions < 1 || poses < 1 {
		return out, E("character_method_coverage_missing", "需要正面、侧面、背面以及至少一种明确表情和姿态；覆盖完整不表示人物一致性已通过")
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	return out, nil
}
