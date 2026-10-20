package httpapi

import "orafo/internal/domain"

func pronunciationCommandPayloadSchemas() map[string]domain.Row {
	id := UUIDSchema()
	entry := obj(domain.Row{"termId": id, "match": StringSchema(), "note": StringSchema(), "language": StringSchema(), "adapter": domain.Row{"type": "string", "enum": []string{"plain_text_replacement"}}, "replacement": StringSchema()}, "termId", "match", "adapter", "replacement")
	return map[string]domain.Row{
		"pronunciation.entry.save":     obj(domain.Row{"dictionaryId": id, "entry": entry}, "dictionaryId", "entry"),
		"pronunciation.entry.withdraw": obj(domain.Row{"dictionaryId": id, "termId": id}, "dictionaryId", "termId"),
		"pronunciation.confirm":        obj(domain.Row{"dictionaryId": id, "selections": arr(obj(domain.Row{"documentId": id, "segmentId": id, "previewDigest": StringSchema()}, "documentId", "segmentId", "previewDigest"))}, "dictionaryId", "selections"),
	}
}
