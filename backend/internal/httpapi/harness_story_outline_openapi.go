package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerHarnessStoryOutlineOpenAPI(paths, schemas domain.Row) {
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	version := domain.Row{"type": "integer", "const": 1}
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	revision := domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	timestamp := domain.Row{"type": "string", "format": "date-time"}
	for name, v := range map[string]any{"HarnessStoryOutlineRequest": harness.CreateStoryOutlineRunRequest{}, "HarnessStoryOutlineContext": harness.StoryOutlineContext{}, "HarnessStoryOutlineSelection": harness.StoryOutlineSelectionV1{}, "HarnessStoryOutlineProposal": harness.StoryOutlineProposal{}, "HarnessStoryOutlineCommandReference": harness.StoryOutlineCommandReference{}, "HarnessStoryOutlineBrief": domain.BriefInputSnapshot{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(v))
	}
	schemas["HarnessStoryOutlineIdentity"] = briefTypeSchema(reflect.TypeOf(domain.TextRevisionIdentity{}))
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	request := props("HarnessStoryOutlineRequest")
	request["schemaVersion"] = version
	request["briefRevision"] = revision
	request["briefDigest"] = digest
	for _, key := range []string{"runId", "sessionId", "branchId", "briefId"} {
		request[key] = UUIDSchema()
	}
	budget := request["budget"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"maxImages", "maxAudio", "maxVideos"} {
		budget[key] = domain.Row{"type": "integer", "const": 0}
	}
	props("HarnessStoryOutlineBrief")["revisions"] = domain.Row{"type": "object", "additionalProperties": revision}
	props("HarnessStoryOutlineBrief")["references"] = domain.Row{"type": "array", "items": StringSchema(), "maxItems": 0}
	for name, kind := range map[string]string{"HarnessStoryOutlineContext": "harness-story-outline-context", "HarnessStoryOutlineSelection": "harness-story-outline-selection", "HarnessStoryOutlineProposal": "harness-story-outline-proposal"} {
		p := props(name)
		p["schemaVersion"] = version
		p["kind"] = constant(kind)
		p["scope"] = ref("HarnessStoryOutlineIdentity")
	}
	for _, name := range []string{"HarnessStoryOutlineContext", "HarnessStoryOutlineSelection"} {
		props(name)["brief"] = ref("HarnessStoryOutlineBrief")
	}
	props("HarnessStoryOutlineContext")["briefDigest"] = digest
	props("HarnessStoryOutlineContext")["readReferences"] = domain.Row{"type": "array", "items": StringSchema(), "maxItems": 0}
	s := props("HarnessStoryOutlineSelection")
	s["request"] = ref("HarnessStoryOutlineRequest")
	s["input"] = ref("StoryOutlineInput")
	s["digest"] = digest
	p := props("HarnessStoryOutlineProposal")
	p["input"] = ref("StoryOutlineInput")
	p["proposal"] = ref("StoryOutlineProposal")
	p["planRevision"] = revision
	p["requestHash"] = digest
	p["createdAt"] = timestamp
	p["status"] = constant("waiting_review")
	p["appliedCommands"] = arr(ref("HarnessStoryOutlineCommandReference"))
	c := props("HarnessStoryOutlineCommandReference")
	c["commandId"] = UUIDSchema()
	c["undoneBy"] = nullable(UUIDSchema())
	c["createdAt"] = timestamp
	variants := []domain.Row{}
	for _, state := range []string{"accepted", "rejected", "not_found"} {
		p := domain.Row{"kind": constant("harness-story-outline-run-admission"), "schemaVersion": version, "state": constant(state), "scope": ref("HarnessStoryOutlineIdentity"), "runId": UUIDSchema(), "request": ref("HarnessStoryOutlineRequest"), "requestHash": digest, "inputDigest": digest, "code": StringSchema(), "message": StringSchema(), "recordedAt": timestamp}
		if state == "not_found" {
			p["request"] = domain.Row{"type": "null"}
			p["requestHash"] = constant("")
			p["inputDigest"] = constant("")
			p["recordedAt"] = domain.Row{"type": "null"}
			p["code"] = constant("STORY_OUTLINE_RUN_NOT_FOUND")
		}
		if state == "rejected" {
			p["inputDigest"] = constant("")
		}
		if state == "accepted" {
			p["code"] = constant("STORY_OUTLINE_RUN_ACCEPTED")
		}
		name := "HarnessStoryOutlineAdmission" + map[string]string{"accepted": "Accepted", "rejected": "Rejected", "not_found": "NotFound"}[state]
		schemas[name] = obj(p, "kind", "schemaVersion", "state", "scope", "runId", "request", "requestHash", "inputDigest", "code", "message", "recordedAt")
		variants = append(variants, ref(name))
	}
	schemas["HarnessStoryOutlineAdmission"] = domain.Row{"oneOf": variants}
	schemas["HarnessStoryOutlineRun"] = obj(domain.Row{"id": UUIDSchema(), "sessionId": UUIDSchema(), "scope": briefTypeSchema(reflect.TypeOf(harness.Scope{})), "goal": StringSchema(), "modality": constant("text"), "mode": constant("discuss"), "state": StringSchema(), "revision": revision, "planRevision": domain.Row{"type": "integer", "const": 1}, "budget": request["budget"], "step": domain.Row{"type": "integer", "minimum": 0}, "result": domain.Row{"type": "object", "additionalProperties": true}, "prompt": domain.Row{"type": "object", "additionalProperties": true}, "control": StringSchema(), "reason": StringSchema(), "createdAt": timestamp, "updatedAt": timestamp, "storyOutlineSelection": ref("HarnessStoryOutlineSelection")}, "id", "sessionId", "scope", "goal", "modality", "mode", "state", "revision", "planRevision", "budget", "step", "result", "prompt", "createdAt", "updatedAt", "storyOutlineSelection")
	schemas["HarnessStoryOutlineCreated"] = obj(domain.Row{"run": ref("HarnessStoryOutlineRun"), "admission": ref("HarnessStoryOutlineAdmissionAccepted")}, "run", "admission")
	schemas["HarnessStoryOutlineProposalList"] = obj(domain.Row{"runId": UUIDSchema(), "proposals": arr(ref("HarnessStoryOutlineProposal"))}, "runId", "proposals")
	schemas["HarnessStoryOutlineError"] = obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error")
	schemas["HarnessStoryOutlineCreateRejected"] = obj(domain.Row{"error": obj(domain.Row{"code": constant("STORY_OUTLINE_CREATE_REJECTED"), "message": StringSchema(), "admission": ref("HarnessStoryOutlineAdmissionRejected")}, "code", "message", "admission")}, "error")
	operation := func(summary, body, response, status string) domain.Row {
		responses := domain.Row{status: domain.Row{"description": "Fresh authorization; original identity preserved; private no-store; no business command executed", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}
		for _, code := range []string{"400", "401", "403", "404", "409", "413", "500", "503"} {
			responses[code] = domain.Row{"description": "Keep original identity; only an exact typed durable admission resolves unknown submission", "content": domain.Row{"application/json": domain.Row{"schema": ref("HarnessStoryOutlineError")}}}
		}
		op := domain.Row{"summary": summary, "responses": responses}
		if body != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return op
	}
	paths["/runtime/projects/{projectID}/branches/{branchID}/story-outline-context"] = domain.Row{"get": operation("Read only current Brief-owned text and exact digest", "", "HarnessStoryOutlineContext", "200")}
	create := operation("Freeze complete input and admit one proposal-only Run", "HarnessStoryOutlineRequest", "HarnessStoryOutlineCreated", "202")
	create["responses"].(domain.Row)["409"].(domain.Row)["content"] = domain.Row{"application/json": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{ref("HarnessStoryOutlineCreateRejected"), ref("HarnessStoryOutlineError")}}}}
	paths["/runtime/projects/{projectID}/story-outline-runs"] = domain.Row{"post": create}
	paths["/runtime/projects/{projectID}/branches/{branchID}/story-outline-run-admissions/{runID}"] = domain.Row{"get": operation("Read accepted, rejected or explicitly scoped not_found admission; never auto-resubmit", "", "HarnessStoryOutlineAdmission", "200")}
	base := "/runtime/runs/{runID}/story-outline-proposals"
	paths[base] = domain.Row{"get": operation("Read full original proposals and actual applied-command references", "", "HarnessStoryOutlineProposalList", "200")}
	paths[base+"/{proposalID}"] = domain.Row{"get": operation("Read one original immutable proposal", "", "HarnessStoryOutlineProposal", "200")}
}
