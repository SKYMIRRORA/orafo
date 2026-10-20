package domain

import (
	"reflect"
	"strings"
	"testing"
)

func organizationRules() AssetOrganizationRules {
	return AssetOrganizationRules{Name: AssetNameRule{Mode: "keep", Start: 1, Digits: 3}, Tags: AssetTagsRule{Mode: "keep", Values: []string{}}, Purpose: AssetPurposeRule{Mode: "keep"}, Collection: AssetCollectionRule{Mode: "keep"}}
}
func TestAssetRulesFixedOrderExplicitClearAndUnicode(t *testing.T) {
	before := AssetMetadataValues{DisplayName: "厨房原图.png", Tags: []string{"保留", "待整理"}, Purpose: "色彩参考"}
	r := organizationRules()
	r.Name = AssetNameRule{Mode: "number", Text: "镜头 ", Start: 8, Digits: 3}
	r.Tags = AssetTagsRule{Mode: "remove", Values: []string{"待整理"}}
	r.Purpose.Mode = "clear"
	after, fields, e := ApplyAssetRules(before, r, 1)
	if e != nil {
		t.Fatal(e)
	}
	if after.DisplayName != "镜头 009" || after.Purpose != "" || !reflect.DeepEqual(after.Tags, []string{"保留"}) || !reflect.DeepEqual(fields, []string{"displayName", "tags", "purpose"}) {
		t.Fatal(after, fields)
	}
	if before.DisplayName != "厨房原图.png" || before.Tags[1] != "待整理" || before.Purpose != "色彩参考" {
		t.Fatal("preview mutated input")
	}
	keep, fields, e := ApplyAssetRules(before, organizationRules(), 0)
	if e != nil || len(fields) != 0 || !reflect.DeepEqual(keep, before) {
		t.Fatal("keep rules changed data", e)
	}
	r = organizationRules()
	r.Name = AssetNameRule{Mode: "prefix", Text: strings.Repeat("界", 300), Start: 1, Digits: 3}
	if _, _, e = ApplyAssetRules(before, r, 0); e == nil {
		t.Fatal("overflowing resulting name accepted")
	}
	r = organizationRules()
	r.Name = AssetNameRule{Mode: "number", Start: 999999999, Digits: 9}
	if _, _, e = ApplyAssetRules(before, r, 1); e == nil {
		t.Fatal("overflowing sequence accepted")
	}
}
func TestAssetMetadataAndRulesRejectAmbiguousValues(t *testing.T) {
	cases := []AssetMetadataValues{{DisplayName: "  ", Tags: []string{}}, {DisplayName: "a", Tags: []string{"x", "x"}}, {DisplayName: "a", Tags: []string{" x"}}, {DisplayName: "a", Tags: nil}, {DisplayName: "a", Tags: []string{}, Purpose: strings.Repeat("界", 501)}}
	for _, v := range cases {
		if ValidateAssetMetadata(v) == nil {
			t.Fatalf("accepted %#v", v)
		}
	}
	r := organizationRules()
	if e := r.Validate(); e != nil {
		t.Fatal(e)
	}
	r.Purpose.Mode = "set"
	if r.Validate() == nil {
		t.Fatal("empty set silently treated as clear")
	}
	r = organizationRules()
	r.Collection.Mode = "add"
	if r.Validate() == nil {
		t.Fatal("collection ID missing")
	}
	r = organizationRules()
	r.Name.Mode = "replace"
	if r.Validate() == nil {
		t.Fatal("uncontracted naming mode accepted")
	}
}
func TestAssetCollectionV2NeverMixesEntityIdentity(t *testing.T) {
	asset, entity := ID(), ID()
	d := CollectionDefinition{Version: 2, MemberKind: "asset", Name: "素材原件", Mode: "manual", Match: "all", Rules: []CollectionRule{}, PinnedIDs: []string{asset}, ExcludedIDs: []string{}, Order: []string{asset}}
	snap := Snapshot{Assets: []Row{{"id": asset, "name": "original.png", "mimeType": "image/png"}}, AssetMetadata: []Row{{"assetId": asset, "displayName": "已整理名称", "revision": 3}}, Entities: []Row{{"id": entity, "title": "作品对象", "revision": 9}}}
	r, e := ResolveCollection(d, snap)
	if e != nil || len(r.Members) != 1 || r.Members[0].ID != asset || r.Members[0].Title != "已整理名称" {
		t.Fatal(r, e)
	}
	d.Order = []string{entity}
	if d.Validate() == nil {
		t.Fatal("foreign ordering reference accepted")
	}
	d.Order = []string{asset}
	d.Mode = "mixed"
	if d.Validate() == nil {
		t.Fatal("asset dynamic rules accepted")
	}
	d.Mode = "manual"
	d.Version = 1
	if d.Validate() == nil {
		t.Fatal("v1 silently reinterpreted as asset")
	}
}
