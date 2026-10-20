package domain

import (
	"encoding/json"
	"math"
	"unicode/utf8"
)

type ResearchMethodShotRequirementV1 struct {
	BlockID string `json:"blockId"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Text    string `json:"text"`
}
type ResearchMethodShotProposalV1 struct {
	RequirementID   string  `json:"requirementId"`
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	DurationSeconds float64 `json:"durationSeconds"`
}
type ResearchMethodShotApplyV1 struct {
	ProposalID string `json:"proposalId"`
}
type ResearchMethodShotRequestV1 struct {
	Action                  ResearchMethodActionV1           `json:"action"`
	Kind                    string                           `json:"kind"`
	BeforeTranslationDigest string                           `json:"beforeTranslationDigest"`
	Requirement             *ResearchMethodShotRequirementV1 `json:"requirement,omitempty"`
	Proposal                *ResearchMethodShotProposalV1    `json:"proposal,omitempty"`
	Apply                   *ResearchMethodShotApplyV1       `json:"apply,omitempty"`
	Confirmed               bool                             `json:"confirmed"`
	Reason                  string                           `json:"reason"`
}

func (v ResearchMethodShotRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !ValidSHA256(v.BeforeTranslationDigest) || !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_shot_invalid", "请核对当前镜头稿、原范围与实际变化，明确确认本次操作")
	}
	switch v.Kind {
	case "requirement":
		if v.Requirement == nil || v.Proposal != nil || v.Apply != nil || !ValidProjectRecipeID(v.Requirement.BlockID) || v.Requirement.Start < 0 || v.Requirement.End <= v.Requirement.Start || !researchText(v.Requirement.Text, 8000, false) {
			return E("research_shot_invalid", "镜头要求需绑定明确的当前原文 Unicode 范围")
		}
	case "propose":
		if v.Proposal == nil || v.Requirement != nil || v.Apply != nil || !ValidProjectRecipeID(v.Proposal.RequirementID) || !researchText(v.Proposal.Title, 800, false) || utf8.RuneCountInString(v.Proposal.Title) > 200 || !researchText(v.Proposal.Description, 40000, false) || utf8.RuneCountInString(v.Proposal.Description) > 10000 || math.IsNaN(v.Proposal.DurationSeconds) || math.IsInf(v.Proposal.DurationSeconds, 0) || v.Proposal.DurationSeconds <= 0 || v.Proposal.DurationSeconds > 3600 {
			return E("research_shot_invalid", "镜头提案需明确原要求、标题、描述与时长；尚不新增实际Shot")
		}
	case "apply":
		if v.Apply == nil || v.Requirement != nil || v.Proposal != nil || !ValidProjectRecipeID(v.Apply.ProposalID) {
			return E("research_shot_invalid", "请明确采用一个原提案并新增实际Shot")
		}
	default:
		return E("research_shot_invalid", "未知镜头登记动作")
	}
	return nil
}
func (v *ResearchMethodShotRequestV1) UnmarshalJSON(raw []byte) error {
	var k struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &k); e != nil {
		return e
	}
	if k.Kind != "requirement" && k.Kind != "propose" && k.Kind != "apply" {
		return E("research_shot_invalid", "未知镜头登记动作")
	}
	key := k.Kind
	if key == "propose" {
		key = "proposal"
	}
	type p ResearchMethodShotRequestV1
	if e := DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "kind", "beforeTranslationDigest", key, "confirmed", "reason"}, nil); e != nil {
		return e
	}
	return v.Validate()
}
func (v *ResearchMethodShotRequirementV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodShotRequirementV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"blockId", "start", "end", "text"}, nil)
}
func (v *ResearchMethodShotProposalV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodShotProposalV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"requirementId", "title", "description", "durationSeconds"}, nil)
}
func (v *ResearchMethodShotApplyV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodShotApplyV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"proposalId"}, nil)
}

type ResearchMethodShotPlanV1 struct {
	SchemaVersion            int                         `json:"schemaVersion"`
	Request                  ResearchMethodShotRequestV1 `json:"request"`
	ScriptID                 string                      `json:"scriptId"`
	EntityID                 string                      `json:"entityId"`
	RequirementID            string                      `json:"requirementId"`
	ProposalID               string                      `json:"proposalId"`
	ShotID                   string                      `json:"shotId"`
	After                    ResearchMethodTranslationV1 `json:"after"`
	AfterDigest              string                      `json:"afterDigest"`
	RegisteredBefore         int                         `json:"registeredBefore"`
	RegisteredAfter          int                         `json:"registeredAfter"`
	MaxShots                 int                         `json:"maxShots"`
	RemainingLocalOperations int                         `json:"remainingLocalOperations"`
	LocalOperations          int                         `json:"localOperations"`
	Digest                   string                      `json:"digest"`
}

func (v *ResearchMethodShotPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodShotPlanV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "request", "scriptId", "entityId", "requirementId", "proposalId", "shotId", "after", "afterDigest", "registeredBefore", "registeredAfter", "maxShots", "remainingLocalOperations", "localOperations", "digest"}, nil)
}
