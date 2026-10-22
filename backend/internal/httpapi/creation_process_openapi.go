package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"time"
)

func creationTypeSchema(t reflect.Type) domain.Row {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	schema := briefTypeSchema(t)
	switch t.Kind() {
	case reflect.Struct:
		properties, _ := schema["properties"].(domain.Row)
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "" {
				name = field.Name
			}
			if _, present := properties[name]; present && name != "-" {
				properties[name] = creationTypeSchema(field.Type)
			}
		}
	case reflect.Slice, reflect.Array:
		schema["items"] = creationTypeSchema(t.Elem())
	case reflect.Map:
		schema["additionalProperties"] = creationTypeSchema(t.Elem())
	}
	return schema
}

// Keep the live discovery contract with the routes. The generic CLI reads this
// document; public capability links never grant an authoring or Runtime action.
func registerCreationProcessOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{
		"CreationProcessPage":    data.CreationProcessPage{},
		"CreationVersion":        data.CreationVersion{},
		"CreationVersionDetail":  data.CreationVersionDetail{},
		"CreationComparison":     data.CreationComparison{},
		"CreationShare":          data.CreationShare{},
		"CreationPublicManifest": data.CreationPublicManifest{},
		"SaveCreationVersion":    data.SaveCreationVersion{},
		"PrepareCreationShare":   data.PrepareCreationShare{},
		"CreationShareAction":    data.CreationShareAction{},
	} {
		schemas[name] = creationTypeSchema(reflect.TypeOf(value))
	}
	query := func(name string, schema domain.Row, required bool) domain.Row {
		return domain.Row{"name": name, "in": "query", "required": required, "schema": schema}
	}
	jsonResponse := func(schema domain.Row) domain.Row {
		return domain.Row{"description": "Current permissions rechecked; private, no-store", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
	}
	operation := func(summary string, output domain.Row, input domain.Row, params ...domain.Row) domain.Row {
		op := domain.Row{"summary": summary, "responses": domain.Row{
			"200": jsonResponse(output), "400": domain.Row{"description": "Invalid scope or request"},
			"401": domain.Row{"description": "Authentication required"}, "403": domain.Row{"description": "Current permission or media use conditions refuse this action"},
			"404": domain.Row{"description": "Record, original or capability unavailable"}, "409": domain.Row{"description": "Stale basis or operation identity conflict; do not silently resubmit a new operation"},
		}}
		if len(params) > 0 {
			op["parameters"] = params
		}
		if input != nil {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		}
		return op
	}
	branch := query("branchId", UUIDSchema(), false)
	base := "/projects/{projectID}"
	paths[base+"/creation-process"] = domain.Row{"get": operation("Read author-scoped durable commands, Runs, events and attempts with a fixed coverage cursor; never execute a replay", ref("CreationProcessPage"), nil,
		branch, query("cursor", domain.Row{"type": "string", "maxLength": 4096}, false), query("limit", domain.Row{"type": "integer", "minimum": 1, "maximum": 100, "default": 50}, false), query("versionId", UUIDSchema(), false))}
	save := operation("Freeze a fresh project revision and durable receipts atomically; retry the original operationId", ref("CreationVersion"), ref("SaveCreationVersion"))
	save["responses"].(domain.Row)["201"] = jsonResponse(ref("CreationVersion"))
	paths[base+"/creation-versions"] = domain.Row{
		"get":  operation("List this author's immutable creation versions in the current project branch", obj(domain.Row{"items": arr(ref("CreationVersion"))}, "items"), nil, branch),
		"post": save,
	}
	versions := base + "/creation-versions/{versionID}"
	paths[versions] = domain.Row{"get": operation("Read fixed version metadata and allowlisted objects, media and receipts", ref("CreationVersionDetail"), nil)}
	paths[base+"/creation-versions/compare"] = domain.Row{"get": operation("Compare two fixed author-scoped versions without writing the project", ref("CreationComparison"), nil, query("left", UUIDSchema(), true), query("right", UUIDSchema(), true))}
	zipResponse := domain.Row{"description": "Real verified originals with manifest and fixed snapshot; unavailable originals fail before download", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	archive := operation("Download the fixed editable authoring graph and real original files; no chat, private tool payloads or automatic execution flags", domain.Row{}, nil)
	archive["responses"].(domain.Row)["200"] = zipResponse
	paths[versions+"/archive"] = domain.Row{"get": archive}
	copyInput := obj(domain.Row{"operationId": UUIDSchema(), "name": domain.Row{"type": "string", "minLength": 1, "maxLength": 120}}, "operationId", "name")
	copyOutput := creationTypeSchema(reflect.TypeOf(data.ImportResult{}))
	copyVersion := operation("Copy the frozen authoring graph into a new project with remapped identities; no Run, approval or resume dispatch", copyOutput, copyInput)
	copyResponses := copyVersion["responses"].(domain.Row)
	delete(copyResponses, "200")
	copyResponses["201"] = jsonResponse(copyOutput)
	paths[versions+"/copy"] = domain.Row{"post": copyVersion}
	shares := base + "/creation-shares"
	paths[shares] = domain.Row{"get": operation("List this author's prepared, published, expired and revoked shares", obj(domain.Row{"items": arr(ref("CreationShare"))}, "items"), nil, branch)}
	prepare := operation("Prepare an immutable public allowlist for explicit media and scope; enforce current public distribution conditions", ref("CreationShare"), ref("PrepareCreationShare"))
	prepare["responses"].(domain.Row)["201"] = jsonResponse(ref("CreationShare"))
	paths[shares+"/prepare"] = domain.Row{"post": prepare}
	paths[shares+"/{shareID}"] = domain.Row{"get": operation("Read the original prepared manifest for review; no publishing on read", ref("CreationShare"), nil)}
	publishInput := obj(domain.Row{"operationId": UUIDSchema(), "digest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}}, "operationId", "digest")
	paths[shares+"/{shareID}/publish"] = domain.Row{"post": operation("Publish only the reviewed digest after rechecking originals and declared permissions", ref("CreationShare"), publishInput)}
	paths[shares+"/{shareID}/revoke"] = domain.Row{"post": operation("Revoke the original share capability; downloaded offline copies cannot be recalled", ref("CreationShare"), ref("CreationShareAction"))}
	pack := operation("Download only the reviewed media and public process projection as a static offline package; recheck current conditions", domain.Row{}, nil)
	pack["responses"].(domain.Row)["200"] = zipResponse
	paths[shares+"/{shareID}/package"] = domain.Row{"get": pack}
	publicBase := "/creation-shares/{shareToken}"
	public := func(summary string, response domain.Row) domain.Row {
		op := operation(summary, domain.Row{}, nil)
		op["security"] = []domain.Row{}
		op["responses"].(domain.Row)["200"] = response
		return op
	}
	paths[publicBase] = domain.Row{"get": public("Open a fixed read-only share; expiry, revocation, current membership, originals and media use conditions remain enforced", domain.Row{"description": "Static escaped read-only page", "content": domain.Row{"text/html": domain.Row{"schema": domain.Row{"type": "string"}}}})}
	paths[publicBase+"/manifest"] = domain.Row{"get": public("Read the fixed public manifest; never exposes prompts, tool payloads or provider secrets", jsonResponse(ref("CreationPublicManifest")))}
	asset := public("Read only an explicitly selected and still-authorized original file, with verified hash and byte Range support", domain.Row{"description": "Verified selected media bytes", "content": domain.Row{"application/octet-stream": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}})
	asset["responses"].(domain.Row)["206"] = domain.Row{"description": "Verified partial content"}
	paths[publicBase+"/assets/{assetID}"] = domain.Row{"get": asset}
}
