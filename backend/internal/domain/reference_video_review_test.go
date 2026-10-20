package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func referenceReviewFixture() ReferenceVideoReviewDocumentV1 {
	in := referenceDomainInput()
	in.Range.StartPTS = 0
	in.Range.EndPTS = 12
	d := ReferenceVideoReviewDocumentV1{SchemaVersion: 1, Kind: "reference-video-review", AnalysisID: in.Source.EntityID, AnalysisDigest: strings.Repeat("b", 64), ResultHash: strings.Repeat("c", 64), Source: in.Source, Range: in.Range, Revision: 1}
	for i := 0; i < 3; i++ {
		s := int64(i * 4)
		d.Segments = append(d.Segments, ReferenceVideoReviewSegmentV1{ID: ReferenceVideoReviewID(d.AnalysisID, string(rune('a'+i))), SourceSegmentIDs: []string{}, StartPTS: s, EndPTS: s + 4, Origin: "algorithm-candidate", Evidence: ReferenceVideoFramePinV1{OperationID: d.AnalysisID, SegmentIndex: i, RequestedBoundaryPTS: s, FrameIndex: i, ActualFramePTS: s, RGBSHA256: strings.Repeat("d", 64), PNGSHA256: strings.Repeat("e", 64), PNGBytes: 99}})
	}
	d.Digest = ReferenceVideoReviewDigest(d)
	return d
}
func referenceObservation() ReferenceVideoObservationV1 {
	return ReferenceVideoObservationV1{Picture: ReferenceVideoObservationFieldV1{"observed", "真实画面"}, PeopleAction: ReferenceVideoObservationFieldV1{"uncertain", ""}, Composition: ReferenceVideoObservationFieldV1{"inferred", "可能使用固定机位"}, SoundRhythm: ReferenceVideoObservationFieldV1{"uncertain", "无音轨"}, Confirmed: true, Reason: "已回看原片并区分推断"}
}
func TestReferenceVideoReviewUnchangedIDsAndSplitConfirmation(t *testing.T) {
	prior := referenceReviewFixture()
	obs := referenceObservation()
	prior.Segments[0].Observation = &obs
	prior.Segments[1].Observation = &obs
	prior.Segments[1].Draft = &ReferenceVideoShotDraftV1{"自己的镜头", "自己的内容", 4}
	prior.Digest = ReferenceVideoReviewDigest(prior)
	before, _ := json.Marshal(prior)
	op := ReferenceVideoReviewID(prior.AnalysisID, "operation")
	fresh := []ReferenceVideoReviewSegmentV1{prior.Segments[0], prior.Segments[1], prior.Segments[1], prior.Segments[2]}
	fresh[1].EndPTS = 6
	fresh[2].StartPTS = 6
	fresh[2].Evidence.RequestedBoundaryPTS = 6
	fresh[2].Evidence.OperationID = op
	fresh[2].Evidence.SegmentIndex = 2
	got, e := AdvanceReferenceVideoBoundaries(prior, op, fresh)
	if e != nil {
		t.Fatal(e)
	}
	if got.Revision != 2 || got.Segments[0].ID != prior.Segments[0].ID || got.Segments[3].ID != prior.Segments[2].ID || got.Segments[0].Observation == nil {
		t.Fatal("unchanged identity/observation lost")
	}
	for _, s := range got.Segments[1:3] {
		if s.Observation != nil || s.Draft != nil || s.ID == prior.Segments[1].ID || len(s.SourceSegmentIDs) != 1 || s.SourceSegmentIDs[0] != prior.Segments[1].ID {
			t.Fatal("split inherited confirmation or lost lineage")
		}
	}
	after, _ := json.Marshal(prior)
	if string(before) != string(after) {
		t.Fatal("original was mutated")
	}
	again, e := AdvanceReferenceVideoBoundaries(prior, op, fresh)
	if e != nil || again.Digest != got.Digest {
		t.Fatal("same fixed boundary operation drifted")
	}
}
func TestReferenceVideoReviewCASAndU2Protection(t *testing.T) {
	d := referenceReviewFixture()
	obs := referenceObservation()
	r := ReferenceVideoReviewWriteV1{SchemaVersion: 1, OperationID: ReferenceVideoReviewID(d.AnalysisID, "save"), BranchID: d.Source.BranchID, ExpectedRevision: 1, ExpectedDigest: d.Digest, SegmentID: d.Segments[0].ID, Kind: "observation", Observation: &obs}
	second, _ := json.Marshal(d.Segments[1])
	out, e := ApplyReferenceVideoReviewWrite(d, r)
	if e != nil {
		t.Fatal(e)
	}
	secondAfter, _ := json.Marshal(out.Segments[1])
	if string(second) != string(secondAfter) || d.Segments[0].Observation != nil {
		t.Fatal("unselected segment or original changed")
	}
	if _, e = ApplyReferenceVideoReviewWrite(out, r); e == nil {
		t.Fatal("stale author draft overwrote newer revision")
	}
	r.ExpectedRevision = out.Revision
	r.ExpectedDigest = out.Digest
	r.SegmentID = d.Segments[1].ID
	r.Kind = "draft"
	r.Observation = nil
	r.Draft = &ReferenceVideoShotDraftV1{"新镜头", "自己内容", 4}
	if _, e = ApplyReferenceVideoReviewWrite(out, r); e == nil {
		t.Fatal("unconfirmed observation silently used for adoption draft")
	}
}
func TestReferenceVideoReviewStrictAuthorFields(t *testing.T) {
	good := referenceObservation()
	raw, _ := json.Marshal(good)
	for name, bad := range map[string]string{"duplicate": strings.Replace(string(raw), `"confirmed":true`, `"confirmed":true,"confirmed":true`, 1), "no confirmation": strings.Replace(string(raw), `"confirmed":true`, `"confirmed":false`, 1), "provider claim": strings.Replace(string(raw), `"state":"observed"`, `"state":"provider_verified"`, 1), "unknown": strings.Replace(string(raw), `"reason":`, `"confidence":1,"reason":`, 1), "null": strings.Replace(string(raw), `"text":"真实画面"`, `"text":null`, 1)} {
		t.Run(name, func(t *testing.T) {
			var v ReferenceVideoObservationV1
			if json.Unmarshal([]byte(bad), &v) == nil {
				t.Fatal("invalid author fact accepted")
			}
		})
	}
	if e := (ReferenceVideoPurposeV1{Goal: strings.Repeat("😀", 500), Dimensions: []string{"narrative"}}).Validate(); e != nil {
		t.Fatal(e)
	}
	if e := (ReferenceVideoPurposeV1{Goal: strings.Repeat("😀", 501), Dimensions: []string{"narrative"}}).Validate(); e == nil {
		t.Fatal("unicode limit bypass")
	}
}
