package data

import (
	"context"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type StoryStateContext struct {
	ProjectID  string                      `json:"projectId"`
	BranchID   string                      `json:"branchId"`
	ScriptID   string                      `json:"scriptId"`
	EntityID   string                      `json:"entityId"`
	Revision   int64                       `json:"revision"`
	Document   domain.ScriptDocument       `json:"document"`
	Projection domain.StoryStateProjection `json:"projection"`
	Characters []domain.Row                `json:"characters"`
}

func (s *Store) StoryState(ctx context.Context, p Principal, project, branch, script string) (StoryStateContext, error) {
	out := StoryStateContext{}
	if !domain.ValidID(project) || !domain.ValidID(branch) || !domain.ValidID(script) {
		return out, domain.E("invalid_argument", "故事状态的工程、分支和剧本身份无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return out, e
	}
	r, e := one(ctx, tx, "script_documents", script, project, false)
	if e != nil {
		return out, e
	}
	if domain.String(r, "branch_id") != branch {
		return out, domain.E("not_found", "此分支没有这份结构化剧本")
	}
	d, e := decodeScript(r)
	if e != nil {
		return out, e
	}
	if e = domain.ValidateScript(d); e != nil {
		return out, e
	}
	characters, e := rows(ctx, tx, `SELECT jsonb_build_object('id',id,'title',title) FROM creative_entities WHERE project_id=$1 AND branch_id=$2 AND type='character' ORDER BY id`, project, branch)
	if e != nil {
		return out, e
	}
	characterIDs := map[string]bool{}
	for _, c := range characters {
		characterIDs[domain.String(c, "id")] = true
	}
	out = StoryStateContext{ProjectID: project, BranchID: branch, ScriptID: script, EntityID: domain.String(r, "entity_id"), Revision: int64(domain.Number(r, "revision")), Document: d, Projection: domain.ProjectStoryState(d, script, branch, characterIDs), Characters: characters}
	if e = tx.Commit(ctx); e != nil {
		return StoryStateContext{}, e
	}
	// Same current membership check as historical-script reads; no cached result
	// may be returned after a completed revocation.
	if e = s.CheckProject(ctx, p, project); e != nil {
		return StoryStateContext{}, e
	}
	return out, nil
}

func (x *commandTx) saveStoryState() error {
	r, e := payload(x.c, "id", "state")
	if e != nil {
		return e
	}
	row, d, e := x.scriptRow(domain.String(r, "id"))
	if e != nil {
		return e
	}
	var next domain.StoryState
	if e = strictValue(r["state"], &next); e != nil {
		return e
	}
	if e = domain.ValidateStoryStateChange(&next, d.StoryState, d, domain.String(row, "id"), x.c.BranchID, int64(domain.Number(row, "revision"))); e != nil {
		return e
	}
	for _, k := range next.Knowledge {
		if k.SubjectKind != "character" {
			continue
		}
		retained := false
		if d.StoryState != nil {
			for _, old := range d.StoryState.Knowledge {
				if old.ID == k.ID && old.SubjectKind == k.SubjectKind && old.SubjectID == k.SubjectID {
					retained = true
				}
			}
		}
		if retained {
			continue
		}
		subject, err := x.load("entity", k.SubjectID, false)
		if err != nil {
			return err
		}
		if subject["type"] != "character" {
			return domain.E("story_state_invalid", "人物认知必须引用当前分支的真实人物")
		}
	}
	if reflect.DeepEqual(d.StoryState, &next) {
		return domain.E("no_change", "故事状态没有未保存修改")
	}
	d.StoryState = &next
	return x.saveScriptRow(row, d)
}
