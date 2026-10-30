package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerChangeSetOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{"ChangeSetRequestV1": domain.ChangeSetRequestV1{}, "ChangeSetScopeV1": domain.ChangeSetScopeV1{}, "ChangeSetRefV1": domain.ChangeSetRefV1{}, "ChangeSetEditV1": domain.ChangeSetEditV1{}, "ChangeSetImpactV1": domain.ChangeSetImpactV1{}, "ChangeSetMediaV1": domain.ChangeSetMediaV1{}, "ChangeSetPlanV1": domain.ChangeSetPlanV1{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(value))
	}
	props := schemas["ChangeSetRequestV1"].(domain.Row)["properties"].(domain.Row)
	props["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props["kind"] = domain.Row{"type": "string", "const": domain.ChangeSetUsageReplaceV1}
	props["evidence"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 1000}
	ref := func(name string) domain.Row { return domain.Row{"$ref": "#/components/schemas/" + name} }
	paths["/projects/{projectID}/change-sets/preview"] = domain.Row{"post": domain.Row{"summary": "Read-only typed one-usage ChangeSet proposal with complete original read/write/protect scope; no command or provider dispatch", "parameters": []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}}, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("ChangeSetRequestV1")}}}, "responses": domain.Row{"200": domain.Row{"description": "Original-resource proposal; apply through original clip.replaceTake command and edit lease", "content": domain.Row{"application/json": domain.Row{"schema": ref("ChangeSetPlanV1")}}}}}}
}
