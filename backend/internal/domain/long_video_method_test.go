package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func longVideoDomainFixture() (LongVideoMethodInputV1, LongVideoMethodSourceV1, LongVideoMethodProposalV1) {
	ref := LongVideoMethodTranscriptRefV1{TranscriptID: ID(), Revision: 2, ContentSHA256: strings.Repeat("a", 64)}
	sel := LongVideoMethodSourceSelectionV1{Transcripts: []LongVideoMethodTranscriptRefV1{ref}}
	source := LongVideoMethodSourceV1{Selection: sel, Media: TranscriptSource{EntityID: ID(), EntityRevision: 1, TakeID: ID(), TakeRevision: 1, AssetID: ID(), SHA256: strings.Repeat("b", 64), MIME: "video/mp4", DurationTick: 18000, StartTick: 0, EndTick: 18000, Timebase: 1000}, Document: TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []TranscriptSpeaker{{ID: "speaker", Label: "原说话人", Confirmed: true}}, Segments: []TranscriptSegment{}}, Digest: strings.Repeat("c", 64)}
	entries := []LongVideoMethodEntryV1{}
	for i := 0; i < 3; i++ {
		id := ID()
		source.Document.Segments = append(source.Document.Segments, TranscriptSegment{ID: id, StartTick: int64(i * 6000), EndTick: int64((i + 1) * 6000), Text: "完整原话", SpeakerID: "speaker", Alignment: "human_checked"})
		entries = append(entries, LongVideoMethodEntryV1{Key: []string{"e1", "e2", "e3"}[i], SegmentID: id, SourceStartTick: int64(i * 6000), SourceEndTick: int64((i + 1) * 6000), CaptionText: "完整原话", Reason: "保留必要上下文"})
	}
	in := LongVideoMethodInputV1{Source: sel, Goal: "保留表达原意", TargetAudience: "城市通勤者", Count: 1, MinDurationTick: 15000, MaxDurationTick: 20000, Formats: []string{"vertical", "horizontal"}, ProtectedRanges: []LongVideoMethodProtectedRangeV1{{ID: ID(), StartTick: 4000, EndTick: 14000, Reason: "必须完整保留建议与限制条件"}}, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}
	p := LongVideoMethodProposalV1{SchemaVersion: 1, Title: "通勤建议", Shorts: []LongVideoMethodShortV1{{Key: "s1", Title: "第一周", Hook: "保留核心建议", Reason: "有完整背景与结论", Entries: entries, Variants: []LongVideoMethodVariantV1{{Format: "vertical", Visual: DefaultClipVisual()}, {Format: "horizontal", Visual: DefaultClipVisual()}}, CoverSourceTick: 6000, CoverTitle: "通勤第一周", BRollSuggestions: []string{"选择实际通勤街景素材，保留来源"}}}}
	return in, source, p
}
func TestLongVideoDraftActualDurationAndProtectedUnion(t *testing.T) {
	in, source, p := longVideoDomainFixture()
	if e := ValidateLongVideoMethodDraftV1(in, source, p); e != nil {
		t.Fatal(e)
	}
	for name, mutate := range map[string]func(*LongVideoMethodProposalV1){"truncate-protected": func(p *LongVideoMethodProposalV1) { p.Shorts[0].Entries[1].SourceEndTick = 10000 }, "omit-required": func(p *LongVideoMethodProposalV1) { p.Shorts[0].Entries = p.Shorts[0].Entries[:1] }, "context-not-media": func(p *LongVideoMethodProposalV1) { p.Shorts[0].Entries[0].SourceStartTick = 5000 }, "cross-sentence": func(p *LongVideoMethodProposalV1) { p.Shorts[0].Entries[0].SourceEndTick = 12000 }, "foreign-sentence": func(p *LongVideoMethodProposalV1) { p.Shorts[0].Entries[0].SegmentID = ID() }, "missing-format": func(p *LongVideoMethodProposalV1) { p.Shorts[0].Variants = p.Shorts[0].Variants[:1] }, "cover-outside": func(p *LongVideoMethodProposalV1) { p.Shorts[0].CoverSourceTick = 18000 }, "count-changed": func(p *LongVideoMethodProposalV1) { p.Shorts = append(p.Shorts, p.Shorts[0]) }} {
		t.Run(name, func(t *testing.T) {
			in, s, p := longVideoDomainFixture()
			mutate(&p)
			if e := ValidateLongVideoMethodDraftV1(in, s, p); e == nil {
				t.Fatal("accepted an invalid actual cut")
			}
		})
	}
}
func TestLongVideoProposalStrictNoModelReviewOrFakeAssets(t *testing.T) {
	_, _, p := longVideoDomainFixture()
	raw, _ := json.Marshal(p)
	var out LongVideoMethodProposalV1
	if e := json.Unmarshal(raw, &out); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(string(raw), `"schemaVersion":1`, `"schemaVersion":1,"reviewed":true`, 1), strings.Replace(string(raw), `"title":"通勤建议"`, `"title":"通勤建议","title":"changed"`, 1), strings.Replace(string(raw), `"reason":"有完整背景与结论"`, `"reason":"有完整背景与结论","assetId":"`+ID()+`"`, 1)} {
		if e := json.Unmarshal([]byte(bad), &out); e == nil {
			t.Fatal("accepted authority, duplicate or invented asset")
		}
	}
}
func TestLongVideoProtectedContinuousContextRetainsOriginalSentencePauses(t *testing.T) {
	in, source, p := longVideoDomainFixture()
	source.Document.Segments[0].EndTick = 5500
	source.Document.Segments[1].StartTick = 6500
	source.Document.Segments[1].EndTick = 11000
	source.Document.Segments[2].StartTick = 12500
	if e := ValidateLongVideoMethodDraftV1(in, source, p); e != nil {
		t.Fatal("continuous source pauses must remain eligible for protected context", e)
	}
	p.Shorts[0].Entries[0].SourceEndTick = 6501
	if e := ValidateLongVideoMethodDraftV1(in, source, p); e == nil {
		t.Fatal("range silently consumed one millisecond of another sentence")
	}
}
func TestLongVideoIndependentReviewCannotContainDraftAndMustBindCuts(t *testing.T) {
	a := LongVideoMethodActionV1{SchemaVersion: 1, InvocationID: ID(), BranchID: ID(), MessageID: ID(), Kind: "review", ExpectedRevision: 3, DraftRevision: 1, DraftDigest: strings.Repeat("c", 64)}
	if a.Validate() == nil {
		t.Fatal("review without explicit listening/context proof")
	}
	a.Review = &LongVideoMethodReviewV1{SourceDigest: strings.Repeat("a", 64), PreviewDigest: strings.Repeat("b", 64), AcknowledgedDiagnosticIDs: []string{}, CutListeningConfirmed: true, ContextConfirmed: true}
	if e := a.Validate(); e != nil {
		t.Fatal(e)
	}
	_, _, p := longVideoDomainFixture()
	a.Draft = &p
	if a.Validate() == nil {
		t.Fatal("review smuggled a draft")
	}
	a.Draft = nil
	a.Kind = "adopt"
	if a.Validate() == nil {
		t.Fatal("adoption overwritten independent review")
	}
}
func TestLongVideoSourceSelectionRejectsDuplicatesAndUnboundedBudget(t *testing.T) {
	in, _, _ := longVideoDomainFixture()
	in.Source.Transcripts = append(in.Source.Transcripts, in.Source.Transcripts[0])
	if in.Validate() == nil {
		t.Fatal("duplicate source")
	}
	in, _, _ = longVideoDomainFixture()
	in.MaxOutputTokens = 0
	if in.Validate() == nil {
		t.Fatal("unbounded token input")
	}
	in, _, _ = longVideoDomainFixture()
	in.Formats = []string{"vertical", "vertical"}
	if in.Validate() == nil {
		t.Fatal("duplicate variants")
	}
}
