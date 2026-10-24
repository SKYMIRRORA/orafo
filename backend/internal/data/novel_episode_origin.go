package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

func novelSourceError() error {
	return domain.E("scope_mismatch", "原著工程、道具或素材来源已变化，请重新核对原来源")
}
func novelLock(lock bool) string {
	if lock {
		return " FOR SHARE NOWAIT"
	}
	return ""
}
func novelQueryError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "55P03" {
		return domain.E("source_changed", "原来源正在修改，请重新核对；本次未使用旧来源")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return novelSourceError()
	}
	return err
}
func novelRow(ctx context.Context, q PropOriginQuerier, table, id, workspace, project, branch string, lock bool) (domain.Row, error) {
	query := "SELECT to_jsonb(r) FROM " + table + " r WHERE id=$1 AND workspace_id=$2"
	args := []any{id, workspace}
	if project != "" {
		args = append(args, project)
		query += " AND project_id=$3"
	}
	if branch != "" {
		args = append(args, branch)
		query += " AND branch_id=$4"
	}
	var raw []byte
	if err := q.QueryRow(ctx, query+novelLock(lock), args...).Scan(&raw); err != nil {
		return nil, novelQueryError(err)
	}
	var row domain.Row
	if json.Unmarshal(raw, &row) != nil {
		return nil, novelSourceError()
	}
	return row, nil
}
func novelProject(ctx context.Context, q PropOriginQuerier, workspace, project, branch string, lock bool) error {
	r, err := novelRow(ctx, q, "projects", project, workspace, "", "", lock)
	if err != nil {
		return err
	}
	if domain.String(r, "status") != "active" {
		return novelSourceError()
	}
	var id string
	err = q.QueryRow(ctx, `SELECT id::text FROM branches WHERE id=$1 AND workspace_id=$2 AND project_id=$3`+novelLock(lock), branch, workspace, project).Scan(&id)
	return novelQueryError(err)
}
func novelMember(ctx context.Context, q PropOriginQuerier, p Principal, lock bool) error {
	if p.UserID == "" {
		return nil
	} // internal projection: enclosing Snapshot already checked current workspace membership.
	var role string
	if err := q.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`+novelLock(lock), p.WorkspaceID, p.UserID).Scan(&role); err != nil {
		return novelQueryError(err)
	}
	return nil
}

func novelCurrentLink(ctx context.Context, q PropOriginQuerier, workspace string, link domain.Row, lock bool) error {
	if link["active"] != true {
		return novelSourceError()
	}
	project, branch := domain.String(link, "parent_project_id"), domain.String(link, "parent_branch_id")
	if err := novelProject(ctx, q, workspace, project, branch, lock); err != nil {
		return err
	}
	script, err := novelRow(ctx, q, "creative_entities", domain.String(link, "parent_script_id"), workspace, project, branch, lock)
	if err != nil {
		return err
	}
	if !inString(domain.String(script, "type"), "script", "text") {
		return novelSourceError()
	}
	note, err := novelRow(ctx, q, "creative_entities", domain.String(link, "handoff_note_id"), workspace, project, branch, lock)
	if err != nil {
		return err
	}
	if domain.String(note, "type") != "note" {
		return novelSourceError()
	}
	tagged := false
	if tags, ok := domain.DecodeRow(note["properties"])["tags"].([]any); ok {
		for _, tag := range tags {
			tagged = tagged || tag == "orafo:novel:v1"
		}
	}
	if !tagged {
		return novelSourceError()
	}
	var envelope struct {
		Format string                `json:"format"`
		Scope  domain.NovelPropScope `json:"scope"`
		Kind   string                `json:"kind"`
		Key    string                `json:"key"`
		Value  domain.Row            `json:"value"`
	}
	scope := domain.NovelPropScope{ProjectID: project, BranchID: branch, ScriptID: domain.String(link, "parent_script_id")}
	if json.Unmarshal([]byte(domain.String(note, "content")), &envelope) != nil || envelope.Format != "orafo:novel:v1" || envelope.Scope != scope || envelope.Kind != "handoff" || novelRecordUUID(scope, "handoff", envelope.Key) != domain.String(link, "handoff_note_id") {
		return novelSourceError()
	}
	h := envelope.Value
	creator := Principal{WorkspaceID: workspace, UserID: domain.String(h, "actorId")}
	if domain.Number(h, "version") != 1 || !domain.ValidProjectRecipeID(creator.UserID) || ValidateProjectCreationOperation(domain.String(h, "operationId")) != nil || envelope.Key != fmt.Sprintf("source-%s:outline-%s:episode-%d", domain.String(link, "source_hash"), domain.String(link, "outline_hash"), int(domain.Number(link, "episode_number"))) {
		return novelSourceError()
	}
	if domain.String(h, "phase") != "complete" || domain.String(h, "workspaceId") != workspace || domain.String(h, "projectId") != domain.String(link, "project_id") || domain.String(h, "branchId") != domain.String(link, "branch_id") || domain.String(h, "scriptId") != domain.String(link, "child_script_id") || domain.String(h, "scriptCommandId") != domain.String(link, "initialize_command_id") || domain.String(h, "documentId") != domain.String(link, "document_id") || domain.String(h, "sourceHash") != domain.String(link, "source_hash") || domain.String(h, "outlineHash") != domain.String(link, "outline_hash") || domain.String(h, "bodyHash") != domain.String(link, "body_hash") || domain.Number(h, "number") != domain.Number(link, "episode_number") || projectCreationCommandID(creator, domain.String(h, "operationId")) != domain.String(link, "creation_command_id") {
		return novelSourceError()
	}
	child, err := novelRow(ctx, q, "creative_entities", domain.String(link, "child_script_id"), workspace, domain.String(link, "project_id"), domain.String(link, "branch_id"), lock)
	if err != nil {
		return err
	}
	if domain.String(child, "type") != "script" {
		return novelSourceError()
	}
	return nil
}

// Check the existing source pointers and original three notes, without copying
// a second canon body. Only the last association for this exact scope is current.
func novelParentBasis(ctx context.Context, q PropOriginQuerier, workspace string, link, entity domain.Row, lock bool) ([]domain.NovelPropSource, map[string]int64, string, error) {
	pins := map[string]int64{}
	raw, present := domain.DecodeRow(entity["properties"])["novelCanonSources"]
	if !present {
		return nil, pins, domain.RenderDigest(domain.Row{"manual": true}), nil
	}
	sources, err := domain.ParseNovelPropSources(raw)
	if err != nil {
		return nil, nil, "", novelSourceError()
	}
	var current *domain.NovelPropSource
	for i := range sources {
		s := &sources[i]
		if s.Scope.ProjectID == domain.String(link, "parent_project_id") && s.Scope.BranchID == domain.String(link, "parent_branch_id") && s.Scope.ScriptID == domain.String(link, "parent_script_id") {
			current = s
		}
	}
	if len(sources) > 0 && current == nil {
		return nil, nil, "", novelSourceError()
	}
	if current == nil {
		return nil, pins, domain.RenderDigest(domain.Row{"manual": true}), nil
	}
	if len(current.BasisRevisions) != 3 {
		return nil, nil, "", novelSourceError()
	}
	ids := []string{}
	for id := range current.BasisRevisions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	kinds := map[string]bool{}
	for _, id := range ids {
		note, e := novelRow(ctx, q, "creative_entities", id, workspace, current.Scope.ProjectID, current.Scope.BranchID, lock)
		if e != nil {
			return nil, nil, "", e
		}
		if domain.String(note, "type") != "note" || int64(domain.Number(note, "revision")) != current.BasisRevisions[id] {
			return nil, nil, "", novelSourceError()
		}
		var envelope struct {
			Format string                `json:"format"`
			Scope  domain.NovelPropScope `json:"scope"`
			Kind   string                `json:"kind"`
			Key    string                `json:"key"`
			Value  domain.Row            `json:"value"`
		}
		if json.Unmarshal([]byte(domain.String(note, "content")), &envelope) != nil || envelope.Format != "orafo:novel:v1" || envelope.Scope != current.Scope || envelope.Key != "active" || kinds[envelope.Kind] {
			return nil, nil, "", novelSourceError()
		}
		tagged := false
		if tags, ok := domain.DecodeRow(note["properties"])["tags"].([]any); ok {
			for _, t := range tags {
				tagged = tagged || t == "orafo:novel:v1"
			}
		}
		if !tagged {
			return nil, nil, "", novelSourceError()
		}
		switch envelope.Kind {
		case "source", "canon":
			parts, ok := envelope.Value["parts"].([]any)
			if domain.Number(envelope.Value, "version") != 1 || !domain.ValidSHA256(domain.String(envelope.Value, "digest")) || !ok || len(parts) < 1 || len(parts) > 1500 {
				return nil, nil, "", novelSourceError()
			}
			for _, p := range parts {
				r := domain.DecodeRow(p)
				if domain.String(r, "key") == "" || !domain.ValidSHA256(domain.String(r, "digest")) {
					return nil, nil, "", novelSourceError()
				}
			}
			if envelope.Kind == "canon" && domain.String(envelope.Value, "digest") != current.CanonHash {
				return nil, nil, "", novelSourceError()
			}
		case "canon-review":
			if domain.String(envelope.Value, "hash") != current.CanonHash {
				return nil, nil, "", novelSourceError()
			}
			if _, e := time.Parse(time.RFC3339Nano, domain.String(envelope.Value, "reviewedAt")); e != nil {
				return nil, nil, "", novelSourceError()
			}
		default:
			return nil, nil, "", novelSourceError()
		}
		kinds[envelope.Kind] = true
		pins[id] = current.BasisRevisions[id]
	}
	if !kinds["source"] || !kinds["canon"] || !kinds["canon-review"] {
		return nil, nil, "", novelSourceError()
	}
	return []domain.NovelPropSource{*current}, pins, domain.RenderDigest(current), nil
}

func verifyPropAssetOrigin(ctx context.Context, q PropOriginQuerier, p Principal, project, branch, entity, takeID, assetID string, lock bool) (VerifiedPropAsset, error) {
	out := VerifiedPropAsset{}
	if err := novelMember(ctx, q, p, lock); err != nil {
		return out, err
	}
	child, err := novelRow(ctx, q, "creative_entities", entity, p.WorkspaceID, project, branch, lock)
	if err != nil {
		return out, err
	}
	take, err := novelRow(ctx, q, "takes", takeID, p.WorkspaceID, project, branch, lock)
	if err != nil {
		return out, err
	}
	asset, err := novelRow(ctx, q, "assets", assetID, p.WorkspaceID, "", "", lock)
	if err != nil {
		return out, err
	}
	if domain.String(child, "type") != "prop" || domain.String(take, "entity_id") != entity || domain.String(take, "asset_id") != assetID || domain.String(take, "status") == "rejected" {
		return out, novelSourceError()
	}
	if domain.String(asset, "project_id") == project {
		out.Asset = asset
		return out, nil
	}
	grants, e := rows(ctx, q, `SELECT to_jsonb(g) FROM project_asset_references g WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND entity_id=$4 AND take_id=$5 AND asset_id=$6`+novelLock(lock), p.WorkspaceID, project, branch, entity, takeID, assetID)
	if e != nil {
		return out, novelQueryError(e)
	}
	if len(grants) != 1 {
		return out, novelSourceError()
	}
	g := grants[0]
	link, e := novelRow(ctx, q, "novel_episode_links", domain.String(g, "link_id"), p.WorkspaceID, project, branch, lock)
	if e != nil {
		return out, e
	}
	if link["active"] != true || domain.Number(link, "revision") != domain.Number(g, "link_revision") || domain.String(link, "parent_project_id") != domain.String(g, "source_project_id") || domain.String(link, "parent_branch_id") != domain.String(g, "source_branch_id") || domain.String(link, "parent_script_id") != domain.String(g, "source_script_id") {
		return out, novelSourceError()
	}
	if err = novelCurrentLink(ctx, q, p.WorkspaceID, link, lock); err != nil {
		return out, err
	}
	if err = novelProject(ctx, q, p.WorkspaceID, project, branch, lock); err != nil {
		return out, err
	}
	if err = novelProject(ctx, q, p.WorkspaceID, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), lock); err != nil {
		return out, err
	}
	source, e := novelRow(ctx, q, "creative_entities", domain.String(g, "source_entity_id"), p.WorkspaceID, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), lock)
	if e != nil {
		return out, e
	}
	st, e := novelRow(ctx, q, "takes", domain.String(g, "source_take_id"), p.WorkspaceID, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), lock)
	if e != nil {
		return out, e
	}
	if domain.String(source, "type") != "prop" || domain.Number(source, "revision") != domain.Number(g, "source_entity_revision") || domain.String(st, "entity_id") != domain.String(source, "id") || domain.String(st, "asset_id") != assetID || domain.Number(st, "revision") != domain.Number(g, "source_take_revision") || domain.String(st, "status") != domain.String(g, "source_take_status") || domain.String(st, "status") == "rejected" || domain.String(asset, "project_id") != domain.String(g, "source_project_id") || domain.String(asset, "sha256") != domain.String(g, "sha256") || !in(domain.String(asset, "mime_type"), "image/png", "image/jpeg") || strings.TrimSpace(domain.String(asset, "storage_key")) == "" {
		return out, novelSourceError()
	}
	_, pins, semantic, e := novelParentBasis(ctx, q, p.WorkspaceID, link, source, lock)
	if e != nil {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(pins), marshalJSON(g["basis_revisions"])) {
		return out, novelSourceError()
	}
	origin := &PropAssetOrigin{LinkID: domain.String(link, "id"), LinkRevision: int64(domain.Number(link, "revision")), SourceProjectID: domain.String(g, "source_project_id"), SourceBranchID: domain.String(g, "source_branch_id"), SourceScriptID: domain.String(g, "source_script_id"), SourceEntityID: domain.String(source, "id"), SourceEntityRevision: int64(domain.Number(source, "revision")), SourceTakeID: domain.String(st, "id"), SourceTakeRevision: int64(domain.Number(st, "revision")), SourceTakeStatus: domain.String(st, "status"), AssetID: assetID, SHA256: domain.String(asset, "sha256"), CommandID: domain.String(g, "command_id"), BasisRevisions: pins}
	digest := domain.RenderDigest(domain.Row{"origin": origin, "source": semantic})
	if digest != domain.String(g, "source_digest") {
		return out, novelSourceError()
	}
	out.Asset, out.Origin, out.SourceDigest = asset, origin, digest
	return out, nil
}
