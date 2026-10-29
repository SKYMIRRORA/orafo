package drama

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
)

func TestProfessionalCatalogRegistersExactlyReviewedTextTasks(t *testing.T) {
	wantRoles := strings.Fields("producer topic_planner source_analyst head_writer episode_writer script_reviewer director storyboard_artist performance_director art scene_designer prop_designer image_prompt_compiler video_prompt_compiler continuity shot_execution sound voice_director music_supervisor edit_delivery final_qc release research_rights prose_editor comic_layout commerce_director knowledge_editor asset_coordinator spatial_previs graphic_designer animation_designer compositor colorist localization_editor accessibility_editor audience_researcher")
	definitions := ProfessionalTasks()
	if len(definitions) != len(wantRoles) {
		t.Fatalf("professional role count %d", len(definitions))
	}
	seenKinds := map[string]bool{}
	for i, d := range definitions {
		if d.RoleID != wantRoles[i] || d.TaskType != "professional."+d.RoleID || d.DisplayName == "" || d.Instructions == "" || d.OutputType == "" || seenKinds[d.OutputType] {
			t.Fatalf("invalid professional definition %+v", d)
		}
		seenKinds[d.OutputType] = true
		task, err := Task(d.TaskType)
		if err != nil || task.RoleID != d.RoleID || task.OutputType != d.OutputType || task.DisplayName != d.DisplayName || task.ExecutionKind != ProfessionalTextExecution || len(task.TargetKinds) != 1 || task.TargetKinds[0] != "entity" || strings.Join(task.RequiredInputs, ",") != "frozen-source,task-instruction" {
			t.Fatalf("inconsistent executable professional task: %+v %v", task, err)
		}
		forRole, ok := ProfessionalTaskForRole(d.RoleID)
		if !ok || forRole.TaskType != d.TaskType {
			t.Fatal("missing role lookup", d.RoleID)
		}
		operations, err := OperationsForTask(d.TaskType)
		if err != nil || len(operations) != 2 || operations[0].OperationID != ProfessionalReadOperation || operations[1].OperationID != "drama.professional."+d.RoleID+".submit" {
			t.Fatalf("professional task tools: %+v %v", operations, err)
		}
		for _, operation := range operations {
			if !AllowsOperation(d.TaskType, operation.OperationID) {
				t.Fatal("professional registry emitted denied operation")
			}
			assertNoRefs(t, operation.InputSchema)
			assertNoRefs(t, operation.OutputSchema)
		}
		if AllowsOperation(d.TaskType, "drama.media.video.generate") || AllowsOperation(d.TaskType, "drama.script.patch.propose") || AllowsOperation(d.TaskType, "drama.professional.producer.submit") && d.RoleID != "producer" {
			t.Fatal("professional text task escaped its tool boundary", d.RoleID)
		}
		schema, err := SchemaForTask(d.TaskType)
		if err != nil {
			t.Fatal(err)
		}
		assertNoRefs(t, schema)
		assertProfessionalObjectsClosed(t, d.PayloadSchema)
		properties := d.PayloadSchema["properties"].(map[string]any)
		if len(properties) < 7 || properties["kind"].(map[string]any)["const"] != d.OutputType || properties["data"] != nil {
			t.Fatal("generic professional output substituted for a typed task", d.RoleID)
		}
	}
	for _, unknown := range []string{"", "professional.unknown", "episode.draft", "professional.producer.extra"} {
		if _, ok := ProfessionalTask(unknown); ok {
			t.Fatal("invented professional task", unknown)
		}
	}
	// Registering a text specialty never enables the older production/media task.
	for _, old := range []string{"producer.plan", "source.extract", "art.asset_design", "sound.audio_review", "edit_delivery.conform_delivery", "final_qc.evidence_review", "release.channel_package"} {
		if _, err := Task(old); Code(err) != "DRAMA_TASK_UNAVAILABLE" {
			t.Fatal("legacy production task silently enabled", old, err)
		}
	}
}

func TestEveryProfessionalPayloadHasDistinctRequiredTypedFields(t *testing.T) {
	fixtures := professionalPayloadFixtures(t)
	for _, d := range ProfessionalTasks() {
		t.Run(d.RoleID, func(t *testing.T) {
			payload, ok := fixtures[d.RoleID]
			if !ok {
				t.Fatal("missing handwritten professional fixture")
			}
			assertProfessionalResult(t, d, payload, true)
			properties := d.PayloadSchema["properties"].(map[string]any)
			for _, required := range d.PayloadSchema["required"].([]any) {
				name := required.(string)
				bad := cloneMap(payload)
				delete(bad, name)
				assertProfessionalResult(t, d, bad, false)
			}
			for _, change := range []func(map[string]any){
				func(p map[string]any) { p["kind"] = "professional_wrong_kind" },
				func(p map[string]any) { p["summary"] = "" },
				func(p map[string]any) { p["adopted"] = true },
				func(p map[string]any) { p["evidence"].(map[string]any)["sourceRefIds"] = []any{} },
				func(p map[string]any) { p["evidence"].(map[string]any)["readReceiptIds"] = []any{} },
				func(p map[string]any) { p["evidence"].(map[string]any)["approved"] = true },
				func(p map[string]any) { p["limitations"] = []any{42} },
			} {
				bad := cloneMap(payload)
				change(bad)
				assertProfessionalResult(t, d, bad, false)
			}
			keys := make([]string, 0, len(properties))
			for name := range properties {
				if name != "kind" && name != "summary" && name != "evidence" && name != "limitations" {
					keys = append(keys, name)
				}
			}
			sort.Strings(keys)
			for _, name := range keys {
				bad := cloneMap(payload)
				bad[name] = 42
				assertProfessionalResult(t, d, bad, false)
			}
			submit := "drama.professional." + d.RoleID + ".submit"
			args := map[string]any{"expectedInputDigest": strings.Repeat("a", 64), "payload": payload, "replacesProposalId": nil}
			raw, _ := json.Marshal(args)
			if err := ValidateArguments(submit, raw); err != nil {
				t.Fatal("valid typed proposal rejected", err)
			}
			delete(args, "replacesProposalId")
			raw, _ = json.Marshal(args)
			if ValidateArguments(submit, raw) == nil {
				t.Fatal("ambiguous replacement identity accepted")
			}
			args["replacesProposalId"] = nil
			args["actorId"] = "forged"
			raw, _ = json.Marshal(args)
			if ValidateArguments(submit, raw) == nil {
				t.Fatal("proposal authority injection accepted")
			}
			receipt := map[string]any{"proposalRefId": "proposal-1", "outputType": d.OutputType, "state": "submitted", "inputDigest": strings.Repeat("a", 64), "notApplied": true}
			raw, _ = json.Marshal(receipt)
			if err := ValidateResult(submit, raw); err != nil {
				t.Fatal("valid proposal receipt rejected", err)
			}
			receipt["notApplied"] = false
			raw, _ = json.Marshal(receipt)
			if ValidateResult(submit, raw) == nil {
				t.Fatal("proposal receipt claimed adoption")
			}
		})
	}
}

func TestProfessionalReadIsFrozenDataAndCompleteReceiptOnly(t *testing.T) {
	if err := ValidateArguments(ProfessionalReadOperation, []byte(`{"inputRefId":"professional-source"}`)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"inputRefId":"professional-source","url":"https://invalid.local"}`, `{"inputRefId":"professional-source","inputRefId":"other"}`, `{"inputRefId":""}`} {
		if ValidateArguments(ProfessionalReadOperation, []byte(raw)) == nil {
			t.Fatal("invalid frozen read accepted", raw)
		}
	}
	read := map[string]any{"inputRefId": "professional-source", "sourceDigest": strings.Repeat("b", 64), "data": map[string]any{"text": "实际已冻结的原文", "sourceType": "text"}, "coverage": map[string]any{"readReceiptId": "read-1", "complete": true}}
	raw, _ := json.Marshal(read)
	if err := ValidateResult(ProfessionalReadOperation, raw); err != nil {
		t.Fatal(err)
	}
	read["coverage"].(map[string]any)["complete"] = false
	raw, _ = json.Marshal(read)
	if ValidateResult(ProfessionalReadOperation, raw) == nil {
		t.Fatal("incomplete read represented as complete professional input")
	}
}

func TestProfessionalRegistryCopiesAndStrictRequiredOperations(t *testing.T) {
	d, _ := ProfessionalTaskForRole("producer")
	d.PayloadSchema["properties"].(map[string]any)["forged"] = true
	again, _ := ProfessionalTask(d.TaskType)
	if again.PayloadSchema["properties"].(map[string]any)["forged"] != nil {
		t.Fatal("professional payload schema shared with a caller")
	}
	task, _ := Task(d.TaskType)
	task.TargetKinds[0], task.RequiredInputs[0] = "forged", "forged"
	actual, _ := Task(d.TaskType)
	if actual.TargetKinds[0] != "entity" || actual.RequiredInputs[0] != "frozen-source" {
		t.Fatal("task discovery fields shared with a caller")
	}
	// Deliberately corrupt only the in-memory test copy of the registry. New
	// professional tasks must fail closed, unlike the preserved legacy filtering.
	id := "drama.professional.producer.submit"
	op := state.ops[id]
	defer func() { state.ops[id] = op }()
	delete(state.ops, id)
	if _, err := OperationsForTask(d.TaskType); Code(err) != "DRAMA_TOOL_UNAVAILABLE" {
		t.Fatal("missing professional operation silently skipped", err)
	}
	state.ops[id] = op
	changed := op
	changed.Available = false
	state.ops[id] = changed
	if _, err := OperationsForTask(d.TaskType); Code(err) != "DRAMA_TOOL_UNAVAILABLE" {
		t.Fatal("unavailable professional operation silently skipped", err)
	}
	changed = op
	changed.AllowedRoles = []string{"episode_writer"}
	state.ops[id] = changed
	if _, err := OperationsForTask(d.TaskType); Code(err) != "DRAMA_TOOL_UNAVAILABLE" {
		t.Fatal("professional operation crossed role boundary", err)
	}
	state.ops[id] = op
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			definitions := ProfessionalTasks()
			definitions[0].PayloadSchema["local"] = true
			_, _ = SchemaForTask(definitions[0].TaskType)
		}()
	}
	wg.Wait()
	if ProfessionalTasks()[0].PayloadSchema["local"] != nil {
		t.Fatal("concurrent professional discovery mutated registry")
	}
}

func assertProfessionalResult(t *testing.T, d ProfessionalTaskDefinition, payload map[string]any, valid bool) {
	t.Helper()
	encoded, _ := json.Marshal(payload)
	raw, _ := json.Marshal(RoleResult{SchemaVersion: 1, TaskType: d.TaskType, InputDigest: strings.Repeat("a", 64), Payload: encoded, Unresolved: []string{}})
	err := ValidatePayload(d.TaskType, raw)
	if (err == nil) != valid {
		t.Fatalf("%s professional result valid=%v want=%v: %v", d.TaskType, err == nil, valid, err)
	}
}

func assertProfessionalObjectsClosed(t *testing.T, schema any) {
	t.Helper()
	switch value := schema.(type) {
	case map[string]any:
		if value["type"] == "object" && value["additionalProperties"] != false {
			t.Fatal("professional payload has open object")
		}
		for _, nested := range value {
			assertProfessionalObjectsClosed(t, nested)
		}
	case []any:
		for _, nested := range value {
			assertProfessionalObjectsClosed(t, nested)
		}
	}
}

// Handwritten role-specific wire fixtures, shared with the real Run/HTTP tests.
// Their evidence identifiers must be replaced by actual frozen-read receipts.
func professionalPayloadFixtures(t *testing.T) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/professional_payloads.json")
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]map[string]any
	if err := StrictDecode(raw, &out); err != nil || len(out) != 36 {
		t.Fatalf("invalid handwritten professional fixtures: %d %v", len(out), err)
	}
	return out
}
