package data

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// These are server capabilities. Only the immutable run/proposal IDs cross the
// browser boundary; the resolver loads and authorizes the original saved facts.
type StoryOutlineProposalRef = domain.StoryOutlineProposalRef
type StoryOutlineResolvedProposal struct {
	WorkspaceID string
	ProjectID   string
	BranchID    string
	ActorID     string
	Input       domain.StoryOutlineInput
	Proposal    domain.StoryOutlineProposal
}
type StoryOutlineProposalResolver func(context.Context, pgx.Tx, Principal, string, string, StoryOutlineProposalRef) (StoryOutlineResolvedProposal, error)
type storyOutlineResolverKey struct{}

func WithStoryOutlineProposalResolver(ctx context.Context, resolver StoryOutlineProposalResolver) context.Context {
	return context.WithValue(ctx, storyOutlineResolverKey{}, resolver)
}

// ReadStoryOutlineBriefTx deliberately reads no bindings, entities or assets.
// The fixed Brief document is the complete context for this first text-only batch.
// Both Harness admission and command recompile must use this exact projection.
func ReadStoryOutlineBriefTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string) (domain.BriefInputSnapshot, error) {
	var out domain.BriefInputSnapshot
	var allowed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL AND b.id=$4)`, project, p.WorkspaceID, p.UserID, branch).Scan(&allowed); err != nil {
		return out, err
	}
	if !allowed {
		return out, domain.E("not_found", "项目简报不存在或无权访问")
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(b) FROM briefs b WHERE b.project_id=$1 AND b.workspace_id=$2 AND b.branch_id=$3`, project, p.WorkspaceID, branch).Scan(&raw); err != nil {
		return out, err
	}
	row := domain.Row{}
	if err := json.Unmarshal(raw, &row); err != nil {
		return out, err
	}
	doc := briefDocument(row)
	if err := validateBrief(&doc); err != nil {
		return out, err
	}
	text, err := json.Marshal(doc)
	if err != nil {
		return out, err
	}
	out = domain.BriefInputSnapshot{BriefID: domain.String(row, "id"), Revision: int64(domain.Number(row, "revision")), BranchID: branch, Document: doc, References: []domain.Row{}, Revisions: map[string]int64{}, Diagnostics: []domain.BriefDiagnostic{}, Text: string(text), Ready: true}
	out.Revisions[out.BriefID] = out.Revision
	return out, nil
}
