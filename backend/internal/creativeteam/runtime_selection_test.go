package creativeteam

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRuntimeSelectionRequiresOneExactRegisteredRecipeSlot(t *testing.T) {
	selection := RuntimeSelection{RecipeRef: Ref{Kind: RecipeKind, ID: "novel", Revision: 1, Digest: strings.Repeat("a", 64)}, SlotID: "head_writer"}
	raw, _ := json.Marshal(selection)
	got, err := ParseRuntimeSelection(string(raw))
	if err != nil || got == nil || *got != selection {
		t.Fatal(got, err)
	}
	if got, err = ParseRuntimeSelection(""); err != nil || got != nil {
		t.Fatal(got, err)
	}
	for _, value := range []string{"null", "{}", string(raw[:len(raw)-1]) + `,"unknown":true}`, strings.Replace(string(raw), `"recipe"`, `"definition"`, 1), strings.Replace(string(raw), `"novel"`, `"future_media"`, 1), strings.Replace(string(raw), `"revision":1`, `"revision":9007199254740992`, 1), strings.Replace(string(raw), `"head_writer"`, `"slot-1"`, 1)} {
		if _, err := ParseRuntimeSelection(value); err == nil {
			t.Fatalf("accepted invalid selection %s", value)
		}
	}
}
