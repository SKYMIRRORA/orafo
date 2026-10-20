package harness

import "testing"

func TestArtifactTargetSnapshotUsesOnlyFrozenMatchingEvidence(t *testing.T) {
	run := Run{ID: "run-original", Scope: Scope{BranchID: "branch-original", ObjectIDs: []string{"target-original"}}, TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: "target-original", Revision: 7}}
	source := map[string]any{"providerModel": "dispatched-model", "runId": "wrong-run", "targetSnapshot": "untrusted"}
	out := ArtifactProvenance(run, source)
	if out["providerModel"] != "dispatched-model" || out["runId"] != run.ID || out["branchId"] != run.Scope.BranchID || out["targetSnapshot"] != *run.TargetSnapshot {
		t.Fatalf("lost frozen or provider evidence: %v", out)
	}
	run.TargetSnapshot.Revision = 8
	if out["targetSnapshot"].(TargetSnapshot).Revision != 7 || source["runId"] != "wrong-run" || source["targetSnapshot"] != "untrusted" {
		t.Fatal("source or frozen snapshot was aliased")
	}
	for _, target := range []*TargetSnapshot{nil, {SchemaVersion: 2, EntityID: "target-original", Revision: 7}, {SchemaVersion: 1, EntityID: "foreign-target", Revision: 7}, {SchemaVersion: 1, EntityID: "target-original", Revision: 0}} {
		run.TargetSnapshot = target
		if _, ok := ArtifactProvenance(run, source)["targetSnapshot"]; ok {
			t.Fatal("invented or mismatched target evidence was retained", target)
		}
	}
	run.Scope.ObjectIDs = nil
	if _, ok := ArtifactProvenance(run, source)["targetSnapshot"]; ok {
		t.Fatal("project-level run gained a target")
	}
}
