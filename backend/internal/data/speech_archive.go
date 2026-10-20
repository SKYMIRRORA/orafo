package data

import "orafo/internal/domain"

func validateSpeechArchive(v domain.Snapshot, kinds map[string]string) error {
	if len(v.PronunciationDictionaries) > 1 {
		return domain.E("invalid_archive", "单个方案不能导入多个当前发音词典")
	}
	for _, r := range v.PronunciationDictionaries {
		if _, e := decodePronunciation(fromAPI(r)); e != nil {
			return e
		}
	}
	for _, r := range v.SpeechDocuments {
		d, e := decodeSpeech(fromAPI(r))
		if e != nil {
			return e
		}
		if e = domain.ValidateSpeechDocument(d); e != nil {
			return e
		}
		entity := domain.String(r, "entityId")
		if kinds[entity] != "entity" {
			return domain.E("invalid_archive", "声音文档缺少对应声音对象")
		}
		audio := false
		for _, ent := range v.Entities {
			if ent["id"] == entity {
				audio = ent["type"] == "audio"
			}
		}
		if !audio {
			return domain.E("invalid_archive", "逐句配音需对应声音对象")
		}
		for _, s := range d.Segments {
			if s.SelectedTakeID == "" {
				continue
			}
			found := false
			for _, take := range v.Takes {
				if take["id"] == s.SelectedTakeID {
					found = take["entityId"] == entity
				}
			}
			if !found {
				return domain.E("invalid_archive", "句段采用版本不属于当前声音对象")
			}
		}
	}
	return nil
}
func unconfirmSpeechRow(r domain.Row) error {
	d, e := decodeSpeech(r)
	if e != nil {
		return e
	}
	for i := range d.Segments {
		if d.Segments[i].Reading != nil {
			d.Segments[i].ReadingNeedsConfirmation = true
		}
		if d.Segments[i].SelectedTakeID != "" {
			d.Segments[i].SelectionNeedsReview = true
		}
	}
	r["document"] = asRow(d)
	return nil
}
func (x *commandTx) importSpeechDocuments(list []domain.Row, ids map[string]string) error {
	for _, raw := range list {
		row := fromAPI(asRow(remapArchive(raw, ids)))
		if e := unconfirmSpeechRow(row); e != nil {
			return e
		}
		if e := x.insert("speechDocument", domain.Row{"id": row["id"], "entity_id": row["entity_id"], "document": row["document"]}); e != nil {
			return e
		}
	}
	return nil
}
