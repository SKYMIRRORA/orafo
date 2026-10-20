package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func researchRefreshAction(r ResearchMethodRecordV1, branch string) domain.ResearchMethodActionV1 {
	return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: r.InvocationID, MessageID: domain.ID(), BranchID: branch, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}
}
func researchRefreshSourceRequest(r ResearchMethodRecordV1, branch string) domain.ResearchMethodRefreshRequestV1 {
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "明确补入的课堂观察原件", Kind: "provided-text", Selection: domain.ResearchMethodSourceRangeV1{Kind: "full"}, Provided: &domain.ResearchMethodProvidedTextV1{Text: "原记录😀只观察到一次读数1.50，不能推断因果。", Locator: "作者保存的合成观察记录"}}
	return domain.ResearchMethodRefreshRequestV1{Action: researchRefreshAction(r, branch), Kind: "sources.rebase", Sources: &domain.ResearchMethodSourceRebaseV1{Sources: []domain.ResearchMethodSourceRefV1{ref}}, Confirmed: true, Reason: "补入明确原件，重新核对论断和大纲；保留旧稿及全部回执"}
}
func researchRefreshReconfirmOutline(t *testing.T, s *Store, p Principal, pr domain.Project, id string) {
	t.Helper()
	ctx := context.Background()
	r := researchReadRecord(t, s, p, pr, id)
	claims := researchClaimsRequest(id, pr.BranchID, r.CurrentPlan)
	claims.Action = researchRefreshAction(r, pr.BranchID)
	pv, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, claims)
	if e != nil {
		t.Fatal(e)
	}
	if rc, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, pv); e != nil || rc.State != "applied" {
		t.Fatal(e, rc)
	}
	r = researchReadRecord(t, s, p, pr, id)
	check, e := domain.CheckResearchMethodClaimsV1(r.Working.Claims, r.Working.ClaimReviews, r.CurrentPlan.Sources, false)
	if e != nil {
		t.Fatal(e)
	}
	o := domain.ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "重新对照资料的大纲", Sections: []domain.ResearchMethodOutlineSectionV1{{ID: domain.ID(), Title: "观察仍有局限", Purpose: "保留未知，不把原文当独立核真", ClaimIDs: []string{r.Working.Claims[0].ID}}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}}
	req := domain.ResearchMethodEditRequestV1{Action: researchRefreshAction(r, pr.BranchID), Kind: "outline.commit", Outline: &domain.ResearchMethodOutlineCommitV1{Outline: o, Confirmed: true, Reason: "完整核对新来源、论断和大纲"}}
	pv, e = s.PreviewResearchMethodEdit(ctx, p, pr.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	if rc, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, pv); e != nil || rc.State != "applied" {
		t.Fatal(e, rc)
	}
}
func TestResearchMethodRefreshPGRebasePreservesOriginalsAndExplicitImport(t *testing.T) {
	s, p, pr, id, tr := researchTranslationTextFixture(t)
	ctx := context.Background()
	tp, e := s.PreviewResearchMethodTranslationText(ctx, p, pr.ID, tr)
	if e != nil {
		t.Fatal(e)
	}
	if rc, e := s.ExecuteResearchMethodTranslationText(ctx, p, pr.ID, tp, researchTranslationLeases(t, s, p, pr, tp)); e != nil || rc.State != "applied" {
		t.Fatal(e, rc)
	}
	old := researchReadRecord(t, s, p, pr, id)
	originalBusiness := researchBusiness(t, s)
	req := researchRefreshSourceRequest(old, pr.BranchID)
	pv, e := s.PreviewResearchMethodRefresh(ctx, p, pr.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(originalBusiness, researchBusiness(t, s)) || pv.AfterPlan.Input.Budget != old.InitialPlan.Input.Budget || pv.After.Draft != nil || len(pv.Effects) != 3 {
		t.Fatal("preview wrote or hid invalidation")
	}
	var round ResearchMethodRefreshPlanV1
	if e = json.Unmarshal(marshalJSON(pv), &round); e != nil || !reflect.DeepEqual(round, pv) {
		t.Fatal("actual strict roundtrip", e)
	}
	var wg sync.WaitGroup
	rc := make([]ResearchMethodRefreshReceiptV1, 2)
	errs := make([]error, 2)
	for i := range rc {
		wg.Add(1)
		go func(i int) { defer wg.Done(); rc[i], errs[i] = s.CommitResearchMethodRefresh(ctx, p, pr.ID, pv) }(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || rc[i].State != "applied" {
			t.Fatal(e, rc[i])
		}
	}
	if !reflect.DeepEqual(rc[0], rc[1]) {
		t.Fatal("concurrent receipts differ")
	}
	r := researchReadRecord(t, s, p, pr, id)
	if !reflect.DeepEqual(r.InitialPlan, old.InitialPlan) || r.UsedBudget.LocalOperations != old.UsedBudget.LocalOperations+1 || r.UsedBudget.ProviderOperations != 0 || r.Revision != old.Revision+1 || r.Working.DraftReview != nil || r.Working.Draft != nil || len(r.Working.Claims) != 0 {
		t.Fatal("silent budget, approval or pin change")
	}
	for _, table := range []string{"script_documents", "script_revisions", "creative_entities", "commands"} {
		if originalBusiness[table] != researchBusiness(t, s)[table] {
			t.Fatal("rebase changed original", table)
		}
	}
	var historical []byte
	if e = s.Pool.QueryRow(ctx, `SELECT working_state FROM research_method_revisions WHERE invocation_id=$1 AND revision=$2`, id, old.Revision).Scan(&historical); e != nil {
		t.Fatal(e)
	}
	var h domain.ResearchMethodWorkingStateV1
	if e = json.Unmarshal(historical, &h); e != nil || !reflect.DeepEqual(h, old.Working) {
		t.Fatal("old complete state changed", e)
	}
	before := researchBusiness(t, s)
	got, e := s.ResearchMethodRefreshReceipt(ctx, p, pr.ID, pr.BranchID, id, req.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, rc[0]) || string(marshalJSON(got)) != string(marshalJSON(rc[0])) || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("GET original not exact or wrote", e)
	}
	if e = s.CheckResearchMethodRefreshRead(ctx, p, pr.ID, pv); e != nil {
		t.Fatal(e)
	}
	// Reusing the old Script is an explicit author action after new human gates.
	researchRefreshReconfirmOutline(t, s, p, pr, id)
	r = researchReadRecord(t, s, p, pr, id)
	pin := old.Working.Draft.Text
	ids := []string{}
	for _, b := range pin.Document.Blocks {
		ids = append(ids, b.ID)
	}
	imp := domain.ResearchMethodRefreshRequestV1{Action: researchRefreshAction(r, pr.BranchID), Kind: "text.import", Text: &domain.ResearchMethodTextImportV1{Kind: "article", ScriptID: pin.ScriptID, Revision: pin.Revision, SHA256: pin.SHA256, Sections: []domain.ResearchMethodSectionBlocksV1{{SectionID: r.Working.Outline.Sections[0].ID, BlockIDs: ids}}}, Confirmed: true, Reason: "显式重新采用原稿，论断标注与全文尚需重新审阅"}
	before = researchBusiness(t, s)
	ip, e := s.PreviewResearchMethodRefresh(ctx, p, pr.ID, imp)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) || !reflect.DeepEqual(ip.Imported, &pin) || ip.After.DraftReview != nil {
		t.Fatal("import preview not actual read")
	}
	ir, e := s.CommitResearchMethodRefresh(ctx, p, pr.ID, ip)
	if e != nil || ir.State != "applied" {
		t.Fatal(e, ir)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if r.Working.Draft == nil || !reflect.DeepEqual(r.Working.Draft.Text, pin) || r.Working.DraftReview != nil || len(r.Working.Translations) != 0 {
		t.Fatal("import silently approved or inherited old translations")
	}
	for _, table := range []string{"script_documents", "script_revisions", "creative_entities", "commands"} {
		if originalBusiness[table] != researchBusiness(t, s)[table] {
			t.Fatal("import changed actual original", table)
		}
	}
	// Method-only import does not register, adopt or schedule any media.
	var runs int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 1 {
		t.Fatal("new run", e, runs)
	}
	other := p
	other.UserID = domain.ID()
	if _, e = s.ResearchMethodRefreshReceipt(ctx, other, pr.ID, pr.BranchID, id, imp.Action.MessageID); e == nil {
		t.Fatal("other actor")
	}
}

func TestResearchMethodRefreshPGActualOutsideEditStaleAndBudgetFailClosed(t *testing.T) {
	s, p, pr, id, _ := researchTranslationTextFixture(t)
	ctx := context.Background()
	r := researchReadRecord(t, s, p, pr, id)
	pin := r.Working.Draft.Text
	blocks := append([]domain.ScriptBlock{}, pin.Document.Blocks...)
	blocks[0].Text += " 外部作者补写😀原UUID 8b128140-f789-4f13-b5f1-b2c27da6eb90。"
	entity := domain.ResearchMethodDerivedID(pin.ScriptID, "entity", "article")
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "script.save", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{pin.ScriptID: pin.Revision}, Payload: marshalJSON(domain.Row{"id": pin.ScriptID, "blocks": blocks, "scenes": pin.Document.Scenes})}
	entityRow, e := one(ctx, s.Pool, "creative_entities", entity, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	c.ExpectedRevisions[entity] = int64(domain.Number(entityRow, "revision"))
	if _, e := s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	row, e := one(ctx, s.Pool, "script_documents", pin.ScriptID, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := decodeScript(row)
	if e != nil {
		t.Fatal(e)
	}
	imp := domain.ResearchMethodRefreshRequestV1{Action: researchRefreshAction(r, pr.BranchID), Kind: "text.import", Text: &domain.ResearchMethodTextImportV1{Kind: "article", ScriptID: pin.ScriptID, Revision: int64(domain.Number(row, "revision")), SHA256: domain.ResearchMethodDocumentSHA256V1(doc), Sections: r.Working.Draft.Sections}, Confirmed: true, Reason: "读取实际外部修改，保留全文原字节并重新审阅"}
	before := researchBusiness(t, s)
	pv, e := s.PreviewResearchMethodRefresh(ctx, p, pr.ID, imp)
	if e != nil {
		t.Fatal(e)
	}
	if pv.After.Draft.Text.Document.Blocks[0].Text != blocks[0].Text || pv.After.DraftReview != nil || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("actual imported text changed")
	}
	bad := imp
	bad.Text = &domain.ResearchMethodTextImportV1{Kind: "article", ScriptID: domain.ID(), Revision: imp.Text.Revision, SHA256: imp.Text.SHA256, Sections: imp.Text.Sections}
	if _, e = s.PreviewResearchMethodRefresh(ctx, p, pr.ID, bad); errorCode(e) != "research_text_scope_conflict" {
		t.Fatal("unrelated Script", e)
	}
	bad = imp
	cp := *imp.Text
	cp.Revision--
	bad.Text = &cp
	if _, e = s.PreviewResearchMethodRefresh(ctx, p, pr.ID, bad); errorCode(e) != "research_draft_stale" {
		t.Fatal("stale revision", e)
	}
	// Real original edit races the accepted preview. Rejection does not overwrite
	// the newer head or charge the planned operation, and survives lost response.
	blocks = append([]domain.ScriptBlock{}, doc.Blocks...)
	blocks[0].Text += " 又一次明确改稿。"
	c.CommandID = domain.ID()
	c.CorrelationID = domain.ID()
	c.ExpectedRevisions[pin.ScriptID] = imp.Text.Revision
	c.Payload = marshalJSON(domain.Row{"id": pin.ScriptID, "blocks": blocks, "scenes": doc.Scenes})
	entityRow, e = one(ctx, s.Pool, "creative_entities", entity, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	c.ExpectedRevisions[entity] = int64(domain.Number(entityRow, "revision"))
	if _, e = s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	beforeRecord := researchReadRecord(t, s, p, pr, id)
	before = researchBusiness(t, s)
	rc, e := s.CommitResearchMethodRefresh(ctx, p, pr.ID, pv)
	if e != nil || rc.State != "rejected" || rc.Code != "research_draft_stale" {
		t.Fatal(e, rc)
	}
	after := researchReadRecord(t, s, p, pr, id)
	if beforeRecord.Revision != after.Revision || beforeRecord.WorkingDigest != after.WorkingDigest || beforeRecord.UsedBudget != after.UsedBudget {
		t.Fatal("stale import changed original method state")
	}
	for _, table := range []string{"script_documents", "script_revisions", "creative_entities", "commands"} {
		if before[table] != researchBusiness(t, s)[table] {
			t.Fatal("stale import changed original", table)
		}
	}
	got, e := s.ResearchMethodRefreshReceipt(ctx, p, pr.ID, pr.BranchID, id, imp.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, rc) {
		t.Fatal("lost response", e)
	}
	changed := pv
	changed.Request.Reason = "同ID换入另一理由"
	changed.Digest = ""
	changed.Digest = Hash(string(marshalJSON(changed)))
	if _, e = s.CommitResearchMethodRefresh(ctx, p, pr.ID, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("identity reused", e)
	}
	// Fill only the remaining local budget with real explicit human edits.
	for after.UsedBudget.LocalOperations < after.InitialPlan.Input.Budget.MaxLocalOperations {
		edit := researchClaimsRequest(id, pr.BranchID, after.CurrentPlan)
		edit.Action = researchRefreshAction(after, pr.BranchID)
		ep, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, edit)
		if e != nil {
			t.Fatal(e)
		}
		if rc, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, ep); e != nil || rc.State != "applied" {
			t.Fatal(e, rc)
		}
		after = researchReadRecord(t, s, p, pr, id)
	}
	req := researchRefreshSourceRequest(after, pr.BranchID)
	before = researchBusiness(t, s)
	if _, e = s.PreviewResearchMethodRefresh(ctx, p, pr.ID, req); errorCode(e) != "research_budget_exhausted" {
		t.Fatal("budget", e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("exhausted preview wrote")
	}
}
