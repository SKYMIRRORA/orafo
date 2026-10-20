package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"time"
)

func memoryTypeSchema(t reflect.Type) domain.Row {
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(memoryTypeSchema(t.Elem()))
	case reflect.Slice:
		return arr(memoryTypeSchema(t.Elem()))
	case reflect.Map:
		return domain.Row{"type": "object", "additionalProperties": memoryTypeSchema(t.Elem())}
	case reflect.Struct:
		p := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tags := strings.Split(f.Tag.Get("json"), ",")
			if tags[0] == "" || tags[0] == "-" {
				continue
			}
			p[tags[0]] = memoryTypeSchema(f.Type)
			if len(tags) == 1 {
				required = append(required, tags[0])
			}
		}
		return obj(p, required...)
	default:
		return briefTypeSchema(t)
	}
}
func registerMemoryRetrievalOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"MemoryEntry": harness.MemoryEntry{}, "MemoryContextV1": harness.MemoryContextV1{}, "MemoryStoryScopeV1": harness.MemoryStoryScopeV1{}, "MemoryStoryPointV1": harness.MemoryStoryPointV1{}, "MemorySourcePinV1": harness.MemorySourcePinV1{}, "MemorySourceRequestV1": harness.MemorySourceRequestV1{}, "MemorySourceResolutionV1": harness.MemorySourceResolutionV1{}, "MemoryContextUpdateV1": harness.MemoryContextUpdateV1{}, "MemoryRetrievalRequestV1": harness.MemoryRetrievalRequestV1{}, "MemoryRetrievalScopeV1": harness.MemoryRetrievalScopeV1{}, "MemoryRetrievalPinV1": harness.MemoryRetrievalPinV1{}, "MemoryDecisionV1": harness.MemoryDecisionV1{}, "MemoryRetrievalV1": harness.MemoryRetrievalV1{}, "MemoryPromptRender": harness.PromptRender{}} {
		schemas[name] = memoryTypeSchema(reflect.TypeOf(v))
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	props("MemoryContextV1")["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props("MemoryContextV1")["role"] = domain.Row{"type": "string", "enum": []string{"preference", "lesson", "reference", "fact-index", "hard-constraint", "rejected-direction"}}
	props("MemoryContextV1")["sourcePins"] = arr(ref("MemorySourcePinV1"))
	props("MemoryContextV1")["storyScope"] = nullable(ref("MemoryStoryScopeV1"))
	props("MemoryEntry")["context"] = ref("MemoryContextV1")
	props("MemoryRetrievalRequestV1")["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props("MemoryRetrievalRequestV1")["storyPoint"] = nullable(ref("MemoryStoryPointV1"))
	props("MemoryRetrievalRequestV1")["runId"] = domain.Row{"type": "string", "const": ""}
	props("MemoryRetrievalRequestV1")["step"] = domain.Row{"type": "integer", "const": 0}
	// Internal records retain Run and step; only the public POST is manual.
	internalRequest := memoryTypeSchema(reflect.TypeOf(harness.MemoryRetrievalRequestV1{}))
	schemas["MemoryRecordedRequestV1"] = internalRequest
	rp := props("MemoryRetrievalV1")
	rp["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	rp["kind"] = domain.Row{"type": "string", "const": "memory-retrieval"}
	rp["state"] = domain.Row{"type": "string", "enum": []string{"ready", "blocked", "payload_deleted"}}
	rp["request"] = nullable(ref("MemoryRecordedRequestV1"))
	rp["selected"] = arr(ref("MemoryEntry"))
	rp["decisions"] = arr(ref("MemoryDecisionV1"))
	rp["scope"] = ref("MemoryRetrievalScopeV1")
	props("MemoryContextUpdateV1")["context"] = nullable(ref("MemoryContextV1"))
	props("MemorySourceRequestV1")["pin"] = ref("MemorySourcePinV1")
	props("MemorySourceResolutionV1")["pin"] = ref("MemorySourcePinV1")
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	props("MemoryRetrievalPinV1")["digest"] = digest
	props("MemoryRetrievalPinV1")["id"] = UUIDSchema()
	props("MemorySourcePinV1")["kind"] = domain.Row{"type": "string", "enum": []string{"entity-detail-field", "brief-fact", "brief-constraint", "rejected-reference"}}
	props("MemoryPromptRender")["memoryRetrieval"] = ref("MemoryRetrievalPinV1")
	props("MemoryPromptRender")["memoryHistoryRetrievals"] = arr(ref("MemoryRetrievalPinV1"))

	op := func(summary, body, result string) domain.Row {
		v := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Author-scoped complete record", "content": domain.Row{"application/json": domain.Row{"schema": ref(result)}}}, "400": domain.Row{"description": "Strict typed input rejected"}, "403": domain.Row{"description": "Current permission revoked"}, "404": domain.Row{"description": "No visible record"}, "409": domain.Row{"description": "Original identity or source changed"}, "503": domain.Row{"description": "Temporary read unavailable; preserve original identity"}}}
		if body != "" {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return v
	}
	paths["/runtime/memory-retrievals"] = domain.Row{"post": op("Persist explainable branch/object/explicit scene retrieval; no provider call", "MemoryRetrievalRequestV1", "MemoryRetrievalV1")}
	get := op("Read original retrieval; forgotten content stays deleted", "", "MemoryRetrievalV1")
	get["parameters"] = []domain.Row{{"name": "retrievalID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/runtime/memory-retrievals/{retrievalID}"] = domain.Row{"get": get}
	patch := op("Explicitly change a memory scope with revision CAS; confirmation is never implied", "MemoryContextUpdateV1", "MemoryEntry")
	patch["parameters"] = []domain.Row{{"name": "memoryID", "in": "path", "required": true, "schema": UUIDSchema()}}
	paths["/runtime/memories/{memoryID}/context"] = domain.Row{"patch": patch}
	paths["/runtime/memory-sources/resolve"] = domain.Row{"post": op("Resolve actual confirmed domain source and hash; no new fact", "MemorySourceRequestV1", "MemorySourceResolutionV1")}
}
