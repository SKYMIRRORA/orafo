package data

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func assetCollectionState(t *testing.T, s *Store, p Principal, pr domain.Project, id string) (domain.Row, domain.CollectionDefinition) {
	t.Helper()
	r, e := assetCollectionRow(context.Background(), s.Pool, pr.ID, pr.BranchID, id, false)
	if e != nil {
		t.Fatal(e)
	}
	d, e := collectionDefinition(r)
	if e != nil {
		t.Fatal(e)
	}
	return r, d
}

func saveAssetCollectionFixture(t *testing.T, s *Store, p Principal, pr domain.Project, id string, change func(*domain.CollectionDefinition)) domain.Command {
	t.Helper()
	r, d := assetCollectionState(t, s, p, pr, id)
	change(&d)
	c := envelope(p, pr, "collection.save", domain.Row{"id": id, "definition": d}, nil, map[string]int64{id: int64(domain.Number(r, "revision"))})
	if _, e := s.Execute(context.Background(), p, c); e != nil {
		t.Fatal(e)
	}
	return c
}

func collectionUndoEnvelope(p Principal, pr domain.Project, v domain.AssetCollectionUndoPreview) domain.Command {
	return envelope(p, pr, "collection.undo", domain.Row{"commandId": v.CommandID, "digest": v.Digest}, nil, v.ExpectedRevisions)
}

func TestAssetCollectionsManagementGuardedUndoHistoryReceipt(t *testing.T) {
	s, p, pr, ids, id := assetOrgFixture(t)
	ctx := context.Background()
	rules := assetRules()
	rules.Collection = domain.AssetCollectionRule{Mode: "add", ID: id}
	organizeFixture(t, s, p, pr, ids, rules)
	before, _ := s.Snapshot(ctx, p, pr.ID)
	cmd := saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Name = "开场参考"; d.Description = "仅修改集合资料" })
	preview, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, cmd.CommandID)
	if e != nil || !preview.CanUndo || preview.CurrentRevision != 3 || preview.OriginalAfterRevision != 3 {
		t.Fatal("wrong management preview", e, preview)
	}
	unchanged, _ := s.Snapshot(ctx, p, pr.ID)
	again, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, cmd.CommandID)
	if e != nil || again.Digest != preview.Digest {
		t.Fatal("unstable preview", e)
	}
	afterRead, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(unchanged, afterRead) {
		t.Fatal("read preview mutated state")
	}
	bad := collectionUndoEnvelope(p, pr, preview)
	bad.Payload = json.RawMessage(`{"commandId":"` + cmd.CommandID + `","digest":"forged"}`)
	if _, e = s.Execute(ctx, p, bad); errorCode(e) != "revision_conflict" {
		t.Fatal("forged digest accepted", e)
	}
	u := collectionUndoEnvelope(p, pr, preview)
	result, e := s.Execute(ctx, p, u)
	if e != nil {
		t.Fatal(e)
	}
	replayed, e := s.Execute(ctx, p, u)
	if e != nil || !replayed.Replayed || replayed.EventID != result.EventID {
		t.Fatal("undo replay changed result", e)
	}
	r, d := assetCollectionState(t, s, p, pr, id)
	if d.Name != "素材集合" || d.Description != "" || int64(domain.Number(r, "revision")) != 4 {
		t.Fatal("inverse failed to create next revision", r)
	}
	if _, e = s.CollectionCommandReceipt(ctx, p, pr.ID, pr.BranchID, u.CommandID); e != nil {
		t.Fatal("undo receipt inaccessible", e)
	}
	h, e := s.AssetCollectionHistory(ctx, p, pr.ID, pr.BranchID, id, "")
	if e != nil {
		t.Fatal(e)
	}
	items := h["items"].([]domain.Row)
	if len(items) != 4 || items[0]["commandId"] != u.CommandID {
		t.Fatal("durable scoped history missing", items)
	}
	if items[2]["source"] != "membershipBatch" {
		t.Fatal("precise member history lost its different undo contract", items[2])
	}
	final, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before.Assets, final.Assets) || !reflect.DeepEqual(before.AssetMetadata, final.AssetMetadata) || !reflect.DeepEqual(before.Entities, final.Entities) || !reflect.DeepEqual(before.Takes, final.Takes) || !reflect.DeepEqual(before.BoardItems, final.BoardItems) || !reflect.DeepEqual(before.Clips, final.Clips) {
		t.Fatal("management changed original media or work")
	}
	already, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, cmd.CommandID)
	if e != nil || already.CanUndo || already.UndoneBy != u.CommandID {
		t.Fatal("undone marker not atomic", e, already)
	}
}

func TestAssetCollectionsManagementSameValueABANeverRebases(t *testing.T) {
	s, p, pr, _, id := assetOrgFixture(t)
	ctx := context.Background()
	original := saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Name = "甲" })
	old, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, original.CommandID)
	if e != nil || !old.CanUndo {
		t.Fatal(e)
	}
	saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Name = "乙" })
	saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Name = "甲" })
	current, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, original.CommandID)
	if e != nil || current.CanUndo || current.CurrentRevision != 4 || current.OriginalAfterRevision != 2 {
		t.Fatal("ABA escaped revision guard", e, current)
	}
	before, _ := s.Snapshot(ctx, p, pr.ID)
	for _, preview := range []domain.AssetCollectionUndoPreview{old, current} {
		if _, e = s.Execute(ctx, p, collectionUndoEnvelope(p, pr, preview)); errorCode(e) != "undo_conflict" {
			t.Fatal("stale or refreshed ABA inverse applied", e)
		}
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("conflict partially changed state")
	}
}

func TestAssetCollectionsManagementGenericUndoRejectsWholeLegacyCommand(t *testing.T) {
	s, p, pr, _, id := assetOrgFixture(t)
	ctx := context.Background()
	h, e := s.AssetCollectionHistory(ctx, p, pr.ID, pr.BranchID, id, "")
	if e != nil {
		t.Fatal(e)
	}
	createID := domain.String(h["items"].([]domain.Row)[0], "commandId")
	save := saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Name = "旧管理命令" })
	r, _ := assetCollectionState(t, s, p, pr, id)
	archive := envelope(p, pr, "collection.archive", domain.Row{"id": id, "archived": true}, nil, map[string]int64{id: int64(domain.Number(r, "revision"))})
	if _, e = s.Execute(ctx, p, archive); e != nil {
		t.Fatal(e)
	}
	for _, command := range []string{createID, save.CommandID, archive.CommandID} {
		if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": command}, nil, nil)); errorCode(e) != "asset_collection_undo_required" {
			t.Fatal("legacy v2 bypass", e)
		}
	}
	// Synthetic legacy multi-resource record: generic undo iterates backwards,
	// so the unrelated entity would be removed before reaching the collection.
	entityID := createEntity(t, s, p, pr)
	entity, e := one(ctx, s.Pool, "creative_entities", entityID, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT changes FROM commands WHERE id=$1`, save.CommandID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var changes []domain.Change
	if e = json.Unmarshal(raw, &changes); e != nil {
		t.Fatal(e)
	}
	changes = append(changes, domain.Change{ResourceType: "entity", ResourceID: entityID, After: entity, Fields: []string{"*"}})
	raw, _ = json.Marshal(changes)
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET changes=$2,type='entity.create' WHERE id=$1`, save.CommandID, raw); e != nil {
		t.Fatal(e)
	}
	before, _ := s.Snapshot(ctx, p, pr.ID)
	if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": save.CommandID}, nil, nil)); errorCode(e) != "asset_collection_undo_required" {
		t.Fatal("mixed command bypassed whole-command guard", e)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("mixed undo performed early writes")
	}
}

func TestAssetCollectionsManagementOrderUndoPreservesMemberWriteProtection(t *testing.T) {
	s, p, pr, ids, id := assetOrgFixture(t)
	ctx := context.Background()
	rules := assetRules()
	rules.Collection = domain.AssetCollectionRule{Mode: "add", ID: id}
	batch, _ := organizeFixture(t, s, p, pr, ids, rules)
	order := saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Order = []string{ids[2], ids[0], ids[1]} })
	preview, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, order.CommandID)
	if e != nil || !preview.CanUndo {
		t.Fatal(e, preview)
	}
	u := collectionUndoEnvelope(p, pr, preview)
	if _, e = s.Execute(ctx, p, u); e != nil {
		t.Fatal(e)
	}
	_, d := assetCollectionState(t, s, p, pr, id)
	if !reflect.DeepEqual(orderedCollectionIDs(d), ids) {
		t.Fatal("original order not restored")
	}
	memberUndo, e := s.AssetOrganizationUndoPreview(ctx, p, pr.ID, pr.BranchID, batch.CommandID)
	if e != nil || memberUndo.CanUndo {
		t.Fatal("order restore hid ABA from member write protection", e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": u.CommandID}, nil, nil)); errorCode(e) != "asset_collection_undo_required" {
		t.Fatal("new undo had generic inverse bypass", e)
	}
}

func TestAssetCollectionsManagementArchiveReadAuthorityAndScope(t *testing.T) {
	s, p, pr, _, id := assetOrgFixture(t)
	ctx := context.Background()
	cmd := saveAssetCollectionFixture(t, s, p, pr, id, func(d *domain.CollectionDefinition) { d.Name = "归档核验" })
	reader := collabMember(t, s, p, "viewer")
	if _, e := s.AssetCollectionHistory(ctx, reader, pr.ID, pr.BranchID, id, ""); e != nil {
		t.Fatal("viewer cannot read", e)
	}
	preview, e := s.AssetCollectionUndoPreview(ctx, reader, pr.ID, pr.BranchID, id, cmd.CommandID)
	if e != nil || preview.CanUndo {
		t.Fatal("other actor allowed inverse", e)
	}
	if _, e = s.Execute(ctx, reader, collectionUndoEnvelope(reader, pr, preview)); errorCode(e) != "forbidden" {
		t.Fatal("viewer wrote", e)
	}
	if _, e = s.AssetCollectionUndoPreview(ctx, p, pr.ID, domain.ID(), id, cmd.CommandID); errorCode(e) != "not_found" {
		t.Fatal("cross-branch query escaped scope", e)
	}
	if _, e = s.AssetCollectionHistory(ctx, p, pr.ID, pr.BranchID, id, "invalid"); errorCode(e) != "invalid_argument" {
		t.Fatal("bad cursor accepted", e)
	}
	snapshot, _ := s.Snapshot(ctx, p, pr.ID)
	if _, e = s.Execute(ctx, p, envelope(p, pr, "project.archive", domain.Row{"archived": true}, nil, map[string]int64{pr.ID: snapshot.Project.Revision})); e != nil {
		t.Fatal(e)
	}
	owner, e := s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, cmd.CommandID)
	if e != nil {
		t.Fatal("archive blocked readonly original preview", e)
	}
	if _, e = s.CollectionCommandReceipt(ctx, p, pr.ID, pr.BranchID, cmd.CommandID); e != nil {
		t.Fatal("archive blocked original receipt", e)
	}
	if _, e = s.Execute(ctx, p, collectionUndoEnvelope(p, pr, owner)); errorCode(e) != "project_archived" {
		t.Fatal("archived project inverse wrote", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AssetCollectionUndoPreview(ctx, p, pr.ID, pr.BranchID, id, cmd.CommandID); errorCode(e) != "not_found" {
		t.Fatal("revoked original read leaked", e)
	}
}
