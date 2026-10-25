package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func storyPropFrozenFixture(t *testing.T) (*promptFixture, *storyReferenceHTTPFixture, StoryMethodMediaRequestV1, Run) {
	t.Helper()
	ctx := context.Background()
	wire := storyReferenceHTTP(t)
	f, in, request := storyReferenceFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	preview := storyReferenceAdmit(t, f, request)
	result, _ := storyReferenceExecute(t, f, in.InvocationID, preview.RunID)
	accepted := domainImageAcceptStory(t, f, in.InvocationID, 1, preview.RunID, result)
	storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	verifyStorySampleChoice(t, f, in.InvocationID)
	view, err := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if err != nil {
		t.Fatal(err)
	}
	shot := view.Source.OrderedShots[0].Entity
	ref := storyReferenceBind(t, f, shot.ID, "prop", wire.raw)
	request = StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "中景，保留已采用道具的实际形状。", Size: "1024x1024", ReferenceSet: &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: []domain.FilmRevisionRefV1{ref}}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 300}}
	preview, err = f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
	if err != nil {
		t.Fatal(err)
	}
	run, err := f.svc.prepareStoryMethodMedia(ctx, f.scope, request, preview.Selection.Source)
	if err != nil {
		t.Fatal(err)
	}
	if run.ReferenceFence != nil || len(run.ReferenceAssetIDs) != 0 || run.FilmContinuity != nil {
		t.Fatal("legacy private Run was rewritten to a generic reference protocol")
	}
	return f, wire, request, run
}

func storyPropResealTestProof(run *Run) {
	f := run.StoryMethodMedia
	f.Source.ReferenceSet.Digest = ""
	f.Source.ReferenceSet.Digest = textRevisionHash(f.Source.ReferenceSet)
	f.Source.Digest = ""
	f.Source.Digest = textRevisionHash(f.Source)
	f.Digest = ""
	f.Digest = textRevisionHash(*f)
}

func TestStoryReferencePropFrozenFenceStrictCompatibility(t *testing.T) {
	for _, mode := range []string{"original-complete-proof", "not-selected", "not-accepted", "binding-deleted", "binding-withdrawn", "new-unconfirmed-prop", "frozen-entity-revision", "frozen-take-revision", "frozen-sha", "missing-frozen-take", "ordinary-run"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			f, wire, request, run := storyPropFrozenFixture(t)
			original := marshal(run)
			image := &run.StoryMethodMedia.Source.ReferenceSet.Images[0].Image
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := f.s.Pool.Exec(ctx, sql, args...); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "not-selected":
				exec(`UPDATE takes SET selected=false WHERE id=$1`, image.TakeID)
			case "not-accepted":
				exec(`UPDATE takes SET status='candidate' WHERE id=$1`, image.TakeID)
			case "binding-deleted":
				exec(`DELETE FROM reference_bindings WHERE id=$1`, image.BindingID)
			case "binding-withdrawn":
				exec(`UPDATE reference_bindings SET spec=jsonb_set(spec,'{status}','"removed"'::jsonb),revision=revision+1 WHERE id=$1`, image.BindingID)
			case "new-unconfirmed-prop":
				// Freeze omitted this later edge. A current-PG lookup must reject
				// the different complete set instead of extending the proof.
				storyReferenceBind(t, f, request.Target.EntityID, "prop", wire.raw)
			case "frozen-entity-revision":
				image.SourceEntityRevision++
				storyPropResealTestProof(&run)
			case "frozen-take-revision":
				image.TakeRevision++
				storyPropResealTestProof(&run)
			case "frozen-sha":
				image.SHA256 = strings.Repeat("0", 64)
				run.StoryMethodMedia.Source.ReferenceSet.Images[0].SubmittedSHA256 = image.SHA256
				storyPropResealTestProof(&run)
			case "missing-frozen-take":
				image.TakeID = ""
				storyPropResealTestProof(&run)
			case "ordinary-run":
				run.StoryMethodMedia, run.ProductionDomain = nil, nil
			}
			if strings.HasPrefix(mode, "frozen-") {
				// A self-consistent digest cannot turn a fabricated frozen fact
				// into an accepted current source version.
				if err := validateStoryMethodMediaRun(run); err != nil {
					t.Fatal("counterexample did not reach the PG version verifier", err)
				}
			}
			tx, err := f.s.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if err = projectAuthoringAuthority(ctx, tx, run.Scope); err != nil {
				t.Fatal(err)
			}
			before := marshal(run)
			props, err := shotPropReferencesTx(ctx, tx, run)
			if mode == "original-complete-proof" {
				if err != nil || len(props) != 1 || props[0].BindingID != image.BindingID || !bytes.Equal(before, original) {
					t.Fatal("complete old proof not preserved", props, err)
				}
			} else if err == nil {
				t.Fatal("stale, incomplete or ordinary source bypassed strict prop verification", mode, props)
			}
			if !bytes.Equal(before, marshal(run)) {
				t.Fatal("local compatibility view changed the Run or its execution digest")
			}
			wire.mu.Lock()
			calls := len(wire.bodies)
			wire.mu.Unlock()
			var attempts int
			if queryErr := tx.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); queryErr != nil || attempts != 0 || calls != 1 {
				t.Fatal("verification created work or sent a new provider request", attempts, calls, queryErr)
			}
		})
	}
}

func TestStoryReferencePropFinalSendRechecksAfterMeterReserve(t *testing.T) {
	for _, mode := range []string{"not-selected", "binding-withdrawn", "new-prop", "membership-revoked"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			f, wire, request, _ := storyPropFrozenFixture(t)
			preview := storyReferenceAdmit(t, f, request)
			if _, err := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: request.Action.InvocationID}); err != nil {
				t.Fatal(err)
			}
			run, err := f.a.Repo.Transition(ctx, preview.RunID, Running, "")
			if err != nil {
				t.Fatal(err)
			}
			original := marshal(run.StoryMethodMedia)
			image := run.StoryMethodMedia.Source.ReferenceSet.Images[0].Image
			meter := &referenceDispatchMeter{wait: func(ctx context.Context, workspace, operation string) error {
				var status string
				if err := f.s.Pool.QueryRow(ctx, `SELECT status FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2`, operation, run.ID).Scan(&status); err != nil || status != "dispatching" || workspace != run.Scope.WorkspaceID {
					t.Fatal("mutation did not occur after committed admission", status, err)
				}
				switch mode {
				case "not-selected":
					_, err = f.s.Pool.Exec(ctx, `UPDATE takes SET selected=false WHERE id=$1`, image.TakeID)
				case "binding-withdrawn":
					_, err = f.s.Pool.Exec(ctx, `UPDATE reference_bindings SET spec=jsonb_set(spec,'{status}','"removed"'::jsonb),revision=revision+1 WHERE id=$1`, image.BindingID)
				case "new-prop":
					storyReferenceBind(t, f, request.Target.EntityID, "prop", wire.raw)
				case "membership-revoked":
					_, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
				}
				return err
			}}
			f.a.Meter = meter
			result, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || result.Outcome != "failed" {
				t.Fatal("post-meter invalidation was not a known no-send failure", result, err)
			}
			attempt, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" || attempt.Result.Outcome != "not_dispatched" || attempt.Result.UsageCertainty != "not_dispatched" {
				t.Fatal("original operation lost its exact no-send receipt", attempt, err)
			}
			if mode == "not-selected" && attempt.Error.Code != "REFERENCE_FENCE_CONFLICT" || mode == "membership-revoked" && attempt.Error.Code != "AUTH_REVOKED" || (mode == "binding-withdrawn" || mode == "new-prop") && (attempt.Error.Code != "GENERATION_NOT_ADMITTED" || attempt.Error.Message != "本次必须明确消费全部有效正向参考；请先处理未确认或超出三份的参考。") {
				t.Fatal("unexpected precise rejection", attempt.Error)
			}
			stored, err := f.a.Repo.Get(ctx, run.ID)
			if err != nil || stored.ReferenceFence != nil || len(stored.ReferenceAssetIDs) != 0 || !bytes.Equal(original, marshal(stored.StoryMethodMedia)) {
				t.Fatal("original private proof rewritten", err)
			}
			wire.mu.Lock()
			calls := len(wire.bodies)
			wire.mu.Unlock()
			if calls != 1 {
				t.Fatal("post-meter stale reference reached provider", calls)
			}
			referenceDispatchMeterReceipt(t, meter, run, "released")
			var count int
			if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count); err != nil || count != 1 {
				t.Fatal("rejection created another attempt", count, err)
			}
			var old StoryMethodMediaSelectionV1
			if json.Unmarshal(original, &old) != nil || old.ExecutionDigest != stored.StoryMethodMedia.ExecutionDigest {
				t.Fatal("old execution identity changed")
			}
		})
	}
}
