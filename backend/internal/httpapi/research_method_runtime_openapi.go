package httpapi

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"time"
)

type researchSchemaBuilder struct{ schemas domain.Row }

func (b researchSchemaBuilder) field(t reflect.Type) domain.Row {
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	if t == reflect.TypeOf(domain.Command{}) {
		return ref("Command")
	}
	if t == reflect.TypeOf(domain.Result{}) {
		return ref("CommandResult")
	}
	if t == reflect.TypeOf(harness.MethodDependencyLock{}) {
		return ref("ResearchMethodDependencyLockV1")
	}
	if t == reflect.TypeOf(domain.Change{}) {
		return obj(domain.Row{"resourceType": StringSchema(), "resourceId": UUIDSchema(), "before": nullable(domain.Row{"type": "object", "additionalProperties": true}), "after": nullable(domain.Row{"type": "object", "additionalProperties": true}), "fields": arr(StringSchema())}, "resourceType", "resourceId", "before", "after", "fields")
	}
	if t == reflect.TypeOf(json.RawMessage{}) {
		return domain.Row{}
	}
	if t.Kind() == reflect.Pointer {
		return nullable(b.field(t.Elem()))
	}
	if t.Kind() == reflect.Struct && (strings.HasPrefix(t.Name(), "LongVideo") || t.Name() == "CreateLongVideoMethodInvocationV1" || strings.HasPrefix(t.Name(), "ResearchMethod") || strings.HasPrefix(t.Name(), "ComicMethod") || strings.HasPrefix(t.Name(), "Interview") || t.Name() == "CreateComicMethodInvocationV1" || t.Name() == "CreateInterviewMethodInvocationV1") {
		if _, exists := b.schemas[t.Name()]; !exists {
			b.schemas[t.Name()] = domain.Row{}
			b.schemas[t.Name()] = b.structure(t)
		}
		return ref(t.Name())
	}
	switch t.Kind() {
	case reflect.Struct:
		return b.structure(t)
	case reflect.Slice:
		return arr(b.field(t.Elem()))
	case reflect.Map:
		return domain.Row{"type": "object", "additionalProperties": b.field(t.Elem())}
	case reflect.Interface:
		return domain.Row{}
	default:
		return briefTypeSchema(t)
	}
}
func (b researchSchemaBuilder) structure(t reflect.Type) domain.Row {
	props := domain.Row{}
	required := []string{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tags := strings.Split(f.Tag.Get("json"), ",")
		key := tags[0]
		if key == "" || key == "-" {
			continue
		}
		optional := false
		for _, tag := range tags[1:] {
			optional = optional || tag == "omitempty"
		}
		// Optional pointers are omitted, not an accepted explicit null request.
		typ := f.Type
		if optional && typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		props[key] = b.field(typ)
		if !optional {
			required = append(required, key)
		}
	}
	return obj(props, required...)
}
func registerResearchMethodsOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	// The immutable installed Skill retains legacy nil arrays. Describe their
	// actual wire locally; do not rewrite the existing public method contract.
	schemas["ResearchMethodDependencyLockV1"] = characterTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}))
	roots := []any{domain.ResearchMethodPackageRequestV1{}, data.ResearchMethodPackagePlanV1{}, data.ResearchMethodPackageReceiptV1{}, data.ResearchMethodPublishedPackageV1{}, ResearchMethodPackageHTTPV1{}, domain.ResearchMethodRefreshRequestV1{}, data.ResearchMethodRefreshPlanV1{}, data.ResearchMethodRefreshReceiptV1{}, domain.ResearchMethodShotRequestV1{}, data.ResearchMethodShotCommandPlanV1{}, ResearchMethodShotHTTPV1{}, data.ResearchMethodShotReceiptV1{}, domain.ResearchMethodTranslationRequestV1{}, data.ResearchMethodTranslationTextPlanV1{}, ResearchMethodTranslationHTTPV1{}, data.ResearchMethodTranslationTextReceiptV1{}, harness.ResearchMethodInvocationRequestV1{}, harness.CreateResearchMethodInvocationV1{}, harness.ResearchMethodPreviewV1{}, harness.ResearchMethodAdmissionV1{}, harness.ResearchMethodHistoryPageV1{}, harness.ResearchMethodRecordIndexV1{}, harness.ResearchMethodProjectionV1{}, domain.ResearchMethodEditRequestV1{}, domain.ResearchMethodEditPlanV1{}, data.ResearchMethodEditReceiptV1{}, domain.ResearchMethodSectionRequestV1{}, data.ResearchMethodTextPlanV1{}, ResearchMethodTextHTTPV1{}, data.ResearchMethodTextReceiptV1{}, domain.ResearchMethodTextUndoRequestV1{}, data.ResearchMethodTextUndoPlanV1{}, ResearchMethodUndoHTTPV1{}, data.ResearchMethodUndoReceiptV1{}, domain.ResearchMethodModelRequestV1{}, harness.ResearchMethodModelPreviewV1{}, harness.CreateResearchMethodModelV1{}, harness.ResearchMethodModelReceiptV1{}, harness.ResearchMethodControlV1{}, harness.ResearchMethodControlReceiptV1{}}
	for _, root := range roots {
		t := reflect.TypeOf(root)
		if strings.HasPrefix(t.Name(), "ResearchMethod") {
			b.field(t)
		} else {
			schemas[t.Name()] = b.structure(t)
		}
	}
	schemas["ResearchMethodModelSelectionV1"].(domain.Row)["properties"].(domain.Row)["compiler"] = domain.Row{"type": "string", "enum": []string{"orafo-research-material-v2.0.1"}, "description": "Present only for the new immutable method package; omission preserves the historical compiler. Server-selected, never a caller override."}
	schemas["ResearchMethodReviewContextV1"].(domain.Row)["properties"].(domain.Row)["claimsState"] = domain.Row{"type": "string", "enum": []string{"absent", "current", "invalidated"}}
	// asset.import is an internal original primitive, not a public authoring
	// Command variant. Describe this private, server-compiled command exactly;
	// do not broaden the global Command union to admit arbitrary asset rows.
	packageCommand := b.structure(reflect.TypeOf(domain.Command{}))
	pc := packageCommand["properties"].(domain.Row)
	pc["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	pc["type"] = domain.Row{"type": "string", "const": "asset.import"}
	pc["actor"] = obj(domain.Row{"kind": domain.Row{"type": "string", "const": "user"}, "id": UUIDSchema()}, "kind", "id")
	packageMetadata := obj(domain.Row{"format": domain.Row{"type": "string", "const": "zip"}, "kind": domain.Row{"type": "string", "const": "research-fixed-package"}, "manifestDigest": StringSchema(), "packageId": UUIDSchema()}, "format", "kind", "manifestDigest", "packageId")
	asset := obj(domain.Row{"id": UUIDSchema(), "name": StringSchema(), "mime_type": domain.Row{"type": "string", "const": "application/zip"}, "sha256": StringSchema(), "size": domain.Row{"type": "integer", "minimum": 1, "maximum": domain.ResearchMethodPackageMaxBytesV1}, "storage_key": StringSchema(), "width": domain.Row{"type": "integer", "const": 0}, "height": domain.Row{"type": "integer", "const": 0}, "duration_ms": domain.Row{"type": "integer", "const": 0}, "metadata": packageMetadata}, "id", "name", "mime_type", "sha256", "size", "storage_key", "width", "height", "duration_ms", "metadata")
	provenance := obj(domain.Row{"kind": domain.Row{"type": "string", "const": "research-fixed-package"}, "invocationId": UUIDSchema(), "packageId": UUIDSchema(), "manifestDigest": StringSchema()}, "kind", "invocationId", "packageId", "manifestDigest")
	take := obj(domain.Row{"id": UUIDSchema(), "entity_id": UUIDSchema(), "asset_id": UUIDSchema(), "label": StringSchema(), "provenance": provenance}, "id", "entity_id", "asset_id", "label", "provenance")
	pc["payload"] = obj(domain.Row{"asset": asset, "take": take}, "asset", "take")
	schemas["ResearchMethodPackageCommandV1"] = packageCommand
	schemas["ResearchMethodPackagePlanV1"].(domain.Row)["properties"].(domain.Row)["command"] = ref("ResearchMethodPackageCommandV1")
	lockSkill := schemas["ResearchMethodDependencyLockV1"].(domain.Row)["properties"].(domain.Row)["skill"].(domain.Row)
	lockSkillProperties := lockSkill["properties"].(domain.Row)
	delete(lockSkillProperties, "execution")
	b.field(reflect.TypeOf(domain.ResearchMethodExecutionV1{}))
	lockSkillProperties["domainExecution"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "kind": domain.Row{"type": "string", "const": "research-writing"}, "research": ref("ResearchMethodExecutionV1")}, "schemaVersion", "kind", "research")
	lockSkill["required"] = append(lockSkill["required"].([]string), "domainExecution")
	variants := []domain.Row{}
	for _, v := range []struct{ kind, key, ref string }{{"claims.commit", "claims", "ResearchMethodClaimsCommitV1"}, {"outline.commit", "outline", "ResearchMethodOutlineCommitV1"}, {"draft.review", "draft", "ResearchMethodDraftCommitV1"}, {"translation.review", "translation", "ResearchMethodTranslationCommitV1"}} {
		variants = append(variants, obj(domain.Row{"action": ref("ResearchMethodActionV1"), "kind": domain.Row{"type": "string", "const": v.kind}, v.key: ref(v.ref)}, "action", "kind", v.key))
	}
	schemas["ResearchMethodEditRequestV1"] = domain.Row{"oneOf": variants}
	refreshVariants := []domain.Row{}
	for _, v := range []struct{ kind, key, ref string }{{"sources.rebase", "sources", "ResearchMethodSourceRebaseV1"}, {"text.import", "text", "ResearchMethodTextImportV1"}} {
		refreshVariants = append(refreshVariants, obj(domain.Row{"action": ref("ResearchMethodActionV1"), "kind": domain.Row{"type": "string", "const": v.kind}, v.key: ref(v.ref), "confirmed": domain.Row{"type": "boolean", "const": true}, "reason": StringSchema()}, "action", "kind", v.key, "confirmed", "reason"))
	}
	schemas["ResearchMethodRefreshRequestV1"] = domain.Row{"oneOf": refreshVariants}
	importVariants := []domain.Row{}
	for _, v := range []struct{ kind, key, ref string }{{"article", "sections", "ResearchMethodSectionBlocksV1"}, {"spoken-script", "mappings", "ResearchMethodTranslationMapRequestV1"}, {"shot-script", "mappings", "ResearchMethodTranslationMapRequestV1"}} {
		importVariants = append(importVariants, obj(domain.Row{"kind": domain.Row{"type": "string", "const": v.kind}, "scriptId": UUIDSchema(), "revision": domain.Row{"type": "integer"}, "sha256": StringSchema(), v.key: arr(ref(v.ref))}, "kind", "scriptId", "revision", "sha256", v.key))
	}
	schemas["ResearchMethodTextImportV1"] = domain.Row{"oneOf": importVariants}
	shotVariants := []domain.Row{}
	for _, v := range []struct{ kind, key, ref string }{{"requirement", "requirement", "ResearchMethodShotRequirementV1"}, {"propose", "proposal", "ResearchMethodShotProposalV1"}, {"apply", "apply", "ResearchMethodShotApplyV1"}} {
		shotVariants = append(shotVariants, obj(domain.Row{"action": ref("ResearchMethodActionV1"), "kind": domain.Row{"type": "string", "const": v.kind}, "beforeTranslationDigest": StringSchema(), v.key: ref(v.ref), "confirmed": domain.Row{"type": "boolean", "const": true}, "reason": StringSchema()}, "action", "kind", "beforeTranslationDigest", v.key, "confirmed", "reason"))
	}
	schemas["ResearchMethodShotRequestV1"] = domain.Row{"oneOf": shotVariants}
	proposal := []domain.Row{}
	for _, v := range []struct{ stage, key, ref string }{{"claims", "claims", "ResearchMethodClaimsProposalV1"}, {"outline", "outline", "ResearchMethodOutlineProposalV1"}, {"section", "section", "ResearchMethodSectionProposalV1"}, {"spoken-script", "translation", "ResearchMethodTranslationProposalV1"}, {"shot-script", "translation", "ResearchMethodTranslationProposalV1"}} {
		proposal = append(proposal, obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "stage": domain.Row{"type": "string", "const": v.stage}, v.key: ref(v.ref)}, "schemaVersion", "stage", v.key))
	}
	schemas["ResearchMethodProposalV1"] = domain.Row{"oneOf": proposal}
	for name, fields := range map[string]map[string][]string{"ResearchMethodTranslationRequestV1": {"kind": {"spoken-script", "shot-script"}}, "ResearchMethodTranslationCommitV1": {"kind": {"spoken-script", "shot-script"}}, "ResearchMethodControlV1": {"kind": {"pause", "resume", "end"}}, "ResearchMethodModelRequestV1": {"stage": {"claims", "outline", "section", "spoken-script", "shot-script"}}, "ResearchMethodClaimV1": {"kind": {"fact", "inference", "opinion"}}, "ResearchMethodClaimDecisionV1": {"verdict": {"source-supported", "conflicted", "contradicted", "inference-reviewed", "opinion-reviewed", "unverified"}}} {
		s := schemas[name].(domain.Row)
		p := s["properties"].(domain.Row)
		for key, values := range fields {
			p[key] = domain.Row{"type": "string", "enum": values}
		}
	}
	operation := func(input, output string, get bool) domain.Row {
		out := domain.Row{"summary": "Original scoped research-writing operation; model content is a proposal, human decisions remain explicit; unknown submission recovers only by its original ID", "responses": domain.Row{"200": domain.Row{"description": "Exact typed preview, durable original receipt or current-author read; inspect receipt state", "content": domain.Row{"application/json": domain.Row{"schema": ref(output)}}}, "400": domain.Row{"description": "Invalid or conflicting complete input"}, "403": domain.Row{"description": "Current actor or credential lacks access"}, "404": domain.Row{"description": "Original record unavailable; absence does not authorize a replacement submission"}, "503": domain.Row{"description": "Unavailable; retain original identity and clear cached sensitive source views"}}}
		if input != "" {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(input)}}}
		}
		if get {
			out["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
		}
		return out
	}
	const base = "/projects/{projectID}/research-methods"
	const run = base + "/invocations/{invocationID}"
	for _, v := range []struct{ path, input, output string }{{run + "/package-preview", "ResearchMethodPackageRequestV1", "ResearchMethodPackagePlanV1"}, {run + "/package", "ResearchMethodPackageHTTPV1", "ResearchMethodPackageReceiptV1"}, {run + "/refresh-preview", "ResearchMethodRefreshRequestV1", "ResearchMethodRefreshPlanV1"}, {run + "/refresh", "ResearchMethodRefreshPlanV1", "ResearchMethodRefreshReceiptV1"}, {run + "/shot-preview", "ResearchMethodShotRequestV1", "ResearchMethodShotCommandPlanV1"}, {run + "/shot", "ResearchMethodShotHTTPV1", "ResearchMethodShotReceiptV1"}, {run + "/translation-preview", "ResearchMethodTranslationRequestV1", "ResearchMethodTranslationTextPlanV1"}, {run + "/translation", "ResearchMethodTranslationHTTPV1", "ResearchMethodTranslationTextReceiptV1"}, {base + "/preview", "ResearchMethodInvocationRequestV1", "ResearchMethodPreviewV1"}, {base + "/invocations", "CreateResearchMethodInvocationV1", "ResearchMethodAdmissionV1"}, {run + "/edit-preview", "ResearchMethodEditRequestV1", "ResearchMethodEditPlanV1"}, {run + "/edit", "ResearchMethodEditPlanV1", "ResearchMethodEditReceiptV1"}, {run + "/text-preview", "ResearchMethodSectionRequestV1", "ResearchMethodTextPlanV1"}, {run + "/text", "ResearchMethodTextHTTPV1", "ResearchMethodTextReceiptV1"}, {run + "/text-undo-preview", "ResearchMethodTextUndoRequestV1", "ResearchMethodTextUndoPlanV1"}, {run + "/text-undo", "ResearchMethodUndoHTTPV1", "ResearchMethodUndoReceiptV1"}, {run + "/model-preview", "ResearchMethodModelRequestV1", "ResearchMethodModelPreviewV1"}, {run + "/model", "CreateResearchMethodModelV1", "ResearchMethodModelReceiptV1"}, {run + "/control", "ResearchMethodControlV1", "ResearchMethodControlReceiptV1"}} {
		paths[v.path] = domain.Row{"post": operation(v.input, v.output, false)}
	}
	for _, v := range []struct{ path, output string }{{run + "/receipts/package/{messageID}", "ResearchMethodPackageReceiptV1"}, {run + "/packages/{packageID}", "ResearchMethodPublishedPackageV1"}, {run + "/receipts/refresh/{messageID}", "ResearchMethodRefreshReceiptV1"}, {run + "/receipts/shot/{messageID}", "ResearchMethodShotReceiptV1"}, {run + "/receipts/translation/{messageID}", "ResearchMethodTranslationTextReceiptV1"}, {base + "/history", "ResearchMethodHistoryPageV1"}, {run, "ResearchMethodProjectionV1"}, {run + "/admission", "ResearchMethodAdmissionV1"}, {run + "/records", "ResearchMethodRecordIndexV1"}, {run + "/receipts/edit/{messageID}", "ResearchMethodEditReceiptV1"}, {run + "/receipts/text/{messageID}", "ResearchMethodTextReceiptV1"}, {run + "/receipts/text-undo/{messageID}", "ResearchMethodUndoReceiptV1"}, {run + "/receipts/model/{messageID}", "ResearchMethodModelReceiptV1"}, {run + "/receipts/control/{messageID}", "ResearchMethodControlReceiptV1"}} {
		op := operation("", v.output, true)
		if v.path == base+"/history" || v.path == run+"/records" {
			params := op["parameters"].([]domain.Row)
			params = append(params, domain.Row{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50, "default": 20}}, domain.Row{"name": "cursor", "in": "query", "schema": StringSchema()})
			if v.path == run+"/records" {
				params = append(params, domain.Row{"name": "recordsRevision", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 0}, "description": "Pin the original operation index while paging; recheck this version after reading the final projection"})
			}
			op["parameters"] = params
		}
		paths[v.path] = domain.Row{"get": op}
	}
	paths[run+"/packages/{packageID}/download"] = domain.Row{"get": domain.Row{"summary": "Download the exact private fixed ZIP after current actor/source checks; no public publication", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Actual ZIP bytes matching saved SHA256 and size", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}}}}

}
