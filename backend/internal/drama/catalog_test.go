package drama

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestExecutableRegistryKeepsUnavailableCapabilitiesClosed(t *testing.T) {
	catalog := Catalog()
	if catalog.Profile != Profile || catalog.Revision != 1 || len(catalog.Digest) != 64 || len(catalog.Roles) != 36 || len(catalog.Tasks) != 79 || len(catalog.Operations) != 103 {
		t.Fatalf("incomplete catalog: %+v", catalog)
	}
	availableRoles, availableTasks, availableOperations := 0, 0, 0
	for _, role := range catalog.Roles {
		if role.Available {
			availableRoles++
		} else if role.AvailabilityReason == "" {
			t.Fatal("unavailable role has no explanation")
		}
	}
	for _, task := range catalog.Tasks {
		if task.Available {
			availableTasks++
		}
	}
	for _, operation := range catalog.Operations {
		if operation.Available {
			availableOperations++
		}
	}
	if availableRoles != 36 || availableTasks != 48 || availableOperations != 57 {
		t.Fatalf("unexpected enabled surface %d/%d/%d", availableRoles, availableTasks, availableOperations)
	}
	if _, err := Task("final_qc.evidence_review"); Code(err) != "DRAMA_TASK_UNAVAILABLE" {
		t.Fatalf("unimplemented task accepted: %v", err)
	}
	if AllowsOperation("script.audit", "drama.script.patch.propose") || AllowsOperation("episode.draft", "drama.review.findings.submit") || AllowsOperation("episode.draft", "drama.story.state.read") {
		t.Fatal("role or unavailable tool escaped allowlist")
	}
	for _, taskType := range []string{"episode.draft", "episode.revise", "script.audit", "script.recheck"} {
		operations, err := OperationsForTask(taskType)
		if err != nil {
			t.Fatal(err)
		}
		if len(operations) != 2 {
			t.Fatalf("%s has %d tools", taskType, len(operations))
		}
		for _, operation := range operations {
			if !AllowsOperation(taskType, operation.OperationID) {
				t.Fatal("registry emitted denied tool")
			}
			assertNoRefs(t, operation.InputSchema)
			assertNoRefs(t, operation.OutputSchema)
		}
		schema, err := SchemaForTask(taskType)
		if err != nil {
			t.Fatal(err)
		}
		assertNoRefs(t, schema)
	}
	first, _ := OperationsForTask("script.audit")
	first[0].InputSchema["malicious"] = true
	again, _ := OperationsForTask("script.audit")
	if _, ok := again[0].InputSchema["malicious"]; ok {
		t.Fatal("callers can mutate registry")
	}
}

func TestDirectorOnlyEmitsImplementedPlanningTools(t *testing.T) {
	want := map[string]bool{"drama.script.revision.read": true, "drama.capabilities.read": true, "drama.scene.design.propose": true, "drama.scene.coverage.propose": true, "drama.shots.plan.propose": true}
	for _, taskType := range []string{"shot.plan", "shot.revise"} {
		task, err := Task(taskType)
		if err != nil || task.RoleID != "director" {
			t.Fatal(task, err)
		}
		operations, err := OperationsForTask(taskType)
		if err != nil || len(operations) != len(want) {
			t.Fatal(operations, err)
		}
		for _, op := range operations {
			if !want[op.OperationID] {
				t.Fatal("unexpected director tool", op.OperationID)
			}
			assertNoRefs(t, op.InputSchema)
			assertNoRefs(t, op.OutputSchema)
		}
		if AllowsOperation(taskType, "drama.script.patch.propose") || AllowsOperation(taskType, "drama.story.state.read") || AllowsOperation(taskType, "drama.media.video.generate") {
			t.Fatal("director escaped text planning")
		}
		schema, err := SchemaForTask(taskType)
		if err != nil {
			t.Fatal(err)
		}
		assertNoRefs(t, schema)
		for _, kind := range []string{"scene_design", "coverage_plan"} {
			raw, _ := json.Marshal(RoleResult{SchemaVersion: 1, TaskType: taskType, InputDigest: strings.Repeat("a", 64), Payload: json.RawMessage(`{"kind":"` + kind + `"}`), Unresolved: []string{}})
			if ValidatePayload(taskType, raw) == nil {
				t.Fatal("intermediate scene/coverage accepted as final shot plan")
			}
		}
	}
	if _, err := Task("scene.blocking"); Code(err) != "DRAMA_TASK_UNAVAILABLE" {
		t.Fatal("separate scene task silently enabled", err)
	}
}
func assertNoRefs(t *testing.T, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		if _, ok := x["$ref"]; ok {
			t.Fatal("unresolved ref reached provider schema")
		}
		for _, value := range x {
			assertNoRefs(t, value)
		}
	case []any:
		for _, value := range x {
			assertNoRefs(t, value)
		}
	}
}

func TestPinnedFixturesAndExactTaskDiscriminator(t *testing.T) {
	var fixtures []struct {
		Name, RoleID, TaskType string
		Payload                json.RawMessage
		ExpectedValid          bool
	}
	raw, err := contractFS.ReadFile("contracts/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, fixture := range fixtures {
		if !initialTasks[fixture.TaskType] {
			continue
		}
		checked++
		t.Run(fixture.Name, func(t *testing.T) {
			result := RoleResult{SchemaVersion: 1, TaskType: fixture.TaskType, InputDigest: strings.Repeat("a", 64), Payload: fixture.Payload, Unresolved: []string{}}
			raw, _ := json.Marshal(result)
			err := ValidatePayload(fixture.TaskType, raw)
			if (err == nil) != fixture.ExpectedValid {
				t.Fatalf("fixture validity=%v expected=%v: %v", err == nil, fixture.ExpectedValid, err)
			}
			if fixture.ExpectedValid {
				var authority map[string]any
				json.Unmarshal(raw, &authority)
				authority["contractPassed"] = true
				injected, _ := json.Marshal(authority)
				if ValidatePayload(fixture.TaskType, injected) == nil {
					t.Fatal("model authority accepted")
				}
				otherTask := "script.audit"
				if fixture.TaskType == otherTask {
					otherTask = "episode.draft"
				}
				if ValidatePayload(otherTask, raw) == nil {
					t.Fatal("mismatched task output accepted")
				}
			}
		})
	}
	if checked < 6 {
		t.Fatalf("too few applicable fixtures: %d", checked)
	}
}

func TestPinnedContractsParity(t *testing.T) {
	entries, err := contractFS.ReadDir("contracts")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		local, _ := contractFS.ReadFile("contracts/" + entry.Name())
		source, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "design", "2026-10-21-drama-agent-spec", "contracts", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(local, source) {
			t.Fatalf("executable contract drift: %s", entry.Name())
		}
	}
}

func TestRegistryReadsDoNotShareMutableDefinitions(t *testing.T) {
	var wg sync.WaitGroup
	errors := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tools, err := OperationsForTask("episode.revise")
			if err != nil {
				errors <- err
				return
			}
			tools[0].InputSchema["local-test-only"] = true
			_, err = SchemaForTask("script.recheck")
			if err != nil {
				errors <- err
			}
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	tools, err := OperationsForTask("episode.revise")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tools[0].InputSchema["local-test-only"]; ok {
		t.Fatal("concurrent caller modified registry")
	}
}

func TestStrictJSONBeforeValidation(t *testing.T) {
	for _, raw := range []string{`{"x":1,"x":2}`, `{"x":{"a":1,"a":2}}`, `{"x":1} {}`, `{"x":"\ud800"}`, `{"x":"\udc00"}`, `{"x":"\ud800\u0001"}`} {
		var out map[string]any
		if StrictDecode([]byte(raw), &out) == nil {
			t.Fatalf("accepted ambiguous JSON %s", raw)
		}
	}
	var out struct {
		X string `json:"x"`
	}
	if StrictDecode([]byte(`{"x":"\ud83d\ude00"}`), &out) != nil || out.X != "😀" {
		t.Fatal("valid surrogate pair rejected")
	}
	if StrictDecode([]byte(`{"x":"yes","actorId":"forged"}`), &out) == nil {
		t.Fatal("unknown field accepted")
	}
	if ValidateArguments("drama.script.revision.read", []byte(`{"inputRefId":"script-1"}`)) != nil {
		t.Fatal("valid fixed read args rejected")
	}
	if ValidateArguments("drama.script.revision.read", []byte(`{"inputRefId":"script-1","actorId":"forged"}`)) == nil {
		t.Fatal("tool authority injection accepted")
	}
	if Code(ValidateArguments("drama.media.prepare_input", []byte(`{}`))) != "DRAMA_TOOL_UNAVAILABLE" {
		t.Fatal("unimplemented media tool accepted")
	}
}

func TestRangesAndReworkRoutes(t *testing.T) {
	if (TimeRange{Start: 2, EndExclusive: 2, RateNum: 25, RateDen: 1}).Validate() == nil {
		t.Fatal("zero-length range accepted")
	}
	if (ScriptAnchor{ScriptID: "s", ScriptRevision: 1, BlockID: "b", ScalarStart: 3, ScalarEnd: 2}).Validate() == nil {
		t.Fatal("reversed scalar range accepted")
	}
	target, ok := ReworkTarget("episode_writer", "EPISODE_SCOPE_EXCEEDED")
	if !ok || target != "episode.revise" {
		t.Fatal("reviewed scope error route missing")
	}
	if _, ok = ReworkTarget("episode_writer", "invented-error"); ok {
		t.Fatal("unknown rework code accepted")
	}
	if ValidateCommon("TimeRange", []byte(`{"start":0,"endExclusive":1,"rateNum":25,"rateDen":1}`)) != nil {
		t.Fatal("valid shared range rejected")
	}
	if ValidateCommon("TimeRange", []byte(`{"start":0,"endExclusive":1,"rateNum":25,"rateDen":1,"actorId":"forged"}`)) == nil {
		t.Fatal("shared object not closed")
	}
}

func TestDigestJCSSafeIntegerSubset(t *testing.T) {
	left, err := Digest(json.RawMessage("{ \"z\": 2, \"a\": 1 }"))
	if err != nil {
		t.Fatal(err)
	}
	right, err := Digest(map[string]any{"a": 1, "z": 2})
	if err != nil || left != right {
		t.Fatal("whitespace/order changed identity")
	}
	value := json.RawMessage(`{"\ue000":"x","😀":"line\u2028break","a":-0}`)
	got, err := Digest(value)
	if err != nil {
		t.Fatal(err)
	}
	wantBytes := []byte("{\"a\":0,\"😀\":\"line\u2028break\",\"\ue000\":\"x\"}")
	sum := sha256.Sum256(wantBytes)
	if got != hex.EncodeToString(sum[:]) {
		t.Fatalf("not UTF-16 JCS key/string encoding: %s", got)
	}
	for _, raw := range []string{`{"revision":9007199254740992}`, `{"revision":1.5}`, `{"revision":1e0}`, `{"revision":1,"revision":2}`} {
		if _, err := Digest(json.RawMessage(raw)); err == nil {
			t.Fatalf("unsafe input accepted %s", raw)
		}
	}
	if _, err := Digest(map[string]string{"source": string([]byte{0xff})}); err == nil {
		t.Fatal("invalid native Unicode silently replaced")
	}
}
