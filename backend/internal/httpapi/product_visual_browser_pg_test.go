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

	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// This opt-in fixture starts the ordinary HTTP router in an isolated schema.
// The browser creates all authoring objects, confirms facts and installs the
// original method. Only the external image supplier is a local HTTP peer;
// Chromium rendering, Asset/Take registration, billing and receipts are real.
// The test pump invokes original Activities, without pretending to test Temporal.
func TestProductVisualBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_PRODUCT_VISUAL_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated product visual browser fixture")
	}
	rendererDir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if rendererDir == "" {
		t.Fatal("explicit browser fixture requires the trusted Linux renderer")
	}
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	api, store := testAPI(t)
	var calls atomic.Int32
	prior := int32(0)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		var n int32
		if _, err := fmt.Sscanf(entry.Name(), "wire-%d.json", &n); err == nil && n > prior {
			prior = n
		}
	}
	calls.Store(prior)
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "fixture accepts image POST only", http.StatusMethodNotAllowed)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body); err != nil {
			http.Error(w, "invalid local image input", http.StatusBadRequest)
			return
		}
		n := calls.Add(1)
		if err := productVisualBrowserWrite(dir, fmt.Sprintf("wire-%d.json", n), body); err != nil {
			t.Error(err)
			http.Error(w, "fixture evidence unavailable", http.StatusInternalServerError)
			return
		}
		// Different real background pixels let a comparison/rework assertion
		// distinguish the three original operations, not only their row IDs.
		im := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
		draw.Draw(im, im.Bounds(), &image.Uniform{C: color.NRGBA{R: uint8(170 + n%50), G: uint8(205 - n%60), B: uint8(210 - n%40), A: 255}}, image.Point{}, draw.Src)
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, im); err != nil {
			t.Error(err)
			http.Error(w, "fixture PNG encoding unavailable", http.StatusInternalServerError)
			return
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("background-%d.png", n)), encoded.Bytes(), 0600); err != nil {
			t.Error(err)
			http.Error(w, "fixture PNG evidence unavailable", http.StatusInternalServerError)
			return
		}
		if err := productVisualBrowserWrite(dir, "provider-count.json", domain.Row{"posts": n - prior, "lastEvidenceIndex": n, "commercialProviderCalls": 0}); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(encoded.Bytes())}}})
	}))
	defer supplier.Close()
	// The known priced model exercises the real Meter against this schema's
	// own trial credits. The endpoint never contacts a commercial service.
	g := &gateway.Gateway{Image: gateway.Channel{Endpoint: supplier.URL, Model: "image-01", APIKey: "synthetic-local-only", AllowHTTP: true}, Client: supplier.Client()}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "verified session required")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	principal := func(c context.Context, workspace, actor, project string) (data.Principal, error) {
		p := data.Principal{WorkspaceID: workspace, UserID: actor}
		if err := store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, workspace, actor).Scan(&p.Role); err != nil {
			return p, err
		}
		if !data.CanEdit(p) {
			return p, domain.E("forbidden", "current owner/editor required")
		}
		return p, store.CheckProject(c, p, project)
	}
	authorize := func(c context.Context, workspace, actor, project string) error {
		_, err := principal(c, workspace, actor, project)
		return err
	}
	svc.SetProjectAccess(authorize)
	load := func(c context.Context, scope harness.Scope, id string) ([]byte, error) {
		p, err := principal(c, scope.WorkspaceID, scope.ActorID, scope.ProjectID)
		if err != nil {
			return nil, err
		}
		row, err := store.Asset(c, p, id)
		if err != nil {
			return nil, err
		}
		if domain.String(row, "project_id") != scope.ProjectID {
			return nil, domain.E("not_found", "local product source scope differs")
		}
		path, err := api.Assets.Resolve(c, p, id)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(path)
	}
	svc.SetAssetLoader(load)
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, Meter: store, Authorize: authorize, LoadAsset: load, SpoolRoot: t.TempDir()}
	a.Sink = func(c context.Context, run harness.Run, operation string, file gateway.Artifact) (string, error) {
		p, err := principal(c, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID)
		if err != nil {
			return "", err
		}
		if len(run.Scope.ObjectIDs) != 1 {
			return "", domain.E("invalid_argument", "product output requires its original target")
		}
		_, take, err := api.Assets.RegisterOperationInBranchWithProvenance(c, p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], operation, file.Name, file.MIME, bytes.NewReader(file.Data), harness.ArtifactProvenance(run, file.Provenance))
		if err != nil {
			return "", err
		}
		return "take:" + take.ID, nil
	}
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: rendererDir}
	profile, err := renderer.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	builtin, err := harness.ResolveSkill("orafo.product-visual@1.0.0")
	if err != nil || builtin.DomainExecution == nil || builtin.DomainExecution.ProductVisual == nil || profile.Digest != builtin.DomainExecution.ProductVisual.RendererProfileDigest {
		t.Fatal("actual Linux renderer must match the original builtin profile", profile.Digest, err)
	}
	a.ConfigureProductVisualLocal(store, api.Assets, renderer)
	a.ProductVisualLocal.SourceArchiveBuilder = api.buildArchiveFile
	api.Runtime, api.DomainMethods, api.Gateway = svc.Handler(), svc, g
	if err := api.ConfigureProductVisualMethods(ctx, rendererDir, profile.Digest); err != nil {
		t.Fatal(err)
	}
	origin := os.Getenv("ORAFO_PRODUCT_VISUAL_BROWSER_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:5278"
	}
	api.AllowedOrigins[origin] = true
	address := os.Getenv("ORAFO_PRODUCT_VISUAL_BROWSER_LISTEN")
	if address == "" {
		address = "0.0.0.0:8878"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: api, ReadHeaderTimeout: 10 * time.Second}
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.Serve(listener) }()
	defer server.Close()
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	if err := os.Remove(stop); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	publicAPI := os.Getenv("ORAFO_PRODUCT_VISUAL_BROWSER_API")
	if publicAPI == "" {
		publicAPI = "http://127.0.0.1:8878"
	}
	if err := productVisualBrowserWrite(dir, "ready.json", domain.Row{"api": publicAPI, "listen": listener.Addr().String(), "origin": origin, "isolatedSchema": true, "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "supplier": "local-http-only", "commercialProviderCalls": 0, "rendererProfileDigest": profile.Digest, "execution": "original Activities; Temporal not exercised"}); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ready)
	t.Log("isolated product visual browser fixture ready", ready)
	deadline := time.NewTimer(30 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-serveErrors:
			t.Fatal("fixture HTTP server stopped unexpectedly", err)
		case <-deadline.C:
			t.Fatal("isolated product visual browser fixture timed out")
		case <-ticker.C:
			if _, err := os.Stat(stop); err == nil {
				if err := productVisualBrowserSummary(ctx, store, dir, calls.Load()-prior); err != nil {
					t.Fatal(err)
				}
				t.Logf("fixture complete: %d local image supplier POSTs", calls.Load()-prior)
				return
			}
			if err := productVisualBrowserPump(ctx, store, a); err != nil {
				t.Fatal("original product Activities failed", err)
			}
		}
	}
}

func productVisualBrowserWrite(dir, name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".product-visual-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(append(raw, '\n')); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

func productVisualBrowserPump(ctx context.Context, store *data.Store, a *harness.Activities) error {
	rows, err := store.Pool.Query(ctx, `SELECT p.id FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE r.state NOT IN('succeeded','failed','cancelled') AND (p.spec->'domainProfile'->>'kind'='product-visual-v1' OR EXISTS(SELECT 1 FROM product_visual_render_bindings b WHERE b.plan_id=p.id)) ORDER BY p.created_at,p.id`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		tick, err := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: id})
		if err != nil {
			return fmt.Errorf("reconcile %s: %w", id, err)
		}
		for _, d := range tick.Dispatch {
			if d.Domain == nil && !d.Provider {
				if _, err := a.ProductionExecuteLocal(ctx, d); err != nil {
					return fmt.Errorf("render %s: %w", d.RunID, err)
				}
				continue
			}
			if d.ExecutionKind != "creative-run" || d.Domain == nil || d.Domain.Kind != domain.ProductVisualMethodProfileV1 {
				return fmt.Errorf("unexpected product dispatch %s", d.ExecutionKind)
			}
			if _, err := a.Repo.Transition(ctx, d.RunID, harness.Running, ""); err != nil {
				return err
			}
			out, err := a.ExecuteStep(ctx, harness.StepInput{RunID: d.RunID, Step: 1})
			if err != nil {
				return fmt.Errorf("background %s: %w", d.RunID, err)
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
			if _, err := a.Repo.Transition(ctx, d.RunID, state, out.Reason); err != nil {
				return err
			}
			if _, err := a.ProductionFinish(ctx, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func productVisualBrowserSummary(ctx context.Context, store *data.Store, dir string, posts int32) error {
	var invocations, backgrounds, renders, outputs, reviews, packages, attempts, assets, takes, usage int
	err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM product_visual_method_invocations),(SELECT count(*) FROM product_visual_method_backgrounds),(SELECT count(*) FROM product_visual_method_renders),(SELECT count(*) FROM product_visual_method_renders WHERE output IS NOT NULL),(SELECT count(*) FROM product_visual_method_reviews),(SELECT count(*) FROM product_visual_method_packages WHERE registered_at IS NOT NULL),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM assets),(SELECT count(*) FROM takes),(SELECT count(*) FROM provider_usage)`).Scan(&invocations, &backgrounds, &renders, &outputs, &reviews, &packages, &attempts, &assets, &takes, &usage)
	if err != nil {
		return err
	}
	return productVisualBrowserWrite(dir, "summary.json", domain.Row{"invocations": invocations, "backgrounds": backgrounds, "renders": renders, "actualPNGOutputs": outputs, "humanReviewDeclarations": reviews, "registeredPackages": packages, "attempts": attempts, "assets": assets, "takes": takes, "billingUsageRows": usage, "providerPosts": posts, "commercialProviderCalls": 0, "execution": "original Activities; Temporal not exercised", "quality": "synthetic images and explicit browser human declarations; commercial quality unverified"})
}
