package harness

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func diffClone(s Skill) Skill { var next Skill; _ = json.Unmarshal(marshal(s), &next); return next }
func requireDiff(t *testing.T, diffs []MethodDifference, kind string) MethodDifference {
	t.Helper()
	for _, d := range diffs {
		if d.Kind == kind {
			return d
		}
	}
	t.Fatalf("actual change missing: %s; got %s", kind, marshal(diffs))
	return MethodDifference{}
}

func TestMethodExecutionDiffBudgetOnlyAndPublishedHash(t *testing.T) {
	old := builtinSettingImageSample()
	next := diffClone(old)
	next.Execution.Stages[0].Budget.MaxOutputTokens = 4096
	diffs := methodDifferences(old, next, nil, nil)
	if len(diffs) != 1 {
		t.Fatalf("budget-only change incorrectly reported: %s", marshal(diffs))
	}
	d := requireDiff(t, diffs, "execution.stage.budget.maxOutputTokens.changed")
	if d.Before != float64(1000) || d.After != float64(4096) || !strings.Contains(d.Name, "整理文字设定") {
		t.Fatal(d)
	}
	if methodSkillHash(old) != "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1" {
		t.Fatal("published 1.0.0 changed")
	}
	if len(methodDifferences(old, diffClone(old), nil, nil)) != 0 {
		t.Fatal("unchanged contract reported changed")
	}
}

func TestMethodExecutionDiffEdgesSourcesChecksAndStageMembership(t *testing.T) {
	old := invocationMethodFixture()
	next := diffClone(old)
	next.Execution.Stages[1].DependsOn = []string{}
	next.Execution.Stages[1].TextInputs = []MethodStageTextV1{}
	next.Execution.Stages[1].RequiresReview = false
	next.Execution.Stages[1].Output = "text_candidate"
	next.Execution.Targets[0].AllowedObjectTypes = []string{"note", "image"}
	next.Execution.Results[0].StageID = "picture"
	next.Checks = []string{"candidate_registered"}
	diffs := methodDifferences(old, next, nil, nil)
	for _, kind := range []string{"execution.stage.dependsOn.changed", "execution.stage.textInputs.changed", "execution.stage.requiresReview.changed", "execution.stage.output.changed", "execution.targets.changed", "execution.results.changed", "checks.changed"} {
		requireDiff(t, diffs, kind)
	}
	if requireDiff(t, diffs, "execution.stage.requiresReview.changed").After != false {
		t.Fatal("false review requirement lost")
	}
	next = diffClone(old)
	next.Execution.Stages[0].ID = "new-stage"
	diffs = methodDifferences(old, next, nil, nil)
	requireDiff(t, diffs, "execution.stage.added")
	requireDiff(t, diffs, "execution.stage.removed")
	next = diffClone(old)
	next.Execution.Stages[0], next.Execution.Stages[1] = next.Execution.Stages[1], next.Execution.Stages[0]
	requireDiff(t, methodDifferences(old, next, nil, nil), "execution.stages.order.changed")
	next.Execution = nil
	requireDiff(t, methodDifferences(old, next, nil, nil), "execution.removed")
	requireDiff(t, methodDifferences(next, old, nil, nil), "execution.added")
}

// Walk every serialized leaf, including all six budget axes. This catches a
// newly added contract field even when no label has been added yet.
func TestMethodExecutionDiffEverySerializedLeafRemainsVisible(t *testing.T) {
	old := invocationMethodFixture()
	var document map[string]any
	_ = json.Unmarshal(marshal(old.Execution), &document)
	var walk func(any, []any)
	walk = func(value any, location []any) {
		switch v := value.(type) {
		case map[string]any:
			for key, child := range v {
				walk(child, append(append([]any{}, location...), key))
			}
		case []any:
			for index, child := range v {
				walk(child, append(append([]any{}, location...), index))
			}
		default:
			next := diffClone(old)
			var changed any
			_ = json.Unmarshal(marshal(next.Execution), &changed)
			parent := changed
			for _, segment := range location[:len(location)-1] {
				if key, ok := segment.(string); ok {
					parent = parent.(map[string]any)[key]
				} else {
					parent = parent.([]any)[segment.(int)]
				}
			}
			var replacement any
			switch x := v.(type) {
			case string:
				replacement = x + "-changed"
			case bool:
				replacement = !x
			case float64:
				replacement = x + 1
			default:
				t.Fatalf("uncovered leaf %v", location)
			}
			last := location[len(location)-1]
			if key, ok := last.(string); ok {
				parent.(map[string]any)[key] = replacement
			} else {
				parent.([]any)[last.(int)] = replacement
			}
			_ = json.Unmarshal(marshal(changed), next.Execution)
			if len(methodDifferences(old, next, nil, nil)) == 0 {
				t.Fatalf("execution field hidden: %v", location)
			}
		}
	}
	walk(document, nil)
}

func TestMethodExecutionDiffFutureStageFieldAndInvalidIndexFallback(t *testing.T) {
	old := []any{map[string]any{"id": "a", "title": "A", "futureRule": "old"}}
	next := []any{map[string]any{"id": "a", "title": "A", "futureRule": "new"}}
	requireDiff(t, methodStageDifferences(old, next), "execution.stage.futureRule.changed")
	next = append(next, next[0])
	requireDiff(t, methodStageDifferences(old, next), "execution.stages.changed")
}

func TestMethodExecutionDiffPGActualHTTPBuiltinVersionsPreserveOriginalLock(t *testing.T) {
	f, _, _ := invocationPGFixture(t)
	ctx := context.Background()
	old := builtinSettingImageSample()
	next := builtinSettingImageSampleV101()
	id := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(old)))
	original := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(old)))
	var lockBefore, lockAfter []byte
	if e := f.s.Pool.QueryRow(ctx, `SELECT payload FROM runtime_method_dependency_locks WHERE id=$1`, original.DependencyLockID).Scan(&lockBefore); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(f.svc.Handler())
	defer server.Close()
	readPreview := func(ref, filename string) MethodInstallPreview {
		values := url.Values{"projectId": {f.project.ID}, "kind": {"install.select_version"}, "installId": {id}, "targetRef": {ref}}
		response, e := server.Client().Get(server.URL + "/method-installs/preview?" + values.Encode())
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		bytes, e := io.ReadAll(response.Body)
		if e != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("HTTP preview %d: %s %v", response.StatusCode, bytes, e)
		}
		var preview MethodInstallPreview
		if e = json.Unmarshal(bytes, &preview); e != nil {
			t.Fatal(e)
		}
		if !preview.Ready || preview.Install.SelectedVersion != "1.0.0" || preview.Install.DependencyLockID != original.DependencyLockID {
			t.Fatalf("original selection changed: %s", bytes)
		}
		if dir := os.Getenv("ORAFO_METHOD_DIFF_WIRE_DIR"); dir != "" {
			if e = os.MkdirAll(dir, 0700); e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, filename+".json"), bytes, 0600); e != nil {
				t.Fatal(e)
			}
		}
		return preview
	}
	unchanged := readPreview(methodRef(old), "builtin-v100-same-preview")
	if len(unchanged.Differences) != 0 {
		t.Fatal(unchanged.Differences)
	}
	preview := readPreview(methodRef(next), "builtin-v100-to-v101-preview")
	d := requireDiff(t, preview.Differences, "execution.stage.budget.maxOutputTokens.changed")
	if d.Before != float64(1000) || d.After != float64(4096) {
		t.Fatal(d)
	}
	requireDiff(t, preview.Differences, "execution.stage.instructions.changed")
	if preview.Target == nil || preview.Target.Version != "1.0.1" || methodSkillHash(*preview.Target) != methodSkillHash(next) {
		t.Fatal("target preview is not actual published definition")
	}
	// Internal dependency locks are deliberately excluded from the public wire.
	if preview.Lock != nil {
		t.Fatal("private dependency lock leaked to HTTP preview")
	}
	internalPreview, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.select_version", id, methodRef(next), f.a.Gateway)
	if e != nil || internalPreview.Lock == nil || internalPreview.Lock.SkillHash != methodSkillHash(next) {
		t.Fatal("internal actual lock mismatch", e)
	}
	if e := f.s.Pool.QueryRow(ctx, `SELECT payload FROM runtime_method_dependency_locks WHERE id=$1`, original.DependencyLockID).Scan(&lockAfter); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(lockBefore, lockAfter) || methodSkillHash(old) != "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1" {
		t.Fatal("original published source/lock changed")
	}
	if f.calls.Load() != 0 {
		t.Fatal("preview dispatched provider")
	}
}
