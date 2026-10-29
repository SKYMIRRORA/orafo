package domain

import (
	"reflect"
	"strings"
)

// A recheck is another human declaration in the original review document. The
// original record and its issues remain unchanged; these pins freeze its source
// and wording so later edits cannot erase what this person actually rechecked.
type MediaReviewIssue struct {
	IssueID string `json:"issueId"`
	Index   int    `json:"index"`
	Text    string `json:"text"`
}
type MediaReviewOriginalSnapshot struct {
	Source MediaCandidateSourcePin `json:"source"`
	Window MediaReviewWindow       `json:"window"`
	Issues []MediaReviewIssue      `json:"issues"`
}
type MediaReviewObservationEvidence struct {
	Playback MediaReviewPlayback    `json:"playback"`
	Picture  MediaReviewObservation `json:"picture"`
	Sound    MediaReviewObservation `json:"sound"`
}
type MediaReviewRepairMapping struct {
	OriginalWindow  MediaReviewWindow `json:"originalWindow"`
	CandidateWindow MediaReviewWindow `json:"candidateWindow"`
	Evidence        string            `json:"evidence"`
}
type MediaReviewIssueResolution struct {
	IssueID  string `json:"issueId"`
	State    string `json:"state"`
	Evidence string `json:"evidence"`
}
type MediaCandidateRecheck struct {
	OriginalReview      MediaCandidateReviewUsePin     `json:"originalReview"`
	OriginalSnapshot    MediaReviewOriginalSnapshot    `json:"originalSnapshot"`
	OriginalObservation MediaReviewObservationEvidence `json:"originalObservation"`
	Mapping             MediaReviewRepairMapping       `json:"mapping"`
	Resolutions         []MediaReviewIssueResolution   `json:"resolutions"`
}
type MediaCandidateRecheckAssessment struct {
	Status           string   `json:"status"`
	Independent      bool     `json:"independent"`
	OriginalCurrent  bool     `json:"originalCurrent"`
	CandidateCurrent bool     `json:"candidateCurrent"`
	BlockingCodes    []string `json:"blockingCodes"`
}

func MediaReviewIssueID(pin MediaCandidateReviewUsePin, index int, text string) string {
	return "mi-" + MediaCandidateReviewDigest(struct {
		Review MediaCandidateReviewUsePin `json:"review"`
		Index  int                        `json:"index"`
		Text   string                     `json:"text"`
	}{pin, index, text})
}
func MediaReviewIssues(pin MediaCandidateReviewUsePin, issues []string) []MediaReviewIssue {
	out := make([]MediaReviewIssue, 0, len(issues))
	for i, text := range issues {
		out = append(out, MediaReviewIssue{IssueID: MediaReviewIssueID(pin, i, text), Index: i, Text: text})
	}
	return out
}
func MediaReviewSameUsage(a, b MediaCandidateSourcePin) bool {
	// Remove only candidate media identity. All usage, entity, branch, timeline,
	// rate and original-Take fields still have to match exactly.
	a.TakeID = ""
	a.TakeRevision = 0
	a.AssetID = ""
	a.SHA256 = ""
	a.Size = 0
	a.MimeType = ""
	a.DurationMS = 0
	a.ProvenanceSHA256 = ""
	b.TakeID = ""
	b.TakeRevision = 0
	b.AssetID = ""
	b.SHA256 = ""
	b.Size = 0
	b.MimeType = ""
	b.DurationMS = 0
	b.ProvenanceSHA256 = ""
	return a == b
}
func MediaReviewFullyObserved(source MediaCandidateSourcePin, window MediaReviewWindow, evidence MediaReviewObservationEvidence) bool {
	if !evidence.Playback.Loaded {
		return false
	}
	if !strings.HasPrefix(source.MimeType, "image/") && !MediaReviewCoverageContains(evidence.Playback.Coverage, window.StartTick, window.EndTick) {
		return false
	}
	switch {
	case strings.HasPrefix(source.MimeType, "image/"):
		return evidence.Picture.State == "observed" && evidence.Sound.State == "not_reviewed"
	case strings.HasPrefix(source.MimeType, "audio/"):
		return evidence.Sound.State == "observed" && evidence.Picture.State == "not_reviewed"
	case strings.HasPrefix(source.MimeType, "video/"):
		return evidence.Picture.State == "observed" && evidence.Sound.State == "observed"
	}
	return false
}
func ValidateMediaCandidateRecheck(v MediaCandidateReview, r *MediaCandidateRecheck) error {
	if r == nil {
		return nil
	}
	bad := func() error {
		return mediaReviewInvalid("复验须固定原问题、两份媒体、本次实际核对范围与完整逐项判断")
	}
	if !ValidProjectRecipeID(r.OriginalReview.ID) || r.OriginalReview.Revision < 1 || !ValidSHA256(r.OriginalReview.Digest) || len(r.OriginalSnapshot.Issues) < 1 || len(r.OriginalSnapshot.Issues) > 12 || r.Resolutions == nil || len(r.Resolutions) != len(r.OriginalSnapshot.Issues) {
		return bad()
	}
	o := r.OriginalSnapshot
	if !MediaReviewSameUsage(o.Source, v.Source) || o.Source.TakeID == v.Source.TakeID || strings.SplitN(o.Source.MimeType, "/", 2)[0] != strings.SplitN(v.Source.MimeType, "/", 2)[0] || !reflect.DeepEqual(r.Mapping.OriginalWindow, o.Window) || !reflect.DeepEqual(r.Mapping.CandidateWindow, v.Window) || !mediaReviewText(r.Mapping.Evidence, 1000, true) {
		return bad()
	}
	texts := make([]string, len(o.Issues))
	for i, issue := range o.Issues {
		if issue.Index != i || issue.IssueID != MediaReviewIssueID(r.OriginalReview, i, issue.Text) {
			return bad()
		}
		texts[i] = issue.Text
	}
	// Reuse the original observation contract without copying the previous
	// reviewer's playback events into this person's new declaration.
	original := MediaCandidateReview{SchemaVersion: 1, Source: o.Source, Window: o.Window, Playback: r.OriginalObservation.Playback, Picture: r.OriginalObservation.Picture, Sound: r.OriginalObservation.Sound, Decision: "needs_changes", Issues: texts, Confirmed: true, Reason: "本次复验的固定原问题来源"}
	if err := original.Validate(); err != nil {
		return err
	}
	for i, resolution := range r.Resolutions {
		if resolution.IssueID != o.Issues[i].IssueID || !mediaReviewText(resolution.Evidence, 2000, true) || (resolution.State != "supported" && resolution.State != "needs_revision" && resolution.State != "unverified") {
			return bad()
		}
		if resolution.State == "supported" && (!MediaReviewFullyObserved(o.Source, o.Window, r.OriginalObservation) || !MediaReviewFullyObserved(v.Source, v.Window, MediaReviewObservationEvidence{v.Playback, v.Picture, v.Sound})) {
			return mediaReviewInvalid("支持问题已修复前，本次复验人须亲自核对两份原件对应范围；播放事件与声明不替代听感或质量结论")
		}
	}
	return nil
}
