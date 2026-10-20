package data

import (
	"context"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func researchPlannedBoard(t *testing.T, changes []domain.Change, entity string) domain.Row {
	t.Helper()
	for _, c := range changes {
		if c.ResourceType == "boardItem" && domain.String(c.After, "entity_id") == entity {
			return c.After
		}
	}
	t.Fatal("new text placement missing from complete preview")
	return nil
}

func researchUnmovedBoards(t *testing.T, before, after domain.Snapshot) {
	t.Helper()
	for _, old := range before.BoardItems {
		var actual domain.Row
		for _, b := range after.BoardItems {
			if b["id"] == old["id"] {
				actual = b
			}
		}
		if !reflect.DeepEqual(old, actual) {
			t.Fatal("changed an existing board placement")
		}
	}
}

func TestResearchMethodTextPlacementPGArticleAndBothTranslationsAppendWithoutMovingOriginals(t *testing.T) {
	ctx := context.Background()
	s, p, pr, id, in := researchTextFixture(t, func(v *domain.ResearchMethodInputV1) {
		v.Deliverables = domain.ResearchMethodDeliverablesV1{SpokenScript: true, ShotScript: true}
		v.MaxShots = 3
		v.Budget.MaxLocalOperations = 40
	})
	f := researchPlacementFixture{s: s, p: p, pr: pr, id: id}
	old := f.seed(t, "note", domain.Row{})
	f.move(t, pr, old, -500, -100, 1100, 500)
	original := f.snapshot(t)
	fork, _ := forkFixture(t, s, p, pr)
	f.move(t, fork.Project, fork.BoardItems[0], 100000, 0, 800, 600)
	before := f.snapshot(t)
	plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	b := researchPlannedBoard(t, plan.Changes, plan.Section.EntityID)
	if domain.Number(b, "x") != researchPlacementRight(before) || domain.Number(b, "y") != 0 {
		t.Fatal("new article ignored existing board geometry", b)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("article preview wrote")
	}
	article, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, researchTextLeases(t, s, p, pr, plan))
	if e != nil || article.State != "applied" || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(article.Result.Changes)), marshalJSON(plan.Changes)) {
		t.Fatal("article actual result differs", e)
	}
	researchUnmovedBoards(t, before, f.snapshot(t))
	writeResearchPlacementWire(t, "article-preview", plan)
	writeResearchPlacementWire(t, "article-applied", article)
	r := researchReadRecord(t, s, p, pr, id)
	action := func(r ResearchMethodRecordV1) domain.ResearchMethodActionV1 {
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}
	}
	review := domain.ResearchMethodEditRequestV1{Action: action(r), Kind: "draft.review", Draft: &domain.ResearchMethodDraftCommitV1{BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Claims: []domain.ResearchMethodClaimPlacementV1{}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{{ClaimID: r.Working.Claims[0].ID, Reason: "原稿明确保留资料不足，不写成已知事实"}}, CoverageReviewed: true, LimitsReviewed: true, Reason: "核对完整原稿后准备独立转译"}}
	rp, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, review)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, rp); e != nil {
		t.Fatal(e)
	}
	var translations []ResearchMethodTranslationTextReceiptV1
	var lastRequest domain.ResearchMethodTranslationRequestV1
	for _, kind := range []string{"spoken-script", "shot-script"} {
		r = researchReadRecord(t, s, p, pr, id)
		paragraph := domain.ResearchMethodParagraphV1{ID: domain.ID(), Text: "作者明确转译😀仅这一次观察，资料不足之处仍然未知。"}
		req := domain.ResearchMethodTranslationRequestV1{Action: action(r), Kind: kind, SourceDraftDigest: domain.ResearchMethodDraftDigestV1(*r.Working.Draft), Paragraphs: []domain.ResearchMethodParagraphV1{paragraph}, Mappings: []domain.ResearchMethodTranslationMapRequestV1{{SourceBlockID: r.Working.Draft.Text.Document.Blocks[0].ID, TargetBlockIDs: []string{paragraph.ID}, Reason: "逐段保留原文的未知边界"}}, Confirmed: true, Reason: "明确保存新转译，不自动继承人工核对"}
		before = f.snapshot(t)
		pv, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, req)
		if e != nil {
			t.Fatal(e)
		}
		b := researchPlannedBoard(t, pv.Changes, pv.Translation.EntityID)
		if domain.Number(b, "x") != researchPlacementRight(before) || domain.Number(b, "y") != 0 {
			t.Fatal("new translation overlaps originals", kind, b)
		}
		if !reflect.DeepEqual(before, f.snapshot(t)) {
			t.Fatal("translation preview wrote")
		}
		rc, e := s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, pv, researchTranslationLeases(t, s, p, pr, pv))
		if e != nil || rc.State != "applied" || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(rc.Result.Changes)), marshalJSON(pv.Changes)) {
			t.Fatal("translation actual differs", e)
		}
		if len(f.snapshot(t).BoardItems) != len(before.BoardItems)+1 {
			t.Fatal("new script did not create exactly one card")
		}
		researchUnmovedBoards(t, before, f.snapshot(t))
		translations = append(translations, rc)
		lastRequest = req
		get, e := s.ResearchMethodTranslationTextReceipt(ctx, p, pr.ID, pr.BranchID, id, req.Action.MessageID)
		if e != nil || !reflect.DeepEqual(get, rc) {
			t.Fatal("translation original receipt changed", e)
		}
		writeResearchPlacementWire(t, kind+"-preview", pv)
		writeResearchPlacementWire(t, kind+"-get", get)
	}
	// A normal update is not a placement command; it cannot move or duplicate cards.
	r = researchReadRecord(t, s, p, pr, id)
	lastRequest.Action = action(r)
	lastRequest.BeforeTranslationDigest = translations[1].Plan.Translation.AfterDigest
	lastRequest.Paragraphs[0].Text += "这是作者明确补充的限制。"
	before = f.snapshot(t)
	update, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, lastRequest)
	if e != nil || update.Translation.Create {
		t.Fatal("existing translation replaced with new object", e)
	}
	for _, c := range update.Changes {
		if c.ResourceType == "boardItem" {
			t.Fatal("text update changes a placement")
		}
	}
	if rc, e := s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, update, researchTranslationLeases(t, s, p, pr, update)); e != nil || rc.State != "applied" {
		t.Fatal(e, rc)
	}
	if !reflect.DeepEqual(before.BoardItems, f.snapshot(t).BoardItems) {
		t.Fatal("text update moved original cards")
	}
	get, e := s.ResearchMethodTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(get, article) {
		t.Fatal("original article receipt rewritten", e)
	}
	researchUnmovedBoards(t, original, f.snapshot(t))
}

func TestResearchMethodTextPlacementPGReceivedArticleAndTranslationFenceNewGeometry(t *testing.T) {
	t.Run("article", func(t *testing.T) {
		ctx := context.Background()
		s, p, pr, id, in := researchTextFixture(t)
		f := researchPlacementFixture{s: s, p: p, pr: pr, id: id}
		old := f.seed(t, "note", domain.Row{})
		plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
		if e != nil {
			t.Fatal(e)
		}
		if rc, e := s.ReserveResearchMethodText(ctx, p, pr.ID, plan); e != nil || rc.State != "received" {
			t.Fatal(e, rc)
		}
		f.move(t, pr, old, 2000, 0, 700, 600)
		before := f.snapshot(t)
		rc, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, nil)
		if e != nil || rc.State != "rejected" || rc.Code != "research_action_changed" || !reflect.DeepEqual(before, f.snapshot(t)) {
			t.Fatal("received article silently rebased", e, rc.State, rc.Code)
		}
	})
	t.Run("translation", func(t *testing.T) {
		ctx := context.Background()
		s, p, pr, id, in := researchTranslationTextFixture(t)
		f := researchPlacementFixture{s: s, p: p, pr: pr, id: id}
		old := f.seed(t, "note", domain.Row{})
		plan, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, in)
		if e != nil {
			t.Fatal(e)
		}
		if rc, e := s.ReserveResearchMethodTranslationText(ctx, p, pr.ID, plan); e != nil || rc.State != "received" {
			t.Fatal(e, rc)
		}
		f.move(t, pr, old, 2000, 0, 700, 600)
		before := f.snapshot(t)
		rc, e := s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, plan, nil)
		if e != nil || rc.State != "rejected" || rc.Code != "research_action_changed" || !reflect.DeepEqual(before, f.snapshot(t)) {
			t.Fatal("received translation silently rebased", e, rc.State, rc.Code)
		}
	})
}
