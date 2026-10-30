package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func mediaRecheckFixture() MediaCandidateReview {
	original := mediaReviewFixture()
	original.Decision = "needs_changes"
	original.Issues = []string{"画面应保留原角色位置", "声音与动作应在同一范围核对"}
	ref := MediaCandidateReviewUsePin{ID: ID(), Revision: 2, Digest: MediaCandidateReviewDigest(original)}
	v := mediaReviewFixture()
	v.Source = original.Source
	v.Source.TakeID = ID()
	v.Source.AssetID = ID()
	v.Source.SHA256 = strings.Repeat("c", 64)
	v.Issues = []string{}
	v.Recheck = &MediaCandidateRecheck{OriginalReview: ref, OriginalSnapshot: MediaReviewOriginalSnapshot{Source: original.Source, Window: original.Window, Issues: MediaReviewIssues(ref, original.Issues)}, OriginalObservation: MediaReviewObservationEvidence{Playback: original.Playback, Picture: original.Picture, Sound: original.Sound}, Mapping: MediaReviewRepairMapping{OriginalWindow: original.Window, CandidateWindow: v.Window, Evidence: "本次原问题全范围明确对应修复候选全范围"}, Resolutions: []MediaReviewIssueResolution{}}
	for _, issue := range v.Recheck.OriginalSnapshot.Issues {
		v.Recheck.Resolutions = append(v.Recheck.Resolutions, MediaReviewIssueResolution{IssueID: issue.IssueID, State: "supported", Evidence: "本次亲自核对原件与候选对应范围，保留判断依据"})
	}
	return v
}
func cloneMediaRecheck(t *testing.T, v MediaCandidateReview) MediaCandidateReview {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var out MediaCandidateReview
	if e = json.Unmarshal(b, &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func TestMediaCandidateRecheckFixedIssuesAndBothHumanDeclarations(t *testing.T) {
	base := mediaRecheckFixture()
	if e := base.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, variant := range []string{"missing-issue", "duplicate-issue", "changed-text", "unknown-state", "missing-evidence", "wrong-mapping", "missing-original-load", "seek-original-gap", "original-video-sound-unheard", "candidate-video-sound-unheard", "foreign-usage", "same-candidate", "nil-resolutions", "unknown-original-version"} {
		v := cloneMediaRecheck(t, base)
		r := v.Recheck
		switch variant {
		case "missing-issue":
			r.Resolutions = r.Resolutions[:1]
		case "duplicate-issue":
			r.Resolutions[1].IssueID = r.Resolutions[0].IssueID
		case "changed-text":
			r.OriginalSnapshot.Issues[0].Text = "另一条问题不能沿旧问题ID闭合"
		case "unknown-state":
			r.Resolutions[0].State = "done"
		case "missing-evidence":
			r.Resolutions[0].Evidence = " "
		case "wrong-mapping":
			r.Mapping.CandidateWindow.StartTick++
		case "missing-original-load":
			r.OriginalObservation.Playback.Loaded = false
		case "seek-original-gap":
			r.OriginalObservation.Playback.Coverage = []MediaReviewCoverage{{0, 1000}, {7000, 8000}}
			r.OriginalObservation.Playback.Ended = true
		case "original-video-sound-unheard":
			r.OriginalObservation.Sound = MediaReviewObservation{State: "not_reviewed"}
		case "candidate-video-sound-unheard":
			v.Sound = MediaReviewObservation{State: "not_reviewed"}
		case "foreign-usage":
			r.OriginalSnapshot.Source.UsageID = ID()
		case "same-candidate":
			v.Source.TakeID = r.OriginalSnapshot.Source.TakeID
		case "nil-resolutions":
			r.Resolutions = nil
		case "unknown-original-version":
			r.OriginalReview.Revision++
		}
		if v.Validate() == nil {
			t.Fatal("invalid recheck became a complete human declaration", variant)
		}
	}
}
func TestMediaCandidateRecheckUnverifiedAndStillDoNotInventPlayback(t *testing.T) {
	v := mediaRecheckFixture()
	v.Decision = "needs_changes"
	v.Issues = []string{"尚未完成本次复验"}
	v.Recheck.OriginalObservation = MediaReviewObservationEvidence{Playback: MediaReviewPlayback{Coverage: []MediaReviewCoverage{}}, Picture: MediaReviewObservation{State: "not_reviewed"}, Sound: MediaReviewObservation{State: "not_reviewed"}}
	for i := range v.Recheck.Resolutions {
		v.Recheck.Resolutions[i].State = "unverified"
	}
	if e := v.Validate(); e != nil {
		t.Fatal("an explicit unverified record should remain saveable", e)
	}
	v = mediaRecheckFixture()
	v.Source.MimeType = "image/png"
	v.Source.DurationMS = 0
	v.Window = MediaReviewWindow{Kind: "still", Timebase: 1000}
	v.Playback = MediaReviewPlayback{Loaded: true, Coverage: []MediaReviewCoverage{}}
	v.Sound = MediaReviewObservation{State: "not_reviewed"}
	r := v.Recheck
	r.OriginalSnapshot.Source.MimeType = "image/png"
	r.OriginalSnapshot.Source.DurationMS = 0
	r.OriginalSnapshot.Window = v.Window
	r.OriginalObservation.Playback = v.Playback
	r.OriginalObservation.Sound = v.Sound
	r.Mapping.OriginalWindow = v.Window
	r.Mapping.CandidateWindow = v.Window
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	r.OriginalObservation.Playback.Coverage = []MediaReviewCoverage{{0, 1000}}
	if v.Validate() == nil {
		t.Fatal("still recheck fabricated a timed playback receipt")
	}
}
func TestMediaCandidateRecheckIssueIDsAndNilCompatibility(t *testing.T) {
	v := mediaReviewFixture()
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "recheck") {
		t.Fatal("old nil review canonical bytes gained a new field")
	}
	ref := MediaCandidateReviewUsePin{ID: ID(), Revision: 1, Digest: strings.Repeat("a", 64)}
	id := MediaReviewIssueID(ref, 0, "original issue")
	if id != MediaReviewIssueID(ref, 0, "original issue") || id == MediaReviewIssueID(ref, 1, "original issue") || id == MediaReviewIssueID(ref, 0, "changed issue") {
		t.Fatal("issue ID does not bind the original exact wording/index")
	}
	ref.Revision++
	if id == MediaReviewIssueID(ref, 0, "original issue") {
		t.Fatal("original revision was not bound")
	}
}
