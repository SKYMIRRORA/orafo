package domain

import (
	"encoding/json"
	"testing"
)

func narrationSubtitleTrackTest() NarrationSubtitleTrackV1 {
	id, take, asset, person := ID(), ID(), ID(), ID()
	hash := ScriptHash("actual test fixture")
	return NarrationSubtitleTrackV1{SentenceID: ID(), TakeID: take, AssetID: asset, SHA256: hash, Samples: 1000, SourceStartMS: 0, SourceEndMS: 41, PauseAfterMS: 500, Transcript: NarrationMethodTranscriptSnapshotV1{ID: id, Revision: 1, Source: TranscriptSource{TakeID: take, AssetID: asset, SHA256: hash, StartTick: 0, EndTick: 41, Timebase: 1000}, Document: TranscriptDocument{SchemaVersion: 1, Segments: []TranscriptSegment{{ID: ID(), StartTick: 1, EndTick: 40, Text: "逐字核对", SpeakerID: person, Alignment: "human_checked"}}, Speakers: []TranscriptSpeaker{{ID: person, Label: "旁白", Confirmed: true, ConfirmedBy: ID()}}}}}
}
func TestNarrationSubtitleActualSampleOffsetsAndSeparateStyle(t *testing.T) {
	a, b := narrationSubtitleTrackTest(), narrationSubtitleTrackTest()
	b.PauseAfterMS = 0
	p, e := CompileNarrationSubtitlesV1(ScriptHash("source"), []NarrationSubtitleTrackV1{a, b}, DefaultCaptionStyle())
	if e != nil {
		t.Fatal(e)
	}
	// First 1000 samples plus 12000 pause samples -> 541 2/3 ms.
	// A source cue 1..40ms therefore maps inward to 543..581ms.
	if p.Cues[1].StartTick != 543 || p.Cues[1].EndTick != 581 || p.OriginalSamples != 14000 || p.OutputDurationMS != 584 || p.StyleLocation != "subtitle-style.json" {
		t.Fatal(p)
	}
	raw, _ := json.Marshal(p)
	var again NarrationSubtitlePlanV1
	if json.Unmarshal(raw, &again) != nil || again.Digest != p.Digest {
		t.Fatal("plan not stable")
	}
}
func TestNarrationSubtitleMissingForeignOrUnreviewedSourceCannotPass(t *testing.T) {
	for _, kind := range []string{"missing", "unconfirmed-speaker", "unconfirmed-time", "other-take", "blank", "duplicate-segment", "range", "overlap"} {
		t.Run(kind, func(t *testing.T) {
			v := narrationSubtitleTrackTest()
			switch kind {
			case "missing":
				v.Transcript.Document.Segments = nil
			case "unconfirmed-speaker":
				v.Transcript.Document.Speakers[0].Confirmed = false
			case "unconfirmed-time":
				v.Transcript.Document.Segments[0].Alignment = "provider"
			case "other-take":
				v.Transcript.Source.TakeID = ID()
			case "blank":
				v.Transcript.Document.Segments[0].Text = " "
			case "duplicate-segment":
				v.Transcript.Document.Segments = append(v.Transcript.Document.Segments, v.Transcript.Document.Segments[0])
			case "range":
				v.Transcript.Source.EndTick = 40
			case "overlap":
				p := v.Transcript.Document.Segments[0]
				p.ID = ID()
				p.StartTick = 10
				v.Transcript.Document.Segments = append(v.Transcript.Document.Segments, p)
			}
			if _, e := CompileNarrationSubtitlesV1(ScriptHash("source"), []NarrationSubtitleTrackV1{v}, DefaultCaptionStyle()); e == nil {
				t.Fatal("invalid alignment passed")
			}
		})
	}
}
