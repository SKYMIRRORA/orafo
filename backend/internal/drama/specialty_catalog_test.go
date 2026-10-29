package drama

import (
	"encoding/json"
	"strings"
	"testing"
)

func specialtyTestPayload(task string) map[string]any {
	id1, id2 := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	out := map[string]any{"summary": "Bounded recorded evidence", "limitations": []string{"No physical observation or automatic publication"}, "evidence": map[string]any{"sourceRefIds": []string{"specialty-source"}, "readReceiptIds": []string{"actual-source-read"}}}
	switch task {
	case "canon.knowledge.audit", "canon.change_impact":
		out["storyPoint"] = map[string]any{"blockId": id1, "order": 0}
		out["findings"] = []any{}
		if task == "canon.change_impact" {
			out["affectedRecordIds"] = []string{id2}
			out["changesProposedOnly"] = true
		}
	case "delivery.spec.compile":
		out["sourceCoverageComplete"], out["approvalState"] = false, "not_checked"
		out["deliveryRevisionId"] = id1
		out["manifestEntries"] = []any{map[string]any{"requirementId": id2, "kind": "cover", "assetId": id2, "sha256": strings.Repeat("a", 64), "size": 10}}
		out["physicalFilesChecked"] = false
	case "delivery.reopen.review":
		out["sourceCoverageComplete"], out["approvalState"] = false, "not_checked"
		out["deliveryRevisionId"] = id1
		out["reopenedProjectId"] = id2
		out["importRecordId"] = id2
		out["archiveSHA256"] = strings.Repeat("a", 64)
		out["reopenConclusion"] = "import_record_only"
		out["physicalPlaybackChecked"] = false
		out["externalRoundtripChecked"] = false
	case "evaluation.case.design":
		out["evaluationIds"] = []string{id1}
		out["cases"] = []any{map[string]any{"caseId": "case_one", "sourceEvaluationId": id1, "category": "negative", "inputDescription": "Original failure", "expectedChecks": []string{"Retain original receipt"}, "noModelScore": true}}
		out["approvedForPublication"] = false
	case "evaluation.version.compare":
		out["leftEvaluationId"], out["rightEvaluationId"] = id1, id2
		out["ratings"] = []any{map[string]any{"evaluationId": id1, "score": 1}, map[string]any{"evaluationId": id2, "score": 3}}
		out["sameObservedInputs"] = true
		out["causalConclusionAllowed"] = false
	}
	return out
}

func TestSpecialtyRegistrySixExactIndependentStrictContracts(t *testing.T) {
	if len(ProfessionalTasks()) != 36 {
		t.Fatal("specialty changed unique-role professional registry")
	}
	seen := map[string]bool{}
	for _, task := range SpecialtyTasks() {
		if _, generic := ProfessionalTask(task.TaskType); generic || seen[task.SubmitOperation] {
			t.Fatal("specialty borrowed a generic contract or submit", task)
		}
		seen[task.SubmitOperation] = true
		registered, err := Task(task.TaskType)
		if err != nil || registered.ExecutionKind != SpecialtyTextExecution || registered.RoleID != task.RoleID || len(registered.OperationIDs) != 2 || registered.OperationIDs[0] != SpecialtyReadOperation || registered.OperationIDs[1] != task.SubmitOperation {
			t.Fatal(registered, err)
		}
		payload := specialtyTestPayload(task.TaskType)
		raw, _ := json.Marshal(map[string]any{"schemaVersion": 1, "taskType": task.TaskType, "inputDigest": strings.Repeat("a", 64), "payload": payload, "unresolved": []string{}})
		if err = ValidatePayload(task.TaskType, raw); err != nil {
			t.Fatal(task.TaskType, err)
		}
		payload["automaticPublication"] = true
		raw, _ = json.Marshal(map[string]any{"schemaVersion": 1, "taskType": task.TaskType, "inputDigest": strings.Repeat("a", 64), "payload": payload, "unresolved": []string{}})
		if ValidatePayload(task.TaskType, raw) == nil {
			t.Fatal("unknown specialty result field accepted", task.TaskType)
		}
	}
	if len(seen) != 6 {
		t.Fatal("six independent submits are required")
	}
	for _, unknown := range []string{"professional.continuity", "canon.future", "delivery.spec.compile.extra", "evaluation.version.compare.v2"} {
		if _, ok := SpecialtyTask(unknown); ok {
			t.Fatal("specialty inferred from name", unknown)
		}
	}
}
