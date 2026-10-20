package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func registerStoryOutlinePayloads(m map[string]domain.Row) {
	m[domain.StoryOutlineApply] = obj(domain.Row{"request": ref("StoryOutlineRequest"), "plan": ref("StoryOutlinePlan")}, "request", "plan")
	m[domain.StoryOutlineUndo] = obj(domain.Row{"plan": ref("StoryOutlineUndoPlan")}, "plan")
}
func registerStoryOutlineOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"StoryOutlineProposalRef": domain.StoryOutlineProposalRef{}, "StoryOutlineRequest": domain.StoryOutlineRequest{}, "StoryOutlineDraft": domain.StoryOutlineDraft{}, "StoryOutlineInput": domain.StoryOutlineInput{}, "StoryOutlineProposal": domain.StoryOutlineProposal{}, "StoryOutlineScope": domain.StoryOutlineScope{}, "StoryOutlinePlan": domain.StoryOutlinePlan{}, "StoryOutlinePreview": domain.StoryOutlinePreview{}, "StoryOutlineUndoRequest": domain.StoryOutlineUndoRequest{}, "StoryOutlineUndoPlan": domain.StoryOutlineUndoPlan{}, "StoryOutlineUndoPreview": domain.StoryOutlineUndoPreview{}, "StoryOutlineAcceptedReceipt": data.StoryOutlineAcceptedReceipt{}, "StoryOutlineRejectedReceipt": data.TextRevisionRejectedReceipt{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(v))
	}
	schemas["StoryOutlineSuggestion"] = domain.StoryOutlineSuggestionSchema()
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	for _, n := range []string{"StoryOutlineRequest", "StoryOutlineInput", "StoryOutlineProposal", "StoryOutlinePlan", "StoryOutlineUndoRequest", "StoryOutlineUndoPlan", "StoryOutlineAcceptedReceipt", "StoryOutlineRejectedReceipt"} {
		props(n)["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	}
	props("StoryOutlineRequest")["proposal"] = ref("StoryOutlineProposalRef")
	props("StoryOutlineRequest")["draft"] = ref("StoryOutlineDraft")
	props("StoryOutlineDraft")["suggestion"] = ref("StoryOutlineSuggestion")
	props("StoryOutlineProposal")["suggestion"] = ref("StoryOutlineSuggestion")
	for _, n := range []string{"StoryOutlinePlan", "StoryOutlineUndoPlan"} {
		p := props(n)
		p["compilerVersion"] = constant(domain.StoryOutlineCompiler)
		p["scope"] = ref("StoryOutlineScope")
		p["expectedRevisions"] = domain.Row{"type": "object", "additionalProperties": intSchema()}
	}
	props("StoryOutlinePlan")["kind"] = constant("story-outline-plan")
	props("StoryOutlineUndoPlan")["kind"] = constant("story-outline-undo")
	props("StoryOutlineUndoPlan")["request"] = ref("StoryOutlineUndoRequest")
	props("StoryOutlineUndoPlan")["changes"] = schemas["CommandResult"].(domain.Row)["properties"].(domain.Row)["changes"]
	for _, v := range []struct{ name, plan string }{{"StoryOutlinePreview", "StoryOutlinePlan"}, {"StoryOutlineUndoPreview", "StoryOutlineUndoPlan"}} {
		props(v.name)["plan"] = ref(v.plan)
		props(v.name)["expectedRevisions"] = domain.Row{"type": "object", "additionalProperties": intSchema()}
	}
	semantic := []domain.Row{}
	for _, v := range CommandSchema()["oneOf"].([]domain.Row) {
		p := v["properties"].(domain.Row)
		kind := p["type"].(domain.Row)["const"]
		if kind == domain.StoryOutlineApply || kind == domain.StoryOutlineUndo {
			delete(p, "editLeases")
			semantic = append(semantic, v)
		}
	}
	schemas["StoryOutlineSemanticCommand"] = domain.Row{"oneOf": semantic}
	for _, n := range []string{"StoryOutlineAcceptedReceipt", "StoryOutlineRejectedReceipt"} {
		p := props(n)
		p["kind"] = constant("story-outline-command")
		p["request"] = ref("StoryOutlineSemanticCommand")
		if n == "StoryOutlineAcceptedReceipt" {
			p["state"] = constant("accepted")
			p["result"] = ref("CommandResult")
			p["undoneBy"] = nullable(UUIDSchema())
		} else {
			p["state"] = constant("rejected")
		}
	}
	schemas["StoryOutlineRejectedError"] = obj(domain.Row{"code": constant("story_outline_rejected"), "message": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}, "requestId": StringSchema(), "details": obj(domain.Row{"storyOutlineAdmission": ref("StoryOutlineRejectedReceipt")}, "storyOutlineAdmission")}, "code", "message", "retryable", "requestId", "details")
	op := func(summary, body, response string) domain.Row {
		v := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Authorized read-only preview or original semantic receipt. Command POST returns CommandResult separately.", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}}
		responses := v["responses"].(domain.Row)
		for _, status := range []string{"400", "401", "403", "404", "409", "500", "503"} {
			schema := ref("Error")
			if status == "409" {
				schema = domain.Row{"anyOf": []domain.Row{ref("Error"), ref("StoryOutlineRejectedError")}}
			}
			responses[status] = domain.Row{"description": "Only an exact durable rejection ends unknown submission; 404 does not prove unsent", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
		}
		if body != "" {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return v
	}
	prefix := "/projects/{projectID}/scripts"
	paths[prefix+"/outline-preview"] = domain.Row{"post": op("Compile selected human draft using the authorized immutable server proposal; writes nothing", "StoryOutlineRequest", "StoryOutlinePreview")}
	paths[prefix+"/outline-undo-preview"] = domain.Row{"post": op("Preview group undo only if created objects have no subsequent edits or references", "StoryOutlineUndoRequest", "StoryOutlineUndoPreview")}
	r := op("Read the original semantic command and accepted result or durable rejection", "", "StoryOutlineAcceptedReceipt")
	r["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths[prefix+"/outline-commands/{commandID}"] = domain.Row{"get": r}
}
