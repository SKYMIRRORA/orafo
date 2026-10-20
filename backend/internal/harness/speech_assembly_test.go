package harness

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os/exec"
	"strings"
	"testing"
)

func TestSpeechAssemblyRealDecodeFrozenPausesAndResume(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("real FFmpeg required")
	}
	f := newSpeechFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.p.UserID, ObjectIDs: []string{f.entity}, AllowGeneration: true}
	rev := int64(3)
	for i, line := range f.segments {
		file := gateway.Artifact{Name: "line.wav", MIME: "audio/wav", Data: mediaTestWAV(), Provenance: map[string]any{"kind": "speech_segment", "speechDocumentId": f.id, "speechSegmentId": line.ID, "speechDigest": domain.SpeechSegmentDigest(line, f.voice)}}
		ref, e := f.a.Sink(ctx, Run{Scope: scope}, "speech-assembly-test-"+line.ID, file)
		if e != nil {
			t.Fatal(e)
		}
		f.command(t, "speech.adopt", domain.Row{"id": f.id, "segmentId": line.ID, "takeId": strings.TrimPrefix(ref, "take:")}, map[string]int64{f.id: rev, strings.TrimPrefix(ref, "take:"): 1})
		rev++
		f.segments[i].PauseAfterMS = 100 * (i + 1)
	}
	f.save(t, rev)
	rev++
	svc := f.service(&gateway.Gateway{})
	request := domain.Row{"id": domain.ID(), "projectId": f.project.ID, "branchId": f.project.BranchID, "targetObjectId": f.entity, "documentId": f.id, "expectedRevision": rev}
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/speech-documents/assemble", bytes.NewReader(marshal(request))))
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	var run Run
	json.Unmarshal(rec.Body.Bytes(), &run)
	if run.SpeechAssembly == nil || run.SpeechAssembly.Segments[1].PauseAfterMS != 200 {
		t.Fatal("pauses not frozen")
	}
	if e := f.a.Repo.TransitionForTest(ctx, run.ID); e != nil {
		t.Fatal(e)
	}
	// Simulate a process interruption after durable local intent. This path may
	// render again because it is a deterministic local tool, never a provider POST.
	op := run.ID + "-step-0001"
	ok, e := f.a.Repo.PrepareAttempt(ctx, run, Attempt{OperationID: op, RunID: run.ID, Step: 1, Request: gateway.Request{OperationID: op, Modality: "audio_assembly", Count: 1, MaxOutputTokens: 1}})
	if e != nil || !ok {
		t.Fatal(ok, e)
	}
	f.segments[1].Text = "render started before this edit"
	f.save(t, rev)
	fresh := *f.a
	fresh.Repo = NewRepository(f.s.Pool)
	done, e := fresh.ExecuteStep(ctx, StepInput{run.ID, 1})
	if e != nil || done.Outcome != "completed" || len(done.Result.ArtifactRefs) != 1 {
		t.Fatal(done, e)
	}
	var asset string
	var prov []byte
	e = f.s.Pool.QueryRow(ctx, `SELECT asset_id,provenance FROM takes WHERE id=$1`, strings.TrimPrefix(done.Result.ArtifactRefs[0], "take:")).Scan(&asset, &prov)
	if e != nil {
		t.Fatal(e)
	}
	b, e := f.a.LoadAsset(ctx, scope, asset)
	if e != nil {
		t.Fatal(e)
	}
	samples := binary.LittleEndian.Uint32(b[40:44]) / 2
	if samples != 9200 {
		t.Fatalf("frozen audio/pause sample count %d want9200", samples)
	}
	if !strings.Contains(string(prov), `"stale": true`) {
		t.Fatalf("late render not marked %s", prov)
	}
	again, e := fresh.ExecuteStep(ctx, StepInput{run.ID, 1})
	if e != nil || len(again.Result.ArtifactRefs) != 1 || again.Result.ArtifactRefs[0] != done.Result.ArtifactRefs[0] {
		t.Fatal("restart created duplicate candidate", again, e)
	}
	var count int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, f.project.ID).Scan(&count)
	if count != 3 {
		t.Fatalf("source assets replaced or duplicate: %d", count)
	}
	request["id"] = domain.ID()
	request["expectedRevision"] = rev + 1
	rec = httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/speech-documents/assemble", bytes.NewReader(marshal(request))))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "SPEECH_SELECTION_STALE") {
		t.Fatal("stale sentence assembled", rec.Code, rec.Body.String())
	}
}
