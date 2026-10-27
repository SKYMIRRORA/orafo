package httpapi

// Runtime workflow contracts are kept next to the published HTTP contract. They
// describe the public handlers, not the larger persistence structs used by the
// workers: JSON tags alone do not imply required client input.
import (
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"time"
)

func rwfInt(min, max int) domain.Row {
	return domain.Row{"type": "integer", "minimum": min, "maximum": max}
}
func rwfText(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
func rwfNonblank(max int) domain.Row {
	return domain.Row{"type": "string", "minLength": 1, "maxLength": max, "pattern": `\S`, "description": "The handler also enforces the bound in UTF-8 bytes."}
}
func rwfEnum(values ...string) domain.Row { return domain.Row{"type": "string", "enum": values} }
func rwfHash() domain.Row                 { return domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"} }
func rwfProps(s domain.Row) domain.Row    { return s["properties"].(domain.Row) }
func rwfResponse(schemas domain.Row, value any) domain.Row {
	// Named recursive structs use closed component refs, rather than an empty
	// object at recursion boundaries. Nil Go maps/slices remain nullable; byte
	// slices and RawMessage follow encoding/json's actual wire representation.
	var walk func(reflect.Type) domain.Row
	walk = func(t reflect.Type) domain.Row {
		if t == reflect.TypeOf(time.Time{}) {
			return domain.Row{"type": "string", "format": "date-time"}
		}
		if t == reflect.TypeOf(json.RawMessage{}) {
			return domain.Row{"description": "Arbitrary JSON value persisted by the runtime, not an executable schema."}
		}
		switch t.Kind() {
		case reflect.Pointer:
			return nullable(walk(t.Elem()))
		case reflect.Slice:
			if t.Elem().Kind() == reflect.Uint8 {
				return nullable(domain.Row{"type": "string", "contentEncoding": "base64"})
			}
			return nullable(arr(walk(t.Elem())))
		case reflect.Map:
			return nullable(domain.Row{"type": "object", "additionalProperties": walk(t.Elem())})
		case reflect.Interface:
			return domain.Row{"description": "Typed domain extension JSON value; keys and values are supplied by the referenced runtime contract."}
		case reflect.Struct:
			key := "RuntimeWorkflowSource_" + strings.ReplaceAll(t.PkgPath(), "/", "_") + "_" + t.Name()
			if t.Name() != "" && schemas[key] != nil {
				return ref(key)
			}
			if t.Name() != "" {
				schemas[key] = domain.Row{}
			}
			props, required := domain.Row{}, []string{}
			for i := 0; i < t.NumField(); i++ {
				field := t.Field(i)
				tag := strings.Split(field.Tag.Get("json"), ",")
				if field.PkgPath != "" || tag[0] == "-" {
					continue
				}
				if field.Anonymous && tag[0] == "" {
					embedded := field.Type
					if embedded.Kind() == reflect.Pointer {
						embedded = embedded.Elem()
					}
					if embedded.Kind() != reflect.Struct {
						continue
					}
					base := walk(embedded)
					if name, ok := base["$ref"].(string); ok {
						base = schemas[strings.TrimPrefix(name, "#/components/schemas/")].(domain.Row)
					}
					for k, v := range rwfProps(base) {
						props[k] = v
					}
					if field.Type.Kind() != reflect.Pointer {
						required = append(required, base["required"].([]string)...)
					}
					continue
				}
				if tag[0] == "" {
					tag[0] = field.Name
				}
				// publicRuntimeValue strips these private provider/configuration
				// fields from the HTTP projection before JSON encoding.
				if tag[0] == "referenceConfigurationId" || ((t.Name() == "ProviderJob" || t.Name() == "FilmSelectionV1" || t.Name() == "FrozenSpeechSegment") && (tag[0] == "configurationId" || tag[0] == "downloadUrl")) {
					continue
				}
				if tag[0] == "textRevisionSelection" {
					props[tag[0]] = nullable(walk(reflect.TypeOf(harness.TextRevisionSelectionView{})))
					continue
				}
				props[tag[0]] = walk(field.Type)
				if !strings.Contains(field.Tag.Get("json"), ",omitempty") {
					required = append(required, tag[0])
				}
			}
			if t.Name() == "" {
				return obj(props, required...)
			}
			schemas[key] = obj(props, required...)
			return ref(key)
		default:
			return briefTypeSchema(t)
		}
	}
	result := walk(reflect.TypeOf(value))
	if name, ok := result["$ref"].(string); ok {
		return schemas[strings.TrimPrefix(name, "#/components/schemas/")].(domain.Row)
	}
	return result
}

func registerRuntimeWorkflowOpenAPI(paths, schemas domain.Row) {
	const prefix = "RuntimeWorkflow"
	id, str := UUIDSchema(), StringSchema()
	stamp := domain.Row{"type": "string", "format": "date-time"}
	// Binding.value is intentionally any JSON value. Its actual type comes from
	// the selected variable declaration and is checked by the prompt compiler.
	binding := obj(domain.Row{"value": domain.Row{"description": "JSON value checked against the selected variable schema; false and zero remain actual values."}, "source": str, "revision": intSchema(), "unit": str, "locked": boolSchema()}, "value")
	schemas[prefix+"BindingInput"] = binding
	types := []string{"text", "enum", "number-with-unit", "boolean", "list", "structured-data", "object-ref", "asset-ref", "time-range", "region-ref"}
	valueSchema := obj(domain.Row{"type": str, "required": boolSchema(), "allowEmpty": boolSchema(), "unit": str, "enum": arr(str), "minimum": nullable(numberSchema()), "maximum": nullable(numberSchema()), "maxItems": intSchema(), "items": nullable(ref(prefix + "PromptValueSchema")), "properties": domain.Row{"type": "object", "additionalProperties": ref(prefix + "PromptValueSchema")}, "additionalFields": boolSchema()}, "type")
	valueSchema["description"] = "Recursive bounded compiler data. Supported type names are text, enum, number-with-unit, boolean, list, structured-data, object-ref, asset-ref and time-range; region-ref produces an unsupported diagnostic. Compilation enforces depth <=8, list limits <=100, and typed source revisions. Invalid author data is returned as diagnostics rather than fabricated model success."
	schemas[prefix+"PromptValueSchema"] = valueSchema
	variable := obj(domain.Row{"name": str, "type": str, "required": boolSchema(), "label": str, "default": nullable(ref(prefix + "BindingInput")), "schema": nullable(ref(prefix + "PromptValueSchema")), "unit": str, "enum": arr(str)})
	variable["description"] = "Supported variable types: "
	for i, kind := range types {
		if i > 0 {
			variable["description"] = variable["description"].(string) + ", "
		}
		variable["description"] = variable["description"].(string) + kind
	}
	section := obj(domain.Row{"id": str, "role": str, "content": str, "revision": intSchema(), "trusted": boolSchema(), "required": boolSchema()})
	prompt := obj(domain.Row{"modality": str, "capabilityId": str, "parameters": domain.Row{"type": "object", "additionalProperties": true}, "id": str, "version": intSchema(), "title": str, "status": str, "variables": nullable(arr(variable)), "sections": nullable(arr(section)), "bindings": nullable(domain.Row{"type": "object", "additionalProperties": ref(prefix + "BindingInput")}), "requiredCapabilities": nullable(arr(str)), "protectedFields": domain.Row{"type": "object", "additionalProperties": true}})
	prompt["description"] = "Author data. The server clears trusted/protected authority and rewrites binding sources; draft save requires a nonblank title and only user/assistant section roles. Preview defaults empty modality to text and empty capabilityId to <modality>.generate, returning unsupported/invalid authoring as diagnostics. No preview invokes a model."
	schemas[prefix+"PromptInput"] = prompt
	compile := methodTypeSchema(reflect.TypeOf(harness.PromptCompileRequest{}))
	compile["required"] = []string{"id", "projectId"}
	for _, key := range []string{"id", "projectId", "targetObjectId"} {
		rwfProps(compile)[key] = id
	}
	rwfProps(compile)["branchId"] = domain.Row{"anyOf": []domain.Row{id, {"type": "string", "const": ""}}, "description": "Omit or use empty string to resolve the project's default branch."}
	rwfProps(compile)["prompt"] = ref(prefix + "PromptInput")
	schemas[prefix+"PromptCompileRequest"] = compile
	baseCommand := domain.Row{"commandId": id, "projectId": id, "definitionId": id, "kind": str, "expectedHeadRevision": rwfInt(0, 9007199254740991), "expectedMetadataRevision": rwfInt(0, 9007199254740991), "expectedDefaultRevision": nullable(rwfInt(1, 9007199254740991)), "revision": rwfInt(0, 9007199254740991), "previewId": str, "prompt": nullable(ref(prefix + "PromptInput")), "reason": str}
	commandVariants := []domain.Row{}
	for _, kind := range []string{"draft.save", "version.publish", "default.set"} {
		p := domain.Row{}
		for k, v := range baseCommand {
			p[k] = v
		}
		p["kind"] = domain.Row{"type": "string", "const": kind}
		required := []string{"commandId", "projectId", "definitionId", "kind"}
		switch kind {
		case "draft.save":
			draftProps := domain.Row{}
			for k, v := range rwfProps(prompt) {
				draftProps[k] = v
			}
			draftProps["title"] = rwfNonblank(131072)
			draftSection := domain.Row{}
			for k, v := range rwfProps(section) {
				draftSection[k] = v
			}
			draftSection["role"] = rwfEnum("user", "assistant")
			draftProps["sections"] = nullable(arr(obj(draftSection, "role")))
			p["prompt"] = obj(draftProps, "title")
			required = append(required, "prompt")
		case "version.publish":
			p["revision"] = rwfInt(1, 9007199254740991)
			p["previewId"] = id
			required = append(required, "revision", "previewId")
		case "default.set":
			p["revision"] = rwfInt(1, 9007199254740991)
			required = append(required, "revision", "expectedMetadataRevision")
		}
		commandVariants = append(commandVariants, obj(p, required...))
	}
	schemas[prefix+"PromptCommand"] = domain.Row{"oneOf": commandVariants, "description": "Original commandId is idempotent for the same actor and payload. Draft head defaults to 0 for a new definition; publication checks the exact frozen ready preview and draft revision. Default selection compares metadata revision and nullable current default. Conflicts require reading the original state, never changing IDs to retry a write."}
	for name, value := range map[string]any{"PromptRecord": harness.PromptRecord{}, "PromptPreview": harness.PromptPreview{}, "PromptReceipt": harness.PromptReceipt{}, "ExperimentPlan": harness.ExperimentPlan{}, "ExperimentReceipt": harness.ExperimentReceipt{}, "ExperimentReviewView": harness.ExperimentReviewView{}, "ProductionRole": harness.ProductionRole{}, "ProductionPlan": harness.ProductionPlan{}} {
		schemas[prefix+name] = rwfResponse(schemas, value)
	}
	// Replace the recursively reflected schema data with an actual recursive ref.
	preview := schemas[prefix+"PromptPreview"].(domain.Row)
	rwfProps(preview)["prompt"] = rwfResponse(schemas, harness.PromptDefinition{})
	review := schemas[prefix+"ExperimentReviewView"].(domain.Row)
	output := rwfResponse(schemas, harness.ExperimentReviewOutput{})
	rwfProps(output)["run"] = nullable(rwfResponse(schemas, harness.Run{}))
	rwfProps(review)["outputs"] = arr(output)
	review["description"] = "Review belongs to the authenticated actor. A blind projection omits result, run, attempt and text provenance fields; A/B labels are not baseline/candidate identities. Reveal is irreversible."
	caseInput := obj(domain.Row{"id": id, "name": rwfNonblank(500), "goal": rwfNonblank(12000), "bindings": domain.Row{"type": "object", "additionalProperties": ref(prefix + "BindingInput"), "description": "Serialized bindings must fit 64KiB and explicitly provide every declared variable for both versions."}}, "id", "name", "goal")
	schemas[prefix+"ExperimentCase"] = caseInput
	prepare := obj(domain.Row{"id": id, "projectId": id, "branchId": rwfProps(compile)["branchId"], "definitionId": id, "baselineRevision": rwfInt(1, 9007199254740991), "candidateRevision": rwfInt(1, 9007199254740991), "question": rwfNonblank(8192), "rubric": rwfNonblank(8192), "cases": domain.Row{"type": "array", "items": ref(prefix + "ExperimentCase"), "minItems": 1, "maxItems": 4}, "repetitions": rwfInt(1, 4), "maxOutputTokens": rwfInt(1, 16384), "maxDurationSeconds": rwfInt(1, 86400)}, "id", "projectId", "definitionId", "baselineRevision", "candidateRevision", "question", "rubric", "cases", "repetitions", "maxOutputTokens", "maxDurationSeconds")
	prepare["description"] = "Two distinct published text.generate revisions of one definition; variable schemas, model parameters and resolved input must agree. Case IDs must be unique. This preparation freezes at most 32 requests but dispatches zero provider calls. Cross-field equality, byte limits and authority are rechecked server-side."
	schemas[prefix+"ExperimentPrepare"] = prepare
	schemas[prefix+"ExperimentAccept"] = obj(domain.Row{"commandId": id, "experimentId": id, "planId": id, "projectId": id, "expectedInputHash": rwfHash(), "requestLimit": rwfInt(2, 32), "outputTokenLimit": rwfInt(2, 524288), "unknownCostAcknowledged": domain.Row{"type": "boolean", "const": true}}, "commandId", "experimentId", "planId", "projectId", "expectedInputHash", "requestLimit", "outputTokenLimit", "unknownCostAcknowledged")
	schemas[prefix+"ExperimentStop"] = obj(domain.Row{"commandId": id, "projectId": id, "experimentId": id, "expectedRevision": rwfInt(1, 9007199254740991)}, "commandId", "projectId", "experimentId", "expectedRevision")
	schemas[prefix+"ExperimentTransfer"] = obj(domain.Row{"commandId": id, "projectId": id, "experimentId": id, "reviewId": id, "label": rwfEnum("A", "B"), "resultId": id, "expectedSha256": rwfHash(), "targetProjectId": id, "targetBranchId": id}, "commandId", "projectId", "experimentId", "reviewId", "label", "resultId", "expectedSha256", "targetProjectId", "targetBranchId")
	reviewVariants := []domain.Row{}
	for _, kind := range []string{"review.begin", "review.reveal", "review.judge"} {
		p := domain.Row{"commandId": id, "projectId": id, "experimentId": id, "reviewId": id, "kind": domain.Row{"type": "string", "const": kind}, "caseId": str, "repetition": intSchema(), "blind": boolSchema(), "expectedRevision": intSchema(), "judgment": str, "reason": str}
		required := []string{"commandId", "projectId", "experimentId", "reviewId", "kind"}
		if kind == "review.begin" {
			p["caseId"] = id
			p["repetition"] = rwfInt(1, 4)
			p["expectedRevision"] = domain.Row{"type": "integer", "const": 0}
			required = append(required, "caseId", "repetition")
		} else {
			p["expectedRevision"] = rwfInt(1, 9007199254740991)
			required = append(required, "expectedRevision")
		}
		if kind == "review.judge" {
			p["judgment"] = rwfEnum("A", "B", "tie", "abstain", "uncertain")
			p["reason"] = rwfText(8192)
			required = append(required, "judgment")
		}
		reviewVariants = append(reviewVariants, obj(p, required...))
	}
	schemas[prefix+"ExperimentReviewCommand"] = domain.Row{"oneOf": reviewVariants, "description": "A/B/tie judgments require both actual results. Absent evidence permits abstain/uncertain; technical failure is not automatically a worse creative result. Revision comparison protects reveal/judge; an existing actor/case review cannot be reset."}
	summaryProps := domain.Row{"id": id, "planId": id, "revision": intSchema(), "stopped": boolSchema(), "question": str, "rubric": str, "baselineRevision": intSchema(), "candidateRevision": intSchema(), "requestLimit": intSchema(), "outputTokenLimit": intSchema(), "costStatus": str, "counts": domain.Row{"type": "object", "additionalProperties": rwfInt(0, 32)}, "createdAt": stamp}
	summaryKeys := []string{"id", "planId", "revision", "stopped", "question", "rubric", "baselineRevision", "candidateRevision", "requestLimit", "outputTokenLimit", "costStatus", "counts", "createdAt"}
	schemas[prefix+"ExperimentSummary"] = obj(summaryProps, summaryKeys...)
	detailProps := domain.Row{}
	for k, v := range summaryProps {
		detailProps[k] = v
	}
	detailProps["inputs"] = arr(ref(prefix + "ExperimentCase"))
	detailProps["repetitions"] = rwfInt(1, 4)
	detailProps["reviews"] = arr(obj(domain.Row{"id": id, "caseId": id, "repetition": intSchema(), "revision": intSchema(), "blind": boolSchema(), "judgment": str}, "id", "caseId", "repetition", "revision", "blind", "judgment"))
	schemas[prefix+"ExperimentDetail"] = obj(detailProps, append(summaryKeys, "inputs", "repetitions", "reviews")...)
	registerRWFProductionSchemas(schemas)
	jsonContent := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	errorSchema := obj(domain.Row{"error": obj(domain.Row{"code": str, "message": str}, "code", "message")}, "error")
	schemas[prefix+"Error"] = domain.Row{"oneOf": []domain.Row{errorSchema, ref("Error")}, "description": "Harness handlers return {error:{code,message}}. Outer HTTP authentication, bearer scope and CSRF middleware return the platform Error object directly, including retryable and requestId."}
	operation := func(summary, description, status string, response domain.Row, parameters []domain.Row, request string, example any) domain.Row {
		responses := domain.Row{status: domain.Row{"description": "Actual handler response; accepted writes preserve their original identity.", "content": jsonContent(response)}}
		for code, why := range map[string]string{"400": "Malformed JSON, unavailable service, invalid authority/contract or state boundary; inspect error.code. Runtime service availability errors generally use 400.", "401": "Verified session or API token required.", "403": "Current identity authorization revoked.", "404": "Original scoped identity does not exist or is inaccessible; does not authorize replacement writes.", "409": "Idempotency, CAS revision, source, model or state conflict; re-read the original identity."} {
			responses[code] = domain.Row{"description": why, "content": jsonContent(ref(prefix + "Error"))}
		}
		op := domain.Row{"summary": summary, "description": description + " JSON request bodies are limited to 256KiB and reject unknown fields. Project reads check current access; writes additionally check project authoring/production authority. Cookie writes require CSRF; read/write-scoped bearer tokens follow the platform access middleware.", "parameters": parameters, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "responses": responses}
		if request != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + request), "example": example}}}
		}
		return op
	}
	projectQuery := []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": id}}
	withPath := func(names ...string) []domain.Row {
		params := append([]domain.Row{}, projectQuery...)
		for _, name := range names {
			schema := id
			if name == "label" {
				schema = rwfEnum("A", "B")
			}
			params = append(params, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
		}
		return params
	}
	branchQuery := append(append([]domain.Row{}, projectQuery...), domain.Row{"name": "branchId", "in": "query", "required": false, "schema": id, "description": "Omit to resolve the project's default branch; never searches other branches."})
	u1, u2, u3, u4, u5 := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444", "55555555-5555-4555-8555-555555555555"
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	set := func(path, method string, op domain.Row) {
		if paths[path] == nil {
			paths[path] = domain.Row{}
		}
		paths[path].(domain.Row)[method] = op
	}
	set("/runtime/experiments", "get", operation("List isolated prompt experiment summaries", "Returns no A/B mapping, result IDs or child Runs.", "200", obj(domain.Row{"experiments": arr(ref(prefix + "ExperimentSummary"))}, "experiments"), projectQuery, "", nil))
	set("/runtime/experiments/plans", "post", operation("Prepare an isolated text experiment without dispatch", "Freezes two compatible published text versions and explicit common inputs. A ready plan is not authorization to generate.", "200", ref(prefix+"ExperimentPlan"), nil, "ExperimentPrepare", domain.Row{"id": u1, "projectId": u2, "definitionId": u3, "baselineRevision": 1, "candidateRevision": 2, "question": "Which wording is clearer?", "rubric": "Compare clarity using the same evidence.", "cases": []domain.Row{{"id": u4, "name": "Common input", "goal": "Summarize the supplied material.", "bindings": domain.Row{}}}, "repetitions": 1, "maxOutputTokens": 512, "maxDurationSeconds": 120}))
	set("/runtime/experiments/plans/{planID}", "get", operation("Read the original frozen experiment plan", "Does not compile or dispatch again.", "200", ref(prefix+"ExperimentPlan"), withPath("planID"), "", nil))
	set("/runtime/experiments/accept", "post", operation("Accept the exact reviewed experiment budget", "Atomically records bounded child Runs/outbox; exact input hash, request count, token limit, actor and acknowledgement must equal the original ready plan. Temporal availability is required. No automatic adoption.", "202", ref(prefix+"ExperimentReceipt"), nil, "ExperimentAccept", domain.Row{"commandId": u1, "experimentId": u2, "planId": u3, "projectId": u4, "expectedInputHash": hash, "requestLimit": 2, "outputTokenLimit": 1024, "unknownCostAcknowledged": true}))
	set("/runtime/experiments/commands/{commandID}", "get", operation("Read an original experiment command receipt", "Use this original command ID after an unknown write outcome; never re-dispatch with a replacement ID.", "200", ref(prefix+"ExperimentReceipt"), withPath("commandID"), "", nil))
	set("/runtime/experiments/{experimentID}", "get", operation("Read experiment inputs and this actor's review identities", "Returns summary counts and declared inputs; no baseline/candidate mapping or child Run IDs.", "200", ref(prefix+"ExperimentDetail"), withPath("experimentID"), "", nil))
	set("/runtime/experiments/stop", "post", operation("Stop pending experiment samples at the reviewed revision", "Cancels only samples without an admitted Attempt. In-flight/unknown external requests keep their original reconciliation and reservations; accepted does not mean remote cancellation or no billing.", "202", ref(prefix+"ExperimentReceipt"), nil, "ExperimentStop", domain.Row{"commandId": u1, "projectId": u2, "experimentId": u3, "expectedRevision": 1}))
	set("/runtime/experiments/reviews/commands", "post", operation("Begin, reveal or judge the actor's original A/B review", "Blind review omits provenance until explicit irreversible reveal; judgments do not call a model.", "200", ref(prefix+"ExperimentReceipt"), nil, "ExperimentReviewCommand", domain.Row{"commandId": u1, "projectId": u2, "experimentId": u3, "reviewId": u4, "kind": "review.begin", "caseId": u5, "repetition": 1, "blind": true}))
	set("/runtime/experiments/{experimentID}/reviews/{reviewID}", "get", operation("Read this actor's blind or revealed A/B results", "Current project permission is checked and reviews are actor-owned.", "200", ref(prefix+"ExperimentReviewView"), withPath("experimentID", "reviewID"), "", nil))
	file := operation("Download one original review result as Markdown", "Requires an actual nonempty A/B result and current actor-owned review. Records a download audit, does not generate or transfer. Private no-store attachment experiment-result-A.md or experiment-result-B.md.", "200", str, withPath("experimentID", "reviewID", "label"), "", nil)
	file["responses"].(domain.Row)["200"] = domain.Row{"description": "Original UTF-8 Markdown result bytes.", "headers": domain.Row{"Content-Disposition": domain.Row{"schema": str}, "Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": domain.Row{"text/markdown": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	set("/runtime/experiments/{experimentID}/reviews/{reviewID}/outputs/{label}/file", "get", file)
	set("/runtime/experiments/transfers", "post", operation("Accept transfer of one revealed and verified existing text result", "Requires authoring access to source and target, explicit target branch, revealed review, exact result ID and SHA256. Records an outbox intent; dispatcher registers the existing candidate without model calls or automatic adoption.", "202", ref(prefix+"ExperimentReceipt"), nil, "ExperimentTransfer", domain.Row{"commandId": u1, "projectId": u2, "experimentId": u3, "reviewId": u4, "label": "A", "resultId": u5, "expectedSha256": hash, "targetProjectId": u2, "targetBranchId": u3}))
	set("/runtime/production/roles", "get", operation("List the three versioned executable specialist roles", "Identity-only metadata read. Local deterministic recipes do not imply model-authored or aesthetic review.", "200", obj(domain.Row{"roles": arr(ref(prefix + "ProductionRole"))}, "roles"), nil, "", nil))
	set("/runtime/plans", "get", operation("List the latest 100 production plans in the resolved branch", "Checks current project and production read authority; branchId omission selects only the default branch. There is no pagination parameter. Professional plans requiring a developer are omitted only after a definite developer-required rejection; restrictedProfessionalPlans counts that gap within the same bounded 100-plan window. Global authorization, database and transport errors are not hidden.", "200", obj(domain.Row{"plans": arr(ref(prefix + "ProductionPlan")), "restrictedProfessionalPlans": rwfInt(0, 100)}, "plans"), branchQuery, "", nil))
	set("/runtime/plans", "post", operation("Create an authorized bounded specialist production plan", "Stable requestId, explicit object scope, unique acyclic local task IDs, compatible role/recipe revisions and allocations within the total budget are checked atomically. Generic admission forbids a nonnull domainProfile; use the dedicated domain admission for those plans.", "202", ref(prefix+"ProductionPlan"), nil, "ProductionCreate", domain.Row{"requestId": u1, "projectId": u2, "objectIds": []string{u3}, "spec": domain.Row{"goal": "Prepare an existing text candidate.", "maxConcurrent": 1, "budget": domain.Row{"maxSteps": 1, "maxOutputTokens": 512, "maxDurationSeconds": 120}, "tasks": []domain.Row{{"localId": "draft", "roleId": "script_editor", "roleRevision": 1, "recipe": "text.prepare", "targetObjectId": u3, "goal": "Prepare the supplied text.", "budget": domain.Row{"maxSteps": 1, "maxOutputTokens": 512, "maxDurationSeconds": 120}}}}}))
	planPath := []domain.Row{{"name": "planID", "in": "path", "required": true, "schema": id}}
	set("/runtime/plans/{planID}", "get", operation("Read the original production plan and task generations", "The original plan supplies project/branch scope; current project and production read authority are rechecked. No projectId query is accepted by this endpoint.", "200", ref(prefix+"ProductionPlan"), planPath, "", nil))
	set("/runtime/plans/{planID}/inputs", "post", operation("Submit explicit control or review for original production tasks", "Path/authentication overwrite planId/actorId and stored receipt/result/timestamps. CAS requires expected plan revision and each targeted task revision. Dedicated domain/method-bound plans reject generic input. Cancellation stops future local steps and does not claim provider cancellation or billing reversal.", "202", ref(prefix+"ProductionPlan"), planPath, "ProductionInput", domain.Row{"messageId": u1, "kind": "pause", "taskIds": []string{u2}, "expectedPlanRevision": 1, "expectedTaskRevisions": domain.Row{u2: 1}}))
	set("/runtime/prompt-authoring", "get", operation("List immutable authored prompt definitions and versions", "Project-scoped authoring metadata; does not select a default or execute a prompt.", "200", obj(domain.Row{"definitions": arr(ref(prefix + "PromptRecord"))}, "definitions"), projectQuery, "", nil))
	set("/runtime/prompt-authoring/commands/{commandID}", "get", operation("Read an original prompt authoring command receipt", "Receipt recovery is read-only and does not require re-publishing a newer model/input.", "200", ref(prefix+"PromptReceipt"), withPath("commandID"), "", nil))
	set("/runtime/prompt-authoring/previews/{previewID}", "get", operation("Read the original frozen prompt preview", "Uses original preview identity and current project access; no recompile or model call.", "200", ref(prefix+"PromptPreview"), withPath("previewID"), "", nil))
	set("/runtime/prompt-authoring/commands", "post", operation("Save a draft, publish a checked version or set an explicit default", "Preserves immutable versions and CAS metadata; repeat command identity must match original actor and exact payload. Publication rechecks frozen sources, Brief, references and current capability. No authoring command calls a model.", "200", ref(prefix+"PromptReceipt"), nil, "PromptCommand", domain.Row{"commandId": u1, "projectId": u2, "definitionId": u3, "kind": "draft.save", "expectedHeadRevision": 0, "prompt": domain.Row{"title": "Clear summary", "sections": []domain.Row{{"id": "task", "role": "user", "content": "Summarize the supplied material."}}}}))
	set("/runtime/prompt-authoring/previews", "post", operation("Compile and freeze an authored prompt without model calls", "Stable preview ID binds the full input digest; current sources, branch, memory, references and capability are checked. Invalid compiler data produces ready=false diagnostics. ProviderCalls remains zero.", "200", ref(prefix+"PromptPreview"), nil, "PromptCompileRequest", domain.Row{"id": u1, "projectId": u2, "goal": "Summarize the material.", "prompt": domain.Row{"title": "Clear summary", "sections": []domain.Row{{"id": "task", "role": "user", "content": "Summarize the supplied material."}}}}))
	sourceEntity := obj(domain.Row{"id": id, "type": str, "title": str, "revision": intSchema()}, "id", "type", "title", "revision")
	sourceTake := obj(domain.Row{"id": id, "entityId": id, "label": str, "revision": intSchema(), "durationMs": intSchema(), "mimeType": str}, "id", "entityId", "label", "revision", "durationMs", "mimeType")
	set("/runtime/prompt-authoring/sources", "get", operation("List authorized source objects and positive-duration takes", "Domain metadata only; user-controlled URLs never enter compilation and reference resolution uses the separate reference-inputs API.", "200", obj(domain.Row{"branchId": id, "entities": arr(sourceEntity), "takes": arr(sourceTake)}, "branchId", "entities", "takes"), branchQuery, "", nil))
}

func registerRWFProductionSchemas(schemas domain.Row) {
	const prefix = "RuntimeWorkflow"
	id, str := UUIDSchema(), StringSchema()
	budget := obj(domain.Row{"maxSteps": rwfInt(0, 32), "maxImages": rwfInt(0, 32), "maxAudio": rwfInt(0, 32), "maxVideos": rwfInt(0, 32), "maxOutputTokens": rwfInt(0, 16384), "maxDurationSeconds": rwfInt(0, 86400)})
	budget["description"] = "Omitted/0 maxSteps, maxOutputTokens and maxDurationSeconds default to 6/4096/900. Quantity fields default to 0. A specialist task must explicitly set maxSteps=1; image tasks explicitly allocate maxImages=1. Aggregate allocations and deadlines are checked against the total plan."
	schemas[prefix+"ProductionBudget"] = budget
	task := methodTypeSchema(reflect.TypeOf(harness.ProductionTaskSpec{}))
	task["required"] = []string{"localId", "roleId", "roleRevision", "recipe", "targetObjectId", "goal", "budget"}
	p := rwfProps(task)
	p["localId"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 80}
	p["goal"] = rwfNonblank(8000)
	p["roleRevision"] = domain.Row{"type": "integer", "const": 1}
	p["targetObjectId"] = id
	p["budget"] = ref(prefix + "ProductionBudget")
	p["sourceAssetId"] = str
	p["creativeMatters"] = domain.Row{"type": "array", "items": rwfEnum("visual.palette", "visual.lighting"), "maxItems": 2, "uniqueItems": true}
	p["size"] = rwfEnum("", "1024x1024", "1536x1024", "1024x1536", "1536x864")
	task["allOf"] = []domain.Row{
		{"oneOf": []domain.Row{
			{"properties": domain.Row{"roleId": domain.Row{"const": "script_editor"}, "recipe": rwfEnum("text.prepare", "provider.text")}},
			{"properties": domain.Row{"roleId": domain.Row{"const": "media_producer"}, "recipe": domain.Row{"const": "provider.image"}}},
			{"properties": domain.Row{"roleId": domain.Row{"const": "technical_reviewer"}, "recipe": domain.Row{"const": "asset.inspect"}}},
		}},
		{"properties": domain.Row{"budget": domain.Row{"type": "object", "properties": domain.Row{"maxSteps": domain.Row{"const": 1}}, "required": []string{"maxSteps"}}}},
		{"if": domain.Row{"properties": domain.Row{"recipe": domain.Row{"const": "provider.image"}}}, "then": domain.Row{"properties": domain.Row{"budget": domain.Row{"properties": domain.Row{"maxImages": domain.Row{"const": 1}}, "required": []string{"maxImages"}}}}, "else": domain.Row{"properties": domain.Row{"size": domain.Row{"const": ""}}}},
		{"if": domain.Row{"properties": domain.Row{"recipe": rwfEnum("text.prepare", "asset.inspect")}}, "then": domain.Row{"properties": domain.Row{"creativeMatters": domain.Row{"maxItems": 0}, "budget": domain.Row{"properties": domain.Row{"maxImages": domain.Row{"const": 0}}}}}},
	}
	task["description"] = "Unique local IDs and an acyclic dependsOn graph are checked over the actual plan. targetObjectId must occur in parent objectIds; source asset and frozen object revisions are verified against the resolved branch."
	schemas[prefix+"ProductionTaskSpec"] = task
	spec := obj(domain.Row{"domainProfile": domain.Row{"type": "null", "description": "Nonnull domain profiles require their dedicated admission route."}, "goal": rwfNonblank(8000), "maxConcurrent": rwfInt(1, 4), "budget": ref(prefix + "ProductionBudget"), "tasks": domain.Row{"type": "array", "items": ref(prefix + "ProductionTaskSpec"), "minItems": 1, "maxItems": 16}}, "goal", "maxConcurrent", "tasks")
	schemas[prefix+"ProductionCreate"] = obj(domain.Row{"requestId": id, "projectId": id, "branchId": domain.Row{"anyOf": []domain.Row{id, {"type": "string", "const": ""}}}, "objectIds": domain.Row{"type": "array", "items": id, "minItems": 1}, "spec": spec}, "requestId", "projectId", "objectIds", "spec")
	input := methodTypeSchema(reflect.TypeOf(harness.ProductionInput{}))
	input["required"] = []string{"messageId", "kind", "taskIds", "expectedPlanRevision", "expectedTaskRevisions"}
	ip := rwfProps(input)
	ip["messageId"] = id
	ip["kind"] = rwfEnum("pause", "resume", "cancel", "takeover", "return", "correct", "accept")
	ip["taskIds"] = domain.Row{"type": "array", "items": id, "minItems": 1, "maxItems": 16, "uniqueItems": true}
	ip["expectedPlanRevision"] = rwfInt(1, 9007199254740991)
	ip["expectedTaskRevisions"] = domain.Row{"type": "object", "propertyNames": id, "additionalProperties": rwfInt(1, 9007199254740991), "minProperties": 1, "description": "Must contain the exact current revision for every taskIds entry."}
	ip["text"] = rwfText(8000)
	for _, key := range []string{"planId", "actorId", "receipt", "result", "receivedAt", "appliedAt"} {
		field := ip[key].(domain.Row)
		field["readOnly"] = true
		field["description"] = "Server-owned: ignored/reset or overwritten from path and authenticated identity."
	}
	change := obj(domain.Row{"goal": str, "sourceAssetId": str, "expectedObjectRevision": rwfInt(1, 9007199254740991)}, "expectedObjectRevision")
	ip["changes"] = domain.Row{"type": "object", "propertyNames": id, "additionalProperties": change}
	ip["returns"] = domain.Row{"type": "object", "propertyNames": id, "additionalProperties": obj(domain.Row{"artifactRefs": arr(str), "expectedObjectRevision": rwfInt(1, 9007199254740991), "note": str}, "expectedObjectRevision")}
	input["allOf"] = []domain.Row{{"if": domain.Row{"properties": domain.Row{"kind": domain.Row{"const": "correct"}}}, "then": domain.Row{"required": []string{"changes"}, "properties": domain.Row{"changes": domain.Row{"minProperties": 1}}}}}
	schemas[prefix+"ProductionInput"] = input
}
