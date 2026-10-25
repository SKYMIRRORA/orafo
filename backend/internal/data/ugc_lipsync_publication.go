package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
)

// The capability is created by the local media service only. It is not accepted
// from command JSON. The original project transaction serializes publication
// with trash changes, and the locked membership/source rows serialize edits.
type UgcLipsyncPublicationSource struct {
	AssetID, TakeID, EntityID, SHA256, MIMEType string
	EntityRevision, TakeRevision, Size          int64
}
type UgcLipsyncPublication struct {
	OperationID, Digest, ProfileDigest, ActorID, WorkspaceID, ProjectID, BranchID string
	Video, Audio                                                                  UgcLipsyncPublicationSource
}
type ugcLipsyncPublicationKey struct{}

func WithUgcLipsyncPublication(ctx context.Context, p UgcLipsyncPublication) context.Context {
	return context.WithValue(ctx, ugcLipsyncPublicationKey{}, p)
}

func (x *commandTx) guardUgcLipsyncPublication(take domain.Row) error {
	provenance := domain.DecodeRow(take["provenance"])
	proof, supplied := x.ctx.Value(ugcLipsyncPublicationKey{}).(UgcLipsyncPublication)
	if domain.String(provenance, "tool") != "ugc-lipsync" && !supplied {
		return nil
	}
	bad := func() error {
		return domain.E("source_changed", "口型结果的固定画面、声音、权限或原任务已改变，未登记候选")
	}
	if e := CheckProjectProductionAllowedTx(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID); e != nil {
		return e
	}
	if !supplied || x.c.Type != "asset.import" || x.c.CorrelationID != proof.OperationID || x.p.UserID != proof.ActorID || x.p.WorkspaceID != proof.WorkspaceID || x.c.ProjectID != proof.ProjectID || x.c.BranchID != proof.BranchID || domain.String(take, "entity_id") != proof.Video.EntityID || domain.String(provenance, "operationId") != proof.OperationID || domain.String(provenance, "operationDigest") != proof.Digest || domain.String(provenance, "profileDigest") != proof.ProfileDigest || provenance["automaticallyAdopted"] != false {
		return bad()
	}
	for _, entry := range []struct {
		key string
		pin UgcLipsyncPublicationSource
	}{{"ugcLipsyncVideo", proof.Video}, {"ugcLipsyncAudio", proof.Audio}} {
		var rawPin struct {
			ActorID        string `json:"actorId"`
			WorkspaceID    string `json:"workspaceId"`
			ProjectID      string `json:"projectId"`
			BranchID       string `json:"branchId"`
			AssetID        string `json:"assetId"`
			TakeID         string `json:"takeId"`
			EntityID       string `json:"entityId"`
			SHA256         string `json:"sha256"`
			MIMEType       string `json:"mimeType"`
			EntityRevision int64  `json:"entityRevision"`
			TakeRevision   int64  `json:"takeRevision"`
			Size           int64  `json:"size"`
		}
		raw, _ := json.Marshal(provenance[entry.key])
		if json.Unmarshal(raw, &rawPin) != nil || rawPin.ActorID != proof.ActorID || rawPin.WorkspaceID != proof.WorkspaceID || rawPin.ProjectID != proof.ProjectID || rawPin.BranchID != proof.BranchID || (UgcLipsyncPublicationSource{rawPin.AssetID, rawPin.TakeID, rawPin.EntityID, rawPin.SHA256, rawPin.MIMEType, rawPin.EntityRevision, rawPin.TakeRevision, rawPin.Size}) != entry.pin {
			return bad()
		}
		pin := entry.pin
		var asset, entity, takeID, sha, mime, role string
		var size, entityRevision, takeRevision int64
		err := x.tx.QueryRow(x.ctx, `SELECT a.id::text,e.id::text,t.id::text,a.sha256,a.mime_type,a.size,e.revision,t.revision,m.role FROM assets a JOIN takes t ON t.asset_id=a.id AND t.workspace_id=a.workspace_id JOIN creative_entities e ON e.id=t.entity_id AND e.project_id=a.project_id JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$7 AND m.disabled_at IS NULL WHERE a.id=$1 AND t.id=$2 AND e.id=$3 AND a.workspace_id=$4 AND a.project_id=$5 AND e.branch_id=$6 FOR SHARE OF a,t,e,m`, pin.AssetID, pin.TakeID, pin.EntityID, proof.WorkspaceID, proof.ProjectID, proof.BranchID, proof.ActorID).Scan(&asset, &entity, &takeID, &sha, &mime, &size, &entityRevision, &takeRevision, &role)
		if err != nil || sha != pin.SHA256 || mime != pin.MIMEType || size != pin.Size || entityRevision != pin.EntityRevision || takeRevision != pin.TakeRevision || (role != "owner" && role != "editor") {
			return bad()
		}
		var trashed bool
		if x.tx.QueryRow(x.ctx, `SELECT COALESCE((SELECT trashed FROM asset_trash WHERE asset_id=$1 AND workspace_id=$2),false)`, pin.AssetID, proof.WorkspaceID).Scan(&trashed) != nil || trashed {
			return bad()
		}
	}
	return nil
}
