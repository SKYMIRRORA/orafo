package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func interviewDomainFixture() (InterviewMethodInputV1, InterviewMethodSourceV1, InterviewMethodProposalV1) {
	ids := []string{ID(), ID(), ID(), ID()}
	media := TranscriptSource{EntityID: ID(), EntityRevision: 1, TakeID: ID(), TakeRevision: 1, AssetID: ID(), SHA256: ScriptHash("synthetic-media-not-real-provider"), Name: "synthetic interview fixture.wav", MIME: "audio/wav", DurationTick: 8000, StartTick: 0, EndTick: 8000, Timebase: 1000}
	d := TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "segment", Speakers: []TranscriptSpeaker{{ID: "host", Label: "合成主持人", Confirmed: true, ConfirmedBy: ID()}}, Segments: []TranscriptSegment{}}
	for i, id := range ids {
		d.Segments = append(d.Segments, TranscriptSegment{ID: id, StartTick: int64(i) * 2000, EndTick: int64(i+1) * 2000, Text: []string{"今天讨论只在晴天使用的方案。", "补充的重复介绍。", "这条建议有前述使用条件。", "我们保留不同意见。"}[i], SpeakerID: "host", Alignment: "human_checked"})
	}
	sel := InterviewMethodSourceSelectionV1{TranscriptID: ID(), Revision: 2, DocumentSHA256: InterviewMethodHash(d), MediaSHA256: media.SHA256}
	s := InterviewMethodSourceV1{Selection: sel, EntityRevision: 1, TakeRevision: 1, Title: "合成技术夹具", Media: media, Document: d, OriginalDocument: d}
	s.Digest = InterviewMethodHash(s)
	in := InterviewMethodInputV1{Source: sel, Goal: "明确讨论条件与不同意见", Audience: "技术验收使用", RequiredKeepIDs: []string{ids[3]}, ContextGuards: []InterviewContextGuardV1{{SegmentID: ids[2], RequiredSegmentIDs: []string{ids[0]}, Reason: "建议离开前提会改变原话含义"}}, MaxProgramDurationTick: 8000, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}
	p := InterviewMethodProposalV1{SchemaVersion: 1, Title: "合成访谈节目", Chapters: []InterviewChapterV1{{Key: "c1", Title: "讨论前提", Synopsis: "保留讨论适用范围", SegmentIDs: []string{ids[0], ids[2]}}, {Key: "c2", Title: "保留不同意见", Synopsis: "让分歧保留原句", SegmentIDs: []string{ids[3]}}}, Decisions: []InterviewDecisionV1{}, Excerpts: []InterviewExcerptV1{{Key: "e1", Title: "建议及前提", ChapterKeys: []string{"c1"}, ContextNote: "完整保留建议所需前提"}}, Cover: InterviewCoverV1{Title: "讨论有前提", Subtitle: "合成技术测试，未进行真实模型或听感验收"}}
	for i, id := range ids {
		action := "keep"
		if i == 1 {
			action = "remove"
		}
		p.Decisions = append(p.Decisions, InterviewDecisionV1{SegmentID: id, Action: action, Reason: "合成测试的明确逐句编辑决定"})
	}
	return in, s, p
}
func TestInterviewMethodSourceProtectedContextAndEveryDecision(t *testing.T) {
	in, s, p := interviewDomainFixture()
	if e := ValidateInterviewProposalSourceV1(in, s, p); e != nil {
		t.Fatal(e)
	}
	copyProposal := func() InterviewMethodProposalV1 {
		b, _ := json.Marshal(p)
		var out InterviewMethodProposalV1
		if e := json.Unmarshal(b, &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	t.Run("no-silent-omission", func(t *testing.T) {
		v := copyProposal()
		v.Decisions = v.Decisions[:3]
		if ValidateInterviewProposalSourceV1(in, s, v) == nil {
			t.Fatal("omitted original segment accepted")
		}
	})
	t.Run("protected-segment", func(t *testing.T) {
		v := copyProposal()
		v.Chapters = v.Chapters[:1]
		v.Decisions[3].Action = "remove"
		if ValidateInterviewProposalSourceV1(in, s, v) == nil {
			t.Fatal("protected segment removed")
		}
	})
	t.Run("program-context", func(t *testing.T) {
		v := copyProposal()
		v.Chapters[0].SegmentIDs = v.Chapters[0].SegmentIDs[1:]
		v.Decisions[0].Action = "remove"
		if ValidateInterviewProposalSourceV1(in, s, v) == nil {
			t.Fatal("conditional advice detached from premise")
		}
	})
	t.Run("excerpt-context", func(t *testing.T) {
		v := copyProposal()
		v.Chapters = []InterviewChapterV1{{Key: "c1", Title: "前提", Synopsis: "明确前提", SegmentIDs: []string{s.Document.Segments[0].ID}}, {Key: "c2", Title: "建议及分歧", Synopsis: "保留原句", SegmentIDs: []string{s.Document.Segments[2].ID, s.Document.Segments[3].ID}}}
		v.Excerpts[0].ChapterKeys = []string{"c2"}
		if ValidateInterviewProposalSourceV1(in, s, v) == nil {
			t.Fatal("excerpt omitted necessary context")
		}
	})
	t.Run("media-and-full-document", func(t *testing.T) {
		v := s
		v.Document.Segments = append([]TranscriptSegment{}, s.Document.Segments...)
		v.Document.Segments[0].Text = "篡改原话"
		if ValidateInterviewProposalSourceV1(in, v, p) == nil {
			t.Fatal("changed original transcript accepted")
		}
		v = s
		v.Media.SHA256 = ScriptHash("other media")
		if ValidateInterviewProposalSourceV1(in, v, p) == nil {
			t.Fatal("changed recording accepted")
		}
	})
	t.Run("program-duration", func(t *testing.T) {
		v := in
		v.MaxProgramDurationTick = 4000
		if ValidateInterviewProposalSourceV1(v, s, p) == nil {
			t.Fatal("actual program exceeds target")
		}
	})
}
func TestInterviewMethodReviewChecksContainOriginalCutContext(t *testing.T) {
	in, s, p := interviewDomainFixture()
	checks, e := InterviewReviewChecksV1(in, s, p)
	if e != nil {
		t.Fatal(e)
	}
	foundRemove, foundJump, foundExcerpt := false, false, false
	for _, c := range checks {
		switch c.Kind {
		case "remove":
			foundRemove = c.Text == s.Document.Segments[1].Text && c.SourceStartTick == 2000 && c.SourceEndTick == 4000 && c.ContextBefore == s.Document.Segments[0].Text && c.ContextAfter == s.Document.Segments[2].Text
		case "source-jump":
			foundJump = len(c.SegmentIDs) == 2 && c.SegmentIDs[0] == s.Document.Segments[0].ID && c.SegmentIDs[1] == s.Document.Segments[2].ID
		case "excerpt-context":
			foundExcerpt = c.Reason == p.Excerpts[0].ContextNote && len(c.SegmentIDs) > 0 && strings.Contains(c.Text, s.Document.Segments[0].Text) && c.SourceStartTick == 0 && c.SourceEndTick > c.SourceStartTick
		}
	}
	if !foundRemove || !foundJump || !foundExcerpt {
		t.Fatal("review omitted original context or exact source cut", checks)
	}
	v := p
	v.Cover = p.Cover
	v.Cover.Subtitle = "另一明确文案"
	changed, e := InterviewReviewChecksV1(in, s, v)
	if e != nil {
		t.Fatal(e)
	}
	if InterviewMethodHash(changed) == InterviewMethodHash(checks) {
		t.Fatal("review digest did not bind cover change")
	}
}
func TestInterviewMethodStrictProposalRejectsHumanApprovalAndBorrowedID(t *testing.T) {
	in, s, p := interviewDomainFixture()
	b, _ := json.Marshal(p)
	tampered := strings.TrimSuffix(string(b), "}") + `,"humanApproved":true}`
	var v InterviewMethodProposalV1
	if json.Unmarshal([]byte(tampered), &v) == nil {
		t.Fatal("model output acquired human approval")
	}
	p.Decisions[1].SegmentID = ID()
	if ValidateInterviewProposalSourceV1(in, s, p) == nil {
		t.Fatal("borrowed source identity accepted")
	}
	_, _, p = interviewDomainFixture()
	p.Chapters[0].Key = "c9"
	if p.Validate() == nil {
		t.Fatal("chapter order identity silently changed")
	}
}
