package data

// This is a read-only proof reader, not another command receipt or an admission.
// Asset imports predate complete canonical receipts; their original mutation and
// event can prove registration, but never a replayable execution request.
import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type RunTraceProofQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type RunTraceCommandProof struct {
	CommandID     string
	Kind          string
	CorrelationID string
	Payload       domain.Row
	Result        domain.Result
	UndoneBy      *string
}

// Only these two original commands are relevant to trace metadata. Callers must
// independently prove that an import belongs to the selected Run's actual sink.
func ReadRunTraceCommandProof(ctx context.Context, q RunTraceProofQuerier, p Principal, project, branch, id, kind string) (RunTraceCommandProof, bool, error) {
	var out RunTraceCommandProof
	if kind != "asset.import" && kind != "take.select" {
		return out, false, nil
	}
	var payload, result, changes []byte
	var canonical *string
	var hash string
	err := q.QueryRow(ctx, `SELECT id::text,type,correlation_id,payload,result,changes,undone_by::text,command_request_json,request_hash FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6`, id, p.WorkspaceID, project, branch, p.UserID, kind).Scan(&out.CommandID, &out.Kind, &out.CorrelationID, &payload, &result, &changes, &out.UndoneBy, &canonical, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	var cc []domain.Change
	if json.Unmarshal(payload, &out.Payload) != nil || json.Unmarshal(result, &out.Result) != nil || json.Unmarshal(changes, &cc) != nil || out.Result.CommandID != id || out.Result.BranchID != branch || out.Result.EventID < 1 || !sameFilmChanges(cc, out.Result.Changes) {
		return out, false, nil
	}
	if kind == "take.select" {
		var c domain.Command
		if canonical == nil || Hash(*canonical) != hash || json.Unmarshal([]byte(*canonical), &c) != nil || c.Validate() != nil || c.Type != kind || c.CommandID != id || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || c.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) || c.CorrelationID != out.CorrelationID || len(c.EditLeases) != 0 || !sameTextRevisionJSON(c.Payload, payload) {
			return out, false, nil
		}
	}
	for _, change := range cc {
		if !domain.ValidID(change.ResourceID) || change.Before == nil && change.After == nil {
			return out, false, nil
		}
		for _, row := range []domain.Row{change.Before, change.After} {
			if row == nil {
				continue
			}
			if domain.String(row, "id") != change.ResourceID || domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "project_id") != project || domain.String(row, "branch_id") != "" && domain.String(row, "branch_id") != branch {
				return out, false, nil
			}
		}
		if change.After != nil && out.Result.Revisions[change.ResourceID] != int64(domain.Number(change.After, "revision")) {
			return out, false, nil
		}
	}
	var eventType, eventCommand string
	var event []byte
	err = q.QueryRow(ctx, `SELECT type,command_id::text,payload FROM domain_events WHERE seq=$1 AND workspace_id=$2 AND project_id=$3`, out.Result.EventID, p.WorkspaceID, project).Scan(&eventType, &eventCommand, &event)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	var ev struct {
		CommandID          string          `json:"commandId"`
		BranchID           string          `json:"branchId"`
		ProjectRevision    int64           `json:"projectRevision"`
		BranchHeadRevision int64           `json:"branchHeadRevision"`
		Changes            []domain.Change `json:"changes"`
	}
	if json.Unmarshal(event, &ev) != nil || eventType != kind || eventCommand != id || ev.CommandID != id || ev.BranchID != branch || ev.ProjectRevision != out.Result.ProjectRevision || ev.BranchHeadRevision != out.Result.BranchHeadRevision || !sameFilmChanges(ev.Changes, cc) {
		return out, false, nil
	}
	return out, true, nil
}
