package drama

import "testing"

func TestExternalCatalogOnlyAvailable(t *testing.T) {
	ext := ExternalCatalog()
	if len(ext.Tasks) == 0 || len(ext.Operations) == 0 {
		t.Fatal("expected some available tasks/operations")
	}
	for _, task := range ext.Tasks {
		if !task.Available {
			t.Fatalf("external catalog leaked unavailable task %s", task.TaskType)
		}
	}
	for _, op := range ext.Operations {
		if !op.Available {
			t.Fatalf("external catalog leaked unavailable operation %s", op.OperationID)
		}
	}
	for _, role := range ext.Roles {
		if !role.Available {
			t.Fatalf("external catalog leaked unavailable role %s", role.RoleID)
		}
	}
}

func TestFirstBatchImplementationGapVsFullContract(t *testing.T) {
	full := Catalog()
	ext := ExternalCatalog()
	if len(full.Tasks) <= len(ext.Tasks) {
		t.Fatalf("expected full contract tasks (%d) to exceed available surface (%d)", len(full.Tasks), len(ext.Tasks))
	}
	if len(full.Operations) <= len(ext.Operations) {
		t.Fatalf("expected full contract operations (%d) to exceed available surface (%d)", len(full.Operations), len(ext.Operations))
	}
	unavailable := 0
	for _, task := range full.Tasks {
		if !task.Available {
			unavailable++
			if task.AvailabilityReason == "" {
				t.Fatalf("unavailable task %s missing reason", task.TaskType)
			}
		}
	}
	if unavailable < 10 {
		t.Fatalf("expected a documented contract/implementation gap, got unavailable=%d", unavailable)
	}
	// Classic first-batch whitelist must remain executable.
	for taskType := range initialTasks {
		found := false
		for _, task := range ext.Tasks {
			if task.TaskType == taskType {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("classic first-batch task %s missing from ExternalCatalog", taskType)
		}
	}
}
