package data

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"orafo/internal/domain"
)

// These are metadata-only technical source rows in an isolated test schema.
// They exercise real command/PG/graph contracts, not paid model/image quality.
func filmReviewAuditTake(t *testing.T, s *Store, p Principal, project domain.Project, entity string, version int) domain.Row {
	t.Helper()
	ctx := context.Background()
	asset, take := domain.ID(), domain.ID()
	sha, digest := Hash(asset), Hash("technical-source:"+entity)
	if _, err := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'review technical.png','image/png',100,$4,'metadata-only-review',512,512)`, asset, p.WorkspaceID, project.ID, sha); err != nil {
		t.Fatal(err)
	}
	proof := domain.Row{"filmProjectionVersion": version, "filmStageSourceDigest": digest, "sha256": sha, "filmStagePolicy": "image.character", "requestGoal": "technical fixture, not a paid generation"}
	if version == 2 {
		proof["imageCapabilityId"], proof["imageCapabilityModel"], proof["imageCapabilityConfigurationId"] = "image.multireference", "technical-fixture", Hash("technical-route-configuration")
		proof["runId"], proof["providerJob"] = domain.ID(), domain.Row{"id": "historical-technical-ticket", "status": "succeeded"}
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label,status,provenance) VALUES($1,$2,$3,$4,$5,$6,'technical source','accepted',$7)`, take, p.WorkspaceID, project.ID, project.BranchID, entity, asset, marshalJSON(proof)); err != nil {
		t.Fatal(err)
	}
	return domain.Row{"schemaVersion": 1, "takeId": take, "assetId": asset, "sha256": sha, "sourceDigest": digest, "decision": "approved", "issues": []any{}, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)}
}

func filmReviewAuditEntity(t *testing.T, s *Store, p Principal, project domain.Project, title string) string {
	t.Helper()
	id := domain.ID()
	if _, err := s.Execute(context.Background(), p, envelope(p, project, "entity.create", domain.Row{"id": id, "type": "character", "title": title, "properties": domain.Row{"filmContinuity": filmDataCharacter()}}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestFilmImageReviewAuditPGScopeAndRejectedLegacy(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	entity := filmReviewAuditEntity(t, s, p, project, "reviewed robot")
	otherEntity := filmReviewAuditEntity(t, s, p, project, "other identity")
	valid := filmReviewAuditTake(t, s, p, project, entity, 2)
	other := filmReviewAuditTake(t, s, p, project, otherEntity, 2)
	legacy := filmReviewAuditTake(t, s, p, project, entity, 1)
	foreignProject, err := s.CreateProject(ctx, p, "foreign review scope", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignEntity := filmReviewAuditEntity(t, s, p, foreignProject, "foreign")
	foreign := filmReviewAuditTake(t, s, p, foreignProject, foreignEntity, 2)
	props := domain.Row{"filmContinuity": filmDataCharacter(), "filmImageReviews": []any{valid}}
	if _, err = s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": entity, "properties": props}, []string{entity}, map[string]int64{entity: 1})); err != nil {
		t.Fatal(err)
	}
	var baseline []byte
	if err = s.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, entity).Scan(&baseline); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(domain.Row) domain.Row{
		"wrong-sha":            func(r domain.Row) domain.Row { r["sha256"] = Hash("wrong-sha"); return r },
		"wrong-source-digest":  func(r domain.Row) domain.Row { r["sourceDigest"] = Hash("wrong-source"); return r },
		"wrong-asset":          func(r domain.Row) domain.Row { r["assetId"] = other["assetId"]; return r },
		"other-entity-take":    func(domain.Row) domain.Row { return filmDataClone(other) },
		"foreign-project-take": func(domain.Row) domain.Row { return filmDataClone(foreign) },
		"legacy-approve":       func(domain.Row) domain.Row { return filmDataClone(legacy) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			review := mutate(filmDataClone(valid))
			badProps := domain.Row{"filmContinuity": filmDataCharacter(), "filmImageReviews": []any{review}}
			_, err := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": entity, "content": "must-not-save", "properties": badProps}, []string{entity}, map[string]int64{entity: 2}))
			if err == nil {
				t.Fatal("invalid review accepted")
			}
			var saved []byte
			var content string
			var revision int64
			if err = s.Pool.QueryRow(ctx, `SELECT properties,content,revision FROM creative_entities WHERE id=$1`, entity).Scan(&saved, &content, &revision); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(domain.DecodeRow(json.RawMessage(saved)), domain.DecodeRow(json.RawMessage(baseline))) || content != "" || revision != 2 {
				t.Fatal("rejected command partly mutated entity")
			}
		})
	}
	legacy["decision"] = "rejected"
	legacy["issues"] = []any{"actual visual mismatch; retained as rejected history"}
	props["filmImageReviews"] = []any{valid, legacy}
	if _, err = s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": entity, "properties": props}, []string{entity}, map[string]int64{entity: 2})); err != nil {
		t.Fatal("explicit legacy rejection must remain recordable", err)
	}
}

func TestFilmImageReviewAuditPGForkArchiveAndFormalReedit(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	entity := filmReviewAuditEntity(t, s, p, project, "reviewed source")
	review := filmReviewAuditTake(t, s, p, project, entity, 2)
	props := domain.Row{"filmContinuity": filmDataCharacter(), "filmImageReviews": []any{review}}
	if _, err := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": entity, "properties": props}, []string{entity}, map[string]int64{entity: 1})); err != nil {
		t.Fatal(err)
	}
	fork, _ := forkFixture(t, s, p, project)
	for _, row := range fork.Entities {
		if row["title"] != "reviewed source" {
			continue
		}
		id := domain.String(row, "id")
		revs, err := domain.ParseFilmImageReviews(domain.DecodeRow(row["properties"])["filmImageReviews"])
		if err != nil || len(revs) != 1 || revs[0].TakeID == review["takeId"] {
			t.Fatal("fork did not remap review take", revs, err)
		}
		if _, err = s.Execute(ctx, p, envelope(p, fork.Project, "entity.update", domain.Row{"id": id, "title": "reviewed source fork", "properties": row["properties"]}, []string{id}, map[string]int64{id: int64(domain.Number(row, "revision"))})); err != nil {
			t.Fatal("fork review prevents ordinary reedit", err)
		}
	}
	source, audit, err := s.ArchiveSnapshot(ctx, p, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := s.ImportProject(ctx, p, domain.ID(), Hash("review-roundtrip"), "review recovery", source, graphicArchivePrepared(source), marshalJSON(audit))
	if err != nil {
		t.Fatal("review-bearing archive import", err)
	}
	reopened, err := s.Snapshot(ctx, p, imported.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range reopened.Entities {
		if row["title"] != "reviewed source" {
			continue
		}
		found = true
		id := domain.String(row, "id")
		revs, err := domain.ParseFilmImageReviews(domain.DecodeRow(row["properties"])["filmImageReviews"])
		if err != nil || len(revs) != 1 || revs[0].TakeID != imported.IDMap[domain.String(review, "takeId")] || revs[0].AssetID != imported.IDMap[domain.String(review, "assetId")] || revs[0].SHA256 != review["sha256"] || revs[0].SourceDigest != review["sourceDigest"] {
			t.Fatal("archive did not retain exact remapped review facts", revs, err)
		}
		if _, err = s.Execute(ctx, p, envelope(p, reopened.Project, "entity.update", domain.Row{"id": id, "title": "reviewed source restored", "properties": row["properties"]}, []string{id}, map[string]int64{id: int64(domain.Number(row, "revision"))})); err != nil {
			t.Fatal("imported retained review prevents ordinary reedit", err)
		}
	}
	if !found {
		t.Fatal("restored reviewed source missing")
	}
	proofFound := false
	for _, take := range reopened.Takes {
		if domain.String(take, "id") != imported.IDMap[domain.String(review, "takeId")] {
			continue
		}
		proofFound = true
		proof := domain.DecodeRow(take["provenance"])
		if proof["imageCapabilityId"] != "image.multireference" || proof["imageCapabilityModel"] != "technical-fixture" || proof["imageCapabilityConfigurationId"] != Hash("technical-route-configuration") {
			t.Fatal("offline frozen image route was lost or re-signed", proof)
		}
		if proof["runId"] != nil || proof["providerJob"] != nil {
			t.Fatal("archive reactivated original runtime/provider identity", proof)
		}
		original := domain.DecodeRow(proof["original"])
		if original["runId"] == nil || original["providerJob"] == nil {
			t.Fatal("historical identity was erased rather than kept as audit", proof)
		}
	}
	if !proofFound {
		t.Fatal("restored generation route evidence missing")
	}
	var runs int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, imported.Project.ID).Scan(&runs); err != nil || runs != 0 {
		t.Fatal("archive restored executable runtime jobs", runs, err)
	}
}
