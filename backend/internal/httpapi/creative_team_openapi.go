package httpapi

import (
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"strings"
)

func registerCreativeTeamOpenAPI(paths, schemas domain.Row) {
	const prefix = "CreativeTeam"
	for _, s := range []struct {
		name  string
		value any
	}{
		{"Catalog", creativeteam.CatalogSnapshot{}}, {"Documents", creativeteam.DocumentView{}},
		{"SaveInput", creativeteam.SaveInput{}}, {"ActionInput", creativeteam.ActionInput{}},
		{"PreviewInput", creativeteam.PreviewInput{}}, {"Preview", creativeteam.Preview{}},
		{"CommandReceipt", creativeteam.CommandReceipt{}}, {"TraceList", creativeteam.TraceList{}},
		{"TraceDetail", creativeteam.TraceDetail{}}, {"Comparison", creativeteam.ConfigurationComparison{}},
		{"EvaluationRequest", creativeteam.EvaluationRequest{}}, {"EvaluationReceipt", creativeteam.EvaluationReceipt{}},
		{"Evaluations", creativeteam.EvaluationList{}},
	} {
		shape := rwfResponse(schemas, s.value)
		if reference, ok := shape["$ref"].(string); ok {
			shape = schemas[strings.TrimPrefix(reference, "#/components/schemas/")].(domain.Row)
		}
		schemas[prefix+s.name] = shape
	}
	// These JSON fields have concrete domain contracts, not opaque byte strings.
	for _, n := range []string{"SaveInput", "PreviewInput"} {
		schemas[prefix+n].(domain.Row)["properties"].(domain.Row)["document"] = domain.Row{"oneOf": []domain.Row{rwfResponse(schemas, creativeteam.Definition{}), rwfResponse(schemas, creativeteam.Recipe{})}}
	}
	conversationPolicy := rwfResponse(schemas, creativeteam.ConversationPolicy{})
	if reference, ok := conversationPolicy["$ref"].(string); ok {
		conversationPolicy = schemas[strings.TrimPrefix(reference, "#/components/schemas/")].(domain.Row)
	}
	policyProps := conversationPolicy["properties"].(domain.Row)
	policyProps["toolIds"] = domain.Row{"type": "array", "maxItems": 9, "uniqueItems": true, "items": domain.Row{"type": "string", "enum": creativeteam.AllowedMemberConversationTools()}}
	policyProps["maxSteps"] = rwfInt(1, 6)
	q := func(name string, required bool, schema domain.Row) domain.Row {
		return domain.Row{"name": name, "in": "query", "required": required, "schema": schema}
	}
	paging := []domain.Row{q("projectId", true, UUIDSchema()), q("branchId", true, UUIDSchema()), q("limit", false, rwfInt(1, 50)), q("cursor", false, StringSchema())}
	op := func(method, path, summary, input, output string, parameters []domain.Row) {
		parameters = append([]domain.Row{}, parameters...)
		for _, name := range []string{"kind", "key", "commandID", "taskId", "generation"} {
			if !strings.Contains(path, "{"+name+"}") {
				continue
			}
			schema := StringSchema()
			if name == "commandID" || name == "taskId" {
				schema = UUIDSchema()
			}
			if name == "generation" {
				schema = rwfInt(1, 9007199254740991)
			}
			if name == "kind" {
				schema = rwfEnum("definition", "recipe")
			}
			parameters = append(parameters, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
		}
		responses := domain.Row{"200": domain.Row{"description": "Original scoped result. No model call or automatic adoption.", "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + output)}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "413"} {
			responses[status] = domain.Row{"description": "Invalid request, current access denied, missing original identity or CAS conflict. Preserve the original command and local draft.", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}
		}
		o := domain.Row{"summary": summary, "description": "Only a server allowlisted developer using a verified browser session. Owner, subscription and bearer token are not developer grants. Writes require CSRF. Immutable revisions and original command receipts are workspace-scoped; traces and human evaluations additionally require the original author and explicit project/branch. Maintenance never creates a Run, dispatches models, changes fees or adopts/publishes content. Lost responses recover through the original command ID; a missing receipt does not authorize a replacement request.", "security": []domain.Row{{"sessionCookie": []string{}}}, "responses": responses}
		if len(parameters) > 0 {
			o["parameters"] = parameters
		}
		if input != "" {
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + input)}}}
		}
		p := "/developer/creative-team" + path
		item, ok := paths[p].(domain.Row)
		if !ok {
			item = domain.Row{}
			paths[p] = item
		}
		item[method] = o
	}
	op("get", "/catalog", "Read reviewed personas, specialties, recipe templates and tool availability. Personas/recipes are orchestration — not a billable media factory; paid media still goes through media/gateway runs.", "", "Catalog", nil)
	op("get", "/documents", "Read immutable versions and separate active pointer", "", "Documents", []domain.Row{q("kind", true, rwfEnum("definition", "recipe")), q("key", true, StringSchema()), q("cursor", false, StringSchema()), q("limit", false, rwfInt(1, 100))})
	op("post", "/documents", "Save a new immutable configuration revision using head CAS", "SaveInput", "CommandReceipt", nil)
	op("post", "/documents/{kind}/{key}/actions", "Validate, stage, explicitly activate, disable or retire a fixed version", "ActionInput", "CommandReceipt", nil)
	op("post", "/preview", "Preview deterministic contract assembly without a model or Run", "PreviewInput", "Preview", nil)
	schemas[prefix+"AnyCommandReceipt"] = domain.Row{"oneOf": []domain.Row{ref(prefix + "CommandReceipt"), ref(prefix + "EvaluationReceipt")}}
	op("get", "/commands/{commandID}", "Recover the original developer maintenance receipt", "", "AnyCommandReceipt", nil)
	op("get", "/traces", "Read bounded original-author generation traces", "", "TraceList", paging)
	op("get", "/traces/{taskId}/generations/{generation}", "Read original generation metadata and bounded event coverage", "", "TraceDetail", paging)
	comparison := append(append([]domain.Row{}, paging...), q("kind", true, rwfEnum("definition", "recipe")), q("key", true, StringSchema()), q("leftRevision", true, rwfInt(1, 9007199254740991)), q("rightRevision", true, rwfInt(1, 9007199254740991)))
	op("get", "/comparison", "Compare fixed configuration fields and observed original-author outcomes without causal claims", "", "Comparison", comparison)
	op("get", "/evaluations", "Read original-author human evaluations", "", "Evaluations", paging)
	op("post", "/evaluations", "Record a human evaluation for the exact task generation and actual definition", "EvaluationRequest", "EvaluationReceipt", nil)
}
