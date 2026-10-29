package domain

import (
	"encoding/json"
	"math"
	"testing"
)

func animationFixture() (DesignDocumentV1, LayerAnimationRequestV1) {
	color := "#ff0000"
	doc := DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []DesignLayerV1{{ID: "square", Type: "rect", X: 8, Y: 20, Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	r := LayerAnimationRequestV1{SchemaVersion: 1, OperationID: ID(), BranchID: ID(), DesignEntityID: ID(), DesignRevision: 1, DesignDigest: RenderDigest(doc), DurationTick: 1000, FPS: 12, Tracks: []LayerAnimationTrackV1{{LayerID: "square", Keyframes: []LayerAnimationKeyframeV1{{Tick: 0, X: 8, Y: 20, Opacity: 1}, {Tick: 1000, X: 80, Y: 20, Opacity: 1}}}}}
	return doc, r
}
func TestLayerAnimationExactFrameInterpolationAndSourcePreservation(t *testing.T) {
	doc, r := animationFixture()
	before := RenderDigest(doc)
	mid, err := r.Frame(doc, 6)
	if err != nil || math.Abs(mid.Elements[0].X-44) > 1e-12 {
		t.Fatal(mid, err)
	}
	if RenderDigest(doc) != before || doc.Elements[0].X != 8 {
		t.Fatal("frame sampling mutated original design")
	}
	if _, err = r.Frame(doc, 12); err == nil {
		t.Fatal("end-exclusive frame was accepted")
	}
	r.Tracks[0].Keyframes[1].Tick = 900
	if r.Validate(doc) == nil {
		t.Fatal("missing explicit end keyframe accepted")
	}
}
func TestLayerAnimationRejectsUnpinnedLayerAndMalformedNumericKeys(t *testing.T) {
	doc, r := animationFixture()
	r.Tracks[0].LayerID = "different"
	if r.Validate(doc) == nil {
		t.Fatal("unknown layer accepted")
	}
	_, r = animationFixture()
	r.DesignDigest = "changed"
	if r.Validate(doc) == nil {
		t.Fatal("changed complete design accepted")
	}
	var k LayerAnimationKeyframeV1
	for _, raw := range []string{`{"tick":0,"x":1,"y":2,"rotation":0}`, `{"tick":0,"tick":1,"x":1,"y":2,"rotation":0,"opacity":1}`, `{"tick":0,"x":1,"y":2,"rotation":0,"opacity":1,"easing":"bounce"}`} {
		if json.Unmarshal([]byte(raw), &k) == nil {
			t.Fatal("ambiguous or missing key fields accepted", raw)
		}
	}
}
