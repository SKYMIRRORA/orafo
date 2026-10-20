package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFilmStrictSourceAndClosedOperation(t *testing.T) {
	source := FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: ID(), ScriptRevision: 1, OriginOutlineCommandID: ID()}
	raw, _ := json.Marshal(source)
	if json.Unmarshal(raw, &FilmSourceSelectionV1{}) != nil {
		t.Fatal("explicit nullable source rejected")
	}
	for name, body := range map[string]string{"unknown": strings.TrimSuffix(string(raw), "}") + `,"invented":true}`, "duplicate": strings.Replace(string(raw), `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), "null_revision": strings.Replace(string(raw), `"scriptRevision":1`, `"scriptRevision":null`, 1), "missing_usage": strings.Replace(string(raw), `,"usage":null`, "", 1)} {
		t.Run(name, func(t *testing.T) {
			if json.Unmarshal([]byte(body), &FilmSourceSelectionV1{}) == nil {
				t.Fatal("strict source accepted", name)
			}
		})
	}
	target := ID()
	for _, kind := range []string{"command", "entity.delete", "arbitrary"} {
		raw := `{"kind":"` + kind + `","target":{"entityId":"` + target + `","revision":1},"input":{}}`
		if json.Unmarshal([]byte(raw), &FilmStepOperationV1{}) == nil {
			t.Fatal("generic mutation forwarding", kind)
		}
	}
	rawOp := `{"kind":"take-select","target":{"entityId":"` + target + `","revision":1},"input":{"takeId":"` + ID() + `","takeId":"` + ID() + `"}}`
	if json.Unmarshal([]byte(rawOp), &FilmStepOperationV1{}) == nil {
		t.Fatal("duplicate nested key")
	}
	if len(FilmOperationKinds()) != 17 {
		t.Fatal("closed union drift")
	}
}
