package httpapi

import (
	"orafo/internal/domain"
	"reflect"
	"sort"
)

func registerStoryMethodSourceOpenAPI(paths, schemas domain.Row) {
	constant := func(s string) domain.Row { return domain.Row{"type": "string", "const": s} }
	version := domain.Row{"type": "integer", "const": 1}
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	values := map[string]any{
		"StoryMethodSourceScopeV1":          domain.StoryMethodSourceScopeV1{},
		"StoryMethodSourcePreviewRequestV1": domain.StoryMethodSourcePreviewRequestV1{},
		"StoryMethodSourceCaptureRequestV1": domain.StoryMethodSourceCaptureRequestV1{},
		"StoryMethodSourceSnapshotV1":       domain.StoryMethodSourceSnapshotV1{},
		"StoryMethodSourcePreviewV1":        domain.StoryMethodSourcePreviewV1{},
		"StoryMethodSourceProjectionV1":     domain.StoryMethodSourceProjectionV1{},
	}
	for name, value := range values {
		schemas[name] = invocationTypeSchema(reflect.TypeOf(value), map[reflect.Type]bool{})
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	selection := []domain.Row{}
	for _, kind := range []string{"outline-script", "saved-script"} {
		p := domain.Row{"kind": constant(kind), "scriptDocumentId": UUIDSchema(), "scriptRevision": domain.Row{"type": "integer", "minimum": 1}}
		req := []string{"kind", "scriptDocumentId", "scriptRevision"}
		if kind == "outline-script" {
			p["originOutlineCommandId"] = UUIDSchema()
			req = append(req, "originOutlineCommandId")
		}
		selection = append(selection, obj(p, req...))
	}
	schemas["StoryMethodSourceSelectionV1"] = domain.Row{"oneOf": selection}
	for _, name := range []string{"StoryMethodSourcePreviewRequestV1", "StoryMethodSourceCaptureRequestV1", "StoryMethodSourceSnapshotV1", "StoryMethodSourcePreviewV1", "StoryMethodSourceProjectionV1"} {
		props(name)["schemaVersion"] = version
	}
	for _, name := range []string{"StoryMethodSourcePreviewRequestV1", "StoryMethodSourceCaptureRequestV1", "StoryMethodSourceSnapshotV1"} {
		props(name)["source"] = ref("StoryMethodSourceSelectionV1")
	}
	props("StoryMethodSourcePreviewRequestV1")["branchId"] = UUIDSchema()
	cap := props("StoryMethodSourceCaptureRequestV1")
	cap["sourceId"] = UUIDSchema()
	cap["branchId"] = UUIDSchema()
	cap["expectedSnapshotDigest"] = digest
	snapshot := props("StoryMethodSourceSnapshotV1")
	snapshot["kind"] = constant("story-method-source-snapshot")
	snapshot["identity"] = ref("FilmIdentityV1")
	for _, name := range []string{"StoryMethodSourcePreviewV1", "StoryMethodSourceProjectionV1"} {
		props(name)["snapshot"] = ref("StoryMethodSourceSnapshotV1")
		props(name)["snapshotDigest"] = digest
	}
	preview := props("StoryMethodSourcePreviewV1")
	preview["kind"] = constant("story-method-source-preview")
	preview["scope"] = ref("StoryMethodSourceScopeV1")
	preview["request"] = ref("StoryMethodSourcePreviewRequestV1")
	projection := props("StoryMethodSourceProjectionV1")
	projection["kind"] = constant("story-method-source-projection")
	projection["identity"] = ref("FilmIdentityV1")
	projection["sourceId"] = UUIDSchema()
	receipt := invocationTypeSchema(reflect.TypeOf(domain.StoryMethodSourceReceiptV1{}), map[reflect.Type]bool{})
	variants := []domain.Row{}
	for _, state := range []string{"accepted", "rejected", "not_found"} {
		p := domain.Row{}
		for k, v := range receipt["properties"].(domain.Row) {
			p[k] = v
		}
		p["schemaVersion"] = version
		p["kind"] = constant("story-method-source-receipt")
		p["state"] = constant(state)
		p["scope"] = ref("StoryMethodSourceScopeV1")
		p["sourceId"] = UUIDSchema()
		if state == "not_found" {
			for _, k := range []string{"request", "snapshot", "recordedAt"} {
				p[k] = domain.Row{"type": "null"}
			}
			for _, k := range []string{"canonicalRequest", "requestHash", "snapshotDigest"} {
				p[k] = constant("")
			}
			p["code"] = constant("STORY_METHOD_SOURCE_NOT_FOUND")
		} else {
			p["request"] = ref("StoryMethodSourceCaptureRequestV1")
			p["canonicalRequest"] = domain.Row{"type": "string", "minLength": 1}
			p["requestHash"] = digest
			p["recordedAt"] = domain.Row{"type": "string", "format": "date-time"}
			if state == "accepted" {
				p["snapshot"] = ref("StoryMethodSourceSnapshotV1")
				p["snapshotDigest"] = digest
				p["code"] = constant("STORY_METHOD_SOURCE_ACCEPTED")
			} else {
				p["snapshot"] = domain.Row{"type": "null"}
				p["snapshotDigest"] = constant("")
				p["code"] = domain.Row{"type": "string", "enum": []string{"story_method_source_changed", "story_method_source_invalid"}}
			}
		}
		keys := []string{}
		for k := range p {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		name := "StoryMethodSource" + map[string]string{"accepted": "Accepted", "rejected": "Rejected", "not_found": "NotFound"}[state] + "V1"
		schemas[name] = obj(p, keys...)
		variants = append(variants, ref(name))
	}
	schemas["StoryMethodSourceReceiptV1"] = domain.Row{"oneOf": variants}
	op := func(body, response, status string) domain.Row {
		rs := domain.Row{status: domain.Row{"description": "Original typed source fact; no execution or delivery approval", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}
		for _, code := range []string{"400", "401", "403", "404", "409", "500", "503"} {
			if _, ok := rs[code]; !ok {
				rs[code] = domain.Row{"description": "Ordinary error; not a durable rejection or proof that the original request did not arrive", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}
			}
		}
		o := domain.Row{"responses": rs, "parameters": []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}}}
		if body != "" {
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return o
	}
	paths["/api/v1/projects/{projectID}/story-method/source-preview"] = domain.Row{"post": op("StoryMethodSourcePreviewRequestV1", "StoryMethodSourcePreviewV1", "200")}
	create := op("StoryMethodSourceCaptureRequestV1", "StoryMethodSourceAcceptedV1", "201")
	create["responses"].(domain.Row)["409"] = domain.Row{"description": "Only the full matching rejected receipt establishes durable rejection; other conflicts remain ordinary errors", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{ref("StoryMethodSourceRejectedV1"), ref("Error")}}}}}
	paths["/api/v1/projects/{projectID}/story-method/sources"] = domain.Row{"post": create}
	for suffix, response := range map[string]string{"": "StoryMethodSourceReceiptV1", "/projection": "StoryMethodSourceProjectionV1"} {
		o := op("", response, "200")
		o["parameters"] = append(o["parameters"].([]domain.Row), domain.Row{"name": "sourceID", "in": "path", "required": true, "schema": UUIDSchema()}, domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()})
		paths["/api/v1/projects/{projectID}/story-method/sources/{sourceID}"+suffix] = domain.Row{"get": o}
	}
}
