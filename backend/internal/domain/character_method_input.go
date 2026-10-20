package domain

import "encoding/json"

type CharacterMethodInputV1 struct {
	SchemaVersion          int                            `json:"schemaVersion"`
	Source                 CharacterMethodSourceRequestV1 `json:"source"`
	SourceDigest           string                         `json:"sourceDigest"`
	Directions             []CharacterMethodDirectionV1   `json:"directions"`
	Slots                  []CharacterMethodViewSlotV1    `json:"slots"`
	IdentityProposalTokens int                            `json:"identityProposalTokens"`
	MaxRedoImages          int                            `json:"maxRedoImages"`
	Size                   string                         `json:"size"`
	Budget                 CharacterMethodBudgetV1        `json:"budget"`
	MaxConcurrent          int                            `json:"maxConcurrent"`
}

func ValidateCharacterMethodSlotsV1(slots []CharacterMethodViewSlotV1) error {
	if len(slots) < 5 || len(slots) > 12 {
		return E("character_method_coverage_missing", "需要5–12个明确且不同的角色视图槽")
	}
	keys, views := map[string]bool{}, map[string]bool{}
	expression, pose := false, false
	for _, s := range slots {
		if e := s.Validate(); e != nil {
			return e
		}
		if keys[s.Key] {
			return E("character_method_plan_invalid", "图槽稳定标识重复")
		}
		keys[s.Key] = true
		switch s.Kind {
		case "turnaround":
			if views[s.View] {
				return E("character_method_coverage_missing", "同一转面重复不能代替覆盖")
			}
			views[s.View] = true
		case "expression":
			expression = true
		case "pose":
			pose = true
		}
	}
	if !views["front"] || !views["side"] || !views["back"] || !expression || !pose {
		return E("character_method_coverage_missing", "需要正面、侧面、背面和明确表情、姿态；图槽数量不代表人物一致性")
	}
	return nil
}
func (v CharacterMethodInputV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidSHA256(v.SourceDigest) || v.Size != "1024x1024" || v.MaxConcurrent < 1 || v.MaxConcurrent > 3 || len(v.Directions) < 1 || len(v.Directions) > 3 || v.IdentityProposalTokens < 0 || v.IdentityProposalTokens > 16384 || v.MaxRedoImages < 0 || v.MaxRedoImages > 12 {
		return E("character_method_input_invalid", "请明确固定来源、方向、图像尺寸、并行数、身份提案及重做上限")
	}
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if e := v.Budget.Validate(); e != nil {
		return e
	}
	if e := ValidateCharacterMethodSlotsV1(v.Slots); e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, d := range v.Directions {
		if e := d.Validate(); e != nil {
			return e
		}
		if seen[d.ID] {
			return E("character_method_direction_invalid", "原方向身份重复")
		}
		seen[d.ID] = true
	}
	c := CharacterMethodPlannedCostV1(len(v.Directions), len(v.Slots), v.MaxRedoImages, v.IdentityProposalTokens)
	if c.ProviderOperations > v.Budget.MaxProviderOperations || c.TotalImages > v.Budget.MaxImages || c.IdentityProposalTokens > v.Budget.MaxOutputTokens || c.LocalOperations > v.Budget.MaxLocalOperations {
		return E("character_method_budget_exceeded", "完整方向、视图、重做及领域动作预算不足，请明确核对上限；未自动扩容")
	}
	return nil
}
func (v *CharacterMethodInputV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodInputV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "source", "sourceDigest", "directions", "slots", "identityProposalTokens", "maxRedoImages", "size", "budget", "maxConcurrent"}); e != nil {
		return e
	}
	*v = CharacterMethodInputV1(p)
	return v.Validate()
}

type CharacterMethodInitialPlanV1 struct {
	SchemaVersion     int                       `json:"schemaVersion"`
	InvocationID      string                    `json:"invocationId"`
	Input             CharacterMethodInputV1    `json:"input"`
	Source            CharacterMethodSourceV1   `json:"source"`
	Cost              CharacterMethodPlanCostV1 `json:"cost"`
	Stages            []CharacterMethodStageV1  `json:"stages"`
	IdentityConfirmed bool                      `json:"identityConfirmed"`
	Digest            string                    `json:"digest"`
}

func CompileCharacterMethodInitialPlanV1(id string, s CharacterMethodSourceV1, in CharacterMethodInputV1) (CharacterMethodInitialPlanV1, error) {
	out := CharacterMethodInitialPlanV1{SchemaVersion: 1, InvocationID: id, Input: in, Source: s, Cost: CharacterMethodPlannedCostV1(len(in.Directions), len(in.Slots), in.MaxRedoImages, in.IdentityProposalTokens), Stages: CharacterMethodStagesV1(), IdentityConfirmed: s.Identity != nil}
	if !ValidProjectRecipeID(id) {
		return out, E("character_method_input_invalid", "原方法身份无效")
	}
	if e := in.Validate(); e != nil {
		return out, e
	}
	sum, e := CharacterMethodSourceDigest(s)
	if e != nil {
		return out, e
	}
	if sum != in.SourceDigest || s.Scope.BranchID != in.Source.BranchID || s.Character.ID != in.Source.EntityID || s.Character.Revision != in.Source.ExpectedRevision || s.Description != in.Source.Description || s.SourceNature != in.Source.SourceNature {
		return out, E("character_method_source_changed", "原明确描述、对象或版本与核对过的来源不一致")
	}
	if (s.Identity == nil) != (in.Source.IdentityVersionID == "") || (s.Identity != nil && s.Identity.VersionID != in.Source.IdentityVersionID) {
		return out, E("character_method_source_changed", "身份版本选择与实际来源不一致")
	}
	if (s.Reference == nil) != (in.Source.Reference == nil) || (s.Reference != nil && (s.Reference.BindingID != in.Source.Reference.BindingID || s.Reference.Revision != in.Source.Reference.ExpectedRevision)) {
		return out, E("character_method_source_changed", "固定身份图选择与实际来源不一致")
	}
	if s.Identity != nil && in.IdentityProposalTokens > 0 {
		return out, E("character_method_input_invalid", "已选择确认身份时不再请求身份提案；如需新身份，请明确从未确认来源开始")
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	return out, nil
}

type CharacterMethodBudgetUsageV1 struct {
	ProviderOperations   int `json:"providerOperations"`
	Images               int `json:"images"`
	ReservedOutputTokens int `json:"reservedOutputTokens"`
	LocalOperations      int `json:"localOperations"`
	RedoImages           int `json:"redoImages"`
}

// Runtime calls this only for a new durable operation while holding its parent
// lock. Replays return the original receipt before reaching this function.
func ReserveCharacterMethodBudgetV1(in CharacterMethodInputV1, old CharacterMethodBudgetUsageV1, kind string) (CharacterMethodBudgetUsageV1, error) {
	if e := in.Validate(); e != nil {
		return old, e
	}
	next := old
	if old.ProviderOperations < 0 || old.Images < 0 || old.ReservedOutputTokens < 0 || old.LocalOperations < 0 || old.RedoImages < 0 || old.ProviderOperations > in.Budget.MaxProviderOperations || old.Images > in.Budget.MaxImages || old.ReservedOutputTokens > in.Budget.MaxOutputTokens || old.LocalOperations > in.Budget.MaxLocalOperations || old.RedoImages > in.MaxRedoImages {
		return old, E("character_method_unverifiable", "原预算账本无效")
	}
	switch kind {
	case "provider.image":
		next.ProviderOperations++
		next.Images++
	case "provider.identity":
		if in.IdentityProposalTokens == 0 {
			return old, E("character_method_budget_exceeded", "原计划没有授权身份文字提案")
		}
		next.ProviderOperations++
		next.ReservedOutputTokens += in.IdentityProposalTokens
	case "redo":
		next.RedoImages++
		next.LocalOperations++
	case "identity.save", "identity.confirm", "candidate.register", "direction.select", "view-plan.confirm", "view.review", "package.publish":
		next.LocalOperations++
	default:
		return old, E("character_method_operation_invalid", "未登记的角色领域动作不能占用或执行")
	}
	b := in.Budget
	if next.ProviderOperations > b.MaxProviderOperations || next.Images > b.MaxImages || next.ReservedOutputTokens > b.MaxOutputTokens || next.LocalOperations > b.MaxLocalOperations || next.RedoImages > in.MaxRedoImages {
		return old, E("character_method_budget_exceeded", "原计划预算已用尽；保留已有结果，未创建新请求或提高上限")
	}
	return next, nil
}
