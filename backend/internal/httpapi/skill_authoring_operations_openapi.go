package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerSkillAuthoringOperationsOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"SkillAuthoringOperation": harness.SkillAuthoringOperation{}, "SkillAuthoringPreview": harness.SkillAuthoringPreview{}, "SkillAuthoringReceipt": harness.SkillAuthoringReceipt{}, "SkillAuthoringReceiptPage": harness.SkillAuthoringReceiptPage{}, "SkillAuthoringSourceView": harness.SkillAuthoringSourceView{}} {
		schemas[name] = methodTypeSchema(reflect.TypeOf(v))
	}
	operation := func(summary, request, response string) domain.Row {
		out := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Exact current-author typed request/hash and fixed-version result; never installs, enables or runs a method", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}}
		if request != "" {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(request)}}}
		}
		return out
	}
	paths["/runtime/skill-authoring/preview"] = domain.Row{"post": operation("Deterministically preview explicit fixed-ID new draft/published version, status CAS or currently authorized portable copy; no write or provider call", "SkillAuthoringOperation", "SkillAuthoringPreview")}
	paths["/runtime/skill-authoring/source"] = domain.Row{"get": operation("Read exact authorized original method definition and server-derived immutable hash with explicit source namespace and project", "", "SkillAuthoringSourceView")}
	parameters := []domain.Row{}
	for _, k := range []string{"projectId", "namespace", "sourceProjectId", "skillId", "version"} {
		parameters = append(parameters, domain.Row{"name": k, "in": "query", "required": k != "sourceProjectId", "schema": StringSchema()})
	}
	paths["/runtime/skill-authoring/source"].(domain.Row)["get"].(domain.Row)["parameters"] = parameters
	paths["/runtime/skill-authoring/operations"] = domain.Row{"post": operation("Persist one original authoring operation and its exact typed receipt atomically with original runtime_skill_versions; no automatic install or execution", "SkillAuthoringOperation", "SkillAuthoringReceipt"), "get": operation("Read the current author's original authoring receipt pages with source provenance; follow nextCursor", "", "SkillAuthoringReceiptPage")}
	paths["/runtime/skill-authoring/operations/{operationID}"] = domain.Row{"get": operation("GET-only original authoring request/hash/result; missing or unverifiable receipt never grants a replacement POST", "", "SkillAuthoringReceipt")}
	for _, path := range []string{"/runtime/skill-authoring/operations", "/runtime/skill-authoring/operations/{operationID}"} {
		get := paths[path].(domain.Row)["get"].(domain.Row)
		params := []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}}
		if path == "/runtime/skill-authoring/operations" {
			params = append(params, domain.Row{"name": "cursor", "in": "query", "required": false, "schema": UUIDSchema()})
		} else {
			params = append(params, domain.Row{"name": "operationID", "in": "path", "required": true, "schema": UUIDSchema()})
		}
		get["parameters"] = params
	}
}
