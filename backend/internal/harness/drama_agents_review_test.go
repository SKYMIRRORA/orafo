package harness

import (
	"encoding/json"
	"testing"
)

func TestDramaRecheckResolutionRequiresIndependentCompleteCandidate(t *testing.T) {
	_, b := dramaRuntimeFixture()
	b.TaskType = "script.recheck"
	var view dramaBlockRead
	_ = json.Unmarshal(b.Resources[0].Data, &view)
	view.ScriptRefID = "candidate-script"
	b.Resources = append(b.Resources, DramaFrozenResource{InputRefID: "candidate-script", Kind: "candidate_script", ID: "original-artifact", Data: marshal(view)}, DramaFrozenResource{InputRefID: "finding-1", Kind: "drama_finding", ID: "finding-1"})
	read, _ := dramaReadFrozen(b, dramaReadArgs{InputRefID: "candidate-script"}, "candidate-read", nil)
	var v map[string]any
	_ = json.Unmarshal(dramaRuntimeReview(read), &v)
	v["reviewedRefId"] = "candidate-script"
	v["resolvedFindingIds"] = []string{"finding-1"}
	if err := validateDramaRecheckResolution(b, marshal(v), []json.RawMessage{marshal(read)}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"script.audit", "episode.revise"} {
		bad := b
		bad.TaskType = kind
		if err := validateDramaRecheckResolution(bad, marshal(v), []json.RawMessage{marshal(read)}); err == nil {
			t.Fatalf("%s closed a finding", kind)
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"unbound", func(v map[string]any) { v["resolvedFindingIds"] = []string{"other"} }},
		{"duplicate", func(v map[string]any) { v["resolvedFindingIds"] = []string{"finding-1", "finding-1"} }},
		{"partial", func(v map[string]any) { v["reviewScope"].(map[string]any)["blockIds"] = []string{"b1"} }},
		{"omitted", func(v map[string]any) { v["coverage"].(map[string]any)["omittedTargets"] = []string{"b1"} }},
		{"newfinding", func(v map[string]any) { v["findings"] = []any{map[string]any{"findingId": "new"}} }},
		{"unresolved", func(v map[string]any) { v["unresolved"] = []string{"uncertain"} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			var bad map[string]any
			_ = json.Unmarshal(marshal(v), &bad)
			test.mutate(bad)
			if err := validateDramaRecheckResolution(b, marshal(bad), []json.RawMessage{marshal(read)}); err == nil {
				t.Fatal("incomplete recheck closed original finding")
			}
		})
	}
	base, _ := dramaReadFrozen(b, dramaReadArgs{InputRefID: "script-1"}, "base-read", nil)
	v["coverage"].(map[string]any)["readReceiptIds"] = []string{"base-read"}
	if err := validateDramaRecheckResolution(b, marshal(v), []json.RawMessage{marshal(base), marshal(read)}); err == nil {
		t.Fatal("baseline receipts substituted for cited candidate reads")
	}
}
