package data

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

func TestLongVideoFinalGraphOnlyExcludesUnchangedOriginalRenderPublication(t *testing.T) {
	fixture := func() (domain.Snapshot, domain.Snapshot, string, string, []domain.Change) {
		_, variants := longVideoFinalFixture()
		frozen := variants[0].Snapshot
		var current domain.Snapshot
		if e := json.Unmarshal(marshalJSON(frozen), &current); e != nil {
			t.Fatal(e)
		}
		command := domain.ID()
		id := func(suffix string) string {
			return uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":"+suffix)).String()
		}
		entity := domain.Row{"id": id("entity"), "type": "video", "revision": 1, "title": "output.mp4", "properties": domain.Row{}}
		take := domain.Row{"id": id("take"), "entity_id": id("entity"), "asset_id": id("asset"), "revision": 1, "selected": false}
		changes := []domain.Change{
			{ResourceType: "asset", ResourceID: id("asset"), After: domain.Row{"id": id("asset")}},
			{ResourceType: "entity", ResourceID: id("entity"), After: entity},
			{ResourceType: "take", ResourceID: id("take"), After: take},
		}
		current.Entities = append(current.Entities, API(entity))
		current.Takes = append(current.Takes, API(take))
		return frozen, current, id("asset"), command, changes
	}
	t.Run("actual-publication-is-not-an-edit", func(t *testing.T) {
		frozen, current, asset, command, changes := fixture()
		before := string(marshalJSON(current))
		out, e := longVideoExcludeRenderOutput(current, asset, command, changes)
		if e != nil || LongVideoFinalGraphDigest(out) != LongVideoFinalGraphDigest(frozen) || before != string(marshalJSON(current)) {
			t.Fatal("original graph changed or input mutated", e)
		}
	})
	t.Run("original-gain-remains-an-edit", func(t *testing.T) {
		frozen, current, asset, command, changes := fixture()
		current.Clips[0]["volume"] = 0.5
		out, e := longVideoExcludeRenderOutput(current, asset, command, changes)
		if e != nil || LongVideoFinalGraphDigest(out) == LongVideoFinalGraphDigest(frozen) {
			t.Fatal("gain edit erased", e)
		}
	})
	t.Run("new-reference-to-output-remains-an-edit", func(t *testing.T) {
		frozen, current, asset, command, changes := fixture()
		current.Clips[0]["takeId"] = changes[2].ResourceID
		out, e := longVideoExcludeRenderOutput(current, asset, command, changes)
		if e != nil || LongVideoFinalGraphDigest(out) == LongVideoFinalGraphDigest(frozen) {
			t.Fatal("new output reuse erased", e)
		}
	})
	t.Run("unrelated-new-card-is-not-erased", func(t *testing.T) {
		frozen, current, asset, command, changes := fixture()
		current.Entities = append(current.Entities, domain.Row{"id": domain.ID(), "title": "new author note"})
		out, e := longVideoExcludeRenderOutput(current, asset, command, changes)
		if e != nil || LongVideoFinalGraphDigest(out) == LongVideoFinalGraphDigest(frozen) {
			t.Fatal("new artwork erased", e)
		}
	})
	for _, kind := range []string{"edited-entity", "selected-output", "missing-output", "wrong-asset", "no-receipt"} {
		t.Run(kind, func(t *testing.T) {
			_, current, asset, command, changes := fixture()
			switch kind {
			case "edited-entity":
				current.Entities[len(current.Entities)-1]["title"] = "new title"
			case "selected-output":
				current.Takes[len(current.Takes)-1]["selected"] = true
			case "missing-output":
				current.Takes = current.Takes[:len(current.Takes)-1]
			case "wrong-asset":
				asset = domain.ID()
			case "no-receipt":
				changes = nil
			}
			if _, e := longVideoExcludeRenderOutput(current, asset, command, changes); e == nil {
				t.Fatal("unproven or edited publication excluded")
			}
		})
	}
}
