package data

import "orafo/internal/domain"

// Story record IDs and every original ScriptAnchor are immutable document-local
// evidence. Only the live character relation follows an archive/branch copy.
// Keeping the old anchor scope makes the receiving projection require review;
// a copy must not renew a completed payoff or claim a new original read.
func remapStoryStateSubjects(value any, ids map[string]string) any {
	if value == nil {
		return nil
	}
	out := domain.DecodeRow(value)
	knowledge, _ := out["knowledge"].([]any)
	for _, raw := range knowledge {
		row, ok := raw.(map[string]any)
		if !ok || row["subjectKind"] != "character" {
			continue
		}
		if replacement := ids[domain.String(row, "subjectId")]; replacement != "" {
			row["subjectId"] = replacement
		}
	}
	return out
}

func validateScriptArchive(v domain.Snapshot, kinds map[string]string) error {
	for _, r := range v.Scripts {
		d, e := decodeScript(fromAPI(r))
		if e != nil {
			return e
		}
		if e = domain.ValidateScript(d); e != nil {
			return e
		}
		for _, subject := range d.SubjectReferences {
			found := false
			for _, ent := range v.Entities {
				if ent["id"] == subject.EntityID && ent["type"] == subject.Kind {
					found = true
				}
			}
			if !found {
				return domain.E("invalid_archive", "原稿主体关联的真实对象或类型缺失")
			}
		}
		id := domain.String(r, "entityId")
		if kinds[id] != "entity" {
			return domain.E("invalid_archive", "结构化剧本的文稿对象缺失")
		}
		matched := false
		for _, ent := range v.Entities {
			if ent["id"] == id {
				matched = ent["type"] == "script" && ent["content"] == domain.ScriptText(d)
			}
		}
		if !matched {
			return domain.E("invalid_archive", "剧本正文投影与结构不一致，请同时保留对应文稿和结构修订")
		}
		var original domain.ScriptOriginal
		if e = strictValue(r["originalDocument"], &original); e != nil {
			return e
		}
		if original.SHA256 != domain.ScriptHash(original.Content) {
			return domain.E("invalid_archive", "剧本原件校验不符")
		}
		if src := original.Source; src != nil {
			body := []byte(original.Content)
			if src.BOM {
				body = append([]byte{0xef, 0xbb, 0xbf}, body...)
			}
			if src.Encoding != "UTF-8" || src.Size != int64(len(body)) || src.SHA256 != domain.ScriptHash(string(body)) || kinds[src.AssetID] != "asset" {
				return domain.E("invalid_archive", "文稿文件来源字节与原文不一致")
			}
			matched := false
			for _, a := range v.Assets {
				if a["id"] == src.AssetID {
					matched = a["name"] == src.Name && a["sha256"] == src.SHA256 && int64(domain.Number(a, "size")) == src.Size
				}
			}
			if !matched {
				return domain.E("invalid_archive", "文稿原文件Asset身份缺失或不匹配")
			}
		}
	}
	return nil
}

// Import/branch copies preserve evidence as history, never as approval by the
// receiving branch. Block IDs remain local document identities; entity/Take
// references are remapped through the common archive/branch map.
func unconfirmScriptRow(row domain.Row) error {
	d, e := decodeScript(row)
	if e != nil {
		return e
	}
	for i := range d.Confirmations {
		d.Confirmations[i].NeedsReview = true
	}
	row["document"] = asRow(d)
	return nil
}
func (x *commandTx) importScripts(list []domain.Row, ids map[string]string) error {
	for _, raw := range list {
		row := fromAPI(asRow(remapArchive(raw, ids)))
		if e := unconfirmScriptRow(row); e != nil {
			return e
		}
		if e := x.insert("scriptDocument", domain.Row{"id": row["id"], "revision": row["revision"], "entity_id": row["entity_id"], "document": row["document"], "original_document": row["original_document"]}); e != nil {
			return e
		}
	}
	return nil
}
