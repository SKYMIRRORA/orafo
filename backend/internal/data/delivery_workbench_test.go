package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
	"testing"
)

func TestDeliveryWorkbenchBriefOriginalReceiptAndAuthorityPG(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	brief, document := currentBrief(t, s, p, project)
	document.Deliverables = []domain.DeliverableRequirement{{ID: domain.ID(), Title: "固定说明", Role: "notes", Format: "txt", Required: true, Quantity: 1, Quality: "核对原说明", ApproverID: p.UserID, AssetIDs: []string{}}}
	command := envelope(p, project, "brief.updateDocument", domain.Row{"id": brief["id"], "document": document, "source": "普通交付工作台明确修订要求"}, nil, map[string]int64{domain.String(brief, "id"): int64(domain.Number(brief, "revision"))})
	result, e := s.Execute(ctx, p, command)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := s.DeliveryCommandReceipt(ctx, p, project.ID, project.BranchID, command.CommandID)
	if e != nil || receipt["state"] != "accepted" || receipt["type"] != "brief.updateDocument" || domain.String(domain.DecodeRow(receipt["result"]), "commandId") != result.CommandID {
		t.Fatalf("lost original brief preparation proof: %+v %v", receipt, e)
	}
	if Hash(domain.String(receipt, "canonicalRequest")) != domain.String(receipt, "requestHash") {
		t.Fatal("wrong original hash input")
	}
	replay, e := s.Execute(ctx, p, command)
	if e != nil || !replay.Replayed || replay.CommandID != result.CommandID {
		t.Fatal("brief preparation replay changed identity", e)
	}
	for _, scope := range [][2]string{{domain.ID(), project.BranchID}, {project.ID, domain.ID()}} {
		if _, e = s.DeliveryCommandReceipt(ctx, p, scope[0], scope[1], command.CommandID); e == nil {
			t.Fatal("foreign project/branch borrowed original receipt")
		}
	}
	viewer := collabMember(t, s, p, "viewer")
	if _, e = s.DeliveryCommandReceipt(ctx, viewer, project.ID, project.BranchID, command.CommandID); e != nil {
		t.Fatal("read-only authorized member lost original project brief proof", e)
	}
	var canonical string
	if e = s.Pool.QueryRow(ctx, `SELECT delivery_request_json FROM commands WHERE id=$1`, command.CommandID).Scan(&canonical); e != nil {
		t.Fatal(e)
	}
	var tampered domain.Command
	if json.Unmarshal([]byte(canonical), &tampered) != nil {
		t.Fatal("invalid fixture canonical")
	}
	tampered.Actor.ID = viewer.UserID
	wrong := string(marshalJSON(tampered))
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=$2,request_hash=$3 WHERE id=$1`, command.CommandID, wrong, Hash(wrong)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DeliveryCommandReceipt(ctx, p, project.ID, project.BranchID, command.CommandID); errorCode(e) != "delivery_receipt_unavailable" {
		t.Fatalf("hash-consistent wrong actor accepted: %v", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=$2,request_hash=$3 WHERE id=$1`, command.CommandID, canonical, Hash(canonical)); e != nil {
		t.Fatal(e)
	}
	ordinary := envelope(p, project, "entity.create", domain.Row{"id": domain.ID(), "type": "note", "title": "不扩成所有命令回执"}, nil, nil)
	if _, e = s.Execute(ctx, p, ordinary); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DeliveryCommandReceipt(ctx, p, project.ID, project.BranchID, ordinary.CommandID); errorCode(e) != "not_found" {
		t.Fatalf("unrelated command was added to delivery journal: %v", e)
	}
	assertConstraint := func(commandID, text string) {
		t.Helper()
		_, err := s.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=$2 WHERE id=$1`, commandID, text)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" || pg.ConstraintName != "commands_delivery_request" {
			t.Fatalf("original delivery request constraint weakened: %v", err)
		}
	}
	assertConstraint(ordinary.CommandID, string(marshalJSON(ordinary)))
	withProof := domain.DecodeRow(command)
	withProof["editLeases"] = []any{}
	assertConstraint(command.CommandID, string(marshalJSON(withProof)))
	assertConstraint(command.CommandID, "[]")
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now(),revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, viewer.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.DeliveryCommandReceipt(ctx, viewer, project.ID, project.BranchID, command.CommandID); e == nil {
		t.Fatal("revoked member recovered private project proof")
	}
}
