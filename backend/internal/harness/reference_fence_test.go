package harness

import (
	"context"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type referenceFenceFixture struct {
	assetReferenceFixture
	asset, take, binding string
	body                 map[string]any
	fence                *ReferenceFence
}

func newReferenceFenceFixture(t *testing.T) referenceFenceFixture {
	t.Helper()
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("admission test dispatched provider")
		w.WriteHeader(500)
	}))
	t.Cleanup(server.Close)
	f := newReferenceFixture(t, seedreamLoopbackGateway(server))
	ctx := context.Background()
	asset := f.upload(t, f.project, f.target, "unselected-upload.png", coloredPNG(t, 32, 40, color.NRGBA{R: 18, B: 30, A: 255}))
	var take string
	var entityRevision, takeRevision int64
	var sha string
	var selected bool
	if err := f.store.Pool.QueryRow(ctx, `SELECT t.id::text,e.revision,t.revision,a.sha256,t.selected FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.entity_id=$1 AND t.asset_id=$2`, f.target, asset).Scan(&take, &entityRevision, &takeRevision, &sha, &selected); err != nil || selected {
		t.Fatal("fixture upload must be unselected", selected, err)
	}
	binding := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: f.target, TakeID: take, SourceRevision: entityRevision, Name: "项目参考 · 未采用原件", Role: "object", VersionPolicy: "fixed", Status: "confirmed", Origin: "manual", Polarity: "include", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	fenceCommand(t, f, "reference.bind", domain.Row{"id": binding, "spec": spec}, map[string]int64{f.target: entityRevision})
	fence := &ReferenceFence{References: []ProjectReferenceFence{{EntityID: f.target, TakeID: take, AssetID: asset, SourceVersion: ReferenceSourceVersion{EntityRevision: entityRevision, TakeRevision: takeRevision, SHA256: sha, BindingID: binding, BindingRevision: 1}}}}
	body := referenceRunBody(f, "explicit original references", "1536x656", []string{asset})
	body["referenceFence"] = fence
	return referenceFenceFixture{assetReferenceFixture: f, asset: asset, take: take, binding: binding, body: body, fence: fence}
}
func fenceCommand(t *testing.T, f assetReferenceFixture, kind string, payload domain.Row, expected map[string]int64) {
	t.Helper()
	_, err := f.store.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.target}}, ExpectedRevisions: expected, Payload: marshal(payload)})
	if err != nil {
		t.Fatal(kind, err)
	}
}
func fenceNoAdmission(t *testing.T, f referenceFenceFixture) {
	t.Helper()
	var runs, starts, holds int
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM runtime_budget)`).Scan(&runs, &starts, &holds); err != nil || runs != 0 || starts != 0 || holds != 0 {
		t.Fatal("stale fence left execution/hold", runs, starts, holds, err)
	}
}

func TestReferenceFenceHTTPFixedUnselectedFrozenReplay(t *testing.T) {
	f := newReferenceFenceFixture(t)
	w := f.postRun(t, f.body)
	var accepted Run
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &accepted) != nil || accepted.ReferenceFence == nil {
		t.Fatalf("fixed unselected original rejected: %d %s", w.Code, w.Body.String())
	}
	fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
	// After acceptance, unbinding cannot replace the original or force a new ID.
	w = f.postRun(t, f.body)
	if w.Code != 202 {
		t.Fatalf("original replay changed with current binding: %d %s", w.Code, w.Body.String())
	}
	stored, err := f.a.Repo.Get(context.Background(), accepted.ID)
	if err != nil || string(marshal(stored.ReferenceFence)) != string(marshal(f.fence)) {
		t.Fatal("accepted fence changed", stored.ReferenceFence, err)
	}
	f.body["id"] = uuid.NewString()
	w = f.postRun(t, f.body)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "REFERENCE_FENCE_CONFLICT") {
		t.Fatal("removed binding accepted a new run", w.Code, w.Body.String())
	}
	f.body["id"] = accepted.ID
	delete(f.body, "referenceFence")
	if w = f.postRun(t, f.body); w.Code != 409 {
		t.Fatal("same original silently dropped strict fence", w.Code)
	}
	// Omission on a different legacy asset-id request retains its original contract.
	f.body["id"] = uuid.NewString()
	if w = f.postRun(t, f.body); w.Code != 202 {
		t.Fatal("legacy asset-id request broken", w.Code, w.Body.String())
	}
	var selected bool
	if err = f.store.Pool.QueryRow(context.Background(), `SELECT selected FROM takes WHERE id=$1`, f.take).Scan(&selected); err != nil || selected {
		t.Fatal("binding/replay adopted a Take", selected, err)
	}
}

func TestReferenceFenceHTTPRejectsChangedSourcesBeforeRun(t *testing.T) {
	for _, kind := range []string{"entity", "take", "asset-sha", "binding-revision", "binding-removed", "binding-snapshot", "foreign-branch", "rejected-take", "missing-fence-item", "unselected-without-binding"} {
		t.Run(kind, func(t *testing.T) {
			f := newReferenceFenceFixture(t)
			ctx := context.Background()
			var err error
			switch kind {
			case "entity":
				_, err = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.target)
			case "take":
				_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, f.take)
			case "asset-sha":
				f.fence.References[0].SourceVersion.SHA256 = strings.Repeat("f", 64)
			case "binding-revision":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET revision=revision+1 WHERE id=$1`, f.binding)
			case "binding-removed":
				fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
			case "binding-snapshot":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET source_snapshot=jsonb_set(source_snapshot,'{asset,sha256}',to_jsonb($2::text)) WHERE id=$1`, f.binding, strings.Repeat("f", 64))
			case "foreign-branch":
				f.fence.References[0].EntityID = uuid.NewString()
			case "rejected-take":
				_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET status='rejected' WHERE id=$1`, f.take)
			case "missing-fence-item":
				f.fence.References = []ProjectReferenceFence{}
			case "unselected-without-binding":
				f.fence.References[0].SourceVersion.BindingID, f.fence.References[0].SourceVersion.BindingRevision = "", 0
			}
			if err != nil {
				t.Fatal(err)
			}
			w := f.postRun(t, f.body)
			if w.Code != 409 || !strings.Contains(w.Body.String(), "REFERENCE_FENCE_CONFLICT") {
				t.Fatalf("changed %s accepted: %d %s", kind, w.Code, w.Body.String())
			}
			fenceNoAdmission(t, f)
		})
	}
}

func TestReferenceFenceAdmissionWaitsForConcurrentUnbindAndRevoke(t *testing.T) {
	for _, kind := range []string{"unbind", "revoke"} {
		t.Run(kind, func(t *testing.T) {
			f := newReferenceFenceFixture(t)
			ctx := context.Background()
			tx, err := f.store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if kind == "unbind" {
				_, err = tx.Exec(ctx, `UPDATE reference_bindings SET spec=jsonb_set(spec,'{status}','"removed"'),revision=revision+1 WHERE id=$1`, f.binding)
			} else {
				_, err = tx.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
			}
			if err != nil {
				t.Fatal(err)
			}
			finished := make(chan *httptest.ResponseRecorder, 1)
			go func() { finished <- f.postRun(t, f.body) }()
			// The fresh HTTP read can see the old committed source; admission must
			// wait on the changed row instead of accepting that stale observation.
			deadline, waiting := time.Now().Add(3*time.Second), false
			for time.Now().Before(deadline) {
				if err = f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE $1)`, "%"+map[string]string{"unbind": "FROM reference_bindings", "revoke": "FROM memberships"}[kind]+"%").Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				select {
				case early := <-finished:
					t.Fatalf("accepted before concurrent %s committed: %d %s", kind, early.Code, early.Body.String())
				default:
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !waiting {
				t.Fatal("admission never held a reference/member transaction fence")
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case w := <-finished:
				want := 409
				if kind == "revoke" {
					want = 403
				}
				if w.Code != want {
					t.Fatal("concurrent source accepted", w.Code, w.Body.String())
				}
			case <-time.After(3 * time.Second):
				t.Fatal("admission did not finish after source commit")
			}
			fenceNoAdmission(t, f)
		})
	}
}

func TestReferenceFenceSelectedRecipeAndLegacyPlacement(t *testing.T) {
	f := newReferenceFenceFixture(t)
	ctx := context.Background()
	fenceCommand(t, f.assetReferenceFixture, "take.select", domain.Row{"id": f.take}, map[string]int64{f.target: 1, f.take: 1})
	ref := &f.fence.References[0]
	ref.SourceVersion.BindingID, ref.SourceVersion.BindingRevision = "", 0
	if err := f.store.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE t.id=$1`, f.take).Scan(&ref.SourceVersion.EntityRevision, &ref.SourceVersion.TakeRevision); err != nil {
		t.Fatal(err)
	}
	if w := f.postRun(t, f.body); w.Code != 202 {
		t.Fatalf("ordinary selected recipe source rejected: %d %s", w.Code, w.Body.String())
	}
	// The same selected original also supports the old reference-card route,
	// but deleting its placement invalidates that particular source contract.
	if _, err := f.store.Pool.Exec(ctx, `UPDATE creative_entities SET type='reference',properties=jsonb_build_object('tags',jsonb_build_array('orafo:reference')),revision=revision+1 WHERE id=$1`, f.target); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Pool.QueryRow(ctx, `SELECT e.revision,b.id::text,b.revision FROM creative_entities e JOIN board_items b ON b.entity_id=e.id WHERE e.id=$1`, f.target).Scan(&ref.SourceVersion.EntityRevision, &ref.SourceVersion.LegacyBoardItemID, &ref.SourceVersion.LegacyBoardItemRevision); err != nil {
		t.Fatal(err)
	}
	f.body["id"] = uuid.NewString()
	if w := f.postRun(t, f.body); w.Code != 202 {
		t.Fatal("current legacy reference rejected", w.Code, w.Body.String())
	}
	fenceCommand(t, f.assetReferenceFixture, "board.item.delete", domain.Row{"id": ref.SourceVersion.LegacyBoardItemID}, map[string]int64{ref.SourceVersion.LegacyBoardItemID: ref.SourceVersion.LegacyBoardItemRevision})
	f.body["id"] = uuid.NewString()
	if w := f.postRun(t, f.body); w.Code != 409 || !strings.Contains(w.Body.String(), "REFERENCE_FENCE_CONFLICT") {
		t.Fatal("removed legacy reference placement accepted", w.Code, w.Body.String())
	}
}

func TestReferenceFenceFirstDispatchRejectsLateUnbindRevokeAndSelectedDrift(t *testing.T) {
	for _, kind := range []string{"unbind", "revoke", "selected-drift"} {
		t.Run(kind, func(t *testing.T) {
			f := newReferenceFenceFixture(t)
			ctx := context.Background()
			if kind == "selected-drift" {
				fenceCommand(t, f.assetReferenceFixture, "take.select", domain.Row{"id": f.take}, map[string]int64{f.target: 1, f.take: 1})
				v := &f.fence.References[0].SourceVersion
				v.BindingID, v.BindingRevision = "", 0
				if err := f.store.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE t.id=$1`, f.take).Scan(&v.EntityRevision, &v.TakeRevision); err != nil {
					t.Fatal(err)
				}
			}
			w := f.postRun(t, f.body)
			var run Run
			if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &run) != nil {
				t.Fatal("admit original", w.Code, w.Body.String())
			}
			run, err := f.a.Repo.Transition(ctx, run.ID, Running, "")
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "unbind":
				fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
			case "revoke":
				_, err = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
			case "selected-drift":
				_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false,revision=revision+1 WHERE id=$1`, f.take)
			}
			if err != nil {
				t.Fatal(err)
			}
			attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens}}
			if owned, err := f.a.Repo.PrepareAttempt(ctx, run, attempt); owned || err == nil {
				t.Fatal("late source crossed first dispatch gate", owned, err)
			}
			var attempts, budgets, runs int
			if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget),(SELECT count(*) FROM runtime_runs)`).Scan(&attempts, &budgets, &runs); err != nil || attempts != 0 || budgets != 0 || runs != 1 {
				t.Fatal("dispatch fence changed original ledger or dispatched", attempts, budgets, runs, err)
			}
			stored, err := f.a.Repo.Get(ctx, run.ID)
			if err != nil || string(marshal(stored.ReferenceFence)) != string(marshal(run.ReferenceFence)) {
				t.Fatal("original fence rewritten", err)
			}
		})
	}
}

func TestReferenceFenceDispatchedUnknownKeepsOriginalAttempt(t *testing.T) {
	f := newReferenceFenceFixture(t)
	ctx := context.Background()
	w := f.postRun(t, f.body)
	var run Run
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &run) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	run, err := f.a.Repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens, ReferenceAssetIDs: run.ReferenceAssetIDs}}
	plan, err := f.a.Gateway.ImageReferenceConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	images, err := loadProjectReferenceImages(ctx, f.store.Pool, f.a.LoadAsset, run.Scope, run.ReferenceAssetIDs)
	if err != nil {
		t.Fatal(err)
	}
	attempt.Request.ImageReferencePlan, attempt.Request.ImageReferences = plan, images
	attempt.MethodConfigurationID = plan.ConfigurationDigest
	if owned, err := f.a.Repo.PrepareAttempt(ctx, run, attempt); err != nil || !owned {
		t.Fatal("unchanged exact first dispatch refused", owned, err)
	}
	fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
	attempt.Status = "unknown_outcome"
	attempt.Result = gateway.Result{Outcome: "unknown_outcome", UsageCertainty: "unknown"}
	if err = f.a.Repo.Settle(ctx, attempt); err != nil {
		t.Fatal(err)
	}
	if owned, err := f.a.Repo.PrepareAttempt(ctx, run, attempt); err != nil || owned {
		t.Fatal("original unknown dispatched again or could not be reconciled", owned, err)
	}
	stored, err := f.a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || stored.Status != "unknown_outcome" {
		t.Fatal("unknown receipt replaced", stored.Status, err)
	}
	var runs, attempts, budgets int
	if err = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget)`).Scan(&runs, &attempts, &budgets); err != nil || runs != 1 || attempts != 1 || budgets != 1 {
		t.Fatal("unknown receipt made new work", runs, attempts, budgets, err)
	}
}
