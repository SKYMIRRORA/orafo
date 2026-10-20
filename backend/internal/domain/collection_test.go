package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func collectionFixture() (CollectionDefinition, Snapshot, []string) {
	ids := []string{ID(), ID(), ID(), ID(), ID()}
	s := Snapshot{Entities: []Row{{"id": ids[0], "type": "image", "title": "晨雾海岸", "content": "雾与波浪", "revision": 1}, {"id": ids[1], "type": "video", "title": "清晨海面", "revision": 2}, {"id": ids[2], "type": "image", "title": "岛屿远景", "revision": 1}, {"id": ids[3], "type": "audio", "title": "海潮旁白", "revision": 3}}, Takes: []Row{{"entityId": ids[0], "status": "accepted", "selected": true}, {"entityId": ids[0], "status": "candidate", "selected": false}, {"entityId": ids[1], "status": "candidate", "selected": false}}, Clips: []Row{{"entityId": ids[0]}}, BoardItems: []Row{{"entityId": ids[0], "hidden": true}, {"entityId": ids[0], "hidden": false}}}
	v := CollectionDefinition{Version: 1, Name: "画面", Mode: "mixed", Match: "all", Rules: []CollectionRule{{Field: "type", Operator: "one_of", Values: []string{"image", "video"}}, {Field: "title", Operator: "contains", Values: []string{"海"}}}, PinnedIDs: []string{ids[1], ids[2]}, ExcludedIDs: []string{ids[0]}, Order: []string{ids[2], ids[0], ids[1]}}
	return v, s, ids
}
func TestCollectionMixedExclusionAndStableOrder(t *testing.T) {
	v, s, ids := collectionFixture()
	before, _ := json.Marshal(s)
	out, e := ResolveCollection(v, s)
	if e != nil {
		t.Fatal(e)
	}
	if len(out.Members) != 2 || out.Members[0].ID != ids[2] || out.Members[1].ID != ids[1] {
		t.Fatalf("wrong union or order: %#v", out.Members)
	}
	if !out.Members[1].Manual || !out.Members[1].Matched || out.Members[0].Matched {
		t.Fatal("membership provenance inaccurate")
	}
	if len(out.Excluded) != 1 || !out.Excluded[0].HasCandidate || !out.Excluded[0].HasSelected || out.Excluded[0].Placements != 2 || out.Excluded[0].VisiblePlacements != 1 {
		t.Fatal("independent states or hidden duplicate lost")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("read-only resolution changed snapshot")
	}
	v.ExcludedIDs = nil
	out, e = ResolveCollection(v, s)
	if e != nil || len(out.Members) != 3 || out.Members[1].ID != ids[0] {
		t.Fatal("restored member did not regain explicit position")
	}
}
func TestCollectionModesAndNoRules(t *testing.T) {
	v, s, ids := collectionFixture()
	v.Mode = "manual"
	out, e := ResolveCollection(v, s)
	if e != nil || len(out.Members) != 2 || out.Members[1].Matched {
		t.Fatal("manual collection applied dynamic rules")
	}
	v.Mode = "dynamic"
	out, e = ResolveCollection(v, s)
	if e != nil || len(out.Members) != 1 || out.Members[0].ID != ids[1] || out.Members[0].Manual {
		t.Fatal("dynamic collection included pinned-only member")
	}
	v.Rules = nil
	out, e = ResolveCollection(v, s)
	if e != nil || len(out.Members) != 3 {
		t.Fatal("no-rule dynamic collection must explicitly mean all except excluded")
	}
}
func TestCollectionChangesDoNotMutateReviewedScope(t *testing.T) {
	v, s, ids := collectionFixture()
	first, e := ResolveCollection(v, s)
	if e != nil {
		t.Fatal(e)
	}
	frozen := append([]CollectionMember(nil), first.Members...)
	s.Entities = append(s.Entities, Row{"id": ids[4], "type": "image", "title": "新海岸", "revision": 1})
	next, e := ResolveCollection(v, s)
	if e != nil {
		t.Fatal(e)
	}
	if len(next.Members) != 3 || next.Digest == first.Digest || !reflect.DeepEqual(first.Members, frozen) {
		t.Fatal("dynamic growth corrupted old resolved selection")
	}
	if next.Members[2].ID != ids[4] {
		t.Fatal("new match must follow explicitly ordered members")
	}
}
func TestCollectionMissingReferencesAndStrictSchema(t *testing.T) {
	v, s, ids := collectionFixture()
	v.PinnedIDs = append(v.PinnedIDs, ids[4])
	v.ExcludedIDs = append(v.ExcludedIDs, ID())
	out, e := ResolveCollection(v, s)
	if e != nil || len(out.MissingPinnedIDs) != 1 || out.MissingPinnedIDs[0] != ids[4] || len(out.MissingExcludedIDs) != 1 {
		t.Fatal("missing references silently discarded")
	}
	v.Rules = append(v.Rules, CollectionRule{Field: "inferredMood", Operator: "is", Values: []string{"calm"}})
	if _, e = ResolveCollection(v, s); e == nil {
		t.Fatal("unsupported semantic guess must be rejected")
	}
	if _, e = DecodeCollectionDefinition([]byte(`{"version":1,"name":"x","mode":"manual","match":"all","surprise":true}`)); e == nil {
		t.Fatal("unknown schema field accepted")
	}
}
func TestCollectionIndependentStateFiltersAndUnicode(t *testing.T) {
	v, s, ids := collectionFixture()
	v.Mode = "dynamic"
	v.ExcludedIDs = nil
	v.Rules = []CollectionRule{{Field: "hasCandidate", Operator: "is", Values: []string{"true"}}, {Field: "hasSelected", Operator: "is", Values: []string{"true"}}, {Field: "hasUsage", Operator: "is", Values: []string{"true"}}}
	out, e := ResolveCollection(v, s)
	if e != nil || len(out.Members) != 1 || out.Members[0].ID != ids[0] {
		t.Fatal("candidate, adoption and usage are independent actual facts")
	}
	v.Rules = []CollectionRule{{Field: "content", Operator: "contains", Values: []string{"波浪"}}}
	out, e = ResolveCollection(v, s)
	if e != nil || len(out.Members) != 1 || out.Members[0].ID != ids[0] {
		t.Fatal("Chinese literal matching failed")
	}
	v.Match = "any"
	v.Rules = append(v.Rules, CollectionRule{Field: "type", Operator: "one_of", Values: []string{"audio"}})
	out, e = ResolveCollection(v, s)
	if e != nil || len(out.Members) != 2 {
		t.Fatal("OR conditions failed")
	}
}
