package harness

import (
	"orafo/internal/domain"
	"reflect"
	"strings"
)

// The stage chooses one fixed Go proposal DTO. Reflection visits only that
// closed tree: no arbitrary JSON values, interface fields or caller schemas.
func researchMethodProposalSchema(stage string) (domain.Row, error) {
	var value any
	var key string
	switch stage {
	case "claims":
		value = domain.ResearchMethodClaimsProposalV1{}
		key = "claims"
	case "outline":
		value = domain.ResearchMethodOutlineProposalV1{}
		key = "outline"
	case "section":
		value = domain.ResearchMethodSectionProposalV1{}
		key = "section"
	case "spoken-script", "shot-script":
		value = domain.ResearchMethodTranslationProposalV1{}
		key = "translation"
	default:
		return nil, invocationError("RESEARCH_MODEL_INVALID", "未支持的原提案类型")
	}
	body, e := researchProposalSchemaType(reflect.TypeOf(value), "")
	if e != nil {
		return nil, e
	}
	return domain.Row{"type": "object", "additionalProperties": false, "required": []string{"schemaVersion", "stage", key}, "properties": domain.Row{"schemaVersion": domain.Row{"type": "integer", "enum": []int{1}}, "stage": domain.Row{"type": "string", "enum": []string{stage}}, key: body}}, nil
}
func researchProposalSchemaType(t reflect.Type, key string) (domain.Row, error) {
	switch t.Kind() {
	case reflect.Struct:
		properties := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "" || name == "-" || field.PkgPath != "" {
				return nil, invocationError("RESEARCH_SCHEMA_INVALID", "提案类型含未声明字段")
			}
			schema, e := researchProposalSchemaType(field.Type, name)
			if e != nil {
				return nil, e
			}
			properties[name] = schema
			required = append(required, name)
		}
		return domain.Row{"type": "object", "additionalProperties": false, "properties": properties, "required": required}, nil
	case reflect.Slice:
		itemKey := key
		if strings.HasSuffix(key, "Ids") {
			itemKey = strings.TrimSuffix(key, "Ids") + "Id"
		}
		item, e := researchProposalSchemaType(t.Elem(), itemKey)
		if e != nil {
			return nil, e
		}
		max := 200
		if key == "paragraphs" || key == "notes" {
			max = 100
		}
		if key == "evidence" {
			max = 16
		}
		if key == "sections" {
			max = 24
		}
		if key == "mappings" {
			max = 5000
		}
		return domain.Row{"type": "array", "items": item, "maxItems": max}, nil
	case reflect.String:
		out := domain.Row{"type": "string", "maxLength": 32768}
		switch key {
		case "id", "sourceId", "claimId", "blockId", "sourceBlockId", "targetBlockId":
			out["pattern"] = "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
			out["description"] = "Use a canonical UUID; copy source/claim/block reference identities exactly from the supplied input. New paragraph/section/claim identities must be distinct."
		case "kind":
			out["enum"] = []string{"fact", "inference", "opinion"}
		case "relation":
			out["enum"] = []string{"supports", "contradicts", "context"}
		case "offsetUnit":
			out["enum"] = []string{"unicode_scalar"}
		case "quote":
			out["description"] = "Copy the exact complete substring for [start,end), measured in Unicode scalars. Never use UTF-16 positions. Do not correct original spelling or numbers."
		}
		return out, nil
	case reflect.Int, reflect.Int64:
		return domain.Row{"type": "integer", "minimum": 0}, nil
	default:
		return nil, invocationError("RESEARCH_SCHEMA_INVALID", "提案类型不能包含任意载荷或权限字段")
	}
}
func researchMethodToolSchemas(stage string) ([]any, error) {
	schema, e := researchMethodProposalSchema(stage)
	if e != nil {
		return nil, e
	}
	return []any{domain.Row{"type": "function", "function": domain.Row{"name": researchMethodTool, "description": "Return the one bounded research-writing candidate. No saved-document hashes, human approval, entity edits or publication authority may be supplied. Actual source quotes and references are checked by the server and remain proposals for the author.", "parameters": schema}}}, nil
}
