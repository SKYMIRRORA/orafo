package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func init() {
	tableNames["pronunciationDictionary"] = "pronunciation_dictionaries"
	branchResourceTables["pronunciationDictionary"] = "pronunciation_dictionaries"
	branchInsertOrder = append(branchInsertOrder, "pronunciationDictionary")
}

func decodePronunciation(row domain.Row) (domain.PronunciationDocument, error) {
	var d domain.PronunciationDocument
	e := strictValue(row["document"], &d)
	if e == nil {
		_, e = domain.CurrentPronunciationRules(d)
	}
	return d, e
}

// PronunciationRules reads exact branch facts, never memory/vector retrieval.
func PronunciationRules(ctx context.Context, q querier, workspace, project, branch string) (domain.Row, []domain.PronunciationEntryVersion, error) {
	var raw []byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(d) FROM pronunciation_dictionaries d WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3`, workspace, project, branch).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, []domain.PronunciationEntryVersion{}, nil
	}
	if e != nil {
		return nil, nil, e
	}
	var row domain.Row
	if e = json.Unmarshal(raw, &row); e != nil {
		return nil, nil, e
	}
	d, e := decodePronunciation(row)
	if e != nil {
		return nil, nil, e
	}
	rules, e := domain.CurrentPronunciationRules(d)
	return row, rules, e
}

func (x *commandTx) pronunciationRow(id string, create bool) (domain.Row, domain.PronunciationDocument, error) {
	row, _, e := PronunciationRules(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return nil, domain.PronunciationDocument{}, e
	}
	if row != nil {
		if row["id"] != id {
			return nil, domain.PronunciationDocument{}, domain.E("scope_mismatch", "请读取此方案现有词典")
		}
		row, e = x.load("pronunciationDictionary", id, true)
		if e != nil {
			return nil, domain.PronunciationDocument{}, e
		}
		d, e := decodePronunciation(row)
		return row, d, e
	}
	if !create || !domain.ValidID(id) {
		return nil, domain.PronunciationDocument{}, domain.E("not_found", "当前方案词典不存在")
	}
	if rev, ok := x.c.ExpectedRevisions[id]; !ok || rev != 0 {
		return nil, domain.PronunciationDocument{}, domain.E("revision_required", "新词典需明确以不存在的修订0创建")
	}
	return nil, domain.PronunciationDocument{SchemaVersion: 1, Versions: []domain.PronunciationEntryVersion{}, Current: []domain.PronunciationEntryRef{}}, nil
}

func (x *commandTx) savePronunciationEntry() error {
	r, e := payload(x.c, "dictionaryId", "entry")
	if e != nil {
		return e
	}
	id := domain.String(r, "dictionaryId")
	row, d, e := x.pronunciationRow(id, true)
	if e != nil {
		return e
	}
	var entry domain.PronunciationEntryVersion
	if e = strictValue(r["entry"], &entry); e != nil {
		return e
	}
	if entry.Version != 0 || entry.Adapter != domain.PronunciationPlainText {
		return domain.E("control_unsupported", "新词条只支持明确的送读文字替换；版本由服务端创建")
	}
	entry.Version = 1
	for _, old := range d.Versions {
		if old.TermID == entry.TermID && old.Version >= entry.Version {
			entry.Version = old.Version + 1
		}
	}
	if e = domain.ValidatePronunciationRule(entry); e != nil {
		return e
	}
	if entry.Replacement == "" {
		return domain.E("invalid_argument", "实际替换文字不能为空")
	}
	d.Versions = append(d.Versions, entry)
	next := []domain.PronunciationEntryRef{}
	for _, ref := range d.Current {
		if ref.TermID != entry.TermID {
			next = append(next, ref)
		}
	}
	d.Current = append(next, domain.PronunciationEntryRef{TermID: entry.TermID, Version: entry.Version})
	if _, e = domain.CurrentPronunciationRules(d); e != nil {
		return e
	}
	if row == nil {
		e = x.insert("pronunciationDictionary", domain.Row{"id": id, "document": asRow(d)})
	} else {
		e = x.update("pronunciationDictionary", row, domain.Row{"document": asRow(d)})
	}
	if e != nil {
		return e
	}
	return x.markProjectPronunciation()
}

func (x *commandTx) withdrawPronunciationEntry() error {
	r, e := payload(x.c, "dictionaryId", "termId")
	if e != nil {
		return e
	}
	row, d, e := x.pronunciationRow(domain.String(r, "dictionaryId"), false)
	if e != nil {
		return e
	}
	next := []domain.PronunciationEntryRef{}
	for _, ref := range d.Current {
		if ref.TermID != domain.String(r, "termId") {
			next = append(next, ref)
		}
	}
	if len(next) == len(d.Current) {
		return domain.E("not_found", "此词条已不在当前规则中")
	}
	d.Current = next
	if e = x.update("pronunciationDictionary", row, domain.Row{"document": asRow(d)}); e != nil {
		return e
	}
	return x.markProjectPronunciation()
}

func (x *commandTx) markSpeechPronunciation(d *domain.SpeechDocument) error {
	_, rules, e := PronunciationRules(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	for i := range d.Segments {
		line := &d.Segments[i]
		voice, ok := domain.SpeechVoice(*d, line.VoiceVersionID)
		if !ok {
			continue
		}
		preview, check := domain.CheckConfirmedSpeechReading(*line, voice, rules, line.Reading, 600)
		line.ReadingNeedsConfirmation = check != nil && (len(preview.Matches) > 0 || line.Reading != nil)
	}
	return nil
}

func (x *commandTx) importPronunciation(list []domain.Row, ids map[string]string) error {
	for _, raw := range list {
		row := fromAPI(asRow(remapArchive(raw, ids)))
		if _, e := decodePronunciation(row); e != nil {
			return e
		}
		if e := x.insert("pronunciationDictionary", domain.Row{"id": row["id"], "document": row["document"]}); e != nil {
			return e
		}
	}
	return nil
}
func (x *commandTx) markProjectPronunciation() error {
	rr, e := rows(x.ctx, x.tx, `SELECT to_jsonb(d) FROM speech_documents d WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 FOR UPDATE`, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	for _, row := range rr {
		d, e := decodeSpeech(row)
		if e != nil {
			return e
		}
		if e = x.markSpeechPronunciation(&d); e != nil {
			return e
		}
		if e = x.saveSpeechRow(row, d); e != nil {
			return e
		}
	}
	return nil
}

type pronunciationSelection struct {
	DocumentID    string `json:"documentId"`
	SegmentID     string `json:"segmentId"`
	PreviewDigest string `json:"previewDigest"`
}

func (x *commandTx) confirmPronunciation() error {
	r, e := payload(x.c, "dictionaryId", "selections")
	if e != nil {
		return e
	}
	dict, d, e := x.pronunciationRow(domain.String(r, "dictionaryId"), false)
	if e != nil {
		return e
	}
	rules, e := domain.CurrentPronunciationRules(d)
	if e != nil {
		return e
	}
	var selections []pronunciationSelection
	if e = strictValue(r["selections"], &selections); e != nil {
		return e
	}
	if len(selections) == 0 || len(selections) > 500 {
		return domain.E("invalid_argument", "请选择1至500个实际句段")
	}
	seen := map[string]bool{}
	docs := map[string]struct {
		row domain.Row
		doc domain.SpeechDocument
	}{}
	for _, selection := range selections {
		key := selection.DocumentID + ":" + selection.SegmentID
		if seen[key] {
			return domain.E("invalid_argument", "不能重复确认同一句段")
		}
		seen[key] = true
		item, ok := docs[selection.DocumentID]
		if !ok {
			item.row, item.doc, e = x.speechRow(selection.DocumentID)
			if e != nil {
				return e
			}
		}
		found := false
		for i := range item.doc.Segments {
			line := &item.doc.Segments[i]
			if line.ID != selection.SegmentID {
				continue
			}
			found = true
			if line.Locked {
				return domain.E("speech_segment_locked", "请先解锁本句再确认不同的送读输入")
			}
			voice, ok := domain.SpeechVoice(item.doc, line.VoiceVersionID)
			if !ok {
				return domain.E("invalid_argument", "本句尚未选择固定声线")
			}
			preview, e := domain.PreviewSpeechReading(*line, voice, rules, 600)
			if e != nil {
				return e
			}
			if !preview.Ready {
				return &domain.Error{Code: "pronunciation_blocked", Message: "命中规则尚未通过预检；所有选择均未提交", Details: preview.Diagnostics}
			}
			if preview.PreviewDigest != selection.PreviewDigest {
				return &domain.Error{Code: "pronunciation_preview_conflict", Message: "实际送读输入已变化；选择保留，请重新核对，未部分提交", Details: preview}
			}
			line.Reading = &domain.ConfirmedSpeechReading{ID: domain.ID(), DictionaryID: domain.String(dict, "id"), DictionaryRevision: int64(domain.Number(dict, "revision")), ConfirmedBy: x.p.UserID, ConfirmedAt: time.Now().UTC().Format(time.RFC3339Nano), Preview: preview}
			if x.film != nil && in(x.film.kind, "speech-reading-confirm", "story-speech-reading-confirm", "narration-reading-confirm") {
				line.Reading.ID = domain.FilmDerivedID(x.c.CommandID, x.film.kind, "reading/"+line.ID)
			}
			line.ReadingNeedsConfirmation = false
		}
		if !found {
			return domain.E("not_found", "原句段已删除，未匹配相似文字代替")
		}
		docs[selection.DocumentID] = item
	}
	for _, item := range docs {
		if e = x.saveSpeechRow(item.row, item.doc); e != nil {
			return e
		}
	}
	return nil
}
