package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// VoiceVersion is immutable creator configuration, not a promise that a vendor
// model alias pins its weights. No account key or endpoint is serialized here.
type VoiceVersion struct {
	ID       string `json:"id"`
	RoleID   string `json:"roleId"`
	Version  int64  `json:"version"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Voice    string `json:"voice"`
	Language string `json:"language"`
}
type SpeechSegment struct {
	ID                       string                  `json:"id"`
	Text                     string                  `json:"text"`
	ContentRevision          int64                   `json:"contentRevision"`
	VoiceVersionID           string                  `json:"voiceVersionId"`
	PauseAfterMS             int                     `json:"pauseAfterMs"`
	Locked                   bool                    `json:"locked"`
	SelectedTakeID           string                  `json:"selectedTakeId,omitempty"`
	SelectedDigest           string                  `json:"selectedDigest,omitempty"`
	SelectionNeedsReview     bool                    `json:"selectionNeedsReview,omitempty"`
	Reading                  *ConfirmedSpeechReading `json:"reading,omitempty"`
	ReadingNeedsConfirmation bool                    `json:"readingNeedsConfirmation,omitempty"`
}
type SpeechDocument struct {
	SchemaVersion     int             `json:"schemaVersion"`
	Segments          []SpeechSegment `json:"segments"`
	Voices            []VoiceVersion  `json:"voices"`
	RetiredSegmentIDs []string        `json:"retiredSegmentIds"`
}

func SpeechVoice(d SpeechDocument, id string) (VoiceVersion, bool) {
	for _, v := range d.Voices {
		if v.ID == id {
			return v, true
		}
	}
	return VoiceVersion{}, false
}
func SpeechSegmentDigest(segment SpeechSegment, voice VoiceVersion) string {
	text := segment.Text
	if segment.Reading != nil && segment.Reading.Preview.SourceSHA256 == pronunciationHash(segment.Text) && segment.Reading.Preview.VoiceVersionID == voice.ID {
		text = segment.Reading.Preview.SentText
	}
	// Pause is a local assembly control, not a reason to bill for the same audio.
	raw, _ := json.Marshal(struct {
		Text  string
		Voice VoiceVersion
	}{text, voice})
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}
func SpeechSelectionCurrent(segment SpeechSegment, voice VoiceVersion) bool {
	return !segment.ReadingNeedsConfirmation && !segment.SelectionNeedsReview && segment.SelectedTakeID != "" && segment.SelectedDigest == SpeechSegmentDigest(segment, voice)
}
func ValidateVoice(v VoiceVersion) error {
	if !ValidID(v.ID) || !ValidID(v.RoleID) || v.Version < 1 || strings.TrimSpace(v.Name) == "" || utf8.RuneCountInString(v.Name) > 100 {
		return E("invalid_argument", "声音角色与配置版本无效")
	}
	if v.Provider != "dashscope" || strings.TrimSpace(v.Model) == "" || len(v.Model) > 150 || strings.TrimSpace(v.Voice) == "" || len(v.Voice) > 100 {
		return E("control_unsupported", "声线需明确DashScope模型与声线标识，不能按名称跨供应商替换")
	}
	valid := map[string]bool{"Auto": true, "Chinese": true, "English": true, "German": true, "Italian": true, "Portuguese": true, "Spanish": true, "Japanese": true, "Korean": true, "French": true, "Russian": true}
	if !valid[v.Language] {
		return E("control_unsupported", "当前声线语言未适配")
	}
	return nil
}
func ValidateSpeechDocument(d SpeechDocument) error {
	if d.SchemaVersion != 1 || len(d.Segments) > 500 || len(d.Voices) > 200 {
		return E("invalid_argument", "声音文档版本或当前规模上限无效")
	}
	voices := map[string]bool{}
	versions := map[string]map[int64]bool{}
	for _, v := range d.Voices {
		if e := ValidateVoice(v); e != nil {
			return e
		}
		if voices[v.ID] {
			return E("invalid_argument", "声线配置身份重复")
		}
		voices[v.ID] = true
		if versions[v.RoleID] == nil {
			versions[v.RoleID] = map[int64]bool{}
		}
		if versions[v.RoleID][v.Version] {
			return E("invalid_argument", "同声音角色配置版本重复")
		}
		versions[v.RoleID][v.Version] = true
	}
	seen := map[string]bool{}
	for _, id := range d.RetiredSegmentIDs {
		if !ValidID(id) || seen[id] {
			return E("invalid_argument", "已删除句段身份无效")
		}
		seen[id] = true
	}
	for _, s := range d.Segments {
		if !ValidID(s.ID) || seen[s.ID] || s.ContentRevision < 1 || utf8.RuneCountInString(s.Text) > 32000 || s.PauseAfterMS < 0 || s.PauseAfterMS > 5000 {
			return E("invalid_argument", "句段身份、文字或句后停顿无效（当前停顿0–5000毫秒）")
		}
		seen[s.ID] = true
		if s.VoiceVersionID != "" && !voices[s.VoiceVersionID] {
			return E("invalid_argument", "句段引用的声线配置不存在")
		}
		if s.SelectedTakeID != "" && (!ValidID(s.SelectedTakeID) || len(s.SelectedDigest) != 64) {
			return E("invalid_argument", "句段采用来源无效")
		}
	}
	return nil
}
