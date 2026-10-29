package data

import (
	"context"
	"encoding/json"

	"orafo/internal/domain"
)

// Only the local renderer supplies this capability. Command JSON cannot claim
// that it held a source revision or executed the fixed animation runtime.
type LayerAnimationPublication struct{ Run domain.LayerAnimationRunV1 }
type layerAnimationPublicationKey struct{}

func WithLayerAnimationPublication(ctx context.Context, proof LayerAnimationPublication) context.Context {
	return context.WithValue(ctx, layerAnimationPublicationKey{}, proof)
}

func (x *commandTx) guardLayerAnimationPublication(take domain.Row) error {
	provenance := domain.DecodeRow(take["provenance"])
	proof, supplied := x.ctx.Value(layerAnimationPublicationKey{}).(LayerAnimationPublication)
	if !supplied && domain.String(provenance, "tool") != "layer-animation" {
		return nil
	}
	bad := func() error {
		return domain.E("source_changed", "动画原任务、画板、素材或当前权限已变化，未登记候选")
	}
	if selected, present := take["selected"]; present && selected != false {
		return bad()
	}
	run := proof.Run
	request := run.Spec.Request
	if !supplied || x.c.Type != "asset.import" || x.c.CorrelationID != run.ID || run.ActorID != x.p.UserID || run.WorkspaceID != x.p.WorkspaceID || run.ProjectID != x.c.ProjectID || run.BranchID != x.c.BranchID || request.OperationID != run.ID || request.BranchID != run.BranchID || request.Validate(run.Spec.Design) != nil || domain.RenderDigest(run.Spec) != run.Digest || domain.String(take, "entity_id") != request.DesignEntityID || domain.String(provenance, "operationId") != run.ID || domain.String(provenance, "operationDigest") != run.Digest || domain.String(provenance, "profileDigest") != run.Spec.ProfileDigest || domain.String(provenance, "engine") != domain.LayerAnimationEngineV1 || provenance["automaticallyAdopted"] != false {
		return bad()
	}
	if err := CheckProjectProductionAllowedTx(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID); err != nil {
		return err
	}
	var stored []byte
	var state, digest, role string
	err := x.tx.QueryRow(x.ctx, `SELECT r.spec,r.state,r.digest,m.role FROM layer_animation_runs r JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.actor_id AND m.disabled_at IS NULL WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND r.project_id=$4 AND r.branch_id=$5 FOR UPDATE OF r FOR SHARE OF m`, run.ID, x.p.WorkspaceID, x.p.UserID, x.c.ProjectID, x.c.BranchID).Scan(&stored, &state, &digest, &role)
	var spec domain.LayerAnimationSpecV1
	if err != nil || state != "running" || digest != run.Digest || (role != "owner" && role != "editor") || json.Unmarshal(stored, &spec) != nil || domain.RenderDigest(spec) != run.Digest {
		return bad()
	}
	var properties []byte
	var revision int64
	var kind string
	if x.tx.QueryRow(x.ctx, `SELECT revision,type,properties FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, request.DesignEntityID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&revision, &kind, &properties) != nil || revision != request.DesignRevision || kind != "design" {
		return bad()
	}
	var doc domain.DesignDocumentV1
	if json.Unmarshal(properties, &doc) != nil || domain.RenderDigest(doc) != request.DesignDigest {
		return bad()
	}
	expected := map[string]bool{}
	for _, layer := range doc.Elements {
		if layer.AssetID != nil {
			expected[*layer.AssetID] = true
		}
	}
	if len(expected) != len(spec.Assets) {
		return bad()
	}
	for _, pin := range spec.Assets {
		if !expected[pin.AssetID] {
			return bad()
		}
		delete(expected, pin.AssetID)
		var sha, mime string
		var size int64
		if x.tx.QueryRow(x.ctx, `SELECT sha256,mime_type,size FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, pin.AssetID, x.p.WorkspaceID, x.c.ProjectID).Scan(&sha, &mime, &size) != nil || sha != pin.SHA256 || mime != pin.MIMEType || size != pin.Size {
			return bad()
		}
		var trashed bool
		if x.tx.QueryRow(x.ctx, `SELECT COALESCE((SELECT trashed FROM asset_trash WHERE asset_id=$1 AND workspace_id=$2),false)`, pin.AssetID, x.p.WorkspaceID).Scan(&trashed) != nil || trashed {
			return bad()
		}
	}
	return nil
}
