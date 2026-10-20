package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

func editFixture(t *testing.T, repo *Repository) (Run, map[string][]byte, []byte) {
	t.Helper()
	ctx := context.Background()
	run := testRun(t, repo)
	run.Modality = "image"
	run.Mode = "delegate"
	run.Scope.ObjectIDs = []string{uuid.NewString()}
	source := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	mask := image.NewNRGBA(source.Bounds())
	generated := image.NewNRGBA(source.Bounds())
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 17, G: 90, B: 200, A: 77})
			generated.SetNRGBA(x, y, color.NRGBA{R: 250, G: 20, B: 90, A: 255})
		}
	}
	mask.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	encode := func(img image.Image) []byte {
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	srcID, maskID, takeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	files := map[string][]byte{srcID: encode(source), maskID: encode(mask)}
	_, err := repo.Pool.Exec(ctx, `CREATE TABLE assets(id uuid PRIMARY KEY,workspace_id text,project_id text,sha256 text,width int,height int,mime_type text,size bigint,metadata jsonb); CREATE TABLE takes(id uuid PRIMARY KEY,workspace_id text,project_id text,entity_id text,asset_id uuid,revision bigint)`)
	if err != nil {
		t.Fatal(err)
	}
	for id, data := range files {
		meta := map[string]any{}
		if id == maskID {
			meta = map[string]any{"purpose": "mask", "sourceAssetId": srcID}
		}
		if _, err = repo.Pool.Exec(ctx, `INSERT INTO assets VALUES($1,$2,$3,$4,3,2,'image/png',$5,$6)`, id, run.Scope.WorkspaceID, run.Scope.ProjectID, imageHash(data), len(data), marshal(meta)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = repo.Pool.Exec(ctx, `INSERT INTO takes VALUES($1,$2,$3,$4,$5,1)`, takeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ObjectIDs[0], srcID); err != nil {
		t.Fatal(err)
	}
	run.ImageEdit, err = repo.PinImageEdit(ctx, run.Scope, ImageEditRequest{SourceAssetID: srcID, MaskAssetID: maskID, SourceTakeID: takeID})
	if err != nil {
		t.Fatal(err)
	}
	run.Size = editImageSize(run.ImageEdit)
	if _, err = repo.Pool.Exec(ctx, `UPDATE runtime_runs SET data=$2 WHERE id=$1`, run.ID, marshal(run)); err != nil {
		t.Fatal(err)
	}
	run, err = repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	return run, files, encode(generated)
}
func TestPostgresImageEditScopeAndRecoveryPreservesPixels(t *testing.T) {
	repo := testRepository(t)
	ctx := context.Background()
	run, files, generated := editFixture(t, repo)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if _, err := repo.AcceptInput(r.Context(), Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "pause", ExpectedPlanRevision: run.PlanRevision}); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(generated)}}})
	}))
	defer server.Close()
	a := &Activities{Repo: repo, Gateway: &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL + "/generations", Model: "mock-image", APIKey: "mock-key", AllowHTTP: true}, Client: server.Client()}, SpoolRoot: t.TempDir(), Authorize: func(context.Context, string, string, string) error { return nil }, LoadAsset: func(_ context.Context, scope Scope, id string) ([]byte, error) {
		if scope.ProjectID != run.Scope.ProjectID {
			return nil, errors.New("denied")
		}
		return files[id], nil
	}}
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		return "", errors.New("injected finalization interruption")
	}
	first, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || first.Outcome != "requires_input" || calls.Load() != 1 {
		t.Fatal("provider output was not held for durable recovery", first, err)
	}
	paused, err := repo.ApplyInputs(ctx, run.ID)
	if err != nil || paused.Control != "pause" {
		t.Fatal("in-flight pause receipt was lost", err)
	}
	if _, err = repo.Transition(ctx, run.ID, Pausing, "user pause after dispatched edit"); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Transition(ctx, run.ID, Paused, "user pause after dispatched edit"); err != nil {
		t.Fatal(err)
	}
	// The take can be revised while output is waiting. Frozen source bytes remain
	// the input; the result is still a candidate with explicit provenance.
	if _, err = repo.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, run.ImageEdit.SourceTakeID); err != nil {
		t.Fatal(err)
	}
	b := *a
	var saved gateway.Artifact
	b.Sink = func(_ context.Context, _ Run, _ string, f gateway.Artifact) (string, error) {
		saved = f
		return "take:mock-edit-candidate", nil
	}
	if held, e := b.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); e != nil || held.Outcome != "controlled" || calls.Load() != 1 {
		t.Fatal("recovered worker ignored persisted pause", held, e)
	}
	if _, err = repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: run.PlanRevision}); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.ApplyInputs(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	second, err := b.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || second.Outcome != "completed" || calls.Load() != 1 {
		t.Fatal("recovered image edit regenerated or did not complete", second, err)
	}
	decoded, _, _ := image.Decode(bytes.NewReader(saved.Data))
	original, _, _ := image.Decode(bytes.NewReader(files[run.ImageEdit.SourceAssetID]))
	if decoded.At(0, 0) != original.At(0, 0) {
		t.Fatal("protected source pixel changed in recovered output")
	}
	if saved.Provenance["sourceTakeRevisionChanged"] != true || saved.Provenance["adoption"] != "candidate_only" {
		t.Fatal("frozen input provenance missing", saved.Provenance)
	}
	protection, ok := saved.Provenance["strictPixelProtection"].(gateway.PixelProtection)
	if !ok || !protection.Verified {
		t.Fatal("pixel protection was not enforced before candidate registration")
	}
	wrongScope := run.Scope
	wrongScope.ProjectID = "other-project"
	if _, err = repo.PinImageEdit(ctx, wrongScope, run.ImageEdit.ImageEditRequest); err == nil {
		t.Fatal("cross-project asset was accepted")
	}
	bad := run.ImageEdit.ImageEditRequest
	bad.SourceAssetID = "https://example.test/private.png"
	if _, err = repo.PinImageEdit(ctx, run.Scope, bad); err == nil {
		t.Fatal("bare URL was accepted")
	}
	wrongScope = run.Scope
	wrongScope.ObjectIDs = []string{uuid.NewString()}
	if _, err = repo.PinImageEdit(ctx, wrongScope, run.ImageEdit.ImageEditRequest); err == nil {
		t.Fatal("asset from another target object was accepted")
	}
}
func TestPostgresImageEditUnknownOutcomeNeverResends(t *testing.T) {
	repo := testRepository(t)
	run, files, _ := editFixture(t, repo)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}))
	defer server.Close()
	a := &Activities{Repo: repo, Gateway: &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL + "/generations", Model: "mock-image", APIKey: "mock-key", AllowHTTP: true}, Client: server.Client()}, SpoolRoot: t.TempDir(), Authorize: func(context.Context, string, string, string) error { return nil }, LoadAsset: func(_ context.Context, _ Scope, id string) ([]byte, error) { return files[id], nil }}
	for i := 0; i < 2; i++ {
		result, err := a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
		if err != nil || result.Outcome != "unknown_outcome" {
			t.Fatal("image edit uncertainty was lost", result, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("unknown paid edit was repeated")
	}
	var state string
	if err := repo.Pool.QueryRow(context.Background(), `SELECT status FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&state); err != nil || !strings.Contains(state, "reconciliation") {
		t.Fatal("unknown cost reservation released", state, err)
	}
}
