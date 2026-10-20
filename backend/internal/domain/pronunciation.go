package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"
)

// This adapter prepares ordinary provider text. It does not claim phoneme,
// SSML, instruction, or acoustic correctness support from the provider.
const PronunciationPlainText = "plain_text_replacement"
const PronunciationAdapterVersion = "orafo-plain-text-v1"

type PronunciationEntryRef struct {
	TermID  string `json:"termId"`
	Version int64  `json:"version"`
}
type PronunciationDocument struct {
	SchemaVersion int                         `json:"schemaVersion"`
	Versions      []PronunciationEntryVersion `json:"versions"`
	Current       []PronunciationEntryRef     `json:"current"`
}

// CurrentPronunciationRules resolves explicit current references. Historical
// intent is retained but cannot leak into future text through a name search.
func CurrentPronunciationRules(d PronunciationDocument) ([]PronunciationEntryVersion, error) {
	if d.SchemaVersion != 1 || len(d.Versions) > 2000 || len(d.Current) > 200 {
		return nil, E("invalid_argument", "词典版本或规模超出当前支持范围（200个当前词条、2000个历史版本）")
	}
	versions := map[PronunciationEntryRef]PronunciationEntryVersion{}
	for _, v := range d.Versions {
		if e := ValidatePronunciationRule(v); e != nil {
			return nil, e
		}
		key := PronunciationEntryRef{v.TermID, v.Version}
		if _, exists := versions[key]; exists {
			return nil, E("invalid_argument", "发音词条历史版本重复")
		}
		versions[key] = v
	}
	seen := map[string]bool{}
	out := []PronunciationEntryVersion{}
	for _, ref := range d.Current {
		v, exists := versions[ref]
		if !exists || seen[ref.TermID] {
			return nil, E("invalid_argument", "词典当前版本引用缺失或重复")
		}
		seen[ref.TermID] = true
		out = append(out, v)
	}
	return out, nil
}

// PronunciationEntryVersion is immutable. Persistence owns version allocation;
// withdrawn entries are excluded from the current rule set, not from history.
type PronunciationEntryVersion struct {
	TermID      string `json:"termId"`
	Version     int64  `json:"version"`
	Match       string `json:"match"`
	Note        string `json:"note"`
	Language    string `json:"language"`
	Adapter     string `json:"adapter"`
	Replacement string `json:"replacement"`
}

// Start/End are half-open Unicode code-point offsets into the original text.
// They are never byte offsets or JavaScript UTF-16 string indices.
type PronunciationMatch struct {
	Start int                       `json:"start"`
	End   int                       `json:"end"`
	Rule  PronunciationEntryVersion `json:"rule"`
}
type PronunciationDiagnostic struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	TermIDs []string `json:"termIds"`
	Start   int      `json:"start,omitempty"`
	End     int      `json:"end,omitempty"`
}
type SpeechReadingPreview struct {
	SegmentID       string                    `json:"segmentId"`
	ContentRevision int64                     `json:"contentRevision"`
	VoiceVersionID  string                    `json:"voiceVersionId"`
	SourceText      string                    `json:"sourceText"`
	SourceSHA256    string                    `json:"sourceSha256"`
	SentText        string                    `json:"sentText"`
	SentSHA256      string                    `json:"sentSha256"`
	Matches         []PronunciationMatch      `json:"matches"`
	Diagnostics     []PronunciationDiagnostic `json:"diagnostics"`
	AdapterVersion  string                    `json:"adapterVersion"`
	PreviewDigest   string                    `json:"previewDigest"`
	AudioDigest     string                    `json:"audioDigest"`
	Ready           bool                      `json:"ready"`
}

type ConfirmedSpeechReading struct {
	ID                 string               `json:"id"`
	DictionaryID       string               `json:"dictionaryId"`
	DictionaryRevision int64                `json:"dictionaryRevision"`
	ConfirmedBy        string               `json:"confirmedBy"`
	ConfirmedAt        string               `json:"confirmedAt"`
	Preview            SpeechReadingPreview `json:"preview"`
}

// CheckConfirmedSpeechReading is also used at dispatch/adoption boundaries; a
// persisted UI flag is not proof that current scoped rules still match.
func CheckConfirmedSpeechReading(segment SpeechSegment, voice VoiceVersion, rules []PronunciationEntryVersion, reading *ConfirmedSpeechReading, maxRunes int) (SpeechReadingPreview, error) {
	p, e := PreviewSpeechReading(segment, voice, rules, maxRunes)
	if e != nil {
		return p, e
	}
	if !p.Ready {
		return p, &Error{Code: "pronunciation_blocked", Message: "实际送读文字尚未通过预检，请查看命中词条与诊断", Details: p.Diagnostics}
	}
	if reading == nil && len(p.Matches) == 0 {
		return p, nil
	}
	if reading == nil || !ValidID(reading.ID) || !ValidID(reading.DictionaryID) || !ValidID(reading.ConfirmedBy) || reading.DictionaryRevision < 1 || !reflect.DeepEqual(reading.Preview, p) {
		return p, E("pronunciation_confirmation_required", "发音词条、原句或声线需要重新核对实际送读文字；尚未制作声音")
	}
	return p, nil
}

func pronunciationHash(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

// ValidatePronunciationRule validates stored intent, including an unsupported
// historical adapter. Creation must additionally require an advertised adapter.
func ValidatePronunciationRule(rule PronunciationEntryVersion) error {
	if !ValidID(rule.TermID) || rule.Version < 1 || strings.TrimSpace(rule.Match) == "" || strings.TrimSpace(rule.Adapter) == "" {
		return E("invalid_argument", "发音词条身份、版本、匹配原文或适配方式无效")
	}
	for _, v := range []string{rule.Match, rule.Note, rule.Language, rule.Adapter, rule.Replacement} {
		if !utf8.ValidString(v) {
			return E("invalid_argument", "发音词条必须是有效Unicode文字")
		}
	}
	return nil
}

// PreviewSpeechReading uses only current rules supplied by the scoped store.
// It matches the original source exactly once, including overlapping occurrences.
// No rule order, longest-match rule, Unicode normalization, or recursive text
// replacement is inferred. maxRunes comes from the selected provider contract.
func PreviewSpeechReading(segment SpeechSegment, voice VoiceVersion, rules []PronunciationEntryVersion, maxRunes int) (SpeechReadingPreview, error) {
	p := SpeechReadingPreview{
		SegmentID: segment.ID, ContentRevision: segment.ContentRevision, VoiceVersionID: voice.ID,
		SourceText: segment.Text, SourceSHA256: pronunciationHash(segment.Text),
		Matches: []PronunciationMatch{}, Diagnostics: []PronunciationDiagnostic{}, AdapterVersion: PronunciationAdapterVersion,
	}
	if !utf8.ValidString(segment.Text) || maxRunes < 1 || segment.VoiceVersionID != voice.ID || utf8.RuneCountInString(segment.Text) > 32000 || len(rules) > 200 {
		return p, E("invalid_argument", "原句、固定声线或供应商文字上限无效")
	}
	seen := map[string]bool{}
	for _, rule := range rules {
		if e := ValidatePronunciationRule(rule); e != nil {
			return p, e
		}
		if seen[rule.TermID] {
			return p, E("invalid_argument", "同词条存在多个当前版本，不能猜测使用版本")
		}
		seen[rule.TermID] = true
		// Advance one source rune after each hit so even self-overlap is visible.
		for pos := 0; pos < len(segment.Text); {
			i := strings.Index(segment.Text[pos:], rule.Match)
			if i < 0 {
				break
			}
			startByte := pos + i
			start := utf8.RuneCountInString(segment.Text[:startByte])
			end := start + utf8.RuneCountInString(rule.Match)
			p.Matches = append(p.Matches, PronunciationMatch{Start: start, End: end, Rule: rule})
			if len(p.Matches) > 4096 {
				return p, E("pronunciation_match_limit", "单句命中位置超过4096，未截断或生成；请简化规则或拆句")
			}
			_, n := utf8.DecodeRuneInString(segment.Text[startByte:])
			pos = startByte + n
		}
	}
	sort.Slice(p.Matches, func(i, j int) bool {
		a, b := p.Matches[i], p.Matches[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End < b.End
		}
		return a.Rule.TermID < b.Rule.TermID
	})
	for i, match := range p.Matches {
		if match.Rule.Adapter != PronunciationPlainText {
			p.Diagnostics = append(p.Diagnostics, PronunciationDiagnostic{"CONTROL_UNSUPPORTED", "命中词条要求的原生控制尚未适配，不能忽略或改为普通文字发送", []string{match.Rule.TermID}, match.Start, match.End})
		} else if strings.TrimSpace(match.Rule.Replacement) == "" {
			p.Diagnostics = append(p.Diagnostics, PronunciationDiagnostic{"EMPTY_REPLACEMENT", "实际替换文字为空，不能静默删除原文", []string{match.Rule.TermID}, match.Start, match.End})
		}
		for j := i + 1; j < len(p.Matches) && p.Matches[j].Start < match.End; j++ {
			other := p.Matches[j]
			p.Diagnostics = append(p.Diagnostics, PronunciationDiagnostic{"OVERLAPPING_TERMS", "词条命中范围交叠，请修改规则后重新核对", []string{match.Rule.TermID, other.Rule.TermID}, match.Start, max(match.End, other.End)})
		}
	}
	if len(p.Diagnostics) == 0 {
		source := []rune(segment.Text)
		var sent strings.Builder
		pos := 0
		for _, match := range p.Matches {
			sent.WriteString(string(source[pos:match.Start]))
			sent.WriteString(match.Rule.Replacement)
			pos = match.End
		}
		sent.WriteString(string(source[pos:]))
		p.SentText = sent.String()
		if strings.TrimSpace(p.SentText) == "" {
			p.Diagnostics = append(p.Diagnostics, PronunciationDiagnostic{Code: "EMPTY_SPEECH", Message: "实际送读文字不能为空", TermIDs: []string{}})
		} else if utf8.RuneCountInString(p.SentText) > maxRunes {
			p.Diagnostics = append(p.Diagnostics, PronunciationDiagnostic{Code: "SPEECH_TEXT_LIMIT", Message: "替换后的完整送读文字超过当前模型上限，未截断", TermIDs: []string{}})
		}
	}
	p.Ready = len(p.Diagnostics) == 0
	if p.Ready {
		p.SentSHA256 = pronunciationHash(p.SentText)
		// Deliberately identical to the pre-dictionary digest when text is unchanged.
		// Notes, rule versions and unrelated entries do not bill for new audio.
		reading := segment
		reading.Reading = nil
		reading.Text = p.SentText
		p.AudioDigest = SpeechSegmentDigest(reading, voice)
	}
	// This digest binds the human confirmation to exact source, voice and matched
	// rule versions. It excludes the dictionary's global revision: unrelated rules
	// must not invalidate this line. CAS of a confirmation still checks this digest.
	raw, _ := json.Marshal(struct {
		SegmentID       string
		ContentRevision int64
		Voice           VoiceVersion
		Source          string
		Sent            string
		Matches         []PronunciationMatch
		Diagnostics     []PronunciationDiagnostic
		AdapterVersion  string
	}{segment.ID, segment.ContentRevision, voice, p.SourceText, p.SentText, p.Matches, p.Diagnostics, p.AdapterVersion})
	p.PreviewDigest = pronunciationHash(string(raw))
	return p, nil
}
