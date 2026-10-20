package httpapi

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestAssetCollectionsManagementHTTPReadOnlyRecovery(t *testing.T) {
	api, s, ss, pr, cookie := uploadFixture(t)
	ctx := context.Background()
	id := domain.ID()
	def := domain.CollectionDefinition{Version: 2, MemberKind: "asset", Name: "空集合", Mode: "manual", Match: "all", Rules: []domain.CollectionRule{}, PinnedIDs: []string{}, ExcludedIDs: []string{}, Order: []string{}}
	makeCommand := func(kind string, body domain.Row, rev map[string]int64) domain.Command {
		raw, _ := json.Marshal(body)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: ss.Principal.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: ss.Principal.UserID}, Payload: raw, ExpectedRevisions: rev, CorrelationID: domain.ID()}
	}
	for _, c := range []domain.Command{makeCommand("collection.create", domain.Row{"id": id, "definition": def}, nil)} {
		if _, e := s.Execute(ctx, ss.Principal, c); e != nil {
			t.Fatal(e)
		}
	}
	def.Name = "新名称"
	save := makeCommand("collection.save", domain.Row{"id": id, "definition": def}, map[string]int64{id: 1})
	if _, e := s.Execute(ctx, ss.Principal, save); e != nil {
		t.Fatal(e)
	}
	base := "/api/v1/projects/" + pr.ID + "/collections/" + id
	url := base + "/undo-preview?branchId=" + pr.BranchID + "&commandId=" + save.CommandID
	before, _ := s.Snapshot(ctx, ss.Principal, pr.ID)
	w := request(api, "GET", url, nil, cookie, "")
	asRow(t, w, 200)
	var preview domain.AssetCollectionUndoPreview
	if e := json.Unmarshal(w.Body.Bytes(), &preview); e != nil || !preview.CanUndo {
		t.Fatal("actual undo GET failed", e)
	}
	asRow(t, request(api, "GET", base+"/history?branchId="+pr.BranchID, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", "/api/v1/projects/"+pr.ID+"/collections/commands/"+domain.ID()+"?branchId="+pr.BranchID, nil, cookie, ""), 404)
	after, _ := s.Snapshot(ctx, ss.Principal, pr.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("GET preview/history/missing receipt mutated snapshot")
	}
	u := makeCommand("collection.undo", domain.Row{"commandId": save.CommandID, "digest": preview.Digest}, preview.ExpectedRevisions)
	body := httpLeaseCommand(t, api, cookie, ss.CSRFToken, u)
	asRow(t, request(api, "POST", "/api/v1/projects/"+pr.ID+"/commands", body, cookie, ss.CSRFToken), 200)
	// Discard the successful POST body; recover its authoritative result by GET.
	receipt := asRow(t, request(api, "GET", "/api/v1/projects/"+pr.ID+"/collections/commands/"+u.CommandID+"?branchId="+pr.BranchID, nil, cookie, ""), 200)
	if receipt["type"] != "collection.undo" || receipt["commandId"] != u.CommandID {
		t.Fatal("wrong original undo receipt", receipt)
	}
	state, _ := s.Snapshot(ctx, ss.Principal, pr.ID)
	archive := makeCommand("project.archive", domain.Row{"archived": true}, map[string]int64{pr.ID: state.Project.Revision})
	if _, e := s.Execute(ctx, ss.Principal, archive); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", url, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", base+"/history?branchId="+pr.BranchID, nil, cookie, ""), 200)
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", url, nil, cookie, ""), 200)
	u.CommandID = domain.ID()
	asRow(t, request(api, "POST", "/api/v1/projects/"+pr.ID+"/commands", u, cookie, ss.CSRFToken), 403)
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", url, nil, cookie, ""), 401)
}
