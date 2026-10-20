package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func registerProjectRecipePayloads(m map[string]domain.Row) {
	m[domain.ProjectRecipeCommand] = obj(domain.Row{"plan": ref("ProjectRecipePlan")}, "plan")
}
func registerProjectRecipeOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{"ProjectRecipeIdentity": domain.ProjectRecipeIdentity{}, "ProjectRecipeOutputIDs": domain.ProjectRecipeOutputIDs{}, "ProjectRecipeRequest": domain.ProjectRecipeRequest{}, "ProjectRecipeScope": domain.ProjectRecipeScope{}, "ProjectRecipeSource": domain.ProjectRecipeSource{}, "ProjectRecipePlan": domain.ProjectRecipePlan{}, "ProjectRecipeDescriptor": domain.ProjectRecipeDescriptor{}, "ProjectRecipePreview": data.ProjectRecipePreview{}, "ProjectRecipeAcceptedReceipt": data.ProjectRecipeAcceptedReceipt{}, "ProjectRecipeRejectedReceipt": data.TextRevisionRejectedReceipt{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(value))
	}
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	for _, name := range []string{"ProjectRecipeIdentity", "ProjectRecipeRequest", "ProjectRecipeScope", "ProjectRecipeSource", "ProjectRecipePlan", "ProjectRecipeDescriptor", "ProjectRecipePreview"} {
		schema := schemas[name].(domain.Row)
		schema["additionalProperties"] = false
	}
	identity := schemas["ProjectRecipeIdentity"].(domain.Row)["properties"].(domain.Row)
	identity["id"] = constant("product-card")
	identity["version"] = domain.Row{"type": "integer", "const": 1}
	request := schemas["ProjectRecipeRequest"].(domain.Row)["properties"].(domain.Row)
	request["recipe"] = ref("ProjectRecipeIdentity")
	request["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	request["size"] = domain.Row{"type": "string", "enum": []string{"square", "portrait", "landscape"}}
	request["outputIds"] = ref("ProjectRecipeOutputIDs")
	request["title"] = domain.Row{"type": "string", "maxLength": 120}
	plan := schemas["ProjectRecipePlan"].(domain.Row)["properties"].(domain.Row)
	plan["kind"] = constant("project-recipe-plan")
	plan["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	plan["compilerVersion"] = constant(domain.ProjectRecipeCompiler)
	plan["request"] = ref("ProjectRecipeRequest")
	plan["scope"] = ref("ProjectRecipeScope")
	plan["source"] = ref("ProjectRecipeSource")
	preview := schemas["ProjectRecipePreview"].(domain.Row)["properties"].(domain.Row)
	preview["plan"] = ref("ProjectRecipePlan")
	for _, v := range CommandSchema()["oneOf"].([]domain.Row) {
		p := v["properties"].(domain.Row)
		if p["type"].(domain.Row)["const"] == domain.ProjectRecipeCommand {
			delete(p, "editLeases")
			schemas["ProjectRecipeSemanticCommand"] = v
		}
	}
	for _, name := range []string{"ProjectRecipeAcceptedReceipt", "ProjectRecipeRejectedReceipt"} {
		props := schemas[name].(domain.Row)["properties"].(domain.Row)
		props["kind"] = constant("project-recipe-command")
		props["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		props["request"] = ref("ProjectRecipeSemanticCommand")
		if name == "ProjectRecipeAcceptedReceipt" {
			props["state"] = constant("accepted")
			props["result"] = ref("CommandResult")
			props["undoneBy"] = nullable(UUIDSchema())
		} else {
			props["state"] = constant("rejected")
		}
	}
	schemas["ProjectRecipeRejectedError"] = obj(domain.Row{"code": constant("recipe_rejected"), "message": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}, "requestId": StringSchema(), "details": obj(domain.Row{"recipeAdmission": ref("ProjectRecipeRejectedReceipt")}, "recipeAdmission")}, "code", "message", "retryable", "requestId", "details")
	schemas["ProjectRecipeCatalog"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "items": arr(ref("ProjectRecipeDescriptor"))}, "schemaVersion", "items")
	operation := func(summary, body, response string) domain.Row {
		responses := domain.Row{"200": domain.Row{"description": "Fresh authorized read; no project mutation", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "500", "503"} {
			schema := ref("Error")
			if status == "409" {
				schema = domain.Row{"anyOf": []domain.Row{ref("Error"), ref("ProjectRecipeRejectedError")}}
			}
			responses[status] = domain.Row{"description": "Only exact original durable recipe_rejected ends an unknown intent; 404 never proves unsent", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
		}
		op := domain.Row{"summary": summary, "responses": responses}
		if body != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return op
	}
	paths["/project-recipes"] = domain.Row{"get": operation("Built-in immutable no-provider recipe catalog", "", "ProjectRecipeCatalog")}
	paths["/projects/{projectID}/recipes/preview"] = domain.Row{"post": operation("Compile the authorized original image into an editable fixed-size artboard; bytes reverified", "ProjectRecipeRequest", "ProjectRecipePreview")}
	receipt := operation("Read original complete semantic CommandLog or durable rejection; never reconstruct from current snapshot", "", "ProjectRecipeAcceptedReceipt")
	receipt["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/recipes/commands/{commandID}"] = domain.Row{"get": receipt}
}
