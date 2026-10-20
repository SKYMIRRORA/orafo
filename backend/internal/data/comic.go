package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

type comicPreviewKey struct{}
type comicPreview struct{ Plan domain.ComicPlanV1 }

func (s *Store) PreviewComicCommand(ctx context.Context, p Principal, c domain.Command) (domain.ComicPlanV1, error) {
	if c.Type != domain.ComicCommand {
		return domain.ComicPlanV1{}, domain.E("invalid_argument", "仅预览漫画文档命令")
	}
	state := &comicPreview{}
	ctx = context.WithValue(ctx, comicPreviewKey{}, state)
	ctx = context.WithValue(ctx, leaseInspectionKey{}, &leaseInspection{})
	result, e := s.Execute(ctx, p, c)
	if e != nil {
		return state.Plan, e
	}
	if result.Replayed {
		return state.Plan, domain.E("idempotency_conflict", "此命令已提交，请查询原完整回执")
	}
	return state.Plan, nil
}
func comicChange(ch domain.Change) bool {
	if ch.ResourceType != "entity" {
		return false
	}
	for _, r := range []domain.Row{ch.Before, ch.After} {
		if _, ok, _ := domain.ComicPropertiesFrom(r["properties"]); ok {
			return true
		}
	}
	return false
}
func (x *commandTx) comicRows() ([]domain.Row, []domain.Row, []domain.Row, error) {
	es, e := rows(x.ctx, x.tx, `SELECT to_jsonb(e) FROM creative_entities e WHERE project_id=$1 AND branch_id=$2 ORDER BY id`, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return nil, nil, nil, e
	}
	as, e := rows(x.ctx, x.tx, `SELECT to_jsonb(a) FROM assets a WHERE project_id=$1 ORDER BY id`, x.c.ProjectID)
	if e != nil {
		return nil, nil, nil, e
	}
	ts, e := rows(x.ctx, x.tx, `SELECT to_jsonb(t) FROM takes t WHERE project_id=$1 AND branch_id=$2 ORDER BY id`, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return nil, nil, nil, e
	}
	for i := range es {
		es[i] = API(es[i])
	}
	for i := range as {
		as[i] = API(as[i])
	}
	for i := range ts {
		ts[i] = API(ts[i])
	}
	return es, as, ts, nil
}
func (x *commandTx) guardComicGraph() error {
	changed := false
	for _, ch := range x.changes {
		if ch.ResourceType == "entity" || ch.ResourceType == "take" || ch.ResourceType == "asset" {
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}
	// Legacy projects incur one existence query and keep their original graph semantics.
	var exists bool
	if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE project_id=$1 AND branch_id=$2 AND properties ? 'comic')`, x.c.ProjectID, x.c.BranchID).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return nil
	}
	es, as, ts, e := x.comicRows()
	if e != nil {
		return e
	}
	return domain.ValidateComicGraph(es, as, ts)
}
func (x *commandTx) applyComic() error {
	in, e := domain.DecodeComicPayload(x.c.Payload)
	if e != nil {
		return e
	}
	es, as, ts, e := x.comicRows()
	if e != nil {
		return e
	}
	x.comicDependencies = []domain.ComicDependencyV1{}
	// Pin this branch's original graph. This first slice deliberately invalidates a
	// preview on any Entity/Take/Asset change rather than guessing dependency scope.
	for _, group := range []struct {
		kind string
		rows []domain.Row
	}{{"entity", es}, {"asset", as}, {"take", ts}} {
		for _, r := range group.rows {
			copy := domain.DecodeRow(r)
			delete(copy, "createdAt")
			delete(copy, "updatedAt")
			b, _ := json.Marshal(copy)
			x.comicDependencies = append(x.comicDependencies, domain.ComicDependencyV1{ResourceType: group.kind, ResourceID: domain.String(r, "id"), Revision: int64(domain.Number(r, "revision")), SHA256: Hash(string(b))})
		}
	}
	if in.Request.UndoOriginalCommandID != "" {
		return x.undoComic(in.Request.UndoOriginalCommandID)
	}
	for _, edit := range in.Request.Edits {
		if e = x.scoped(edit.EntityID); e != nil {
			return e
		}
		if create := edit.Create; create != nil {
			if rev, ok := x.c.ExpectedRevisions[edit.EntityID]; !ok || rev != 0 {
				return domain.E("revision_required", "新漫画对象必须明确修订0")
			}
			var used bool
			if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM entity_revisions WHERE resource_id=ANY($1::uuid[]))`, []string{edit.EntityID, create.BoardItemID}).Scan(&used); e != nil {
				return e
			}
			if used {
				return domain.E("idempotency_conflict", "历史对象身份不能重新创建")
			}
			if e = x.insert("entity", domain.Row{"id": edit.EntityID, "type": create.Type, "title": create.Title, "properties": edit.Properties.Row()}); e != nil {
				return e
			}
			if e = x.insert("boardItem", domain.Row{"id": create.BoardItemID, "entity_id": edit.EntityID, "board_id": x.project["board_id"], "x": create.X, "y": create.Y}); e != nil {
				return e
			}
		} else {
			before, err := x.load("entity", edit.EntityID, true)
			if err != nil {
				return err
			}
			if _, ok, err := domain.ComicPropertiesFrom(before["properties"]); err != nil || !ok {
				return domain.E("invalid_argument", "此漫画替换只能编辑原漫画文档")
			}
			if e = x.update("entity", before, domain.Row{"properties": edit.Properties.Row()}); e != nil {
				return e
			}
		}
	}
	return nil
}
func (x *commandTx) finishComicPlan() error {
	in, e := domain.DecodeComicPayload(x.c.Payload)
	if e != nil {
		return e
	}
	supplied := in.PlanDigest
	in.PlanDigest = ""
	command := x.c
	command.EditLeases = nil
	command.Payload, _ = json.Marshal(in)
	required, e := x.requiredEditLeases()
	if e != nil {
		return e
	}
	plan := domain.ComicPlanV1{SchemaVersion: 1, Kind: "comic-document-plan", Command: command, Changes: normalizedFilmChanges(x.changes), Dependencies: x.comicDependencies, RequiredEditLeases: required}
	raw, _ := json.Marshal(plan)
	plan.Digest = Hash(string(raw))
	in.PlanDigest = plan.Digest
	plan.Command.Payload, _ = json.Marshal(in)
	if preview, ok := x.ctx.Value(comicPreviewKey{}).(*comicPreview); ok {
		preview.Plan = plan
		return nil
	}
	if supplied == "" || supplied != plan.Digest {
		return domain.E("revision_conflict", "漫画原预览已失效，请保留草稿重新核对完整变更")
	}
	return nil
}
func (x *commandTx) undoComic(id string) error {
	if id == x.c.CommandID {
		return domain.E("not_undoable", "撤销需要新的命令身份")
	}
	var canonical, hash string
	var raw []byte
	var undone *string
	e := x.tx.QueryRow(x.ctx, `SELECT command_request_json,request_hash,changes,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6 FOR UPDATE`, id, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, x.p.UserID, domain.ComicCommand).Scan(&canonical, &hash, &raw, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "当前作者和分支没有该漫画原命令")
	}
	if e != nil {
		return e
	}
	if undone != nil {
		return domain.E("not_undoable", "本组已经撤销")
	}
	var original domain.Command
	if Hash(canonical) != hash || json.Unmarshal([]byte(canonical), &original) != nil {
		return completeCommandUnavailable()
	}
	in, e := domain.DecodeComicPayload(original.Payload)
	if e != nil || in.Request.UndoOriginalCommandID != "" {
		return domain.E("not_undoable", "不递归撤销漫画撤销命令")
	}
	var changes []domain.Change
	if json.Unmarshal(raw, &changes) != nil || len(changes) == 0 {
		return completeCommandUnavailable()
	}
	creates := []domain.Change{}
	for _, ch := range changes {
		if ch.Before == nil {
			creates = append(creates, ch)
		}
	}
	if len(creates) > 0 {
		if e = x.comicCreatedReferences(id, creates); e != nil {
			return e
		}
	}
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		if ch.ResourceType != "entity" && ch.ResourceType != "boardItem" {
			return domain.E("not_undoable", "原组包含非漫画资源")
		}
		if ch.After == nil {
			return domain.E("not_undoable", "不恢复已删除漫画对象")
		}
		if ch.ResourceType == "entity" {
			if e = x.scoped(ch.ResourceID); e != nil {
				return e
			}
		}
		current, err := x.load(ch.ResourceType, ch.ResourceID, true)
		if err != nil {
			return err
		}
		if ch.Before == nil {
			if domain.Number(current, "revision") != domain.Number(ch.After, "revision") || !sameComicRow(current, ch.After) {
				return domain.E("undo_conflict", "新建漫画资源已有后续修改")
			}
			if e = x.remove(ch.ResourceType, current); e != nil {
				return e
			}
			continue
		}
		if ch.ResourceType != "entity" || !reflect.DeepEqual(ch.Fields, []string{"properties"}) {
			return domain.E("not_undoable", "仅撤销原漫画属性部件组")
		}
		b, _, eb := domain.ComicPropertiesFrom(ch.Before["properties"])
		a, _, ea := domain.ComicPropertiesFrom(ch.After["properties"])
		c, _, ec := domain.ComicPropertiesFrom(current["properties"])
		if eb != nil || ea != nil || ec != nil {
			return completeCommandUnavailable()
		}
		next, err := domain.RevertComicParts(b, a, c)
		if err != nil {
			return err
		}
		if e = x.update("entity", current, domain.Row{"properties": next.Row()}); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1 AND undone_by IS NULL`, id, x.c.CommandID)
	return e
}
func sameComicRow(a, b domain.Row) bool {
	clean := func(r domain.Row) domain.Row {
		out := domain.DecodeRow(r)
		delete(out, "created_at")
		delete(out, "updated_at")
		return out
	}
	return reflect.DeepEqual(clean(a), clean(b))
}
func (x *commandTx) comicCreatedReferences(command string, changes []domain.Change) error {
	plan := domain.StoryOutlinePlan{}
	for _, ch := range changes {
		if ch.ResourceType == "entity" {
			plan.Entities = append(plan.Entities, domain.StoryOutlineEntity{ID: ch.ResourceID})
			if plan.ScriptDocumentID == "" {
				plan.ScriptDocumentID = ch.ResourceID
			}
		} else if ch.ResourceType == "boardItem" {
			plan.BoardItems = append(plan.BoardItems, domain.StoryOutlineBoardItem{ID: ch.ResourceID})
		}
	}
	if e := storyOutlineUndoReferences(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, command, plan, changes); e != nil {
		return e
	}
	// Method-specific mutable source selections live outside initial ProductionSpec.
	// Discover only application method tables with actual project_id, quote names,
	// and scan all recorded source pins; no user-provided SQL/path is accepted.
	rr, e := x.tx.Query(x.ctx, `SELECT table_name FROM information_schema.columns WHERE table_schema=current_schema() AND column_name='project_id' AND (table_name LIKE '%method%' OR table_name LIKE 'reference_video_%') ORDER BY table_name`)
	if e != nil {
		return e
	}
	names := []string{}
	for rr.Next() {
		var n string
		if e = rr.Scan(&n); e != nil {
			rr.Close()
			return e
		}
		names = append(names, n)
	}
	e = rr.Err()
	rr.Close()
	if e != nil {
		return e
	}
	sort.Strings(names)
	for _, name := range names {
		rs, err := rows(x.ctx, x.tx, `SELECT to_jsonb(v) FROM `+pgx.Identifier{name}.Sanitize()+` v WHERE project_id=$1`, x.c.ProjectID)
		if err != nil {
			return err
		}
		for _, r := range rs {
			for _, ch := range changes {
				if storyOutlineContainsID(r, ch.ResourceID) {
					return domain.E("undo_conflict", "漫画对象已被后续方法原件固定引用，保留原对象")
				}
			}
		}
	}
	return nil
}

func comicMergeAllowed(ctx context.Context, q querier, project, source, target string) error {
	if !domain.ValidID(source) || !domain.ValidID(target) {
		return domain.E("invalid_argument", "分支 ID 必须为 UUID")
	}
	var has bool
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE project_id=$1 AND branch_id=ANY($2::uuid[]) AND properties ? 'comic')`, project, []string{source, target}).Scan(&has); e != nil {
		return e
	}
	if has {
		return domain.E("unsupported_schema", "漫画分支可以独立编辑；当前版本尚不支持漫画部件跨分支合并，原件未修改")
	}
	return nil
}
