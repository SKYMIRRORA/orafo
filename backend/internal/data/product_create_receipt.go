package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
)

// Only an explicit product ID can be recovered by the product setup entry.
// Missing/generated IDs and all other entity types keep their old behavior.
func productCreateReceiptEntity(c domain.Command) string {
	if c.Type != "entity.create" {
		return ""
	}
	var p domain.Row
	if json.Unmarshal(c.Payload, &p) != nil || domain.String(p, "type") != "product" {
		return ""
	}
	id := domain.String(p, "id")
	if !domain.ValidProjectRecipeID(id) {
		return ""
	}
	return id
}

func completeReceiptKind(c domain.Command, productEntity string) bool {
	if productEntity != "" {
		return productReceiptEntity(c) == productEntity
	}
	return isTimelineReceiptCommand(c.Type) || isReferenceReceiptCommand(c.Type) || c.Type == domain.GraphicClipApplyCommandV1 || c.Type == domain.LongVideoCommand || c.Type == domain.ComicCommand || c.Type == domain.InterviewProgramCommandV1 || c.Type == "take.select" || c.Type == "take.clear" || c.Type == "take.reuse" || isNovelEpisodeCommand(c.Type) || c.Type == "command.undo"
}

// Reads the immutable original result, never the current product projection.
// Current project visibility is still checked before and after the read.
func (s *Store) ProductCreateCommandReceipt(ctx context.Context, p Principal, project, branch, entity, id string) (domain.CommandReceiptV1, error) {
	if !domain.ValidProjectRecipeID(entity) {
		return domain.CommandReceiptV1{}, domain.E("invalid_argument", "需要规范的原商品身份")
	}
	out, err := s.commandReceipt(ctx, p, project, branch, id, entity)
	if err == nil && out.Request != nil && productCreateReceiptEntity(*out.Request) != entity {
		return domain.CommandReceiptV1{}, domain.E("idempotency_conflict", "原命令不属于商品创建入口")
	}
	return out, err
}

func validProductCreateResult(c domain.Command, result domain.Result, entity string) bool {
	if productCreateReceiptEntity(c) != entity || len(result.Changes) != 2 {
		return false
	}
	var payload domain.Row
	if json.Unmarshal(c.Payload, &payload) != nil {
		return false
	}
	seenEntity, seenItem := false, false
	for _, change := range result.Changes {
		a := change.After
		if change.Before != nil || a == nil || domain.String(a, "id") != change.ResourceID || domain.String(a, "workspace_id") != c.WorkspaceID || domain.String(a, "project_id") != c.ProjectID || domain.String(a, "branch_id") != c.BranchID || domain.Number(a, "revision") != 1 {
			return false
		}
		switch change.ResourceType {
		case "entity":
			if seenEntity || change.ResourceID != entity || domain.String(a, "type") != "product" || domain.String(a, "title") != domain.String(payload, "title") {
				return false
			}
			for _, k := range []string{"content", "properties"} {
				if v, ok := payload[k]; ok && !sameTextRevisionJSON(marshalJSON(a[k]), marshalJSON(v)) {
					return false
				}
			}
			seenEntity = true
		case "boardItem":
			if seenItem || change.ResourceID == entity || domain.String(a, "entity_id") != entity || !domain.ValidID(domain.String(a, "board_id")) || domain.Number(a, "x") != domain.Number(payload, "x") || domain.Number(a, "y") != domain.Number(payload, "y") {
				return false
			}
			seenItem = true
		default:
			return false
		}
	}
	return seenEntity && seenItem
}
