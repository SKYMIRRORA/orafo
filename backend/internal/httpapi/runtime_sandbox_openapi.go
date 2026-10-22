package httpapi

import (
	"reflect"

	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/sandbox"
)

func registerRuntimeSandboxOpenAPI(paths, schemas domain.Row) {
	b := runtimeCoreTypes{schemas}
	for name, value := range map[string]any{
		"RuntimeSandboxSource":       harness.SandboxSource{},
		"RuntimeSandboxResource":     harness.SandboxResource{},
		"RuntimeSandboxInspection":   harness.SandboxInspection{},
		"RuntimeSandboxReport":       sandbox.Report{},
		"RuntimeSandboxPythonReport": sandbox.PythonReport{},
	} {
		schemas[name] = b.object(reflect.TypeOf(value), false)
	}
	schemas["RuntimeSandboxInspectionRequest"] = obj(domain.Row{
		"id": UUIDSchema(), "sessionId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(),
		"assetIds": domain.Row{"type": "array", "minItems": 1, "maxItems": 16, "uniqueItems": true, "items": UUIDSchema()},
		"purpose":  domain.Row{"type": "string", "enum": []string{"technical-inspect"}},
	}, "id", "sessionId", "projectId", "branchId", "assetIds", "purpose")
	schemas["RuntimeSandboxCreated"] = obj(domain.Row{"run": ref("RuntimeRunRead"), "inspection": ref("RuntimeSandboxInspection")}, "run", "inspection")
	schemas["RuntimeSandboxResult"] = obj(domain.Row{
		"inspection": ref("RuntimeSandboxInspection"),
		"resources":  b.schema(reflect.TypeOf([]harness.SandboxResource{}), false),
	}, "inspection", "resources")
	schemas["RuntimeSandboxError"] = obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error")
	jsonContent := func(schema string) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": ref(schema)}}
	}
	operation := func(summary, output string, params ...string) domain.Row {
		op := domain.Row{
			"summary":     summary,
			"description": "Authenticated current-workspace operation. Project authoring authority, current branch, immutable asset digests and source generations are checked on admission, dispatch, publication and report reads. Cookie writes require X-CSRF-Token. Report resources do not create or adopt a Take and do not modify the timeline. Execution uses the fixed network-free media inspection profile; arbitrary code, image selection, host paths and credentials are not accepted. Run is the sole execution state machine; inspect or control the original Run after interrupted transport instead of creating a replacement.",
			"responses": domain.Row{
				"200": domain.Row{"description": "Current original operation projection", "content": jsonContent(output)},
				"400": domain.Row{"description": "Invalid request, unsupported media, too many inputs or excessive aggregate input size", "content": jsonContent("RuntimeSandboxError")},
				"401": domain.Row{"description": "Authentication required", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RuntimeSandboxError"), ref("Error")}}}}},
				"403": domain.Row{"description": "Authority, membership, token scope or CSRF rejected", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RuntimeSandboxError"), ref("Error")}}}}},
				"404": domain.Row{"description": "Original Run or report resource is absent or inaccessible", "content": jsonContent("RuntimeSandboxError")},
				"409": domain.Row{"description": "Original identity conflict, changed source, control pending, or superseded input scope; preserve original identity and inspect its result", "content": jsonContent("RuntimeSandboxError")},
			},
		}
		if len(params) > 0 {
			parameters := []domain.Row{}
			for _, name := range params {
				schema := UUIDSchema()
				if name == "slot" {
					schema = domain.Row{"type": "string", "enum": []string{"report", "contact-sheet"}}
				}
				parameters = append(parameters, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
			}
			op["parameters"] = parameters
		}
		return op
	}
	create := operation("Admit one durable fixed-profile media inspection using caller's original Run ID", "RuntimeSandboxCreated")
	delete(create["responses"].(domain.Row), "200")
	create["responses"].(domain.Row)["202"] = domain.Row{"description": "Original Run admitted or identical original admission replayed; result may still be queued or running", "content": jsonContent("RuntimeSandboxCreated")}
	create["responses"].(domain.Row)["503"] = domain.Row{"description": "SANDBOX_UNAVAILABLE; no host-process or runc fallback", "content": jsonContent("RuntimeSandboxError")}
	create["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{
		"schema":  ref("RuntimeSandboxInspectionRequest"),
		"example": domain.Row{"id": "11111111-1111-4111-8111-111111111111", "sessionId": "22222222-2222-4222-8222-222222222222", "projectId": "33333333-3333-4333-8333-333333333333", "branchId": "44444444-4444-4444-8444-444444444444", "assetIds": []string{"55555555-5555-4555-8555-555555555555"}, "purpose": "technical-inspect"},
	}}}
	paths["/runtime/sandbox/inspections"] = domain.Row{"post": create}
	outputSpec := obj(domain.Row{"slot": domain.Row{"type": "string", "enum": []string{"result-json", "result-text", "result-image"}}, "mediaType": domain.Row{"type": "string", "enum": []string{"application/json", "text/plain", "image/png"}}}, "slot", "mediaType")
	outputSpec["oneOf"] = []domain.Row{
		{"properties": domain.Row{"slot": domain.Row{"const": "result-json"}, "mediaType": domain.Row{"const": "application/json"}}},
		{"properties": domain.Row{"slot": domain.Row{"const": "result-text"}, "mediaType": domain.Row{"const": "text/plain"}}},
		{"properties": domain.Row{"slot": domain.Row{"const": "result-image"}, "mediaType": domain.Row{"const": "image/png"}}},
	}
	schemas["RuntimeSandboxPythonOutputSpec"] = outputSpec
	schemas["RuntimeSandboxPythonRequest"] = obj(domain.Row{
		"id": UUIDSchema(), "sessionId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(),
		"assetIds":  domain.Row{"type": "array", "minItems": 1, "maxItems": 16, "uniqueItems": true, "items": UUIDSchema()},
		"code":      domain.Row{"type": "string", "minLength": 1, "maxLength": 32768, "description": "Explicit user-submitted UTF-8 Python source, at most 32768 encoded bytes, not a shell command or model-generated permission. Source code is kept in the server admission record; only its SHA256 appears on the public Run."},
		"outputs":   domain.Row{"type": "array", "minItems": 1, "maxItems": 3, "uniqueItems": true, "items": ref("RuntimeSandboxPythonOutputSpec"), "description": "Unique fixed slots in this exact order. JSON/plain text/PNG are validated independently and each must contain 1..1048576 bytes. No arbitrary paths, executable files or automatic adoption."},
		"workspace": obj(domain.Row{"id": UUIDSchema(), "checkpointId": StringSchema(), "expectedRevision": domain.Row{"type": "integer", "minimum": 1}, "leaseEpoch": domain.Row{"type": "integer", "minimum": 1}, "ownerId": UUIDSchema()}, "id", "checkpointId", "expectedRevision", "leaseEpoch", "ownerId"),
	}, "id", "sessionId", "projectId", "branchId", "assetIds", "code", "outputs")
	python := operation("Admit one explicit frozen offline Python program under its original Run identity", "RuntimeSandboxCreated")
	python["description"] = "Authenticated explicit code admission using a separately configured python-offline-v1 data plane. No network, provider credentials, shell or dynamic packages. Program, media source generations, outputs and profile digest are frozen before the existing Run/outbox is committed. Does not grant any natural-language model an automatic code tool. Unknown outcomes only query the original operation; no fallback to the media profile or host execution. Report and declared outputs are private no-store Run resources and create no Take or adoption. Cookie writes require X-CSRF-Token."
	delete(python["responses"].(domain.Row), "200")
	python["responses"].(domain.Row)["202"] = domain.Row{"description": "Original Python Run admitted or exact request replayed; queued is acceptance only", "content": jsonContent("RuntimeSandboxCreated")}
	python["responses"].(domain.Row)["503"] = domain.Row{"description": "Independent Python client or profile digest unavailable; no execution or fallback", "content": jsonContent("RuntimeSandboxError")}
	python["requestBody"] = domain.Row{"required": true, "content": jsonContent("RuntimeSandboxPythonRequest")}
	paths["/runtime/sandbox/python-executions"] = domain.Row{"post": python}
	paths["/runtime/runs/{runID}/sandbox"] = domain.Row{"get": operation("Read original inspection and source-fenced verified report resources", "RuntimeSandboxResult", "runID")}
	paths["/runtime/runs/{runID}/sandbox"].(domain.Row)["get"].(domain.Row)["description"] = "Read the original media inspection or explicit Python Run. Same current project and source fences apply. A revoked source exposes only safe status and empty sources/resources; it never restores report or program payloads. Purpose selects the frozen contract."
	resource := operation("Read verified original report bytes with source and project authority checks", "RuntimeSandboxResource", "runID", "slot")
	resource["parameters"].([]domain.Row)[1]["schema"] = domain.Row{"type": "string", "enum": []string{"report", "contact-sheet", "result-json", "result-text", "result-image"}}
	resource["description"] = "Original source-fenced immutable bytes. A slot must belong to this Run purpose and original declared outputs. SHA256, size and MIME are rechecked. A revoked source returns 403 SANDBOX_SOURCE_REVOKED while the safe status endpoint remains readable. report and result downloads carry Content-Disposition attachment; nosniff, sandbox CSP and private no-store prevent active content. Existing media Runs cannot access Python slots."
	resource["responses"].(domain.Row)["200"] = domain.Row{"description": "Actual report JSON or contact-sheet PNG; private no-store, nosniff and sandbox CSP", "content": domain.Row{
		"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RuntimeSandboxReport"), ref("RuntimeSandboxPythonReport"), ref("RuntimeCoreJSONValue")}}},
		"image/png":        domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}},
		"text/plain":       domain.Row{"schema": domain.Row{"type": "string"}},
	}}
	paths["/runtime/runs/{runID}/sandbox/resources/{slot}"] = domain.Row{"get": resource}
	registerExecutionWorkbenchOpenAPI(paths, schemas)
}
