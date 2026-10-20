package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func researchTranslationTextFixture(t *testing.T, options ...func(*domain.ResearchMethodInputV1)) (*Store, Principal, domain.Project, string, domain.ResearchMethodTranslationRequestV1) {
	t.Helper()
	ctx := context.Background()
	s, p, pr, id, in := researchTextFixture(t, func(v *domain.ResearchMethodInputV1) {
		v.Deliverables = domain.ResearchMethodDeliverablesV1{SpokenScript: true, ShotScript: true}
		v.MaxShots = 3
		v.Budget.MaxLocalOperations = 40
		for _, opt := range options {
			opt(v)
		}
	})
	pv, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, pv, researchTextLeases(t, s, p, pr, pv)); e != nil || r.State != "applied" {
		t.Fatal(e, r)
	}
	r := researchReadRecord(t, s, p, pr, id)
	d := r.Working.Draft
	review := domain.ResearchMethodEditRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, Kind: "draft.review", Draft: &domain.ResearchMethodDraftCommitV1{BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*d), Claims: []domain.ResearchMethodClaimPlacementV1{}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{{ClaimID: r.Working.Claims[0].ID, Reason: "无原始记录，全文保留未知而没有转述这个具体事实"}}, CoverageReviewed: true, LimitsReviewed: true, Reason: "已逐段核对保存的完整原文字节"}}
	reviewPlan, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, review)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, reviewPlan); e != nil {
		t.Fatal(e)
	}
	r = researchReadRecord(t, s, p, pr, id)
	in2 := domain.ResearchMethodTranslationRequestV1{Action: review.Action, Kind: "spoken-script", SourceDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "口播😀我们只知道这一次观察，其他情况待核验。UUID 8b128140-f789-4f13-b5f1-b2c27da6eb90 保留原字。"}}, Confirmed: true, Reason: "保存独立口播稿，不自动确认含义"}
	in2.Action.MessageID = domain.ID()
	in2.Action.ExpectedRevision = r.Revision
	in2.Mappings = []domain.ResearchMethodTranslationMapRequestV1{{SourceBlockID: r.Working.Draft.Text.Document.Blocks[0].ID, TargetBlockIDs: []string{in2.Paragraphs[0].ID}, Reason: "将同一未知写成可说出的口语"}}
	return s, p, pr, id, in2
}
func researchTranslationLeases(t *testing.T, s *Store, p Principal, pr domain.Project, pv ResearchMethodTranslationTextPlanV1) []domain.EditLeaseProof {
	return researchTextLeases(t, s, p, pr, ResearchMethodTextPlanV1{RequiredEditLeases: pv.RequiredEditLeases})
}
func TestResearchMethodTranslationPGOriginalScriptsExactReceiptReviewAndStaleGate(t *testing.T) {
	s, p, pr, id, in := researchTranslationTextFixture(t)
	ctx := context.Background()
	before := researchBusiness(t, s)
	pv, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) || len(pv.Changes) != 3 {
		t.Fatal("preview changed state or incomplete original changes")
	}
	leases := researchTranslationLeases(t, s, p, pr, pv)
	rc, e := s.ReserveResearchMethodTranslationText(ctx, p, pr.ID, pv)
	if e != nil || rc.State != "received" {
		t.Fatal(e, rc)
	}
	before = researchBusiness(t, s)
	read, e := s.ResearchMethodTranslationTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, rc) || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("received GET not exact/read-only", e)
	}
	if _, e = s.Execute(ctx, p, pv.Command); errorCode(e) != "research_action_conflict" {
		t.Fatal("ordinary command bypassed private bridge", e)
	}
	var wg sync.WaitGroup
	results := make([]ResearchMethodTranslationTextReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, pv, leases)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal(i, e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("concurrent receipt changed")
	}
	r := researchReadRecord(t, s, p, pr, id)
	article := marshalJSON(r.Working.Draft)
	if len(r.Working.Translations) != 1 || len(r.Working.TranslationReviews) != 0 || r.Working.DraftReview == nil || r.UsedBudget.LocalOperations != 6 || r.Working.Translations[0].Text.ScriptID == r.Working.Draft.Text.ScriptID {
		t.Fatal("separation or review boundary", r)
	}
	before = researchBusiness(t, s)
	read, e = s.ResearchMethodTranslationTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, results[0]) || string(marshalJSON(read)) != string(marshalJSON(results[0])) || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("applied GET exact/zero-write", e)
	}
	var decoded ResearchMethodTranslationTextPlanV1
	if e = json.Unmarshal(marshalJSON(pv), &decoded); e != nil || !reflect.DeepEqual(decoded, pv) {
		t.Fatal("actual plan strict roundtrip", e)
	}
	review := domain.ResearchMethodEditRequestV1{Action: in.Action, Kind: "translation.review", Translation: &domain.ResearchMethodTranslationCommitV1{Kind: in.Kind, BeforeTranslationDigest: pv.Translation.AfterDigest, SourceDraftDigest: in.SourceDraftDigest, Mappings: in.Mappings, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "完整对照原稿阅读并核对了未知和省略"}}
	review.Action.MessageID = domain.ID()
	review.Action.ExpectedRevision = r.Revision
	reviewPlan, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, review)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, reviewPlan); e != nil {
		t.Fatal(e)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if len(r.Working.TranslationReviews) != 1 {
		t.Fatal("explicit review missing")
	}
	// A separate requested shot script does not replace the spoken original or article.
	in.Kind = "shot-script"
	in.Action.MessageID = domain.ID()
	in.Action.ExpectedRevision = r.Revision
	in.Paragraphs[0] = domain.ResearchMethodParagraphV1{ID: domain.ID(), Text: "镜头描述：保持真实观察的边界，尚未登记为Shot。"}
	in.Mappings[0].TargetBlockIDs = []string{in.Paragraphs[0].ID}
	shot, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if sr, e := s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, shot, researchTranslationLeases(t, s, p, pr, shot)); e != nil || sr.State != "applied" {
		t.Fatal(e, sr)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if len(r.Working.Translations) != 2 || len(r.Working.TranslationReviews) != 1 || string(marshalJSON(r.Working.Draft)) != string(article) {
		t.Fatal("unrelated originals/review changed")
	}
	// Change the original article through its existing section command. The
	// translation object survives but none of its old confirmations survive.
	section := domain.ResearchMethodSectionRequestV1{Action: in.Action, SectionID: r.Working.Draft.Sections[0].SectionID, BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Paragraphs: []domain.ResearchMethodParagraphV1{{ID: r.Working.Draft.Text.Document.Blocks[0].ID, Text: r.Working.Draft.Text.Document.Blocks[0].Text + "补充作者的新限制。"}}, Confirmed: true, Reason: "明确改原稿"}
	section.Action.MessageID = domain.ID()
	section.Action.ExpectedRevision = r.Revision
	change, e := s.PreviewResearchMethodText(ctx, p, pr.ID, section)
	if e != nil {
		t.Fatal(e)
	}
	if cr, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, change, researchTextLeases(t, s, p, pr, change)); e != nil || cr.State != "applied" {
		t.Fatal(e, cr)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if len(r.Working.Translations) != 2 || len(r.Working.TranslationReviews) != 0 || r.Working.DraftReview != nil {
		t.Fatal("changed article retained review")
	}
	review.Action.MessageID = domain.ID()
	review.Action.ExpectedRevision = r.Revision
	if _, e = s.PreviewResearchMethodEdit(ctx, p, pr.ID, review); e == nil {
		t.Fatal("old translation bypassed new article review")
	}
}
func TestResearchMethodTranslationPGFailureAtomicOriginalRecoveryAndExternalEdit(t *testing.T) {
	s, p, pr, id, in := researchTranslationTextFixture(t)
	ctx := context.Background()
	pv, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	rc, e := s.ReserveResearchMethodTranslationText(ctx, p, pr.ID, pv)
	if e != nil {
		t.Fatal(e)
	}
	before := researchBusiness(t, s)
	if _, e = s.Pool.Exec(ctx, `CREATE FUNCTION reject_translation_script() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic second primitive failure'; END $$; CREATE TRIGGER reject_translation_script BEFORE INSERT ON script_documents FOR EACH ROW EXECUTE FUNCTION reject_translation_script()`); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, pv, nil); e == nil {
		t.Fatal("injected failure succeeded")
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("orphan text/entity or charged failed operation")
	}
	got, e := s.ResearchMethodTranslationTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, rc) {
		t.Fatal("transient failure changed original receipt", e)
	}
	if _, e = s.Pool.Exec(ctx, `DROP TRIGGER reject_translation_script ON script_documents; DROP FUNCTION reject_translation_script()`); e != nil {
		t.Fatal(e)
	}
	got, e = s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, pv, nil)
	if e != nil || got.State != "applied" {
		t.Fatal(e, got)
	}
	r := researchReadRecord(t, s, p, pr, id)
	// An actual outside Script command changes the current revision. G05 must
	// require an explicit import, not silently assume its own stored pin is live.
	blocks := append([]domain.ScriptBlock{}, pv.Translation.After.Text.Document.Blocks...)
	blocks[0].Text += "其他入口修改"
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "script.save", Scope: domain.Scope{EntityIDs: []string{pv.Translation.EntityID}}, ExpectedRevisions: map[string]int64{pv.Translation.ScriptID: 1}, Payload: marshalJSON(domain.Row{"id": pv.Translation.ScriptID, "blocks": blocks, "scenes": []domain.ScriptScene{}})}
	var entityRevision int64
	if e = s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, pv.Translation.EntityID).Scan(&entityRevision); e != nil {
		t.Fatal(e)
	}
	c.ExpectedRevisions[pv.Translation.EntityID] = entityRevision

	if _, e = s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	in.Action.MessageID = domain.ID()
	in.Action.ExpectedRevision = r.Revision
	in.BeforeTranslationDigest = pv.Translation.AfterDigest
	in.Paragraphs[0].Text += "本方法的新改动"
	if _, e = s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, in); errorCode(e) != "research_draft_stale" {
		t.Fatal("external revision silently overwritten", e)
	}
}
