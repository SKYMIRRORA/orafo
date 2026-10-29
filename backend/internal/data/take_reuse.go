package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// A reuse creates a new candidate around an existing original. It never copies
// the source's execution, adoption or visual-review authority.
type takeReusePayload struct {
	ID             string `json:"id"`
	EntityID       string `json:"entityId"`
	SourceEntityID string `json:"sourceEntityId"`
	SourceTakeID   string `json:"sourceTakeId"`
	AssetID        string `json:"assetId"`
	SHA256         string `json:"sha256"`
	Label          string `json:"label,omitempty"`
}

func decodeTakeReusePayload(raw json.RawMessage) (takeReusePayload, error) {
	var in takeReusePayload
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		return in, domain.E("invalid_argument", "素材复用需要完整且明确的来源与目标")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return in, domain.E("invalid_argument", "素材复用只能提供一个完整对象")
	}
	for _, id := range []string{in.ID, in.EntityID, in.SourceEntityID, in.SourceTakeID, in.AssetID} {
		if !domain.ValidProjectRecipeID(id) {
			return in, domain.E("invalid_argument", "素材复用身份必须是规范 UUID")
		}
	}
	if !domain.ValidSHA256(in.SHA256) || utf8.RuneCountInString(in.Label) > 300 {
		return in, domain.E("invalid_argument", "素材复用需要原件 SHA256，标签最多300字")
	}
	return in, nil
}

func canonicalTakeReusePayload(raw json.RawMessage) (json.RawMessage, error) {
	in, err := decodeTakeReusePayload(raw)
	if err != nil {
		return nil, err
	}
	return json.Marshal(in)
}

func propReceiptEntity(c domain.Command) string {
	if c.Type != "entity.create" && c.Type != "entity.update" {
		return ""
	}
	var in domain.Row
	if json.Unmarshal(c.Payload, &in) != nil || !domain.ValidProjectRecipeID(domain.String(in, "id")) || c.Type == "entity.create" && domain.String(in, "type") != "prop" {
		return ""
	}
	return domain.String(in, "id")
}

// Called only in the write transaction after the project/member/command locks.
// An update's caller-controlled payload cannot declare its target to be a prop.
func propReceiptEligible(ctx context.Context, q querier, c domain.Command) (bool, error) {
	id := propReceiptEntity(c)
	if id == "" {
		return false, nil
	}
	if c.Type == "entity.create" {
		return true, nil
	}
	var kind string
	err := q.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR UPDATE`, id, c.WorkspaceID, c.ProjectID, c.BranchID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return historicalPropReceiptIdentity(ctx, q, c, id)
	}
	return kind == "prop", err
}

// An in-flight update may arrive after another command deleted its prop. Only
// immutable prop changes corroborated by their original event keep its refusal recoverable;
// an arbitrary missing entity ID never gains this receipt scope.
func historicalPropReceiptIdentity(ctx context.Context, q querier, current domain.Command, entityID string) (bool, error) {
	var raw, changes []byte
	var canonical *string
	var hash, kind, commandID string
	err := q.QueryRow(ctx, `SELECT id::text,type,command_request_json,request_hash,result,changes FROM commands WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND EXISTS(SELECT 1 FROM jsonb_array_elements(changes) ch WHERE ch->>'resourceType'='entity' AND ch->>'resourceId'=$4 AND (ch#>>'{after,type}'='prop' OR ch#>>'{before,type}'='prop')) ORDER BY created_at DESC,id DESC LIMIT 1`, current.WorkspaceID, current.ProjectID, current.BranchID, entityID).Scan(&commandID, &kind, &canonical, &hash, &raw, &changes)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var result domain.Result
	var recorded []domain.Change
	if canonical != nil {
		var original domain.Command
		if Hash(*canonical) != hash || json.Unmarshal([]byte(*canonical), &original) != nil || original.Validate() != nil || original.CommandID != commandID || original.Type != kind || original.WorkspaceID != current.WorkspaceID || original.ProjectID != current.ProjectID || original.BranchID != current.BranchID {
			return false, completeCommandUnavailable()
		}
	}
	if json.Unmarshal(raw, &result) != nil || json.Unmarshal(changes, &recorded) != nil || result.CommandID != commandID || result.BranchID != current.BranchID || result.EventID < 1 || result.Replayed || !sameFilmChanges(result.Changes, recorded) {
		return false, completeCommandUnavailable()
	}
	var eventKind, eventCommand string
	var eventRaw []byte
	if err := q.QueryRow(ctx, `SELECT type,command_id::text,payload FROM domain_events WHERE seq=$1 AND workspace_id=$2 AND project_id=$3`, result.EventID, current.WorkspaceID, current.ProjectID).Scan(&eventKind, &eventCommand, &eventRaw); err != nil {
		return false, completeCommandUnavailable()
	}
	var event struct {
		CommandID string          `json:"commandId"`
		BranchID  string          `json:"branchId"`
		Changes   []domain.Change `json:"changes"`
	}
	if json.Unmarshal(eventRaw, &event) != nil || eventKind != kind || eventCommand != commandID || event.CommandID != commandID || event.BranchID != current.BranchID || !sameFilmChanges(event.Changes, recorded) {
		return false, completeCommandUnavailable()
	}
	proven := false
	for _, change := range recorded {
		if change.ResourceType != "entity" || change.ResourceID != entityID {
			continue
		}
		row := change.After
		if row == nil {
			row = change.Before
		}
		if domain.String(row, "id") != entityID || domain.String(row, "type") != "prop" || domain.String(row, "workspace_id") != current.WorkspaceID || domain.String(row, "project_id") != current.ProjectID || domain.String(row, "branch_id") != current.BranchID {
			return false, completeCommandUnavailable()
		}
		proven = true
	}
	if !proven {
		return false, completeCommandUnavailable()
	}
	return true, nil
}

func (x *commandTx) propReceiptSources() error {
	target := propReceiptEntity(x.c)
	if x.c.Type == "entity.create" {
		if expected, ok := x.c.ExpectedRevisions[target]; ok && expected != 0 {
			return domain.E("revision_conflict", "新道具身份必须尚未存在")
		}
		var exists bool
		if err := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, target).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return domain.E("revision_conflict", "道具身份已存在，请查询原命令，不会覆盖")
		}
	}
	for _, id := range x.c.Scope.EntityIDs {
		if id == target && x.c.Type == "entity.create" {
			continue
		}
		if _, err := x.load("entity", id, true); err != nil {
			return err
		}
	}
	if err := x.scoped(target); err != nil {
		return err
	}
	return x.propCanonSources()
}

// Historical eligibility is proven by the original committed change, never by
// a current entity that may have changed or been deleted since the command.
func validPropReceiptResult(c domain.Command, result domain.Result) bool {
	id := propReceiptEntity(c)
	if id == "" {
		return false
	}
	found := false
	for _, change := range result.Changes {
		if change.ResourceType != "entity" {
			continue
		}
		if found || change.ResourceID != id || change.After == nil || domain.String(change.After, "id") != id || domain.String(change.After, "type") != "prop" || domain.String(change.After, "workspace_id") != c.WorkspaceID || domain.String(change.After, "project_id") != c.ProjectID || domain.String(change.After, "branch_id") != c.BranchID {
			return false
		}
		if c.Type == "entity.create" && change.Before != nil || c.Type == "entity.update" && (change.Before == nil || domain.String(change.Before, "type") != "prop" || domain.String(change.Before, "id") != id) {
			return false
		}
		found = true
	}
	return found
}

func (x *commandTx) reuseTake() error {
	in, err := decodeTakeReusePayload(x.c.Payload)
	if err != nil {
		return err
	}
	for _, id := range []string{in.SourceEntityID, in.EntityID} {
		if err = x.scoped(id); err != nil {
			return err
		}
	}
	if expected, present := x.c.ExpectedRevisions[in.ID]; present && expected != 0 {
		return domain.E("revision_conflict", "复用候选身份必须尚未存在")
	}
	// The enclosing command already owns the project lock and current member
	// authority. These loads pin same-project/branch rows and require all CAS bases.
	source, err := x.load("entity", in.SourceEntityID, true)
	if err != nil {
		return err
	}
	target := source
	if in.EntityID != in.SourceEntityID {
		target, err = x.load("entity", in.EntityID, true)
		if err != nil {
			return err
		}
	}
	if kind := domain.String(target, "type"); kind != "prop" && kind != "product" {
		return domain.E("scope_mismatch", "素材复用的目标必须是当前方案的真实道具或商品")
	}
	take, err := x.load("take", in.SourceTakeID, true)
	if err != nil {
		return err
	}
	if domain.String(take, "entity_id") != in.SourceEntityID || domain.String(take, "asset_id") != in.AssetID || domain.String(take, "status") == "rejected" {
		return domain.E("scope_mismatch", "原候选、来源对象或原件已不匹配，未复用素材")
	}
	asset, err := x.load("asset", in.AssetID, false)
	if err != nil {
		return err
	}
	mime := domain.String(asset, "mime_type")
	if domain.String(asset, "workspace_id") != x.p.WorkspaceID || domain.String(asset, "project_id") != x.c.ProjectID || domain.String(source, "workspace_id") != x.p.WorkspaceID || domain.String(target, "workspace_id") != x.p.WorkspaceID || domain.String(take, "workspace_id") != x.p.WorkspaceID || domain.String(asset, "sha256") != in.SHA256 || mime != "image/png" && mime != "image/jpeg" || strings.TrimSpace(domain.String(asset, "storage_key")) == "" {
		return domain.E("scope_mismatch", "只能复用当前项目中 SHA 相符的 PNG/JPEG 原件")
	}
	var exists bool
	if err = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM takes WHERE id=$1)`, in.ID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return domain.E("revision_conflict", "复用候选身份已存在，请查询原命令，不会覆盖")
	}
	label := in.Label
	if label == "" {
		label = "复用原件"
	}
	proof := domain.Row{"origin": "existing_asset_reuse", "sourceEntityId": in.SourceEntityID, "sourceTakeId": in.SourceTakeID, "sourceAssetId": in.AssetID, "sourceSha256": in.SHA256, "sourceEntityRevision": domain.Number(source, "revision"), "sourceTakeRevision": domain.Number(take, "revision"), "commandId": x.c.CommandID}
	if err = x.insert("take", domain.Row{"id": in.ID, "entity_id": in.EntityID, "asset_id": in.AssetID, "label": label, "status": "candidate", "selected": false, "provenance": proof}); err != nil {
		return err
	}
	return x.update("entity", target, domain.Row{"updated_at": Now()})
}
