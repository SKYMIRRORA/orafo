package domain

import (
	"reflect"
	"testing"
)

func researchSectionFixture(t *testing.T) (ResearchMethodInitialPlanV1, ResearchMethodWorkingStateV1, ResearchMethodSectionRequestV1) {
	t.Helper()
	d, o, c, r, s, in := researchDocumentFixture(t)
	plan, e := CompileResearchMethodInitialPlanV1(in, s)
	if e != nil {
		t.Fatal(e)
	}
	state := NewResearchMethodWorkingStateV1()
	state.Claims = c
	state.ClaimReviews = r
	state.Outline = &o
	state.OutlineReview = &ResearchMethodOutlineReviewV1{OutlineDigest: ResearchMethodOutlineDigestV1(o), ActorID: r[0].ActorID, Confirmed: true, Reason: "已核对大纲"}
	return plan, state, ResearchMethodSectionRequestV1{Action: ResearchMethodActionV1{SchemaVersion: 1, InvocationID: ID(), MessageID: ID(), BranchID: d.Text.BranchID, ExpectedRevision: 3, SourcesDigest: plan.SourcesDigest}, SectionID: o.Sections[0].ID, Paragraphs: []ResearchMethodParagraphV1{{ID: ID(), Text: "第一段😀原始 UUID 8b128140-f789-4f13-b5f1-b2c27da6eb90 与 {{text}} 原字保留。"}}, Confirmed: true, Reason: "保存当前人工核对的章节"}
}
func TestResearchMethodSectionPreservesOtherParagraphsAndExactUnicode(t *testing.T) {
	p, s, r := researchSectionFixture(t)
	s.Outline.Sections = append(s.Outline.Sections, ResearchMethodOutlineSectionV1{ID: ID(), Title: "保留部分", Purpose: "不修改其他段落", ClaimIDs: []string{}})
	s.OutlineReview.OutlineDigest = ResearchMethodOutlineDigestV1(*s.Outline)
	first, e := CompileResearchMethodSectionV1(p, s, r)
	if e != nil {
		t.Fatal(e)
	}
	if !first.Create || first.After.Text.Document.Blocks[0].Text != r.Paragraphs[0].Text || len(first.RemainingSectionIDs) != 1 {
		t.Fatal(first)
	}
	s.Draft = &first.After
	r.Action.MessageID = ID()
	r.Action.ExpectedRevision++
	r.BeforeDraftDigest = first.AfterDigest
	r.SectionID = s.Outline.Sections[1].ID
	r.Paragraphs = []ResearchMethodParagraphV1{{ID: ID(), Text: "此段保存后不可被其他章节覆盖"}}
	second, e := CompileResearchMethodSectionV1(p, s, r)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(first.After.Text.Document.Blocks[0], second.After.Text.Document.Blocks[0]) {
		t.Fatal("changed unrelated paragraph")
	}
	s.Draft = &second.After
	oldOther := second.After.Text.Document.Blocks[1]
	r.Action.MessageID = ID()
	r.BeforeDraftDigest = second.AfterDigest
	r.SectionID = s.Outline.Sections[0].ID
	r.Paragraphs = []ResearchMethodParagraphV1{{ID: first.After.Text.Document.Blocks[0].ID, Text: "第一段的明确新修订"}}
	third, e := CompileResearchMethodSectionV1(p, s, r)
	if e != nil || !reflect.DeepEqual(oldOther, third.After.Text.Document.Blocks[1]) {
		t.Fatal("scope leaked", e)
	}
	if first.After.Text.Document.Blocks[0].Text == third.After.Text.Document.Blocks[0].Text {
		t.Fatal("no new change")
	}
}
func TestResearchMethodSectionForbidsOldOutlineAndProtectedTextLoss(t *testing.T) {
	p, s, r := researchSectionFixture(t)
	p.Input.ProtectedText = r.Paragraphs[0].Text
	p, _ = CompileResearchMethodInitialPlanV1(p.Input, p.Sources)
	r.Action.SourcesDigest = p.SourcesDigest
	first, e := CompileResearchMethodSectionV1(p, s, r)
	if e != nil {
		t.Fatal(e)
	}
	s.Draft = &first.After
	r.BeforeDraftDigest = first.AfterDigest
	r.Paragraphs[0].Text = "误删保护原句"
	if _, e = CompileResearchMethodSectionV1(p, s, r); e == nil {
		t.Fatal("protected text lost")
	}
	r.Paragraphs[0].Text = first.After.Text.Document.Blocks[0].Text + "补充"
	s.Outline.Sections[0].Title = "新大纲"
	s.OutlineReview.OutlineDigest = ResearchMethodOutlineDigestV1(*s.Outline)
	if _, e = CompileResearchMethodSectionV1(p, s, r); e == nil {
		t.Fatal("silently mapped old draft to new outline")
	}
}
