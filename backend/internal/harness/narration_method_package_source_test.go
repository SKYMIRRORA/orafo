package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"testing"
)

// Covers the actual three-sentence TTS/ASR path, in addition to the HTTP
// preserve-audio source ZIP roundtrip. Provider endpoints are local fixtures.
func TestNarrationEditablePackagePGDubActualOriginalsAndGainImport(t *testing.T) {
	m := narrationTestMixedAndAdopted(t)
	f, v, ctx := m.f, m.v, m.ctx
	in := domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest}
	material, e := f.s.PreviewNarrationPackageMaterial(ctx, f.p, f.project.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	snap := material.Snapshot
	if len(snap.Clips) != 1 || len(snap.Captions) != 6 || len(snap.Transcripts) != 3 || domain.Number(snap.Clips[0], "volume") != .5 {
		t.Fatal("dub projection differs from fixed mix", len(snap.Clips), len(snap.Captions), len(snap.Transcripts))
	}
	prepared := map[string]domain.Row{}
	for _, a := range snap.Assets {
		id := domain.String(a, "id")
		path, e := m.files.Resolve(ctx, f.p, id)
		if e != nil {
			t.Fatal(e)
		}
		file, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		row, e := m.files.PrepareArchive(ctx, f.p, domain.String(a, "name"), domain.String(a, "sha256"), int64(domain.Number(a, "size")), file)
		file.Close()
		if e != nil {
			t.Fatal(e)
		}
		prepared[id] = row
	}
	audit, _ := json.Marshal(material.Audit)
	result, e := f.s.ImportProject(ctx, f.p, domain.ID(), domain.ScriptHash(string(audit)), "独立配音源工程", snap, prepared, audit)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := f.s.Snapshot(context.Background(), f.p, result.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(restored.Clips) != 1 || len(restored.Captions) != 6 || len(restored.Transcripts) != 3 || domain.Number(restored.Clips[0], "volume") != .5 || len(restored.Assets) != len(snap.Assets) {
		t.Fatal("import lost original fixed audio graph")
	}
	for _, a := range snap.Assets {
		found := false
		for _, b := range restored.Assets {
			if result.IDMap[domain.String(a, "id")] == domain.String(b, "id") {
				found = true
				if a["sha256"] != b["sha256"] || domain.Number(a, "size") != domain.Number(b, "size") {
					t.Fatal("original audio bytes changed")
				}
			}
		}
		if !found {
			t.Fatal("missing audio original")
		}
	}
	if m.tts.Load() != 3 || m.asr.calls != 3 {
		t.Fatal("source projection dispatched another provider call")
	}
	_ = data.NarrationPackageMaterialV1{} // private material never appears on a public DTO.
}
