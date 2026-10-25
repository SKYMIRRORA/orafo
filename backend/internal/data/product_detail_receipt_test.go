package data

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/domain"
)

func TestProductDetailReceiptPGOriginalSaveConfirmAndLaterEdits(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "product")
	doc := domain.ID()
	body := domain.DetailBody{SchemaVersion: 1, Name: "已核原商品资料", SourceNature: "recorded", SourceNote: "作者核对原包装", Fields: map[string]domain.DetailValue{}}
	for _, f := range domain.DetailFields("product", "identity") {
		body.Fields[f.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	body.Fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "350 mL"}
	save := envelope(p, pr, "entityDetails.save", domain.Row{"id": doc, "entityId": entity, "kind": "identity", "body": body}, []string{entity}, nil)
	saved, err := s.Execute(ctx, p, save)
	if err != nil {
		t.Fatal(err)
	}
	original, err := s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, save.CommandID)
	if err != nil || original.State != "accepted" || original.Request == nil || original.Request.CommandID != save.CommandID || original.Result.EventID != saved.EventID {
		t.Fatalf("save receipt: %+v %v", original, err)
	}
	if _, err = s.ProductCreateCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, save.CommandID); errorCode(err) != "idempotency_conflict" {
		t.Fatal("create endpoint accepted details", err)
	}
	var version string
	var revision int64
	if err = s.Pool.QueryRow(ctx, `SELECT draft_version_id::text,revision FROM entity_detail_documents WHERE id=$1`, doc).Scan(&version, &revision); err != nil {
		t.Fatal(err)
	}
	confirm := envelope(p, pr, "entityDetails.confirm", domain.Row{"id": doc, "versionId": version, "reason": "明确核对事实"}, []string{entity}, map[string]int64{doc: revision})
	confirmed, err := s.Execute(ctx, p, confirm)
	if err != nil {
		t.Fatal(err)
	}
	cr, err := s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, confirm.CommandID)
	if err != nil || cr.State != "accepted" || cr.Result.EventID != confirmed.EventID {
		t.Fatalf("confirm receipt: %+v %v", cr, err)
	}
	if _, err = s.Execute(ctx, p, confirm); err != nil {
		t.Fatal("same original replay", err)
	}
	before, _ := json.Marshal(original)
	current := detailDocTest(t, s, p, pr, entity, doc)
	body.Fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "400 mL"}
	edit := envelope(p, pr, "entityDetails.save", domain.Row{"id": doc, "entityId": entity, "kind": "identity", "body": body}, []string{entity}, map[string]int64{doc: int64(domain.Number(current, "revision"))})
	if _, err = s.Execute(ctx, p, edit); err != nil {
		t.Fatal(err)
	}
	after, err := s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, save.CommandID)
	encoded, _ := json.Marshal(after)
	if err != nil || string(before) != string(encoded) {
		t.Fatal("later head changed original receipt", err)
	}
	// Removing the current projection must not erase original operation proof.
	if _, err = s.Pool.Exec(ctx, `UPDATE entity_detail_documents SET draft_version_id=NULL,confirmed_version_id=NULL WHERE id=$1;`, doc); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"entity_detail_decisions", "entity_detail_versions", "entity_detail_documents"} {
		column := "document_id"
		if table == "entity_detail_documents" {
			column = "id"
		}
		if _, err = s.Pool.Exec(ctx, "DELETE FROM "+table+" WHERE "+column+"=$1", doc); err != nil {
			t.Fatal(err)
		}
	}
	after, err = s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, confirm.CommandID)
	if err != nil || after.State != "accepted" {
		t.Fatal("deleted projection lost original proof", err)
	}
	missing, err := s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, domain.ID())
	if err != nil || missing.State != "not_found" || missing.Request != nil {
		t.Fatal("absence guessed success", missing, err)
	}
	if _, err = s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, domain.ID(), save.CommandID); errorCode(err) != "idempotency_conflict" {
		t.Fatal("other product read receipt", err)
	}
}

func TestProductDetailReceiptPGRejectedCASAndReadOnlyRecovery(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "product")
	body := domain.DetailBody{SchemaVersion: 1, Name: "商品", SourceNature: "recorded", SourceNote: "作者", Fields: map[string]domain.DetailValue{}}
	for _, f := range domain.DetailFields("product", "identity") {
		body.Fields[f.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	doc := domain.ID()
	_ = saveDetailTest(t, s, p, pr, entity, doc, "identity", body, 0)
	body.Fields["model"] = domain.DetailValue{Knowledge: "known", Value: "A2"}
	c := envelope(p, pr, "entityDetails.save", domain.Row{"id": doc, "entityId": entity, "kind": "identity", "body": body}, []string{entity}, map[string]int64{doc: 999})
	if _, err := s.Execute(ctx, p, c); errorCode(err) != "command_rejected" {
		t.Fatal("expected canonical rejection", err)
	}
	r, err := s.ProductDetailCommandReceipt(ctx, p, pr.ID, pr.BranchID, entity, c.CommandID)
	if err != nil || r.State != "rejected" || r.Code != "revision_conflict" || r.Request == nil {
		t.Fatalf("rejected: %+v %v", r, err)
	}
	if _, err = s.Execute(ctx, p, c); errorCode(err) != "command_rejected" {
		t.Fatal("replay must retain rejection", err)
	}
	viewer := p
	viewer.Role = "viewer"
	if _, err = s.ProductDetailCommandReceipt(ctx, viewer, pr.ID, pr.BranchID, entity, c.CommandID); err != nil {
		t.Fatal("own read-only recovery", err)
	}
	var n int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_detail_versions WHERE document_id=$1`, doc).Scan(&n); err != nil || n != 1 {
		t.Fatal("recovery wrote another version", n, err)
	}
}
