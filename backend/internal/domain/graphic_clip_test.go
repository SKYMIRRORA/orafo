package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func graphicID(n int) string { return fmt.Sprintf("79000000-0000-4000-8000-%012d", n) }
func graphicFixture() (GraphicAnchorV1, GraphicSourceViewV1, GraphicUsageViewV1) {
	a := GraphicSourceAnchorV1{Kind: "transcript-segment-usage", TranscriptID: graphicID(1), TranscriptRevision: 3, SegmentID: graphicID(2), SegmentText: "观察这一变化", SourceStartTick: 1000, SourceEndTick: 2000, TakeID: graphicID(3), AssetID: graphicID(4), AssetSHA256: strings.Repeat("a", 64), UsageID: graphicID(5), UsageRevision: 7, OffsetTick: 0, LastResolvedStartTick: 9000}
	s := GraphicSourceViewV1{TranscriptID: a.TranscriptID, TranscriptRevision: a.TranscriptRevision, SegmentID: a.SegmentID, SegmentText: a.SegmentText, SourceStartTick: a.SourceStartTick, SourceEndTick: a.SourceEndTick, TakeID: a.TakeID, AssetID: a.AssetID, AssetSHA256: a.AssetSHA256}
	u := GraphicUsageViewV1{ID: a.UsageID, Revision: a.UsageRevision, TakeID: a.TakeID, Kind: "media", StartTick: 12000, DurationTick: 6000, SourceInTick: 0, Timebase: 1000, SourceTimebase: 1000, PlaybackRate: RenderRational{Numerator: 1, Denominator: 1}}
	return GraphicAnchorV1{Source: &a}, s, u
}
func TestGraphicClipProtectedPhasesAndExactOpacity(t *testing.T) {
	v := GraphicTimingV1{Version: 1, Timebase: 1000, DurationTick: 6000, EntryTick: 400, ExitTick: 300, MinimumHoldTick: 1000}
	next, err := v.ResizeHold(10000)
	if err != nil {
		t.Fatal(err)
	}
	phases, err := next.Phases()
	if err != nil || phases.Entry.End != 400 || phases.HoldTick != 9300 || phases.Exit.Start != 9700 {
		t.Fatalf("protected phases %+v %v", phases, err)
	}
	if _, err = v.ResizeHold(1699); err == nil {
		t.Fatal("accepted unreadable hold")
	}
	for _, c := range []struct{ tick, n, d int64 }{{-1, 0, 1}, {0, 0, 400}, {200, 200, 400}, {400, 1, 1}, {5699, 1, 1}, {5700, 300, 300}, {5850, 150, 300}, {6000, 0, 1}} {
		n, d, e := v.OpacityRatio(c.tick)
		if e != nil || n != c.n || d != c.d {
			t.Fatalf("tick %d got %d/%d %v", c.tick, n, d, e)
		}
	}
	v.EntryTick = 0
	v.ExitTick = 0
	n, d, e := v.OpacityRatio(0)
	if e != nil || n != 1 || d != 1 {
		t.Fatal("explicit zero phase")
	}
	v.EntryTick = graphicMaxSafeTick
	v.ExitTick = graphicMaxSafeTick
	v.MinimumHoldTick = graphicMaxSafeTick
	v.DurationTick = graphicMaxSafeTick
	if _, err = v.Phases(); err == nil {
		t.Fatal("sum overflow accepted")
	}
}
func TestGraphicClipExactUsageBindingAndExplicitOrphanRecovery(t *testing.T) {
	a, s, u := graphicFixture()
	r := ResolveGraphicAnchorV1(a, &s, &u)
	if r.State != "resolved" || r.StartTick != 13000 {
		t.Fatalf("initial %+v", r)
	}
	other := u
	other.ID = graphicID(99)
	if r = ResolveGraphicAnchorV1(a, &s, &other); r.State != "orphaned" || r.StartTick != 9000 {
		t.Fatal("rebound identical sentence in another usage")
	}
	u.StartTick += 2000
	u.Revision++
	s.TranscriptRevision++
	r = ResolveGraphicAnchorV1(a, &s, &u)
	if r.State != "resolved" || r.StartTick != 15000 || !r.SourceRevisionChanged || !r.UsageRevisionChanged {
		t.Fatalf("local move/unrelated revision %+v", r)
	}
	r = ResolveGraphicAnchorV1(a, &s, nil)
	if r.State != "orphaned" || r.StartTick != 9000 || a.Source == nil {
		t.Fatal("deleted target should preserve old position and kind")
	}
	fixed, err := FreezeGraphicAnchorV1(a, r)
	if err != nil || fixed.Absolute == nil || fixed.Absolute.StartTick != 9000 || fixed.Absolute.PreviousSource.UsageID != a.Source.UsageID {
		t.Fatal("explicit freeze loses provenance")
	}
	u.StartTick = 40000
	r = ResolveGraphicAnchorV1(fixed, &s, &u)
	if r.State != "resolved" || r.StartTick != 9000 {
		t.Fatal("absolute logo moved with unrelated usage")
	}
}
func TestGraphicClipChangedSourceRequiresReviewWithoutGuessing(t *testing.T) {
	a, s, u := graphicFixture()
	s.Alignment = "text_changed"
	if r := ResolveGraphicAnchorV1(a, &s, &u); r.State != "needs-review" || r.StartTick != 9000 {
		t.Fatal("matching text cannot bypass an unreviewed transcript timing state")
	}
	s.Alignment = "human_checked"
	if r := ResolveGraphicAnchorV1(a, &s, &u); r.State != "resolved" {
		t.Fatal("explicit original transcript timing review should allow binding")
	}
	for _, mutate := range []func(*GraphicSourceViewV1, *GraphicUsageViewV1){func(s *GraphicSourceViewV1, _ *GraphicUsageViewV1) { s.SegmentText += "！" }, func(s *GraphicSourceViewV1, _ *GraphicUsageViewV1) { s.SourceStartTick++ }, func(s *GraphicSourceViewV1, _ *GraphicUsageViewV1) { s.SourceEndTick++ }, func(s *GraphicSourceViewV1, _ *GraphicUsageViewV1) { s.AssetSHA256 = strings.Repeat("b", 64) }, func(_ *GraphicSourceViewV1, u *GraphicUsageViewV1) { u.TakeID = graphicID(99) }} {
		a, s, u := graphicFixture()
		mutate(&s, &u)
		r := ResolveGraphicAnchorV1(a, &s, &u)
		if r.State != "needs-review" || r.StartTick != 9000 {
			t.Fatalf("changed source %+v", r)
		}
	}
}
func TestGraphicClipRationalCeilAndTrimmedTarget(t *testing.T) {
	a, s, u := graphicFixture()
	u.SourceInTick = 1
	u.SourceTimebase = 48000
	u.PlaybackRate = RenderRational{Numerator: 3, Denominator: 2}
	n, err := GraphicSourceStartOnUsageV1(s.SourceStartTick, u)
	if err != nil || n != 12667 {
		t.Fatalf("ceil %d %v", n, err)
	}
	u.SourceInTick = 48001
	r := ResolveGraphicAnchorV1(a, &s, &u)
	if r.State != "invalid" || r.StartTick != 9000 {
		t.Fatal("trimmed target silently clamped")
	}
	u.SourceInTick = 0
	u.SourceTimebase = 1000
	u.PlaybackRate = RenderRational{Numerator: 1, Denominator: 1}
	u.StartTick = 0
	u.DurationTick = 1000
	if _, err = GraphicSourceStartOnUsageV1(1000, u); err == nil {
		t.Fatal("source out must be exclusive")
	}
	u.DurationTick = 6000
	a.Source.OffsetTick = -1001
	r = ResolveGraphicAnchorV1(a, &s, &u)
	if r.State != "invalid" || r.StartTick != 9000 {
		t.Fatal("negative offset silently clamped")
	}
}
func TestGraphicClipAnchorStrictWireAndNoSilentMissingZero(t *testing.T) {
	a, _, _ := graphicFixture()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var round GraphicAnchorV1
	if err = json.Unmarshal(raw, &round); err != nil || round.Source == nil || *round.Source != *a.Source {
		t.Fatalf("round trip %s %v", raw, err)
	}
	for _, raw := range []string{`{"kind":"absolute"}`, `{"kind":"absolute","startTick":null}`, `{"kind":"absolute","startTick":0,"startTick":1}`, `{"kind":"absolute","startTick":0,"usageId":"bad"}`, `{"kind":"absolute","startTick":0.1}`, `{"kind":"absolute","startTick":0,"previousSource":null}`, `{"kind":"absolute","startTick":0,"previousSource":{"kind":"transcript-segment-usage"}}`} {
		var v GraphicAnchorV1
		if json.Unmarshal([]byte(raw), &v) == nil {
			t.Fatalf("accepted malformed %s", raw)
		}
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	delete(fields, "offsetTick")
	bad, _ := json.Marshal(fields)
	if json.Unmarshal(bad, &round) == nil {
		t.Fatal("missing zero offset accepted")
	}
	if err = json.Unmarshal([]byte(`{"kind":"absolute","startTick":0}`), &round); err != nil || round.Absolute == nil || round.Source != nil {
		t.Fatal("explicit zero absolute should work and clear prior union arm")
	}
}
