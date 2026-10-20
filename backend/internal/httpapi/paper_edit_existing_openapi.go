package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func registerPaperExistingPayloads(m map[string]domain.Row) {
	m[domain.PaperExistingApply] = obj(domain.Row{"plan": ref("PaperExistingPlan")}, "plan")
	m[domain.PaperExistingUndo] = obj(domain.Row{"plan": ref("PaperExistingUndoPlan")}, "plan")
}
func registerPaperExistingOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{"PaperExistingRequest": domain.PaperExistingRequest{}, "PaperExistingScope": domain.PaperExistingScope{}, "PaperExistingSource": domain.PaperExistingSource{}, "PaperExistingCompanion": domain.PaperExistingCompanion{}, "PaperExistingPlan": domain.PaperExistingPlan{}, "PaperExistingPreview": domain.PaperExistingPreview{}, "PaperExistingUndoRequest": domain.PaperExistingUndoRequest{}, "PaperExistingUndoPlan": domain.PaperExistingUndoPlan{}, "PaperExistingUndoPreview": domain.PaperExistingUndoPreview{}, "PaperExistingAcceptedReceipt": data.PaperExistingAcceptedReceipt{}, "PaperExistingRejectedReceipt": data.TextRevisionRejectedReceipt{}, "PaperExistingProgramRequest": PaperExistingProgramRequest{}, "PaperExistingProgramResponse": PaperExistingProgramResponse{}} {
		s := briefTypeSchema(reflect.TypeOf(value))
		s["additionalProperties"] = false
		schemas[name] = s
	}
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	for _, n := range []string{"PaperExistingRequest", "PaperExistingPlan", "PaperExistingUndoRequest", "PaperExistingUndoPlan", "PaperExistingAcceptedReceipt", "PaperExistingRejectedReceipt"} {
		props(n)["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	}
	request := props("PaperExistingRequest")
	request["mode"] = domain.Row{"type": "string", "enum": []string{"gap", "ripple"}}
	request["companions"] = arr(ref("PaperExistingCompanion"))
	props("PaperExistingCompanion")["strategy"] = domain.Row{"type": "string", "enum": []string{"keep-absolute", "follow-cut"}}
	for _, v := range []struct{ name, kind, request string }{{"PaperExistingPlan", "paper-edit-existing", "PaperExistingRequest"}, {"PaperExistingUndoPlan", "paper-edit-existing-undo", "PaperExistingUndoRequest"}} {
		p := props(v.name)
		p["kind"] = constant(v.kind)
		p["compilerVersion"] = constant(domain.PaperExistingCompiler)
		p["request"] = ref(v.request)
		p["scope"] = ref("PaperExistingScope")
		p["changes"] = schemas["CommandResult"].(domain.Row)["properties"].(domain.Row)["changes"]
	}
	props("PaperExistingPlan")["source"] = ref("PaperExistingSource")
	props("PaperExistingPreview")["plan"] = ref("PaperExistingPlan")
	props("PaperExistingUndoPreview")["plan"] = ref("PaperExistingUndoPlan")
	semantic := []domain.Row{}
	for _, v := range CommandSchema()["oneOf"].([]domain.Row) {
		p := v["properties"].(domain.Row)
		kind := p["type"].(domain.Row)["const"]
		if kind == domain.PaperExistingApply || kind == domain.PaperExistingUndo {
			delete(p, "editLeases")
			semantic = append(semantic, v)
		}
	}
	schemas["PaperExistingSemanticCommand"] = domain.Row{"oneOf": semantic}
	for _, n := range []string{"PaperExistingAcceptedReceipt", "PaperExistingRejectedReceipt"} {
		p := props(n)
		p["kind"] = constant("paper-edit-existing-command")
		p["request"] = ref("PaperExistingSemanticCommand")
		if n == "PaperExistingAcceptedReceipt" {
			p["state"] = constant("accepted")
			p["result"] = ref("CommandResult")
			p["undoneBy"] = nullable(UUIDSchema())
		} else {
			p["state"] = constant("rejected")
		}
	}
	schemas["PaperExistingRejectedError"] = obj(domain.Row{"code": constant("paper_existing_rejected"), "message": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}, "requestId": StringSchema(), "details": obj(domain.Row{"paperExistingAdmission": ref("PaperExistingRejectedReceipt")}, "paperExistingAdmission")}, "code", "message", "retryable", "requestId", "details")
	props("PaperExistingProgramRequest")["plan"] = ref("PaperExistingPlan")
	props("PaperExistingProgramRequest")["output"] = obj(domain.Row{"mode": domain.Row{"type": "string", "enum": []string{"animatic", "final"}}, "width": domain.Row{"type": "integer", "minimum": 1, "maximum": 4096}, "height": domain.Row{"type": "integer", "minimum": 1, "maximum": 4096}}, "mode", "width", "height")
	programVariants := []domain.Row{}
	for _, v := range []struct {
		version        int
		kind, response string
	}{{2, "program", "RenderPlanResponse"}, {3, "program-v3", "RenderPlanResponseV3"}, {4, "program-v4", "RenderPlanResponseV4"}, {5, "program-v5", "RenderPlanResponseV5"}} {
		programVariants = append(programVariants, obj(domain.Row{"paperPlanDigest": StringSchema(), "renderVersion": domain.Row{"type": "integer", "const": v.version}, "previewKind": constant(v.kind), "render": ref(v.response)}, "paperPlanDigest", "renderVersion", "previewKind", "render"))
	}
	schemas["PaperExistingProgramResponse"] = domain.Row{"oneOf": programVariants}
	op := func(summary, body, response string) domain.Row {
		responses := domain.Row{"200": domain.Row{"description": "Authorized immutable candidate or original receipt; no clip/caption mutation", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "500", "503"} {
			schema := ref("Error")
			if status == "409" {
				schema = domain.Row{"anyOf": []domain.Row{ref("Error"), ref("PaperExistingRejectedError")}}
			}
			responses[status] = domain.Row{"description": "Only exact durable rejection ends an unknown intent; 404 never proves unsent", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
		}
		v := domain.Row{"summary": summary, "responses": responses}
		if body != "" {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return v
	}
	prefix := "/projects/{projectID}/paper-edits/existing"
	paths[prefix+"/preview"] = domain.Row{"post": op("Preview one precise existing usage deletion with captions and explicit companions", "PaperExistingRequest", "PaperExistingPreview")}
	paths[prefix+"/undo-preview"] = domain.Row{"post": op("Preview field/history-fenced group undo", "PaperExistingUndoRequest", "PaperExistingUndoPreview")}
	paths[prefix+"/program-plan"] = domain.Row{"post": op("Construct an authorized server-side candidate and select the minimum exact V2/V3/V4/V5 executor without editing the timeline", "PaperExistingProgramRequest", "PaperExistingProgramResponse")}
	receipt := op("Read complete original command or durable rejection", "", "PaperExistingAcceptedReceipt")
	receipt["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths[prefix+"/commands/{commandID}"] = domain.Row{"get": receipt}
}
