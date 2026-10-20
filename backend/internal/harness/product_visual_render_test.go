package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type productRenderFixture struct {
	a               *Activities
	store           *data.Store
	p               data.Principal
	project         domain.Project
	assets          *assets.Service
	product, design string
	scope           Scope
	in              ProductVisualRenderAdmissionV1
	identity        domain.ProductVisualDetailV1
	png             []byte
}

func (f *productRenderFixture) command(t *testing.T, kind string, payload domain.Row, revisions map[string]int64) domain.Result {
	t.Helper()
	r, e := f.store.Execute(context.Background(), f.p, domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.product, f.design}}, ExpectedRevisions: revisions, Payload: marshal(payload), CorrelationID: domain.ID()})
	if e != nil {
		t.Fatalf("%s: %v", kind, e)
	}
	return r
}
func newProductRenderFixture(t *testing.T) *productRenderFixture {
	t.Helper()
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux renderer and isolated PostgreSQL required")
	}
	a, store, p, project, _ := productionFixture(t)
	assetStore := &assets.Service{Store: store, Root: t.TempDir()}
	a.ConfigureProductVisualLocal(store, assetStore, artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir})
	f := &productRenderFixture{a: a, store: store, p: p, project: project, assets: assetStore, product: domain.ID(), design: domain.ID()}
	f.scope = Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{f.design}}
	f.command(t, "entity.create", domain.Row{"id": f.product, "type": "product", "title": "固定商品", "content": "不得向渲染器推断新事实"}, nil)
	i := image.NewNRGBA(image.Rect(0, 0, 18, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 18; x++ {
			i.SetNRGBA(x, y, color.NRGBA{uint8(x * 10), uint8(y * 10), 90, 255})
		}
	}
	var encoded bytes.Buffer
	if e := png.Encode(&encoded, i); e != nil {
		t.Fatal(e)
	}
	f.png = encoded.Bytes()
	asset, take, e := assetStore.Register(context.Background(), p, project.ID, f.product, "product.png", "image/png", bytes.NewReader(f.png))
	if e != nil {
		t.Fatal(e)
	}
	detailID := domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", "identity") {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "350 mL"}
	f.command(t, "entityDetails.save", domain.Row{"id": detailID, "entityId": f.product, "kind": "identity", "body": domain.DetailBody{SchemaVersion: 1, Name: "作者商品资料", Fields: fields, SourceNature: "recorded", SourceNote: "逐项依据原件", SourceTakeID: take.ID}}, nil)
	var version, hash string
	var revision int64
	if e = store.Pool.QueryRow(context.Background(), `SELECT d.revision,v.id::text,v.content_hash FROM entity_detail_documents d JOIN entity_detail_versions v ON v.id=d.draft_version_id WHERE d.id=$1`, detailID).Scan(&revision, &version, &hash); e != nil {
		t.Fatal(e)
	}
	f.command(t, "entityDetails.confirm", domain.Row{"id": detailID, "versionId": version}, map[string]int64{detailID: revision})
	f.identity = domain.ProductVisualDetailV1{DocumentID: detailID, VersionID: version, ContentHash: hash}
	var productRevision, takeRevision int64
	if e = store.Pool.QueryRow(context.Background(), `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE e.id=$1 AND t.id=$2`, f.product, take.ID).Scan(&productRevision, &takeRevision); e != nil {
		t.Fatal(e)
	}
	selection := domain.ProductVisualSourceSelectionV1{SchemaVersion: 1, BranchID: project.BranchID, Product: domain.ProductVisualEntityV1{EntityID: f.product, Revision: productRevision}, Identity: f.identity, Original: domain.ProductVisualOriginalV1{TakeID: take.ID, TakeRevision: takeRevision, AssetID: asset.ID, SHA256: asset.SHA256}}
	input := domain.ProductVisualInputV1{SchemaVersion: 1, Source: selection, Purpose: "本地固定画板", Directions: []domain.ProductVisualDirectionV1{{ID: domain.ID(), Title: "留白", Background: "仅白色背景", BackgroundLighting: "均匀"}}, Outputs: []string{"square"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "one-to-one", Protection: []string{"shape"}}, Copy: []domain.ProductVisualCopyV1{}, Budget: domain.ProductVisualBudgetV1{MaxDurationSeconds: 900}}
	productLayer := domain.ID()
	f.command(t, "entity.create", domain.Row{"id": f.design, "type": "design", "title": "固定图层", "properties": domain.Row{"width": 1080, "height": 1080, "background": "#fff", "elements": []domain.Row{{"id": productLayer, "type": "image", "assetId": asset.ID, "url": "/api/v1/assets/" + asset.ID + "/file", "x": 10, "y": 10, "width": 18, "height": 12, "opacity": 1, "rotation": 0}}}}, nil)
	source, e := store.PreviewProductVisualSource(context.Background(), p, project.ID, selection, assetStore.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := domain.CompileProductVisualPlanV1(source, input)
	if e != nil {
		t.Fatal(e)
	}
	profile, e := a.ProductVisualLocal.ready(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	f.in = ProductVisualRenderAdmissionV1{PlanID: domain.ID(), Design: domain.ProductVisualEntityV1{EntityID: f.design, Revision: 1}, Input: input, ExpectedSourceDigest: source.Digest, ExpectedPlanDigest: plan.Digest, OutputSize: "square", ProductLayerID: productLayer, ProfileDigest: profile.Digest}
	a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		actor := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
		if e := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, actor.WorkspaceID, actor.UserID).Scan(&actor.Role); e != nil {
			return "", e
		}
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(ctx, actor, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	return f
}
func (f *productRenderFixture) admit(t *testing.T) ProductionPlan {
	t.Helper()
	p, e := f.a.ProductVisualLocal.Admit(context.Background(), f.scope, f.in)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func (f *productRenderFixture) execute(t *testing.T, plan ProductionPlan) (ProductionTick, error) {
	t.Helper()
	task := plan.Tasks[0]
	return f.a.ProductionExecuteLocal(context.Background(), ProductionDispatch{TaskID: task.ID, RunID: task.RunID, Generation: task.Generation})
}
func productRenderWire(t *testing.T, name string, value any) {
	t.Helper()
	dir := os.Getenv("ORAFO_PRODUCT_RENDER_WIRE_DIR")
	if dir == "" {
		return
	}
	dir = filepath.Join(dir, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestProductRenderActualAdmissionReplayAndCandidateOnly(t *testing.T) {
	f := newProductRenderFixture(t)
	plan := f.admit(t)
	again := f.admit(t)
	if again.ID != plan.ID || again.Tasks[0].RunID != plan.Tasks[0].RunID {
		t.Fatal("admission replay created new identities")
	}
	if _, e := f.execute(t, plan); e != nil {
		t.Fatal(e)
	}
	if _, e := f.execute(t, plan); e != nil {
		t.Fatal(e)
	}
	actual, e := f.a.Repo.Production(context.Background(), plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(actual.Artifacts) != 1 || !actual.Artifacts[0].ContractPassed || actual.Tasks[0].State != "delivered" {
		t.Fatalf("not one delivered candidate: %+v", actual)
	}
	var count, selected, attempts int
	if e = f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM takes WHERE entity_id=$1),(SELECT count(*) FROM takes WHERE entity_id=$1 AND selected),(SELECT count(*) FROM runtime_attempts WHERE run_id=$2)`, f.design, plan.Tasks[0].RunID).Scan(&count, &selected, &attempts); e != nil {
		t.Fatal(e)
	}
	if count != 1 || selected != 0 || attempts != 0 {
		t.Fatal("duplicate/adopted/provider output", count, selected, attempts)
	}
	in := f.in
	in.OutputSize = "portrait"
	if _, e = f.a.ProductVisualLocal.Admit(context.Background(), f.scope, in); e == nil {
		t.Fatal("same ID changed canonical request accepted")
	}
	generic := ProductionSpec{Goal: "attempt generic bypass", MaxConcurrent: 1, Budget: plan.Spec.Budget, Tasks: plan.Spec.Tasks}
	if e = generic.Validate(); e == nil {
		t.Fatal("hidden recipe exposed through generic Production")
	}
	productRenderWire(t, "actual-admission-request", f.in)
	productRenderWire(t, "actual-delivered-plan", actual)
}
func TestProductRenderLocalSinkLostReplyUsesSameBytes(t *testing.T) {
	f := newProductRenderFixture(t)
	plan := f.admit(t)
	original := f.a.Sink
	calls := 0
	f.a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		calls++
		ref, e := original(ctx, run, op, file)
		if e != nil {
			return ref, e
		}
		if calls == 1 {
			return "", errors.New("synthetic accepted sink reply lost")
		}
		return ref, nil
	}
	if _, e := f.execute(t, plan); e == nil {
		t.Fatal("injected lost reply not observed")
	}
	raw, e := os.ReadFile(f.a.productVisualSpool(plan.Tasks[0].RunID))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.execute(t, plan); e != nil {
		t.Fatal(e)
	}
	again, e := os.ReadFile(f.a.productVisualSpool(plan.Tasks[0].RunID))
	if e != nil || !bytes.Equal(raw, again) {
		t.Fatal("spooled original changed", e)
	}
	p, e := f.a.Repo.Production(context.Background(), plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	if calls != 2 || len(p.Artifacts) != 1 || p.Artifacts[0].Report["spoolRecovered"] != true {
		t.Fatal("recovery did not use original receipt/bytes")
	}
	productRenderWire(t, "actual-sink-recovered", p)
}
func TestProductRenderGuardsBeforeRegistration(t *testing.T) {
	for _, kind := range []string{"cancel", "expired", "withdrawn", "permission", "design-changed", "unrelated-object"} {
		t.Run(kind, func(t *testing.T) {
			f := newProductRenderFixture(t)
			plan := f.admit(t)
			task := plan.Tasks[0]
			ctx := context.Background()
			switch kind {
			case "cancel":
				if _, e := f.store.Pool.Exec(ctx, `UPDATE production_tasks SET control='cancel',state='cancelled' WHERE id=$1`, task.ID); e != nil {
					t.Fatal(e)
				}
				if _, e := f.store.Pool.Exec(ctx, `UPDATE runtime_runs SET control='cancel' WHERE id=$1`, task.RunID); e != nil {
					t.Fatal(e)
				}
			case "expired":
				if _, e := f.store.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '1 day' WHERE id=$1`, task.RunID); e != nil {
					t.Fatal(e)
				}
			case "withdrawn":
				var rev int64
				if e := f.store.Pool.QueryRow(ctx, `SELECT revision FROM entity_detail_documents WHERE id=$1`, f.identity.DocumentID).Scan(&rev); e != nil {
					t.Fatal(e)
				}
				f.command(t, "entityDetails.withdraw", domain.Row{"id": f.identity.DocumentID, "versionId": f.identity.VersionID, "reason": "作者撤回此资料"}, map[string]int64{f.identity.DocumentID: rev})
			case "permission":
				if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
					t.Fatal(e)
				}
			case "design-changed":
				f.command(t, "entity.update", domain.Row{"id": f.design, "title": "作者已修改"}, map[string]int64{f.design: 1})
			case "unrelated-object":
				f.command(t, "entity.create", domain.Row{"id": domain.ID(), "type": "note", "title": "U2 无关对象"}, nil)
			}
			if _, e := f.execute(t, plan); e != nil {
				t.Fatal(e)
			}
			p, e := f.a.Repo.Production(ctx, plan.ID)
			if e != nil {
				t.Fatal(e)
			}
			if len(p.Artifacts) != 1 {
				t.Fatal("missing original activity outcome")
			}
			pass := kind == "unrelated-object"
			if p.Artifacts[0].ContractPassed != pass {
				t.Fatal("guard result", kind, p.Artifacts[0])
			}
			var n int
			if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1`, f.design).Scan(&n); e != nil {
				t.Fatal(e)
			}
			if !pass && n != 0 {
				t.Fatal("blocked run registered new candidate")
			}
			if !pass {
				run, err := f.a.Repo.Get(ctx, task.RunID)
				if err != nil || run.Result.Outcome == "completed" {
					t.Fatal("blocked local output recorded a completed result", err, run.Result)
				}
			}
		})
	}
}
func TestProductRenderSinkRaceRetainsPreviousDirection(t *testing.T) {
	f := newProductRenderFixture(t)
	plan := f.admit(t)
	original := f.a.Sink
	f.a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		ref, e := original(ctx, run, op, file)
		if e == nil {
			f.command(t, "entity.update", domain.Row{"id": f.design, "title": "登记时作者改版"}, map[string]int64{f.design: 1})
		}
		return ref, e
	}
	if _, e := f.execute(t, plan); e != nil {
		t.Fatal(e)
	}
	p, e := f.a.Repo.Production(context.Background(), plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Artifacts) != 1 || p.Artifacts[0].ContractPassed || p.Artifacts[0].Disposition != "retained_previous_direction" || p.Tasks[0].State == "delivered" {
		t.Fatal("stale output presented as current", p)
	}
	productRenderWire(t, "actual-stale-retained", p)
}
func TestProductRenderImmutableBindingAndNoGenericCorrection(t *testing.T) {
	f := newProductRenderFixture(t)
	p := f.admit(t)
	ctx := context.Background()
	if _, e := f.store.Pool.Exec(ctx, `UPDATE product_visual_render_bindings SET request_hash=repeat('f',64) WHERE plan_id=$1`, p.ID); e == nil {
		t.Fatal("fixed binding overwritten")
	}
	_, e := f.a.Repo.AcceptProductionInput(ctx, ProductionInput{MessageID: domain.ID(), PlanID: p.ID, ActorID: f.p.UserID, Kind: "correct", TaskIDs: []string{p.Tasks[0].ID}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: map[string]int64{p.Tasks[0].ID: p.Tasks[0].Revision}, Changes: map[string]ProductionTaskChange{p.Tasks[0].ID: {Goal: "replace pinned source", ExpectedObjectRevision: 1}}})
	if e == nil {
		t.Fatal("generic correction rewrote hidden binding")
	}
}

func (f *productRenderFixture) control(t *testing.T, id, kind string) ProductionPlan {
	t.Helper()
	ctx := context.Background()
	p, e := f.a.Repo.Production(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	task := p.Tasks[0]
	_, e = f.a.Repo.AcceptProductionInput(ctx, ProductionInput{MessageID: domain.ID(), PlanID: id, ActorID: f.p.UserID, Kind: kind, TaskIDs: []string{task.ID}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: id}); e != nil {
		t.Fatal(e)
	}
	p, e = f.a.Repo.Production(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestProductRenderConcurrentSameAdmissionAndExecute(t *testing.T) {
	f := newProductRenderFixture(t)
	var group sync.WaitGroup
	errors := make(chan error, 4)
	plans := make(chan ProductionPlan, 4)
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			p, e := f.a.ProductVisualLocal.Admit(context.Background(), f.scope, f.in)
			if e != nil {
				errors <- e
				return
			}
			plans <- p
		}()
	}
	group.Wait()
	close(errors)
	close(plans)
	for e := range errors {
		t.Fatal(e)
	}
	var p ProductionPlan
	for q := range plans {
		if p.ID != "" && p.Tasks[0].RunID != q.Tasks[0].RunID {
			t.Fatal("concurrent admission created new Run")
		}
		p = q
	}
	errors = make(chan error, 2)
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, e := f.a.ProductionExecuteLocal(context.Background(), ProductionDispatch{TaskID: p.Tasks[0].ID, RunID: p.Tasks[0].RunID, Generation: 1})
			errors <- e
		}()
	}
	group.Wait()
	close(errors)
	for e := range errors {
		if e != nil {
			t.Fatal(e)
		}
	}
	actual, e := f.a.Repo.Production(context.Background(), p.ID)
	if e != nil {
		t.Fatal(e)
	}
	var n int
	if e = f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM takes WHERE entity_id=$1`, f.design).Scan(&n); e != nil {
		t.Fatal(e)
	}
	if n != 1 || len(actual.Artifacts) != 1 || !actual.Artifacts[0].ContractPassed {
		t.Fatal("concurrent execution duplicated or replaced outcome", n, actual.Artifacts)
	}
}

// Scan only the dedicated Linux test container to observe actual browser startup.
func productRenderBrowserStarted() bool {
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if strings.Contains(string(b), "/chrome-headless-shell-linux64/chrome-headless-shell") {
			return true
		}
	}
	return false
}
func TestProductRenderControlStopsActualBrowserAndResume(t *testing.T) {
	for _, kind := range []string{"cancel", "pause"} {
		t.Run(kind, func(t *testing.T) {
			f := newProductRenderFixture(t)
			p := f.admit(t)
			done := make(chan error, 1)
			go func() {
				_, e := f.a.ProductionExecuteLocal(context.Background(), ProductionDispatch{TaskID: p.Tasks[0].ID, RunID: p.Tasks[0].RunID, Generation: 1})
				done <- e
			}()
			until := time.Now().Add(12 * time.Second)
			for !productRenderBrowserStarted() {
				select {
				case e := <-done:
					t.Fatal("actual browser never observed", e)
				default:
				}
				if time.Now().After(until) {
					t.Fatal("browser start timeout")
				}
				time.Sleep(10 * time.Millisecond)
			}
			controlled := f.control(t, p.ID, kind)
			select {
			case e := <-done:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("control did not stop renderer")
			}
			until = time.Now().Add(5 * time.Second)
			for productRenderBrowserStarted() && time.Now().Before(until) {
				time.Sleep(20 * time.Millisecond)
			}
			if productRenderBrowserStarted() {
				t.Fatal("renderer left active browser")
			}
			var n int
			if e := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM takes WHERE entity_id=$1`, f.design).Scan(&n); e != nil {
				t.Fatal(e)
			}
			if n != 0 {
				t.Fatal("control still registered candidate", n)
			}
			if kind == "pause" {
				actual, e := f.a.Repo.Production(context.Background(), p.ID)
				if e != nil {
					t.Fatal(e)
				}
				if len(actual.Artifacts) != 0 {
					t.Fatal("pause became terminal failure")
				}
				resumed := f.control(t, p.ID, "resume")
				if resumed.Tasks[0].RunID != controlled.Tasks[0].RunID {
					t.Fatal("resume replaced original Run")
				}
				if _, e = f.execute(t, resumed); e != nil {
					t.Fatal(e)
				}
				actual, e = f.a.Repo.Production(context.Background(), p.ID)
				if e != nil || len(actual.Artifacts) != 1 || !actual.Artifacts[0].ContractPassed {
					t.Fatal("resume failed", e, actual.Artifacts)
				}
				productRenderWire(t, "actual-pause-resume", actual)
			}
		})
	}
}

func TestProductRenderAdmissionAndRecoveryNegativeGuards(t *testing.T) {
	f := newProductRenderFixture(t)
	ctx := context.Background()
	for _, kind := range []string{"profile", "design-revision", "source-digest", "plan-digest", "actor", "outside-size"} {
		t.Run(kind, func(t *testing.T) {
			in := f.in
			scope := f.scope
			in.PlanID = domain.ID()
			switch kind {
			case "profile":
				in.ProfileDigest = strings.Repeat("a", 64)
			case "design-revision":
				in.Design.Revision++
			case "source-digest":
				in.ExpectedSourceDigest = strings.Repeat("a", 64)
			case "plan-digest":
				in.ExpectedPlanDigest = strings.Repeat("a", 64)
			case "actor":
				scope.ActorID = domain.ID()
			case "outside-size":
				in.OutputSize = "portrait"
			}
			if _, e := f.a.ProductVisualLocal.Admit(ctx, scope, in); e == nil {
				t.Fatal("invalid binding admitted")
			}
			var n int
			if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans WHERE id=$1`, in.PlanID).Scan(&n); e != nil || n != 0 {
				t.Fatal("rejected admission wrote plan", e, n)
			}
		})
	}
	p := f.admit(t)
	task := p.Tasks[0]
	if _, e := f.a.ProductionExecuteLocal(ctx, ProductionDispatch{TaskID: task.ID, RunID: domain.ID(), Generation: 2}); e != nil {
		t.Fatal(e)
	}
	var n int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1`, f.design).Scan(&n); e != nil || n != 0 {
		t.Fatal("old generation created output", n, e)
	}
	if e := os.WriteFile(f.a.productVisualSpool(task.RunID), []byte(`{"schemaVersion":1,"pngBase64":"ZmFrZQ=="}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := f.execute(t, p); e != nil {
		t.Fatal(e)
	}
	actual, e := f.a.Repo.Production(ctx, p.ID)
	if e != nil || len(actual.Artifacts) != 1 || actual.Artifacts[0].ContractPassed {
		t.Fatal("corrupt spool accepted", e, actual.Artifacts)
	}
}
