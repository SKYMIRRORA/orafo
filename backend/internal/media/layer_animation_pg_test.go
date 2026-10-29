package media

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"orafo/internal/artboard"
	"orafo/internal/domain"
)

func TestLayerAnimationPGActualOriginalRunCandidateAndRecovery(t *testing.T) {
	directory := os.Getenv("ORAFO_LAYER_ANIMATION_TEST_RENDERER")
	if directory == "" {
		t.Skip("requires actual fixed Canvas runtime package and owned PostgreSQL")
	}
	plan, p, scope := previewPG(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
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
	service := &LayerAnimationService{Store: plan.Store, Assets: plan.Assets, Renderer: LayerAnimationRenderer{Canvas: canvas, FFmpeg: ff, FFprobe: probe}}
	color := "#ff0000"
	doc := domain.DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []domain.DesignLayerV1{{ID: "square", Type: "rect", X: 8, Y: 20, Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	raw, _ := json.Marshal(doc)
	entity := domain.ID()
	_, err = plan.Store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties)VALUES($1,$2,$3,$4,'design','animation original',$5::jsonb)`, entity, p.WorkspaceID, scope.ProjectID, scope.BranchID, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	request := domain.LayerAnimationRequestV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: scope.BranchID, DesignEntityID: entity, DesignRevision: 1, DesignDigest: domain.RenderDigest(doc), DurationTick: 1000, FPS: 12, Tracks: []domain.LayerAnimationTrackV1{{LayerID: "square", Keyframes: []domain.LayerAnimationKeyframeV1{{Tick: 0, X: 8, Y: 20, Opacity: 1}, {Tick: 1000, X: 80, Y: 20, Opacity: 1}}}}}
	prepared, err := service.Prepare(ctx, p, scope.ProjectID, request)
	if err != nil || prepared.State != "prepared" {
		t.Fatal(prepared, err)
	}
	altered := request
	altered.FPS = 24
	if _, err = service.Prepare(ctx, p, scope.ProjectID, altered); err == nil {
		t.Fatal("same operation identity rebound")
	}
	done, err := service.Execute(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
	if err != nil || done.State != "succeeded" || done.Output == nil {
		t.Fatal(done, err)
	}
	var selected bool
	var source []byte
	if err = plan.Store.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, done.Output.TakeID).Scan(&selected); err != nil || selected {
		t.Fatal("local animation auto-adopted", selected, err)
	}
	if err = plan.Store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, entity).Scan(&source); err != nil {
		t.Fatal(err)
	}
	var original domain.DesignDocumentV1
	if json.Unmarshal(source, &original) != nil || domain.RenderDigest(original) != request.DesignDigest {
		t.Fatal("original design replaced")
	}
	// No renderer is configured on this new instance: reloading or resubmitting
	// the same accepted identity must recover bytes, never render a second run.
	recovery := &LayerAnimationService{Store: plan.Store, Assets: plan.Assets}
	repeated, err := recovery.Execute(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID, prepared.Digest)
	if err != nil || repeated.Output == nil || repeated.Output.TakeID != done.Output.TakeID {
		t.Fatal("original run not recovered", repeated, err)
	}
	if _, err = plan.Store.Pool.Exec(ctx, `UPDATE layer_animation_runs SET state='unknown',output=NULL WHERE id=$1`, request.OperationID); err != nil {
		t.Fatal(err)
	}
	recovered, err := recovery.Get(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID)
	if err != nil || recovered.State != "succeeded" || recovered.Output.TakeID != done.Output.TakeID {
		t.Fatal("post-publication lost receipt rerendered or lost", recovered, err)
	}
	request.OperationID = domain.ID()
	pending, err := service.Prepare(ctx, p, scope.ProjectID, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = plan.Store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, entity); err != nil {
		t.Fatal(err)
	}
	stale, err := service.Execute(ctx, p, scope.ProjectID, scope.BranchID, request.OperationID, pending.Digest)
	if err != nil || stale.State != "failed" || stale.Output != nil {
		t.Fatal("stale source was published", stale, err)
	}
	var count int
	if err = plan.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1`, entity).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate or stale candidate", count, err)
	}
}
