package data

import (
	"fmt"
	"orafo/internal/domain"
	"testing"
)

func TestLongVideoProtectedPausesRetainMediaButDoNotStretchCaptions(t *testing.T) {
	selection, parts := longVideoSourceFixture()
	source, e := BuildLongVideoMethodSourceV1(selection, parts)
	if e != nil {
		t.Fatal(e)
	}
	source.Document.Segments = nil
	entries := []domain.LongVideoMethodEntryV1{}
	for i, span := range [][2]int64{{0, 5500}, {6500, 11000}, {12500, 18000}} {
		id := domain.ID()
		source.Document.Segments = append(source.Document.Segments, domain.TranscriptSegment{ID: id, StartTick: span[0], EndTick: span[1], Text: "完整原句", SpeakerID: "s", Alignment: "human_checked"})
		entries = append(entries, domain.LongVideoMethodEntryV1{Key: fmt.Sprintf("e%d", i+1), SegmentID: id, SourceStartTick: int64(i * 6000), SourceEndTick: int64((i + 1) * 6000), CaptionText: "完整原句", Reason: "保留停顿与完整语境"})
	}
	in := domain.LongVideoMethodInputV1{Source: selection, Goal: "保留完整表达", TargetAudience: "观众", Count: 1, MinDurationTick: 18000, MaxDurationTick: 18000, Formats: []string{"vertical"}, ProtectedRanges: []domain.LongVideoMethodProtectedRangeV1{{ID: domain.ID(), StartTick: 4000, EndTick: 14000, Reason: "条件与结论不可截断"}}, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}
	proposal := domain.LongVideoMethodProposalV1{SchemaVersion: 1, Title: "连续语境", Shorts: []domain.LongVideoMethodShortV1{{Key: "s1", Title: "完整表达", Hook: "保持条件", Reason: "原声与句间停顿", Entries: entries, Variants: []domain.LongVideoMethodVariantV1{{Format: "vertical", Visual: domain.DefaultClipVisual()}}, CoverSourceTick: 7000, CoverTitle: "完整表达", BRollSuggestions: []string{}}}}
	preview, e := BuildLongVideoMethodDraftPreviewV1(domain.ID(), in, source, proposal)
	if e != nil {
		t.Fatal(e)
	}
	if !preview.Ready || len(preview.Cuts) != 1 || preview.Cuts[0].Plan.EndTick != 18000 {
		t.Fatal(preview)
	}
	for i, clip := range preview.Cuts[0].Plan.Clips {
		seg := source.Document.Segments[i]
		if clip.SourceStartTick != int64(i*6000) || clip.SourceEndTick != int64((i+1)*6000) || clip.Caption.StartTick != seg.StartTick || clip.Caption.EndTick != seg.EndTick {
			t.Fatal("media pause removed or caption stretched into silence", clip)
		}
	}
	if len(preview.DiagnosticIDs) != 2 {
		t.Fatal("each actual cut still needs independent review", preview.DiagnosticIDs)
	}
}
