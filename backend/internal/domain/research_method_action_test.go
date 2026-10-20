package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func researchActionFixture(t *testing.T) (ResearchMethodInitialPlanV1, ResearchMethodEditRequestV1) {
	t.Helper()
	c, s := researchClaimFixture(t)
	plan, e := CompileResearchMethodInitialPlanV1(researchInputFixture(s), s)
	if e != nil {
		t.Fatal(e)
	}
	r := researchReview(c, s, "source-supported")
	return plan, ResearchMethodEditRequestV1{Action: ResearchMethodActionV1{SchemaVersion: 1, InvocationID: ID(), MessageID: ID(), BranchID: ID(), ExpectedRevision: 1, SourcesDigest: plan.SourcesDigest}, Kind: "claims.commit", Claims: &ResearchMethodClaimsCommitV1{Claims: []ResearchMethodClaimV1{c}, Decisions: []ResearchMethodClaimDecisionV1{{ClaimID: c.ID, Verdict: r.Verdict, Reason: r.Reason}}, Confirmed: true}}
}
func TestResearchMethodEditExplicitHumanDecisionAndNoPreviewMutation(t *testing.T) {
	p, r := researchActionFixture(t)
	before := NewResearchMethodWorkingStateV1()
	raw, _ := json.Marshal(before)
	actor := ID()
	out, e := CompileResearchMethodEditV1(actor, p, before, r)
	if e != nil {
		t.Fatal(e)
	}
	if len(out.After.ClaimReviews) != 1 || out.After.ClaimReviews[0].ActorID != actor || out.Stage != "outline" || out.LocalOperations != 1 || !reflect.DeepEqual(before, NewResearchMethodWorkingStateV1()) {
		t.Fatal(out)
	}
	after, _ := json.Marshal(before)
	if string(raw) != string(after) {
		t.Fatal("preview mutated original")
	}
	r.Claims.Confirmed = false
	if _, e = CompileResearchMethodEditV1(actor, p, before, r); e == nil {
		t.Fatal("implicit confirmation")
	}
}
func TestResearchMethodEditStrictWireCannotInjectReviewAuthority(t *testing.T) {
	_, r := researchActionFixture(t)
	b, _ := json.Marshal(r)
	for _, bad := range []string{strings.Replace(string(b), `"confirmed":true`, `"confirmed":true,"actorId":"`+ID()+`"`, 1), strings.Replace(string(b), `"claims":{`, `"outline":null,"claims":{`, 1), strings.Replace(string(b), `"decisions":[`, `"decisions":null,"other":[`, 1)} {
		var v ResearchMethodEditRequestV1
		if json.Unmarshal([]byte(bad), &v) == nil {
			t.Fatal("accepted extra/null", bad)
		}
	}
}
func TestResearchMethodEditRecheckInvalidatesProofButPreservesDraftBytes(t *testing.T) {
	d, o, c, reviews, s, in := researchDocumentFixture(t)
	p, _ := CompileResearchMethodInitialPlanV1(in, s)
	check, _ := CheckResearchMethodClaimsV1(c, reviews, s, false)
	before := NewResearchMethodWorkingStateV1()
	before.Claims = c
	before.ClaimReviews = reviews
	before.Outline = &o
	before.OutlineReview = &ResearchMethodOutlineReviewV1{OutlineDigest: ResearchMethodOutlineDigestV1(o), ActorID: reviews[0].ActorID, Confirmed: true, Reason: "明确核对大纲"}
	before.Draft = &d
	before.DraftReview = &ResearchMethodDraftReviewV1{DraftDigest: ResearchMethodDraftDigestV1(d), ClaimsCheckDigest: check.Digest, ActorID: reviews[0].ActorID, CoverageReviewed: true, LimitsReviewed: true, Reason: "逐字核对稿件"}
	r := ResearchMethodEditRequestV1{Action: ResearchMethodActionV1{SchemaVersion: 1, InvocationID: ID(), MessageID: ID(), BranchID: d.Text.BranchID, ExpectedRevision: 4, SourcesDigest: p.SourcesDigest}, Kind: "claims.commit", Claims: &ResearchMethodClaimsCommitV1{Claims: c, Decisions: []ResearchMethodClaimDecisionV1{{ClaimID: c[0].ID, Verdict: reviews[0].Verdict, Reason: "此次重新核对来源并保留新的限定理由"}}, Confirmed: true}}
	out, e := CompileResearchMethodEditV1(reviews[0].ActorID, p, before, r)
	if e != nil {
		t.Fatal(e)
	}
	if out.After.DraftReview != nil || out.After.OutlineReview != nil || !reflect.DeepEqual(out.After.Draft, before.Draft) || len(out.Effects) != 2 {
		t.Fatal(out)
	}
	if before.DraftReview == nil {
		t.Fatal("mutated prior review")
	}
}
