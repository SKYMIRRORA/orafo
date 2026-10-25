package data

import (
	"orafo/internal/domain"
	"testing"
)

func TestTimelineCommandReceiptNarrowKindsAndProof(t *testing.T) {
	for _, kind := range []string{"timeline.edit", "clip.upsert", "clip.replaceTake", "clip.audio.fades.set", "caption.upsert", "caption.delete", "track.update"} {
		if !isTimelineReceiptCommand(kind) || !completeReceiptKind(domain.Command{Type: kind}, "") || !completeUndoKind(kind) {
			t.Fatal("missing existing timeline kind", kind)
		}
	}
	for _, kind := range []string{"asset.import", "entity.update", "clip.delete", "project.import", "clip.rate.set", "clip.visual.set", "arbitrary"} {
		if isTimelineReceiptCommand(kind) {
			t.Fatal("expanded unrelated command", kind)
		}
	}
	c := domain.Command{CommandID: domain.ID(), Type: "track.update", WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), Payload: marshalJSON(domain.Row{"id": "11111111-1111-4111-8111-111111111111", "muted": true})}
	row := domain.Row{"id": "11111111-1111-4111-8111-111111111111", "workspace_id": c.WorkspaceID, "project_id": c.ProjectID, "branch_id": c.BranchID, "revision": 2}
	r := domain.Result{Changes: []domain.Change{{ResourceType: "track", ResourceID: domain.String(row, "id"), Before: row, After: row}}}
	if !validTimelineReceiptChanges(c, r) {
		t.Fatal("valid admitted track proof refused")
	}
	r.Changes[0].After = domain.Row{"id": row["id"], "workspace_id": c.WorkspaceID, "project_id": domain.ID(), "branch_id": c.BranchID, "revision": 2}
	if validTimelineReceiptChanges(c, r) {
		t.Fatal("cross-project proof accepted")
	}
	r.Changes[0].After = row
	r.Changes[0].ResourceType = "entity"
	if validTimelineReceiptChanges(c, r) {
		t.Fatal("unrelated mutation proof accepted")
	}
}
