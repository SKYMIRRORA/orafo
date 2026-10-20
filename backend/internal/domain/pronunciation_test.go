package domain

import (
	"reflect"
	"strings"
	"testing"
)

func pronunciationFixture(text string) (SpeechSegment, VoiceVersion) {
	v := VoiceVersion{ID: ID(), RoleID: ID(), Version: 1, Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	s := SpeechSegment{ID: ID(), Text: text, ContentRevision: 1, VoiceVersionID: v.ID}
	return s, v
}
func pronunciationRule(match, replacement string) PronunciationEntryVersion {
	return PronunciationEntryVersion{TermID: ID(), Version: 1, Match: match, Replacement: replacement, Adapter: PronunciationPlainText, Language: "Chinese"}
}

func TestPronunciationConfirmationBindsWholePreviewAndSourceVoice(t *testing.T) {
	s, v := pronunciationFixture("ORAFO，欢迎你。")
	rule := pronunciationRule("ORAFO", "欧拉佛")
	p := mustPreview(t, s, v, rule)
	reading := ConfirmedSpeechReading{ID: ID(), DictionaryID: ID(), DictionaryRevision: 1, ConfirmedBy: ID(), ConfirmedAt: "2026-09-16T00:00:00Z", Preview: p}
	if _, e := CheckConfirmedSpeechReading(s, v, []PronunciationEntryVersion{rule}, &reading, 600); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*SpeechReadingPreview){func(p *SpeechReadingPreview) { p.SentText = "被替换的其他文本" }, func(p *SpeechReadingPreview) { p.AudioDigest = "forged" }, func(p *SpeechReadingPreview) { p.SourceSHA256 = "forged" }, func(p *SpeechReadingPreview) { p.AdapterVersion = "new" }} {
		copy := reading
		change(&copy.Preview)
		if _, e := CheckConfirmedSpeechReading(s, v, []PronunciationEntryVersion{rule}, &copy, 600); e == nil {
			t.Fatal("trusted tampered frozen fields with copied digest")
		}
	}
	s.Text = "ORAFO，新的原句。"
	if _, e := CheckConfirmedSpeechReading(s, v, []PronunciationEntryVersion{rule}, &reading, 600); e == nil {
		t.Fatal("source change bypassed confirmation")
	}
	s.Text = p.SourceText
	v.Voice = "Serena"
	if _, e := CheckConfirmedSpeechReading(s, v, []PronunciationEntryVersion{rule}, &reading, 600); e == nil {
		t.Fatal("voice change bypassed confirmation")
	}
}
func mustPreview(t *testing.T, s SpeechSegment, v VoiceVersion, rules ...PronunciationEntryVersion) SpeechReadingPreview {
	t.Helper()
	p, e := PreviewSpeechReading(s, v, rules, 600)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestPronunciationExactUnicodeRangesAndOriginalIsImmutable(t *testing.T) {
	s, v := pronunciationFixture("😀欢迎 ORAFO，ORAFO 与 orafo。")
	before := s
	rule := pronunciationRule("ORAFO", "欧拉佛")
	p := mustPreview(t, s, v, rule)
	if !p.Ready || p.SentText != "😀欢迎 欧拉佛，欧拉佛 与 orafo。" || len(p.Matches) != 2 {
		t.Fatalf("wrong literal reading: %+v", p)
	}
	if p.Matches[0].Start != 4 || p.Matches[0].End != 9 || p.Matches[1].Start != 10 || p.Matches[1].End != 15 {
		t.Fatalf("ranges must count emoji as one code point: %+v", p.Matches)
	}
	if !reflect.DeepEqual(s, before) || p.SourceText != s.Text {
		t.Fatal("original segment was rewritten")
	}
	if p.AudioDigest == SpeechSegmentDigest(s, v) {
		t.Fatal("changed provider text reused old audio identity")
	}
}

func TestPronunciationNeverRecursivelyReplacesAndPreservesRuleOrderIndependence(t *testing.T) {
	s, v := pronunciationFixture("ORAFO 与 AI")
	a, b := pronunciationRule("ORAFO", "AI"), pronunciationRule("AI", "人工智能")
	p := mustPreview(t, s, v, a, b)
	q := mustPreview(t, s, v, b, a)
	if !p.Ready || p.SentText != "AI 与 人工智能" || !reflect.DeepEqual(p, q) {
		t.Fatalf("recursive or rule-order replacement: %+v %+v", p, q)
	}
}

func TestPronunciationBlocksOverlapIncludingSameRuleAndUnsupportedOnlyWhenMatched(t *testing.T) {
	s, v := pronunciationFixture("欢迎来到 ORAFO Studio。")
	a, b := pronunciationRule("ORAFO", "欧拉佛"), pronunciationRule("ORAFO Studio", "欧拉佛工作室")
	p := mustPreview(t, s, v, a, b)
	if p.Ready || p.SentText != "" || p.AudioDigest != "" || len(p.Diagnostics) != 1 || p.Diagnostics[0].Code != "OVERLAPPING_TERMS" {
		t.Fatalf("ambiguous reading admitted: %+v", p)
	}
	s.Text = "aaa"
	p = mustPreview(t, s, v, pronunciationRule("aa", "A"))
	if p.Ready || len(p.Matches) != 2 {
		t.Fatalf("self-overlap silently resolved: %+v", p)
	}
	s.Text = "ORAFO"
	a.Adapter, a.Replacement = "ssml", "<speak>欧拉佛</speak>"
	p = mustPreview(t, s, v, a)
	if p.Ready || p.SentText != "" || p.Diagnostics[0].Code != "CONTROL_UNSUPPORTED" {
		t.Fatal("SSML silently sent as plain text")
	}
	s.Text = "没有命中的句子。"
	p = mustPreview(t, s, v, a)
	if !p.Ready || p.SentText != s.Text || len(p.Diagnostics) != 0 {
		t.Fatal("unsupported unrelated term blocked independent sentence")
	}
}

func TestPronunciationUnmatchedAndNoteOnlyChangesNeverInvalidateAudio(t *testing.T) {
	s, v := pronunciationFixture("让脚步慢下来。")
	legacy := SpeechSegmentDigest(s, v)
	a := pronunciationRule("ORAFO", "欧拉佛")
	p := mustPreview(t, s, v)
	q := mustPreview(t, s, v, a)
	if p.AudioDigest != legacy || q.AudioDigest != legacy || p.PreviewDigest != q.PreviewDigest {
		t.Fatal("unmatched dictionary update invalidated old sentence")
	}
	s.Text = "欢迎来到 ORAFO。"
	p = mustPreview(t, s, v, a)
	a.Version, a.Note = 2, "供审核者核对，不发送模型"
	q = mustPreview(t, s, v, a)
	if p.PreviewDigest == q.PreviewDigest || p.AudioDigest != q.AudioDigest || p.SentText != q.SentText {
		t.Fatal("note/version should require renewed confirmation without a new audio charge")
	}
	a.Replacement = "欧拉福"
	r := mustPreview(t, s, v, a)
	if q.AudioDigest == r.AudioDigest {
		t.Fatal("changed actual reading did not change audio identity")
	}
	withdrawn := mustPreview(t, s, v)
	if withdrawn.PreviewDigest == r.PreviewDigest || withdrawn.SentText != s.Text || withdrawn.AudioDigest != SpeechSegmentDigest(s, v) {
		t.Fatal("withdrawn term remained in future lookup")
	}
}

func TestPronunciationChecksFinalProviderTextWithoutTruncation(t *testing.T) {
	s, v := pronunciationFixture("品牌")
	rule := pronunciationRule("品牌", strings.Repeat("声", 601))
	p := mustPreview(t, s, v, rule)
	if p.Ready || p.AudioDigest != "" || p.SentSHA256 != "" || p.SentText != rule.Replacement || p.Diagnostics[0].Code != "SPEECH_TEXT_LIMIT" {
		t.Fatalf("overlong replacement truncated or admitted: %+v", p)
	}
	rule.Replacement = "  "
	p = mustPreview(t, s, v, rule)
	if p.Ready || p.Diagnostics[0].Code != "EMPTY_REPLACEMENT" {
		t.Fatal("term was silently deleted")
	}
	s.Text = strings.Repeat("😀", 600)
	p = mustPreview(t, s, v)
	if !p.Ready {
		t.Fatal("provider character limit accidentally counted UTF-8/UTF-16 units")
	}
}

func TestPronunciationRejectsDuplicateCurrentVersionAndInvalidUnicode(t *testing.T) {
	s, v := pronunciationFixture("ORAFO")
	a := pronunciationRule("ORAFO", "欧拉佛")
	b := a
	b.Version = 2
	if _, e := PreviewSpeechReading(s, v, []PronunciationEntryVersion{a, b}, 600); e == nil {
		t.Fatal("guessed current version")
	}
	s.Text = string([]byte{0xff})
	if _, e := PreviewSpeechReading(s, v, nil, 600); e == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestPronunciationHistoryOnlyUsesExplicitCurrentVersions(t *testing.T) {
	a := pronunciationRule("ORAFO", "欧拉佛")
	b := a
	b.Version, b.Replacement = 2, "欧拉福"
	d := PronunciationDocument{SchemaVersion: 1, Versions: []PronunciationEntryVersion{a, b}, Current: []PronunciationEntryRef{{a.TermID, 2}}}
	rules, e := CurrentPronunciationRules(d)
	if e != nil || len(rules) != 1 || rules[0].Replacement != "欧拉福" {
		t.Fatalf("wrong current version: %+v %v", rules, e)
	}
	d.Current = nil
	rules, e = CurrentPronunciationRules(d)
	if e != nil || len(rules) != 0 || len(d.Versions) != 2 {
		t.Fatal("withdrawal leaked history or erased frozen source")
	}
	d.Current = []PronunciationEntryRef{{a.TermID, 3}}
	if _, e = CurrentPronunciationRules(d); e == nil {
		t.Fatal("missing current version was guessed")
	}
}

func TestPronunciationRefusesUnboundedMatchesWithoutTruncation(t *testing.T) {
	s, v := pronunciationFixture(strings.Repeat("A", 4100))
	if _, e := PreviewSpeechReading(s, v, []PronunciationEntryVersion{pronunciationRule("A", "a")}, 10000); e == nil {
		t.Fatal("unbounded provenance accepted")
	}
}
