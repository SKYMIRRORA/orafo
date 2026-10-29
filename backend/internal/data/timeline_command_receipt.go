package data

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only existing ordinary editing commands opt into complete recovery. A lease is
// an authentication/fencing proof and is omitted from their semantic request.
func isTimelineReceiptCommand(kind string) bool {
	switch kind {
	case "timeline.edit", "clip.upsert", "clip.replaceTake", "clip.audio.fades.set", "caption.upsert", "caption.delete", "track.update":
		return true
	}
	return false
}

func completeUndoTargetKind(ctx context.Context, q querier, c domain.Command) (string, error) {
	if c.Type != "command.undo" {
		return "", nil
	}
	in, err := payload(c, "commandId")
	if err != nil || !domain.ValidID(domain.String(in, "commandId")) {
		return "", nil
	}
	var kind string
	err = q.QueryRow(ctx, `SELECT type FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, domain.String(in, "commandId"), c.WorkspaceID, c.ProjectID, c.BranchID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return kind, err
}
func completeUndoKind(kind string) bool {
	return kind == "take.select" || kind == "take.clear" || kind == domain.GraphicClipApplyCommandV1 || isTimelineReceiptCommand(kind)
}
func timelineReceiptFamily(ctx context.Context, q querier, c domain.Command) (bool, error) {
	if isTimelineReceiptCommand(c.Type) {
		return true, nil
	}
	kind, err := completeUndoTargetKind(ctx, q, c)
	return isTimelineReceiptCommand(kind), err
}

// This checks the immutable admitted mutation proof, without consulting current
// clips or captions, which may have legitimately changed or been deleted.
func validTimelineReceiptChanges(c domain.Command, result domain.Result) bool {
	var input domain.Row
	if json.Unmarshal(c.Payload, &input) != nil {
		return false
	}
	primary := false
	replacement := false
	for _, change := range result.Changes {
		allowed := change.ResourceType == "caption"
		switch c.Type {
		case "timeline.edit", "clip.upsert", "clip.audio.fades.set":
			allowed = allowed || change.ResourceType == "clip"
		case "clip.replaceTake":
			allowed = allowed || change.ResourceType == "clip" || change.ResourceType == "clipReplacement"
		case "track.update":
			allowed = allowed || change.ResourceType == "track"
		case "command.undo":
			allowed = allowed || change.ResourceType == "clip" || change.ResourceType == "track" || change.ResourceType == "clipReplacement"
		}
		if !allowed || !domain.ValidID(change.ResourceID) {
			return false
		}
		for _, row := range []domain.Row{change.Before, change.After} {
			if row != nil && (domain.String(row, "id") != change.ResourceID || domain.String(row, "workspace_id") != c.WorkspaceID || domain.String(row, "project_id") != c.ProjectID || domain.String(row, "branch_id") != c.BranchID || domain.Number(row, "revision") < 1) {
				return false
			}
		}
		switch c.Type {
		case "timeline.edit":
			primary = primary || change.ResourceType == "clip"
		case "clip.upsert":
			primary = primary || change.ResourceType == "clip" && change.After != nil && (domain.String(input, "id") == "" || change.ResourceID == domain.String(input, "id")) && domain.String(change.After, "entity_id") == domain.String(input, "entityId")
		case "clip.replaceTake":
			primary = primary || change.ResourceType == "clip" && change.ResourceID == domain.String(input, "usageId") && change.Before != nil && change.After != nil && domain.String(change.Before, "take_id") == domain.String(input, "oldTakeId") && domain.String(change.After, "take_id") == domain.String(input, "newTakeId")
			replacement = replacement || change.ResourceType == "clipReplacement" && change.Before == nil && change.After != nil && domain.String(change.After, "clip_id") == domain.String(input, "usageId") && domain.String(change.After, "command_id") == c.CommandID
		case "clip.audio.fades.set":
			primary = primary || change.ResourceType == "clip" && change.ResourceID == domain.String(input, "usageId") && change.Before != nil && change.After != nil && len(change.Fields) == 1 && change.Fields[0] == "audio_fades"
		case "caption.upsert":
			primary = primary || change.ResourceType == "caption" && change.After != nil && (domain.String(input, "id") == "" || change.ResourceID == domain.String(input, "id"))
		case "caption.delete":
			primary = primary || change.ResourceType == "caption" && change.ResourceID == domain.String(input, "id") && change.Before != nil && change.After == nil
		case "track.update":
			primary = primary || change.ResourceType == "track" && change.ResourceID == domain.String(input, "id") && change.Before != nil && change.After != nil
		case "command.undo":
			primary = true
		}
	}
	return primary && (c.Type != "clip.replaceTake" || replacement)
}
