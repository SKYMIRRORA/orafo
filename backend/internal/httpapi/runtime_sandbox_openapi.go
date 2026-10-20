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
		"RuntimeSandboxSource":     harness.SandboxSource{},
		"RuntimeSandboxResource":   harness.SandboxResource{},
		"RuntimeSandboxInspection": harness.SandboxInspection{},
		"RuntimeSandboxReport":     sandbox.Report{},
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
	paths["/runtime/runs/{runID}/sandbox"] = domain.Row{"get": operation("Read original inspection and source-fenced verified report resources", "RuntimeSandboxResult", "runID")}
	resource := operation("Read verified original report bytes with source and project authority checks", "RuntimeSandboxResource", "runID", "slot")
	resource["responses"].(domain.Row)["200"] = domain.Row{"description": "Actual report JSON or contact-sheet PNG; private no-store, nosniff and sandbox CSP", "content": domain.Row{
		"application/json": domain.Row{"schema": ref("RuntimeSandboxReport")},
		"image/png":        domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}},
	}}
	paths["/runtime/runs/{runID}/sandbox/resources/{slot}"] = domain.Row{"get": resource}
}
