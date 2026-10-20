package domain

import "testing"

func researchDocumentFixture(t *testing.T) (ResearchMethodDraftV1, ResearchMethodOutlineV1, []ResearchMethodClaimV1, []ResearchMethodClaimReviewV1, []ResearchMethodSourceSnapshotV1, ResearchMethodInputV1) {
	t.Helper()
	c, s := researchClaimFixture(t)
	reviews := []ResearchMethodClaimReviewV1{researchReview(c, s, "source-supported")}
	claims := []ResearchMethodClaimV1{c}
	check, e := CheckResearchMethodClaimsV1(claims, reviews, s, false)
	if e != nil {
		t.Fatal(e)
	}
	in := researchInputFixture(s)
	o := ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "实验记录的边界", Sections: []ResearchMethodOutlineSectionV1{{ID: "26bb3df4-9a3a-42f5-9c01-b808e5066959", Title: "观察", Purpose: "说明记录中实际看到了什么", ClaimIDs: []string{c.ID}}}, OmittedClaims: []ResearchMethodClaimOmissionV1{}}
	block := ScriptBlock{ID: "b9868f73-af94-4dfb-80c0-5555cd45d2cb", Kind: "raw", Text: "😀仅是原始观察记录，不能据此推断所有人。", ContentRevision: 1}
	doc := ScriptDocument{SchemaVersion: 1, Blocks: []ScriptBlock{block}, Scenes: []ScriptScene{}, Requirements: []ScriptRequirement{}, Links: []ScriptLink{}, Confirmations: []ScriptConfirmation{}, Proposals: []ScriptProposal{}}
	pin := ResearchMethodTextPinV1{ScriptID: "9c74b154-917a-40e9-89e1-0d6baf021ed4", BranchID: "bdd815a0-09a8-4391-9829-f478d9508c7f", Revision: 4, Document: doc, SHA256: ResearchMethodDocumentSHA256V1(doc)}
	a := ScriptAnchor{SourceScriptID: pin.ScriptID, SourceBranchID: pin.BranchID, BlockSHA256: ScriptHash(block.Text), BlockID: block.ID, BlockContentRevision: 1, ScriptRevision: 4, Start: 0, End: 1, OffsetUnit: "unicode_scalar", Quote: "😀", SHA256: ScriptHash("😀")}
	d := ResearchMethodDraftV1{SchemaVersion: 1, OutlineDigest: ResearchMethodOutlineDigestV1(o), Text: pin, Sections: []ResearchMethodSectionBlocksV1{{SectionID: o.Sections[0].ID, BlockIDs: []string{block.ID}}}, Claims: []ResearchMethodClaimPlacementV1{{ClaimID: c.ID, Anchor: a}}, OmittedClaims: []ResearchMethodClaimOmissionV1{}}
	return d, o, claims, reviews, s, in
}
func TestResearchMethodDocumentActualUnicodeTextAndHumanGate(t *testing.T) {
	d, o, c, r, s, in := researchDocumentFixture(t)
	if e := ValidateResearchMethodDraftV1(d, o, c, r, s, in); e != nil {
		t.Fatal(e)
	}
	check, _ := CheckResearchMethodClaimsV1(c, r, s, false)
	review := ResearchMethodDraftReviewV1{DraftDigest: ResearchMethodDraftDigestV1(d), ClaimsCheckDigest: check.Digest, ActorID: r[0].ActorID, CoverageReviewed: true, LimitsReviewed: true, Reason: "逐段阅读了原文、引文、名字与限制说明。"}
	if e := review.Validate(d, check); e != nil {
		t.Fatal(e)
	}
	review.CoverageReviewed = false
	if review.Validate(d, check) == nil {
		t.Fatal("empty full-text confirmation")
	}
	review.CoverageReviewed = true
	d.Text.Document.Blocks[0].Text += "额外未经支持的结论"
	d.Text.SHA256 = ResearchMethodDocumentSHA256V1(d.Text.Document)
	if review.Validate(d, check) == nil {
		t.Fatal("changed document preserved confirmation")
	}
	if ValidateResearchMethodDraftV1(d, o, c, r, s, in) == nil {
		t.Fatal("changed block kept old exact quote proof")
	}
}
func TestResearchMethodDocumentRejectsCrossScopeDroppedBlocksAndOmissions(t *testing.T) {
	for _, kind := range []string{"branch", "revision", "utf16", "drop-claim", "drop-block", "duplicate-omit"} {
		t.Run(kind, func(t *testing.T) {
			d, o, c, r, s, in := researchDocumentFixture(t)
			switch kind {
			case "branch":
				d.Claims[0].Anchor.SourceBranchID = "dc9d933e-a82c-49e5-815b-78a6553b32cc"
			case "revision":
				d.Text.Revision++
			case "utf16":
				d.Claims[0].Anchor.End = 2
			case "drop-claim":
				d.Claims = []ResearchMethodClaimPlacementV1{}
			case "drop-block":
				d.Text.Document.Blocks = append(d.Text.Document.Blocks, ScriptBlock{ID: "dcecd6b4-4720-4d53-9a26-a080e59ca26a", Kind: "raw", Text: "未映射的段落", ContentRevision: 1})
				d.Text.SHA256 = ResearchMethodDocumentSHA256V1(d.Text.Document)
			case "duplicate-omit":
				d.OmittedClaims = []ResearchMethodClaimOmissionV1{{ClaimID: c[0].ID, Reason: "不能既使用又省略"}}
			}
			if ValidateResearchMethodDraftV1(d, o, c, r, s, in) == nil {
				t.Fatal("accepted invalid document")
			}
		})
	}
}
func TestResearchMethodDocumentReviewReasonChangeInvalidatesOutline(t *testing.T) {
	d, o, c, r, s, in := researchDocumentFixture(t)
	before, _ := CheckResearchMethodClaimsV1(c, r, s, false)
	r[0].Reason = "重新阅读后改变了审核说明，即使同为支持也必须留下新版本。"
	after, e := CheckResearchMethodClaimsV1(c, r, s, false)
	if e != nil || before.Digest == after.Digest || before.ReviewDigests[c[0].ID] == after.ReviewDigests[c[0].ID] {
		t.Fatal(before, after, e)
	}
	if ValidateResearchMethodOutlineV1(o, c, r, s, in) == nil || ValidateResearchMethodDraftV1(d, o, c, r, s, in) == nil {
		t.Fatal("old outline survived changed review")
	}
}
func TestResearchMethodDocumentUnverifiedRemainsExplicitDraft(t *testing.T) {
	d, o, c, _, s, in := researchDocumentFixture(t)
	r := []ResearchMethodClaimReviewV1{researchReview(c[0], s, "unverified")}
	check, e := CheckResearchMethodClaimsV1(c, r, s, false)
	if e != nil || !check.ResearchDraftOnly {
		t.Fatal(check, e)
	}
	o.ClaimsCheckDigest = check.Digest
	d.OutlineDigest = ResearchMethodOutlineDigestV1(o)
	if e = ValidateResearchMethodDraftV1(d, o, c, r, s, in); e != nil {
		t.Fatal(e)
	}
	if len(check.Unverified) != 1 || len(check.NeedsReview) != 0 {
		t.Fatal("unverified was removed or human gate bypassed", check)
	}
}
