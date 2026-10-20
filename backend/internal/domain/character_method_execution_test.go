package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCharacterMethodExecutionStrictSixStagesAndActualImageContract(t *testing.T) {
	valid := func() CharacterMethodExecutionV1 {
		return CharacterMethodExecutionV1{SchemaVersion: 1, Kind: "character-package", Adapter: "character-package-v1", PackageSHA256: ScriptHash("immutable-character-package"), MaxDirections: 3, MinViews: 5, MaxViews: 12, ImageSize: "1024x1024", Stages: CharacterMethodStageDefinitionsV1()}
	}
	v := valid()
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	var read CharacterMethodExecutionV1
	if e := json.Unmarshal(b, &read); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*CharacterMethodExecutionV1){func(v *CharacterMethodExecutionV1) { v.Kind = "story-short" }, func(v *CharacterMethodExecutionV1) { v.ImageSize = "1536x864" }, func(v *CharacterMethodExecutionV1) { v.MinViews = 1 }, func(v *CharacterMethodExecutionV1) { v.Stages[4].RequiresReview = false }, func(v *CharacterMethodExecutionV1) { v.Stages[4].Output = "count-many-images" }, func(v *CharacterMethodExecutionV1) { v.Stages[5].DependsOn = []string{"images"} }} {
		v = valid()
		change(&v)
		if v.Validate() == nil {
			t.Fatal("invalid domain execution contract accepted")
		}
	}
	if json.Unmarshal([]byte(strings.Replace(string(b), `"adapter":`, `"runArbitraryCommand":true,"adapter":`, 1)), &read) == nil {
		t.Fatal("unknown execution fields accepted")
	}
}
