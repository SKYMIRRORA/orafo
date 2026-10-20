package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

func init() {
	tableNames["speechDocument"] = "speech_documents"
	branchResourceTables["speechDocument"] = "speech_documents"
	branchInsertOrder = append(branchInsertOrder, "speechDocument")
}

func decodeSpeech(row domain.Row) (domain.SpeechDocument, error) {
	var d domain.SpeechDocument
	e := strictValue(row["document"], &d)
	return d, e
}
func (x *commandTx) speechRow(id string) (domain.Row, domain.SpeechDocument, error) {
	r, e := x.load("speechDocument", id, true)
	if e != nil {
		return nil, domain.SpeechDocument{}, e
	}
	if e = x.scoped(domain.String(r, "entity_id")); e != nil {
		return nil, domain.SpeechDocument{}, e
	}
	d, e := decodeSpeech(r)
	return r, d, e
}
func (x *commandTx) saveSpeechRow(r domain.Row, d domain.SpeechDocument) error {
	if e := x.markSpeechPronunciation(&d); e != nil {
		return e
	}
	if e := domain.ValidateSpeechDocument(d); e != nil {
		return e
	}
	return x.update("speechDocument", r, domain.Row{"document": asRow(d)})
}
func (x *commandTx) initializeSpeech() error {
	r, e := payload(x.c, "id", "entityId")
	if e != nil {
		return e
	}
	id, entity := domain.String(r, "id"), domain.String(r, "entityId")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "声音文档身份无效")
	}
	if e = x.scoped(entity); e != nil {
		return e
	}
	ent, e := x.load("entity", entity, true)
	if e != nil {
		return e
	}
	if ent["type"] != "audio" {
		return domain.E("invalid_argument", "逐句配音需绑定声音对象")
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM speech_documents WHERE entity_id=$1)`, entity).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return domain.E("already_exists", "此声音对象已有逐句文档，请读取当前修订")
	}
	d := domain.SpeechDocument{SchemaVersion: 1, Segments: []domain.SpeechSegment{}, Voices: []domain.VoiceVersion{}, RetiredSegmentIDs: []string{}}
	return x.insert("speechDocument", domain.Row{"id": id, "entity_id": entity, "document": asRow(d)})
}
func (x *commandTx) createSpeechVoice() error {
	r, e := payload(x.c, "id", "voice")
	if e != nil {
		return e
	}
	row, d, e := x.speechRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	var v domain.VoiceVersion
	if e = strictValue(r["voice"], &v); e != nil {
		return e
	}
	if _, ok := domain.SpeechVoice(d, v.ID); ok {
		return domain.E("already_exists", "已有声线配置不可改写，请创建新版本")
	}
	var max int64
	for _, old := range d.Voices {
		if old.RoleID == v.RoleID && old.Version > max {
			max = old.Version
		}
	}
	v.Version = max + 1
	if e = domain.ValidateVoice(v); e != nil {
		return e
	}
	d.Voices = append(d.Voices, v)
	return x.saveSpeechRow(row, d)
}

type speechSegmentEdit struct {
	ID             string `json:"id"`
	Text           string `json:"text"`
	VoiceVersionID string `json:"voiceVersionId"`
	PauseAfterMS   int    `json:"pauseAfterMs"`
}

func (x *commandTx) saveSpeech() error {
	r, e := payload(x.c, "id", "segments")
	if e != nil {
		return e
	}
	row, d, e := x.speechRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	var input []speechSegmentEdit
	if e = strictValue(r["segments"], &input); e != nil {
		return e
	}
	old := map[string]domain.SpeechSegment{}
	for _, s := range d.Segments {
		old[s.ID] = s
	}
	retired := map[string]bool{}
	for _, id := range d.RetiredSegmentIDs {
		retired[id] = true
	}
	seen := map[string]bool{}
	next := []domain.SpeechSegment{}
	for _, v := range input {
		if !domain.ValidID(v.ID) || seen[v.ID] || retired[v.ID] {
			return domain.E("invalid_argument", "句段身份重复或已删除；不可复用旧身份")
		}
		seen[v.ID] = true
		s, exists := old[v.ID]
		if !exists {
			s = domain.SpeechSegment{ID: v.ID, ContentRevision: 1}
		}
		changed := s.Text != v.Text || s.VoiceVersionID != v.VoiceVersionID
		if exists && s.Locked && (changed || s.PauseAfterMS != v.PauseAfterMS) {
			return domain.E("speech_segment_locked", "请先明确解锁本句，再修改文字、声线或停顿")
		}
		if exists && changed {
			s.ContentRevision++
		}
		s.Text, s.VoiceVersionID, s.PauseAfterMS = v.Text, v.VoiceVersionID, v.PauseAfterMS
		next = append(next, s)
	}
	for _, s := range d.Segments {
		if !seen[s.ID] {
			if s.Locked {
				return domain.E("speech_segment_locked", "锁定句段不能删除")
			}
			d.RetiredSegmentIDs = append(d.RetiredSegmentIDs, s.ID)
		}
	}
	d.Segments = next
	return x.saveSpeechRow(row, d)
}
func (x *commandTx) lockSpeechSegment() error {
	r, e := payload(x.c, "id", "segmentId", "locked")
	if e != nil {
		return e
	}
	row, d, e := x.speechRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	locked, ok := r["locked"].(bool)
	if !ok {
		return domain.E("invalid_argument", "需明确锁定或解锁")
	}
	for i := range d.Segments {
		if d.Segments[i].ID == domain.String(r, "segmentId") {
			d.Segments[i].Locked = locked
			return x.saveSpeechRow(row, d)
		}
	}
	return domain.E("not_found", "句段不存在")
}
func (x *commandTx) adoptSpeechSegment() error {
	r, e := payload(x.c, "id", "segmentId", "takeId")
	if e != nil {
		return e
	}
	row, d, e := x.speechRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	take, e := x.load("take", domain.String(r, "takeId"), true)
	if e != nil {
		return e
	}
	if take["entity_id"] != row["entity_id"] {
		return domain.E("scope_mismatch", "此候选不属于当前声音对象")
	}
	prov := asRow(take["provenance"])
	for i := range d.Segments {
		s := &d.Segments[i]
		if s.ID != domain.String(r, "segmentId") {
			continue
		}
		if s.Locked {
			return domain.E("speech_segment_locked", "请先解锁本句再采用")
		}
		voice, ok := domain.SpeechVoice(d, s.VoiceVersionID)
		if !ok {
			return domain.E("invalid_argument", "声线配置不存在")
		}
		_, rules, err := PronunciationRules(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID)
		if err != nil {
			return err
		}
		preview, err := domain.CheckConfirmedSpeechReading(*s, voice, rules, s.Reading, 600)
		if err != nil {
			return err
		}
		digest := preview.AudioDigest
		historicalSelection := s.SelectionNeedsReview && s.SelectedTakeID == domain.String(take, "id") && s.SelectedDigest == digest
		if !historicalSelection && (prov["kind"] != "speech_segment" || prov["speechDocumentId"] != row["id"] || prov["speechSegmentId"] != s.ID || prov["speechDigest"] != digest) {
			return domain.E("speech_source_conflict", "候选与当前句文或固定声线配置不一致；旧音频保留，仅供试听")
		}
		var mime string
		if e = x.tx.QueryRow(x.ctx, `SELECT mime_type FROM assets WHERE id=$1 AND project_id=$2`, take["asset_id"], x.c.ProjectID).Scan(&mime); e != nil {
			return e
		}
		if !strings.HasPrefix(mime, "audio/") {
			return domain.E("invalid_argument", "本句候选必须是音频")
		}
		s.SelectedTakeID, s.SelectedDigest = domain.String(take, "id"), digest
		s.SelectionNeedsReview = false
		return x.saveSpeechRow(row, d)
	}
	return domain.E("not_found", "句段不存在")
}
func (x *commandTx) captureSpeechRevisions() error {
	for _, c := range x.changes {
		if c.ResourceType != "speechDocument" || c.After == nil {
			continue
		}
		raw, e := json.Marshal(c.After)
		if e != nil {
			return e
		}
		if _, e = x.tx.Exec(x.ctx, `INSERT INTO speech_revisions(id,workspace_id,project_id,branch_id,document_id,revision,command_id,actor_id,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, c.After["branch_id"], c.ResourceID, c.After["revision"], x.c.CommandID, x.p.UserID, raw); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) SpeechDocument(ctx context.Context, p Principal, project, branch, entity string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT to_jsonb(d) FROM speech_documents d WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3`, project, branch, entity).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var row domain.Row
	e = json.Unmarshal(raw, &row)
	return API(row), e
}
