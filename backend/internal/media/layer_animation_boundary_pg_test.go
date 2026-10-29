package media

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func animationBoundaryFixture(t *testing.T) (*LayerAnimationService, data.Principal, domain.RenderScope, domain.LayerAnimationRequestV1) {
	t.Helper()
	directory := os.Getenv("ORAFO_LAYER_ANIMATION_TEST_RENDERER")
	if directory == "" {
		t.Skip("requires actual fixed Canvas runtime and isolated PostgreSQL")
	}
	plan, p, scope := previewPG(t)
	canvas, err := artboard.LocalNodeRenderer(directory)
	if err != nil {
		t.Fatal(err)
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Fatal(err)
	}
	s := &LayerAnimationService{Store: plan.Store, Assets: plan.Assets, Renderer: LayerAnimationRenderer{Canvas: canvas, FFmpeg: ff, FFprobe: probe}}
	color := "#ff0000"
	doc := domain.DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []domain.DesignLayerV1{{ID: "square", Type: "rect", X: 8, Y: 20, Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	raw, _ := json.Marshal(doc)
	entity := domain.ID()
	_, err = plan.Store.Pool.Exec(t.Context(), `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties)VALUES($1,$2,$3,$4,'design','animation boundary original',$5::jsonb)`, entity, p.WorkspaceID, scope.ProjectID, scope.BranchID, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	r := domain.LayerAnimationRequestV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: scope.BranchID, DesignEntityID: entity, DesignRevision: 1, DesignDigest: domain.RenderDigest(doc), DurationTick: 1000, FPS: 12, Tracks: []domain.LayerAnimationTrackV1{{LayerID: "square", Keyframes: []domain.LayerAnimationKeyframeV1{{Tick: 0, X: 8, Y: 20, Opacity: 1}, {Tick: 1000, X: 80, Y: 20, Opacity: 1}}}}}
	return s, p, scope, r
}

func assertAnimationNoPublishedCandidate(t *testing.T, s *LayerAnimationService, scope domain.RenderScope) {
	t.Helper()
	var assets, takes int
	if err := s.Store.Pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM assets WHERE project_id=$1),(SELECT count(*) FROM takes WHERE entity_id IN(SELECT id FROM creative_entities WHERE project_id=$1))`, scope.ProjectID).Scan(&assets, &takes); err != nil || assets != 0 || takes != 0 {
		t.Fatal("refused animation published database candidate", assets, takes, err)
	}
	err := filepath.WalkDir(s.Assets.Root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			t.Errorf("refused animation published physical bytes: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLayerAnimationPGBusyRefusalKeepsOriginalPreparedUntilExplicitExecute(t *testing.T) {
	s, p, scope, request := animationBoundaryFixture(t)
	prepared, err := s.Prepare(t.Context(), p, scope.ProjectID, request)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case layerAnimationSlots <- struct{}{}:
	default:
		t.Fatal("fixture could not reserve the actual local rendering slot")
	}
	held := true
	defer func() {
		if held {
			<-layerAnimationSlots
		}
	}()
	_, err = s.Execute(t.Context(), p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
	var refusal *domain.Error
	if !errors.As(err, &refusal) || refusal.Code != "animation_busy" {
		t.Fatal("busy refusal did not prove this original operation was not started", err)
	}
	unchanged, err := s.Get(t.Context(), p, scope.ProjectID, scope.BranchID, request.OperationID)
	if err != nil || unchanged.State != "prepared" || unchanged.Digest != prepared.Digest || unchanged.Output != nil {
		t.Fatal("busy original was consumed or replaced", unchanged, err)
	}
	assertAnimationNoPublishedCandidate(t, s, scope)
	<-layerAnimationSlots
	held = false
	// A separate explicit request can now execute this same immutable original.
	done, err := s.Execute(t.Context(), p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
	if err != nil || done.State != "succeeded" || done.Output == nil || done.ID != prepared.ID {
		t.Fatal("original operation could not explicitly execute after the slot was released", done, err)
	}
	unchanged, err = s.Get(t.Context(), p, scope.ProjectID, scope.BranchID, request.OperationID)
	if err != nil || domain.RenderDigest(unchanged.Output) != domain.RenderDigest(done.Output) {
		t.Fatal("recovered a replacement candidate", unchanged, err)
	}
}

func TestLayerAnimationPGStorageQuotaBeforePhysicalPublication(t *testing.T) {
	s, p, scope, request := animationBoundaryFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	prepared, err := s.Prepare(ctx, p, scope.ProjectID, request)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	done, err := s.Execute(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if done.State == "succeeded" || done.Output != nil {
		t.Fatal("animation bypassed workspace storage quota", done.State, done.Output)
	}
	assertAnimationNoPublishedCandidate(t, s, scope)
}

func TestLayerAnimationPGCancelOriginalRunningTaskStopsCandidate(t *testing.T) {
	s, p, scope, request := animationBoundaryFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	prepared, err := s.Prepare(ctx, p, scope.ProjectID, request)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		op  domain.LayerAnimationRunV1
		err error
	}
	done := make(chan result, 1)
	go func() {
		op, err := s.Execute(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
		done <- result{op, err}
	}()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var state string
		if err := s.Store.Pool.QueryRow(ctx, `SELECT state FROM layer_animation_runs WHERE id=$1`, request.OperationID).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("original operation never entered running", state)
		}
		time.Sleep(20 * time.Millisecond)
	}
	op, err := s.Cancel(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID)
	if err != nil || op.State != "cancelled" {
		t.Fatal(op, err)
	}
	select {
	case got := <-done:
		if got.err != nil || got.op.State != "cancelled" || got.op.Output != nil {
			t.Fatal(got.op, got.err)
		}
	case <-ctx.Done():
		t.Fatal("cancel did not stop original render")
	}
	assertAnimationNoPublishedCandidate(t, s, scope)
}

func animationChangeWhileFramesRun(t *testing.T, change string) {
	t.Helper()
	s, p, scope, request := animationBoundaryFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	prepared, err := s.Prepare(ctx, p, scope.ProjectID, request)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if change == "source" {
		if _, err = tx.Exec(ctx, `SELECT id FROM creative_entities WHERE id=$1 FOR UPDATE`, request.DesignEntityID); err != nil {
			t.Fatal(err)
		}
	} else {
		if _, err = tx.Exec(ctx, `SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2 FOR UPDATE`, p.WorkspaceID, p.UserID); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		op  domain.LayerAnimationRunV1
		err error
	}
	done := make(chan result, 1)
	go func() {
		op, err := s.Execute(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
		done <- result{op, err}
	}()
	// The immutable source and image read have completed before the embedded
	// frame program is written. The row lock makes the final publication wait
	// for the actual changed revision/current role rather than a timing guess.
	deadline := time.Now().Add(45 * time.Second)
	for {
		paths, err := filepath.Glob(filepath.Join(s.Assets.Root, ".layer-animation-*", "layer-animation-frames.mjs"))
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) > 0 {
			break
		}
		select {
		case early := <-done:
			t.Fatal("run finished before the post-source boundary", early.op, early.err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("renderer did not reach post-source frame boundary")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if change == "source" {
		_, err = tx.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, request.DesignEntityID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.op.State != "failed" || got.op.Output != nil {
			t.Fatal("changed source or revoked writer published", change, got.op)
		}
	case <-ctx.Done():
		t.Fatal("publication did not finish after boundary change")
	}
	assertAnimationNoPublishedCandidate(t, s, scope)
}

func TestLayerAnimationPGSourceChangesAfterFrameStartRejectBeforePublication(t *testing.T) {
	animationChangeWhileFramesRun(t, "source")
}
func TestLayerAnimationPGWriteRevokedAfterFrameStartRejectBeforePublication(t *testing.T) {
	animationChangeWhileFramesRun(t, "role")
}
