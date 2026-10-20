package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

func researchUnionSavedText(t *testing.T) (assetSearchHTTPFixture, harness.ResearchMethodInvocationRequestV1, harness.ResearchMethodProjectionV1, data.ResearchMethodTextReceiptV1) {
	f, in, _ := researchRuntimeHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/research-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	before := researchHTTPHashes(t, f)
	var preview harness.ResearchMethodPreviewV1
	researchHTTPDecode(t, f, "POST", base+"/preview", in, &preview, "http-admission-preview")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("preview wrote")
	}
	var admitted harness.ResearchMethodAdmissionV1
	original := researchHTTPDecode(t, f, "POST", base+"/invocations", harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, &admitted, "http-admission-applied")
	recovered := researchHTTPDecode(t, f, "GET", run+"/admission"+q, nil, nil, "http-admission-get")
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
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-claims-preview")
	var editReceipt data.ResearchMethodEditReceiptV1
	original = researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-claims-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/edit/"+edit.Action.MessageID+q, nil, nil, "http-claims-get")) {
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
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-outline-preview")
	researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-outline-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	read()
	body := domain.ResearchMethodSectionRequestV1{Action: action(), SectionID: section, Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "作者保留原字面值1.50😀，但没有将它宣布为核实结论。"}}, Confirmed: true, Reason: "保存原稿，尚未全文审核"}
	var textPlan data.ResearchMethodTextPlanV1
	researchHTTPDecode(t, f, "POST", run+"/text-preview", body, &textPlan, "http-text-preview")
	// Simulate an interruption after durable receipt but before the original Command.
	received, e := f.store.ReserveResearchMethodText(ctx, f.actor, f.project.ID, textPlan)
	if e != nil || received.State != "received" {
		t.Fatal(e, received)
	}
	var textReceipt data.ResearchMethodTextReceiptV1
	before = researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, &textReceipt, "http-text-received")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) || textReceipt.State != "received" {
		t.Fatal("received GET mutated")
	}
	original = researchHTTPDecode(t, f, "POST", run+"/text", ResearchMethodTextHTTPV1{Plan: textPlan}, &textReceipt, "http-text-applied")
	if textReceipt.State != "applied" || textReceipt.Result == nil || len(textReceipt.Result.Changes) != 3 {
		t.Fatal(textReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, nil, "http-text-get")) {
		t.Fatal("text GET differs")
	}
	read()
	if projection.Record.Working.DraftReview != nil {
		t.Fatal("saving auto-approved whole text")
	}
	return f, in, projection, textReceipt
}

func TestResearchUnionHTTPActualNarrationSourcePreventsOriginalTextUndo(t *testing.T) {
	f, in, p, saved := researchUnionSavedText(t)
	ctx := context.Background()
	svc := f.api.DomainMethods
	g := svc.Gateway
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	undo := domain.ResearchMethodTextUndoRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: in.BranchID, ExpectedRevision: p.Record.Revision, SourcesDigest: p.Record.CurrentPlan.SourcesDigest}, OriginalMessageID: saved.MessageID, BeforeWorkingDigest: p.Record.WorkingDigest, Confirmed: true, Reason: "核对这次原稿的固定来源引用"}
	beforePlan, e := f.store.PreviewResearchMethodTextUndo(ctx, f.actor, f.project.ID, undo)
	if e != nil {
		t.Fatal("unreferenced original should be undoable", e)
	}
	g.Speech = gateway.Channel{Endpoint: g.Text.Endpoint, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	g.SpeechProtocol = "dashscope"
	g.ASR = gateway.Channel{Endpoint: g.Text.Endpoint, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	var skill harness.Skill
	for _, s := range harness.BuiltinSkills() {
		if s.DomainExecution != nil && s.DomainExecution.Kind == "narration-caption" {
			skill = s
			break
		}
	}
	if skill.ID == "" {
		t.Fatal("missing actual narration method")
	}
	skill.ID = "test.research-narration-fixed-source"
	skill, e = svc.Repo.SaveSkill(ctx, scope.WorkspaceID, scope.ProjectID, scope.ActorID, skill, g)
	if e != nil {
		t.Fatal(e)
	}
	install := domain.ID()
	ref := skill.ID + "@" + skill.Version
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		pv, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: pv.ExpectedRevision, PreviewDigest: pv.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	var text string
	var revision int64
	entity := saved.Plan.Section.EntityID
	if e = f.store.Pool.QueryRow(ctx, `SELECT content,revision FROM creative_entities WHERE id=$1`, entity).Scan(&text, &revision); e != nil {
		t.Fatal(e)
	}
	n := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: text, Document: &domain.NarrationManuscriptPinV1{EntityID: entity, Revision: revision, TextSHA256: domain.ScriptHash(text)}}}, OutputMode: "dub", OutputTitle: "明确固定原文", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 1}
	// An authored UUID in pasted text is not a document source relationship.
	plain := n
	plain.InvocationID = domain.ID()
	plain.Input.Source = domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: entity}}
	pp, e := svc.Repo.PreviewNarrationMethodInvocation(ctx, scope, plain, g)
	if e != nil {
		t.Fatal(e)
	}
	pa, e := svc.Repo.CreateNarrationMethodInvocation(ctx, scope, harness.CreateNarrationMethodInvocationV1{Request: plain, ExpectedPlanDigest: pp.PlanDigest}, g)
	if e != nil || pa.State != "accepted" {
		t.Fatal(e, pa)
	}
	if _, e = f.store.PreviewResearchMethodTextUndo(ctx, f.actor, f.project.ID, undo); e != nil {
		t.Fatal("author text ID became a false source reference", e)
	}
	np, e := svc.Repo.PreviewNarrationMethodInvocation(ctx, scope, n, g)
	if e != nil {
		t.Fatal(e)
	}
	ad, e := svc.Repo.CreateNarrationMethodInvocation(ctx, scope, harness.CreateNarrationMethodInvocationV1{Request: n, ExpectedPlanDigest: np.PlanDigest}, g)
	if e != nil || ad.State != "accepted" {
		t.Fatal(e, ad)
	}
	var actualPlan []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT plan FROM narration_method_invocations WHERE invocation_id=$1`, n.InvocationID).Scan(&actualPlan); e != nil {
		t.Fatal(e)
	}
	var frozen domain.NarrationMethodInitialPlanV1
	if e = json.Unmarshal(actualPlan, &frozen); e != nil {
		t.Fatal(e)
	}
	if frozen.Input.Source.Manuscript.Document.EntityID != entity || frozen.Source.Selection.Manuscript.Document.EntityID != entity {
		t.Fatal("actual fixed source missing")
	}
	before := researchHTTPHashes(t, f)
	_, e = f.store.PreviewResearchMethodTextUndo(ctx, f.actor, f.project.ID, undo)
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "undo_conflict" || domain.DecodeRow(de.Details)["methodKind"] != "narration" {
		t.Fatal("fixed method-only source not fenced", e)
	}
	result := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/research-methods/invocations/"+in.InvocationID+"/text-undo", ResearchMethodUndoHTTPV1{Plan: beforePlan}, f.cookie, f.csrf)
	var rejected data.ResearchMethodUndoReceiptV1
	if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &rejected) != nil || rejected.State != "rejected" || rejected.Code != "undo_conflict" || rejected.Result != nil {
		t.Fatal("stale undo did not retain a permanent original rejection", result.Code, result.Body.String())
	}
	after := researchHTTPHashes(t, f)
	for table, hash := range before {
		if table != "research_method_actions" && table != "research_method_invocations" && after[table] != hash {
			t.Fatal("rejected undo changed business " + table)
		}
	}
	current, e := svc.Repo.ResearchMethodInvocation(ctx, scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(current.Record.Working, p.Record.Working) || current.Record.Revision != p.Record.Revision || current.Record.RecordsRevision != p.Record.RecordsRevision+1 || !reflect.DeepEqual(current.Record.UsedBudget, p.Record.UsedBudget) {
		t.Fatal("rejected undo changed authoring state or budget")
	}
	read := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/research-methods/invocations/"+in.InvocationID+"/receipts/text-undo/"+undo.Action.MessageID+"?branchId="+in.BranchID, nil, f.cookie, f.csrf)
	if read.Code != 200 || !bytes.Equal(read.Body.Bytes(), result.Body.Bytes()) || !reflect.DeepEqual(after, researchHTTPHashes(t, f)) {
		t.Fatal("permanent rejection original GET changed bytes or wrote")
	}
	var still []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT plan FROM narration_method_invocations WHERE invocation_id=$1`, n.InvocationID).Scan(&still); e != nil || !bytes.Equal(actualPlan, still) {
		t.Fatal("frozen narration source changed", e)
	}
	researchSourceWire(t, "union-narration-source-plan", frozen)
	researchSourceWire(t, "union-narration-source-undo-rejected", json.RawMessage(result.Body.Bytes()))
}
