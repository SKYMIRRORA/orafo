package domain

import (
	"encoding/json"
	"reflect"

	"github.com/google/uuid"
)

func ResearchMethodDerivedID(parent, kind, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo/research-writing-v1/"+parent+"/"+kind+"/"+key)).String()
}

type ResearchMethodActionV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	MessageID        string `json:"messageId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	SourcesDigest    string `json:"sourcesDigest"`
}

func (v ResearchMethodActionV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.InvocationID) || !ValidProjectRecipeID(v.MessageID) || !ValidProjectRecipeID(v.BranchID) || v.ExpectedRevision < 1 || !ValidSHA256(v.SourcesDigest) {
		return E("research_action_invalid", "原制作、操作、方案、修订与资料范围不完整")
	}
	return nil
}
func (v *ResearchMethodActionV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodActionV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "invocationId", "messageId", "branchId", "expectedRevision", "sourcesDigest"}, nil)
}

// The authenticated author is assigned by the server. This request does not
// accept an actor, pre-approved model claim, or a client-provided review hash.
type ResearchMethodClaimDecisionV1 struct {
	ClaimID string `json:"claimId"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
}
type ResearchMethodClaimsCommitV1 struct {
	Claims    []ResearchMethodClaimV1         `json:"claims"`
	Decisions []ResearchMethodClaimDecisionV1 `json:"decisions"`
	Confirmed bool                            `json:"confirmed"`
}
type ResearchMethodOutlineCommitV1 struct {
	Outline   ResearchMethodOutlineV1 `json:"outline"`
	Confirmed bool                    `json:"confirmed"`
	Reason    string                  `json:"reason"`
}
type ResearchMethodDraftCommitV1 struct {
	BeforeDraftDigest string                           `json:"beforeDraftDigest"`
	Claims            []ResearchMethodClaimPlacementV1 `json:"claims"`
	OmittedClaims     []ResearchMethodClaimOmissionV1  `json:"omittedClaims"`
	CoverageReviewed  bool                             `json:"coverageReviewed"`
	LimitsReviewed    bool                             `json:"limitsReviewed"`
	Reason            string                           `json:"reason"`
}
type ResearchMethodEditRequestV1 struct {
	Action      ResearchMethodActionV1             `json:"action"`
	Kind        string                             `json:"kind"`
	Claims      *ResearchMethodClaimsCommitV1      `json:"claims,omitempty"`
	Outline     *ResearchMethodOutlineCommitV1     `json:"outline,omitempty"`
	Draft       *ResearchMethodDraftCommitV1       `json:"draft,omitempty"`
	Translation *ResearchMethodTranslationCommitV1 `json:"translation,omitempty"`
}

func (v ResearchMethodEditRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	switch v.Kind {
	case "claims.commit":
		if v.Claims == nil || v.Outline != nil || v.Draft != nil || v.Translation != nil || v.Claims.Claims == nil || v.Claims.Decisions == nil || len(v.Claims.Claims) < 1 || len(v.Claims.Claims) > 200 || len(v.Claims.Decisions) != len(v.Claims.Claims) || !v.Claims.Confirmed {
			return E("research_human_review_required", "请逐条核对本次论断并明确确认，模型提议不能代替作者决定")
		}
	case "outline.commit":
		if v.Outline == nil || v.Claims != nil || v.Draft != nil || v.Translation != nil || !v.Outline.Confirmed || !researchText(v.Outline.Reason, 4000, false) {
			return E("research_human_review_required", "请核对当前大纲和未采用说明，并明确确认")
		}
	case "draft.review":
		if v.Draft == nil || v.Claims != nil || v.Outline != nil || v.Translation != nil || !ValidSHA256(v.Draft.BeforeDraftDigest) || v.Draft.Claims == nil || v.Draft.OmittedClaims == nil || !v.Draft.CoverageReviewed || !v.Draft.LimitsReviewed || !researchText(v.Draft.Reason, 8000, false) {
			return E("research_human_review_required", "请以当前完整原稿核对论断位置、未采用说明与全部限制")
		}
	case "translation.review":
		if v.Translation == nil || v.Claims != nil || v.Outline != nil || v.Draft != nil {
			return E("research_action_invalid", "转译核对不能混入其他操作")
		}
		if e := v.Translation.Validate(); e != nil {
			return e
		}

	default:
		return E("research_action_invalid", "未知资料写作动作")
	}
	return nil
}
func (v *ResearchMethodEditRequestV1) UnmarshalJSON(raw []byte) error {
	var k struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &k); e != nil {
		return e
	}
	keys := []string{"action", "kind"}
	switch k.Kind {
	case "claims.commit":
		keys = append(keys, "claims")
	case "outline.commit":
		keys = append(keys, "outline")
	case "draft.review":
		keys = append(keys, "draft")
	case "translation.review":
		keys = append(keys, "translation")
	default:
		return E("research_action_invalid", "未知资料写作动作")
	}
	type p ResearchMethodEditRequestV1
	if e := DecodeTextRevisionObjectStrict(raw, (*p)(v), keys, nil); e != nil {
		return e
	}
	return v.Validate()
}
func (v *ResearchMethodClaimsCommitV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimsCommitV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claims", "decisions", "confirmed"}, nil)
}
func (v *ResearchMethodClaimDecisionV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimDecisionV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claimId", "verdict", "reason"}, nil)
}
func (v *ResearchMethodOutlineCommitV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodOutlineCommitV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"outline", "confirmed", "reason"}, nil)
}
func (v *ResearchMethodDraftCommitV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodDraftCommitV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"beforeDraftDigest", "claims", "omittedClaims", "coverageReviewed", "limitsReviewed", "reason"}, nil)
}

type ResearchMethodWorkingStateV1 struct {
	SchemaVersion      int                                 `json:"schemaVersion"`
	Claims             []ResearchMethodClaimV1             `json:"claims"`
	ClaimReviews       []ResearchMethodClaimReviewV1       `json:"claimReviews"`
	Outline            *ResearchMethodOutlineV1            `json:"outline,omitempty"`
	OutlineReview      *ResearchMethodOutlineReviewV1      `json:"outlineReview,omitempty"`
	Draft              *ResearchMethodDraftV1              `json:"draft,omitempty"`
	DraftReview        *ResearchMethodDraftReviewV1        `json:"draftReview,omitempty"`
	Translations       []ResearchMethodTranslationV1       `json:"translations"`
	TranslationReviews []ResearchMethodTranslationReviewV1 `json:"translationReviews"`
}

func NewResearchMethodWorkingStateV1() ResearchMethodWorkingStateV1 {
	return ResearchMethodWorkingStateV1{SchemaVersion: 1, Claims: []ResearchMethodClaimV1{}, ClaimReviews: []ResearchMethodClaimReviewV1{}, Translations: []ResearchMethodTranslationV1{}, TranslationReviews: []ResearchMethodTranslationReviewV1{}}
}
func ResearchMethodWorkingStateDigestV1(v ResearchMethodWorkingStateV1) string {
	b, _ := json.Marshal(v)
	return ScriptHash(string(b))
}
func (v ResearchMethodWorkingStateV1) Validate(plan ResearchMethodInitialPlanV1) error {
	if v.SchemaVersion != 1 || v.Claims == nil || v.ClaimReviews == nil || v.Translations == nil || v.TranslationReviews == nil {
		return E("research_record_unverifiable", "原资料写作状态集合不完整")
	}
	if len(v.Claims) == 0 {
		if len(v.ClaimReviews) != 0 || v.Outline != nil || v.OutlineReview != nil || v.Draft != nil || v.DraftReview != nil || len(v.Translations) != 0 || len(v.TranslationReviews) != 0 {
			return E("research_record_unverifiable", "空论断不能具有已完成下游结果")
		}
		return nil
	}
	if _, e := CheckResearchMethodClaimsV1(v.Claims, v.ClaimReviews, plan.Sources, plan.Input.NoSources); e != nil {
		return e
	}
	if v.OutlineReview != nil {
		if v.Outline == nil {
			return E("research_record_unverifiable", "缺少被确认的大纲")
		}
		if e := ValidateResearchMethodOutlineV1(*v.Outline, v.Claims, v.ClaimReviews, plan.Sources, plan.Input); e != nil {
			return e
		}
		if e := v.OutlineReview.Validate(*v.Outline); e != nil {
			return e
		}
	}
	// Old saved drafts and mappings remain readable after an upstream edit, but
	// their reviews are cleared. They are not silently revalidated or rewritten.
	if v.DraftReview != nil {
		if v.Draft == nil || v.Outline == nil || v.OutlineReview == nil {
			return E("research_record_unverifiable", "正文确认缺少当前已确认上游")
		}
		if e := ValidateResearchMethodDraftV1(*v.Draft, *v.Outline, v.Claims, v.ClaimReviews, plan.Sources, plan.Input); e != nil {
			return e
		}
		check, e := CheckResearchMethodClaimsV1(v.Claims, v.ClaimReviews, plan.Sources, plan.Input.NoSources)
		if e != nil {
			return e
		}
		if e = v.DraftReview.Validate(*v.Draft, check); e != nil {
			return e
		}
	}
	return validateResearchTranslations(plan, v)
}

type ResearchMethodEditEffectV1 struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}
type ResearchMethodEditPlanV1 struct {
	SchemaVersion   int                          `json:"schemaVersion"`
	Request         ResearchMethodEditRequestV1  `json:"request"`
	BeforeDigest    string                       `json:"beforeDigest"`
	After           ResearchMethodWorkingStateV1 `json:"after"`
	AfterDigest     string                       `json:"afterDigest"`
	Stage           string                       `json:"stage"`
	LocalOperations int                          `json:"localOperations"`
	Effects         []ResearchMethodEditEffectV1 `json:"effects"`
	Digest          string                       `json:"digest"`
}

func CompileResearchMethodEditV1(actor string, plan ResearchMethodInitialPlanV1, before ResearchMethodWorkingStateV1, in ResearchMethodEditRequestV1) (ResearchMethodEditPlanV1, error) {
	out := ResearchMethodEditPlanV1{SchemaVersion: 1, Request: in, BeforeDigest: ResearchMethodWorkingStateDigestV1(before), LocalOperations: 1, Effects: []ResearchMethodEditEffectV1{}}
	if !ValidProjectRecipeID(actor) {
		return out, E("research_action_invalid", "人工核对身份无效")
	}
	if e := in.Validate(); e != nil {
		return out, e
	}
	actual, e := CompileResearchMethodInitialPlanV1(plan.Input, plan.Sources)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(actual, plan) || in.Action.SourcesDigest != plan.SourcesDigest {
		return out, E("research_source_changed", "原固定资料或计划已经变化")
	}
	if e = before.Validate(plan); e != nil {
		return out, e
	}
	// Clone before modifying. A preview cannot mutate an in-memory projection.
	raw, _ := json.Marshal(before)
	if e = json.Unmarshal(raw, &out.After); e != nil {
		return out, e
	}
	switch in.Kind {
	case "claims.commit":
		reviews := []ResearchMethodClaimReviewV1{}
		seen := map[string]bool{}
		decisions := map[string]ResearchMethodClaimDecisionV1{}
		for _, d := range in.Claims.Decisions {
			if seen[d.ClaimID] {
				return out, E("research_review_invalid", "同一论断不能重复决定")
			}
			seen[d.ClaimID] = true
			decisions[d.ClaimID] = d
		}
		for _, c := range in.Claims.Claims {
			d, ok := decisions[c.ID]
			if !ok {
				return out, E("research_review_invalid", "仍有论断没有人工决定")
			}
			r := ResearchMethodClaimReviewV1{ClaimID: c.ID, ClaimDigest: ResearchMethodClaimDigestV1(c), SourcesDigest: ResearchMethodClaimSourcesDigestV1(c, plan.Sources), Verdict: d.Verdict, Reason: d.Reason, ActorID: actor}
			if e = r.Validate(c, plan.Sources); e != nil {
				return out, e
			}
			reviews = append(reviews, r)
		}
		if _, e = CheckResearchMethodClaimsV1(in.Claims.Claims, reviews, plan.Sources, plan.Input.NoSources); e != nil {
			return out, e
		}
		out.After.Claims = in.Claims.Claims
		out.After.ClaimReviews = reviews
		out.After.OutlineReview = nil
		out.After.DraftReview = nil
		out.After.TranslationReviews = []ResearchMethodTranslationReviewV1{}
		out.Stage = "outline"
		if before.OutlineReview != nil {
			out.Effects = append(out.Effects, ResearchMethodEditEffectV1{"outline-review-expired", "论断或人工理由变更后，原大纲需要重新核对；原文字仍保留"})
		}
	case "outline.commit":
		v := in.Outline.Outline
		if e = ValidateResearchMethodOutlineV1(v, before.Claims, before.ClaimReviews, plan.Sources, plan.Input); e != nil {
			return out, e
		}
		r := ResearchMethodOutlineReviewV1{OutlineDigest: ResearchMethodOutlineDigestV1(v), ActorID: actor, Confirmed: true, Reason: in.Outline.Reason}
		if e = r.Validate(v); e != nil {
			return out, e
		}
		out.After.Outline = &v
		out.After.OutlineReview = &r
		out.After.DraftReview = nil
		out.After.TranslationReviews = []ResearchMethodTranslationReviewV1{}
		out.Stage = "draft"
	case "draft.review":
		v := in.Draft
		if before.Draft == nil || before.Outline == nil || before.OutlineReview == nil || v.BeforeDraftDigest != ResearchMethodDraftDigestV1(*before.Draft) {
			return out, E("research_draft_stale", "请先读取完整当前已保存稿和已确认大纲")
		}
		out.After.Draft.Claims = v.Claims
		out.After.Draft.OmittedClaims = v.OmittedClaims
		if e = ValidateResearchMethodDraftV1(*out.After.Draft, *before.Outline, before.Claims, before.ClaimReviews, plan.Sources, plan.Input); e != nil {
			return out, e
		}
		check, e := CheckResearchMethodClaimsV1(before.Claims, before.ClaimReviews, plan.Sources, plan.Input.NoSources)
		if e != nil {
			return out, e
		}
		r := ResearchMethodDraftReviewV1{DraftDigest: ResearchMethodDraftDigestV1(*out.After.Draft), ClaimsCheckDigest: check.Digest, ActorID: actor, CoverageReviewed: v.CoverageReviewed, LimitsReviewed: v.LimitsReviewed, Reason: v.Reason}
		if e = r.Validate(*out.After.Draft, check); e != nil {
			return out, e
		}
		out.After.DraftReview = &r
		out.After.TranslationReviews = []ResearchMethodTranslationReviewV1{}
		out.Stage = "check-translate"
	case "translation.review":
		if e = researchCommitTranslation(actor, plan, &out.After, *in.Translation); e != nil {
			return out, e
		}
		out.Stage = "check-translate"
	}
	if before.DraftReview != nil && in.Kind != "draft.review" && in.Kind != "translation.review" {
		out.Effects = append(out.Effects, ResearchMethodEditEffectV1{"draft-review-expired", "当前全文与转译核对已过期；不会改写已保存正文或删除旧版本"})
	}
	if e = out.After.Validate(plan); e != nil {
		return out, e
	}
	out.AfterDigest = ResearchMethodWorkingStateDigestV1(out.After)
	out.Digest = ""
	b, _ := json.Marshal(out)
	out.Digest = ScriptHash(string(b))
	return out, nil
}

type ResearchMethodBudgetUsageV1 struct {
	ProviderOperations   int `json:"providerOperations"`
	ReservedOutputTokens int `json:"reservedOutputTokens"`
	LocalOperations      int `json:"localOperations"`
	Redo                 int `json:"redo"`
}

func (u ResearchMethodBudgetUsageV1) Validate(b ResearchMethodBudgetV1) error {
	if u.ProviderOperations < 0 || u.ProviderOperations > b.MaxProviderOperations || u.ReservedOutputTokens < 0 || u.ReservedOutputTokens > b.MaxOutputTokens || u.LocalOperations < 0 || u.LocalOperations > b.MaxLocalOperations || u.Redo < 0 || u.Redo > b.MaxRedo {
		return E("research_budget_unverifiable", "原预算账本无法核对")
	}
	return nil
}
func ReserveResearchMethodBudgetV1(b ResearchMethodBudgetV1, u ResearchMethodBudgetUsageV1, provider, tokens, local, redo int) (ResearchMethodBudgetUsageV1, error) {
	if e := b.Validate(); e != nil {
		return u, e
	}
	if e := u.Validate(b); e != nil {
		return u, e
	}
	if provider < 0 || tokens < 0 || local < 0 || redo < 0 {
		return u, E("research_budget_invalid", "不能退还或缩减已用预算")
	}
	n := ResearchMethodBudgetUsageV1{u.ProviderOperations + provider, u.ReservedOutputTokens + tokens, u.LocalOperations + local, u.Redo + redo}
	if e := n.Validate(b); e != nil {
		return u, E("research_budget_exhausted", "本次原预算不足；未改变候选、修订或已用额度，请保留原请求核对")
	}
	return n, nil
}
