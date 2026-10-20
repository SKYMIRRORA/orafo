package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSeriesMediaManuscriptHasExplicitHumanOriginWithoutInventedTiming(t *testing.T) {
	in, master := seriesPlanFixture(t)
	original, _ := json.Marshal(in.Source)
	if strings.Contains(string(original), `"text"`) {
		t.Fatal("legacy selection serialization changed")
	}
	master.Selection.Media.Text = &SeriesMediaTextSelectionV1{Kind: "manuscript", Manuscript: &SeriesManuscriptV1{Text: " 作者的完整原话 <>&🙂\n\n第二段。", Confirmed: true}}
	in.Source = master.Selection
	plan, e := CompileSeriesAdaptationInitialPlanV1(ID(), in, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	if len(plan.TextUnits) != 2 || plan.TextUnits[0].Unit.Text != " 作者的完整原话 <>&🙂" || plan.TextUnits[0].AnchorKind != "human-manuscript" || plan.TextUnits[0].Range != nil || plan.Master.MediaTranscript != nil || len(plan.Master.Fonts) != 0 {
		t.Fatal("invented source or lost original", plan.TextUnits)
	}
	next, e := CompileSeriesAdaptationInitialPlanV1(plan.InvocationID, in, master, 1)
	if e != nil || !reflect.DeepEqual(plan, next) {
		t.Fatal("unstable source identities", e)
	}
	master.Selection.Media.Text.Manuscript.Text = "后来修改"
	master.Selection.Media.Text.Manuscript.Confirmed = false
	if _, e = CompileSeriesAdaptationInitialPlanV1(plan.InvocationID, in, master, 1); e == nil {
		t.Fatal("changed unchecked manuscript accepted")
	}
	if plan.TextUnits[0].Unit.Text != " 作者的完整原话 <>&🙂" {
		t.Fatal("saved source changed with caller")
	}
	var selection SeriesMediaTextSelectionV1
	if e = json.Unmarshal([]byte(`{"kind":"manuscript","manuscript":{"text":"原文","confirmed":true},"transcript":{"id":"x","revision":1}}`), &selection); e == nil {
		t.Fatal("mixed source union")
	}
}

func TestSeriesMediaTranscriptRequiresWholeHumanCheckedOriginalRange(t *testing.T) {
	_, master := seriesPlanFixture(t)
	m := *master.Selection.Media
	m.Range = SeriesTimeRangeV1{StartTick: 1000, EndTick: 5000, Timebase: 1000}
	id := ID()
	m.Text = &SeriesMediaTextSelectionV1{Kind: "transcript", Transcript: &SeriesTranscriptPinV1{ID: id, Revision: 3}}
	snapshot := &SeriesTranscriptSnapshotV1{ID: id, Revision: 3, Source: TranscriptSource{EntityID: m.EntityID, TakeID: m.TakeID, AssetID: m.AssetID, SHA256: m.SHA256, StartTick: 0, EndTick: 9000, Timebase: 1000}, Document: TranscriptDocument{SchemaVersion: 1, Segments: []TranscriptSegment{{ID: ID(), StartTick: 1200, EndTick: 3000, Text: "真实校对原句", Alignment: "human_checked"}}}}
	units, e := SeriesMediaTextUnitsV1(m, snapshot)
	if e != nil || len(units) != 1 || units[0].Unit.Revision != 3 || units[0].Range.StartTick != 1200 || units[0].AnchorID != id {
		t.Fatal(units, e)
	}
	for _, mutate := range []func(*SeriesTranscriptSnapshotV1){
		func(s *SeriesTranscriptSnapshotV1) { s.Source.TakeID = ID() },
		func(s *SeriesTranscriptSnapshotV1) { s.Source.EndTick = 4000 },
		func(s *SeriesTranscriptSnapshotV1) { s.Document.Segments[0].Alignment = "provider" },
		func(s *SeriesTranscriptSnapshotV1) { s.Document.Segments[0].StartTick = 999 },
		func(s *SeriesTranscriptSnapshotV1) { s.Document.Segments = []TranscriptSegment{} },
	} {
		raw, _ := json.Marshal(snapshot)
		var changed SeriesTranscriptSnapshotV1
		_ = json.Unmarshal(raw, &changed)
		mutate(&changed)
		if _, e = SeriesMediaTextUnitsV1(m, &changed); e == nil {
			t.Fatal("invalid original transcript accepted", changed)
		}
	}
}
