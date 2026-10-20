package data

import "orafo/internal/domain"

func validatePaperEditArchive(v domain.Snapshot, kinds map[string]string) error {
	for _, raw := range v.PaperEdits {
		row := fromAPI(raw)
		var spec domain.PaperEditSpec
		var doc domain.TranscriptDocument
		var source domain.TranscriptSource
		if e := strictValue(row["specification"], &spec); e != nil {
			return e
		}
		if e := strictValue(row["transcript_document"], &doc); e != nil {
			return e
		}
		if e := strictValue(row["source"], &source); e != nil {
			return e
		}
		if kinds[domain.String(row, "transcript_id")] != "transcript" || kinds[source.EntityID] != "entity" || kinds[source.TakeID] != "take" || kinds[source.AssetID] != "asset" {
			return domain.E("invalid_archive", "纸剪提案缺少转录或固定来源")
		}
		if !in(domain.String(row, "state"), "draft", "applied") || domain.Number(row, "transcript_revision") < 1 {
			return domain.E("invalid_archive", "纸剪状态或版本无效")
		}
		if e := validateTranscript(doc, source); e != nil {
			return e
		}
		if _, e := BuildPaperEdit(doc, source, spec, nil); e != nil {
			return e
		}
		matched := false
		for _, tr := range v.Transcripts {
			if tr["id"] == row["transcript_id"] {
				_, actual, e := decodeTranscript(fromAPI(tr))
				if e != nil {
					return e
				}
				matched = actual.TakeID == source.TakeID && actual.AssetID == source.AssetID && actual.EntityID == source.EntityID && actual.SHA256 == source.SHA256
			}
		}
		if !matched {
			return domain.E("invalid_archive", "纸剪固定来源与转录来源不一致")
		}
	}
	return nil
}
func (x *commandTx) importPaperEdits(list []domain.Row, ids map[string]string) error {
	for _, raw := range list {
		r := fromAPI(asRow(remapArchive(raw, ids)))
		// Imported transcript starts at revision 1; source approval does not carry
		// authority into the receiving workspace. Applied plans stay historical.
		if r["state"] == "draft" {
			tr, e := x.load("transcript", domain.String(r, "transcript_id"), false)
			if e != nil {
				return e
			}
			r["transcript_revision"] = tr["revision"]
			r["transcript_document"] = tr["document"]
			r["source"] = tr["source"]
		}
		data := domain.Row{}
		for _, key := range []string{"id", "transcript_id", "transcript_revision", "source", "transcript_document", "specification", "state", "applied_command_id", "applied_plan"} {
			data[key] = r[key]
		}
		if e := x.insert("paperEdit", data); e != nil {
			return e
		}
	}
	return nil
}
