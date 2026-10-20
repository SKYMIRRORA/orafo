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

func researchHTTPRefreshPath(t *testing.T, f assetSearchHTTPFixture, run, branch, id string) {
	t.Helper()
	ctx := context.Background()
	q := "?branchId=" + branch
	var projection harness.ResearchMethodProjectionV1
	read := func() {
		t.Helper()
		before := researchHTTPHashes(t, f)
		researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "")
		assertResearchHTTPReviewContext(t, projection)
		if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("review-context GET after source/import changed original rows")
		}
	}
	read()
	action := func() domain.ResearchMethodActionV1 {
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: branch, ExpectedRevision: projection.Record.Revision, SourcesDigest: projection.Record.CurrentPlan.SourcesDigest}
	}
	draft := projection.Record.Working.Draft
	pin := draft.Text
	var entity string
	var entityRevision int64
	if e := f.store.Pool.QueryRow(ctx, `SELECT e.id,e.revision FROM creative_entities e JOIN script_documents d ON d.entity_id=e.id WHERE d.id=$1`, pin.ScriptID).Scan(&entity, &entityRevision); e != nil {
		t.Fatal(e)
	}
	blocks := append([]domain.ScriptBlock{}, pin.Document.Blocks...)
	blocks[0].Text += " 在原编辑器补写1.50😀，仍保留限制。"
	body, _ := json.Marshal(domain.Row{"id": pin.ScriptID, "blocks": blocks, "scenes": pin.Document.Scenes})
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "script.save", Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{pin.ScriptID: pin.Revision, entity: entityRevision}, Payload: body}
	if _, e := f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	var rev int64
	if e := f.store.Pool.QueryRow(ctx, `SELECT document,revision FROM script_documents WHERE id=$1`, pin.ScriptID).Scan(&raw, &rev); e != nil {
		t.Fatal(e)
	}
	var doc domain.ScriptDocument
	if e := json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	in := domain.ResearchMethodRefreshRequestV1{Action: action(), Kind: "text.import", Text: &domain.ResearchMethodTextImportV1{Kind: "article", ScriptID: pin.ScriptID, Revision: rev, SHA256: domain.ResearchMethodDocumentSHA256V1(doc), Sections: draft.Sections}, Confirmed: true, Reason: "明确导入原编辑器实际修订，全文和转译重新核对"}
	researchHTTPCurrentScriptPin(t, f, run, in, pin)
	execute := func(in domain.ResearchMethodRefreshRequestV1, name string) {
		t.Helper()
		before := researchHTTPHashes(t, f)
		var plan data.ResearchMethodRefreshPlanV1
		researchHTTPDecode(t, f, "POST", run+"/refresh-preview", in, &plan, "http-refresh-"+name+"-preview")
		if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("refresh preview writes")
		}
		var rc data.ResearchMethodRefreshReceiptV1
		b := researchHTTPDecode(t, f, "POST", run+"/refresh", plan, &rc, "http-refresh-"+name+"-applied")
		if rc.State != "applied" {
			t.Fatal(rc)
		}
		before = researchHTTPHashes(t, f)
		if !bytes.Equal(b, researchHTTPDecode(t, f, "GET", run+"/receipts/refresh/"+in.Action.MessageID+q, nil, nil, "http-refresh-"+name+"-get")) || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
			t.Fatal("refresh GET differs/writes")
		}
		read()
	}
	execute(in, "import")
	if projection.Record.Working.DraftReview != nil || len(projection.Record.Working.TranslationReviews) != 0 || projection.Record.Working.Draft.Text.Document.Blocks[0].Text != blocks[0].Text {
		t.Fatal("import auto-approved or changed actual author text")
	}
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "作者明确补充的观察原件", Kind: "provided-text", Selection: domain.ResearchMethodSourceRangeV1{Kind: "full"}, Provided: &domain.ResearchMethodProvidedTextV1{Text: "这里保留原1.50😀，不宣称独立事实核验。", Locator: "合成课堂原件"}}
	in = domain.ResearchMethodRefreshRequestV1{Action: action(), Kind: "sources.rebase", Sources: &domain.ResearchMethodSourceRebaseV1{Sources: []domain.ResearchMethodSourceRefV1{ref}}, Confirmed: true, Reason: "明确换入资料并重新核对下游，保留旧稿"}
	execute(in, "sources")
	if len(projection.Record.Working.Claims) != 0 || projection.Record.Working.Draft != nil || projection.Record.CurrentPlan.Input.Budget != projection.Record.InitialPlan.Input.Budget {
		t.Fatal("source rebase approval or budget")
	}
	var missing data.ResearchMethodRefreshReceiptV1
	before := researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "GET", run+"/receipts/refresh/"+domain.ID()+q, nil, &missing, "http-refresh-not-found")
	if missing.State != "not_found" {
		t.Fatal(missing)
	}
	var index harness.ResearchMethodRecordIndexV1
	researchHTTPDecode(t, f, "GET", run+"/records"+q, nil, &index, "http-refresh-records")
	researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "http-refresh-projection")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("history read writes")
	}
	if request(f.api, "GET", run+"/receipts/refresh/"+in.Action.MessageID+q, nil, nil, "").Code == 200 {
		t.Fatal("unauthenticated refresh receipt")
	}
}
