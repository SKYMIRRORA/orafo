package harness

import "testing"

func TestArtifactProvenanceSeparatesAdmittedGoalFromActualWirePrompt(t *testing.T) {
	run := Run{ID: "original-run", Goal: "原客户端已审阅需求", Scope: Scope{BranchID: "original-branch"}, ReferenceInputs: []FrozenReferenceInput{{Role: "firstFrame", VersionPolicy: "fixed", SourceEntityID: "original-shot", SHA256: "original-source-hash"}}}
	wire := map[string]any{"prompt": "服务端起始帧canonical投影", "requestGoal": "不能由供应商伪造的需求", "runId": "forged-run"}
	actual := ArtifactProvenance(run, wire)
	if actual["requestGoal"] != run.Goal || actual["prompt"] != wire["prompt"] || actual["runId"] != run.ID {
		t.Fatal("audit Goal and actual wire prompt were conflated", actual)
	}
	if wire["requestGoal"] != "不能由供应商伪造的需求" || wire["runId"] != "forged-run" {
		t.Fatal("source artifact provenance mutated")
	}
	// The map is exactly what survives ZIP serialization; no runtime lookup is
	// required to compare the original client request after import.
	if actual["requestGoal"] == actual["prompt"] {
		t.Fatal("canonical wire prompt disguised as original caller input")
	}
	if reference := actual["referenceInputs"].([]FrozenReferenceInput)[0]; reference.Role != "firstFrame" || reference.SourceEntityID != "original-shot" || reference.SHA256 != "original-source-hash" {
		t.Fatal("actual frozen first frame was not preserved for archive fallback")
	}
	run.ReferenceInputs[0].SHA256 = "later-changed-run-copy"
	if actual["referenceInputs"].([]FrozenReferenceInput)[0].SHA256 != "original-source-hash" {
		t.Fatal("archive provenance references alias mutable Run slices")
	}
}
