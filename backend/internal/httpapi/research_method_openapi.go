package httpapi

import (
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func researchTypeSchema(t reflect.Type) domain.Row {
	if t == reflect.TypeOf(domain.ResearchMethodSourceRefV1{}) {
		return ref("ResearchMethodSourceRefV1")
	}
	if t == reflect.TypeOf(domain.ResearchMethodSourceRangeV1{}) {
		return ref("ResearchMethodSourceRangeV1")
	}
	switch t.Kind() {
	case reflect.Pointer:
		return domain.Row{"anyOf": []domain.Row{researchTypeSchema(t.Elem()), {"type": "null"}}}
	case reflect.Slice:
		return arr(researchTypeSchema(t.Elem()))
	case reflect.Struct:
		p := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			if tag[0] == "" || tag[0] == "-" {
				continue
			}
			p[tag[0]] = researchTypeSchema(f.Type)
			if len(tag) == 1 {
				required = append(required, tag[0])
			}
		}
		return obj(p, required...)
	default:
		return briefTypeSchema(t)
	}
}
func registerResearchMethodSourcesOpenAPI(paths, schemas domain.Row) {
	sha := domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}
	schemas["ResearchMethodSourceRangeV1"] = domain.Row{"oneOf": []domain.Row{obj(domain.Row{"kind": domain.Row{"const": "full", "type": "string"}}, "kind"), obj(domain.Row{"kind": domain.Row{"const": "range", "type": "string"}, "start": domain.Row{"type": "integer", "minimum": 0}, "end": domain.Row{"type": "integer", "minimum": 1}, "sha256": sha}, "kind", "start", "end", "sha256")}}
	variants := []domain.Row{}
	for _, v := range []struct {
		kind, key string
		t         reflect.Type
	}{{"provided-text", "provided", reflect.TypeOf(domain.ResearchMethodProvidedTextV1{})}, {"script-revision", "script", reflect.TypeOf(domain.ResearchMethodScriptSourceV1{})}, {"text-asset", "asset", reflect.TypeOf(domain.ResearchMethodAssetSourceV1{})}} {
		variants = append(variants, obj(domain.Row{"sourceId": UUIDSchema(), "label": StringSchema(), "kind": domain.Row{"type": "string", "const": v.kind}, "selection": ref("ResearchMethodSourceRangeV1"), v.key: researchTypeSchema(v.t)}, "sourceId", "label", "kind", "selection", v.key))
	}
	schemas["ResearchMethodSourceRefV1"] = domain.Row{"oneOf": variants}
	for _, v := range []any{domain.ResearchMethodSourcePreviewRequestV1{}, domain.ResearchMethodSourcePreviewV1{}, domain.ResearchMethodOriginalPageRequestV1{}, domain.ResearchMethodOriginalPageV1{}} {
		t := reflect.TypeOf(v)
		schemas[t.Name()] = researchTypeSchema(t)
	}
	for _, v := range []struct{ path, input, output, summary string }{{"source-preview", "ResearchMethodSourcePreviewRequestV1", "ResearchMethodSourcePreviewV1", "Read exact author-selected text sources and their actual original-byte or saved-revision proof; no provider request and no business writes"}, {"source-original-page", "ResearchMethodOriginalPageRequestV1", "ResearchMethodOriginalPageV1", "Read original context by Unicode scalar pages; pre-admission original selector stays in POST body, never a URL or stored business row"}} {
		paths["/projects/{projectID}/research-methods/"+v.path] = domain.Row{"post": domain.Row{"summary": v.summary, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(v.input)}}}, "responses": domain.Row{"200": domain.Row{"description": "Current authenticated source text, private and no-store", "content": domain.Row{"application/json": domain.Row{"schema": ref(v.output)}}}}}}
	}
}
