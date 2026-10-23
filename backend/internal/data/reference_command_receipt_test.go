package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func referenceReceiptCommand(t *testing.T, s *Store, p Principal, project domain.Project, kind, binding, source, take string, bindingRevision int64) domain.Command {
	t.Helper()
	var sourceRevision int64
	if err := s.Pool.QueryRow(context.Background(), `SELECT revision FROM creative_entities WHERE id=$1`, source).Scan(&sourceRevision); err != nil {
		t.Fatal(err)
	}
	if kind == "reference.delete" {
		return envelope(p, project, kind, domain.Row{"id": binding}, []string{source}, map[string]int64{binding: bindingRevision})
	}
	spec := domain.ReferenceSpec{SourceEntityID: source, Name: "项目参考 · 原件", Role: "object", VersionPolicy: "fixed", TakeID: take, SourceRevision: sourceRevision, Polarity: "include", Origin: "manual", Status: "confirmed", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	expected := map[string]int64{source: sourceRevision}
	if bindingRevision > 0 {
		expected[binding] = bindingRevision
	}
	return envelope(p, project, kind, domain.Row{"id": binding, "spec": asRow(spec)}, []string{source}, expected)
}

func TestReferenceCommandReceiptSurvivesLaterSourceUpdateAndRemoval(t *testing.T) {
	s, p, project, source, takes := completeCommandFixture(t)
	ctx := context.Background()
	binding := domain.ID()
	original := referenceReceiptCommand(t, s, p, project, "reference.bind", binding, source, takes[0], 0)
	original.CorrelationID = "lost response <original> 原请求"
	accepted, err := s.Execute(ctx, p, original)
	if err != nil {
		t.Fatal(err)
	}
	// The original POST response is deliberately not used to restore the UI.
	updated := referenceReceiptCommand(t, s, p, project, "reference.update", binding, source, takes[1], 1)
	updateResult, err := s.Execute(ctx, p, updated)
	if err != nil {
		t.Fatal(err)
	}
	removed := referenceReceiptCommand(t, s, p, project, "reference.delete", binding, source, "", 2)
	deleteResult, err := s.Execute(ctx, p, removed)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command domain.Command
		result  domain.Result
	}{{original, accepted}, {updated, updateResult}, {removed, deleteResult}} {
		receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, tc.command.CommandID)
		if err != nil || receipt.State != "accepted" || receipt.Request == nil || receipt.Result == nil {
			t.Fatalf("original %s receipt: %+v %v", tc.command.Type, receipt, err)
		}
		if !reflect.DeepEqual(tc.result, *receipt.Result) || !sameTextRevisionJSON(marshalJSON(tc.command), marshalJSON(*receipt.Request)) || Hash(receipt.CanonicalRequest) != receipt.RequestHash {
			t.Fatalf("%s receipt replaced the immutable original request/result", tc.command.Type)
		}
		if receipt.Identity.CommandID != tc.command.CommandID || receipt.Identity.ProjectID != project.ID || receipt.Identity.BranchID != project.BranchID || receipt.Identity.WorkspaceID != p.WorkspaceID {
			t.Fatal("original receipt identity changed", receipt.Identity)
		}
	}
	after, err := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("receipt reads changed current binding or project state", err)
	}
	var commandCount, runCount, selected int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE type LIKE 'reference.%'`).Scan(&commandCount); err != nil || commandCount != 3 {
		t.Fatal("receipt read resubmitted reference commands", commandCount, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1 AND selected`, source).Scan(&selected); err != nil || selected != 0 {
		t.Fatal("reference receipt adopted a Take", selected, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runCount); err != nil || runCount != 0 {
		t.Fatal("reference recovery created a Run", runCount, err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommandReceipt(ctx, p, project.ID, project.BranchID, original.CommandID); errorCode(err) != "not_found" {
		t.Fatal("revoked member could read an original command", err)
	}
}

func TestReferenceCommandRejectedReceiptKeepsExactOriginalIdentity(t *testing.T) {
	s, p, project, source, takes := completeCommandFixture(t)
	ctx := context.Background()
	binding := domain.ID()
	accepted := referenceReceiptCommand(t, s, p, project, "reference.bind", binding, source, takes[0], 0)
	if _, err := s.Execute(ctx, p, accepted); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"reference.bind", "reference.update", "reference.delete"} {
		t.Run(kind, func(t *testing.T) {
			id := binding
			if kind == "reference.bind" {
				id = domain.ID()
			}
			command := referenceReceiptCommand(t, s, p, project, kind, id, source, takes[1], 1)
			if kind == "reference.bind" {
				command.ExpectedRevisions[source] = 0
			} else {
				command.ExpectedRevisions[id] = 0
			}
			if _, err := s.Execute(ctx, p, command); errorCode(err) != "command_rejected" {
				t.Fatal("reference refusal was not retained", err)
			}
			receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, command.CommandID)
			if err != nil || receipt.State != "rejected" || receipt.Code != "revision_conflict" || receipt.Request == nil || receipt.Result != nil || Hash(receipt.CanonicalRequest) != receipt.RequestHash || !sameTextRevisionJSON(marshalJSON(command), marshalJSON(*receipt.Request)) {
				t.Fatal("exact rejected receipt unavailable", receipt, err)
			}
			if _, err = s.Execute(ctx, p, command); errorCode(err) != "command_rejected" {
				t.Fatal("same rejected identity did not retain its refusal", err)
			}
			changed := command
			changed.ExpectedRevisions = map[string]int64{source: 1, id: 1}
			if _, err = s.Execute(ctx, p, changed); errorCode(err) != "idempotency_conflict" {
				t.Fatal("same rejected identity accepted changed parameters", err)
			}
		})
	}
}

func TestReferenceCommandSourceChangedRejectionIsDurableWithoutPreflightWrite(t *testing.T) {
	s, p, project, source, takes := completeCommandFixture(t)
	ctx := context.Background()
	command := referenceReceiptCommand(t, s, p, project, "reference.bind", domain.ID(), source, takes[0], 0)
	var body domain.Row
	if err := json.Unmarshal(command.Payload, &body); err != nil {
		t.Fatal(err)
	}
	spec := body["spec"].(map[string]any)
	spec["sourceRevision"] = domain.Number(spec, "sourceRevision") + 1
	command.Payload = marshalJSON(body)
	if _, err := s.RequiredEditLeases(ctx, p, command); errorCode(err) != "source_changed" {
		t.Fatal("expected fresh preflight source rejection", err)
	}
	var count int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, command.CommandID).Scan(&count); err != nil || count != 0 {
		t.Fatal("preflight retained a business rejection", count, err)
	}
	if _, err := s.Execute(ctx, p, command); errorCode(err) != "command_rejected" {
		t.Fatal("source_changed was not durably rejected", err)
	}
	receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, command.CommandID)
	if err != nil || receipt.State != "rejected" || receipt.Code != "source_changed" || receipt.Request == nil || !sameTextRevisionJSON(marshalJSON(command), marshalJSON(receipt.Request)) {
		t.Fatal("original source refusal missing", receipt, err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommandReceipt(ctx, p, project.ID, project.BranchID, command.CommandID); errorCode(err) != "not_found" {
		t.Fatal("revoked member read a rejected request", err)
	}
}

func TestLegacyReferenceBoardDeletionReceiptRemainsOriginalAfterLaterSourceChange(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	source, asset, take := domain.ID(), domain.ID(), domain.ID()
	create := envelope(p, project, "entity.create", domain.Row{"id": source, "type": "reference", "title": "旧入口参考图", "content": "原图说明", "properties": domain.Row{"tags": []string{"orafo:reference"}}, "x": -100000, "y": -100000}, []string{source}, nil)
	if _, err := s.Execute(ctx, p, create); err != nil {
		t.Fatal(err)
	}
	imported := envelope(p, project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "original.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("b", 64), "storage_key": "synthetic/" + asset, "width": 3, "height": 2}, "take": domain.Row{"id": take, "entity_id": source, "asset_id": asset, "label": "原始参考候选"}}, []string{source}, nil)
	if _, err := executeWithEditLeases(t, s, ctx, p, imported); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, p, completeAdopt(t, s, p, project, source, take)); err != nil {
		t.Fatal(err)
	}
	var board string
	var boardRevision, sourceRevision int64
	if err := s.Pool.QueryRow(ctx, `SELECT b.id::text,b.revision,e.revision FROM board_items b JOIN creative_entities e ON e.id=b.entity_id WHERE e.id=$1`, source).Scan(&board, &boardRevision, &sourceRevision); err != nil {
		t.Fatal(err)
	}
	deleted := envelope(p, project, "board.item.delete", domain.Row{"id": board}, []string{source}, map[string]int64{board: boardRevision})
	result, err := s.Execute(ctx, p, deleted)
	if err != nil {
		t.Fatal(err)
	}
	// Discard the response and change the source before querying the old result.
	changed := envelope(p, project, "entity.update", domain.Row{"id": source, "title": "后来的参考说明", "content": "新说明"}, []string{source}, map[string]int64{source: sourceRevision})
	if _, err = executeWithEditLeases(t, s, ctx, p, changed); err != nil {
		t.Fatal(err)
	}
	before, err := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, deleted.CommandID)
	if err != nil || receipt.State != "accepted" || receipt.Request == nil || receipt.Result == nil || !reflect.DeepEqual(result, *receipt.Result) || !sameTextRevisionJSON(marshalJSON(deleted), marshalJSON(receipt.Request)) || Hash(receipt.CanonicalRequest) != receipt.RequestHash {
		t.Fatal("original board deletion receipt changed with current source", receipt, err)
	}
	after, err := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("receipt read changed the current source", err)
	}
	var boardCount, selected, assets, runs int
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM board_items WHERE id=$1),(SELECT count(*) FROM takes WHERE id=$2 AND selected),(SELECT count(*) FROM assets WHERE id=$3),(SELECT count(*) FROM runtime_runs)`, board, take, asset).Scan(&boardCount, &selected, &assets, &runs); err != nil || boardCount != 0 || selected != 1 || assets != 1 || runs != 0 {
		t.Fatal("recovery changed board, original Take, asset, or Runs", boardCount, selected, assets, runs, err)
	}
	if _, err = s.CommandReceipt(ctx, p, project.ID, project.BranchID, create.CommandID); errorCode(err) != "idempotency_conflict" {
		t.Fatal("ordinary entity creation was added to complete recovery", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE commands SET command_request_json=NULL WHERE id=$1`, deleted.CommandID); err != nil {
		t.Fatal(err)
	}
	legacy, err := s.CommandReceipt(ctx, p, project.ID, project.BranchID, deleted.CommandID)
	if err != nil || legacy.State != "legacy_unverifiable" || legacy.Request != nil || legacy.Result != nil || legacy.RequestHash != "" {
		t.Fatal("old deletion without original text was inferred from today's board", legacy, err)
	}
}
