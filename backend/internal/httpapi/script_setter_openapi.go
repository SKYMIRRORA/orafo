package httpapi

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

// Setter writes intentionally reject absent required fields, null collections,
// duplicate JSON keys and unknown fields. Keep this schema stricter than the
// legacy reflection contracts whose routes historically applied defaults.
func setterWireSchema(t reflect.Type, schemas domain.Row) domain.Row {
	if t == reflect.TypeOf(json.RawMessage{}) {
		return ref("RuntimeCoreJSONValue")
	}
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	if t.Kind() == reflect.Pointer {
		return setterWireSchema(t.Elem(), schemas)
	}
	if t.Kind() == reflect.Struct {
		name := "ScriptSetterV2" + t.Name()
		if t.Name() != "" {
			if schemas[name] != nil {
				return ref(name)
			}
			schemas[name] = domain.Row{}
		}
		properties := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" {
				continue
			}
			if f.Anonymous {
				embedded := setterWireSchema(f.Type, schemas)
				if r, ok := embedded["$ref"].(string); ok {
					embedded = schemas[strings.TrimPrefix(r, "#/components/schemas/")].(domain.Row)
				}
				for k, v := range embedded["properties"].(domain.Row) {
					properties[k] = v
				}
				required = append(required, embedded["required"].([]string)...)
				continue
			}
			tags := strings.Split(f.Tag.Get("json"), ",")
			key := tags[0]
			if key == "-" {
				continue
			}
			if key == "" {
				key = f.Name
			}
			properties[key] = setterWireSchema(f.Type, schemas)
			if !strings.Contains(f.Tag.Get("json"), "omitempty") {
				required = append(required, key)
			}
		}
		out := obj(properties, required...)
		if t.Name() != "" {
			schemas[name] = out
			return ref(name)
		}
		return out
	}
	if t.Kind() == reflect.Slice {
		return arr(setterWireSchema(t.Elem(), schemas))
	}
	if t.Kind() == reflect.String {
		return StringSchema()
	}
	if t.Kind() == reflect.Int || t.Kind() == reflect.Int64 {
		return domain.Row{"type": "integer", "minimum": 0, "maximum": 9007199254740991}
	}
	if t.Kind() == reflect.Bool {
		return boolSchema()
	}
	panic("unsupported setter wire type: " + t.String())
}
func registerScriptSetterOpenAPI(paths, schemas domain.Row) {
	schema := func(v any) domain.Row { return setterWireSchema(reflect.TypeOf(v), schemas) }
	selection := schema(harness.ScriptCreativeSelectionV2{})
	_ = selection
	body := schemas["ScriptSetterV2ScriptCreativeSelectionV2"].(domain.Row)
	props := body["properties"].(domain.Row)
	props["schemaVersion"] = domain.Row{"type": "integer", "const": 2}
	props["catalogVersion"] = domain.Row{"type": "string", "const": harness.ScriptSetterCatalogVersion}
	props["plannedEpisodes"] = domain.Row{"type": "integer", "minimum": 1, "maximum": 20}
	body["description"] = "Versioned multitag author intent. Drafts preserve incomplete semantic combinations and original array order. Preview/formal save validate object binding, primary/support intent, scoped worlds, style dimensions and distinct structural axes. outputScope is scene only; plannedEpisodes never expands calls. Unknown IDs/versions, duplicate tags, oversized fields and unknown JSON keys are rejected."
	schemas["ScriptSetterV2SetterOutputScope"].(domain.Row)["properties"].(domain.Row)["kind"] = domain.Row{"type": "string", "const": "scene"}
	preview := schema(harness.SetterPreviewRequest{})
	save := schema(harness.SetterSaveRequest{})
	brief := schema(harness.ScriptCreativeBrief{})
	catalog := schema(harness.SetterCatalog{})
	compiled := schema(harness.SetterCompiled{})
	applyRequest := schema(data.ScriptSetterApplyRequest{})
	application := obj(domain.Row{"commandId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "scriptEntityId": UUIDSchema(), "actorId": UUIDSchema(), "runId": UUIDSchema(), "briefRef": schema(data.ScriptSetterBriefRef{}), "result": ref("CommandResult")}, "commandId", "projectId", "branchId", "scriptEntityId", "actorId", "runId", "briefRef", "result")
	schemas["ScriptSetterV2Application"] = application
	saveBody := schemas["ScriptSetterV2SetterSaveRequest"].(domain.Row)
	saveBody["description"] = "Stable commandId and scope. Formal brief saves require previewDigest covering the exact normalized selection, compiler and source pins. Drafts require authorityId/dataEpoch and prohibit previewDigest. Same-ID recovery returns the immutable original receipt before checking current source; different body/scope is rejected. expectedRevision zero is initial creation."
	operation := func(summary string, response domain.Row, request domain.Row) domain.Row {
		responses := domain.Row{"200": domain.Row{"description": "Current scoped result; no provider call.", "content": domain.Row{"application/json": domain.Row{"schema": response}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "503"} {
			responses[status] = domain.Row{"description": "Typed invalid input, authority, original identity, revision, source or dependency failure.", "content": domain.Row{"application/json": domain.Row{"schema": ref("RuntimeCoreError")}}}
		}
		out := domain.Row{"summary": summary, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "responses": responses}
		if request != nil {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": request}}}
			out["x-orafo-request-body-max-bytes"] = 65536
		}
		return out
	}
	base := "/runtime/script-setter/v2"
	paths[base+"/apply"] = domain.Row{"post": operation("Apply only the original successful scene text result under one original domain command transaction; current brief/source CAS, plain text scope and exact original Attempt are mandatory", obj(domain.Row{"application": ref("ScriptSetterV2Application")}, "application"), applyRequest)}
	paths[base+"/catalog"] = domain.Row{"get": operation("Read versioned deterministic script-setting vocabulary; no metrics or execution", catalog, nil)}
	paths[base+"/preview"] = domain.Row{"post": operation("Validate and compile exact scene intent against real current script/character sources without model calls", compiled, preview)}
	parameter := func(name string, required bool) domain.Row {
		return domain.Row{"name": name, "in": "query", "required": required, "schema": StringSchema()}
	}
	for _, kind := range []string{"brief", "draft"} {
		response := obj(domain.Row{kind: nullable(brief)}, kind)
		get := operation("Read current scoped "+kind+"; private drafts use a separate actor/authority namespace", response, nil)
		parameters := []domain.Row{parameter("projectId", true), parameter("branchId", true), parameter("scriptEntityId", true)}
		if kind == "draft" {
			parameters = append(parameters, parameter("authorityId", true), parameter("dataEpoch", true))
		}
		get["parameters"] = parameters
		verb := "post"
		if kind == "draft" {
			verb = "put"
		}
		paths[base+"/"+kind] = domain.Row{"get": get, verb: operation("Save an immutable "+kind+" revision under original command/CAS; never approve or execute generation", response, save)}
	}
	get := operation("Recover only the original setter save/application receipt by commandId/kind/scope", domain.Row{"oneOf": []domain.Row{obj(domain.Row{"brief": brief}, "brief"), obj(domain.Row{"draft": brief}, "draft"), obj(domain.Row{"application": ref("ScriptSetterV2Application")}, "application")}}, nil)
	get["parameters"] = []domain.Row{domain.Row{"name": "commandID", "in": "path", "required": true, "schema": UUIDSchema()}, parameter("kind", true), parameter("projectId", true), parameter("branchId", true), parameter("scriptEntityId", true), parameter("authorityId", false), parameter("dataEpoch", false)}
	paths[base+"/operations/{commandID}"] = domain.Row{"get": get}
	runSelection := schema(harness.ScriptSetterRunSelection{})
	runBinding := schema(harness.ScriptSetterRunBinding{})
	schemas["ScriptSetterV2ScriptSetterRunSelection"].(domain.Row)["properties"].(domain.Row)["schemaVersion"] = domain.Row{"type": "integer", "const": 2}
	for _, name := range []string{"RuntimeRun", "RuntimeRunRead"} {
		if body, ok := schemas[name].(domain.Row); ok {
			body["properties"].(domain.Row)["scriptSetter"] = nullable(runBinding)
		}
	}
	if request, ok := schemas["RuntimeCreateRun"].(domain.Row); ok {
		request["properties"].(domain.Row)["scriptSetter"] = runSelection
		rules, _ := request["allOf"].([]domain.Row)
		request["allOf"] = append(rules, domain.Row{"if": domain.Row{"required": []string{"scriptSetter"}}, "then": domain.Row{"required": []string{"id", "targetObjectId", "modality", "mode", "budget"}, "properties": domain.Row{"modality": domain.Row{"const": "text"}, "mode": domain.Row{"const": "delegate"}, "budget": domain.Row{"required": []string{"maxSteps"}, "properties": domain.Row{"maxSteps": domain.Row{"const": 1}, "maxImages": domain.Row{"const": 0}, "maxAudio": domain.Row{"const": 0}, "maxVideos": domain.Row{"const": 0}, "maxOutputTokens": domain.Row{"type": "integer", "minimum": 1, "maximum": 12000}, "maxDurationSeconds": domain.Row{"type": "integer", "minimum": 1, "maximum": 300}}}}}})
		request["description"] = "Ordinary Runtime input. Optional scriptSetter v2 selects a current exact brief for one scene-only text call; server rebuilds the original JSON reply/document/issues goal from real source, freezes the submitted brief on Run, compiles the actual Attempt wire and rechecks brief/source/authority after Meter waits. Same original Run identity is retained. No professional adoption or media permission is added."
	}
}
