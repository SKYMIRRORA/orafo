package harness

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestImageBatchCompetingBatchesCannotSplitLastCapacity(t *testing.T) {
	f := newImageBatchFixture(t)
	f.tier(t, "chenghuai")
	a, b := f.body(t, 2), f.body(t, 2)
	var wg sync.WaitGroup
	results := make(chan ImageBatchReceipt, 2)
	for _, in := range []ImageBatchCreateRequest{a, b} {
		wg.Add(1)
		go func(in ImageBatchCreateRequest) { defer wg.Done(); results <- batchReceipt(t, f.post(t, in)) }(in)
	}
	wg.Wait()
	close(results)
	accepted, rejected := 0, 0
	for got := range results {
		switch got.State {
		case "accepted":
			accepted++
		case "rejected":
			rejected++
		default:
			t.Fatal(got)
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatal(accepted, rejected)
	}
	f.counts(t, 2, 2, 2, 0)
}

func TestImageBatchCurrentIdentityFencesLateResponseAndOriginalGET(t *testing.T) {
	f := newImageBatchFixture(t)
	f.tier(t, "chenghuai")
	in := f.body(t, 2)
	var checks atomic.Int32
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, _ bool) (string, string, error) {
		if checks.Add(1) > 1 {
			return f.p.WorkspaceID, uuid.NewString(), nil
		}
		return f.svc.identity(r)
	})
	rec := f.post(t, in)
	if rec.Code != 403 || strings.Contains(rec.Body.String(), in.Items[0].Goal) {
		t.Fatal("late A leaked receipt", rec.Code, rec.Body.String())
	}
	f.counts(t, 2, 2, 2, 0)
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, _ bool) (string, string, error) { return f.svc.identity(r) })
	if got := batchReceipt(t, f.get(t, in.BatchID)); got.State != "accepted" {
		t.Fatal(got)
	}
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID); err != nil {
		t.Fatal(err)
	}
	if got := batchReceipt(t, f.get(t, in.BatchID)); got.State != "accepted" {
		t.Fatal("archived original receipt lost", got)
	}
	if rec = f.post(t, in); rec.Code != 403 {
		t.Fatal("POST edit boundary expanded", rec.Code, rec.Body.String())
	}
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	if rec = f.get(t, in.BatchID); rec.Code < 400 || strings.Contains(rec.Body.String(), in.Items[0].Goal) {
		t.Fatal("revoked GET leaked original", rec.Code, rec.Body.String())
	}
}

func TestImageBatchSnapshotArchiveAndBranchCopyExcludeRuntimeLedger(t *testing.T) {
	f := newImageBatchFixture(t)
	in := f.accepted(t)
	ctx := context.Background()
	snap, audit, err := f.store.ArchiveSnapshot(ctx, f.p, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	raw := marshal([]any{snap, audit})
	for _, id := range []string{in.BatchID, in.Items[0].ID, in.Items[1].ID} {
		if bytes.Contains(raw, []byte(id)) {
			t.Fatal("runtime identity entered portable project", id)
		}
	}
	// The actual branch command copies only document tables; the new original
	// runtime admissions keep the same row count and source branch identities.
	_, err = f.store.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), SchemaVersion: 1, CorrelationID: uuid.NewString(), Type: "branch.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.target}}, ExpectedRevisions: map[string]int64{f.project.BranchID: snap.Project.BranchHeadRevision}, Payload: marshal(domain.Row{"name": "copy without batch runtime"})})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_image_batch_admissions WHERE branch_id=$1`, f.project.BranchID).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_image_batch_admissions`).Scan(&count); err != nil || count != 1 {
		t.Fatal("branch copied admission", count, err)
	}
}

func TestImageBatchReferenceWithdrawalAtMeterStopsOriginalSend(t *testing.T) {
	base := newReferenceFenceFixture(t)
	f := &imageBatchFixture{assetReferenceFixture: base.assetReferenceFixture}
	f.a.Meter = f.store
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, _ bool) (string, string, error) { return f.svc.identity(r) })
	f.tier(t, "chenghuai")
	asset := base.asset
	in := ImageBatchCreateRequest{SchemaVersion: 1, BatchID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target}
	for i := 0; i < 2; i++ {
		in.Items = append(in.Items, CreateRunRequest{ID: uuid.NewString(), ProjectID: in.ProjectID, BranchID: in.BranchID, TargetObjectID: in.TargetObjectID, Goal: "按原参考制作候选", Modality: "image", Mode: "delegate", Size: "1536x656", Budget: Budget{MaxSteps: 1, MaxImages: 1}, ImageCapabilityID: gateway.SeedreamReferenceCapability, ReferenceAssetIDs: []string{asset}, ReferenceFence: base.fence})
	}
	var err error
	in.ExpectedQuote, err = QuotePreview(f.a.Gateway, []QuoteItem{{Modality: "image", Calls: 2, Size: "1536x656", ReferenceImages: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if got := batchReceipt(t, f.post(t, in)); got.State != "accepted" {
		t.Fatal(got)
	}
	m := &imageBatchMeter{ProviderMeter: f.store, after: func(ctx context.Context) {
		fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": base.binding}, map[string]int64{base.binding: 1})
	}}
	f.a.Meter = m
	id := in.Items[0].ID
	if _, err = f.a.Repo.Transition(context.Background(), id, Running, ""); err != nil {
		t.Fatal(err)
	}
	out, err := f.a.ExecuteStep(context.Background(), StepInput{RunID: id, Step: 1})
	if err != nil {
		t.Fatal(out, err)
	}
	at, err := f.a.Repo.Attempt(context.Background(), id+"-step-0001")
	if err != nil || at.Error == nil || at.Error.Certainty != "not_dispatched" {
		t.Fatal(at, err)
	}
	f.counts(t, 2, 1, 2, 1)
	if _, err = f.storage.Resolve(context.Background(), f.p, asset); err != nil {
		t.Fatal("withdrawal deleted original asset", err)
	}
}
