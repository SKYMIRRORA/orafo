package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func mediaReviewFixture() MediaCandidateReview {
	p := MediaCandidateSourcePin{ProjectID: ID(), BranchID: ID(), EntityID: ID(), EntityRevision: 1, UsageID: ID(), UsageRevision: 1, TimelineID: ID(), TrackID: ID(), TrackKind: "video", OldTakeID: ID(), DurationTick: 4000, PlaybackRate: MediaReviewRate{1, 1}, TakeID: ID(), TakeRevision: 1, AssetID: ID(), SHA256: strings.Repeat("a", 64), Size: 4000, MimeType: "video/mp4", DurationMS: 8000, ProvenanceSHA256: strings.Repeat("b", 64)}
	return MediaCandidateReview{SchemaVersion: 1, Source: p, Window: MediaReviewWindow{"range", 0, 8000, 1000}, Playback: MediaReviewPlayback{Loaded: true, Coverage: []MediaReviewCoverage{{0, 8000}}}, Picture: MediaReviewObservation{"observed", "本人核对明确范围内画面"}, Sound: MediaReviewObservation{"observed", "本人核对同范围的原声音"}, Decision: "usable", Issues: []string{}, Confirmed: true, Reason: "人审不等于AI观察"}
}
func TestMediaCandidateReviewPlaybackGapsAreNotFullObservation(t *testing.T) {
	d := mediaReviewFixture()
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	d.Playback.Coverage = []MediaReviewCoverage{{0, 2000}, {6000, 8000}}
	d.Playback.Ended = true
	if d.Validate() == nil {
		t.Fatal("seek to ending must not count omitted middle")
	}
	d.Window = MediaReviewWindow{"range", 6000, 8000, 1000}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	d.Playback.Coverage = nil
	if d.Validate() == nil {
		t.Fatal("nil event arrays cannot roundtrip strict DTO")
	}
}
func TestMediaCandidateReviewExplicitModalityAndUnknownStayHonest(t *testing.T) {
	d := mediaReviewFixture()
	d.Source.MimeType = "audio/wav"
	d.Source.TrackKind = "audio"
	if d.Validate() == nil {
		t.Fatal("audio cannot assert picture seen")
	}
	d.Picture = MediaReviewObservation{"not_reviewed", ""}
	d.Sound = MediaReviewObservation{"observed", "本人听过该范围声音"}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	d.Sound = MediaReviewObservation{"inferred", "根据字幕推断"}
	if d.Validate() == nil {
		t.Fatal("inference alone cannot license audio-use as heard")
	}
	d.Decision = "needs_changes"
	d.Issues = []string{"仍需亲自听审"}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	d.Sound = MediaReviewObservation{"not_reviewed", "看过字幕"}
	if d.Validate() == nil {
		t.Fatal("not reviewed may not hide affirmative claims")
	}
}
func TestMediaCandidateStillHasNoFabricatedTimeCoverage(t *testing.T) {
	d := mediaReviewFixture()
	d.Source.MimeType = "image/png"
	d.Sound = MediaReviewObservation{"not_reviewed", ""}
	d.Source.DurationMS = 0
	d.Window = MediaReviewWindow{"still", 0, 0, 1000}
	d.Playback.Coverage = []MediaReviewCoverage{}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	d.Playback.Loaded = false
	if d.Validate() == nil {
		t.Fatal("failed image load cannot claim viewed")
	}
	d.Playback.Loaded = true
	d.Window.EndTick = 1000
	if d.Validate() == nil {
		t.Fatal("still image has no fabricated temporal event coverage")
	}
}

func TestMediaCandidateVideoUnknownAudioRequiresBothHumanObservations(t *testing.T) {
	d := mediaReviewFixture()
	d.Sound = MediaReviewObservation{"not_reviewed", ""}
	if d.Validate() == nil {
		t.Fatal("video track also contributes source audio; picture-only review cannot authorize use")
	}
	d.Sound = MediaReviewObservation{"uncertain", "metadata claimed no audio, not independently checked"}
	if d.Validate() == nil {
		t.Fatal("unknown/silent metadata is not a listening exception")
	}
	d.Sound = MediaReviewObservation{"observed", "本人播放并核对同一范围的原声音，保留实际问题"}
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(MediaCandidateReviewSaveInput{ID(), d})
	raw = []byte(strings.Replace(string(raw), `"mimeType":"video/mp4"`, `"mimeType":"video/mp4","hasAudio":false`, 1))
	if _, e := CanonicalMediaCandidateReviewPayload(raw); e == nil {
		t.Fatal("client invented silent-stream exception")
	}
}
func TestMediaCandidateReviewStrictCanonicalAndSizeBoundary(t *testing.T) {
	d := mediaReviewFixture()
	raw, _ := json.Marshal(MediaCandidateReviewSaveInput{ID(), d})
	if _, e := CanonicalMediaCandidateReviewPayload(raw); e != nil {
		t.Fatal(e)
	}
	raw = []byte(strings.Replace(string(raw), `"confirmed":true`, `"confirmed":true,"machineWatched":true`, 1))
	if _, e := CanonicalMediaCandidateReviewPayload(raw); e == nil {
		t.Fatal("unknown machine-observation flag")
	}
	d.Source.Size = MediaCandidateReviewMaxBytes + 1
	if d.Validate() == nil {
		t.Fatal("oversize media")
	}
	d = mediaReviewFixture()
	d.Issues = nil
	if d.Validate() == nil {
		t.Fatal("required arrays must be present")
	}
}
