package httpapi

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"time"
)

func characterTypeSchema(t reflect.Type) domain.Row {
	return characterTypeSchemaSeen(t, map[reflect.Type]bool{})
}
func characterTypeSchemaSeen(t reflect.Type, seen map[reflect.Type]bool) domain.Row {
	if seen[t] {
		return domain.Row{"type": "object", "additionalProperties": true}
	}
	seen[t] = true
	defer delete(seen, t)
	if t == reflect.TypeOf(json.RawMessage{}) {
		return domain.Row{"type": "object", "additionalProperties": true}
	}
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(characterTypeSchemaSeen(t.Elem(), seen))
	case reflect.Slice:
		return nullable(arr(characterTypeSchemaSeen(t.Elem(), seen)))
	case reflect.Map:
		return nullable(domain.Row{"type": "object", "additionalProperties": characterTypeSchemaSeen(t.Elem(), seen)})
	case reflect.Interface:
		return domain.Row{}
	case reflect.Struct:
		props := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			if tag[0] == "" || tag[0] == "-" {
				continue
			}
			props[tag[0]] = characterTypeSchemaSeen(f.Type, seen)
			if len(tag) == 1 {
				required = append(required, tag[0])
			}
		}
		return obj(props, required...)
	default:
		return briefTypeSchema(t)
	}
}
func registerCharacterMethodsOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{
		"CharacterMethodActionV1": domain.CharacterMethodActionV1{}, "CharacterMethodInputV1": domain.CharacterMethodInputV1{}, "CharacterMethodInitialPlanV1": domain.CharacterMethodInitialPlanV1{},
		"CharacterMethodInvocationRequestV1": harness.CharacterMethodInvocationRequestV1{}, "CharacterMethodCreateV1": harness.CreateCharacterMethodInvocationV1{}, "CharacterMethodPreviewV1": harness.CharacterMethodPreviewV1{}, "CharacterMethodAdmissionV1": harness.CharacterMethodAdmissionV1{}, "CharacterMethodViewV1": harness.CharacterMethodViewV1{},
		"CharacterMethodIdentityHTTPV1": CharacterMethodIdentityHTTPV1{}, "CharacterMethodIdentityReceiptV1": data.CharacterMethodIdentityReceiptV1{},
		"CharacterMethodMediaRequestV1": harness.CharacterMethodMediaRequestV1{}, "CharacterMethodMediaPreviewV1": harness.CharacterMethodMediaPreviewV1{}, "CharacterMethodMediaCreateV1": harness.CreateCharacterMethodMediaV1{}, "CharacterMethodMediaReceiptV1": harness.CharacterMethodMediaReceiptV1{},
		"CharacterMethodViewPlanV1": domain.CharacterMethodViewPlanV1{}, "CharacterMethodReviewV1": domain.CharacterMethodReviewV1{}, "CharacterMethodStageRequestV1": harness.CharacterMethodStageRequestV1{}, "CharacterMethodStageReceiptV1": harness.CharacterMethodStageReceiptV1{},
		"CharacterMethodControlV1": harness.CharacterMethodControlV1{}, "CharacterMethodControlReceiptV1": harness.CharacterMethodControlReceiptV1{},
		"CharacterMethodPackagePreviewHTTPV1": CharacterMethodPackagePreviewHTTPV1{}, "CharacterMethodPackagePreviewV1": data.CharacterMethodPackagePreviewV1{}, "CharacterMethodPackageHTTPV1": CharacterMethodPackageHTTPV1{}, "CharacterMethodPackageReceiptV1": data.CharacterMethodPackageReceiptV1{}, "CharacterMethodPublishedPackageV1": data.CharacterMethodPublishedPackageV1{}, "CharacterMethodReuseRequestV1": data.CharacterMethodReuseRequestV1{}, "CharacterMethodReuseResultV1": domain.Result{}, "CharacterMethodReuseReceiptV1": data.CharacterMethodReuseReceiptV1{},
	} {
		schemas[name] = characterTypeSchema(reflect.TypeOf(value))
	}
	// The actual tagged stage parser rejects mixed fields. Preserve that boundary
	// in generated clients instead of offering an unrestricted action bag.
	raw := schemas["CharacterMethodStageRequestV1"].(domain.Row)["properties"].(domain.Row)
	choices := []domain.Row{}
	for _, v := range []struct {
		kind   string
		fields []string
	}{{"direction.select", []string{"itemId", "generation", "imageSHA256"}}, {"view-plan.confirm", []string{"expectedPlanDigest"}}, {"view.review", []string{"itemId", "generation", "review"}}, {"image.redo", []string{"itemId", "generation", "redoNote"}}} {
		props := domain.Row{"action": ref("CharacterMethodActionV1"), "kind": domain.Row{"type": "string", "const": v.kind}, "reason": StringSchema()}
		required := []string{"action", "kind", "reason"}
		for _, key := range v.fields {
			props[key] = raw[key]
			required = append(required, key)
		}
		if v.kind == "view.review" {
			props["review"] = ref("CharacterMethodReviewV1")
		}
		choices = append(choices, obj(props, required...))
	}
	schemas["CharacterMethodStageRequestV1"] = domain.Row{"oneOf": choices}
	schemas["CharacterMethodControlV1"].(domain.Row)["properties"].(domain.Row)["kind"] = domain.Row{"type": "string", "enum": []string{"pause", "resume", "cancel"}}
	operation := func(body, response string, get bool) domain.Row {
		out := domain.Row{"summary": "Character package original scoped operation; unknown means GET original identity, never replacement generation", "responses": domain.Row{"200": domain.Row{"description": "Actual typed projection or durable receipt; receipt state must be checked", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}, "400": domain.Row{"description": "Invalid or conflicting exact input"}, "403": domain.Row{"description": "Current authority revoked or read only"}, "404": domain.Row{"description": "Original resource unreadable; absence is not proof of no previous effect"}, "503": domain.Row{"description": "Unavailable; retain original identifiers and clear stale sensitive views"}}}
		if body != "" {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		if get {
			out["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
		}
		return out
	}
	const base = "/projects/{projectID}/character-methods"
	const run = base + "/invocations/{invocationID}"
	for _, v := range []struct{ path, body, response string }{{base + "/preview", "CharacterMethodInvocationRequestV1", "CharacterMethodPreviewV1"}, {base + "/invocations", "CharacterMethodCreateV1", "CharacterMethodAdmissionV1"}, {run + "/identity", "CharacterMethodIdentityHTTPV1", "CharacterMethodIdentityReceiptV1"}, {run + "/media-preview", "CharacterMethodMediaRequestV1", "CharacterMethodMediaPreviewV1"}, {run + "/media", "CharacterMethodMediaCreateV1", "CharacterMethodMediaReceiptV1"}, {run + "/view-plan-preview", "CharacterMethodActionV1", "CharacterMethodViewPlanV1"}, {run + "/stage", "CharacterMethodStageRequestV1", "CharacterMethodStageReceiptV1"}, {run + "/control", "CharacterMethodControlV1", "CharacterMethodControlReceiptV1"}, {run + "/package-preview", "CharacterMethodPackagePreviewHTTPV1", "CharacterMethodPackagePreviewV1"}, {run + "/package", "CharacterMethodPackageHTTPV1", "CharacterMethodPackageReceiptV1"}, {base + "/packages/{packageID}/reuse", "CharacterMethodReuseRequestV1", "CharacterMethodReuseResultV1"}} {
		paths[v.path] = domain.Row{"post": operation(v.body, v.response, false)}
	}
	for _, v := range []struct{ path, response string }{{run, "CharacterMethodViewV1"}, {run + "/admission", "CharacterMethodAdmissionV1"}, {run + "/receipts/identity/{messageID}", "CharacterMethodIdentityReceiptV1"}, {run + "/receipts/media/{messageID}", "CharacterMethodMediaReceiptV1"}, {run + "/receipts/stage/{messageID}", "CharacterMethodStageReceiptV1"}, {run + "/receipts/control/{messageID}", "CharacterMethodControlReceiptV1"}, {run + "/receipts/package/{messageID}", "CharacterMethodPackageReceiptV1"}, {base + "/packages/{packageID}", "CharacterMethodPublishedPackageV1"}, {base + "/packages/{packageID}/reuse/{commandID}", "CharacterMethodReuseReceiptV1"}} {
		paths[v.path] = domain.Row{"get": operation("", v.response, true)}
	}
	paths[base+"/packages/{packageID}/file"] = domain.Row{"get": domain.Row{"summary": "Download actual SHA256/size verified fixed original ZIP with fresh project access", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original fixed ZIP bytes", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}}}}
}
