package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestSpecialtySourcesPGOriginalFormalFreezeAndActualImportRecords(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	delivery := f.freeze(t)
	id := domain.String(delivery, "id")
	read := func(reopened string) (SpecialtyDeliveryEvidence, error) {
		tx, err := f.s.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		v, err := SpecialtyDeliveryEvidenceTx(ctx, tx, f.p, f.pr.ID, f.pr.BranchID, id, reopened)
		if err == nil {
			err = tx.Commit(ctx)
		}
		return v, err
	}
	first, err := read("")
	if err != nil || len(first.Files) != 3 || len(first.SourceMappings) == 0 || first.EvidenceScope != "formal_records_only_no_physical_playback_or_external_roundtrip" {
		t.Fatal("actual Store freeze not consumable as recorded specialty evidence", first, err)
	}
	if first.SourceCoverage.Complete || len(first.SourceCoverage.Notes) == 0 || first.Review.Status != "open" || first.Review.ApprovalState != "not_approved" || first.Review.DecisionCoverageComplete || first.Review.Required == 0 {
		t.Fatal("formal freeze or partial source was promoted to approved/fully observed", first.SourceCoverage, first.Review)
	}
	again, err := read("")
	if err != nil || Hash(string(marshalJSON(first))) != Hash(string(marshalJSON(again))) {
		t.Fatal("clock sampling changed immutable specialty evidence", err)
	}
	snapshot, audit, err := f.s.ArchiveSnapshot(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	proof := map[string]domain.Row{}
	for _, asset := range snapshot.Assets {
		proof[domain.String(asset, "id")] = domain.Row{"name": asset["name"], "mime_type": asset["mimeType"], "size": asset["size"], "sha256": asset["sha256"], "storage_key": "specialty-owned-import-" + domain.String(asset, "id"), "width": asset["width"], "height": asset["height"], "duration_ms": asset["durationMs"]}
	}
	imported, err := f.s.ImportProject(ctx, f.p, domain.ID(), Hash("complete-owned-domain-archive-import"), "Specialty import evidence", snapshot, proof, marshalJSON(audit))
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := read(imported.Project.ID)
	if err != nil || reopened.Reopen == nil || reopened.Reopen.SourceProjectID != f.pr.ID || reopened.Reopen.ImportRecordID == "" || reopened.Reopen.ArchiveSHA256 != Hash("complete-owned-domain-archive-import") {
		t.Fatal("actual original import record not consumed", reopened, err)
	}
	if _, err = read(f.pr.ID); err == nil {
		t.Fatal("ordinary source project invented a successful import")
	}
	var originalGraph []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT use_dependencies FROM delivery_revisions WHERE id=$1`, id).Scan(&originalGraph); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []string{"unknown-note", "blocking-note", "drop-mapping"} {
		var graph deliveryUseGraph
		if json.Unmarshal(originalGraph, &graph) != nil {
			t.Fatal("missing actual frozen graph")
		}
		switch variant {
		case "unknown-note":
			graph.Coverage.Notes = append(graph.Coverage.Notes, domain.DeliveryUseCoverageNote{RequirementID: first.Files[0].RequirementID, Code: "future_scope_not_registered", Message: "unknown cannot be treated as observed"})
		case "blocking-note":
			graph.Coverage.Notes[0].Blocking = true
		case "drop-mapping":
			kept := []domain.DeliveryUseDependency{}
			for _, d := range graph.Dependencies {
				if d.RequirementID != f.doc.Deliverables[1].ID {
					kept = append(kept, d)
				}
			}
			graph.Dependencies = kept
			graph.Coverage.DependencyCount = len(kept)
			assets := map[string]bool{}
			for _, d := range kept {
				assets[d.AssetID] = true
			}
			graph.Coverage.AssetCount = len(assets)
		}
		if _, err = f.s.Pool.Exec(ctx, `UPDATE delivery_revisions SET use_dependencies=$2 WHERE id=$1`, id, marshalJSON(graph)); err != nil {
			t.Fatal(err)
		}
		if _, err = read(""); err == nil {
			t.Fatal("damaged actual formal source was accepted", variant)
		}
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE delivery_revisions SET use_dependencies=$2 WHERE id=$1`, id, originalGraph); err != nil {
		t.Fatal(err)
	}
	var original []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT files FROM delivery_revisions WHERE id=$1`, id).Scan(&original); err != nil {
		t.Fatal(err)
	}
	var files []domain.DeliveryFile
	if json.Unmarshal(original, &files) != nil {
		t.Fatal("missing actual file fixtures")
	}
	files[0].SHA256 = Hash("not-the-original-file")
	if _, err = f.s.Pool.Exec(ctx, `UPDATE delivery_revisions SET files=$2 WHERE id=$1`, id, marshalJSON(files)); err != nil {
		t.Fatal(err)
	}
	if _, err = read(""); err == nil {
		t.Fatal("a changed registered file digest became verified evidence")
	}
}
