package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func (r *Repository) ConfigureStoryOutlineStore() {
	r.LoadStoryOutlineBrief = func(ctx context.Context, tx pgx.Tx, scope Scope) (domain.BriefInputSnapshot, error) {
		return data.ReadStoryOutlineBriefTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID)
	}
}

type StoryOutlineContext struct {
	Kind           string                      `json:"kind"`
	SchemaVersion  int                         `json:"schemaVersion"`
	Scope          domain.TextRevisionIdentity `json:"scope"`
	Brief          domain.BriefInputSnapshot   `json:"brief"`
	BriefDigest    string                      `json:"briefDigest"`
	ReadReferences []string                    `json:"readReferences"`
}

func (r *Repository) StoryOutlineContext(ctx context.Context, scope Scope) (StoryOutlineContext, error) {
	if r.LoadStoryOutlineBrief == nil {
		return StoryOutlineContext{}, &RuntimeError{"STORY_OUTLINE_UNAVAILABLE", "起稿简报读取未配置"}
	}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return StoryOutlineContext{}, err
	}
	defer tx.Rollback(ctx)
	if err = readStoryOutlineAuthority(ctx, tx, scope, false); err != nil {
		return StoryOutlineContext{}, err
	}
	brief, err := r.LoadStoryOutlineBrief(ctx, tx, scope)
	if err != nil {
		return StoryOutlineContext{}, err
	}
	if !brief.Ready || len(brief.References) != 0 || brief.BranchID != scope.BranchID {
		return StoryOutlineContext{}, &RuntimeError{"STORY_OUTLINE_SOURCE_CONFLICT", "本批仅支持当前简报自身文本"}
	}
	out := StoryOutlineContext{Kind: "harness-story-outline-context", SchemaVersion: 1, Scope: storyOutlineIdentity(scope), Brief: brief, BriefDigest: data.BriefInputDigest(brief), ReadReferences: []string{}}
	return out, tx.Commit(ctx)
}

func storyProposalMatchesRun(p StoryOutlineProposal, run Run) error {
	if err := validateStoryOutlineRun(run); err != nil {
		return err
	}
	if p.Scope != storyOutlineIdentity(run.Scope) || p.PlanRevision != run.PlanRevision || !reflect.DeepEqual(p.Input, run.StoryOutlineSelection.Input) {
		return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "提案与原叙事任务身份不一致"}
	}
	return nil
}

// Called within the same data command transaction. Neither browser content nor
// an out-of-transaction cached proposal grants the command write authority.
func (r *Repository) ResolveStoryOutlineProposal(ctx context.Context, tx pgx.Tx, principal data.Principal, project, branch string, ref data.StoryOutlineProposalRef) (data.StoryOutlineResolvedProposal, error) {
	scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: principal.UserID}
	if !domain.ValidProjectRecipeID(ref.RunID) || !domain.ValidProjectRecipeID(ref.ProposalID) {
		return data.StoryOutlineResolvedProposal{}, pgx.ErrNoRows
	}
	if err := readStoryOutlineAuthority(ctx, tx, scope, false); err != nil {
		return data.StoryOutlineResolvedProposal{}, err
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, ref.RunID))
	if err != nil {
		return data.StoryOutlineResolvedProposal{}, err
	}
	if storyOutlineIdentity(run.Scope) != storyOutlineIdentity(scope) {
		return data.StoryOutlineResolvedProposal{}, pgx.ErrNoRows
	}
	p, err := scanStoryProposal(tx.QueryRow(ctx, `SELECT `+storyProposalColumns+` FROM runtime_story_outline_proposals WHERE id=$1 AND run_id=$2`, ref.ProposalID, ref.RunID))
	if err != nil {
		return data.StoryOutlineResolvedProposal{}, err
	}
	if err = storyProposalMatchesRun(p, run); err != nil {
		return data.StoryOutlineResolvedProposal{}, err
	}
	return data.StoryOutlineResolvedProposal{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID, Input: p.Input, Proposal: p.Proposal}, nil
}

func (r *Repository) StoryOutlineProposals(ctx context.Context, run Run) ([]StoryOutlineProposal, error) {
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = readStoryOutlineAuthority(ctx, tx, run.Scope, false); err != nil {
		return nil, err
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, run.ID))
	if err != nil {
		return nil, err
	}
	if storyOutlineIdentity(current.Scope) != storyOutlineIdentity(run.Scope) {
		return nil, pgx.ErrNoRows
	}
	if err = validateStoryOutlineRun(current); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+storyProposalColumns+` FROM runtime_story_outline_proposals WHERE run_id=$1 ORDER BY created_at,id`, run.ID)
	if err != nil {
		return nil, err
	}
	out := []StoryOutlineProposal{}
	for rows.Next() {
		p, e := scanStoryProposal(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		if e = storyProposalMatchesRun(p, current); e != nil {
			rows.Close()
			return nil, e
		}
		p.AppliedCommands = []StoryOutlineCommandReference{}
		out = append(out, p)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		p := &out[i]
		refs, e := tx.Query(ctx, `SELECT id::text,undone_by::text,created_at FROM commands WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND type='script.outline.apply' AND payload->'request'->'proposal'->>'runId'=$5 AND payload->'request'->'proposal'->>'proposalId'=$6 ORDER BY created_at,id`, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID, run.ID, p.Proposal.ID)
		if e != nil {
			return nil, e
		}
		for refs.Next() {
			var v StoryOutlineCommandReference
			if e = refs.Scan(&v.CommandID, &v.UndoneBy, &v.CreatedAt); e != nil {
				refs.Close()
				return nil, e
			}
			p.AppliedCommands = append(p.AppliedCommands, v)
		}
		refs.Close()
		if e = refs.Err(); e != nil {
			return nil, e
		}
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) StoryOutlineProposal(ctx context.Context, run Run, id string) (StoryOutlineProposal, error) {
	if !domain.ValidProjectRecipeID(id) {
		return StoryOutlineProposal{}, pgx.ErrNoRows
	}
	list, err := r.StoryOutlineProposals(ctx, run)
	if err != nil {
		return StoryOutlineProposal{}, err
	}
	for _, p := range list {
		if p.Proposal.ID == id {
			return p, nil
		}
	}
	return StoryOutlineProposal{}, pgx.ErrNoRows
}
