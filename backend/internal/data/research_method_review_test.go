package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func researchReviewRequest(t *testing.T, r ResearchMethodRecordV1, pr domain.Project) domain.ResearchMethodEditRequestV1 {
	t.Helper()
	d := r.Working.Draft
	if d == nil {
		t.Fatal("missing real saved draft")
	}
	b := d.Text.Document.Blocks[0]
	a := domain.ScriptAnchor{SourceScriptID: d.Text.ScriptID, SourceBranchID: pr.BranchID, ScriptRevision: d.Text.Revision, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
	return domain.ResearchMethodEditRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: r.InvocationID, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, Kind: "draft.review", Draft: &domain.ResearchMethodDraftCommitV1{BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*d), Claims: []domain.ResearchMethodClaimPlacementV1{{ClaimID: r.Working.Claims[0].ID, Anchor: a}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}, CoverageReviewed: true, LimitsReviewed: true, Reason: "已逐字核对原文、未核验声明和资料不足；确认不表示事实自动核真"}}
}
func TestResearchMethodDraftReviewPGCurrentFullBytesAndSubsequentEditExpires(t *testing.T) {
	s, p, pr, id, _, original, _ := researchSavedTextFixture(t)
	ctx := context.Background()
	r := researchReadRecord(t, s, p, pr, id)
	if r.Working.DraftReview != nil {
		t.Fatal("save implicitly approved")
	}
	in := researchReviewRequest(t, r, pr)
	in.Draft.CoverageReviewed = false
	if _, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in); e == nil {
		t.Fatal("unchecked full review accepted")
	}
	in.Draft.CoverageReviewed = true
	before := researchBusiness(t, s)
	preview, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("review preview wrote")
	}
	applied, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, preview)
	if e != nil || applied.State != "applied" {
		t.Fatal(e, applied)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if r.Working.DraftReview == nil || r.Working.DraftReview.ActorID != p.UserID || r.Stage != "check-translate" || !reflect.DeepEqual(r.Working.Draft.Text, original.Section.After.Text) {
		t.Fatal("review rewrote actual text or missed pin", r)
	}
	next := original.Section.Request
	next.Action.MessageID = domain.ID()
	next.Action.ExpectedRevision = r.Revision
	next.BeforeDraftDigest = domain.ResearchMethodDraftDigestV1(*r.Working.Draft)
	next.Paragraphs[0].Text += " 作者明确增加一条仍待核验的观察。"
	textPlan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, next)
	if e != nil {
		t.Fatal(e)
	}
	saved, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, textPlan, nil)
	if e != nil || saved.State != "applied" {
		t.Fatal(e, saved)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if r.Working.DraftReview != nil || len(r.Working.Draft.Claims) != 0 || len(textPlan.Section.ExpiredClaimIDs) != 1 {
		t.Fatal("old full review/anchor survived body edit", r)
	}
	old, e := s.ResearchMethodEditReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(old, applied) {
		t.Fatal("historical review receipt changed", e)
	}
	// The old reviewed plan is a historical result, not renewed approval.
	old, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, preview)
	if e != nil || !reflect.DeepEqual(old, applied) || researchReadRecord(t, s, p, pr, id).Working.DraftReview != nil {
		t.Fatal("review replay approved changed text", e)
	}
}
func TestResearchMethodDraftReviewPGExternalScriptRevisionCannotBeApproved(t *testing.T) {
	s, p, pr, id, _, original, _ := researchSavedTextFixture(t)
	ctx := context.Background()
	r := researchReadRecord(t, s, p, pr, id)
	in := researchReviewRequest(t, r, pr)
	plan, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	doc := r.Working.Draft.Text.Document
	doc.Blocks = append([]domain.ScriptBlock{}, doc.Blocks...)
	doc.Blocks[0].Text = "原文稿编辑器已作独立修改😀。"
	cmd := envelope(p, pr, "script.save", domain.Row{"id": original.Section.ScriptID, "blocks": doc.Blocks, "scenes": doc.Scenes}, []string{original.Section.EntityID}, map[string]int64{original.Section.ScriptID: 1, original.Section.EntityID: 2})
	if _, e = executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	rejected, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, plan)
	if e != nil || rejected.State != "rejected" || rejected.Code != "research_draft_stale" {
		t.Fatal("approved old cached document", e, rejected)
	}
	got := researchReadRecord(t, s, p, pr, id)
	if got.WorkingDigest != r.WorkingDigest || got.UsedBudget != r.UsedBudget || got.Revision != r.Revision || got.Working.DraftReview != nil {
		t.Fatal("external change silently imported")
	}
}
func TestResearchMethodTextPGStaleOutlineAndOriginalIDStayRejected(t *testing.T) {
	s, p, pr, id, in := researchTextFixture(t)
	ctx := context.Background()
	plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	r := researchReadRecord(t, s, p, pr, id)
	edit := researchClaimsRequest(id, pr.BranchID, r.CurrentPlan)
	edit.Action.ExpectedRevision = r.Revision
	preview, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, edit)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, preview); e != nil {
		t.Fatal(e)
	}
	before := researchReadRecord(t, s, p, pr, id)
	rejected, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, nil)
	if e != nil || rejected.State != "rejected" || rejected.Code != "research_action_changed" {
		t.Fatal("stale outline wrote draft", e, rejected)
	}
	got := researchReadRecord(t, s, p, pr, id)
	if got.Working.Draft != nil || got.WorkingDigest != before.WorkingDigest || got.UsedBudget != before.UsedBudget {
		t.Fatal("stale save changed current state")
	}
	again, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(rejected, again) {
		t.Fatal("stale old ID re-used", e)
	}
}
