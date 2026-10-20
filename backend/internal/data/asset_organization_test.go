package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func assetRules() domain.AssetOrganizationRules {
	return domain.AssetOrganizationRules{Name: domain.AssetNameRule{Mode: "keep", Start: 1, Digits: 3}, Tags: domain.AssetTagsRule{Mode: "keep", Values: []string{}}, Purpose: domain.AssetPurposeRule{Mode: "keep"}, Collection: domain.AssetCollectionRule{Mode: "keep"}}
}
func assetOrgFixture(t *testing.T) (*Store, Principal, domain.Project, []string, string) {
	t.Helper()
	s, p, pr := fixture(t)
	ids := []string{domain.ID(), domain.ID(), domain.ID()}
	for _, asset := range ids {
		entity := createEntity(t, s, p, pr)
		_, e := s.Execute(context.Background(), p, envelope(p, pr, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "原件.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "metadata-fixture/" + asset}, "take": domain.Row{"id": domain.ID(), "entity_id": entity, "asset_id": asset, "label": "仅数据库资料测试"}}, []string{entity}, nil))
		if e != nil {
			t.Fatal(e)
		}
	}
	collection := domain.ID()
	d := domain.CollectionDefinition{Version: 2, MemberKind: "asset", Name: "素材集合", Mode: "manual", Match: "all", Rules: []domain.CollectionRule{}, PinnedIDs: []string{}, ExcludedIDs: []string{}, Order: []string{}}
	if _, e := s.Execute(context.Background(), p, envelope(p, pr, "collection.create", domain.Row{"id": collection, "definition": d}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	return s, p, pr, ids, collection
}
func organizeFixture(t *testing.T, s *Store, p Principal, pr domain.Project, ids []string, rules domain.AssetOrganizationRules) (domain.Command, domain.AssetOrganizationPreview) {
	t.Helper()
	preview, e := s.AssetOrganizationPreview(context.Background(), p, pr.ID, domain.AssetOrganizationInput{BranchID: pr.BranchID, AssetIDs: ids, Rules: rules})
	if e != nil {
		t.Fatal(e)
	}
	c := envelope(p, pr, "assetMetadata.organize", domain.Row{"assetIds": ids, "rules": rules, "digest": preview.Digest}, nil, preview.ExpectedRevisions)
	c.Scope.AssetIDs = append([]string{}, ids...)
	if _, e = s.Execute(context.Background(), p, c); e != nil {
		t.Fatal(e)
	}
	return c, preview
}
func TestAssetOrganizationAtomicReceiptAndFieldSelectiveUndo(t *testing.T) {
	s, p, pr, ids, collection := assetOrgFixture(t)
	ctx := context.Background()
	before, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	rules := assetRules()
	rules.Name = domain.AssetNameRule{Mode: "number", Text: "画面 ", Start: 1, Digits: 3}
	rules.Tags = domain.AssetTagsRule{Mode: "add", Values: []string{"保留"}}
	rules.Collection = domain.AssetCollectionRule{Mode: "add", ID: collection}
	preview, e := s.AssetOrganizationPreview(ctx, p, pr.ID, domain.AssetOrganizationInput{BranchID: pr.BranchID, AssetIDs: []string{ids[1], ids[0]}, Rules: rules})
	if e != nil {
		t.Fatal(e)
	}
	same, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before, same) || preview.Items[0].AssetID != ids[1] || preview.Items[0].After.DisplayName != "画面 001" {
		t.Fatal("preview changed data or frozen order")
	}
	c, _ := organizeFixture(t, s, p, pr, []string{ids[1], ids[0]}, rules)
	first, e := s.AssetOrganizationReceipt(ctx, p, pr.ID, c.CommandID)
	if e != nil || first["commandId"] != c.CommandID {
		t.Fatal("receipt unavailable", e)
	}
	replay, e := s.Execute(ctx, p, c)
	if e != nil || !replay.Replayed {
		t.Fatal("same command replay lost", e)
	}
	history, e := s.AssetOrganizationHistory(ctx, p, pr.ID, "")
	if e != nil || len(history["items"].([]domain.Row)) != 1 {
		t.Fatal("durable batch missing", e)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before.Assets, after.Assets) || !reflect.DeepEqual(before.Entities, after.Entities) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(before.BoardItems, after.BoardItems) {
		t.Fatal("organization changed immutable original or work")
	}
	stale := c
	stale.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, stale); errorCode(e) != "asset_metadata_preview_changed" {
		t.Fatal("stale preview applied", e)
	}
	unrelated := assetRules()
	unrelated.Purpose = domain.AssetPurposeRule{Mode: "set", Value: "后续独立用途"}
	organizeFixture(t, s, p, pr, []string{ids[0]}, unrelated)
	extra := assetRules()
	extra.Collection = domain.AssetCollectionRule{Mode: "add", ID: collection}
	organizeFixture(t, s, p, pr, ids[2:], extra)
	undo, e := s.AssetOrganizationUndoPreview(ctx, p, pr.ID, pr.BranchID, c.CommandID)
	if e != nil || !undo.CanUndo {
		t.Fatal("unrelated field blocked safe undo", e, undo.Conflicts)
	}
	u := envelope(p, pr, "assetMetadata.undo", domain.Row{"batchCommandId": c.CommandID, "digest": undo.Digest}, nil, undo.ExpectedRevisions)
	u.Scope.AssetIDs = undo.AssetIDs
	if _, e = s.Execute(ctx, p, u); e != nil {
		t.Fatal(e)
	}
	final, _ := s.Snapshot(ctx, p, pr.ID)
	for _, m := range final.AssetMetadata {
		v := decodeMetadataValue(m)
		if v.DisplayName != "原件.png" || len(v.Tags) != 0 {
			t.Fatal("original fields not restored", v)
		}
		if m["assetId"] == ids[0] && v.Purpose != "后续独立用途" {
			t.Fatal("undo erased independent field")
		}
	}
	d, _ := collectionDefinition(final.Collections[0])
	if !reflect.DeepEqual(d.PinnedIDs, ids[2:]) {
		t.Fatal("collection undo erased independent later membership")
	}
	if _, e = s.Execute(ctx, p, u); e != nil {
		t.Fatal("undo replay failed", e)
	}
}
func TestAssetOrganizationSameValueABAAndScopeAreAtomic(t *testing.T) {
	s, p, pr, ids, _ := assetOrgFixture(t)
	ctx := context.Background()
	rules := assetRules()
	rules.Purpose = domain.AssetPurposeRule{Mode: "set", Value: "甲"}
	original, _ := organizeFixture(t, s, p, pr, ids[:2], rules)
	rules.Purpose.Value = "乙"
	organizeFixture(t, s, p, pr, ids[:1], rules)
	rules.Purpose.Value = "甲"
	organizeFixture(t, s, p, pr, ids[:1], rules)
	u, e := s.AssetOrganizationUndoPreview(ctx, p, pr.ID, pr.BranchID, original.CommandID)
	if e != nil || u.CanUndo || len(u.Conflicts) == 0 {
		t.Fatal("same-value ABA was not detected", e)
	}
	before, _ := s.Snapshot(ctx, p, pr.ID)
	cmd := envelope(p, pr, "assetMetadata.undo", domain.Row{"batchCommandId": original.CommandID, "digest": u.Digest}, nil, u.ExpectedRevisions)
	cmd.Scope.AssetIDs = u.AssetIDs
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "asset_metadata_undo_conflict" {
		t.Fatal("partial undo accepted", e)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("conflicting batch partially applied")
	}
	rules.Purpose.Value = "丙"
	preview, e := s.AssetOrganizationPreview(ctx, p, pr.ID, domain.AssetOrganizationInput{BranchID: pr.BranchID, AssetIDs: ids[:2], Rules: rules})
	if e != nil {
		t.Fatal(e)
	}
	cmd = envelope(p, pr, "assetMetadata.organize", domain.Row{"assetIds": ids[:2], "rules": rules, "digest": preview.Digest}, nil, preview.ExpectedRevisions)
	cmd.Scope.AssetIDs = ids[:1]
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "scope_mismatch" {
		t.Fatal("asset scope mismatch accepted", e)
	}
	reader := collabMember(t, s, p, "viewer")
	if _, e = s.AssetOrganizationReceipt(ctx, reader, pr.ID, original.CommandID); errorCode(e) != "not_found" {
		t.Fatal("another actor receipt leaked", e)
	}
	if _, e = s.AssetOrganizationPreview(ctx, reader, pr.ID, domain.AssetOrganizationInput{BranchID: pr.BranchID, AssetIDs: ids[:1], Rules: rules}); errorCode(e) != "forbidden" {
		t.Fatal("viewer preview write authority accepted", e)
	}
}
func TestAssetCollectionMembershipABAAndProjectClone(t *testing.T) {
	s, p, pr, ids, collection := assetOrgFixture(t)
	ctx := context.Background()
	rules := assetRules()
	rules.Collection = domain.AssetCollectionRule{Mode: "add", ID: collection}
	original, _ := organizeFixture(t, s, p, pr, ids[:2], rules)
	rules.Collection.Mode = "remove"
	organizeFixture(t, s, p, pr, ids[:1], rules)
	rules.Collection.Mode = "add"
	organizeFixture(t, s, p, pr, ids[:1], rules)
	u, e := s.AssetOrganizationUndoPreview(ctx, p, pr.ID, pr.BranchID, original.CommandID)
	if e != nil || u.CanUndo {
		t.Fatal("remove/re-add ABA accepted", e)
	}
	snap, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	fork, _ := forkFixture(t, s, p, snap.Project)
	if len(fork.AssetMetadata) != 3 || len(fork.Collections) != 1 {
		t.Fatal("fork lost shared metadata or collection")
	}
	def, e := collectionDefinition(fork.Collections[0])
	if e != nil {
		t.Fatal(e)
	}
	if fork.Collections[0]["id"] == collection || !reflect.DeepEqual(stringSet(def.PinnedIDs), stringSet(ids[:2])) {
		t.Fatal("fork remapped shared Asset IDs")
	}
	prepared := map[string]domain.Row{}
	for _, a := range snap.Assets {
		r := domain.Row{}
		for k, v := range a {
			r[snake(k)] = v
		}
		r["storage_key"] = "clone-metadata-fixture/" + domain.String(a, "id")
		prepared[domain.String(a, "id")] = r
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("asset-metadata-fixture"), "资产整理导入", snap, prepared, json.RawMessage(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	clone, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil || len(clone.AssetMetadata) != 3 || len(clone.Collections) != 1 {
		t.Fatal("package clone incomplete", e)
	}
	oldIDs := stringSet(ids)
	for _, a := range clone.Assets {
		if oldIDs[domain.String(a, "id")] {
			t.Fatal("package cloned Asset reused identity")
		}
	}
	for _, m := range clone.AssetMetadata {
		if oldIDs[domain.String(m, "assetId")] || len(domain.DecodeRow(m["fieldWrites"])) != 0 {
			t.Fatal("clone retained source asset or historical field writer")
		}
	}
	d, e := collectionDefinition(clone.Collections[0])
	if e != nil {
		t.Fatal(e)
	}
	resolved, e := domain.ResolveCollection(d, clone)
	if e != nil || len(resolved.Members) != 2 || len(resolved.MissingPinnedIDs) != 0 {
		t.Fatal("cloned asset members not remapped", e)
	}
	legacy := snap
	legacy.AssetMetadata = nil
	legacyImport, e := s.ImportProject(ctx, p, domain.ID(), Hash("legacy-asset-metadata-fixture"), "旧包素材资料补齐", legacy, prepared, json.RawMessage(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	legacySnapshot, e := s.Snapshot(ctx, p, legacyImport.Project.ID)
	if e != nil || len(legacySnapshot.AssetMetadata) != len(ids) {
		t.Fatal("legacy archive did not create baseline metadata", e)
	}
	for _, m := range legacySnapshot.AssetMetadata {
		v := decodeMetadataValue(m)
		if v.DisplayName != "原件.png" || len(v.Tags) != 0 || v.Purpose != "" {
			t.Fatal("legacy defaults inferred facts", v)
		}
	}
}

func TestAssetOrganizationConcurrentPreviewCommitsOneWholeBatch(t *testing.T) {
	s, p, pr, ids, _ := assetOrgFixture(t)
	ctx := context.Background()
	commands := []domain.Command{}
	for _, prefix := range []string{"甲", "乙"} {
		r := assetRules()
		r.Name.Mode = "prefix"
		r.Name.Text = prefix
		preview, e := s.AssetOrganizationPreview(ctx, p, pr.ID, domain.AssetOrganizationInput{BranchID: pr.BranchID, AssetIDs: ids, Rules: r})
		if e != nil {
			t.Fatal(e)
		}
		c := envelope(p, pr, "assetMetadata.organize", domain.Row{"assetIds": ids, "rules": r, "digest": preview.Digest}, nil, preview.ExpectedRevisions)
		c.Scope.AssetIDs = ids
		commands = append(commands, c)
	}
	var wait sync.WaitGroup
	out := make(chan error, 2)
	for _, c := range commands {
		wait.Add(1)
		go func(c domain.Command) { defer wait.Done(); _, e := s.Execute(ctx, p, c); out <- e }(c)
	}
	wait.Wait()
	close(out)
	success, conflict := 0, 0
	for e := range out {
		if e == nil {
			success++
		} else if errorCode(e) == "asset_metadata_preview_changed" {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("concurrent previews did not serialize", success, conflict)
	}
	snap, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	name := ""
	for _, m := range snap.AssetMetadata {
		if name == "" {
			name = domain.String(m, "displayName")
		}
		if domain.String(m, "displayName") != name {
			t.Fatal("mixed partial batch survived")
		}
	}
	history, e := s.AssetOrganizationHistory(ctx, p, pr.ID, "")
	if e != nil || len(history["items"].([]domain.Row)) != 1 {
		t.Fatal("losing transaction left history", e)
	}
}
