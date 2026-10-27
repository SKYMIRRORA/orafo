package httpapi

import (
	"orafo/internal/domain"
	"testing"
)

func TestDramaTaskPlanOpenAPIRejectsExecutionAuthority(t *testing.T) {
	_, schemas := dramaProductionOpenAPIFixture()
	validator := dramaProductionValidator(t, schemas, ref("DramaTaskPlanProposal"))
	proposal := domain.Row{"schemaVersion": 1, "projectId": "10000000-0000-4000-8000-000000000001", "branchId": "10000000-0000-4000-8000-000000000002", "targetObjectId": "10000000-0000-4000-8000-000000000003", "expectedObjectRevision": 1, "goal": "Draft and review", "steps": []any{domain.Row{"localId": "draft", "taskType": "episode.draft", "goal": "Draft the episode", "dependsOn": []string{}}}}
	if err := validator.Validate(dramaProductionJSON(t, proposal)); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"actorId", "budget", "approveTextCalls", "dispatch", "maxConcurrent"} {
		proposal[key] = true
		if validator.Validate(dramaProductionJSON(t, proposal)) == nil {
			t.Fatal("execution authority accepted", key)
		}
		delete(proposal, key)
	}
	properties := schemas["DramaProductionPrepareRequest"].(domain.Row)["properties"].(domain.Row)
	if properties["planSelection"] == nil {
		t.Fatal("original prepare cannot consume validated selection")
	}
}
