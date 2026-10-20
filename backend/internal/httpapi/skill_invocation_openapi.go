package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"sort"
	"strings"
	"time"
)

// This bounded wire preserves original Go JSON, including nil collections in
// immutable legacy Skill snapshots. Do not normalize them and change its hash.
func invocationTypeSchema(t reflect.Type, seen map[reflect.Type]bool) domain.Row {
	if seen[t] {
		return domain.Row{"type": "object", "additionalProperties": true}
	}
	seen[t] = true
	defer delete(seen, t)
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(invocationTypeSchema(t.Elem(), seen))
	case reflect.Slice:
		return nullable(arr(invocationTypeSchema(t.Elem(), seen)))
	case reflect.Map:
		return nullable(domain.Row{"type": "object", "additionalProperties": invocationTypeSchema(t.Elem(), seen)})
	case reflect.Interface:
		return domain.Row{}
	case reflect.Struct:
		p := domain.Row{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			tag := strings.Split(field.Tag.Get("json"), ",")
			if tag[0] == "" || tag[0] == "-" {
				continue
			}
			p[tag[0]] = invocationTypeSchema(field.Type, seen)
			if len(tag) == 1 {
				required = append(required, tag[0])
			}
		}
		return obj(p, required...)
	default:
		return briefTypeSchema(t)
	}
}

func registerSkillInvocationOpenAPI(paths, schemas domain.Row) {
	values := map[string]any{
		"MethodExecutionV1":             harness.MethodExecutionV1{},
		"SkillInvocationRequestV1":      harness.SkillInvocationRequestV1{},
		"SkillInvocationCreateV1":       harness.CreateSkillInvocationV1{},
		"SkillInvocationPreviewV1":      harness.SkillInvocationPreviewV1{},
		"SkillInvocationV1":             harness.SkillInvocationV1{},
		"SkillInvocationInputV1":        harness.SkillInvocationInputV1{},
		"SkillInvocationInputReceiptV1": harness.SkillInvocationInputReceiptV1{},
	}
	for name, value := range values {
		schemas[name] = invocationTypeSchema(reflect.TypeOf(value), map[reflect.Type]bool{})
	}
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	receipt := invocationTypeSchema(reflect.TypeOf(harness.SkillInvocationAdmissionV1{}), map[reflect.Type]bool{})
	var choices []domain.Row
	for _, state := range []string{"accepted", "rejected", "not_found"} {
		p := domain.Row{}
		for k, v := range receipt["properties"].(domain.Row) {
			p[k] = v
		}
		p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		p["kind"] = constant("skill-invocation-admission")
		p["state"] = constant(state)
		if state == "not_found" {
			for _, k := range []string{"request", "preview", "recordedAt"} {
				p[k] = domain.Row{"type": "null"}
			}
			for _, k := range []string{"canonicalRequest", "requestHash", "planId"} {
				p[k] = constant("")
			}
		}
		if state == "accepted" {
			p["request"] = ref("SkillInvocationCreateV1")
			p["preview"] = ref("SkillInvocationPreviewV1")
			p["planId"] = UUIDSchema()
			p["code"] = constant("METHOD_INVOCATION_ACCEPTED")
		}
		if state == "rejected" {
			p["request"] = ref("SkillInvocationCreateV1")
			p["preview"] = domain.Row{"type": "null"}
			p["planId"] = constant("")
			p["code"] = domain.Row{"type": "string", "enum": []string{"METHOD_SELECTION_CONFLICT", "METHOD_LOCK_INVALID", "METHOD_CONFIGURATION_CONFLICT", "METHOD_INVOCATION_INVALID", "METHOD_SOURCE_CONFLICT", "METHOD_VERSION_MISSING", "METHOD_VERSION_REVOKED", "TASK_SCOPE_MISMATCH"}}
		}
		if state != "not_found" {
			p["requestHash"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
			p["recordedAt"] = domain.Row{"type": "string", "format": "date-time"}
		}
		keys := []string{}
		for k := range p {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		choices = append(choices, obj(p, keys...))
	}
	schemas["SkillInvocationAdmissionV1"] = domain.Row{"oneOf": choices}
	schemas["SkillInvocationV1"].(domain.Row)["properties"].(domain.Row)["admission"] = domain.Row{"oneOf": []domain.Row{ref("SkillInvocationAdmissionV1"), {"type": "null"}}}
	schemas["SkillInvocationCreatedV1"] = obj(domain.Row{"admission": ref("SkillInvocationAdmissionV1"), "invocation": ref("SkillInvocationV1")}, "admission", "invocation")
	inputProps := schemas["SkillInvocationInputV1"].(domain.Row)["properties"].(domain.Row)
	var inputChoices []domain.Row
	for _, kind := range []string{"accept", "pause", "resume", "cancel", "redo", "takeover", "return"} {
		p := domain.Row{}
		for k, v := range inputProps {
			p[k] = v
		}
		p["kind"] = constant(kind)
		p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		for _, k := range []string{"generation", "expectedPlanRevision", "expectedTaskRevision"} {
			p[k] = domain.Row{"type": "integer", "minimum": 1}
		}
		for _, k := range []string{"artifactId", "ref", "text", "expectedObjectRevision"} {
			delete(p, k)
		}
		required := []string{"schemaVersion", "messageId", "invocationId", "kind", "stageId", "taskId", "generation", "runId", "expectedPlanRevision", "expectedTaskRevision"}
		if kind == "accept" {
			p["artifactId"] = UUIDSchema()
			p["ref"] = domain.Row{"type": "string", "pattern": "^take:"}
			required = append(required, "artifactId", "ref")
		}
		if kind == "redo" {
			p["text"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 8000}
			p["expectedObjectRevision"] = domain.Row{"type": "integer", "minimum": 1}
			required = append(required, "text", "expectedObjectRevision")
		}
		if kind == "return" {
			p["ref"] = domain.Row{"type": "string", "pattern": "^take:"}
			p["expectedObjectRevision"] = domain.Row{"type": "integer", "minimum": 1}
			required = append(required, "ref", "expectedObjectRevision")
		}
		if kind == "pause" || kind == "resume" || kind == "cancel" || kind == "takeover" || kind == "return" {
			p["text"] = domain.Row{"type": "string", "maxLength": 8000}
		}
		sort.Strings(required)
		inputChoices = append(inputChoices, obj(p, required...))
	}
	schemas["SkillInvocationInputV1"] = domain.Row{"oneOf": inputChoices}
	inputReceiptProps := schemas["SkillInvocationInputReceiptV1"].(domain.Row)["properties"].(domain.Row)
	var receiptChoices []domain.Row
	for _, state := range []string{"not_found", "received", "applied", "rejected"} {
		p := domain.Row{}
		for k, v := range inputReceiptProps {
			p[k] = v
		}
		p["state"] = constant(state)
		p["kind"] = constant("skill-invocation-input")
		p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		if state == "not_found" {
			for _, k := range []string{"request", "result", "recordedAt"} {
				p[k] = domain.Row{"type": "null"}
			}
			p["canonicalRequest"] = constant("")
			p["requestHash"] = constant("")
		} else {
			p["request"] = ref("SkillInvocationInputV1")
			p["canonicalRequest"] = domain.Row{"type": "string", "minLength": 1}
			p["requestHash"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
			p["recordedAt"] = domain.Row{"type": "string", "format": "date-time"}
			p["result"] = domain.Row{"type": "object"}
		}
		required := []string{}
		for k := range p {
			required = append(required, k)
		}
		sort.Strings(required)
		receiptChoices = append(receiptChoices, obj(p, required...))
	}
	schemas["SkillInvocationInputReceiptV1"] = domain.Row{"oneOf": receiptChoices}
	operation := func(summary, body, response, status string) domain.Row {
		value := domain.Row{"summary": summary, "responses": domain.Row{status: domain.Row{"description": "Complete original method projection or durable receipt; never an automatic retry instruction.", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}, "400": domain.Row{"description": "Invalid bounded method input"}, "403": domain.Row{"description": "Current role or identity cannot perform this action"}, "404": domain.Row{"description": "Outside original scope or missing object; not a retry authorization"}, "409": domain.Row{"description": "Original semantic or source conflict"}, "503": domain.Row{"description": "Receipt temporarily unavailable; retain original identity"}}}
		if body != "" {
			value["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return value
	}
	base := "/runtime/projects/{projectID}"
	paths[base+"/skill-invocation-preview"] = domain.Row{"post": operation("Read-only compile of the installed fixed multi-stage method", "SkillInvocationRequestV1", "SkillInvocationPreviewV1", "200")}
	create := operation("Atomically admit original Invocation, ProductionPlan, stage Runs and outbox", "SkillInvocationCreateV1", "SkillInvocationCreatedV1", "202")
	create["responses"].(domain.Row)["409"] = domain.Row{"description": "May include original durable rejected admission; generic conflicts are not accepted receipts.", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{obj(domain.Row{"admission": ref("SkillInvocationAdmissionV1")}, "admission"), domain.Row{"type": "object", "required": []string{"error"}}}}}}}
	paths[base+"/skill-invocations"] = domain.Row{"post": create}
	scoped := base + "/branches/{branchID}"
	paths[scoped+"/skill-invocation-admissions/{invocationID}"] = domain.Row{"get": operation("GET original scoped accepted/rejected/not_found semantic receipt", "", "SkillInvocationAdmissionV1", "200")}
	paths[scoped+"/skill-invocations/{invocationID}"] = domain.Row{"get": operation("Read original stage generations and actual accepted artifact package", "", "SkillInvocationV1", "200")}
	paths[scoped+"/skill-invocations/{invocationID}/inputs"] = domain.Row{"post": operation("Submit one explicit original human decision or target-only redo", "SkillInvocationInputV1", "SkillInvocationInputReceiptV1", "202")}
	paths[scoped+"/skill-invocations/{invocationID}/inputs/{messageID}"] = domain.Row{"get": operation("GET original complete stage input receipt; no dispatch", "", "SkillInvocationInputReceiptV1", "200")}
}
