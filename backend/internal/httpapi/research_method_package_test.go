package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func TestResearchMethodPackageHTTPActualArchiveOriginalReceiptAndDownload(t *testing.T) {
	f, in, calls := researchRuntimeHTTPFixture(t)
	in.Input.Deliverables = domain.ResearchMethodDeliverablesV1{}
	in.Input.MaxShots = 0
	in.Input.Budget.MaxLocalOperations = 40
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/research-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	before := researchHTTPHashes(t, f)
	var preview harness.ResearchMethodPreviewV1
	researchHTTPDecode(t, f, "POST", base+"/preview", in, &preview, "http-package-setup-admission-preview")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("preview wrote")
	}
	var admitted harness.ResearchMethodAdmissionV1
	original := researchHTTPDecode(t, f, "POST", base+"/invocations", harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, &admitted, "http-package-setup-admission-applied")
	recovered := researchHTTPDecode(t, f, "GET", run+"/admission"+q, nil, nil, "http-package-setup-admission-get")
	if !bytes.Equal(original, recovered) {
		t.Fatal("original admission GET differs")
	}
	var projection harness.ResearchMethodProjectionV1
	readCount := 0
	read := func() {
		t.Helper()
		before := researchHTTPHashes(t, f)
		researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "http-review-context-"+fmt.Sprint(readCount))
		readCount++
		assertResearchHTTPReviewContext(t, projection)
		if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("review-context GET changed versions or approvals")
		}
	}
	read()
	action := func() domain.ResearchMethodActionV1 {
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: in.BranchID, ExpectedRevision: projection.Record.Revision, SourcesDigest: projection.Record.CurrentPlan.SourcesDigest}
	}
	claim := domain.ResearchMethodClaimV1{ID: domain.ID(), Kind: "opinion", Text: "作者愿意保留1.50这个原字面值。", Qualification: "这是观点，不是独立核真结论。", Evidence: []domain.ResearchMethodClaimEvidenceV1{}}
	edit := domain.ResearchMethodEditRequestV1{Action: action(), Kind: "claims.commit", Claims: &domain.ResearchMethodClaimsCommitV1{Claims: []domain.ResearchMethodClaimV1{claim}, Decisions: []domain.ResearchMethodClaimDecisionV1{{ClaimID: claim.ID, Verdict: "opinion-reviewed", Reason: "原作者逐项核对观点边界。"}}, Confirmed: true}}
	var editPlan domain.ResearchMethodEditPlanV1
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-package-setup-claims-preview")
	var editReceipt data.ResearchMethodEditReceiptV1
	original = researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-package-setup-claims-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/edit/"+edit.Action.MessageID+q, nil, nil, "http-package-setup-claims-get")) {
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
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-package-setup-outline-preview")
	researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-package-setup-outline-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	read()
	body := domain.ResearchMethodSectionRequestV1{Action: action(), SectionID: section, Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "作者保留原字面值1.50😀，但没有将它宣布为核实结论。"}}, Confirmed: true, Reason: "保存原稿，尚未全文审核"}
	var textPlan data.ResearchMethodTextPlanV1
	researchHTTPDecode(t, f, "POST", run+"/text-preview", body, &textPlan, "http-package-setup-text-preview")
	// Simulate an interruption after durable receipt but before the original Command.
	received, e := f.store.ReserveResearchMethodText(ctx, f.actor, f.project.ID, textPlan)
	if e != nil || received.State != "received" {
		t.Fatal(e, received)
	}
	var textReceipt data.ResearchMethodTextReceiptV1
	before = researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, &textReceipt, "http-package-setup-text-received")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) || textReceipt.State != "received" {
		t.Fatal("received GET mutated")
	}
	original = researchHTTPDecode(t, f, "POST", run+"/text", ResearchMethodTextHTTPV1{Plan: textPlan}, &textReceipt, "http-package-setup-text-applied")
	if textReceipt.State != "applied" || textReceipt.Result == nil || len(textReceipt.Result.Changes) != 3 {
		t.Fatal(textReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, nil, "http-package-setup-text-get")) {
		t.Fatal("text GET differs")
	}
	read()
	if projection.Record.Working.DraftReview != nil {
		t.Fatal("saving auto-approved whole text")
	}

	edit = domain.ResearchMethodEditRequestV1{Action: action(), Kind: "draft.review", Draft: &domain.ResearchMethodDraftCommitV1{BeforeDraftDigest: domain.ResearchMethodDraftDigestV1(*projection.Record.Working.Draft), Claims: []domain.ResearchMethodClaimPlacementV1{}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{{ClaimID: claim.ID, Reason: "不把作者观点另作事实转述"}}, CoverageReviewed: true, LimitsReviewed: true, Reason: "完整阅读原稿及1.50原字面值"}}
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-package-draft-review-preview")
	researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-package-draft-review-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	read()

	requestBody := domain.ResearchMethodPackageRequestV1{Action: action(), Name: "观察资料原稿", Version: "1.0.0", Confirmed: true, Reason: "已通读全文与原证据边界，保存私有固定版本"}
	var plan data.ResearchMethodPackagePlanV1
	before = researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "POST", run+"/package-preview", requestBody, &plan, "http-package-preview")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("package preview wrote")
	}
	packageReceived, e := f.store.ReserveResearchMethodPackage(ctx, f.actor, f.project.ID, plan)
	if e != nil || packageReceived.State != "received" {
		t.Fatal(e)
	}
	var receipt data.ResearchMethodPackageReceiptV1
	before = researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "GET", run+"/receipts/package/"+requestBody.Action.MessageID+q, nil, &receipt, "http-package-received")
	researchHTTPDecode(t, f, "GET", run+"/records"+q+"&limit=50", nil, nil, "history-recovery-received-index")
	researchHTTPDecode(t, f, "GET", run+q, nil, nil, "history-recovery-received-projection")
	if !reflect.DeepEqual(packageReceived, receipt) || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("packageReceived read differs or writes")
	}
	payload := ResearchMethodPackageHTTPV1{Plan: plan}
	var wg sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, 2)
	for i := range responses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			responses[i] = request(f.api, "POST", run+"/package", payload, f.cookie, f.csrf)
		}(i)
	}
	wg.Wait()
	for _, response := range responses {
		asRow(t, response, 200)
	}
	if !bytes.Equal(responses[0].Body.Bytes(), responses[1].Body.Bytes()) {
		t.Fatal("concurrent original POST differs")
	}
	original = responses[0].Body.Bytes()
	if e = json.Unmarshal(original, &receipt); e != nil {
		t.Fatal(e)
	}
	researchSourceWire(t, "http-package-applied", json.RawMessage(original))
	researchSourceWire(t, "http-package-applied-request", payload)
	if receipt.State != "applied" || receipt.Result == nil || len(receipt.Result.Changes) != 3 {
		t.Fatal(receipt)
	}
	before = researchHTTPHashes(t, f)
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/package/"+requestBody.Action.MessageID+q, nil, nil, "http-package-get")) || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("lost response GET differs or writes")
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "POST", run+"/package", payload, nil, "http-package-replay")) {
		t.Fatal("explicit original replay differs")
	}
	var published data.ResearchMethodPublishedPackageV1
	researchHTTPDecode(t, f, "GET", run+"/packages/"+plan.PackageID+q, nil, &published, "http-package-fixed")
	download := request(f.api, "GET", run+"/packages/"+plan.PackageID+"/download"+q, nil, f.cookie, f.csrf)
	if download.Code != 200 || download.Header().Get("Content-Type") != "application/zip" || download.Header().Get("Cache-Control") != "private, no-store" || domain.ScriptHash(download.Body.String()) != plan.SHA256 || int64(download.Body.Len()) != plan.Size {
		t.Fatal("actual download", download.Code, download.Body.String())
	}
	if dir := os.Getenv("ORAFO_RESEARCH_WIRE"); dir != "" {
		if e = os.WriteFile(filepath.Join(dir, "package-actual.zip"), download.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
		researchSourceWire(t, "package-download-proof", domain.Row{"sha256": plan.SHA256, "size": plan.Size, "contentType": download.Header().Get("Content-Type"), "cacheControl": download.Header().Get("Cache-Control"), "actualHTTP": true})
	}
	z, e := zip.NewReader(bytes.NewReader(download.Body.Bytes()), int64(download.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	if len(z.File) != 7 {
		t.Fatal("not complete actual ZIP", len(z.File))
	}
	var text string
	for _, file := range z.File {
		r, e := file.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		if file.Name == "article-original.txt" {
			text = string(b)
		}
	}
	if text != domain.ScriptText(projection.Record.Working.Draft.Text.Document) {
		t.Fatal("original bytes changed")
	}
	read()
	if projection.Record.Lifecycle != "complete" || projection.Record.Stage != "complete" {
		t.Fatal("method not fixed")
	}
	var index harness.ResearchMethodRecordIndexV1
	researchHTTPDecode(t, f, "GET", run+"/records"+q, nil, &index, "http-package-records")
	researchHTTPDecode(t, f, "GET", run+q, nil, nil, "history-recovery-complete-projection")
	found := false
	for _, item := range index.Items {
		if item.MessageID == requestBody.Action.MessageID {
			found = item.Kind == "package.publish" && item.State == "applied"
		}
	}
	if !found || calls.Load() != 0 {
		t.Fatal("history missing or unexpected provider")
	}
	var missing data.ResearchMethodPackageReceiptV1
	researchHTTPDecode(t, f, "GET", run+"/receipts/package/"+domain.ID()+q, nil, &missing, "http-package-not-found")
	if missing.State != "not_found" {
		t.Fatal(missing)
	}
	if request(f.api, "GET", run+"/packages/"+plan.PackageID+"/download"+q, nil, nil, "").Code == 200 {
		t.Fatal("unauthed download")
	}
	if request(f.api, "GET", run+"/packages/"+plan.PackageID+"?branchId="+domain.ID(), nil, f.cookie, f.csrf).Code == 200 {
		t.Fatal("cross branch read")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if request(f.api, "GET", run+"/packages/"+plan.PackageID+"/download"+q, nil, f.cookie, f.csrf).Code == 200 {
		t.Fatal("revoked original actor can download")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	path, e := f.api.Assets.Resolve(ctx, f.actor, plan.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("tampered actual ZIP"), 0600); e != nil {
		t.Fatal(e)
	}
	if request(f.api, "GET", run+"/packages/"+plan.PackageID+"/download"+q, nil, f.cookie, f.csrf).Code == 200 {
		t.Fatal("tampered ZIP download")
	}
}
