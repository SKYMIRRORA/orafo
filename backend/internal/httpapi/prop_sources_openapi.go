package httpapi

import "orafo/internal/domain"

func novelPropSourcesSchema() domain.Row {
	revision := domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	hash := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	proof := obj(domain.Row{"start": domain.Row{"type": "integer", "minimum": 0}, "end": revision, "quote": domain.Row{"type": "string", "minLength": 1, "maxLength": 1200}}, "start", "end", "quote")
	source := obj(domain.Row{
		"scope":      obj(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema(), "scriptId": UUIDSchema()}, "projectId", "branchId", "scriptId"),
		"sourceHash": hash, "chapterRevision": revision, "canonHash": hash,
		"canonEntityId":  domain.Row{"type": "string", "minLength": 1, "maxLength": 300},
		"evidence":       domain.Row{"type": "array", "minItems": 1, "items": proof},
		"basisRevisions": domain.Row{"type": "object", "maxProperties": 3, "propertyNames": domain.Row{"format": "uuid"}, "additionalProperties": revision},
	}, "scope", "sourceHash", "chapterRevision", "canonHash", "canonEntityId", "evidence")
	return domain.Row{"type": "array", "maxItems": 64, "items": source}
}
