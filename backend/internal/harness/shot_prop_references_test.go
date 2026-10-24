package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

func TestShotPropTargetFenceRequiresExplicitCompleteSetShape(t *testing.T) {
	target := uuid.NewString()
	binding := uuid.NewString()
	for _, tc := range []struct {
		name   string
		target *ShotReferenceTargetFence
		valid  bool
	}{
		{"legacy", nil, true},
		{"empty-confirmation", &ShotReferenceTargetFence{EntityID: target, EntityRevision: 1, PropBindings: []ShotPropBindingFence{}}, true},
		{"nil-set", &ShotReferenceTargetFence{EntityID: target, EntityRevision: 1}, false},
		{"one", &ShotReferenceTargetFence{EntityID: target, EntityRevision: 1, PropBindings: []ShotPropBindingFence{{binding, 1}}}, true},
		{"duplicate", &ShotReferenceTargetFence{EntityID: target, EntityRevision: 1, PropBindings: []ShotPropBindingFence{{binding, 1}, {binding, 1}}}, false},
		{"invalid-revision", &ShotReferenceTargetFence{EntityID: target, EntityRevision: 0, PropBindings: []ShotPropBindingFence{}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateShotReferenceTarget(tc.target); (got == nil) != tc.valid {
				t.Fatal(got)
			}
		})
	}
}

func TestShotPropMaterialPreservesSemanticHashAndReadableWireOrder(t *testing.T) {
	shot := filmContinuityEntity{ID: uuid.NewString(), Kind: "shot", Title: "本镜", Design: filmRuntimeShot("robot", "girl", "scene")}
	subjects := []filmContinuityEntity{{ID: "robot", Kind: "character", Title: "机器人", Design: filmRuntimeCharacter("机器人")}, {ID: "girl", Kind: "character", Title: "女孩", Design: filmRuntimeCharacter("女孩")}, {ID: "scene", Kind: "location", Title: "门廊", Design: filmRuntimeScene()}}
	material, policy, err := filmStageMaterial(shot, subjects, "image")
	if err != nil {
		t.Fatal(err)
	}
	before := canonicalFilmPrompt(material, policy)
	p := shotPropReference{EntityID: uuid.NewString(), Title: "红信封", Content: "封口蜡印保持完整", SHA256: strings.Repeat("a", 64)}
	addFilmPropMaterial(material, []shotPropReference{p})
	prompt := canonicalFilmPrompt(material, policy, []string{p.EntityID, "scene"})
	if before == prompt || !strings.Contains(prompt, "参考图1对应【红信封】") || !strings.Contains(prompt, p.Content) || strings.Contains(prompt, "END_ONLY_") {
		t.Fatal(prompt)
	}
	digest := filmStageDigest(material)
	rows := filmRows(material["propReferences"])
	rows[0]["entityId"] = uuid.NewString()
	material["propReferences"] = rows
	if digest != filmStageDigest(material) {
		t.Fatal("physical UUID remap changed semantic first-frame fingerprint")
	}
	rows[0]["sha256"] = strings.Repeat("b", 64)
	if digest == filmStageDigest(material) {
		t.Fatal("real prop original change did not invalidate first frame")
	}
	if domain.Number(material, "projectionVersion") != 2 {
		t.Fatal("props must not invent a fixture state schema")
	}
}

func TestShotPropControlConsumptionRequiresActualFrozenImage(t *testing.T) {
	shot, prop, take, asset, binding := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	sha := strings.Repeat("a", 64)
	spec := domain.ReferenceSpec{SourceEntityID: prop, TargetEntityID: shot, TakeID: take, SourceRevision: 2, Role: "object", VersionPolicy: "fixed", Status: "confirmed", Polarity: "include", Range: domain.ReferenceRange{Kind: "whole"}}
	row := domain.Row{"bindingId": binding, "revision": 1, "spec": spec, "source": domain.Row{"entityId": prop, "entityRevision": 2, "type": "prop", "takeId": take, "takeRevision": 2, "asset": domain.Row{"id": asset, "sha256": sha}}}
	run := Run{Modality: "image", Scope: Scope{ObjectIDs: []string{shot}}, ReferenceAssetIDs: []string{asset}, ReferenceFence: &ReferenceFence{References: []ProjectReferenceFence{{EntityID: prop, TakeID: take, AssetID: asset, SourceVersion: ReferenceSourceVersion{EntityRevision: 2, TakeRevision: 2, SHA256: sha, BindingID: binding, BindingRevision: 1}}}, Target: &ShotReferenceTargetFence{EntityID: shot, EntityRevision: 1, PropBindings: []ShotPropBindingFence{{binding, 1}}}}}
	if !referenceConsumed(run, row) {
		t.Fatal("actual fenced multi-image prop not consumed")
	}
	for _, kind := range []string{"missing-image", "missing-target", "missing-binding", "wrong-target", "wrong-snapshot"} {
		t.Run(kind, func(t *testing.T) {
			var copy Run
			_ = json.Unmarshal(marshal(run), &copy)
			var r domain.Row
			_ = json.Unmarshal(marshal(row), &r)
			switch kind {
			case "missing-image":
				copy.ReferenceAssetIDs = nil
			case "missing-target":
				copy.ReferenceFence.Target = nil
			case "missing-binding":
				copy.ReferenceFence.Target.PropBindings = []ShotPropBindingFence{}
			case "wrong-target":
				copy.ReferenceFence.Target.EntityID = uuid.NewString()
			case "wrong-snapshot":
				source := domain.DecodeRow(r["source"])
				source["type"] = "character"
				r["source"] = source
			}
			if referenceConsumed(copy, r) {
				t.Fatal("unconsumed control silently treated as actual image", kind)
			}
		})
	}
	legacy := run
	legacy.ReferenceFence = nil
	legacy.ReferenceInputs = []FrozenReferenceInput{{BindingID: binding, BindingRevision: 1, Role: "object", VersionPolicy: "fixed"}}
	if referenceConsumed(legacy, row) {
		t.Fatal("prop expanded legacy identity capability")
	}
}

func TestShotPropEmptyAssetReplayOnlyNormalizesExplicitTargetProtocol(t *testing.T) {
	legacy := Run{}
	incoming := CreateRunRequest{ReferenceAssetIDs: []string{}}
	if sameReferenceAssetRequest(legacy, incoming) {
		t.Fatal("legacy nil/empty contract silently changed")
	}
	fence := &ReferenceFence{References: []ProjectReferenceFence{}, Target: &ShotReferenceTargetFence{EntityID: uuid.NewString(), EntityRevision: 1, PropBindings: []ShotPropBindingFence{}}}
	legacy.ReferenceFence = fence
	incoming.ReferenceFence = fence
	if !sameReferenceAssetRequest(legacy, incoming) {
		t.Fatal("explicit zero-image target lost original replay after omitempty serialization")
	}
	incoming.ReferenceAssetIDs = []string{uuid.NewString()}
	if sameReferenceAssetRequest(legacy, incoming) {
		t.Fatal("replay accepted added reference")
	}
}
