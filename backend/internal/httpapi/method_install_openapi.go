package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"time"
)

func methodTypeSchema(t reflect.Type) domain.Row {
	return methodTypeSchemaSeen(t, map[reflect.Type]bool{})
}
func methodTypeSchemaSeen(t reflect.Type, seen map[reflect.Type]bool) domain.Row {
	if seen[t] {
		return domain.Row{"type": "object", "additionalProperties": true, "description": "Recursive source structure; preserved in the immutable runtime snapshot."}
	}
	seen[t] = true
	defer delete(seen, t)
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(methodTypeSchemaSeen(t.Elem(), seen))
	case reflect.Slice:
		return arr(methodTypeSchemaSeen(t.Elem(), seen))
	case reflect.Map:
		return domain.Row{"type": "object", "additionalProperties": methodTypeSchemaSeen(t.Elem(), seen)}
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
			p[tag[0]] = methodTypeSchemaSeen(field.Type, seen)
			if len(tag) == 1 {
				required = append(required, tag[0])
			}
		}
		return obj(p, required...)
	default:
		return briefTypeSchema(t)
	}
}

func registerMethodInstallOpenAPI(paths, schemas domain.Row) {
	schemas["MethodInstallRequestProof"] = methodTypeSchema(reflect.TypeOf(harness.MethodInstallRequestProof{}))
	schemas["MethodLegacyPage"] = methodTypeSchema(reflect.TypeOf(harness.MethodLegacyPage{}))
	for name, value := range map[string]any{"MethodSourcePage": harness.MethodSourcePage{}, "MethodInstall": harness.SkillInstall{}, "MethodInstallView": harness.MethodInstallView{}, "MethodInstallPreview": harness.MethodInstallPreview{}, "MethodInstallCommand": harness.MethodInstallCommand{}, "MethodInstallReceipt": harness.MethodInstallReceipt{}, "MethodDependencyLock": harness.MethodDependencyLock{}, "MethodLegacyPreview": harness.MethodLegacyPreview{}, "MethodLegacyCommand": harness.MethodLegacyCommand{}, "MethodSelection": harness.MethodSelection{}, "RuntimeCreateRun": harness.CreateRunRequest{}, "RuntimeRun": harness.Run{}} {
		schemas[name] = methodTypeSchema(reflect.TypeOf(value))
	}
	jsonBody := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	operation := func(summary string, request, response domain.Row) domain.Row {
		out := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Authorized read or original idempotent receipt. No method command calls a model.", "content": jsonBody(response)}, "400": domain.Row{"description": "Archive, dependency, original revision, dispatched/unknown, permission or immutable source boundary rejects writes."}, "403": domain.Row{"description": "Current identity cannot create side effects; authorized GET receipt remains separate."}, "404": domain.Row{"description": "Original identity was not found; never authorizes a replacement POST."}}}
		if request != nil {
			out["requestBody"] = domain.Row{"required": true, "content": jsonBody(request)}
		}
		return out
	}
	projectQuery := []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/runtime/method-installs/legacy-runs"] = domain.Row{"get": operation("Read explicit 50-item pages of pre-migration unbound nonterminal method Runs; ordinary Run list truncation does not hide recovery", nil, ref("MethodLegacyPage"))}
	paths["/runtime/method-installs"] = domain.Row{"get": operation("Read explicit project installs and current dependency checks; published versions do not imply enabled", nil, obj(domain.Row{"installs": arr(ref("MethodInstallView")), "nextCursor": StringSchema()}, "installs", "nextCursor"))}
	paths["/runtime/method-installs/sources"] = domain.Row{"get": operation("Read 50 scoped source identities or explicit versions for skillId; nextCursor must be followed, no latest or enable inference", nil, ref("MethodSourcePage"))}
	paths["/runtime/method-installs/preview"] = domain.Row{"get": operation("Review exact selected version, changes, permissions and configuration fingerprint without provider calls", nil, ref("MethodInstallPreview"))}
	paths["/runtime/method-installs/commands"] = domain.Row{"post": operation("Commit explicit add, enable, disable, remove or pinned version selection atomically using original command ID and preview digest", ref("MethodInstallCommand"), ref("MethodInstallReceipt"))}
	paths["/runtime/method-installs/commands/{commandID}"] = domain.Row{"get": operation("GET-only original author-scoped method receipt with verified typed request/hash; legacy NULL requestProof is metadata only and never permits resubmission", nil, ref("MethodInstallReceipt"))}
	paths["/runtime/method-installs/legacy/{runID}"] = domain.Row{"get": operation("Review migration-era original Run, true dispatch evidence, original budget ledger and deadline", nil, ref("MethodLegacyPreview"))}
	paths["/runtime/method-installs/legacy-bindings"] = domain.Row{"post": operation("Bind a quiescent pre-migration Run once to its original fixed method; never resume, extend deadline, reset counts or change budget", ref("MethodLegacyCommand"), ref("MethodInstallReceipt"))}
	for _, path := range []string{"/runtime/method-installs", "/runtime/method-installs/sources", "/runtime/method-installs/preview", "/runtime/method-installs/commands/{commandID}", "/runtime/method-installs/legacy/{runID}"} {
		paths[path].(domain.Row)["get"].(domain.Row)["parameters"] = append([]domain.Row{}, projectQuery...)
	}
	previewParams := append([]domain.Row{}, projectQuery...)
	for _, name := range []string{"kind", "installId", "targetRef"} {
		previewParams = append(previewParams, domain.Row{"name": name, "in": "query", "required": name != "targetRef", "schema": StringSchema()})
	}
	paths["/runtime/method-installs/preview"].(domain.Row)["get"].(domain.Row)["parameters"] = previewParams
	for _, path := range []string{"/runtime/method-installs", "/runtime/method-installs/sources", "/runtime/method-installs/legacy-runs"} {
		params := append([]domain.Row{}, projectQuery...)
		for _, name := range []string{"cursor", "skillId"} {
			params = append(params, domain.Row{"name": name, "in": "query", "required": false, "schema": StringSchema(), "description": "Explicit source identity or returned stable page cursor; empty cursor starts a 50-item page."})
		}
		paths[path].(domain.Row)["get"].(domain.Row)["parameters"] = params
	}
	paths["/runtime/method-installs/legacy/{runID}"].(domain.Row)["parameters"] = []domain.Row{{"name": "runID", "in": "path", "required": true, "schema": UUIDSchema()}}
	create := operation("Create original durable Run; SkillRef requires stable ID and explicit enabled MethodSelection, pinned atomically with the Run", ref("RuntimeCreateRun"), ref("RuntimeRun"))
	responses := create["responses"].(domain.Row)
	responses["202"] = responses["200"]
	delete(responses, "200")
	paths["/runtime/runs"] = domain.Row{"post": create}
	invoke := obj(domain.Row{"id": UUIDSchema(), "sessionId": StringSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "targetObjectId": StringSchema(), "ref": StringSchema(), "goal": StringSchema(), "bindings": domain.Row{"type": "object"}, "budget": briefTypeSchema(reflect.TypeOf(harness.Budget{})), "methodSelection": ref("MethodSelection")}, "id", "projectId", "ref", "goal", "methodSelection")
	op := operation("Invoke a fixed enabled project method using caller original Run identity; same admission as runtime/runs", invoke, ref("RuntimeRun"))
	responses = op["responses"].(domain.Row)
	responses["202"] = responses["200"]
	delete(responses, "200")
	paths["/runtime/skills/invoke"] = domain.Row{"post": op}
}
