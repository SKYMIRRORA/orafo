package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerComicMethodOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	schemas["ComicMethodSourcePreviewRequestV1"] = b.structure(reflect.TypeOf(domain.ComicMethodSourcePreviewRequestV1{}))
	for name, v := range map[string]any{"ComicMethodExecutionV1": domain.ComicMethodExecutionV1{}, "ComicMethodSourceSelectionV1": domain.ComicMethodSourceSelectionV1{}, "ComicMethodSourceV1": domain.ComicMethodSourceV1{}, "ComicMethodInputV1": domain.ComicMethodInputV1{}, "ComicMethodTextV1": domain.ComicMethodTextV1{}, "ComicMethodPanelV1": domain.ComicMethodPanelV1{}, "ComicMethodProposalV1": domain.ComicMethodProposalV1{}, "ComicMethodActionV1": domain.ComicMethodActionV1{}, "ComicMethodInvocationRequestV1": harness.ComicMethodInvocationRequestV1{}, "CreateComicMethodInvocationV1": harness.CreateComicMethodInvocationV1{}, "ComicMethodSelectionV1": harness.ComicMethodSelectionV1{}, "ComicMethodPreviewV1": harness.ComicMethodPreviewV1{}, "ComicMethodAdmissionV1": harness.ComicMethodAdmissionV1{}, "ComicMethodCandidateV1": harness.ComicMethodCandidateV1{}, "ComicMethodRecordV1": data.ComicMethodRecordV1{}, "ComicMethodScopeV1": data.ComicMethodScopeV1{}, "ComicMethodReceiptV1": data.ComicMethodReceiptV1{}, "ComicMethodAdoptionPlanV1": data.ComicMethodAdoptionPlanV1{}, "ComicMethodAdoptHTTPV1": ComicMethodAdoptHTTPV1{}} {
		schemas[name] = b.structure(reflect.TypeOf(v))
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
	boundedInt := func(min, max int) domain.Row { return domain.Row{"type": "integer", "minimum": min, "maximum": max} }
	boundedText := func(max int) domain.Row { return domain.Row{"type": "string", "minLength": 1, "maxLength": max} }
	sha := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	for _, name := range []string{"ComicMethodExecutionV1", "ComicMethodProposalV1", "ComicMethodInvocationRequestV1", "ComicMethodSelectionV1", "ComicMethodPreviewV1", "ComicMethodAdmissionV1", "ComicMethodCandidateV1", "ComicMethodRecordV1", "ComicMethodReceiptV1", "ComicMethodAdoptionPlanV1"} {
		props(name)["schemaVersion"] = constant(1)
	}
	props("ComicMethodExecutionV1")["adapter"] = constant(domain.ComicMethodProfileV1)
	props("ComicMethodExecutionV1")["packageSHA256"] = sha
	for _, name := range []string{"ComicMethodScopeV1", "ComicMethodSourceSelectionV1", "ComicMethodInvocationRequestV1"} {
		for _, key := range []string{"workspaceId", "projectId", "branchId", "actorId", "entityId", "resourceId", "invocationId"} {
			if _, exists := props(name)[key]; exists {
				props(name)[key] = UUIDSchema()
			}
		}
	}
	props("ComicMethodSourceSelectionV1")["kind"] = domain.Row{"type": "string", "enum": []string{"entity-content", "script-document"}}
	sourceRequest := props("ComicMethodSourcePreviewRequestV1")
	sourceRequest["schemaVersion"] = constant(1)
	sourceRequest["kind"] = domain.Row{"type": "string", "enum": []string{"entity-content", "script-document"}}
	for _, key := range []string{"branchId", "entityId", "resourceId"} {
		sourceRequest[key] = UUIDSchema()
	}
	props("ComicMethodSourceSelectionV1")["revision"] = domain.Row{"type": "integer", "minimum": 1}
	props("ComicMethodSourceSelectionV1")["contentSHA256"] = sha
	// A plain saved text has no structured blocks. Its historical frozen wire
	// retains null; describe only this field without changing other methods.
	props("ComicMethodSourceV1")["blocks"] = nullable(props("ComicMethodSourceV1")["blocks"].(domain.Row))
	input := props("ComicMethodInputV1")
	input["goal"] = boundedText(2000)
	input["pageWidth"], input["pageHeight"], input["fontSize"] = boundedInt(640, 4096), boundedInt(960, 4096), boundedInt(16, 48)
	input["maxOutputTokens"], input["maxDurationSeconds"] = boundedInt(1024, 16384), boundedInt(60, 14400)
	input["readingDirection"] = domain.Row{"type": "string", "enum": []string{"ltr", "rtl", "vertical"}}
	props("ComicMethodTextV1")["role"] = domain.Row{"type": "string", "enum": []string{"dialogue", "narration", "sound-effect"}}
	props("ComicMethodTextV1")["text"] = boundedText(400)
	panel := props("ComicMethodPanelV1")
	panel["key"] = domain.Row{"type": "string", "enum": []string{"p1", "p2", "p3", "p4", "p5", "p6"}}
	panel["title"], panel["narrative"], panel["visualAction"] = boundedText(120), boundedText(1000), boundedText(2000)
	panel["texts"] = domain.Row{"type": "array", "items": ref("ComicMethodTextV1"), "minItems": 0, "maxItems": 3}
	props("ComicMethodProposalV1")["title"] = boundedText(120)
	props("ComicMethodProposalV1")["panels"] = domain.Row{"type": "array", "items": ref("ComicMethodPanelV1"), "minItems": 6, "maxItems": 6, "description": "Exactly p1 through p6 in order; runtime rejects duplicate or shuffled panel keys."}
	// The installed package has its own comic contract; do not borrow the
	// research-only lock schema or alter any historical method's wire.
	lock := characterTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}))
	lockSkill := lock["properties"].(domain.Row)["skill"].(domain.Row)
	lockSkillProps := lockSkill["properties"].(domain.Row)
	delete(lockSkillProps, "execution")
	lockSkillProps["domainExecution"] = obj(domain.Row{"schemaVersion": constant(1), "kind": constant("comic-structure"), "comic": ref("ComicMethodExecutionV1")}, "schemaVersion", "kind", "comic")
	lockSkill["required"] = append(lockSkill["required"].([]string), "domainExecution")
	schemas["ComicMethodDependencyLockV1"] = lock
	props("ComicMethodSelectionV1")["dependencyLock"] = ref("ComicMethodDependencyLockV1")
	props("ComicMethodRecordV1")["candidate"] = nullable(ref("ComicMethodCandidateV1"))
	props("ComicMethodReceiptV1")["state"] = domain.Row{"type": "string", "enum": []string{"applied", "rejected", "not_found"}}
	common := domain.Row{"schemaVersion": constant(1), "invocationId": UUIDSchema(), "branchId": UUIDSchema(), "messageId": UUIDSchema(), "expectedRevision": domain.Row{"type": "integer", "minimum": 1}, "draftRevision": domain.Row{"type": "integer", "minimum": 0}, "draftDigest": StringSchema()}
	variants := []domain.Row{}
	for _, kind := range []string{"save", "review", "adopt", "pause", "resume", "cancel"} {
		p := domain.Row{}
		required := []string{}
		for _, key := range []string{"schemaVersion", "invocationId", "branchId", "messageId", "expectedRevision", "draftRevision", "draftDigest"} {
			p[key] = common[key]
			required = append(required, key)
		}
		p["kind"] = constant(kind)
		required = append(required, "kind")
		if kind == "save" {
			p["origin"] = domain.Row{"type": "string", "enum": []string{"model-candidate", "manual-after-failed"}}
			p["draft"] = ref("ComicMethodProposalV1")
			required = append(required, "origin", "draft")
		} else if kind == "review" || kind == "adopt" {
			p["draftRevision"], p["draftDigest"] = domain.Row{"type": "integer", "minimum": 1}, sha
		}
		variants = append(variants, obj(p, required...))
	}
	schemas["ComicMethodActionV1"] = domain.Row{"oneOf": variants}
	post := func(path, input, output, summary string) {
		paths[path] = domain.Row{"post": domain.Row{"summary": summary, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(input)}}}, "responses": domain.Row{"200": domain.Row{"description": "Original complete typed preview or durable receipt; inspect state", "content": domain.Row{"application/json": domain.Row{"schema": ref(output)}}}, "403": domain.Row{"description": "Current source/project authority denied"}, "409": domain.Row{"description": "Original source, draft, method or graph changed"}}}}
	}
	get := func(path, output string) {
		paths[path] = domain.Row{"get": domain.Row{"summary": "Read original frozen comic structure record under current project and original actor authority", "parameters": []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original typed record; not_found never proves non-submission", "content": domain.Row{"application/json": domain.Row{"schema": ref(output)}}}, "403": domain.Row{"description": "Current authority denied"}}}}
	}
	const base = "/projects/{projectID}/comic-methods"
	const inv = base + "/invocations/{invocationID}"
	post(base+"/source-preview", "ComicMethodSourcePreviewRequestV1", "ComicMethodSourceV1", "Read actual current saved source revision and server typed JSON SHA; no provider or write")
	post(base+"/preview", "ComicMethodInvocationRequestV1", "ComicMethodPreviewV1", "Preview one frozen text request; no provider or document write")
	post(base+"/invocations", "CreateComicMethodInvocationV1", "ComicMethodAdmissionV1", "Admit original Production and single Creative Run/Attempt")
	get(inv+"/admission", "ComicMethodAdmissionV1")
	get(inv, "ComicMethodRecordV1")
	get(inv+"/receipts/{messageID}", "ComicMethodReceiptV1")
	post(inv+"/actions", "ComicMethodActionV1", "ComicMethodReceiptV1", "Save exact author draft, independently review, or control original production")
	post(inv+"/adoption-preview", "ComicMethodActionV1", "ComicMethodAdoptionPlanV1", "Preview original comic.document.apply changes, graph pins and leases")
	post(inv+"/adopt", "ComicMethodAdoptHTTPV1", "ComicMethodReceiptV1", "Atomically adopt reviewed editable structure; drawings remain pending")
}
