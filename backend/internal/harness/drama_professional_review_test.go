package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"orafo/internal/drama"
)

func professionalReviewUnitFixture(t *testing.T) (DramaTaskBinding, map[string]any, []json.RawMessage) {
	t.Helper()
	_, binding := professionalUnitBinding(t, "script_reviewer")
	writerPayload := professionalPayloadFixtures(t)["episode_writer"]
	writerPayload["sceneBeats"].([]any)[0].(map[string]any)["turn"] = "原转折"
	report := marshal(map[string]any{"schemaVersion": 1, "taskType": professionalWriterTask, "inputDigest": strings.Repeat("a", 64), "payload": writerPayload, "unresolved": []any{}})
	if err := drama.ValidatePayload(professionalWriterTask, report); err != nil {
		t.Fatal("unit candidate must preserve the complete real writer contract", err)
	}
	binding.Resources = append(binding.Resources, DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: uuid.NewString(), Revision: 1, Digest: dramaHash(json.RawMessage(report)), Data: report})
	payload := professionalPayloadFixtures(t)["script_reviewer"]
	payload["findings"] = []any{}
	payload["limitations"] = []any{}
	payload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": []any{}}
	refs, reads := []string{}, []string{}
	receipts := []json.RawMessage{}
	for _, ref := range []string{"professional-source", "candidate-source"} {
		read, err := dramaProfessionalRead(binding, marshal(map[string]any{"inputRefId": ref}), "read-"+ref)
		if err != nil {
			t.Fatal(err)
		}
		receipts = append(receipts, read)
		refs, reads = append(refs, ref), append(reads, "read-"+ref)
	}
	payload["evidence"] = map[string]any{"sourceRefIds": refs, "readReceiptIds": reads}
	return binding, payload, receipts
}

func TestProfessionalCandidateReviewOptInAndActualRead(t *testing.T) {
	writer, err := drama.Task(professionalWriterTask)
	if err != nil || writer.ReviewerRoleID != "final_qc" || len(writer.OperationIDs) != 2 {
		t.Fatal("opt-in text review changed the old frozen task definition", writer, err)
	}
	binding, payload, receipts := professionalReviewUnitFixture(t)
	if err := validateProfessionalEvidence(binding, marshal(payload), receipts); err != nil {
		t.Fatal(err)
	}
	if err := drama.ValidatePayload(binding.TaskType, []byte(dramaE2ERoleResult(binding.TaskType, strings.Repeat("a", 64), payload))); err != nil {
		t.Fatal(err)
	}
	if err := validateProfessionalEvidence(binding, marshal(payload), receipts[:1]); err == nil {
		t.Fatal("unread candidate accepted")
	}
	ordinary := binding
	ordinary.Resources = ordinary.Resources[:1]
	if err := validateProfessionalCandidateReview(ordinary, marshal(payload)); err == nil {
		t.Fatal("unbound candidate authority accepted")
	}
	delete(payload, "candidateReview")
	if err := validateProfessionalCandidateReview(binding, marshal(payload)); err == nil {
		t.Fatal("candidate review used standalone advisory shape")
	}
	for _, marker := range []string{"findingId", "code", "path", "recheckRule"} {
		payload["findings"] = []any{map[string]any{marker: ""}}
		if err := validateProfessionalCandidateReview(ordinary, marshal(payload)); err == nil {
			t.Fatal("standalone forged marker", marker)
		}
	}
}

func TestProfessionalJSONPointerPreservesTypedPayloadAndStrictAddress(t *testing.T) {
	root := map[string]any{"a/b": map[string]any{"~key": []any{json.Number("9007199254740993")}}, "": "empty"}
	for pointer, wanted := range map[string]string{"/a~1b/~0key/0": "9007199254740993", "/": "empty"} {
		value, ok := professionalPointer(root, pointer)
		if !ok || value != wanted && value != json.Number(wanted) {
			t.Fatal(pointer, value, ok)
		}
	}
	if _, ok := professionalPointer(root, ""); !ok {
		t.Fatal("root pointer rejected")
	}
	for _, pointer := range []string{"#/a", "a/b", "/a~2b", "/a~", "/a~1b/~0key/01", "/a~1b/~0key/-", "/a~1b/~0key/-1", "/missing"} {
		if _, ok := professionalPointer(root, pointer); ok {
			t.Fatal("invalid pointer accepted", pointer)
		}
	}
}

func TestProfessionalRecheckDerivesOnlyCompleteSupportedClosure(t *testing.T) {
	binding, payload, receipts := professionalReviewUnitFixture(t)
	for _, id := range []string{"finding-1", "finding-2"} {
		finding := dramaStoredFinding{FindingID: id, Code: professionalFindingCode, Classification: "semantic", Severity: "required", AnchorIDs: []string{"/sceneBeats/0/turn"}, ExpectedChange: "可见动作", OwnerTaskType: professionalWriterTask, RecheckRule: "核对改后动作"}
		raw := marshal(finding)
		binding.Resources = append(binding.Resources, DramaFrozenResource{InputRefID: "finding-" + id, Kind: "drama_finding", ID: id, Revision: 1, Digest: dramaHash(json.RawMessage(raw)), Data: raw})
	}
	review := payload["candidateReview"].(map[string]any)
	resolution := func(id string) map[string]any {
		return map[string]any{"findingId": id, "path": "/sceneBeats/0/turn", "outcome": "supported", "evidence": "已实际读取当前候选动作字段。"}
	}
	review["resolutions"] = []any{resolution("finding-2"), resolution("finding-1")}
	if err := validateProfessionalEvidence(binding, marshal(payload), receipts); err != nil {
		t.Fatal(err)
	}
	ids, err := professionalResolvedFindingIDs(binding, marshal(payload), nil)
	if err != nil || strings.Join(ids, ",") != "finding-1,finding-2" {
		t.Fatal(ids, err)
	}
	for _, mode := range []string{"new finding", "limitation", "unresolved", "unverified", "partial", "foreign", "duplicate", "wrong path"} {
		t.Run(mode, func(t *testing.T) {
			var changed map[string]any
			_ = json.Unmarshal(marshal(payload), &changed)
			review := changed["candidateReview"].(map[string]any)
			rows := review["resolutions"].([]any)
			unresolved := []string{}
			switch mode {
			case "new finding":
				changed["findings"] = []any{map[string]any{"findingId": "new", "code": professionalFindingCode, "sourceRefId": "candidate-source", "path": "", "recheckRule": "继续核对", "issue": "仍有问题", "suggestedRevision": "局部修订"}}
			case "limitation":
				changed["limitations"] = []string{"缺少进一步证据"}
			case "unresolved":
				unresolved = []string{"尚未核清"}
			case "unverified":
				rows[0].(map[string]any)["outcome"] = "unverified"
			case "partial":
				review["resolutions"] = rows[:1]
			case "foreign":
				rows[0].(map[string]any)["findingId"] = "foreign"
			case "duplicate":
				rows[0].(map[string]any)["findingId"] = "finding-1"
			case "wrong path":
				rows[0].(map[string]any)["path"] = ""
			}
			ids, _ := professionalResolvedFindingIDs(binding, marshal(changed), unresolved)
			if len(ids) != 0 {
				t.Fatal("incomplete review closed original findings", ids)
			}
		})
	}
}

func TestProfessionalPreviousIsOnlyOriginalReworkDiagnostic(t *testing.T) {
	_, binding := professionalUnitBinding(t, "episode_writer")
	binding.TaskID, binding.Generation = "writer-task", 2
	previous := DramaFrozenResource{InputRefID: "professional-previous", Kind: "professional_previous", ID: "old-artifact", Revision: 1}
	if professionalReadableResource(binding, previous) {
		t.Fatal("previous candidate without original receipt readable")
	}
	receipt := DramaReworkReceipt{ID: "original-rework", TargetTaskID: binding.TaskID, TargetTaskType: professionalWriterTask, Generation: 1}
	binding.Resources = append(binding.Resources, DramaFrozenResource{Kind: "rework_plan", Data: marshal(receipt)})
	if !professionalReadableResource(binding, previous) {
		t.Fatal("original prior generation not readable")
	}
	previous.Revision = 2
	if professionalReadableResource(binding, previous) {
		t.Fatal("same generation disguised as previous")
	}
	previous.Revision = 1
	binding.TaskID = "other-task"
	if professionalReadableResource(binding, previous) {
		t.Fatal("another writer's candidate readable")
	}
}

func TestProfessionalLocalReworkRejectsUnrequestedPayloadChanges(t *testing.T) {
	_, binding := professionalUnitBinding(t, "episode_writer")
	binding.TaskID, binding.Generation = "writer", 2
	before := map[string]any{"sceneBeats": []any{map[string]any{"turn": "旧转折", "goal": "保留目标"}}, "evidence": map[string]any{"sourceRefIds": []any{"professional-source"}}, "exact": "9007199254740993"}
	report := marshal(map[string]any{"schemaVersion": 1, "taskType": professionalWriterTask, "payload": before})
	previous := DramaFrozenResource{InputRefID: "professional-previous", Kind: "professional_previous", ID: "old", Revision: 1, Data: report, Digest: dramaHash(json.RawMessage(report))}
	finding := dramaStoredFinding{FindingID: "f", Code: professionalFindingCode, OwnerTaskType: professionalWriterTask, AnchorIDs: []string{"/sceneBeats/0/turn"}}
	rawFinding := marshal(finding)
	binding.Resources = append(binding.Resources, previous, DramaFrozenResource{Kind: "rework_plan", Data: marshal(DramaReworkReceipt{TargetTaskID: "writer", TargetTaskType: professionalWriterTask, Generation: 1})}, DramaFrozenResource{Kind: "drama_finding", ID: "f", Data: rawFinding, Digest: dramaHash(json.RawMessage(rawFinding))})
	after := map[string]any{"sceneBeats": []any{map[string]any{"turn": "新转折", "goal": "保留目标"}}, "evidence": map[string]any{"sourceRefIds": []any{"professional-source", "professional-previous"}}, "exact": "9007199254740993"}
	if err := validateProfessionalReworkLocality(binding, marshal(after)); err != nil {
		t.Fatal(err)
	}
	after["sceneBeats"].([]any)[0].(map[string]any)["goal"] = "偷偷改写目标"
	if err := validateProfessionalReworkLocality(binding, marshal(after)); err == nil {
		t.Fatal("rework widened beyond the original finding's pointer")
	}
	after["sceneBeats"].([]any)[0].(map[string]any)["goal"] = "保留目标"
	after["exact"] = "9007199254740992"
	if err := validateProfessionalReworkLocality(binding, marshal(after)); err == nil {
		t.Fatal("rework lost exact large JSON integer")
	}
}
