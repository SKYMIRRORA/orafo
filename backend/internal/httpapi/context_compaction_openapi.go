package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerContextCompactionOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"ContextPolicyV1": harness.ContextPolicyV1{}, "ContextFenceV1": harness.ContextFenceV1{}, "ContextSnapshotPinV1": harness.ContextSnapshotPinV1{}, "ContextResourceRefV1": harness.ContextResourceRefV1{}, "ContextSnapshotV1": harness.ContextSnapshotV1{}, "ContextResourcePageV1": harness.ContextResourcePageV1{}} {
		schemas[name] = memoryTypeSchema(reflect.TypeOf(v))
	}
	p := schemas["ContextPolicyV1"].(domain.Row)["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["algorithm"] = domain.Row{"type": "string", "const": "context-extractive-v1"}
	for _, name := range []string{"RuntimeCreateRun", "RuntimeRun"} {
		properties := schemas[name].(domain.Row)["properties"].(domain.Row)
		properties["contextPolicy"] = ref("ContextPolicyV1")
		// Ordinary Runtime already accepts/returns an empty PromptDefinition.
		// Fix only this inline runtime profile, not published prompt schemas.
		promptProperties := properties["prompt"].(domain.Row)["properties"].(domain.Row)
		for _, collection := range []string{"bindings", "requiredCapabilities", "sections", "variables"} {
			promptProperties[collection] = nullable(promptProperties[collection].(domain.Row))
		}
	}
	schemas["ContextSnapshotV1"].(domain.Row)["properties"].(domain.Row)["state"] = domain.Row{"type": "string", "enum": []string{"published", "no_gain", "blocked", "payload_deleted"}}
	for _, resource := range []bool{false, true} {
		path, result := "/runtime/runs/{runID}/context-snapshots/{snapshotID}", "ContextSnapshotV1"
		parameters := []domain.Row{{"name": "runID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "snapshotID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
		if resource {
			path += "/resources/{resourceID}"
			result = "ContextResourcePageV1"
			parameters = append(parameters, domain.Row{"name": "resourceID", "in": "path", "required": true, "schema": UUIDSchema()}, domain.Row{"name": "cursor", "in": "query", "required": true, "schema": domain.Row{"type": "integer", "minimum": 0}})
		}
		paths[path] = domain.Row{"get": domain.Row{"summary": "Read the original actor-scoped context projection or original tool-result page; never recompile, retrieve fresh memory or dispatch a model", "parameters": parameters, "responses": domain.Row{"200": domain.Row{"description": "Fixed original record; provider-private protocol fields omitted from inspection", "content": domain.Row{"application/json": domain.Row{"schema": ref(result)}}}, "400": domain.Row{"description": "Invalid typed scope or cursor"}, "403": domain.Row{"description": "Current permission revoked"}, "404": domain.Row{"description": "No visible original record; does not authorize a replacement request"}, "409": domain.Row{"description": "Original source changed or was forgotten"}, "503": domain.Row{"description": "Temporary storage failure; preserve original identity"}}}}
	}
}
