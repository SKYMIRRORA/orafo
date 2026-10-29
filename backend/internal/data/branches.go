package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
	"strings"
)

var branchResourceTables = map[string]string{"paperEdit": "paper_edits", "scriptDocument": "script_documents", "board": "boards", "brief": "briefs", "entity": "creative_entities", "boardItem": "board_items", "relation": "relations", "take": "takes", "timeline": "timelines", "track": "tracks", "clip": "clips", "caption": "captions", "constraint": "constraints", "referenceBinding": "reference_bindings", "transcript": "transcripts"}
var branchInsertOrder = []string{"board", "brief", "entity", "timeline", "track", "take", "referenceBinding", "transcript", "paperEdit", "scriptDocument", "boardItem", "relation", "caption", "clip", "constraint"}

type BranchObject struct {
	ResourceType string     `json:"resourceType"`
	LogicalID    string     `json:"logicalId"`
	ResourceID   string     `json:"resourceId"`
	Revision     int64      `json:"revision"`
	Data         domain.Row `json:"data"`
}
type BranchState struct {
	BranchID     string                  `json:"branchId"`
	HeadRevision int64                   `json:"headRevision"`
	Objects      map[string]BranchObject `json:"objects"`
}
type BranchField struct {
	Path     string `json:"path"`
	Field    string `json:"field"`
	Base     any    `json:"base"`
	Source   any    `json:"source"`
	Target   any    `json:"target"`
	Conflict bool   `json:"conflict"`
}
type BranchDifference struct {
	Title        string        `json:"title"`
	ResourceType string        `json:"resourceType"`
	LogicalID    string        `json:"logicalId"`
	SourceID     string        `json:"sourceId,omitempty"`
	TargetID     string        `json:"targetId,omitempty"`
	Operation    string        `json:"operation"`
	Conflict     bool          `json:"conflict"`
	Fields       []BranchField `json:"fields"`
}
type BranchDiff struct {
	Source             domain.Row         `json:"source"`
	Target             domain.Row         `json:"target"`
	BaseBranchID       string             `json:"baseBranchId"`
	BaseHeadRevision   int64              `json:"baseHeadRevision"`
	SourceBranchID     string             `json:"sourceBranchId"`
	TargetBranchID     string             `json:"targetBranchId"`
	SourceHeadRevision int64              `json:"sourceHeadRevision"`
	TargetHeadRevision int64              `json:"targetHeadRevision"`
	Items              []BranchDifference `json:"items"`
	Scope              domain.Scope       `json:"scope"`
}

func branchRow(ctx context.Context, q querier, projectID, branchID string) (domain.Row, error) {
	if !domain.ValidID(branchID) {
		return nil, domain.E("invalid_argument", "分支 ID 必须为 UUID")
	}
	var b []byte
	if e := q.QueryRow(ctx, `SELECT to_jsonb(b) FROM branches b WHERE id=$1 AND project_id=$2`, branchID, projectID).Scan(&b); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, domain.E("not_found", "分支不存在或不属于此项目")
		}
		return nil, e
	}
	out := domain.Row{}
	e := json.Unmarshal(b, &out)
	return out, e
}
func branchContext(project, branch domain.Row) domain.Row {
	out := domain.DecodeRow(project)
	out["default_branch_id"] = project["branch_id"]
	out["branch_id"], out["board_id"], out["timeline_id"], out["branch_head_revision"] = branch["id"], branch["board_id"], branch["timeline_id"], branch["revision"]
	return out
}
func (s *Store) Branches(ctx context.Context, p Principal, projectID string) ([]domain.Row, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, s.Pool, `SELECT (to_jsonb(b)-'base_snapshot')||jsonb_build_object('head_revision',b.revision,'is_default',b.id=p.branch_id) FROM branches b JOIN projects p ON p.id=b.project_id WHERE b.project_id=$1 ORDER BY b.created_at,b.id`, projectID)
	if e != nil {
		return nil, e
	}
	out := []domain.Row{}
	for _, r := range rr {
		out = append(out, API(r))
	}
	return out, nil
}
func branchRemap(v any, ids map[string]string) any {
	switch raw := v.(type) {
	case domain.Row:
		return branchRemap(map[string]any(raw), ids)
	case map[string]any:
		if p, ok, e := domain.ComicPropertiesFrom(raw); ok && e == nil {
			return remapComicReferences(p, ids, false).Row()
		}
		// A pin embeds a content-hashed immutable brand document. Its item IDs
		// are local to that document and never branch entity identities.
		if raw["currentRevisionId"] != nil && raw["versions"] != nil && raw["kitId"] != nil {
			return domain.DecodeRow(raw)
		}
		out := domain.Row{}
		for k, v := range raw {
			if k == "storyState" {
				out[k] = remapStoryStateSubjects(v, ids)
				continue
			}
			if k == "filmContinuity" {
				out[k] = domain.RemapFilmContinuity(v, ids)
				continue
			}
			if k == "filmStageSource" {
				// The immutable proof's branch-local projection must use one
				// consistent identity map, including scene/actor state and
				// typed actor action targets. Fixture slugs and digests stay put.
				out[k] = remapFilmStageSource(v, ids)
				continue
			}
			out[k] = branchRemap(v, ids)
			if text, ok := v.(string); ok {
				switch k {
				case "id", "board_id", "boardId", "timeline_id", "timelineId", "entity_id", "entityId", "take_id", "takeId", "track_id", "trackId", "source_id", "sourceId", "target_id", "targetId", "sourceTakeId", "sequenceItemId", "source_entity_id", "sourceEntityId", "target_entity_id", "targetEntityId", "bindingId", "subjectEntityId", "transcriptId", "transcript_id", "paperEditId", "usageId", "speakerEntityId", "dialogueSpeakerId", "locationEntityId", "adoptedTakeId", "selectedTakeId", "speechDocumentId", "dictionaryId":
					if id, ok := ids[text]; ok {
						out[k] = id
					}
				case "document_id", "documentId", "version_id", "versionId", "draft_version_id", "draftVersionId", "confirmed_version_id", "confirmedVersionId", "identityVersionId":
					if id, ok := ids[text]; ok {
						out[k] = id
					}
				case "field":
					out[k] = remapDetailField(text, ids)
				}
			}
			if raw["memberKind"] == "asset" && (k == "pinnedIds" || k == "excludedIds" || k == "order") {
				out[k] = v
				continue
			}
			if k == "entityIds" || k == "usageIds" || k == "captionIds" || k == "pinnedIds" || k == "excludedIds" || k == "order" || k == "stateVersionIds" {
				switch values := v.(type) {
				case []any:
					mapped := make([]any, len(values))
					for i, value := range values {
						mapped[i] = value
						if id, ok := value.(string); ok && ids[id] != "" {
							mapped[i] = ids[id]
						}
					}
					out[k] = mapped
				case []string:
					mapped := append([]string(nil), values...)
					for i, id := range values {
						if ids[id] != "" {
							mapped[i] = ids[id]
						}
					}
					out[k] = mapped
				}
			}
		}
		return out
	case []any:
		out := make([]any, len(raw))
		for i, v := range raw {
			out[i] = branchRemap(v, ids)
		}
		return out
	default:
		return v
	}
}
func branchState(ctx context.Context, q querier, projectID, branchID string) (BranchState, error) {
	out := BranchState{BranchID: branchID, Objects: map[string]BranchObject{}}
	branch, e := branchRow(ctx, q, projectID, branchID)
	if e != nil {
		return out, e
	}
	out.HeadRevision = int64(domain.Number(branch, "revision"))
	identities, e := rows(ctx, q, `SELECT to_jsonb(i) FROM branch_identities i WHERE project_id=$1 AND branch_id=$2`, projectID, branchID)
	if e != nil {
		return out, e
	}
	ids := map[string]string{}
	for _, r := range identities {
		ids[domain.String(r, "resource_id")] = domain.String(r, "logical_id")
	}
	for kind, table := range branchResourceTables {
		rr, e := rows(ctx, q, "SELECT to_jsonb(r) FROM "+table+" r WHERE project_id=$1 AND branch_id=$2 ORDER BY id LIMIT 5001", projectID, branchID)
		if e != nil {
			return out, e
		}
		if len(rr) > 5000 {
			return out, domain.E("snapshot_limit", "单类分支对象超过 5000 条上限")
		}
		for _, raw := range rr {
			physical := domain.String(raw, "id")
			logical := ids[physical]
			if logical == "" {
				logical = physical
				ids[physical] = logical
			}
			data := domain.DecodeRow(raw)
			for _, k := range []string{"id", "workspace_id", "project_id", "branch_id", "revision", "created_at", "updated_at"} {
				delete(data, k)
			}
			out.Objects[kind+"/"+logical] = BranchObject{ResourceType: kind, LogicalID: logical, ResourceID: physical, Revision: int64(domain.Number(raw, "revision")), Data: data}
		}
	}
	for key, obj := range out.Objects {
		obj.Data = domain.DecodeRow(branchRemap(obj.Data, ids))
		out.Objects[key] = obj
	}
	return out, nil
}
func branchLineage(ctx context.Context, q querier, projectID string, current BranchState) ([]BranchState, error) {
	result := []BranchState{current}
	seen := map[string]bool{current.BranchID: true}
	branchID := current.BranchID
	for len(result) < 100 {
		row, e := branchRow(ctx, q, projectID, branchID)
		if e != nil {
			return nil, e
		}
		parent := domain.String(row, "base_branch_id")
		if parent == "" {
			return result, nil
		}
		if seen[parent] {
			return nil, domain.E("invalid_branch", "分支基础谱系存在循环")
		}
		seen[parent] = true
		b, _ := json.Marshal(row["base_snapshot"])
		var state BranchState
		if json.Unmarshal(b, &state) != nil || state.BranchID != parent || state.Objects == nil {
			return nil, domain.E("invalid_branch", "分支基础快照缺失")
		}
		result = append(result, state)
		branchID = parent
	}
	return nil, domain.E("branch_limit", "分支谱系超过当前 100 层上限")
}
func commonBranchBase(ctx context.Context, q querier, projectID string, source, target BranchState) (BranchState, error) {
	a, e := branchLineage(ctx, q, projectID, source)
	if e != nil {
		return BranchState{}, e
	}
	b, e := branchLineage(ctx, q, projectID, target)
	if e != nil {
		return BranchState{}, e
	}
	for _, left := range a {
		for _, right := range b {
			if left.BranchID == right.BranchID {
				if left.HeadRevision <= right.HeadRevision {
					return left, nil
				}
				return right, nil
			}
		}
	}
	return BranchState{}, domain.E("merge_base_unavailable", "两个分支没有可验证的共同基础快照")
}
func diffBranchStates(base, source, target BranchState) BranchDiff {
	out := BranchDiff{BaseBranchID: base.BranchID, BaseHeadRevision: base.HeadRevision, SourceBranchID: source.BranchID, TargetBranchID: target.BranchID, SourceHeadRevision: source.HeadRevision, TargetHeadRevision: target.HeadRevision, Items: []BranchDifference{}, Scope: domain.Scope{EntityIDs: []string{}, UsageIDs: []string{}}}
	keys := map[string]bool{}
	for k := range base.Objects {
		keys[k] = true
	}
	for k := range source.Objects {
		keys[k] = true
	}
	ordered := []string{}
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	for _, key := range ordered {
		b, bok := base.Objects[key]
		s, sok := source.Objects[key]
		t, tok := target.Objects[key]
		if sok == bok && reflect.DeepEqual(s.Data, b.Data) {
			continue
		}
		if sok == tok && reflect.DeepEqual(s.Data, t.Data) {
			continue
		}
		obj := s
		if !sok {
			obj = b
		}
		title := domain.String(obj.Data, "title")
		if title == "" {
			title = domain.String(obj.Data, "name")
		}
		if title == "" {
			title = domain.String(obj.Data, "label")
		}
		if title == "" {
			title = obj.ResourceType
		}
		item := BranchDifference{Title: title, ResourceType: obj.ResourceType, LogicalID: obj.LogicalID, SourceID: s.ResourceID, TargetID: t.ResourceID, Operation: "update", Fields: []BranchField{}}
		if !sok {
			item.Operation = "delete"
			item.Conflict = tok && !reflect.DeepEqual(t.Data, b.Data)
			item.Fields = []BranchField{{Path: "*", Base: branchObjectValue(b), Source: nil, Target: branchObjectValue(t), Conflict: item.Conflict}}
		} else if !bok || !tok {
			item.Operation = "create"
			item.Conflict = tok || bok
			item.Fields = []BranchField{{Path: "*", Base: branchObjectValue(b), Source: branchObjectValue(s), Target: branchObjectValue(t), Conflict: item.Conflict}}
		} else {
			fields := map[string]bool{}
			for k := range b.Data {
				fields[k] = true
			}
			for k := range s.Data {
				fields[k] = true
			}
			names := []string{}
			for k := range fields {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, field := range names {
				if reflect.DeepEqual(b.Data[field], s.Data[field]) || reflect.DeepEqual(s.Data[field], t.Data[field]) {
					continue
				}
				conflict := !reflect.DeepEqual(b.Data[field], t.Data[field])
				item.Conflict = item.Conflict || conflict
				item.Fields = append(item.Fields, BranchField{Path: camel(field), Base: b.Data[field], Source: s.Data[field], Target: t.Data[field], Conflict: conflict})
			}
		}
		if len(item.Fields) > 0 {
			for i := range item.Fields {
				item.Fields[i].Field = item.Fields[i].Path
			}
			out.Items = append(out.Items, item)
		}
	}
	entities, usages := map[string]bool{}, map[string]bool{}
	for _, state := range []BranchState{source, target} {
		for _, obj := range state.Objects {
			if obj.ResourceType == "entity" {
				entities[obj.ResourceID] = true
			}
			if obj.ResourceType == "clip" {
				usages[obj.ResourceID] = true
			}
		}
	}
	for id := range entities {
		out.Scope.EntityIDs = append(out.Scope.EntityIDs, id)
	}
	for id := range usages {
		out.Scope.UsageIDs = append(out.Scope.UsageIDs, id)
	}
	sort.Strings(out.Scope.EntityIDs)
	sort.Strings(out.Scope.UsageIDs)
	return out
}
func (s *Store) BranchDiff(ctx context.Context, p Principal, projectID, sourceID, targetID string) (BranchDiff, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return BranchDiff{}, e
	}
	if sourceID == targetID {
		return BranchDiff{}, domain.E("invalid_argument", "请选择不同的源分支与目标分支")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return BranchDiff{}, e
	}
	defer tx.Rollback(ctx)
	if e = comicMergeAllowed(ctx, tx, projectID, sourceID, targetID); e != nil {
		return BranchDiff{}, e
	}
	source, e := branchState(ctx, tx, projectID, sourceID)
	if e != nil {
		return BranchDiff{}, e
	}
	target, e := branchState(ctx, tx, projectID, targetID)
	if e != nil {
		return BranchDiff{}, e
	}
	base, e := commonBranchBase(ctx, tx, projectID, source, target)
	if e != nil {
		return BranchDiff{}, e
	}
	out := diffBranchStates(base, source, target)
	sr, _ := branchRow(ctx, tx, projectID, sourceID)
	tr, _ := branchRow(ctx, tx, projectID, targetID)
	out.Source = domain.Row{"id": sourceID, "name": sr["name"], "headRevision": source.HeadRevision}
	out.Target = domain.Row{"id": targetID, "name": tr["name"], "headRevision": target.HeadRevision}
	return out, tx.Commit(ctx)
}

func (x *commandTx) createBranch() error {
	input, e := payload(x.c, "id", "name")
	if e != nil {
		return e
	}
	name := strings.TrimSpace(domain.String(input, "name"))
	if name == "" || len(name) > 300 {
		return domain.E("invalid_argument", "分支名称需要 1–300 字节")
	}
	source, e := x.load("branch", x.c.BranchID, true)
	if e != nil {
		return e
	}
	if e = rejectForeignAssetBranchCopy(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID); e != nil {
		return e
	}
	state, e := branchState(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	for _, obj := range state.Objects {
		if obj.ResourceType == "entity" {
			if e = x.scoped(obj.ResourceID); e != nil {
				return e
			}
		}
	}
	id := domain.String(input, "id")
	if id == "" {
		id = uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("branch")).String()
	}
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "分支 ID 无效")
	}
	mapping := map[string]string{}
	for _, obj := range state.Objects {
		mapping[obj.LogicalID] = uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("branch:"+obj.ResourceType+":"+obj.LogicalID)).String()
	}
	var board, timeline string
	for _, obj := range state.Objects {
		if obj.ResourceID == source["board_id"] {
			board = mapping[obj.LogicalID]
		}
		if obj.ResourceID == source["timeline_id"] {
			timeline = mapping[obj.LogicalID]
		}
	}
	base, _ := json.Marshal(state)
	var b []byte
	if e = x.tx.QueryRow(x.ctx, `INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id,base_branch_id,base_head_revision,base_snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING to_jsonb(branches)-'base_snapshot'`, id, x.c.ProjectID, x.p.WorkspaceID, name, board, timeline, x.c.BranchID, state.HeadRevision, base).Scan(&b); e != nil {
		return e
	}
	branch := domain.Row{}
	json.Unmarshal(b, &branch)
	if e = x.record("branch", nil, branch, []string{"*"}); e != nil {
		return e
	}
	oldBranch, oldProject := x.c.BranchID, x.project
	x.comicBranchClone = true
	defer func() { x.comicBranchClone = false }()
	x.c.BranchID = id
	x.project = branchContext(x.project, branch)
	defer func() { x.c.BranchID = oldBranch; x.project = oldProject }()
	for _, kind := range branchInsertOrder {
		keys := []string{}
		for key, obj := range state.Objects {
			if obj.ResourceType == kind {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			obj := state.Objects[key]
			row := domain.DecodeRow(branchRemap(obj.Data, mapping))
			row["id"], row["revision"] = mapping[obj.LogicalID], obj.Revision
			if kind == "scriptDocument" {
				if e = unconfirmScriptRow(row); e != nil {
					return e
				}
			}
			if kind == "speechDocument" {
				if e = unconfirmSpeechRow(row); e != nil {
					return e
				}
			}
			if _, e = x.tx.Exec(x.ctx, `INSERT INTO branch_identities(branch_id,project_id,resource_type,logical_id,resource_id) VALUES($1,$2,$3,$4,$5)`, id, x.c.ProjectID, kind, obj.LogicalID, row["id"]); e != nil {
				return e
			}
			if e = x.insert(kind, row); e != nil {
				return e
			}
		}
	}
	return x.guardComicGraph()
}

func (s *Store) EntityBranch(ctx context.Context, p Principal, projectID, entityID string) (string, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return "", e
	}
	var id string
	if e := s.Pool.QueryRow(ctx, `SELECT branch_id::text FROM creative_entities WHERE id=$1 AND project_id=$2 AND workspace_id=$3`, entityID, projectID, p.WorkspaceID).Scan(&id); e != nil {
		return "", domain.E("not_found", "目标对象不存在或超出项目范围")
	}
	return id, nil
}
