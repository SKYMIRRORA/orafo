package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Opt-in native browser fixture. Only the external model is replaced: routes,
// sessions, project commands, original media bytes, Runtime and candidates are real.
func TestPropReferenceBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_PROP_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated prop browser fixture")
	}
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	api, store := testAPI(t)
	ctx := context.Background()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	priorCalls := int32(0)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		var index int32
		if _, err := fmt.Sscanf(entry.Name(), "wire-%d.json", &index); err == nil && index > priorCalls {
			priorCalls = index
		}
	}
	calls.Store(priorCalls)
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "local supplier accepts only new image operations", 405)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 48<<20)).Decode(&body); err != nil {
			http.Error(w, "invalid local image input", 400)
			return
		}
		n := calls.Add(1)
		raw, _ := json.Marshal(body)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("wire-%d.json", n)), raw, 0600); err != nil {
			t.Error(err)
			http.Error(w, "fixture evidence failed", 500)
			return
		}
		width, height := 1536, 864
		if size, ok := body["size"].(string); ok {
			_, _ = fmt.Sscanf(size, "%dx%d", &width, &height)
		}
		if widthValue, ok := body["width"].(float64); ok {
			width = int(widthValue)
		}
		if heightValue, ok := body["height"].(float64); ok {
			height = int(heightValue)
		}
		if width < 16 || height < 16 || width > 4096 || height > 4096 {
			http.Error(w, "unsupported fixture size", 400)
			return
		}
		im := image.NewNRGBA(image.Rect(0, 0, width, height))
		draw.Draw(im, im.Bounds(), &image.Uniform{C: color.NRGBA{R: 40, G: 90, B: 70, A: 255}}, image.Point{}, draw.Src)
		var output bytes.Buffer
		if err := png.Encode(&output, im); err != nil {
			t.Error(err)
			http.Error(w, "fixture encoding failed", 500)
			return
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("output-%d.png", n)), output.Bytes(), 0600); err != nil {
			t.Error(err)
			http.Error(w, "fixture output evidence failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if body["model"] == "image-01" {
			_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("local-prop-image-%d", n), "data": domain.Row{"image_base64": []string{base64.StdEncoding.EncodeToString(output.Bytes())}}, "base_resp": domain.Row{"status_code": 0}})
			return
		}
		_ = json.NewEncoder(w).Encode(domain.Row{"model": gateway.SeedreamEditModel, "data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output.Bytes())}}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{ImageEditProtocol: gateway.SeedreamEditProtocol, ImageEditModel: gateway.SeedreamEditModel, ImageEditEndpoint: supplier.URL, ImageEditAPIKey: "synthetic-local-only", ImageEditAllowHTTP: true, Image: gateway.Channel{Endpoint: supplier.URL, Model: "image-01", APIKey: "synthetic-local-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: supplier.Client()}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "verified session required")
		}
		if p.Role != "owner" && p.Role != "editor" && r.Method != http.MethodGet {
			return "", "", domain.E("forbidden", "read-only project")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	principal := func(c context.Context, workspace, actor, project string) (data.Principal, error) {
		p := data.Principal{WorkspaceID: workspace, UserID: actor}
		if err := store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, workspace, actor).Scan(&p.Role); err != nil {
			return p, err
		}
		if !data.CanEdit(p) {
			return p, domain.E("forbidden", "active owner/editor required for original candidate")
		}
		return p, store.CheckProject(c, p, project)
	}
	authorize := func(c context.Context, workspace, actor, project string) error {
		_, err := principal(c, workspace, actor, project)
		return err
	}
	svc.SetProjectAccess(authorize)
	brief := func(c context.Context, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return store.ResolveBriefInputs(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	}
	svc.SetBriefLoader(brief)
	load := func(c context.Context, scope harness.Scope, id string) ([]byte, error) {
		p, err := principal(c, scope.WorkspaceID, scope.ActorID, scope.ProjectID)
		if err != nil {
			return nil, err
		}
		asset, err := store.Asset(c, p, id)
		if err != nil {
			return nil, err
		}
		if domain.String(asset, "project_id") != scope.ProjectID {
			origin, err := harness.AuthorizeShotPropAsset(c, store.Pool, scope, id)
			if err != nil || origin != domain.String(asset, "project_id") {
				return nil, domain.E("not_found", "original asset has no current verified shot prop source")
			}
			if err := store.CheckProject(c, p, origin); err != nil {
				return nil, err
			}
		}
		path, err := api.Assets.Resolve(c, p, id)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(path)
	}
	svc.SetAssetLoader(load)
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, Meter: store, Authorize: authorize, LoadAsset: load, SpoolRoot: t.TempDir()}
	a.Repo.LoadBrief = brief
	a.Sink = func(c context.Context, run harness.Run, operation string, file gateway.Artifact) (string, error) {
		p, err := principal(c, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID)
		if err != nil {
			return "", err
		}
		entity := ""
		if len(run.Scope.ObjectIDs) == 1 {
			entity = run.Scope.ObjectIDs[0]
		}
		asset, take, err := api.Assets.RegisterOperationInBranchWithProvenance(c, p, run.Scope.ProjectID, run.Scope.BranchID, entity, operation, file.Name, file.MIME, bytes.NewReader(file.Data), harness.ArtifactProvenance(run, file.Provenance))
		if err != nil {
			t.Log("original candidate registration rejected", err)
			return "", err
		}
		if take.ID != "" {
			return "take:" + take.ID, nil
		}
		return "asset:" + asset.ID, nil
	}
	api.Runtime, api.DomainMethods, api.Gateway = svc.Handler(), svc, g
	api.AllowedOrigins["http://127.0.0.1:5276"] = true
	listener, err := net.Listen("tcp", "127.0.0.1:8876")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: api}
	go server.Serve(listener)
	defer server.Close()
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	_ = os.Remove(stop)
	info, _ := json.Marshal(domain.Row{"api": "http://127.0.0.1:8876", "isolatedSchema": true, "supplier": "local-http-only", "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"]})
	if err := os.WriteFile(ready, info, 0600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ready)
	t.Log("isolated prop browser fixture ready", ready)
	deadline := time.Now().Add(25 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(stop); err == nil {
			t.Logf("fixture complete: %d new local supplier calls; last evidence index %d", calls.Load()-priorCalls, calls.Load())
			return
		}
		propBrowserRemoveSourceFault(t, store, dir)
		rows, err := store.Pool.Query(ctx, `SELECT id FROM runtime_runs WHERE data->>'modality'='image' AND state='queued' ORDER BY created_at`)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			if _, err := a.Repo.Transition(ctx, id, harness.Running, ""); err != nil {
				t.Log("fixture start", id, err)
				continue
			}
			out, err := a.ExecuteStep(ctx, harness.StepInput{RunID: id, Step: 1})
			if err != nil {
				t.Log("fixture execute", id, err)
				_, _ = a.Repo.Transition(ctx, id, harness.Interrupted, "local fixture execution interrupted: "+err.Error())
				continue
			}
			state := harness.Failed
			switch out.Outcome {
			case "completed":
				state = harness.Succeeded
			case "requires_input":
				state = harness.WaitingInput
			case "unknown_outcome":
				state = harness.WaitingExternal
			}
			if _, err := a.Repo.Transition(ctx, id, state, out.Reason); err != nil {
				t.Log("fixture settle", id, err)
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("isolated prop browser fixture timed out")
}

// Opt-in storage fault only: ordinary entity.delete correctly refuses an entity
// with Takes. Simulate an externally missing source without weakening that API,
// while retaining the original Asset, source upload and target-side binding.
func propBrowserRemoveSourceFault(t *testing.T, store *data.Store, dir string) {
	t.Helper()
	path := filepath.Join(dir, "remove-prop-fault.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		ID               string `json:"id"`
		WorkspaceID      string `json:"workspaceId"`
		ProjectID        string `json:"projectId"`
		BranchID         string `json:"branchId"`
		EntityID         string `json:"entityId"`
		ExpectedRevision int64  `json:"expectedRevision"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatalf("invalid isolated fault publication (%d bytes): %v; publish a complete file with atomic rename", len(raw), err)
	}
	if !domain.ValidProjectRecipeID(in.ID) || !domain.ValidProjectRecipeID(in.WorkspaceID) || !domain.ValidProjectRecipeID(in.ProjectID) || !domain.ValidProjectRecipeID(in.BranchID) || !domain.ValidProjectRecipeID(in.EntityID) || in.ExpectedRevision < 1 {
		t.Fatal("invalid isolated remove-prop fault identity")
	}
	ctx := context.Background()
	tx, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var revision int64
	if err := tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='prop' FOR UPDATE`, in.EntityID, in.WorkspaceID, in.ProjectID, in.BranchID).Scan(&revision); err != nil || revision != in.ExpectedRevision {
		t.Fatal("isolated prop fault target differs", err)
	}
	for _, table := range []string{"takes", "board_items"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE entity_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, in.EntityID, in.WorkspaceID, in.ProjectID, in.BranchID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, in.EntityID, in.WorkspaceID, in.ProjectID, in.BranchID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	ack, _ := json.Marshal(domain.Row{"id": in.ID, "entityId": in.EntityID, "storageFaultApplied": true, "ordinaryDeleteBypassedOnlyInIsolatedFixture": true})
	if err := os.WriteFile(filepath.Join(dir, "remove-prop-fault-"+in.ID+".json"), ack, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("applied scoped external-source storage fault", in.ID, in.EntityID)
}
