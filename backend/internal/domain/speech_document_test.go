package domain

import "testing"

func TestSpeechSelectionDigestAndImmutableIdentity(t *testing.T) {
	v := VoiceVersion{ID: ID(), RoleID: ID(), Version: 1, Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	s := SpeechSegment{ID: ID(), Text: "保留这句原声。", ContentRevision: 1, VoiceVersionID: v.ID, SelectedTakeID: ID()}
	s.SelectedDigest = SpeechSegmentDigest(s, v)
	if !SpeechSelectionCurrent(s, v) {
		t.Fatal("fresh selection invalid")
	}
	s.PauseAfterMS = 500
	if !SpeechSelectionCurrent(s, v) {
		t.Fatal("local pause charged as regeneration")
	}
	s.Text = "只修改这句。"
	if SpeechSelectionCurrent(s, v) {
		t.Fatal("old audio adopted for new text")
	}
	s.Text = "保留这句原声。"
	s.SelectionNeedsReview = true
	if SpeechSelectionCurrent(s, v) {
		t.Fatal("imported approval promoted")
	}
	s.SelectionNeedsReview = false
	v.Version = 2
	if SpeechSelectionCurrent(s, v) {
		t.Fatal("different voice configuration accepted")
	}
	d := SpeechDocument{SchemaVersion: 1, Voices: []VoiceVersion{v}, Segments: []SpeechSegment{s}, RetiredSegmentIDs: []string{s.ID}}
	if ValidateSpeechDocument(d) == nil {
		t.Fatal("retired ID reused")
	}
}
