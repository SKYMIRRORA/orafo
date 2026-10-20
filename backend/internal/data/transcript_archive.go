package data

import "orafo/internal/domain"

func validateTranscriptArchive(v domain.Snapshot, kinds map[string]string) error {
	for _, row := range v.Transcripts {
		d, s, e := decodeTranscript(fromAPI(row))
		if e != nil {
			return e
		}
		if e = validateTranscript(d, s); e != nil {
			return e
		}
		if kinds[s.EntityID] != "entity" || kinds[s.TakeID] != "take" || kinds[s.AssetID] != "asset" {
			return domain.E("invalid_archive", "转录的原件对象、素材版本或文件缺失")
		}
		matched := false
		for _, take := range v.Takes {
			if take["id"] == s.TakeID && take["assetId"] == s.AssetID && take["entityId"] == s.EntityID {
				matched = true
			}
		}
		if !matched {
			return domain.E("invalid_archive", "转录源版本与原件身份不匹配")
		}
	}
	for _, caption := range v.Captions {
		anchor := asRow(caption["sourceAnchor"])
		if len(anchor) == 0 {
			continue
		}
		if kinds[domain.String(anchor, "transcriptId")] != "transcript" || kinds[domain.String(anchor, "usageId")] != "clip" {
			return domain.E("invalid_archive", "字幕转录锚点缺少转录或具体使用位置")
		}
	}
	return nil
}
func (x *commandTx) importTranscripts(list []domain.Row, ids map[string]string) error {
	for _, row := range list {
		mapped := asRow(remapArchive(row, ids))
		d, source, e := decodeTranscript(fromAPI(mapped))
		if e != nil {
			return e
		}
		for i := range d.Speakers {
			d.Speakers[i].Confirmed = false
			d.Speakers[i].ConfirmedBy = ""
		}
		source.EntityRevision = 1
		source.TakeRevision = 1
		original := mapped["originalDocument"]
		if original == nil {
			original = mapped["document"]
		}
		if e = x.insert("transcript", domain.Row{"id": mapped["id"], "source": asRow(source), "document": asRow(d), "original_document": original}); e != nil {
			return e
		}
	}
	return nil
}
