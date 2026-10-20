package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Parent, project and exact group source are locked by the group action. This
// binds only method metadata, never creates an empty/fake audio object.
func BindStoryMethodSilentTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, parent, group, message string, v domain.StoryMethodSilentEditV1) (string, error) {
	if e := v.Context.Validate(); e != nil {
		return "", e
	}
	brief, e := ReadStoryOutlineBriefTx(ctx, tx, p, project, branch)
	if e != nil {
		return "", e
	}
	if brief.BriefID != v.BriefID || brief.Revision != v.BriefRevision || BriefInputDigest(brief) != v.BriefDigest || !brief.Ready {
		return "", storyActionConflict("请先核对当前简报再明确无旁白路线")
	}
	var item string
	var ready bool
	e = tx.QueryRow(ctx, `SELECT t.id::text,(i.input->>'sound'='silent' AND t.state='waiting_input' AND g.stage_key='sound-edit' AND NOT EXISTS(SELECT 1 FROM story_method_groups before WHERE before.invocation_id=i.invocation_id AND before.ordinal<g.ordinal AND (before.state<>'accepted' OR before.accepted_result_id IS NULL)) AND NOT EXISTS(SELECT 1 FROM story_method_operations o WHERE o.invocation_id=i.invocation_id AND o.state IN('prepared','running','unknown')) AND NOT EXISTS(SELECT 1 FROM story_method_edit_contexts c WHERE c.invocation_id=i.invocation_id)) FROM story_method_invocations i JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id WHERE i.invocation_id=$1 AND g.id=$2`, parent, group).Scan(&item, &ready)
	if e != nil {
		return "", e
	}
	if !ready {
		return "", storyActionConflict("当前阶段不能新建无旁白剪辑位置")
	}
	pr, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return "", e
	}
	br, e := branchRow(ctx, tx, project, branch)
	if e != nil {
		return "", e
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, project: branchContext(pr, br), c: domain.Command{ProjectID: project, BranchID: branch, ExpectedRevisions: map[string]int64{}}, film: newFilmExecution("story-silent-context")}
	if e = storyEditContextReads(x, v.Context, true); e != nil {
		return "", e
	}
	_, e = tx.Exec(ctx, `INSERT INTO story_method_edit_contexts(invocation_id,item_id,action_id,audio_entity_id,selection) VALUES($1,$2,$3,NULL,$4)`, parent, item, message, marshalJSON(v.Context))
	return item, e
}
