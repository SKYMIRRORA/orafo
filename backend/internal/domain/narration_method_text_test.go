package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestNarrationMethodDraftRetainsEveryOriginalRuneAndNeverConfirmsHumanReview(t *testing.T) {
	original := "  原话🙂。\n\n  <>&真的？ 尾行\n  "
	s := NarrationMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "narration-method-source", Scope: NarrationMethodScopeV1{ID(), ID(), ID(), ID()}, Selection: NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &NarrationManuscriptSourceV1{Text: original}}}
	parent := ID()
	d, e := NarrationInitialTextDraftV1(parent, s, nil)
	if e != nil {
		t.Fatal(e)
	}
	texts := []string{}
	for _, sentence := range d.Sentences {
		texts = append(texts, sentence.Text)
		if sentence.TextConfirmed || len(sentence.Source) != 0 {
			t.Fatal("draft fabricated approval or ASR")
		}
	}
	if strings.Join(texts, "") != original || d.Speakers[0].Confirmed {
		t.Fatal("original normalized or speaker guessed")
	}
	again, e := NarrationInitialTextDraftV1(parent, s, nil)
	if e != nil || !reflect.DeepEqual(d, again) {
		t.Fatal("initial reread changed stable sentences", e)
	}
	if ValidateNarrationTextDraftV1(d, true) == nil {
		t.Fatal("unchecked draft became source approval")
	}
	s.Selection.Manuscript.Text = strings.Repeat("句。", 121)
	if _, e = NarrationInitialTextDraftV1(parent, s, nil); e == nil {
		t.Fatal("long source silently truncated")
	}
}
func TestNarrationMethodDraftActualTranscriptRangeSpeakerAndSplitBoundary(t *testing.T) {
	m := NarrationMediaSourceV1{EntityID: ID(), EntityRevision: 1, TakeID: ID(), TakeRevision: 1, AssetID: ID(), SHA256: strings.Repeat("a", 64), StartTick: 1000, EndTick: 6000, Timebase: 1000}
	s := NarrationMethodSourceSnapshotV1{SchemaVersion: 1, Kind: "narration-method-source", Scope: NarrationMethodScopeV1{ID(), ID(), ID(), ID()}, Selection: NarrationMethodSourceV1{Kind: "media", Media: &m}, Media: &NarrationMethodMediaPinV1{EntityID: m.EntityID, EntityRevision: 1, TakeID: m.TakeID, TakeRevision: 1, AssetID: m.AssetID, SHA256: m.SHA256, Size: 123, DurationMS: 10000, StartMS: 1000, EndMS: 6000}, AudioProof: &NarrationMethodAudioProofV1{AssetSHA256: m.SHA256, Size: 123, StartMS: 1000, EndMS: 6000, DecodedSamples: 120000, SampleRate: 24000, PCM_SHA256: strings.Repeat("b", 64)}}
	tr := NarrationMethodTranscriptSnapshotV1{ID: ID(), Revision: 2, Source: TranscriptSource{EntityID: m.EntityID, TakeID: m.TakeID, AssetID: m.AssetID, SHA256: m.SHA256, StartTick: 0, EndTick: 10000, Timebase: 1000}, Document: TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []TranscriptSpeaker{{ID: "a", Label: "访谈者"}, {ID: "b", Label: "受访者"}}, Segments: []TranscriptSegment{{ID: ID(), StartTick: 200, EndTick: 800, Text: "未选择的片头", SpeakerID: "a"}, {ID: ID(), StartTick: 900, EndTick: 2500, Text: "跨边界原句", SpeakerID: "a"}, {ID: ID(), StartTick: 3000, EndTick: 5000, Text: "完整原句", SpeakerID: "b"}}}}
	if _, e := NarrationInitialTextDraftV1(ID(), s, nil); e == nil {
		t.Fatal("no ASR result became draft")
	}
	d, e := NarrationInitialTextDraftV1(ID(), s, &tr)
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Sentences) != 2 || len(d.Speakers) != 2 || d.Sentences[0].Source[0].StartMS != 1000 || !d.Sentences[0].BoundaryNeedsReview || d.Sentences[1].BoundaryNeedsReview || d.Sentences[0].Text != "跨边界原句" {
		t.Fatal("wrong actual source mapping", d)
	}
	for _, speaker := range d.Speakers {
		if speaker.Confirmed {
			t.Fatal("ASR speaker mistaken for human confirmation")
		}
	}
	tr.Source.TakeID = ID()
	if _, e = NarrationInitialTextDraftV1(ID(), s, &tr); e == nil {
		t.Fatal("other Take transcript accepted")
	}
}
