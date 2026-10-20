package harness

import (
	"orafo/internal/data"
	"orafo/internal/domain"
)

// ResearchMethodReviewContextV1 is computed from the same read-only snapshot as
// Record. Digests identify original content; their presence is not approval.
// The optional objects are absent until their real source object exists. An
// invalidated claim set remains readable without inventing a current check.
type ResearchMethodReviewContextV1 struct {
	SchemaVersion      int                                 `json:"schemaVersion"`
	Scope              SkillInvocationScopeV1              `json:"scope"`
	InvocationID       string                              `json:"invocationId"`
	Revision           int64                               `json:"revision"`
	SourcesDigest      string                              `json:"sourcesDigest"`
	WorkingDigest      string                              `json:"workingDigest"`
	ClaimsState        string                              `json:"claimsState"`
	ClaimsReason       string                              `json:"claimsReason"`
	ClaimsCheck        *domain.ResearchMethodClaimsCheckV1 `json:"claimsCheck,omitempty"`
	OutlineDigest      string                              `json:"outlineDigest,omitempty"`
	DraftDigest        string                              `json:"draftDigest,omitempty"`
	TranslationDigests map[string]string                   `json:"translationDigests"`
}

func researchReviewContext(scope SkillInvocationScopeV1, record data.ResearchMethodRecordV1) ResearchMethodReviewContextV1 {
	w := record.Working
	out := ResearchMethodReviewContextV1{SchemaVersion: 1, Scope: scope, InvocationID: record.InvocationID, Revision: record.Revision, SourcesDigest: record.CurrentPlan.SourcesDigest, WorkingDigest: record.WorkingDigest, ClaimsState: "absent", ClaimsReason: "尚未登记论断；没有计算或保存人工核对", TranslationDigests: map[string]string{}}
	if len(w.Claims) > 0 {
		checked, e := domain.CheckResearchMethodClaimsV1(w.Claims, w.ClaimReviews, record.CurrentPlan.Sources, record.CurrentPlan.Input.NoSources)
		if e == nil {
			out.ClaimsState, out.ClaimsReason, out.ClaimsCheck = "current", "当前固定原文与已保存人工核对的只读汇总，不代表自动核真", &checked
		} else {
			out.ClaimsState, out.ClaimsReason = "invalidated", "论断或人工核对不再匹配当前固定来源，请明确重新核对；原记录仍保留"
		}
	}
	if w.Outline != nil {
		out.OutlineDigest = domain.ResearchMethodOutlineDigestV1(*w.Outline)
	}
	if w.Draft != nil {
		out.DraftDigest = domain.ResearchMethodDraftDigestV1(*w.Draft)
	}
	for _, v := range w.Translations {
		out.TranslationDigests[v.Kind] = domain.ResearchMethodTranslationDigestV1(v)
	}
	return out
}
