package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func pinFixtureScope(f *refRuntimeFixture) Scope {
	return Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{f.target}}
}
func pinErrorCode(err error) string {
	if err == nil {
		return ""
	}
	var re *RuntimeError
	if errors.As(err, &re) {
		return re.Code
	}
	var de *domain.Error
	if errors.As(err, &de) {
		return de.Code
	}
	return err.Error()
}

func TestPinReferenceTxSingleConnectionUsesOriginalBytesAndVersion(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	configurePinReferenceTxFixture(t, f, 1)
	f.a.Meter = f.s
	in := f.request(t)
	run := f.start(t, in)
	original := append([]FrozenReferenceInput(nil), run.ReferenceInputs...)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || out.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal(out, err, f.calls.Load())
	}
	if _, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || f.calls.Load() != 1 {
		t.Fatal("original operation reposted", err, f.calls.Load())
	}
	stored, err := f.a.Repo.Get(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(stored.ReferenceInputs, original) || stored.ReferenceConfigurationID != run.ReferenceConfigurationID {
		t.Fatal("original reference repinned", stored, err)
	}
	var count, selected int
	var settled int64
	if err = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM takes WHERE entity_id=$1),(SELECT count(*) FROM takes WHERE entity_id=$1 AND selected),(SELECT settled_credits FROM billing_holds WHERE operation_id=$2)`, f.target, run.ID+"-step-0001").Scan(&count, &selected, &settled); err != nil || count != 1 || selected != 0 || settled != 25 {
		t.Fatal(count, selected, settled, err)
	}
}

func TestPinReferenceTxPromptPreviewAndPublishWithSingleConnection(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	configurePinReferenceTxFixture(t, f, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	scope := pinFixtureScope(f)
	p := authorPromptFixture()
	p.Modality = "image"
	p.CapabilityID = "image.reference"
	p.Parameters = map[string]any{"size": "1024x1024"}
	p.Variables = append(p.Variables, Variable{Name: "reference.asset", Type: "asset-ref", Required: true})
	p.Bindings["reference.asset"] = Binding{Value: map[string]any{"id": f.binding, "revision": float64(1)}}
	id := uuid.NewString()
	draft, err := f.a.Repo.ExecutePromptCommand(ctx, scope, PromptCommand{ID: uuid.NewString(), ProjectID: scope.ProjectID, DefinitionID: id, Kind: "draft.save", Prompt: &p})
	if err != nil {
		t.Fatal(err)
	}
	p, err = f.a.Repo.Prompt(ctx, scope.WorkspaceID, scope.ProjectID, id, draft.Revision)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.svc.CompilePromptPreview(ctx, scope, PromptCompileRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: f.target, Prompt: p, Goal: "explicit original reference"})
	if err != nil || !preview.Ready || len(preview.References) != 1 || preview.References[0].TakeID != f.take {
		t.Fatal(preview.Diagnostics, preview.References, err)
	}
	receipt, err := f.a.Repo.ExecutePromptCommand(ctx, scope, PromptCommand{ID: uuid.NewString(), ProjectID: scope.ProjectID, DefinitionID: id, Kind: "version.publish", ExpectedHeadRevision: draft.HeadRevision, Revision: draft.Revision, PreviewID: preview.ID})
	if err != nil {
		t.Fatal(err)
	}
	published, err := f.a.Repo.Prompt(ctx, scope.WorkspaceID, scope.ProjectID, id, receipt.Revision)
	if err != nil || published.Status != "published" || f.calls.Load() != 0 {
		t.Fatal(published.Status, f.calls.Load(), err)
	}
	stored, err := f.a.Repo.PromptPreview(ctx, scope.WorkspaceID, scope.ProjectID, preview.ID)
	if err != nil || !reflect.DeepEqual(stored.References, preview.References) || stored.Render.Hash != preview.Render.Hash {
		t.Fatal("preview reference or render changed", stored, err)
	}
}

func TestPinReferenceTxTwoHeldConnectionsAndLegacyFallback(t *testing.T) {
	for _, standard := range []bool{false, true} {
		name := "legacy-pool-path-retained"
		if standard {
			name = "standard-saturated-two-transactions"
		}
		t.Run(name, func(t *testing.T) {
			f := newRefRuntimeFixture(t, "fixed")
			configurePinReferenceTxFixture(t, f, 2)
			scope := pinFixtureScope(f)
			selections := []ReferenceInputSelection{{BindingID: f.binding, ExpectedRevision: 1}}
			want, err := f.a.Repo.PinReferenceInputs(context.Background(), scope, selections, "image", "image-01")
			if err != nil {
				t.Fatal(err)
			}
			if !standard {
				old := f.a.Repo.LoadBrief
				f.svc.SetBriefLoader(old)
				if f.a.Repo.LoadBriefTx != nil {
					t.Fatal("old tx hook retained")
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			tx1, err := f.s.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx1.Rollback(context.Background())
			tx2, err := f.s.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx2.Rollback(context.Background())
			if n := f.s.Pool.Stat().AcquiredConns(); n != 2 {
				t.Fatal("not saturated", n)
			}
			type result struct {
				pins []FrozenReferenceInput
				err  error
			}
			done := make(chan result, 2)
			for _, tx := range []pgx.Tx{tx1, tx2} {
				go func(tx pgx.Tx) {
					pins, err := f.a.Repo.pinReferenceInputsTx(ctx, tx, scope, selections, "image", "image-01")
					done <- result{pins, err}
				}(tx)
			}
			for i := 0; i < 2; i++ {
				got := <-done
				if standard {
					if got.err != nil || !reflect.DeepEqual(got.pins, want) {
						t.Fatal(got)
					}
				} else if !errors.Is(got.err, context.DeadlineExceeded) {
					t.Fatal("legacy fallback changed", got)
				}
			}
			_ = tx1.Rollback(context.Background())
			_ = tx2.Rollback(context.Background())
			fresh, stop := context.WithTimeout(context.Background(), 2*time.Second)
			defer stop()
			if err = f.s.Pool.Ping(fresh); err != nil {
				t.Fatal("pool not reusable", err)
			}
			if f.calls.Load() != 0 {
				t.Fatal("pin dispatched provider")
			}
		})
	}
}

func TestPinReferenceTxPreservesFixedHistoryAndCurrentDrift(t *testing.T) {
	for _, policy := range []string{"fixed", "current"} {
		t.Run(policy, func(t *testing.T) {
			f := newRefRuntimeFixture(t, policy)
			scope := pinFixtureScope(f)
			selections := []ReferenceInputSelection{{BindingID: f.binding, ExpectedRevision: 1}}
			original, err := f.a.Repo.PinReferenceInputs(context.Background(), scope, selections, "image", "image-01")
			if err != nil {
				t.Fatal(err)
			}
			second := f.newTake(t)
			f.selectTake(t, second)
			configurePinReferenceTxFixture(t, f, 1)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			tx, err := f.s.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			err = f.a.Repo.checkPinnedReferencesTx(ctx, tx, Run{Scope: scope, Modality: "image", ReferenceModel: "image-01", ReferenceInputs: original})
			if policy == "fixed" {
				if err != nil {
					t.Fatal("fixed history followed new selection", err)
				}
				again, err := f.a.Repo.pinReferenceInputsTx(ctx, tx, scope, selections, "image", "image-01")
				if err != nil || !reflect.DeepEqual(again, original) || again[0].TakeID != f.take {
					t.Fatal(again, err)
				}
			} else if pinErrorCode(err) != "REFERENCE_SOURCE_CONFLICT" {
				t.Fatal(err)
			}
		})
	}
}

func TestPinReferenceTxSourceAuthorityAndContractsMatchPool(t *testing.T) {
	for _, kind := range []string{"hash", "dimensions", "binding-version", "role", "crop", "revoke"} {
		t.Run(kind, func(t *testing.T) {
			f := newRefRuntimeFixture(t, "fixed")
			scope := pinFixtureScope(f)
			ctx := context.Background()
			selection := ReferenceInputSelection{BindingID: f.binding, ExpectedRevision: 1}
			before, err := f.a.Repo.PinReferenceInputs(ctx, scope, []ReferenceInputSelection{selection}, "image", "image-01")
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "hash":
				_, err = f.s.Pool.Exec(ctx, `UPDATE assets SET sha256=repeat('0',64) WHERE id=$1`, before[0].AssetID)
			case "dimensions":
				_, err = f.s.Pool.Exec(ctx, `UPDATE assets SET width=width+1 WHERE id=$1`, before[0].AssetID)
			case "revoke":
				_, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
			default:
				var spec domain.ReferenceSpec
				var raw []byte
				if err = f.s.Pool.QueryRow(ctx, `SELECT spec FROM reference_bindings WHERE id=$1`, f.binding).Scan(&raw); err != nil {
					t.Fatal(err)
				}
				if err = json.Unmarshal(raw, &spec); err != nil {
					t.Fatal(err)
				}
				if kind == "role" {
					spec.Role = "style"
				}
				if kind == "crop" {
					spec.Range = domain.ReferenceRange{Kind: "region", X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8}
				}
				var sourceRevision int64
				if err = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.source).Scan(&sourceRevision); err != nil {
					t.Fatal(err)
				}
				f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 1, f.source: sourceRevision})
				if kind != "binding-version" {
					selection.ExpectedRevision = 2
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			configurePinReferenceTxFixture(t, f, 1)
			_, oldErr := f.a.Repo.PinReferenceInputs(ctx, scope, []ReferenceInputSelection{selection}, "image", "image-01")
			if oldErr == nil {
				t.Fatal("counterexample did not fail", kind)
			}
			limit, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			tx, err := f.s.Pool.Begin(limit)
			if err != nil {
				t.Fatal(err)
			}
			_, gotErr := f.a.Repo.pinReferenceInputsTx(limit, tx, scope, []ReferenceInputSelection{selection}, "image", "image-01")
			_ = tx.Rollback(limit)
			if pinErrorCode(gotErr) != pinErrorCode(oldErr) {
				t.Fatal("pool/tx classification changed", oldErr, gotErr)
			}
			var runs int
			if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); err != nil || runs != 0 || f.calls.Load() != 0 {
				t.Fatal(runs, f.calls.Load(), err)
			}
		})
	}
}

func TestPinReferenceTxCustomLoaderReplacementKeepsOriginalError(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	configurePinReferenceTxFixture(t, f, 1)
	calls := 0
	f.svc.SetBriefLoader(func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		calls++
		return domain.BriefInputSnapshot{}, &RuntimeError{"CUSTOM_REFERENCE_SOURCE", "original custom failure"}
	})
	if f.a.Repo.LoadBriefTx != nil {
		t.Fatal("setter retained previous standard tx callback")
	}
	_, err := f.a.Repo.pinReferenceInputsTx(context.Background(), nil, pinFixtureScope(f), []ReferenceInputSelection{{BindingID: f.binding, ExpectedRevision: 1}}, "image", "image-01")
	if pinErrorCode(err) != "CUSTOM_REFERENCE_SOURCE" || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestPinReferenceTxUnknownStillUsesOriginalAttempt(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	configurePinReferenceTxFixture(t, f, 1)
	f.a.Meter = f.s
	f.status = 502
	in := f.request(t)
	run := f.start(t, in)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	original, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if err != nil || original.Error == nil || original.Error.Certainty != "unknown_outcome" || f.calls.Load() != 1 {
		t.Fatal(original, err, f.calls.Load())
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE assets SET sha256=repeat('0',64) WHERE id=$1`, run.ReferenceInputs[0].AssetID); err != nil {
		t.Fatal(err)
	}
	f.svc.SetBriefLoader(func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		t.Error("old unknown called new pool source")
		return domain.BriefInputSnapshot{}, errors.New("new source unavailable")
	})
	f.svc.SetBriefLoaderTx(func(context.Context, pgx.Tx, Scope) (domain.BriefInputSnapshot, error) {
		t.Error("old unknown called new tx source")
		return domain.BriefInputSnapshot{}, errors.New("new source unavailable")
	})
	if _, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || f.calls.Load() != 1 {
		t.Fatal(err, f.calls.Load())
	}
	again, err := f.a.Repo.Get(ctx, run.ID)
	if err != nil || !reflect.DeepEqual(again.ReferenceInputs, run.ReferenceInputs) {
		t.Fatal("unknown repinned old input", again, err)
	}
}
