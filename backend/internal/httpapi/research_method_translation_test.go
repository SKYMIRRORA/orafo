package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

func TestResearchMethodRuntimeHTTPTranslationsHumanReviewAndServerHistory(t *testing.T) {
	f, in, calls := researchRuntimeHTTPFixture(t)
	in.Input.Deliverables = domain.ResearchMethodDeliverablesV1{SpokenScript: true, ShotScript: true}
	in.Input.MaxShots = 2
	in.Input.Budget.MaxLocalOperations = 40
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/research-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	before := researchHTTPHashes(t, f)
	var preview harness.ResearchMethodPreviewV1
	researchHTTPDecode(t, f, "POST", base+"/preview", in, &preview, "http-trans-setup-admission-preview")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("preview wrote")
	}
	var admitted harness.ResearchMethodAdmissionV1
	original := researchHTTPDecode(t, f, "POST", base+"/invocations", harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, &admitted, "http-trans-setup-admission-applied")
	recovered := researchHTTPDecode(t, f, "GET", run+"/admission"+q, nil, nil, "http-trans-setup-admission-get")
	if !bytes.Equal(original, recovered) {
		t.Fatal("original admission GET differs")
	}
	var projection harness.ResearchMethodProjectionV1
	read := func() { t.Helper(); researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "") }
	read()
	action := func() domain.ResearchMethodActionV1 {
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: in.BranchID, ExpectedRevision: projection.Record.Revision, SourcesDigest: projection.Record.CurrentPlan.SourcesDigest}
	}
	claim := domain.ResearchMethodClaimV1{ID: domain.ID(), Kind: "opinion", Text: "作者愿意保留1.50这个原字面值。", Qualification: "这是观点，不是独立核真结论。", Evidence: []domain.ResearchMethodClaimEvidenceV1{}}
	edit := domain.ResearchMethodEditRequestV1{Action: action(), Kind: "claims.commit", Claims: &domain.ResearchMethodClaimsCommitV1{Claims: []domain.ResearchMethodClaimV1{claim}, Decisions: []domain.ResearchMethodClaimDecisionV1{{ClaimID: claim.ID, Verdict: "opinion-reviewed", Reason: "原作者逐项核对观点边界。"}}, Confirmed: true}}
	var editPlan domain.ResearchMethodEditPlanV1
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-trans-setup-claims-preview")
	var editReceipt data.ResearchMethodEditReceiptV1
	original = researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-trans-setup-claims-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/edit/"+edit.Action.MessageID+q, nil, nil, "http-trans-setup-claims-get")) {
		t.Fatal("edit original GET differs")
	}
	read()
	check, e := domain.CheckResearchMethodClaimsV1(projection.Record.Working.Claims, projection.Record.Working.ClaimReviews, projection.Record.CurrentPlan.Sources, true)
	if e != nil {
		t.Fatal(e)
	}
	section := domain.ID()
	outline := domain.ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "保留原文边界", Sections: []domain.ResearchMethodOutlineSectionV1{{ID: section, Title: "原记录与未知", Purpose: "明确没有独立核真", ClaimIDs: []string{claim.ID}}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}}
	edit = domain.ResearchMethodEditRequestV1{Action: action(), Kind: "outline.commit", Outline: &domain.ResearchMethodOutlineCommitV1{Outline: outline, Confirmed: true, Reason: "逐章核对论断覆盖"}}
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-trans-setup-outline-preview")
	researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-trans-setup-outline-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	read()
	body := domain.ResearchMethodSectionRequestV1{Action: action(), SectionID: section, Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "作者保留原字面值1.50😀，但没有将它宣布为核实结论。"}}, Confirmed: true, Reason: "保存原稿，尚未全文审核"}
	var textPlan data.ResearchMethodTextPlanV1
	researchHTTPDecode(t, f, "POST", run+"/text-preview", body, &textPlan, "http-trans-setup-text-preview")
	// Simulate an interruption after durable receipt but before the original Command.
	received, e := f.store.ReserveResearchMethodText(ctx, f.actor, f.project.ID, textPlan)
	if e != nil || received.State != "received" {
		t.Fatal(e, received)
	}
	var textReceipt data.ResearchMethodTextReceiptV1
	before = researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, &textReceipt, "http-trans-setup-text-received")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) || textReceipt.State != "received" {
		t.Fatal("received GET mutated")
	}
	original = researchHTTPDecode(t, f, "POST", run+"/text", ResearchMethodTextHTTPV1{Plan: textPlan}, &textReceipt, "http-trans-setup-text-applied")
	if textReceipt.State != "applied" || textReceipt.Result == nil || len(textReceipt.Result.Changes) != 3 {
		t.Fatal(textReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, nil, "http-trans-setup-text-get")) {
		t.Fatal("text GET differs")
	}
	read()
	if projection.Record.Working.DraftReview != nil {
		t.Fatal("saving auto-approved whole text")
	}

	edit = domain.ResearchMethodEditRequestV1{Action: action(), Kind: "draft.review", Draft: &domain.ResearchMethodDraftCommitV1{BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*projection.Record.Working.Draft), Claims: []domain.ResearchMethodClaimPlacementV1{}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{{ClaimID: claim.ID, Reason: "不把作者观点另作事实转述"}}, CoverageReviewed: true, LimitsReviewed: true, Reason: "完整阅读原稿及1.50原字面值"}}
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-draft-review-preview")
	researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-draft-review-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	read()
	originalArticle, _ := json.Marshal(projection.Record.Working.Draft)
	for _, kind := range []string{"spoken-script", "shot-script"} {
		tr := domain.ResearchMethodTranslationRequestV1{Action: action(), Kind: kind, SourceDraftDigest: domain.ResearchMethodDraftDigestV1(*projection.Record.Working.Draft), Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "保留原1.50😀与未知边界，本次是" + kind}}, Confirmed: true, Reason: "保存独立转译原稿，尚未终审"}
		tr.Mappings = []domain.ResearchMethodTranslationMapRequestV1{{SourceBlockID: projection.Record.Working.Draft.Text.Document.Blocks[0].ID, TargetBlockIDs: []string{tr.Paragraphs[0].ID}, Reason: "以相同原文保留未知，不擅增结论"}}
		var plan data.ResearchMethodTranslationTextPlanV1
		before = researchHTTPHashes(t, f)
		researchHTTPDecode(t, f, "POST", run+"/translation-preview", tr, &plan, "http-translation-"+kind+"-preview")
		if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("translation preview wrote")
		}
		received, e := f.store.ReserveResearchMethodTranslationText(ctx, f.actor, f.project.ID, plan)
		if e != nil || received.State != "received" {
			t.Fatal(e, received)
		}
		before = researchHTTPHashes(t, f)
		var receipt data.ResearchMethodTranslationTextReceiptV1
		researchHTTPDecode(t, f, "GET", run+"/receipts/translation/"+tr.Action.MessageID+q, nil, &receipt, "http-translation-"+kind+"-received")
		if !reflect.DeepEqual(receipt, received) || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("original received GET changed")
		}
		original = researchHTTPDecode(t, f, "POST", run+"/translation", ResearchMethodTranslationHTTPV1{Plan: plan}, &receipt, "http-translation-"+kind+"-applied")
		if receipt.State != "applied" || receipt.Result == nil || len(receipt.Result.Changes) != 3 {
			t.Fatal(receipt)
		}
		before = researchHTTPHashes(t, f)
		if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/translation/"+tr.Action.MessageID+q, nil, nil, "http-translation-"+kind+"-get")) || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("translation GET not exact/read-only")
		}
		read()
		edit = domain.ResearchMethodEditRequestV1{Action: action(), Kind: "translation.review", Translation: &domain.ResearchMethodTranslationCommitV1{Kind: kind, BeforeTranslationDigest: plan.Translation.AfterDigest, SourceDraftDigest: tr.SourceDraftDigest, Mappings: tr.Mappings, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "已逐段比较完整原文和当前转译"}}
		researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-translation-"+kind+"-review-preview")
		researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-translation-"+kind+"-review-applied")
		if editReceipt.State != "applied" {
			t.Fatal(editReceipt)
		}
		read()
	}
	researchHTTPShotPath(t, f, run, in.BranchID, in.InvocationID)
	read()
	if len(projection.Record.Working.TranslationReviews) != 2 || len(projection.Record.Working.Translations) != 2 {
		t.Fatal("reviewed translations missing")
	}
	newArticle, _ := json.Marshal(projection.Record.Working.Draft)
	if !bytes.Equal(originalArticle, newArticle) || calls.Load() != 0 {
		t.Fatal("translation changed article or dispatched provider")
	}
	before = researchHTTPHashes(t, f)
	var index harness.ResearchMethodRecordIndexV1
	researchHTTPDecode(t, f, "GET", run+"/records"+q, nil, &index, "http-translation-records")
	researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "http-translation-projection")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("server restoration wrote")
	}
	var missing data.ResearchMethodTranslationTextReceiptV1
	researchHTTPDecode(t, f, "GET", run+"/receipts/translation/"+domain.ID()+q, nil, &missing, "http-translation-not-found")
	if missing.State != "not_found" {
		t.Fatal(missing)
	}
	if request(f.api, "GET", run+"/receipts/translation/"+projection.Record.InvocationID+q, nil, nil, "").Code == 200 {
		t.Fatal("unauthed text read")
	}
	researchHTTPRefreshPath(t, f, run, in.BranchID, in.InvocationID)
}
