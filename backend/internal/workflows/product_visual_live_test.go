package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"image"
	"image/color"
	"image/png"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Real fixed Linux Chromium, PostgreSQL, original Production coordinator and
// Temporal Activity retries. The failure is local sink reply loss, no provider.
func TestProductRenderLiveTemporalOriginalWorkflowAndLostSinkReply(t *testing.T) {
	database, address, dir := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS"), os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if database == "" || address == "" || dir == "" {
		t.Skip("requires isolated PostgreSQL, Temporal and fixed Linux renderer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "product_render_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(database)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}()
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "product-render-owner", "isolated-product-render-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := store.CreateProject(ctx, p, "actual local render workflow", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	product, design, detail, layer := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	command := func(kind string, payload domain.Row, revs map[string]int64) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		_, err := store.Execute(ctx, p, domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{product, design}}, ExpectedRevisions: revs, Payload: raw})
		if err != nil {
			t.Fatal(kind, err)
		}
	}
	command("entity.create", domain.Row{"id": product, "type": "product", "title": "真实原图商品"}, nil)
	originals := &assets.Service{Store: store, Root: t.TempDir()}
	img := image.NewNRGBA(image.Rect(0, 0, 18, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 18; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 10), uint8(y * 10), 90, 255})
		}
	}
	var raw bytes.Buffer
	if e = png.Encode(&raw, img); e != nil {
		t.Fatal(e)
	}
	asset, take, e := originals.Register(ctx, p, project.ID, product, "product.png", "image/png", bytes.NewReader(raw.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", "identity") {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "350 mL"}
	command("entityDetails.save", domain.Row{"id": detail, "entityId": product, "kind": "identity", "body": domain.DetailBody{SchemaVersion: 1, Name: "商品事实", Fields: fields, SourceNature: "recorded", SourceNote: "作者依据原件", SourceTakeID: take.ID}}, nil)
	var revision int64
	var version, hash string
	if e = pool.QueryRow(ctx, `SELECT d.revision,v.id::text,v.content_hash FROM entity_detail_documents d JOIN entity_detail_versions v ON v.id=d.draft_version_id WHERE d.id=$1`, detail).Scan(&revision, &version, &hash); e != nil {
		t.Fatal(e)
	}
	command("entityDetails.confirm", domain.Row{"id": detail, "versionId": version}, map[string]int64{detail: revision})
	var er, tr int64
	if e = pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE e.id=$1 AND t.id=$2`, product, take.ID).Scan(&er, &tr); e != nil {
		t.Fatal(e)
	}
	input := domain.ProductVisualInputV1{SchemaVersion: 1, Source: domain.ProductVisualSourceSelectionV1{SchemaVersion: 1, BranchID: project.BranchID, Product: domain.ProductVisualEntityV1{EntityID: product, Revision: er}, Identity: domain.ProductVisualDetailV1{DocumentID: detail, VersionID: version, ContentHash: hash}, Original: domain.ProductVisualOriginalV1{TakeID: take.ID, TakeRevision: tr, AssetID: asset.ID, SHA256: asset.SHA256}}, Purpose: "本地固定合成", Directions: []domain.ProductVisualDirectionV1{{ID: domain.ID(), Title: "留白", Background: "白色背景", BackgroundLighting: "均匀"}}, Outputs: []string{"square"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "one-to-one", Protection: []string{"shape"}}, Copy: []domain.ProductVisualCopyV1{}, Budget: domain.ProductVisualBudgetV1{MaxDurationSeconds: 900}}
	command("entity.create", domain.Row{"id": design, "type": "design", "title": "独立画板", "properties": domain.Row{"width": 1080, "height": 1080, "background": "#fff", "elements": []domain.Row{{"id": layer, "type": "image", "assetId": asset.ID, "x": 10, "y": 10, "width": 18, "height": 12, "opacity": 1, "rotation": 0}}}}, nil)
	source, e := store.PreviewProductVisualSource(ctx, p, project.ID, input.Source, originals.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	proposed, e := domain.CompileProductVisualPlanV1(source, input)
	if e != nil {
		t.Fatal(e)
	}
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	repo := harness.NewRepository(pool)
	a := &harness.Activities{Repo: repo, SpoolRoot: t.TempDir()}
	if e = a.ConfigureProductVisualRuntime(ctx, store, originals, dir, profile.Digest); e != nil {
		t.Fatal(e)
	}
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	var sinkCalls atomic.Int32
	a.Sink = func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		_, candidate, err := originals.RegisterOperationInBranchWithProvenance(c, p, project.ID, project.BranchID, design, op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		if err != nil {
			return "", err
		}
		if sinkCalls.Add(1) == 1 {
			return "", errors.New("synthetic lost local sink receipt")
		}
		return "take:" + candidate.ID, nil
	}
	plan, e := a.ProductVisualLocal.Admit(ctx, harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{design}}, harness.ProductVisualRenderAdmissionV1{PlanID: domain.ID(), Design: domain.ProductVisualEntityV1{EntityID: design, Revision: 1}, Input: input, ExpectedSourceDigest: source.Digest, ExpectedPlanDigest: proposed.Digest, OutputSize: "square", ProductLayerID: layer, ProfileDigest: profile.Digest})
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "product-render-" + domain.ID()
	w := worker.New(tc, queue, worker.Options{WorkerStopTimeout: time.Second})
	RegisterProduction(w, a)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	execution, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "product-render-" + plan.ID, TaskQueue: queue}, ProductionWorkflowName, ProductionInput{PlanID: plan.ID})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.TerminateWorkflow(context.Background(), execution.GetID(), "", "isolated test cleanup")
	var actual harness.ProductionPlan
	for {
		actual, e = repo.Production(ctx, plan.ID)
		if e != nil {
			t.Fatal(e)
		}
		if len(actual.Artifacts) == 1 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("workflow did not register actual candidate", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !actual.Artifacts[0].ContractPassed || actual.Artifacts[0].Report["spoolRecovered"] != true || sinkCalls.Load() != 2 {
		t.Fatal("real Activity retry lost original PNG or outcome", sinkCalls.Load(), actual.Artifacts)
	}
	var count, selected, attempts int
	if e = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM takes WHERE entity_id=$1),(SELECT count(*) FROM takes WHERE entity_id=$1 AND selected),(SELECT count(*) FROM runtime_attempts WHERE run_id=$2)`, design, plan.Tasks[0].RunID).Scan(&count, &selected, &attempts); e != nil || count != 1 || selected != 0 || attempts != 0 {
		t.Fatal("candidate-only or zero provider contract violated", e, count, selected, attempts)
	}
	if dir := os.Getenv("ORAFO_PRODUCT_RENDER_WIRE_DIR"); dir != "" {
		b, _ := json.MarshalIndent(map[string]any{"plan": actual, "sinkCalls": sinkCalls.Load(), "candidateCount": count, "selectedCount": selected, "attemptCount": attempts, "workflowId": execution.GetID()}, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "actual-temporal-local-render.json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	task := actual.Tasks[0]
	_, e = repo.AcceptProductionInput(ctx, harness.ProductionInput{MessageID: domain.ID(), PlanID: plan.ID, ActorID: p.UserID, Kind: "cancel", TaskIDs: []string{task.ID}, ExpectedPlanRevision: actual.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}})
	if e != nil {
		t.Fatal(e)
	}
	if e = execution.Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if sinkCalls.Load() != 2 {
		t.Fatal("cancel regenerated output")
	}
}
