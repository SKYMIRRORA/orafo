package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only the ordinary product source editor opts into this complete journal.
// Scope is part of the canonical original request, not a current-head guess.
func productDetailReceiptEntity(c domain.Command) string {
	if (c.Type != "entityDetails.save" && c.Type != "entityDetails.confirm") || len(c.Scope.EntityIDs) != 1 || !domain.ValidProjectRecipeID(c.Scope.EntityIDs[0]) {
		return ""
	}
	var v domain.Row
	if json.Unmarshal(c.Payload, &v) != nil || !domain.ValidProjectRecipeID(domain.String(v, "id")) {
		return ""
	}
	entity := c.Scope.EntityIDs[0]
	if c.Type == "entityDetails.save" && domain.String(v, "entityId") != entity {
		return ""
	}
	if c.Type == "entityDetails.confirm" && !domain.ValidProjectRecipeID(domain.String(v, "versionId")) {
		return ""
	}
	return entity
}

func productDetailReceiptEligible(ctx context.Context, q querier, c domain.Command) (bool, error) {
	entity := productDetailReceiptEntity(c)
	if entity == "" {
		return false, nil
	}
	var typ string
	err := q.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, entity, c.WorkspaceID, c.ProjectID, c.BranchID).Scan(&typ)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil || typ != "product" {
		return false, err
	}
	if c.Type == "entityDetails.confirm" {
		var v domain.Row
		_ = json.Unmarshal(c.Payload, &v)
		var owner string
		err = q.QueryRow(ctx, `SELECT entity_id::text FROM entity_detail_documents WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, domain.String(v, "id"), c.WorkspaceID, c.ProjectID, c.BranchID).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil && owner == entity, err
	}
	return true, nil
}

func productReceiptEntity(c domain.Command) string {
	if id := productCreateReceiptEntity(c); id != "" {
		return id
	}
	return productDetailReceiptEntity(c)
}

func validProductScopedReceiptResult(c domain.Command, r domain.Result, entity string) bool {
	if c.Type == "entity.create" {
		return validProductCreateResult(c, r, entity)
	}
	if productDetailReceiptEntity(c) != entity {
		return false
	}
	var v domain.Row
	if json.Unmarshal(c.Payload, &v) != nil {
		return false
	}
	doc := domain.String(v, "id")
	var documents, versions, decisions int
	var finalDocument domain.Row
	var savedVersion string
	for _, change := range r.Changes {
		a := change.After
		if a == nil || domain.String(a, "id") != change.ResourceID || domain.String(a, "entity_id") != entity || domain.String(a, "workspace_id") != c.WorkspaceID || domain.String(a, "project_id") != c.ProjectID || domain.String(a, "branch_id") != c.BranchID {
			return false
		}
		switch change.ResourceType {
		case "entityDetailDocument":
			if change.ResourceID != doc {
				return false
			}
			documents++
			finalDocument = a
			if c.Type == "entityDetails.save" && domain.String(a, "kind") != domain.String(v, "kind") {
				return false
			}
			if c.Type == "entityDetails.confirm" && domain.String(a, "confirmed_version_id") != domain.String(v, "versionId") {
				return false
			}
		case "entityDetailVersion":
			if c.Type != "entityDetails.save" || change.Before != nil || domain.String(a, "document_id") != doc || domain.String(a, "kind") != domain.String(v, "kind") || !sameTextRevisionJSON(marshalJSON(a["body"]), marshalJSON(v["body"])) {
				return false
			}
			versions++
			savedVersion = change.ResourceID
			if domain.String(a, "actor_id") != c.Actor.ID {
				return false
			}
		case "entityDetailDecision":
			if c.Type != "entityDetails.confirm" || change.Before != nil || domain.String(a, "document_id") != doc || domain.String(a, "version_id") != domain.String(v, "versionId") || domain.String(a, "action") != "confirmed" || domain.String(a, "actor_id") != c.Actor.ID {
				return false
			}
			if domain.String(a, "reason") != strings.TrimSpace(domain.String(v, "reason")) {
				return false
			}
			decisions++
		default:
			return false
		}
	}
	if c.Type == "entityDetails.save" && domain.String(finalDocument, "draft_version_id") != savedVersion {
		return false
	}
	return (documents == 1 || c.Type == "entityDetails.save" && documents == 2) && ((c.Type == "entityDetails.save" && versions == 1 && decisions == 0) || (c.Type == "entityDetails.confirm" && versions == 0 && decisions == 1))
}

// A dedicated same-actor path cannot turn other entity-details into product
// history. The original canonical request/result/event survive later edits.
func (s *Store) ProductDetailCommandReceipt(ctx context.Context, p Principal, project, branch, entity, id string) (domain.CommandReceiptV1, error) {
	if !domain.ValidProjectRecipeID(entity) {
		return domain.CommandReceiptV1{}, domain.E("invalid_argument", "需要规范的原商品身份")
	}
	out, err := s.commandReceipt(ctx, p, project, branch, id, entity)
	if err == nil && out.Request != nil && productDetailReceiptEntity(*out.Request) != entity {
		return domain.CommandReceiptV1{}, domain.E("idempotency_conflict", "原命令不属于商品资料入口")
	}
	return out, err
}
