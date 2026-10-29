package harness

import (
	"strings"
	"testing"

	"orafo/internal/drama"
)

// The collaboration metadata filter derives its unsupported set from the drama
// first-batch contract. The generated SQL must contain every executable task
// and role exactly once so a widened contract cannot be filtered as unsupported
// by accident, and a narrowed one cannot leak developer-only rows.
func TestProjectCollaborationUnsupportedSQLFollowsDramaContract(t *testing.T) {
	sql := projectCollaborationUnsupportedDramaTaskSQL()
	for _, task := range drama.InitialTaskTypes() {
		if !strings.Contains(sql, "'"+task+"'") {
			t.Fatalf("generated filter missing task %s", task)
		}
	}
	for _, role := range drama.InitialRoleIDs() {
		if !strings.Contains(sql, "'"+role+"'") {
			t.Fatalf("generated filter missing role %s", role)
		}
	}
	if strings.Count(sql, "db.task_type NOT IN") != 1 || strings.Count(sql, "db.role_id NOT IN") != 1 {
		t.Fatal("generated filter shape changed")
	}
	if len(drama.InitialTaskTypes()) != 6 || len(drama.InitialRoleIDs()) != 3 {
		t.Fatal("first-batch contract widened without review; update consumers deliberately")
	}
}
