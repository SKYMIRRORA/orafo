package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNovelPropSourcesKeepHistoricalPointersAndRejectAuthorityFields(t *testing.T) {
	source := NovelPropSource{Scope: NovelPropScope{ProjectID: ID(), BranchID: ID(), ScriptID: ID()}, SourceHash: strings.Repeat("a", 64), ChapterRevision: 1, CanonHash: strings.Repeat("b", 64), CanonEntityID: "chapter-1:e:key", Evidence: []NovelPropEvidence{{Start: 0, End: 2, Quote: "钥匙"}}}
	if err := ValidateEntityProperties("prop", Row{"novelCanonSources": []NovelPropSource{source}}); err != nil {
		t.Fatal("historical pointer without a fresh basis must remain representable", err)
	}
	if err := ValidateEntityProperties("note", Row{"novelCanonSources": []NovelPropSource{source}}); err == nil {
		t.Fatal("prop provenance leaked into unrelated entity kinds")
	}
	merged := source
	merged.Evidence = make([]NovelPropEvidence, 200)
	for i := range merged.Evidence {
		merged.Evidence[i] = NovelPropEvidence{Start: int64(i * 2), End: int64(i*2 + 2), Quote: "钥匙"}
	}
	if _, err := ParseNovelPropSources([]NovelPropSource{merged}); err != nil {
		t.Fatal("a merged whole-book identity must preserve all original quote anchors", err)
	}
	raw, _ := json.Marshal(source)
	for name, edit := range map[string]func(Row){
		"invented-authority":  func(v Row) { v["approved"] = true },
		"fractional-revision": func(v Row) { v["chapterRevision"] = 1.5 },
		"invalid-source-hash": func(v Row) { v["sourceHash"] = "old" },
		"invalid-basis":       func(v Row) { v["basisRevisions"] = Row{ID(): 0} },
		"invalid-evidence":    func(v Row) { v["evidence"] = []any{Row{"start": 4, "end": 3, "quote": "钥匙"}} },
	} {
		t.Run(name, func(t *testing.T) {
			var value Row
			_ = json.Unmarshal(raw, &value)
			edit(value)
			if _, err := ParseNovelPropSources([]any{value}); err == nil {
				t.Fatal("invalid provenance accepted")
			}
		})
	}
}
