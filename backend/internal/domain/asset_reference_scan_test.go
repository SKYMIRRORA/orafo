package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func refJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func refIssue(v AssetReferenceExtraction, code string) bool {
	for _, x := range v.Issues {
		if x.Code == code {
			return true
		}
	}
	return false
}
func TestAssetReferenceSnapshotSnakeCamelAndExactPaths(t *testing.T) {
	project, workspace, asset, take, clip := ID(), ID(), ID(), ID(), ID()
	for _, snake := range []bool{false, true} {
		t.Run(fmt.Sprint(snake), func(t *testing.T) {
			assetKey, takeKey, projectKey := "assetId", "takeId", "projectId"
			if snake {
				assetKey, takeKey, projectKey = "asset_id", "take_id", "project_id"
			}
			v := ExtractAssetSnapshotReferencesV1(refJSON(Row{"project": Row{"id": project}, "assets": []Row{{"id": asset, "sha256": strings.Repeat("a", 64), "size": 1, projectKey: project}}, "takes": []Row{{"id": take, assetKey: asset}}, "clips": []Row{{"id": clip, "kind": "media", takeKey: take}}}), project, workspace, 10)
			if !v.Complete || len(v.Facts) != 3 || len(v.Issues) != 0 {
				t.Fatalf("unexpected extraction: %+v", v)
			}
			if v.Facts[0].Path != "/assets/0/id" || v.Facts[1].Path != "/takes/0/"+assetKey || v.Facts[2].Path != "/clips/0/"+takeKey {
				t.Fatalf("lost exact path: %+v", v.Facts)
			}
		})
	}
}
func TestAssetReferenceCommandBeforeAfterIdentityAndUnknown(t *testing.T) {
	p, w, a, oldTake, newTake, clip := ID(), ID(), ID(), ID(), ID(), ID()
	changes := []Change{{ResourceType: "take", ResourceID: oldTake, Before: Row{"id": oldTake, "asset_id": a}, After: nil}, {ResourceType: "clip", ResourceID: clip, Before: Row{"id": clip, "kind": "media", "take_id": oldTake}, After: Row{"id": clip, "kind": "media", "takeId": newTake}}, {ResourceType: "futureResource", ResourceID: ID(), Before: nil, After: Row{"assetId": ID()}}}
	v := ExtractAssetCommandReferencesV1(refJSON(changes), p, w, 10)
	if v.Complete || !refIssue(v, "resource_not_scanned") || len(v.Facts) != 3 || v.Facts[0].Path != "/changes/0/before/asset_id" || v.Facts[2].TakeID != newTake {
		t.Fatalf("before/after lost or unknown accepted: %+v", v)
	}
	changes[0].Before["id"] = ID()
	v = ExtractAssetCommandReferencesV1(refJSON(changes[:1]), p, w, 10)
	if !refIssue(v, "change_identity_mismatch") || len(v.Facts) != 0 {
		t.Fatal(v)
	}
}
func TestAssetReferenceJSONDamageAndLimitsFailClosed(t *testing.T) {
	p, w, a := ID(), ID(), ID()
	valid := fmt.Sprintf(`{"project":{"id":%q},"assets":[{"id":%q}]}`, p, a)
	for _, tc := range []struct{ name, raw, code string }{
		{"missing-assets", fmt.Sprintf(`{"project":{"id":%q}}`, p), "snapshot_assets_missing"},
		{"null-assets", fmt.Sprintf(`{"project":{"id":%q},"assets":null}`, p), "invalid_snapshot_inventory"},
		{"duplicate-key", fmt.Sprintf(`{"project":{"id":%q},"assets":[],"assets":[{"id":%q}]}`, p, a), "invalid_or_unbounded_json"},
		{"trailing", valid + ` {}`, "invalid_or_unbounded_json"},
		{"truncated", valid[:len(valid)-1], "invalid_or_unbounded_json"},
		{"too-deep", strings.Repeat("[", 66) + "1" + strings.Repeat("]", 66), "invalid_or_unbounded_json"},
		{"oversized", `{"padding":"` + strings.Repeat("a", 1<<20) + `"}`, "invalid_or_unbounded_json"},
		{"wrong-project", fmt.Sprintf(`{"project":{"id":%q},"assets":[{"id":%q}]}`, ID(), a), "scope_mismatch"},
		{"bad-sha", fmt.Sprintf(`{"project":{"id":%q},"assets":[{"id":%q,"sha256":"bad"}]}`, p, a), "invalid_content_identity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := ExtractAssetSnapshotReferencesV1([]byte(tc.raw), p, w, 10)
			if v.Complete || !refIssue(v, tc.code) {
				t.Fatalf("damage was silently complete %+v", v)
			}
		})
	}
	v := ExtractAssetSnapshotReferencesV1(refJSON(Row{"project": Row{"id": p}, "assets": []Row{{"id": a}, {"id": ID()}}}), p, w, 1)
	if v.Complete || !refIssue(v, "reference_limit") || len(v.Facts) != 1 {
		t.Fatal(v)
	}
}
func TestAssetReferenceRowScopeAliasesAndPlaceholders(t *testing.T) {
	p, w, a, k := ID(), ID(), ID(), ID()
	for _, tc := range []struct {
		name string
		row  Row
		want bool
		code string
	}{
		{"valid-snake", Row{"id": k, "asset_id": a, "project_id": p}, true, ""},
		{"valid-alias", Row{"id": k, "asset_id": a, "assetId": strings.ToUpper(a)}, true, ""},
		{"conflicting-alias", Row{"id": k, "asset_id": a, "assetId": ID()}, false, "invalid_identity"},
		{"foreign-project", Row{"id": k, "assetId": a, "projectId": ID()}, false, "scope_mismatch"},
		{"foreign-workspace", Row{"id": k, "assetId": a, "workspaceId": ID()}, false, "scope_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := ExtractAssetCommandReferencesV1(refJSON([]Change{{ResourceType: "take", ResourceID: k, Before: nil, After: tc.row}}), p, w, 10)
			if (len(v.Facts) == 1) != tc.want || tc.code != "" && !refIssue(v, tc.code) {
				t.Fatal(v)
			}
		})
	}
	v := ExtractAssetCommandReferencesV1(refJSON([]Change{{ResourceType: "clip", ResourceID: k, Before: nil, After: Row{"id": k, "kind": "placeholder", "take_id": nil}}}), p, w, 10)
	if !v.Complete || len(v.Facts) != 0 {
		t.Fatal(v)
	}
}
func TestAssetReferenceNoDeleteContractAndBudgetValidation(t *testing.T) {
	m := DefaultAssetReferenceScanLimits()
	if m.Validate() != nil {
		t.Fatal("default rejected")
	}
	for _, bad := range []AssetReferenceScanLimits{{}, {Records: 1, Bytes: 1, RecordBytes: 1, References: 20001}} {
		if bad.Validate() == nil {
			t.Fatal("unbounded budget accepted")
		}
	}
	v := AssetReferenceScanResult{Reclaimability: "not-determined", PhysicalClosure: "not-authorized", SchemaCoverage: "not-scanned"}
	raw := string(refJSON(v))
	for _, s := range []string{"canDelete", "storageKey", "workspaceId"} {
		if strings.Contains(raw, s) {
			t.Fatal("unsafe surface: " + raw)
		}
	}
	if !strings.Contains(raw, `"reclaimableOriginalBytes":null`) {
		t.Fatal(raw)
	}
}

func TestAssetReferenceSnapshotNullRowsAndWorkspaceScope(t *testing.T) {
	p, w := ID(), ID()
	for _, field := range []string{"assets", "takes", "clips"} {
		t.Run("null-"+field, func(t *testing.T) {
			v := ExtractAssetSnapshotReferencesV1(refJSON(Row{"project": Row{"id": p}, "assets": []any{}, field: []any{nil}}), p, w, 10)
			if v.Complete || !refIssue(v, "invalid_row") {
				t.Fatal(v)
			}
		})
	}
	for _, tc := range []struct {
		name    string
		project Row
		valid   bool
	}{
		{"legacy-absent", Row{"id": p}, true},
		{"camel", Row{"id": p, "workspaceId": w}, true},
		{"snake", Row{"id": p, "workspace_id": w}, true},
		{"matching-alias", Row{"id": p, "workspace_id": w, "workspaceId": strings.ToUpper(w)}, true},
		{"foreign", Row{"id": p, "workspaceId": ID()}, false},
		{"conflict", Row{"id": p, "workspace_id": w, "workspaceId": ID()}, false},
		{"null", Row{"id": p, "workspaceId": nil}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := ExtractAssetSnapshotReferencesV1(refJSON(Row{"project": tc.project, "assets": []Row{{"id": ID()}}}), p, w, 10)
			if v.Complete != tc.valid || !tc.valid && (!refIssue(v, "scope_mismatch") || len(v.Facts) != 0) {
				t.Fatal(v)
			}
		})
	}
	// Null represents creation/deletion in command changes, never a snapshot row.
	id := ID()
	v := ExtractAssetCommandReferencesV1(refJSON([]Change{{ResourceType: "take", ResourceID: id, Before: nil, After: Row{"id": id, "assetId": ID()}}}), p, w, 10)
	if !v.Complete || len(v.Facts) != 1 {
		t.Fatal(v)
	}
}

func TestAssetReferenceBranchStateLogicalObjectsAndDamage(t *testing.T) {
	p, w, b, a, take, clip := ID(), ID(), ID(), ID(), ID(), ID()
	makeState := func() Row {
		return Row{"branchId": b, "headRevision": int64(4), "objects": Row{
			"take/" + take: Row{"resourceType": "take", "logicalId": take, "resourceId": ID(), "revision": int64(2), "data": Row{"asset_id": a}},
			"clip/" + clip: Row{"resourceType": "clip", "logicalId": clip, "resourceId": ID(), "revision": int64(1), "data": Row{"kind": "media", "take_id": take}},
		}}
	}
	v := ExtractAssetBranchStateReferencesV1(refJSON(makeState()), p, w, b, 4, 10)
	if !v.Complete || len(v.Facts) != 2 {
		t.Fatal(v)
	}
	if v.Facts[0].TakeID != take || v.Facts[0].Path != "/objects/clip~1"+clip+"/data/take_id" || v.Facts[1].AssetID != a || v.Facts[1].TakeID != take {
		t.Fatal(v)
	}
	for _, tc := range []struct {
		name, code string
		mutate     func(Row)
	}{
		{"foreign-base", "branch_state_identity_mismatch", func(s Row) { s["branchId"] = ID() }},
		{"wrong-revision", "branch_state_identity_mismatch", func(s Row) { s["headRevision"] = 5 }},
		{"null-objects", "invalid_branch_objects", func(s Row) { s["objects"] = nil }},
		{"null-row", "invalid_branch_object", func(s Row) { s["objects"].(Row)["take/"+take] = nil }},
		{"null-data", "invalid_row", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["data"] = nil }},
		{"wrong-logical", "branch_object_identity_mismatch", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["logicalId"] = ID() }},
		{"wrong-physical", "branch_object_identity_mismatch", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["resourceId"] = "broken" }},
		{"row-id", "branch_object_identity_mismatch", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["data"].(Row)["id"] = ID() }},
		{"foreign-workspace", "scope_mismatch", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["data"].(Row)["workspace_id"] = ID() }},
		{"foreign-project", "scope_mismatch", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["data"].(Row)["project_id"] = ID() }},
		{"foreign-branch", "scope_mismatch", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["data"].(Row)["branchId"] = ID() }},
		{"unknown-root", "branch_state_field_not_scanned", func(s Row) { s["futureAsset"] = ID() }},
		{"unknown-object-field", "branch_object_field_not_scanned", func(s Row) { s["objects"].(Row)["take/"+take].(Row)["futureAsset"] = ID() }},
		{"unknown-resource", "resource_not_scanned", func(s Row) {
			id := ID()
			s["objects"].(Row)["future/"+id] = Row{"resourceType": "future", "logicalId": id, "resourceId": ID(), "revision": 1, "data": Row{"assetId": ID()}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := makeState()
			tc.mutate(s)
			got := ExtractAssetBranchStateReferencesV1(refJSON(s), p, w, b, 4, 10)
			if got.Complete || !refIssue(got, tc.code) {
				t.Fatal(got)
			}
		})
	}
	v = ExtractAssetBranchStateReferencesV1(refJSON(makeState()), p, w, b, 4, 1)
	if v.Complete || !refIssue(v, "reference_limit") || len(v.Facts) != 1 {
		t.Fatal(v)
	}
}
