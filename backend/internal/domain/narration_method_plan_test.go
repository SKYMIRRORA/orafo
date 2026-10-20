package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestNarrationMethodPlanSeparateLimitsStableIDsAndOwnedSource(t *testing.T) {
	s := NarrationMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "narration-method-source", Scope: NarrationMethodScopeV1{ID(), ID(), ID(), ID()}, Selection: NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &NarrationManuscriptSourceV1{Text: "原话 <>&"}}}
	i := NarrationMethodInputV1{Source: s.Selection, OutputMode: "dub", OutputTitle: "原声稿", Language: "zh"}
	b := NarrationMethodBudgetV1{3, 3, 120000, 2, 64, 600}
	id := ID()
	a, e := CompileNarrationMethodInitialPlanV1(id, i, s, b, 2)
	if e != nil {
		t.Fatal(e)
	}
	again, e := CompileNarrationMethodInitialPlanV1(id, i, s, b, 2)
	if e != nil || !reflect.DeepEqual(a, again) {
		t.Fatal("not stable", e)
	}
	if a.InitialASRRequired || a.InitialASRMilliseconds != 0 || len(a.Stages) != 5 {
		t.Fatal("invented initial transcription", a)
	}
	s.Selection.Manuscript.Text = "changed"
	if a.Source.Selection.Manuscript.Text != "原话 <>&" {
		t.Fatal("caller modified frozen source")
	}
	other, e := CompileNarrationMethodInitialPlanV1(ID(), a.Input, a.Source, b, 2)
	if e != nil || other.OutputEntityID == a.OutputEntityID {
		t.Fatal("new invocation reused target", e)
	}
	b.MaxTTSOperations = 0
	if _, e = CompileNarrationMethodInitialPlanV1(id, a.Input, a.Source, b, 2); e == nil {
		t.Fatal("ASR allowance substituted for missing TTS authorization")
	}
}
func TestNarrationMethodPlanOriginalMediaChargesOnlySelectedRange(t *testing.T) {
	s := NarrationMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "narration-method-source", Scope: NarrationMethodScopeV1{ID(), ID(), ID(), ID()}}
	p := NarrationMediaSourceV1{EntityID: ID(), EntityRevision: 1, TakeID: ID(), TakeRevision: 1, AssetID: ID(), SHA256: strings.Repeat("a", 64), StartTick: 700000, EndTick: 710000, Timebase: 1000}
	s.Selection = NarrationMethodSourceV1{Kind: "media", Media: &p}
	s.Media = &NarrationMethodMediaPinV1{EntityID: p.EntityID, EntityRevision: 1, TakeID: p.TakeID, TakeRevision: 1, AssetID: p.AssetID, SHA256: p.SHA256, Size: 200, DurationMS: 900000, StartMS: p.StartTick, EndMS: p.EndTick}
	s.AudioProof = &NarrationMethodAudioProofV1{AssetSHA256: p.SHA256, Size: 200, StartMS: p.StartTick, EndMS: p.EndTick, DecodedSamples: 240000, SampleRate: 24000, PCM_SHA256: strings.Repeat("b", 64)}
	i := NarrationMethodInputV1{Source: s.Selection, OutputMode: "preserve-audio", OutputTitle: "原片字幕", Language: "zh"}
	b := NarrationMethodBudgetV1{0, 1, 10000, 1, 64, 600}
	pv, e := CompileNarrationMethodInitialPlanV1(ID(), i, s, b, 1)
	if e != nil || pv.InitialASRMilliseconds != 10000 {
		t.Fatal(pv, e)
	}
	b.MaxASRMilliseconds = 9999
	if _, e = CompileNarrationMethodInitialPlanV1(ID(), i, s, b, 1); e == nil {
		t.Fatal("ASR exceeded explicit time budget")
	}
	raw, _ := json.Marshal(b)
	var decoded NarrationMethodBudgetV1
	if e = json.Unmarshal([]byte(strings.Replace(string(raw), `"maxASROperations":1`, `"maxASROperations":null`, 1)), &decoded); e == nil {
		t.Fatal("null budget accepted")
	}
}
