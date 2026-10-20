package domain

import (
	"encoding/json"
	"testing"
)

func researchClaimFixture(t *testing.T) (ResearchMethodClaimV1, []ResearchMethodSourceSnapshotV1) {
	t.Helper()
	r := researchSourceFixture()
	s, e := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	c := ResearchMethodClaimV1{ID: "8a6d83c1-8334-4250-94f1-5b3534ae2d6b", Kind: "fact", Text: "原记录保留一个emoji作为符号", Qualification: "仅说明这份记录", Evidence: []ResearchMethodClaimEvidenceV1{{Relation: "supports", Anchor: ResearchMethodEvidenceAnchorV1{SourceID: r.SourceID, SourceDigest: s.Digest, Start: 1, End: 2, OffsetUnit: "unicode_scalar", Quote: "😀", SHA256: ScriptHash("😀")}}}}
	return c, []ResearchMethodSourceSnapshotV1{s}
}
func researchReview(c ResearchMethodClaimV1, s []ResearchMethodSourceSnapshotV1, verdict string) ResearchMethodClaimReviewV1 {
	return ResearchMethodClaimReviewV1{ClaimID: c.ID, ClaimDigest: ResearchMethodClaimDigestV1(c), SourcesDigest: ResearchMethodClaimSourcesDigestV1(c, s), Verdict: verdict, Reason: "已阅读当前引文及其限定范围，仅确认原文支持，不自动核真外部事实。", ActorID: "7a368558-d0ce-4c74-a4ee-155a690c11e8"}
}
func TestResearchMethodClaimHumanGateAndChangedText(t *testing.T) {
	c, s := researchClaimFixture(t)
	out, e := CheckResearchMethodClaimsV1([]ResearchMethodClaimV1{c}, nil, s, false)
	if e != nil || len(out.NeedsReview) != 1 || !out.ResearchDraftOnly {
		t.Fatal(out, e)
	}
	review := researchReview(c, s, "source-supported")
	out, e = CheckResearchMethodClaimsV1([]ResearchMethodClaimV1{c}, []ResearchMethodClaimReviewV1{review}, s, false)
	if e != nil || len(out.Reviewed) != 1 || out.ResearchDraftOnly {
		t.Fatal(out, e)
	}
	c.Text += "并且适用于所有资料"
	if review.Validate(c, s) == nil {
		t.Fatal("changed meaning kept approval")
	}
}
func TestResearchMethodClaimNoEvidenceRemainsUnverified(t *testing.T) {
	c, _ := researchClaimFixture(t)
	c.Evidence = []ResearchMethodClaimEvidenceV1{}
	r := researchReview(c, nil, "source-supported")
	if r.Validate(c, nil) == nil {
		t.Fatal("unsupported became checked fact")
	}
	r = researchReview(c, nil, "unverified")
	out, e := CheckResearchMethodClaimsV1([]ResearchMethodClaimV1{c}, []ResearchMethodClaimReviewV1{r}, nil, true)
	if e != nil || !out.ResearchDraftOnly || len(out.Unverified) != 1 {
		t.Fatal(out, e)
	}
	if _, e = CheckResearchMethodClaimsV1(nil, nil, nil, true); e == nil {
		t.Fatal("empty checker passed")
	}
}
func TestResearchMethodClaimConflictingAndInference(t *testing.T) {
	c, s := researchClaimFixture(t)
	r2 := researchSourceFixture()
	r2.SourceID = "d8d366fb-0e7e-49b8-96e1-b9e711bbca20"
	r2.Provided.Text = "相反的原文"
	s2, e := CompileResearchMethodSourceV1(r2, []byte(r2.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	s = append(s, s2)
	c.Evidence = append(c.Evidence, ResearchMethodClaimEvidenceV1{Relation: "contradicts", Anchor: ResearchMethodEvidenceAnchorV1{SourceID: r2.SourceID, SourceDigest: s2.Digest, Start: 0, End: 5, OffsetUnit: "unicode_scalar", Quote: r2.Provided.Text, SHA256: ScriptHash(r2.Provided.Text)}})
	if e = researchReview(c, s, "source-supported").Validate(c, s); e == nil {
		t.Fatal("contradiction ignored")
	}
	out, e := CheckResearchMethodClaimsV1([]ResearchMethodClaimV1{c}, []ResearchMethodClaimReviewV1{researchReview(c, s, "conflicted")}, s, false)
	if e != nil || len(out.Conflicted) != 1 || !out.ResearchDraftOnly {
		t.Fatal(out, e)
	}
	c.Kind = "inference"
	if researchReview(c, s, "inference-reviewed").Validate(c, s) == nil {
		t.Fatal("inference hid conflict")
	}
	c.Evidence = c.Evidence[:1]
	if e = researchReview(c, s, "inference-reviewed").Validate(c, s); e != nil {
		t.Fatal(e)
	}
	c.Qualification = ""
	if c.Validate(s) == nil {
		t.Fatal("inference lacked limit")
	}
}
func TestResearchMethodClaimStrictProposalCannotApproveItself(t *testing.T) {
	c, s := researchClaimFixture(t)
	raw, _ := json.Marshal(c)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	fields["review"] = json.RawMessage(`{"verdict":"source-supported"}`)
	raw, _ = json.Marshal(fields)
	var v ResearchMethodClaimV1
	if json.Unmarshal(raw, &v) == nil {
		t.Fatal("model approved itself")
	}
	c.Evidence = append(c.Evidence, c.Evidence[0])
	if c.Validate(s) == nil {
		t.Fatal("duplicated quote counts twice")
	}
}

func TestResearchMethodClaimUnrelatedSourceDoesNotInvalidateReview(t *testing.T) {
	c, s := researchClaimFixture(t)
	review := researchReview(c, s, "source-supported")
	r := researchSourceFixture()
	r.SourceID = "c63efcce-10dd-4d8d-ab2f-f451abf35d1c"
	r.Provided.Text = "未被本论断引用的另一份原件。"
	other, e := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	s = append(s, other)
	if e = review.Validate(c, s); e != nil {
		t.Fatal("unrelated material invalidated this exact review", e)
	}
	r.Provided.Text += "仅此处改字。"
	s[1], e = CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	if e = review.Validate(c, s); e != nil {
		t.Fatal("unrelated edit invalidated review", e)
	}
}
