package httpapi

import (
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func briefTypeSchema(t reflect.Type) domain.Row {
	switch t.Kind() {
	case reflect.Pointer:
		return domain.Row{"anyOf": []domain.Row{briefTypeSchema(t.Elem()), {"type": "null"}}}
	case reflect.String:
		return StringSchema()
	case reflect.Int, reflect.Int64:
		return intSchema()
	case reflect.Float64:
		return numberSchema()
	case reflect.Bool:
		return boolSchema()
	case reflect.Slice:
		return arr(briefTypeSchema(t.Elem()))
	case reflect.Struct:
		p := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			if tag[0] == "" || tag[0] == "-" {
				continue
			}
			p[tag[0]] = briefTypeSchema(f.Type)
			if len(tag) == 1 {
				required = append(required, tag[0])
			}
		}
		return obj(p, required...)
	default:
		return domain.Row{"type": "object", "additionalProperties": true}
	}
}
func briefDocumentSchema() domain.Row {
	v := briefTypeSchema(reflect.TypeOf(domain.BriefDocument{}))
	p := v["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["durationSeconds"] = domain.Row{"type": "integer", "minimum": 0, "maximum": 36000}
	return v
}
func briefCommandPayloadSchemas() map[string]domain.Row {
	id, str := UUIDSchema(), StringSchema()
	return map[string]domain.Row{
		"brief.updateDocument": obj(domain.Row{"id": id, "document": briefDocumentSchema(), "source": str}, "id", "document", "source"),
		"brief.change.propose": obj(domain.Row{"id": id, "briefId": id, "document": briefDocumentSchema(), "source": str}, "briefId", "document", "source"),
		"brief.change.decide":  obj(domain.Row{"id": id, "decisions": domain.Row{"type": "object", "minProperties": 1, "additionalProperties": domain.Row{"type": "string", "enum": []string{"accepted", "rejected"}}}}, "id", "decisions"),
		"brief.restore":        obj(domain.Row{"id": id, "revisionId": id, "source": str}, "id", "revisionId", "source"),
		"reference.bind":       obj(domain.Row{"id": id, "spec": briefTypeSchema(reflect.TypeOf(domain.ReferenceSpec{}))}, "spec"),
		"reference.update":     obj(domain.Row{"id": id, "spec": briefTypeSchema(reflect.TypeOf(domain.ReferenceSpec{}))}, "id", "spec"),
		"reference.confirm":    obj(domain.Row{"id": id, "decision": domain.Row{"type": "string", "enum": []string{"confirmed", "rejected"}}}, "id", "decision"),
		"reference.delete":     obj(domain.Row{"id": id}, "id"),
	}
}
func registerBriefOpenAPI(paths, schemas domain.Row) {
	schemas["BriefDocument"] = briefDocumentSchema()
	schemas["ReferenceSpec"] = briefTypeSchema(reflect.TypeOf(domain.ReferenceSpec{}))
	schemas["BriefInputSnapshot"] = briefTypeSchema(reflect.TypeOf(domain.BriefInputSnapshot{}))
	paths["/projects/{projectID}/brief-context"] = domain.Row{"get": domain.Row{"summary": "Read structured requirements, immutable revisions, binding evidence and current source diagnostics", "parameters": []domain.Row{{"name": "branchId", "in": "query", "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Authenticated branch Brief context", "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"brief": domain.Row{"type": "object"}, "document": ref("BriefDocument"), "input": ref("BriefInputSnapshot"), "bindings": arr(domain.Row{"type": "object"}), "revisions": arr(domain.Row{"type": "object"}), "changes": arr(domain.Row{"type": "object"})}, "brief", "document", "input", "bindings", "revisions", "changes")}}}}}}
}
