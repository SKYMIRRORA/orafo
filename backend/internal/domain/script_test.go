package domain

import "testing"

func TestScriptCoverageCurrentTakeAndIndependentEvidence(t *testing.T) {
	d := ParseScript("林间清晨。", false)
	a := ScriptAnchor{BlockID: d.Blocks[0].ID, BlockContentRevision: 1, ScriptRevision: 1, Start: 0, End: 4, OffsetUnit: "unicode_scalar", Quote: "林间清晨", SHA256: ScriptHash("林间清晨")}
	r := ScriptRequirement{ID: ID(), Revision: 1, Text: "环境", Anchor: a, Disposition: "active"}
	other := r
	other.ID = ID()
	other.Text = "另一项"
	d.Requirements = []ScriptRequirement{r, other}
	target, take, asset, otherTake := ID(), ID(), ID(), ID()
	l := ScriptLink{ID: ID(), Revision: 1, RequirementID: r.ID, TargetEntityID: target, TakeID: take}
	d.Links = []ScriptLink{l}
	d.Confirmations = []ScriptConfirmation{{ID: ID(), RequirementID: r.ID, RequirementRevision: 1, LinkID: l.ID, LinkRevision: 1, Anchor: a, TakeID: take, AssetID: asset, SHA256: "hash", AdoptedTakeID: take, Reason: "人工确认"}}
	entities := []Row{{"id": target, "type": "shot"}}
	takes := []Row{{"id": take, "entityId": target, "assetId": asset, "selected": true}, {"id": otherTake, "entityId": target, "assetId": asset, "selected": false}}
	assets := []Row{{"id": asset, "sha256": "hash"}}
	state := func() []ScriptCoverageState { return ScriptCoverageStates(d, entities, takes, assets) }
	if state()[0].Review != "confirmed" || state()[1].Review != "unconfirmed" {
		t.Fatal("one evidence promoted another requirement")
	}
	takes[0]["selected"], takes[1]["selected"] = false, true
	if state()[0].Review != "needs_review" {
		t.Fatal("adoption change retained confirmation")
	}
	takes[0]["selected"], takes[1]["selected"] = true, false
	d.Confirmations[0].NeedsReview = true
	if state()[0].Review != "needs_review" {
		t.Fatal("imported approval became current")
	}
	d.Confirmations[0].NeedsReview = false
	entities = nil
	if s := state()[0]; s.BrokenLinks != 1 || s.Review != "needs_review" || s.Planning != "unplanned" {
		t.Fatalf("deleted target hidden %+v", s)
	}
	entities = []Row{{"id": target, "type": "shot"}}
	d.Links = append(d.Links, ScriptLink{ID: ID(), RequirementID: r.ID, Revision: 1, TargetEntityID: target, TakeID: ID()})
	if state()[0].Material != "available" {
		t.Fatal("missing second candidate hid an available first candidate")
	}
}
