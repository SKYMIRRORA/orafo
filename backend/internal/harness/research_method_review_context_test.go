package harness

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestResearchMethodReviewContextReadOnlyDigestsAndStaleReview(t *testing.T) {
	scope := SkillInvocationScopeV1{WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), ActorID: domain.ID()}
	r := data.ResearchMethodRecordV1{InvocationID: domain.ID(), Revision: 1, Working: domain.NewResearchMethodWorkingStateV1()}
	r.CurrentPlan.Input.NoSources = true
	r.CurrentPlan.Sources = []domain.ResearchMethodSourceSnapshotV1{}
	r.CurrentPlan.SourcesDigest = domain.ResearchMethodSourcesDigestV1(r.CurrentPlan.Sources)
	r.WorkingDigest = domain.ResearchMethodWorkingStateDigestV1(r.Working)
	blank := researchReviewContext(scope, r)
	if blank.ClaimsState != "absent" || blank.ClaimsCheck != nil || blank.DraftDigest != "" || blank.OutlineDigest != "" || len(blank.TranslationDigests) != 0 {
		t.Fatal("empty objects implied review", blank)
	}
	c := domain.ResearchMethodClaimV1{ID: domain.ID(), Kind: "opinion", Text: "保留作者观点<边界>😀", Evidence: []domain.ResearchMethodClaimEvidenceV1{}}
	r.Working.Claims = []domain.ResearchMethodClaimV1{c}
	r.Working.ClaimReviews = []domain.ResearchMethodClaimReviewV1{{ClaimID: c.ID, ClaimDigest: domain.ResearchMethodClaimDigestV1(c), SourcesDigest: r.CurrentPlan.SourcesDigest, Verdict: "opinion-reviewed", Reason: "明确为作者观点，不冒充事实核真", ActorID: scope.ActorID}}
	r.Revision++
	r.WorkingDigest = domain.ResearchMethodWorkingStateDigestV1(r.Working)
	before, _ := json.Marshal(r)
	current := researchReviewContext(scope, r)
	want, e := domain.CheckResearchMethodClaimsV1(r.Working.Claims, r.Working.ClaimReviews, r.CurrentPlan.Sources, true)
	if e != nil || current.Scope != scope || current.InvocationID != r.InvocationID || current.Revision != r.Revision || current.SourcesDigest != r.CurrentPlan.SourcesDigest || current.WorkingDigest != r.WorkingDigest || !reflect.DeepEqual(current.ClaimsCheck, &want) {
		t.Fatal(e, current)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("read context changed original working or review")
	}
	r.Working.Claims[0].Text += " 作者再次修改"
	r.Revision++
	r.WorkingDigest = domain.ResearchMethodWorkingStateDigestV1(r.Working)
	stale := researchReviewContext(scope, r)
	if stale.ClaimsState != "invalidated" || stale.ClaimsCheck != nil || stale.Revision == current.Revision || stale.WorkingDigest == current.WorkingDigest {
		t.Fatal("stale review became current", stale)
	}
}
