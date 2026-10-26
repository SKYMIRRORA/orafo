package httpapi

import (
	"testing"

	"orafo/internal/domain"
)

func TestProjectTeamOpenAPIHasActualScopesAndReceipts(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerProjectTeamOpenAPI(paths, schemas)
	for _, path := range []string{"/projects/{projectID}/team", "/projects/{projectID}/team/commands", "/projects/{projectID}/team/commands/{commandID}", "/projects/{projectID}/team/executions"} {
		if paths[path] == nil {
			t.Fatal("missing team route", path)
		}
	}
	cmd := schemas["ProjectTeamCommand"].(domain.Row)
	if cmd["additionalProperties"] != false || len(cmd["required"].([]string)) != 4 {
		t.Fatal("command must preserve exact identity and reject unknown fields", cmd)
	}
	// Go embedding is flat on the wire; its task/generation must not disappear
	// when metadata is included in the public team snapshot schema.
	summary := schemas["RuntimeCoreReadDomainTeamExecutionSummary"].(domain.Row)["properties"].(domain.Row)
	for _, field := range []string{"planId", "taskId", "generation", "actorId", "available", "state"} {
		if summary[field] == nil {
			t.Fatal("missing actual execution field", field)
		}
	}
}
