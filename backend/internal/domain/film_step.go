package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"
)

const FilmStepApply = "film.step.apply"
const FilmStepCompiler = "film-step-v1"

// The public union is {kind,target,input}, with one typed input per kind.
// Input is retained as canonical JSON only after its closed schema is decoded.
type FilmStepOperationV1 struct {
	Kind   string          `json:"kind"`
	Target FilmEntityRefV1 `json:"target"`
	Input  json.RawMessage `json:"input"`
}
type FilmAuxiliaryCreateInputV1 struct {
	Type    string  `json:"type"`
	Title   string  `json:"title"`
	Content string  `json:"content"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}
type FilmReferenceBindInputV1 struct {
	ID   string        `json:"id"`
	Spec ReferenceSpec `json:"spec"`
}
type FilmReferenceConfirmInputV1 struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
}
type FilmTakeSelectInputV1 struct {
	TakeID string `json:"takeId"`
}
type FilmSpeechInitializeInputV1 struct {
	DocumentID string `json:"documentId"`
}
type FilmSpeechVoiceCreateInputV1 struct {
	DocumentID string       `json:"documentId"`
	Voice      VoiceVersion `json:"voice"`
}
type FilmSpeechSegmentEditV1 struct {
	ID             string `json:"id"`
	Text           string `json:"text"`
	VoiceVersionID string `json:"voiceVersionId"`
	PauseAfterMS   int    `json:"pauseAfterMs"`
}
type FilmSpeechSaveInputV1 struct {
	DocumentID string                    `json:"documentId"`
	Segments   []FilmSpeechSegmentEditV1 `json:"segments"`
}
type FilmSpeechReadingConfirmInputV1 struct {
	DictionaryID  string `json:"dictionaryId"`
	DocumentID    string `json:"documentId"`
	SegmentID     string `json:"segmentId"`
	PreviewDigest string `json:"previewDigest"`
}
type FilmSpeechAdoptInputV1 struct {
	DocumentID string `json:"documentId"`
	SegmentID  string `json:"segmentId"`
	TakeID     string `json:"takeId"`
}
type FilmUsageUpsertInputV1 struct {
	UsageID      string  `json:"usageId"`
	TimelineID   string  `json:"timelineId"`
	TrackID      string  `json:"trackId"`
	TakeID       string  `json:"takeId"`
	StartTick    int64   `json:"startTick"`
	SourceInTick int64   `json:"sourceInTick"`
	DurationTick int64   `json:"durationTick"`
	Volume       float64 `json:"volume"`
}
type FilmSourceMapV1 struct {
	OldStartTick int64  `json:"oldStartTick"`
	OldEndTick   int64  `json:"oldEndTick"`
	NewStartTick int64  `json:"newStartTick"`
	NewEndTick   int64  `json:"newEndTick"`
	Evidence     string `json:"evidence"`
}
type FilmUsageReplaceInputV1 struct {
	UsageID   string          `json:"usageId"`
	OldTakeID string          `json:"oldTakeId"`
	NewTakeID string          `json:"newTakeId"`
	SourceMap FilmSourceMapV1 `json:"sourceMap"`
}
type FilmCoverageConfirmInputV1 struct {
	LinkID string `json:"linkId"`
	TakeID string `json:"takeId"`
	Reason string `json:"reason"`
}
type FilmSourceRangeV1 struct {
	StartTick int64 `json:"startTick"`
	EndTick   int64 `json:"endTick"`
	Timebase  int64 `json:"timebase"`
}
type FilmTranscriptStartInputV1 struct {
	TakeID      string            `json:"takeId"`
	SourceRange FilmSourceRangeV1 `json:"sourceRange"`
	Language    string            `json:"language"`
	Granularity string            `json:"granularity"`
}
type FilmTranscriptCorrectInputV1 struct {
	TranscriptID          string                   `json:"transcriptId"`
	Patches               []TranscriptSegmentPatch `json:"patches,omitempty"`
	Resegment             *TranscriptResegmentV1   `json:"resegment,omitempty"`
	UndoOriginalCommandID string                   `json:"undoOriginalCommandId,omitempty"`
	Reason                string                   `json:"reason"`
}

func (v *FilmTranscriptCorrectInputV1) UnmarshalJSON(raw []byte) error {
	type plain FilmTranscriptCorrectInputV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"transcriptId", "reason"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	_, patches := fields["patches"]
	_, resegment := fields["resegment"]
	_, undo := fields["undoOriginalCommandId"]
	modes := 0
	for _, present := range []bool{patches, resegment, undo} {
		if present {
			modes++
		}
	}
	if modes != 1 || patches && p.Patches == nil || resegment && p.Resegment == nil || undo && !ValidProjectRecipeID(p.UndoOriginalCommandID) {
		return E("film_step_invalid", "转录校正须明确选择patches、resegment或undoOriginalCommandId其中一种")
	}
	*v = FilmTranscriptCorrectInputV1(p)
	return nil
}

type FilmTranscriptApplyCaptionsInputV1 struct {
	TranscriptID      string   `json:"transcriptId"`
	UsageID           string   `json:"usageId"`
	SegmentIDs        []string `json:"segmentIds"`
	ReplaceCaptionIDs []string `json:"replaceCaptionIds"`
	AllowClipped      bool     `json:"allowClipped"`
}
type FilmCaptionUpsertInputV1 struct {
	CaptionID string `json:"captionId"`
	StartTick int64  `json:"startTick"`
	EndTick   int64  `json:"endTick"`
	Text      string `json:"text"`
}
type FilmUsageReplacementUndoInputV1 struct {
	OriginalCommandID string `json:"originalCommandId"`
}

type FilmStepRequestV1 struct {
	SchemaVersion int                   `json:"schemaVersion"`
	CommandID     string                `json:"commandId"`
	BranchID      string                `json:"branchId"`
	Source        FilmSourceSelectionV1 `json:"source"`
	Operation     FilmStepOperationV1   `json:"operation"`
}
type FilmStepPlanV1 struct {
	SchemaVersion     int                     `json:"schemaVersion"`
	Kind              string                  `json:"kind"`
	CompilerVersion   string                  `json:"compilerVersion"`
	Request           FilmStepRequestV1       `json:"request"`
	Source            FrozenFilmSourceV1      `json:"source"`
	CommandScope      Scope                   `json:"commandScope"`
	ExpectedRevisions map[string]int64        `json:"expectedRevisions"`
	Changes           []Change                `json:"changes"`
	ReadResources     []FilmResourceVersionV1 `json:"readResources"`
	VolatileFields    []string                `json:"volatileFields"`
	AuditEffects      []string                `json:"auditEffects"`
	Digest            string                  `json:"digest"`
}
type FilmResourceVersionV1 struct {
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	Revision     int64  `json:"revision"`
	SHA256       string `json:"sha256"`
}
type FilmStepPreviewV1 struct {
	Request           FilmStepRequestV1 `json:"request"`
	Plan              FilmStepPlanV1    `json:"plan"`
	CommandScope      Scope             `json:"commandScope"`
	ExpectedRevisions map[string]int64  `json:"expectedRevisions"`
}
type FilmStepApplyPayloadV1 struct {
	Request FilmStepRequestV1 `json:"request"`
	Plan    FilmStepPlanV1    `json:"plan"`
}
type FilmStepAcceptedReceiptV1 struct {
	Kind          string  `json:"kind"`
	SchemaVersion int     `json:"schemaVersion"`
	State         string  `json:"state"`
	Request       Command `json:"request"`
	RequestHash   string  `json:"requestHash"`
	Result        Result  `json:"result"`
	RecordedAt    string  `json:"recordedAt"`
	UndoneBy      *string `json:"undoneBy"`
}
type FilmStepRejectedReceiptV1 struct {
	Kind          string  `json:"kind"`
	SchemaVersion int     `json:"schemaVersion"`
	State         string  `json:"state"`
	Request       Command `json:"request"`
	RequestHash   string  `json:"requestHash"`
	Code          string  `json:"code"`
	Message       string  `json:"message"`
	Retryable     bool    `json:"retryable"`
	RecordedAt    string  `json:"recordedAt"`
}
type FilmCommandIdentityV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	CommandID   string `json:"commandId"`
}
type FilmStepNotFoundReceiptV1 struct {
	Kind          string                `json:"kind"`
	SchemaVersion int                   `json:"schemaVersion"`
	State         string                `json:"state"`
	Identity      FilmCommandIdentityV1 `json:"identity"`
}

// StrictFilmJSON rejects duplicate object keys at every nesting level. Nullable
// source shot/usage are handled by their explicit typed fields, never by losing keys.
func StrictFilmJSON(raw []byte, out any, required []string) error {
	if len(raw) > 1792*1024 || !json.Valid(raw) {
		return E("film_step_invalid", "制作请求 JSON 无效或过大")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	var walk func() error
	walk = func() error {
		t, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				key, ok := k.(string)
				if !ok || seen[key] {
					return fmt.Errorf("duplicate key")
				}
				seen[key] = true
				if e = walk(); e != nil {
					return e
				}
			}
			_, e = d.Token()
			return e
		case '[':
			for d.More() {
				if e = walk(); e != nil {
					return e
				}
			}
			_, e = d.Token()
			return e
		}
		return fmt.Errorf("unexpected delimiter")
	}
	if e := walk(); e != nil {
		return E("film_step_invalid", "制作请求包含重复字段")
	}
	if _, e := d.Token(); e != io.EOF {
		return E("film_step_invalid", "制作请求含多份 JSON")
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil || fields == nil {
		return E("film_step_invalid", "制作请求必须为对象")
	}
	for _, k := range required {
		if _, ok := fields[k]; !ok {
			return E("film_step_invalid", "制作请求缺少字段 "+k)
		}
		if bytes.Equal(bytes.TrimSpace(fields[k]), []byte("null")) && k != "shot" && k != "usage" {
			return E("film_step_invalid", "制作请求字段不可为null: "+k)
		}
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return E("film_step_invalid", "制作请求含未知字段或错误类型")
	}
	return nil
}
func FilmOperationInput(kind string) (any, []string) {
	switch kind {
	case "auxiliary-create":
		return &FilmAuxiliaryCreateInputV1{}, []string{"type", "title", "content", "x", "y"}
	case "reference-bind":
		return &FilmReferenceBindInputV1{}, []string{"id", "spec"}
	case "reference-confirm":
		return &FilmReferenceConfirmInputV1{}, []string{"id", "decision"}
	case "take-select":
		return &FilmTakeSelectInputV1{}, []string{"takeId"}
	case "speech-initialize":
		return &FilmSpeechInitializeInputV1{}, []string{"documentId"}
	case "speech-voice-create":
		return &FilmSpeechVoiceCreateInputV1{}, []string{"documentId", "voice"}
	case "speech-save":
		return &FilmSpeechSaveInputV1{}, []string{"documentId", "segments"}
	case "speech-reading-confirm":
		return &FilmSpeechReadingConfirmInputV1{}, []string{"dictionaryId", "documentId", "segmentId", "previewDigest"}
	case "speech-adopt":
		return &FilmSpeechAdoptInputV1{}, []string{"documentId", "segmentId", "takeId"}
	case "usage-upsert":
		return &FilmUsageUpsertInputV1{}, []string{"usageId", "timelineId", "trackId", "takeId", "startTick", "sourceInTick", "durationTick", "volume"}
	case "usage-replace":
		return &FilmUsageReplaceInputV1{}, []string{"usageId", "oldTakeId", "newTakeId", "sourceMap"}
	case "coverage-confirm":
		return &FilmCoverageConfirmInputV1{}, []string{"linkId", "takeId", "reason"}
	case "transcript-start":
		return &FilmTranscriptStartInputV1{}, []string{"takeId", "sourceRange", "language", "granularity"}
	case "transcript-correct":
		return &FilmTranscriptCorrectInputV1{}, []string{"transcriptId", "reason"}
	case "transcript-apply-captions":
		return &FilmTranscriptApplyCaptionsInputV1{}, []string{"transcriptId", "usageId", "segmentIds", "replaceCaptionIds", "allowClipped"}
	case "caption-upsert":
		return &FilmCaptionUpsertInputV1{}, []string{"captionId", "startTick", "endTick", "text"}
	case "usage-replacement-undo":
		return &FilmUsageReplacementUndoInputV1{}, []string{"originalCommandId"}
	}
	return nil, nil
}
func (o *FilmStepOperationV1) UnmarshalJSON(raw []byte) error {
	type plain FilmStepOperationV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"kind", "target", "input"}); e != nil {
		return e
	}
	input, required := FilmOperationInput(v.Kind)
	if input == nil {
		return E("film_step_invalid", "此制作操作尚未支持")
	}
	if e := StrictFilmJSON(v.Input, input, required); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.Target.EntityID) || v.Target.Revision < 0 || v.Kind != "auxiliary-create" && v.Target.Revision < 1 || v.Kind == "auxiliary-create" && v.Target.Revision != 0 {
		return E("film_step_invalid", "制作对象身份或预期版本无效")
	}
	v.Input, _ = json.Marshal(input)
	*o = FilmStepOperationV1(v)
	return nil
}
func (s *FilmSourceSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain FilmSourceSelectionV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"schemaVersion", "scriptDocumentId", "scriptRevision", "originOutlineCommandId", "shot", "usage"}); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || v.ScriptRevision < 1 || !ValidProjectRecipeID(v.ScriptDocumentID) || !ValidProjectRecipeID(v.OriginOutlineCommandID) {
		return E("film_step_invalid", "剧本来源身份或版本无效")
	}
	*s = FilmSourceSelectionV1(v)
	return nil
}
func (s *FilmEntityRefV1) UnmarshalJSON(raw []byte) error {
	type plain FilmEntityRefV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"entityId", "revision"}); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.EntityID) || v.Revision < 0 {
		return E("film_step_invalid", "对象版本无效")
	}
	*s = FilmEntityRefV1(v)
	return nil
}
func (s *FilmRevisionRefV1) UnmarshalJSON(raw []byte) error {
	type plain FilmRevisionRefV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"id", "revision"}); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.ID) || v.Revision < 1 {
		return E("film_step_invalid", "引用版本无效")
	}
	*s = FilmRevisionRefV1(v)
	return nil
}
func (s *FilmUsageRefV1) UnmarshalJSON(raw []byte) error {
	type plain FilmUsageRefV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"id", "revision", "takeId"}); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.ID) || !ValidProjectRecipeID(v.TakeID) || v.Revision < 1 {
		return E("film_step_invalid", "使用版本无效")
	}
	*s = FilmUsageRefV1(v)
	return nil
}
func (s *FilmSpeechSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain FilmSpeechSelectionV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"documentId", "revision", "segmentId", "contentRevision", "voiceVersionId"}); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.DocumentID) || !ValidProjectRecipeID(v.SegmentID) || !ValidProjectRecipeID(v.VoiceVersionID) || v.Revision < 1 || v.ContentRevision < 1 {
		return E("film_step_invalid", "声音来源版本无效")
	}
	*s = FilmSpeechSelectionV1(v)
	return nil
}
func (r *FilmStepRequestV1) UnmarshalJSON(raw []byte) error {
	type plain FilmStepRequestV1
	var v plain
	if e := StrictFilmJSON(raw, &v, []string{"schemaVersion", "commandId", "branchId", "source", "operation"}); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.CommandID) || !ValidProjectRecipeID(v.BranchID) {
		return E("film_step_invalid", "单步制作身份无效")
	}
	*r = FilmStepRequestV1(v)
	return nil
}
func DecodeFilmStepPayload(raw []byte) (FilmStepApplyPayloadV1, error) {
	var out FilmStepApplyPayloadV1
	e := StrictFilmJSON(raw, &out, []string{"request", "plan"})
	return out, e
}
func CanonicalFilmStepPayload(raw []byte) (json.RawMessage, error) {
	p, e := DecodeFilmStepPayload(raw)
	if e != nil {
		return nil, e
	}
	b, e := json.Marshal(p)
	return b, e
}
func FilmDerivedID(commandID, operation, slot string) string {
	return uuid.NewSHA1(uuid.MustParse(commandID), []byte("orafo/film-step/v1\x00"+operation+"\x00"+slot)).String()
}
func FilmOperationKinds() []string {
	return strings.Split("auxiliary-create reference-bind reference-confirm take-select speech-initialize speech-voice-create speech-save speech-reading-confirm speech-adopt usage-upsert usage-replace coverage-confirm transcript-start transcript-correct transcript-apply-captions caption-upsert usage-replacement-undo", " ")
}
