package domain

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestNarrationMethodStrictTwoSourcesAndCompleteOriginal(t *testing.T) {
	text := "  原话 <>& 🌤\n第二句。  "
	source := NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &NarrationManuscriptSourceV1{Text: text, Document: &NarrationManuscriptPinV1{ID(), 2, ScriptHash(text)}}}
	raw, e := json.Marshal(source)
	if e != nil {
		t.Fatal(e)
	}
	var got NarrationMethodSourceV1
	if e = json.Unmarshal(raw, &got); e != nil || !reflect.DeepEqual(source, got) {
		t.Fatal(e, got)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"kind":"manuscript"`, `"kind":"manuscript","media":null`, 1),
		strings.Replace(string(raw), `"kind":"manuscript"`, `"kind":"manuscript","kind":"media"`, 1),
		`{"kind":"manuscript","manuscript":{"text":"a","document":null}}`,
		`{"kind":"manuscript","manuscript":{"text":"\ud800"}}`,
		`{"kind":"manuscript","manuscript":{"text":"a","unknown":true}}`,
		strings.Replace(string(raw), `"revision":2`, `"revision":2,"extra":"smuggled"`, 1),
	} {
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatalf("accepted malformed source %s", bad)
		}
	}
	source.Manuscript.Text += "新字"
	if source.Validate() == nil {
		t.Fatal("changed original kept old digest")
	}
}
func TestNarrationMethodSourceRangeDoesNotTruncateOrOverflow(t *testing.T) {
	s := NarrationMethodSourceV1{Kind: "media", Media: &NarrationMediaSourceV1{EntityID: ID(), EntityRevision: 2, TakeID: ID(), TakeRevision: 3, AssetID: ID(), SHA256: strings.Repeat("a", 64), StartTick: 3600000, EndTick: 4100000, Timebase: 1000}}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, r := range [][3]int64{{3600000, 4100001, 1000}, {-1, 1, 1000}, {0, math.MaxInt64, 1000}, {2, 1, 1000}, {0, 1000, 48000}} {
		s.Media.StartTick, s.Media.EndTick, s.Media.Timebase = r[0], r[1], r[2]
		if s.Validate() == nil {
			t.Fatal("bad fixed range", r)
		}
		if s.Media.EndTick != r[1] {
			t.Fatal("source was truncated")
		}
	}
	input := NarrationMethodInputV1{Source: NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &NarrationManuscriptSourceV1{Text: "原话"}}, OutputMode: "preserve-audio", OutputTitle: "声稿", Language: "Chinese"}
	if input.Validate() == nil {
		t.Fatal("manuscript cannot preserve nonexistent audio")
	}
}
func TestNarrationMethodDefinitionRequiresAllFiveHumanGroupsAndAudioOutput(t *testing.T) {
	v := NarrationMethodExecutionV1{1, "narration-caption", "narration-caption-v1", strings.Repeat("a", 64), 120, 500000, "audio-subtitle", NarrationMethodStageDefinitionsV1()}
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	var got NarrationMethodExecutionV1
	if e := json.Unmarshal(b, &got); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*NarrationMethodExecutionV1){func(v *NarrationMethodExecutionV1) { v.Stages = v.Stages[:4] }, func(v *NarrationMethodExecutionV1) { v.Stages[2].RequiresReview = false }, func(v *NarrationMethodExecutionV1) { v.OutputKind = "video" }, func(v *NarrationMethodExecutionV1) { v.Stages[2].DependsOn = []string{"source"} }} {
		var next NarrationMethodExecutionV1
		_ = json.Unmarshal(b, &next)
		mutate(&next)
		if next.Validate() == nil {
			t.Fatal("invalid domain method accepted")
		}
	}
}
func narrationTestSpeech() SpeechDocument {
	voice := VoiceVersion{ID: ID(), RoleID: ID(), Version: 1, Name: "旁白", Provider: "dashscope", Model: "qwen-tts", Voice: "Cherry", Language: "Chinese"}
	d := SpeechDocument{SchemaVersion: 1, Voices: []VoiceVersion{voice}, RetiredSegmentIDs: []string{}}
	for _, text := range []string{"街角店门打开。", "阿岚递出热茶。", "一天开始了。"} {
		s := SpeechSegment{ID: ID(), Text: text, ContentRevision: 1, VoiceVersionID: voice.ID, PauseAfterMS: 250, SelectedTakeID: ID()}
		s.SelectedDigest = SpeechSegmentDigest(s, voice)
		d.Segments = append(d.Segments, s)
	}
	return d
}
func cloneNarrationSpeech(v SpeechDocument) SpeechDocument {
	b, _ := json.Marshal(v)
	var next SpeechDocument
	_ = json.Unmarshal(b, &next)
	return next
}
func TestNarrationMethodChangeOneSentenceOnlyInvalidatesItsAudioAndAlignment(t *testing.T) {
	old := narrationTestSpeech()
	before, _ := json.Marshal(old)
	next := cloneNarrationSpeech(old)
	next.Segments[1].Text = "阿岚轻轻递出热茶。"
	next.Segments[1].ContentRevision++
	r, e := PlanNarrationSpeechImpactV1(old, next)
	if e != nil {
		t.Fatal(e)
	}
	id := old.Segments[1].ID
	if !reflect.DeepEqual(r.AudioInputChanged, []string{id}) || !reflect.DeepEqual(r.AlignmentNeedsReview, []string{id}) || !reflect.DeepEqual(r.RetainedAudio, []string{old.Segments[0].ID, old.Segments[2].ID}) || !reflect.DeepEqual(r.RecalculateOffsets, []string{id, old.Segments[2].ID}) || !r.MixNeedsReview || !r.PackageNeedsReview {
		t.Fatalf("wrong local impact %+v", r)
	}
	after, _ := json.Marshal(old)
	if string(before) != string(after) {
		t.Fatal("impact preview mutated old artifacts")
	}
}
func TestNarrationMethodPauseOnlyRetainsAllAudioAndSourceAlignment(t *testing.T) {
	old := narrationTestSpeech()
	next := cloneNarrationSpeech(old)
	next.Segments[1].PauseAfterMS = 500
	r, e := PlanNarrationSpeechImpactV1(old, next)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.AudioInputChanged) != 0 || len(r.AlignmentNeedsReview) != 0 || len(r.CaptionTextChanged) != 0 || len(r.RetainedAudio) != 3 || !reflect.DeepEqual(r.RecalculateOffsets, []string{old.Segments[2].ID}) || !r.MixNeedsReview {
		t.Fatalf("pause billed or invalidated unrelated source %+v", r)
	}
	next = cloneNarrationSpeech(old)
	next.Segments[2].PauseAfterMS = 500
	r, e = PlanNarrationSpeechImpactV1(old, next)
	if e != nil || len(r.RecalculateOffsets) != 0 || !r.MixNeedsReview {
		t.Fatal("last pause should change mix tail only", r, e)
	}
}
func TestNarrationMethodAdoptingNewActualTakeDoesNotPretendNewTextGeneration(t *testing.T) {
	old := narrationTestSpeech()
	next := cloneNarrationSpeech(old)
	next.Segments[1].SelectedTakeID = ID()
	r, e := PlanNarrationSpeechImpactV1(old, next)
	if e != nil || len(r.AudioInputChanged) != 0 || !reflect.DeepEqual(r.AlignmentNeedsReview, []string{old.Segments[1].ID}) || len(r.RetainedAudio) != 2 {
		t.Fatal(r, e)
	}
	r, e = PlanNarrationSpeechImpactV1(old, old)
	if e != nil || r.PackageNeedsReview || r.MixNeedsReview || len(r.RecalculateOffsets) != 0 {
		t.Fatal("no-op invalidated confirmed result", r, e)
	}
}
func TestNarrationMethodLimitsRejectWholeInputAndPreserveStableIDs(t *testing.T) {
	d := narrationTestSpeech()
	for len(d.Segments) < 121 {
		s := d.Segments[0]
		s.ID = ID()
		d.Segments = append(d.Segments, s)
	}
	before := len(d.Segments)
	if ValidateNarrationSpeechDocumentV1(d, false) == nil || len(d.Segments) != before {
		t.Fatal("oversize source silently truncated")
	}
	d = narrationTestSpeech()
	d.Segments[1].ID = d.Segments[0].ID
	if ValidateNarrationSpeechDocumentV1(d, false) == nil {
		t.Fatal("duplicate stable sentence identity accepted")
	}
}
