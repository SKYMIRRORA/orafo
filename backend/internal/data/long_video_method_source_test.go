package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func longVideoSourceFixture() (domain.LongVideoMethodSourceSelectionV1, []domain.LongVideoMethodTranscriptPartV1) {
	source := domain.TranscriptSource{EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: strings.Repeat("a", 64), MIME: "video/mp4", DurationTick: 600000, Timebase: 1000}
	sel := domain.LongVideoMethodSourceSelectionV1{Transcripts: []domain.LongVideoMethodTranscriptRefV1{}}
	parts := []domain.LongVideoMethodTranscriptPartV1{}
	for i := 0; i < 2; i++ {
		m := source
		m.StartTick = int64(i * 300000)
		m.EndTick = int64((i + 1) * 300000)
		d := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s", Label: "原声音", Confirmed: true}}, Segments: []domain.TranscriptSegment{{ID: domain.ID(), StartTick: m.StartTick, EndTick: m.StartTick + 18000, Text: "保留完整表达", SpeakerID: "s", Alignment: "human_checked"}}}
		raw, _ := json.Marshal(d)
		var original domain.TranscriptDocument
		if e := json.Unmarshal(raw, &original); e != nil {
			panic(e)
		}
		ref := domain.LongVideoMethodTranscriptRefV1{TranscriptID: domain.ID(), Revision: 2, ContentSHA256: domain.ScriptHash(string(raw))}
		sel.Transcripts = append(sel.Transcripts, ref)
		parts = append(parts, domain.LongVideoMethodTranscriptPartV1{Selection: ref, Media: m, Document: d, OriginalDocument: original, OriginalSHA256: domain.ScriptHash(string(raw))})
	}
	return sel, parts
}
func TestLongVideoCompleteTypedSourcePreservesEachOriginal(t *testing.T) {
	sel, parts := longVideoSourceFixture()
	before, _ := json.Marshal(parts)
	out, e := BuildLongVideoMethodSourceV1(sel, parts)
	if e != nil {
		t.Fatal(e)
	}
	after, _ := json.Marshal(parts)
	if string(before) != string(after) || len(out.Parts) != 2 || out.Media.EndTick != 600000 || len(out.Document.Segments) != 2 || out.Document.Segments[1].StartTick != 300000 {
		t.Fatal("lost or rewrote original time/source")
	}
	parts[0], parts[1] = parts[1], parts[0]
	if _, e = BuildLongVideoMethodSourceV1(sel, parts); e != nil {
		t.Fatal("range order should be derived from actual time", e)
	}
}

func TestLongVideoEighteenMinuteCollectionCannotExceedOriginalASRRange(t *testing.T) {
	selection, originals := longVideoSourceFixture()
	selection.Transcripts = nil
	parts := []domain.LongVideoMethodTranscriptPartV1{}
	points := []int64{0, 300000, 600000, 900000, 1122000}
	for i := 0; i < len(points)-1; i++ {
		p := originals[0]
		p.Selection.TranscriptID = domain.ID()
		p.Media.DurationTick, p.Media.StartTick, p.Media.EndTick = 1122000, points[i], points[i+1]
		p.Document.Segments = []domain.TranscriptSegment{{ID: domain.ID(), StartTick: points[i], EndTick: points[i] + 18000, Text: "完整十八分四十二秒素材中的校正句段", SpeakerID: "s", Alignment: "human_checked"}}
		p.OriginalDocument = p.Document
		raw, _ := json.Marshal(p.Document)
		p.Selection.ContentSHA256, p.OriginalSHA256 = domain.ScriptHash(string(raw)), domain.ScriptHash(string(raw))
		selection.Transcripts = append(selection.Transcripts, p.Selection)
		parts = append(parts, p)
	}
	out, err := BuildLongVideoMethodSourceV1(selection, parts)
	if err != nil || out.Media.EndTick != 1122000 || len(out.Parts) != 4 || len(out.Document.Segments) != 4 {
		t.Fatal("complete 18:42 collection lost", err)
	}
	// A forged single source range must not silently bypass the original
	// transcript.start 500-second limit, even if its typed digest is consistent.
	p := parts[0]
	p.Media.EndTick = 1122000
	if _, err = BuildLongVideoMethodSourceV1(domain.LongVideoMethodSourceSelectionV1{Transcripts: []domain.LongVideoMethodTranscriptRefV1{p.Selection}}, []domain.LongVideoMethodTranscriptPartV1{p}); err == nil {
		t.Fatal("accepted an over-budget ASR source range")
	}
}
func TestLongVideoSourceCannotSkipOverlapMixOrFabricateReview(t *testing.T) {
	for name, mutate := range map[string]func(*domain.LongVideoMethodSourceSelectionV1, []domain.LongVideoMethodTranscriptPartV1){"gap": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Media.StartTick++
	}, "overlap": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Media.StartTick--
	}, "foreign-take": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Media.TakeID = domain.ID()
	}, "foreign-sha": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Media.SHA256 = strings.Repeat("b", 64)
	}, "omit-end": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Media.EndTick--
	}, "wrong-full-typed-sha": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Document.Speakers[0].Label = "changed"
	}, "duplicate-source-part": func(_ *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Selection = p[0].Selection
	}, "speaker-unconfirmed": func(s *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Document.Speakers[0].Confirmed = false
		raw, _ := json.Marshal(p[1].Document)
		p[1].Selection.ContentSHA256 = domain.ScriptHash(string(raw))
		s.Transcripts[1] = p[1].Selection
	}, "unconfirmed": func(s *domain.LongVideoMethodSourceSelectionV1, p []domain.LongVideoMethodTranscriptPartV1) {
		p[1].Document.Segments[0].Alignment = "provider"
		raw, _ := json.Marshal(p[1].Document)
		p[1].Selection.ContentSHA256 = domain.ScriptHash(string(raw))
		s.Transcripts[1] = p[1].Selection
	}} {
		t.Run(name, func(t *testing.T) {
			s, p := longVideoSourceFixture()
			mutate(&s, p)
			if _, e := BuildLongVideoMethodSourceV1(s, p); e == nil {
				t.Fatal("accepted incomplete or unreviewed source")
			}
		})
	}
}
