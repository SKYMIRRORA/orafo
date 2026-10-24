package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type DramaMemoryCreateEntry struct {
	Kind       string     `json:"kind"`
	Predicate  string     `json:"predicate"`
	Value      string     `json:"value"`
	Source     string     `json:"source"`
	Status     string     `json:"status"`
	ValidUntil *time.Time `json:"validUntil,omitempty"`
}
type DramaMemoryCommandRequest struct {
	CommandID        string                  `json:"commandId"`
	ProjectID        string                  `json:"projectId"`
	BranchID         string                  `json:"branchId"`
	TargetObjectID   string                  `json:"targetObjectId"`
	Action           string                  `json:"action"`
	MemoryID         string                  `json:"memoryId"`
	ExpectedRevision int64                   `json:"expectedRevision"`
	Entry            *DramaMemoryCreateEntry `json:"entry,omitempty"`
}
type DramaMemoryCommandReceipt struct {
	CommandID      string    `json:"commandId"`
	ProjectID      string    `json:"projectId"`
	BranchID       string    `json:"branchId"`
	TargetObjectID string    `json:"targetObjectId"`
	Action         string    `json:"action"`
	MemoryID       string    `json:"memoryId"`
	Revision       int64     `json:"revision"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"createdAt"`
}
type DramaMemoryPage struct {
	Items      []MemoryEntry `json:"items"`
	NextCursor string        `json:"nextCursor"`
	HasMore    bool          `json:"hasMore"`
}

func dramaMemoryText(s string, n int) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n && !strings.ContainsRune(s, '\x00')
}
func validateDramaMemoryCommand(in DramaMemoryCommandRequest) error {
	for _, id := range []string{in.CommandID, in.ProjectID, in.BranchID, in.TargetObjectID, in.MemoryID} {
		if !domain.ValidProjectRecipeID(id) {
			return memoryInvalid("制作记忆命令须使用固定规范UUID身份")
		}
	}
	if in.Action == "create" {
		v := in.Entry
		if in.ExpectedRevision != 0 || v == nil || (v.Kind != "preference" && v.Kind != "lesson") || (v.Status != "candidate" && v.Status != "confirmed") || !dramaMemoryText(v.Predicate, 200) || !dramaMemoryText(v.Value, 4000) || !dramaMemoryText(v.Source, 500) || v.ValidUntil != nil && !v.ValidUntil.After(time.Now()) {
			return memoryInvalid("新记忆须明确软偏好或制作教训、内容、来源、状态与有效期限")
		}
		return nil
	}
	if in.Entry != nil || in.ExpectedRevision < 1 {
		return memoryInvalid("状态命令仅使用原记忆和当前CAS修订，不另存正文")
	}
	if in.Action != "confirm" && in.Action != "disable" && in.Action != "contested" && in.Action != "forget" {
		return memoryInvalid("不支持此制作记忆动作")
	}
	return nil
}
func dramaMemoryManaged(m MemoryEntry, branch, target string) bool {
	c := m.Context
	return (m.Kind == "preference" || m.Kind == "lesson") && c != nil && c.SchemaVersion == 1 && c.Role == m.Kind && c.BranchID != nil && *c.BranchID == branch && len(c.EntityIDs) == 1 && c.EntityIDs[0] == target && c.StoryScope == nil && len(c.SourcePins) == 0 && len(c.Overrides) == 0
}
func dramaMemoryCommandTx(ctx context.Context, tx pgx.Tx, scope Scope, target, id string) (DramaMemoryCommandReceipt, string, error) {
	var out DramaMemoryCommandReceipt
	var ws, project, branch, actor, tgt, hash string
	var raw json.RawMessage
	e := tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text,target_object_id::text,request_hash,result_meta FROM drama_memory_commands WHERE command_id=$1`, id).Scan(&ws, &project, &branch, &actor, &tgt, &hash, &raw)
	if e != nil {
		return out, "", e
	}
	if ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID || actor != scope.ActorID || tgt != target {
		return out, "", &RuntimeError{"DRAMA_SCOPE_DENIED", "原记忆命令不属于当前作者及工程目标"}
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, "", e
	}
	return out, hash, nil
}
func (r *Repository) ExecuteDramaMemoryCommand(ctx context.Context, scope Scope, in DramaMemoryCommandRequest) (DramaMemoryCommandReceipt, error) {
	var out DramaMemoryCommandReceipt
	if e := validateDramaMemoryCommand(in); e != nil {
		return out, e
	}
	if scope.ProjectID != in.ProjectID || scope.BranchID != in.BranchID {
		return out, memoryInvalid("制作记忆命令范围不一致")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); e != nil {
		return out, e
	}
	if e = memoryBranchEntities(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.BranchID, []string{in.TargetObjectID}); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "drama-memory-command:"+in.CommandID); e != nil {
		return out, e
	}
	hash := dramaStoreDigest(struct {
		Scope   Scope
		Request DramaMemoryCommandRequest
	}{Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}, in})
	saved, old, e := dramaMemoryCommandTx(ctx, tx, scope, in.TargetObjectID, in.CommandID)
	if e == nil {
		if old != hash {
			return out, &RuntimeError{"DRAMA_IDEMPOTENCY_CONFLICT", "原记忆commandId不能更换动作、正文或版本"}
		}
		return saved, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	status := ""
	revision := int64(1)
	if in.Action == "create" {
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_memories WHERE id=$1)`, in.MemoryID).Scan(&exists); e != nil {
			return out, e
		}
		if exists {
			return out, &RuntimeError{"REVISION_CONFLICT", "记忆身份已有原记录；请查询原命令，不覆盖已有记忆"}
		}
		v := in.Entry
		branch := scope.BranchID
		m := MemoryEntry{ID: in.MemoryID, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: v.Kind, Predicate: v.Predicate, Value: v.Value, Source: v.Source, Status: v.Status, Context: &MemoryContextV1{SchemaVersion: 1, BranchID: &branch, EntityIDs: []string{in.TargetObjectID}, Role: v.Kind, SourcePins: []MemorySourcePinV1{}, Overrides: []string{}, ValidUntil: v.ValidUntil}}
		m, e = createMemoryTx(ctx, tx, m)
		if e != nil {
			return out, e
		}
		status = m.Status
		revision = m.Revision
	} else {
		m, err := scopedMemoryTx(ctx, tx, scope.WorkspaceID, scope.ProjectID, in.MemoryID)
		if err != nil {
			return out, err
		}
		if !dramaMemoryManaged(m, scope.BranchID, in.TargetObjectID) || m.Status == "deleted" {
			return out, memoryInvalid("此入口只管理本分支目标的软制作记忆；已遗忘条目不能恢复")
		}
		status = map[string]string{"confirm": "confirmed", "disable": "disabled", "contested": "contested", "forget": "deleted"}[in.Action]
		if e = updateMemoryTx(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID, in.MemoryID, in.ExpectedRevision, status, ""); e != nil {
			return out, e
		}
		revision = in.ExpectedRevision + 1
	}
	out = DramaMemoryCommandReceipt{CommandID: in.CommandID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: in.TargetObjectID, Action: in.Action, MemoryID: in.MemoryID, Revision: revision, Status: status, CreatedAt: time.Now().UTC()}
	_, e = tx.Exec(ctx, `INSERT INTO drama_memory_commands(command_id,workspace_id,project_id,branch_id,actor_id,target_object_id,kind,request_hash,result_meta) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.CommandID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, in.TargetObjectID, in.Action, hash, marshal(out))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) DramaMemoryCommand(ctx context.Context, scope Scope, target, id string) (DramaMemoryCommandReceipt, error) {
	var out DramaMemoryCommandReceipt
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(target) {
		return out, memoryInvalid("原记忆回执身份无效")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return out, e
	}
	// Receipt history survives target deletion; current project/branch authority
	// and the exact original target identity still constrain its metadata.
	out, _, e = dramaMemoryCommandTx(ctx, tx, scope, target, id)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) DramaMemories(ctx context.Context, scope Scope, target, after string, limit int) (DramaMemoryPage, error) {
	out := DramaMemoryPage{Items: []MemoryEntry{}}
	if !domain.ValidProjectRecipeID(target) || after != "" && !domain.ValidProjectRecipeID(after) || limit < 1 || limit > 50 {
		return out, memoryInvalid("记忆列表需要当前目标及一至五十条有界分页")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return out, e
	}
	if e = memoryBranchEntities(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.BranchID, []string{target}); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT id,workspace_id,project_id,actor_id,kind,predicate,value,source,status,revision,supersedes,created_at,context,confirmed_by,reviewed_at FROM runtime_memories WHERE workspace_id=$1 AND project_id=$2 AND kind IN('preference','lesson') AND context->>'branchId'=$3 AND context->'entityIds'=jsonb_build_array($4::text) AND context->>'role'=kind AND context->'sourcePins'='[]'::jsonb AND context->'overrides'='[]'::jsonb AND COALESCE(context->'storyScope','null'::jsonb)='null'::jsonb AND ($5='' OR id::text>$5) ORDER BY id LIMIT $6`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, target, after, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var m MemoryEntry
		var raw json.RawMessage
		if e = rows.Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.ActorID, &m.Kind, &m.Predicate, &m.Value, &m.Source, &m.Status, &m.Revision, &m.Supersedes, &m.CreatedAt, &raw, &m.ConfirmedBy, &m.ReviewedAt); e != nil {
			rows.Close()
			return out, e
		}
		if e = json.Unmarshal(raw, &m.Context); e != nil {
			rows.Close()
			return out, e
		}
		if m.Status == "deleted" {
			m.Predicate = ""
			m.Value = ""
			m.Source = "[deleted]"
		}
		out.Items = append(out.Items, m)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		out.HasMore = true
		out.NextCursor = out.Items[limit-1].ID
	}
	return out, tx.Commit(ctx)
}
