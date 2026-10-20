package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStoryMethodSourceStrictUnionAndOldFilmBytes(t *testing.T) {
	id := ID()
	valid := `{"kind":"saved-script","scriptDocumentId":"` + id + `","scriptRevision":2}`
	var s StoryMethodSourceSelectionV1
	if e := json.Unmarshal([]byte(valid), &s); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{
		strings.Replace(valid, `"saved-script"`, `"invented"`, 1),
		strings.Replace(valid, `"scriptRevision":2`, `"scriptRevision":0`, 1),
		strings.Replace(valid, `"scriptRevision":2`, `"scriptRevision":2,"scriptRevision":3`, 1),
		strings.Replace(valid, `"scriptRevision":2`, `"scriptRevision":2,"originOutlineCommandId":""`, 1),
		strings.Replace(valid, `"scriptRevision":2`, `"scriptRevision":2,"originOutlineCommandId":null`, 1),
		strings.Replace(valid, `"scriptRevision":2`, `"scriptRevision":2,"secret":true`, 1),
		strings.Replace(valid, `"saved-script"`, `"outline-script"`, 1),
	} {
		if json.Unmarshal([]byte(raw), &s) == nil {
			t.Fatalf("invalid source accepted %s", raw)
		}
	}
	old := FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: id, ScriptRevision: 2, OriginOutlineCommandID: ID()}
	b, _ := json.Marshal(old)
	expected := `{"schemaVersion":1,"scriptDocumentId":"` + id + `","scriptRevision":2,"originOutlineCommandId":"` + old.OriginOutlineCommandID + `","shot":null,"usage":null}`
	if string(b) != expected {
		t.Fatalf("legacy Film changed %s", b)
	}
	if json.Unmarshal([]byte(valid), &old) == nil {
		t.Fatal("new opt-in union leaked into old Film source")
	}
}

func TestStoryMethodSourceCanonicalBindsAllIdentityAndOriginalRequest(t *testing.T) {
	scope := StoryMethodSourceScopeV1{ID(), ID(), ID(), ID()}
	r := StoryMethodSourceCaptureRequestV1{1, ID(), scope.BranchID, StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: ID(), ScriptRevision: 3}, strings.Repeat("a", 64)}
	c, h, e := StoryMethodSourceCanonical(scope, r)
	if e != nil || ScriptHash(c) != h {
		t.Fatal(c, h, e)
	}
	changed := r
	changed.Source.ScriptRevision++
	_, other, _ := StoryMethodSourceCanonical(scope, changed)
	if other == h {
		t.Fatal("revision not bound")
	}
	changed = r
	changed.ExpectedSnapshotDigest = strings.Repeat("b", 64)
	_, other, _ = StoryMethodSourceCanonical(scope, changed)
	if other == h {
		t.Fatal("snapshot not bound")
	}
	scope.ActorID = ID()
	_, other, _ = StoryMethodSourceCanonical(scope, r)
	if other == h {
		t.Fatal("actor not bound")
	}
}
