package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type CharacterMethodReuseReceiptV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Kind             string                        `json:"kind"`
	State            string                        `json:"state"`
	Scope            domain.CharacterMethodScopeV1 `json:"scope"`
	PackageID        string                        `json:"packageId"`
	CommandID        string                        `json:"commandId"`
	Command          *domain.Command               `json:"command,omitempty"`
	CanonicalRequest string                        `json:"canonicalRequest"`
	RequestHash      string                        `json:"requestHash"`
	Result           *domain.Result                `json:"result,omitempty"`
}

// This is original commit evidence, including after a reference is removed. It
// does not assert that a historical package/identity is still usable today.
func (s *Store) CharacterMethodReuseReceipt(ctx context.Context, p Principal, project, branch, pkg, id string) (CharacterMethodReuseReceiptV1, error) {
	out := CharacterMethodReuseReceiptV1{SchemaVersion: 1, Kind: "character-method-reuse-receipt", State: "not_found", Scope: domain.CharacterMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, PackageID: pkg, CommandID: id}
	for _, v := range []string{project, branch, pkg, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, domain.E("invalid_argument", "原角色包、命令和方案身份无效")
		}
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodSourceAccess(ctx, tx, p, project, branch); e != nil {
		return out, e
	}
	var canonical *string
	var raw, payload, changes []byte
	var kind, actor, workspace, storedProject, storedBranch, correlation string
	e = tx.QueryRow(ctx, `SELECT (SELECT r.canonical_request FROM character_method_reuse_requests r WHERE r.command_id=c.id AND r.package_id=$2),request_hash,type,actor_id::text,workspace_id::text,project_id::text,branch_id::text,correlation_id,payload,result,changes FROM commands c WHERE id=$1`, id, pkg).Scan(&canonical, &out.RequestHash, &kind, &actor, &workspace, &storedProject, &storedBranch, &correlation, &payload, &raw, &changes)
	if errors.Is(e, pgx.ErrNoRows) {
		out.RequestHash = ""
	} else if e != nil {
		return out, e
	} else {
		if kind != "reference.bind" || actor != p.UserID || workspace != p.WorkspaceID || storedProject != project || storedBranch != branch {
			return out, domain.E("not_found", "原复用回执不属于当前身份或范围")
		}
		var original struct {
			Spec domain.ReferenceSpec `json:"spec"`
		}
		if json.Unmarshal(payload, &original) != nil || original.Spec.CharacterPackagePin == nil || original.Spec.CharacterPackagePin.PackageID != pkg {
			return out, domain.E("not_found", "原命令不是此固定角色包的复用")
		}
		if canonical == nil {
			out.State = "legacy_unverifiable"
			out.RequestHash = ""
		} else {
			var command domain.Command
			var result domain.Result
			var cc []domain.Change
			if Hash(*canonical) != out.RequestHash || json.Unmarshal([]byte(*canonical), &command) != nil || command.Validate() != nil || command.CommandID != id || command.Type != kind || command.WorkspaceID != workspace || command.ProjectID != project || command.BranchID != branch || command.Actor != (domain.Actor{Kind: "user", ID: actor}) || command.CorrelationID != correlation || !sameTextRevisionJSON(command.Payload, payload) || json.Unmarshal(raw, &result) != nil || json.Unmarshal(changes, &cc) != nil || result.CommandID != id || result.BranchID != branch || result.EventID < 1 || result.ProjectRevision < 1 || result.Replayed || !sameFilmChanges(result.Changes, cc) || len(cc) != 1 {
				return out, completeCommandUnavailable()
			}
			var in struct {
				ID   string               `json:"id"`
				Spec domain.ReferenceSpec `json:"spec"`
			}
			if json.Unmarshal(command.Payload, &in) != nil || in.ID != domain.CharacterMethodDerivedID(id, "reference", "fixed-package") || in.Spec.CharacterPackagePin == nil || in.Spec.CharacterPackagePin.PackageID != pkg || in.Spec.DetailPin == nil || in.Spec.VersionPolicy != "fixed" || in.Spec.Role != "identity" || in.Spec.Status != "confirmed" || cc[0].ResourceType != "referenceBinding" || cc[0].ResourceID != in.ID || cc[0].Before != nil || !sameTextRevisionJSON(marshalJSON(in.Spec), marshalJSON(cc[0].After["spec"])) {
				return out, domain.E("not_found", "原命令不是此固定角色包的复用")
			}
			var exists bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_packages WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND character_id=$5 AND manifest_digest=$6)`, pkg, workspace, project, branch, in.Spec.SourceEntityID, in.Spec.CharacterPackagePin.ManifestDigest).Scan(&exists); e != nil {
				return out, e
			}
			if !exists {
				return out, domain.E("not_found", "原复用包的固定范围无法核对")
			}
			var event []byte
			var eventKind, eventCommand string
			if e = tx.QueryRow(ctx, `SELECT type,command_id::text,payload FROM domain_events WHERE seq=$1 AND workspace_id=$2 AND project_id=$3`, result.EventID, workspace, project).Scan(&eventKind, &eventCommand, &event); e != nil {
				return out, completeCommandUnavailable()
			}
			var ev struct {
				CommandID       string          `json:"commandId"`
				BranchID        string          `json:"branchId"`
				ProjectRevision int64           `json:"projectRevision"`
				Changes         []domain.Change `json:"changes"`
			}
			if json.Unmarshal(event, &ev) != nil || eventKind != kind || eventCommand != id || ev.CommandID != id || ev.BranchID != branch || ev.ProjectRevision != result.ProjectRevision || !sameFilmChanges(ev.Changes, cc) {
				return out, completeCommandUnavailable()
			}
			out.State = "applied"
			out.Command = &command
			out.CanonicalRequest = *canonical
			out.Result = &result
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = characterMethodSourceAccess(ctx, s.Pool, p, project, branch); e != nil {
		return CharacterMethodReuseReceiptV1{}, e
	}
	return out, nil
}
