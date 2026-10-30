package drama

import (
	"fmt"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const SpecialtyTextExecution = "specialty_text"
const SpecialtyReadOperation = "drama.specialty.input.read"

// This exact registry is independent of the 36 unique-role professional tasks.
// A specialty is not an alias, tool inheritance rule, or a media capability.
type SpecialtyTaskDefinition struct {
	TaskType        string         `json:"taskType"`
	RoleID          string         `json:"roleId"`
	ProfileID       string         `json:"profileId"`
	Revision        int64          `json:"revision"`
	DisplayName     string         `json:"displayName"`
	OutputType      string         `json:"outputType"`
	SourceAdapter   string         `json:"sourceAdapter"`
	SubmitOperation string         `json:"submitOperation"`
	Instructions    string         `json:"instructions"`
	PayloadSchema   map[string]any `json:"payloadSchema"`
}

func specialtyDefinitions() []SpecialtyTaskDefinition {
	definitions := []SpecialtyTaskDefinition{
		{TaskType: "canon.knowledge.audit", RoleID: "continuity", ProfileID: "continuity/canon_epistemic", DisplayName: "正史与知情审阅", OutputType: "canon_knowledge_audit", SourceAdapter: "canon.v1", Instructions: "Audit the actual canonical script and editorial story state at the explicit authored story point. Distinguish world facts, character belief and audience disclosure. Missing acquisition order or stale anchors remains unresolved. Do not infer chronology from narrative block order or claim actual audience understanding."},
		{TaskType: "canon.change_impact", RoleID: "continuity", ProfileID: "continuity/canon_epistemic", DisplayName: "正史变更影响建议", OutputType: "canon_change_impact", SourceAdapter: "canon.v1", Instructions: "Trace the explicitly proposed change only through the selected existing facts and actual knowledge/obligation anchors. The request is hypothetical, not adopted canon. Report bounded downstream candidates and missing evidence, never assert a complete project-wide impact graph or rewrite canon."},
		{TaskType: "delivery.spec.compile", RoleID: "edit_delivery", ProfileID: "edit_delivery/delivery_technical", DisplayName: "正式交付清单建议", OutputType: "delivery_spec_manifest", SourceAdapter: "delivery.v1", Instructions: "Compile a reviewable manifest proposal from the exact formal delivery revision, declared specification and recorded file/source mappings. Copy immutable file identities, sourceCoverage.complete and review.approvalState exactly. Preserve every source coverage note; a formal revision with an open review is not approved. Database records do not prove physical playback, listening, external exchange compatibility or publication. Never produce a file or approval receipt."},
		{TaskType: "delivery.reopen.review", RoleID: "edit_delivery", ProfileID: "edit_delivery/delivery_technical", DisplayName: "完整工程回开记录审阅", OutputType: "delivery_reopen_review", SourceAdapter: "delivery.v1", Instructions: "Review the real scoped project-import receipt linked to the selected formal delivery and original source project. Copy sourceCoverage.complete and review.approvalState exactly, preserving all source coverage notes. An open formal review is not approval. Distinguish a successful import record, remaining source/anchor warnings, actual playback and external-format roundtrip. Only the first has a receipt here; do not claim unseen byte, player or external-tool checks."},
		{TaskType: "evaluation.case.design", RoleID: "final_qc", ProfileID: "final_qc/capability_evaluation", DisplayName: "固定原例评测用例候选", OutputType: "evaluation_case_candidates", SourceAdapter: "evaluation.v1", Instructions: "Design bounded evaluation case candidates only from explicitly selected original author evaluations, fixed task/configuration/budget and actual receipts. Preserve failures, uncertainty and disagreement. Do not copy unrelated customer projects, invent scores, run experiments or publish cases."},
		{TaskType: "evaluation.version.compare", RoleID: "final_qc", ProfileID: "final_qc/capability_evaluation", DisplayName: "固定双版本原例比较", OutputType: "evaluation_version_comparison", SourceAdapter: "evaluation.v1", Instructions: "Compare the selected real pair under the exact same observed source/goal/route/budget digest and two different fixed definition revisions. Preserve original human scores exactly. One observed pair is not causal or general quality evidence, and a model's own opinion is not an independent human rating. Never activate or publish a definition."},
	}
	for i := range definitions {
		d := &definitions[i]
		d.Revision = 1
		d.SubmitOperation = "drama.specialty." + d.OutputType + ".submit"
		d.PayloadSchema = specialtyPayloadSchema(d.TaskType)
	}
	return definitions
}

var specialtyCatalogEntries = specialtyDefinitions()

func SpecialtyTasks() []SpecialtyTaskDefinition {
	out := make([]SpecialtyTaskDefinition, len(specialtyCatalogEntries))
	for i, task := range specialtyCatalogEntries {
		task.PayloadSchema = cloneMap(task.PayloadSchema)
		out[i] = task
	}
	return out
}
func SpecialtyTask(taskType string) (SpecialtyTaskDefinition, bool) {
	for _, d := range specialtyCatalogEntries {
		if d.TaskType == taskType {
			d.PayloadSchema = cloneMap(d.PayloadSchema)
			return d, true
		}
	}
	return SpecialtyTaskDefinition{}, false
}

func specialtyPayloadSchema(taskType string) map[string]any {
	text := func(max int) map[string]any {
		return map[string]any{"type": "string", "minLength": 1, "maxLength": max}
	}
	id := map[string]any{"type": "string", "format": "uuid"}
	hash := map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	list := func(item map[string]any, min, max int) map[string]any {
		return map[string]any{"type": "array", "items": item, "minItems": min, "maxItems": max}
	}
	ids := func(min int) map[string]any { v := list(id, min, 200); v["uniqueItems"] = true; return v }
	props := map[string]any{"summary": text(4000), "limitations": list(text(2000), 1, 32), "evidence": closedObject(map[string]any{"sourceRefIds": map[string]any{"type": "array", "items": map[string]any{"const": "specialty-source"}, "minItems": 1, "maxItems": 1}, "readReceiptIds": map[string]any{"type": "array", "items": text(128), "minItems": 1, "maxItems": 1}}, []string{"sourceRefIds", "readReceiptIds"})}
	required := []string{"summary", "limitations", "evidence"}
	add := func(name string, schema map[string]any) { props[name] = schema; required = append(required, name) }
	switch taskType {
	case "canon.knowledge.audit", "canon.change_impact":
		add("storyPoint", closedObject(map[string]any{"blockId": id, "order": map[string]any{"type": "integer", "minimum": 0, "maximum": 1000000}}, []string{"blockId", "order"}))
		add("findings", list(closedObject(map[string]any{"detail": text(2000), "recordIds": ids(0), "blockIds": ids(0), "state": map[string]any{"enum": []string{"conflict", "needs_review", "supported_editorial_record"}}}, []string{"detail", "recordIds", "blockIds", "state"}), 0, 100))
		if taskType == "canon.change_impact" {
			add("affectedRecordIds", ids(1))
			add("changesProposedOnly", map[string]any{"const": true})
		}
	case "delivery.spec.compile":
		add("deliveryRevisionId", id)
		add("sourceCoverageComplete", map[string]any{"type": "boolean"})
		add("approvalState", map[string]any{"enum": []string{"recorded_approved", "not_approved", "not_checked"}})
		add("manifestEntries", list(closedObject(map[string]any{"requirementId": text(128), "kind": text(64), "assetId": id, "sha256": hash, "size": map[string]any{"type": "integer", "minimum": 0, "maximum": 9007199254740991}}, []string{"requirementId", "kind", "assetId", "sha256", "size"}), 1, 64))
		add("physicalFilesChecked", map[string]any{"const": false})
	case "delivery.reopen.review":
		add("sourceCoverageComplete", map[string]any{"type": "boolean"})
		add("approvalState", map[string]any{"enum": []string{"recorded_approved", "not_approved", "not_checked"}})
		for _, name := range []string{"deliveryRevisionId", "reopenedProjectId", "importRecordId"} {
			add(name, id)
		}
		add("archiveSHA256", hash)
		add("reopenConclusion", map[string]any{"enum": []string{"import_record_only", "needs_review"}})
		add("physicalPlaybackChecked", map[string]any{"const": false})
		add("externalRoundtripChecked", map[string]any{"const": false})
	case "evaluation.case.design":
		add("evaluationIds", ids(1))
		add("cases", list(closedObject(map[string]any{"caseId": text(80), "sourceEvaluationId": id, "category": map[string]any{"enum": []string{"positive", "negative", "scope", "recovery", "quality", "cost"}}, "inputDescription": text(2000), "expectedChecks": list(text(1000), 1, 16), "noModelScore": map[string]any{"const": true}}, []string{"caseId", "sourceEvaluationId", "category", "inputDescription", "expectedChecks", "noModelScore"}), 1, 32))
		add("approvedForPublication", map[string]any{"const": false})
	case "evaluation.version.compare":
		add("leftEvaluationId", id)
		add("rightEvaluationId", id)
		add("ratings", list(closedObject(map[string]any{"evaluationId": id, "score": map[string]any{"type": "integer", "minimum": 0, "maximum": 5}}, []string{"evaluationId", "score"}), 2, 2))
		add("sameObservedInputs", map[string]any{"const": true})
		add("causalConclusionAllowed", map[string]any{"const": false})
	}
	return closedObject(props, required)
}

func registerSpecialtyTasks(compiler *jsonschema.Compiler, tasks *[]TaskDefinition, ops *[]OperationDefinition) error {
	read := OperationDefinition{OperationID: SpecialtyReadOperation, Available: true, AllowedRoles: []string{"continuity", "edit_delivery", "final_qc"}, SideEffect: "read", Idempotency: "original task/generation/call/input digest; complete frozen specialty source only"}
	read.InputSchema = closedObject(map[string]any{"inputRefId": map[string]any{"const": "specialty-source"}}, []string{"inputRefId"})
	read.OutputSchema = closedObject(map[string]any{"inputRefId": map[string]any{"const": "specialty-source"}, "sourceDigest": map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "sourceSchema": map[string]any{"enum": []string{"canon.v1", "delivery.v1", "evaluation.v1"}}, "dataJson": map[string]any{"type": "string", "minLength": 2, "maxLength": 1048576}, "coverage": closedObject(map[string]any{"readReceiptId": map[string]any{"type": "string", "minLength": 1}, "complete": map[string]any{"const": true}}, []string{"readReceiptId", "complete"})}, []string{"inputRefId", "sourceDigest", "sourceSchema", "dataJson", "coverage"})
	if err := registerProfessionalOperation(compiler, read, ops); err != nil {
		return err
	}
	for _, entry := range SpecialtyTasks() {
		if _, exists := state.tasks[entry.TaskType]; exists {
			return fmt.Errorf("duplicate specialty task %s", entry.TaskType)
		}
		result := closedObject(map[string]any{"schemaVersion": map[string]any{"const": 1}, "taskType": map[string]any{"const": entry.TaskType}, "inputDigest": map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "payload": entry.PayloadSchema, "unresolved": map[string]any{"type": "array", "maxItems": 32, "items": map[string]any{"type": "string", "minLength": 1, "maxLength": 2000}}}, []string{"schemaVersion", "taskType", "inputDigest", "payload", "unresolved"})
		id := schemaBase + entry.TaskType + ".result.json"
		result["$id"], result["$schema"] = id, "https://json-schema.org/draft/2020-12/schema"
		if err := compiler.AddResource(id, result); err != nil {
			return err
		}
		compiled, err := compiler.Compile(id)
		if err != nil {
			return err
		}
		state.validators[entry.TaskType+":payload"] = compiled
		state.taskSchemas[entry.TaskType] = cloneMap(result)
		submit := OperationDefinition{OperationID: entry.SubmitOperation, Available: true, AllowedRoles: []string{entry.RoleID}, SideEffect: "proposal", Idempotency: "original task/generation/call/input digest; proposal only, never adoption or publication"}
		submit.InputSchema = closedObject(map[string]any{"expectedInputDigest": map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "payload": entry.PayloadSchema, "replacesProposalId": map[string]any{"type": "null"}}, []string{"expectedInputDigest", "payload", "replacesProposalId"})
		submit.OutputSchema = closedObject(map[string]any{"proposalRefId": map[string]any{"type": "string", "minLength": 1}, "outputType": map[string]any{"const": entry.OutputType}, "state": map[string]any{"const": "submitted"}, "inputDigest": map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "notApplied": map[string]any{"const": true}}, []string{"proposalRefId", "outputType", "state", "inputDigest", "notApplied"})
		if err = registerProfessionalOperation(compiler, submit, ops); err != nil {
			return err
		}
		task := TaskDefinition{TaskType: entry.TaskType, DisplayName: entry.DisplayName, ExecutionKind: SpecialtyTextExecution, TargetKinds: []string{"entity"}, RequiredInputs: []string{"fixed-specialty-profile", "typed-specialty-source", "task-instruction"}, RoleID: entry.RoleID, OutputType: entry.OutputType, ReviewerRoleID: "script_reviewer", ValidatorIDs: []string{"specialty.schema", "specialty.evidence", "specialty.proposal_consistency"}, OperationIDs: []string{SpecialtyReadOperation, entry.SubmitOperation}, Available: true}
		*tasks = append(*tasks, task)
		state.tasks[entry.TaskType] = task
	}
	return nil
}
