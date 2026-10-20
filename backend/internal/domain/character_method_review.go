package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

func CharacterMethodCheckKeysV1() []string {
	return []string{"identity.distinctiveTraits", "identity.bodyDescription", "identity.identityDescription", "direction.visualLanguage", "view.intent", "continuity"}
}

type CharacterMethodCandidateV1 struct {
	InvocationID   string                    `json:"invocationId"`
	SlotID         string                    `json:"slotId"`
	Generation     int                       `json:"generation"`
	OperationID    string                    `json:"operationId"`
	PlanDigest     string                    `json:"planDigest"`
	SourceDigest   string                    `json:"sourceDigest"`
	BaselineSHA256 string                    `json:"baselineSHA256"`
	Image          CharacterMethodImagePinV1 `json:"image"`
}
type CharacterMethodHumanCheckV1 struct {
	Key        string `json:"key"`
	Visibility string `json:"visibility"`
	State      string `json:"state"`
	Reason     string `json:"reason"`
}
type CharacterMethodReviewV1 struct {
	ID                  string                        `json:"id"`
	ReviewerID          string                        `json:"reviewerId"`
	Candidate           CharacterMethodCandidateV1    `json:"candidate"`
	IdentityVersionID   string                        `json:"identityVersionId"`
	IdentityContentHash string                        `json:"identityContentHash"`
	ComparedBaseline    CharacterMethodImagePinV1     `json:"comparedBaseline"`
	Decision            string                        `json:"decision"`
	Checks              []CharacterMethodHumanCheckV1 `json:"checks"`
}

func (v *CharacterMethodReviewV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodReviewV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"id", "reviewerId", "candidate", "identityVersionId", "identityContentHash", "comparedBaseline", "decision", "checks"}); e != nil {
		return e
	}
	*v = CharacterMethodReviewV1(p)
	return nil
}

// These checks verify review identity and declarations, not human visual
// correctness. The package always labels this evidence as human assessment.
func ValidateCharacterMethodReviewV1(plan CharacterMethodViewPlanV1, c CharacterMethodCandidateV1, r CharacterMethodReviewV1) error {
	compiled, e := CompileCharacterMethodViewPlanV1(plan.Source, plan.Request)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(compiled, plan) {
		return E("character_method_plan_changed", "原计划摘要或内容已变化")
	}
	var slot *CharacterMethodPlannedSlotV1
	for i := range plan.Slots {
		if plan.Slots[i].ID == c.SlotID {
			slot = &plan.Slots[i]
		}
	}
	if slot == nil || c.InvocationID != plan.Request.InvocationID || c.Generation < 1 || !ValidProjectRecipeID(c.OperationID) || c.PlanDigest != plan.Digest || c.SourceDigest != plan.Request.SourceDigest || c.BaselineSHA256 != plan.Request.Direction.Candidate.SHA256 {
		return E("character_method_review_changed", "候选不属于原角色、方向或图像槽代次")
	}
	if e = c.Image.Validate(); e != nil {
		return e
	}
	if c.Image.Width != 1024 || c.Image.Height != 1024 {
		return E("character_method_image_invalid", "实际解码图片不符合计划的1024×1024尺寸")
	}
	if !ValidProjectRecipeID(r.ID) || !ValidProjectRecipeID(r.ReviewerID) || r.Candidate != c || r.IdentityVersionID != plan.Source.Identity.VersionID || r.IdentityContentHash != plan.Source.Identity.ContentHash || r.ComparedBaseline != plan.Request.Direction.Candidate {
		return E("character_method_review_changed", "人工检查未绑定这张原图、已确认身份和基准图")
	}
	if r.Decision != "accepted" && r.Decision != "rejected" {
		return E("character_method_review_invalid", "需明确接受或拒绝当前图像")
	}
	if len(r.Checks) != len(plan.RequiredHumanChecks) {
		return E("character_method_review_incomplete", "每张图片需逐项人工核对；图片数量不能代替一致性")
	}
	seen := map[string]bool{}
	for _, v := range r.Checks {
		known := false
		for _, key := range plan.RequiredHumanChecks {
			if v.Key == key {
				known = true
			}
		}
		if !known || seen[v.Key] || !boundedCharacterText(v.Reason, 1000) {
			return E("character_method_review_incomplete", "检查项无效、重复或没有具体检查说明")
		}
		seen[v.Key] = true
		if v.State != "pass" && v.State != "fail" && v.State != "unknown" && v.State != "not_applicable" {
			return E("character_method_review_invalid", "未知人工检查状态")
		}
		if v.State == "not_applicable" && utf8.RuneCountInString(strings.TrimSpace(v.Reason)) < 4 {
			return E("character_method_review_invalid", "不适用需要具体的不可见或未声明理由")
		}
		identityKey := strings.TrimPrefix(v.Key, "identity.")
		field, isIdentity := plan.Source.Identity.Body.Fields[identityKey]
		if isIdentity && field.Knowledge != "known" {
			if v.State != "not_applicable" || v.Visibility != "undeclared" {
				return E("character_method_unknown_inferred", "未声明或明确无的身份事实不能改作图像已验证事实")
			}
		} else if v.Key == "identity.identityDescription" {
			if v.State == "not_applicable" {
				if v.Visibility != "not_visual" && v.Visibility != "not_visible" {
					return E("character_method_review_invalid", "画面不可验证的身份说明需明确说明其不可见性")
				}
			} else if v.Visibility != "visible" {
				return E("character_method_review_invalid", "可验证身份说明需明确可见依据")
			}
		} else if isIdentity {
			if v.Visibility == "visible" {
				if v.State == "not_applicable" {
					return E("character_method_review_invalid", "已知且可见的识别特征和体貌不能以不适用跳过")
				}
			} else if v.Visibility != "not_visible" || v.State != "not_applicable" {
				return E("character_method_review_invalid", "已知特征只能在确实不可见时说明不适用理由")
			}
		} else if v.Visibility != "visible" || v.State == "not_applicable" {
			return E("character_method_review_invalid", "方向、指定视角表情姿态与连续性必须逐项核对，不能跳过")
		}
		if r.Decision == "accepted" && v.State != "pass" && v.State != "not_applicable" {
			return E("character_method_consistency_unresolved", "存在失败或未核明项，不能接受为一致角色图")
		}
	}
	return nil
}

type CharacterMethodPackageEntryV1 struct {
	Slot      CharacterMethodPlannedSlotV1 `json:"slot"`
	Candidate CharacterMethodCandidateV1   `json:"candidate"`
	Review    CharacterMethodReviewV1      `json:"review"`
	Path      string                       `json:"path"`
}
type CharacterMethodPackageManifestV1 struct {
	SchemaVersion       int                             `json:"schemaVersion"`
	Kind                string                          `json:"kind"`
	Name                string                          `json:"name"`
	Version             string                          `json:"version"`
	PlanDigest          string                          `json:"planDigest"`
	Source              CharacterMethodSourceV1         `json:"source"`
	Baseline            CharacterMethodDirectionPinV1   `json:"baseline"`
	Entries             []CharacterMethodPackageEntryV1 `json:"entries"`
	ConsistencyEvidence string                          `json:"consistencyEvidence"`
	Digest              string                          `json:"digest"`
}

var characterPackageVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

// A manifest is not publication or ZIP evidence. The publisher must verify every
// original file and current review/authority again, then register actual bytes.
func CompileCharacterMethodPackageV1(plan CharacterMethodViewPlanV1, name, version string, candidates []CharacterMethodCandidateV1, reviews []CharacterMethodReviewV1) (CharacterMethodPackageManifestV1, error) {
	out := CharacterMethodPackageManifestV1{SchemaVersion: 1, Kind: "character-package-manifest", Name: name, Version: version, PlanDigest: plan.Digest, Source: plan.Source, Baseline: plan.Request.Direction, Entries: []CharacterMethodPackageEntryV1{}, ConsistencyEvidence: "per-image-human-review"}
	if !boundedCharacterText(name, 100) || !characterPackageVersion.MatchString(version) {
		return out, E("character_method_package_invalid", "角色包需明确名称及固定语义版本")
	}
	if len(candidates) != len(plan.Slots) || len(reviews) != len(plan.Slots) || len(plan.Slots) == 0 {
		return out, E("character_method_package_incomplete", "每个计划图槽都需实际候选与对应人工一致性检查")
	}
	bySlot := map[string]CharacterMethodCandidateV1{}
	byReview := map[string]CharacterMethodReviewV1{}
	takes := map[string]bool{}
	bytes := map[string]bool{}
	operations := map[string]bool{}
	reviewIDs := map[string]bool{}
	for _, c := range candidates {
		if _, ok := bySlot[c.SlotID]; ok || takes[c.Image.TakeID] || bytes[c.Image.SHA256] || operations[c.OperationID] || c.Image.TakeID == plan.Request.Direction.Candidate.TakeID {
			return out, E("character_method_package_duplicate", "不能把同一候选、原操作或相同图片重复计为不同角色视图")
		}
		bySlot[c.SlotID] = c
		takes[c.Image.TakeID] = true
		bytes[c.Image.SHA256] = true
		operations[c.OperationID] = true
	}
	for _, r := range reviews {
		if _, ok := byReview[r.Candidate.SlotID]; ok || reviewIDs[r.ID] {
			return out, E("character_method_review_invalid", "同一图槽或原检查身份重复")
		}
		byReview[r.Candidate.SlotID] = r
		reviewIDs[r.ID] = true
	}
	for _, slot := range plan.Slots {
		c, ok := bySlot[slot.ID]
		r, reviewed := byReview[slot.ID]
		if !ok || !reviewed || r.Decision != "accepted" {
			return out, E("character_method_package_incomplete", "原计划图槽尚未逐一接受")
		}
		if e := ValidateCharacterMethodReviewV1(plan, c, r); e != nil {
			return out, e
		}
		ext := "png"
		if c.Image.MIMEType == "image/jpeg" {
			ext = "jpg"
		}
		out.Entries = append(out.Entries, CharacterMethodPackageEntryV1{slot, c, r, fmt.Sprintf("images/%s.%s", slot.Slot.Key, ext)})
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	return out, nil
}
