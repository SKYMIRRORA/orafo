package data

import (
	"context"
	"errors"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestLayerAnimationPublicationRejectsJSONProofWithoutTrustedContext(t *testing.T) {
	for _, provenance := range []domain.Row{
		{"tool": "layer-animation", "engine": domain.LayerAnimationEngineV1, "automaticallyAdopted": false},
		{"tool": "layer-animation", "automaticallyAdopted": false, "operationId": domain.ID(), "profileDigest": "forged", "operationDigest": "forged"},
	} {
		x := commandTx{ctx: context.Background(), c: domain.Command{Type: "asset.import"}}
		err := x.guardLayerAnimationPublication(domain.Row{"provenance": provenance})
		var de *domain.Error
		if !errors.As(err, &de) || de.Code != "source_changed" {
			t.Fatal("JSON-only proof reached SQL/publication", err)
		}
	}
	// The new guard must not affect unrelated existing imports.
	x := commandTx{ctx: context.Background()}
	if err := x.guardLayerAnimationPublication(domain.Row{"provenance": domain.Row{"tool": "another-local-tool"}}); err != nil {
		t.Fatal("ordinary import behavior changed", err)
	}
}

func TestLayerAnimationPublicationCannotSelectTakeEvenWithBoundInternalProof(t *testing.T) {
	color := "#ff0000"
	doc := domain.DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []domain.DesignLayerV1{{ID: "square", Type: "rect", Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	req := domain.LayerAnimationRequestV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: domain.ID(), DesignEntityID: domain.ID(), DesignRevision: 1, DesignDigest: domain.RenderDigest(doc), DurationTick: 1000, FPS: 12, Tracks: []domain.LayerAnimationTrackV1{{LayerID: "square", Keyframes: []domain.LayerAnimationKeyframeV1{{Tick: 0, Opacity: 1}, {Tick: 1000, X: 40, Opacity: 1}}}}}
	run := domain.LayerAnimationRunV1{ID: req.OperationID, ProjectID: domain.ID(), BranchID: req.BranchID, WorkspaceID: domain.ID(), ActorID: domain.ID(), State: "running", Spec: domain.LayerAnimationSpecV1{Request: req, Design: doc, Assets: []domain.LayerAnimationAssetPinV1{}, ProfileDigest: strings.Repeat("a", 64)}}
	run.Digest = domain.RenderDigest(run.Spec)
	for _, selected := range []any{true, "true", nil} {
		x := commandTx{ctx: WithLayerAnimationPublication(context.Background(), LayerAnimationPublication{Run: run}), p: Principal{UserID: run.ActorID, WorkspaceID: run.WorkspaceID, Role: "owner"}, c: domain.Command{Type: "asset.import", ProjectID: run.ProjectID, BranchID: run.BranchID, CorrelationID: run.ID}}
		take := domain.Row{"entity_id": req.DesignEntityID, "selected": selected, "provenance": domain.Row{"tool": "layer-animation", "engine": domain.LayerAnimationEngineV1, "operationId": run.ID, "operationDigest": run.Digest, "profileDigest": run.Spec.ProfileDigest, "automaticallyAdopted": false}}
		var de *domain.Error
		if err := x.guardLayerAnimationPublication(take); !errors.As(err, &de) || de.Code != "source_changed" {
			t.Fatal("selected/non-boolean take reached SQL/publication", selected, err)
		}
	}
}

func TestLayerAnimationPublicationRejectsAnUnboundInternalRunProof(t *testing.T) {
	x := commandTx{ctx: WithLayerAnimationPublication(context.Background(), LayerAnimationPublication{Run: domain.LayerAnimationRunV1{}}), c: domain.Command{Type: "asset.import"}}
	var de *domain.Error
	if err := x.guardLayerAnimationPublication(domain.Row{"provenance": domain.Row{"automaticallyAdopted": false}}); !errors.As(err, &de) || de.Code != "source_changed" {
		t.Fatal("empty internal proof reached transaction", err)
	}
}
