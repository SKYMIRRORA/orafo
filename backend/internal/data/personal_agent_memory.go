package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// PersonalProfile and PersonalMemory are owner-private authoring resources.
// Runtime state never lives in these records.
type PersonalProfile struct {
	Revision     int64  `json:"revision"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
}
type PersonalMemory struct {
	ID           string `json:"id"`
	MessageID    string `json:"messageId"`
	Text         string `json:"text"`
	ProjectID    string `json:"projectId,omitempty"`
	Revision     int64  `json:"revision"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
	SupersedesID string `json:"supersedesId,omitempty"`
}
type PersonalAgentContext struct {
	Profile     PersonalProfile  `json:"profile"`
	Memories    []PersonalMemory `json:"memories"`
	MemoryEpoch int64            `json:"memoryEpoch"`
}
type CreatePersonalMemory struct {
	ID                 string `json:"id"`
	MessageID          string `json:"messageId"`
	Text               string `json:"text"`
	ProjectID          string `json:"projectId,omitempty"`
	SupersedesID       string `json:"supersedesId,omitempty"`
	SupersedesRevision *int64 `json:"supersedesRevision,omitempty"`
}
type PatchPersonalMemory struct {
	MessageID        string  `json:"messageId"`
	ExpectedRevision int64   `json:"expectedRevision"`
	Text             *string `json:"text,omitempty"`
	Status           *string `json:"status,omitempty"`
}
type DeletePersonalMemory struct {
	MessageID        string `json:"messageId"`
	ExpectedRevision int64  `json:"expectedRevision"`
}
type PatchPersonalProfile struct {
	MessageID        string `json:"messageId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Name             string `json:"name"`
	Instructions     string `json:"instructions"`
}

const personalMemoryColumns = `id::text,message_id::text,text,COALESCE(project_id::text,''),revision,status,created_at,updated_at,COALESCE(supersedes_id::text,'')`

func scanPersonalMemory(row interface{ Scan(...any) error }) (PersonalMemory, error) {
	var m PersonalMemory
	var created, updated time.Time
	e := row.Scan(&m.ID, &m.MessageID, &m.Text, &m.ProjectID, &m.Revision, &m.Status, &created, &updated, &m.SupersedesID)
	m.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	m.UpdatedAt = updated.UTC().Format(time.RFC3339Nano)
	return m, e
}

func personalRevision(revision int64) bool { return revision >= 0 && revision < 9007199254740991 }
func personalInvalid() error {
	return domain.E("invalid_argument", "个人记忆请求格式或长度无效")
}
func personalConflict(revision int64) error {
	return &domain.Error{Code: "revision_conflict", Message: "个人资料已更新，请重新读取后核对", CurrentRevision: revision}
}

func personalAccess(ctx context.Context, tx pgx.Tx, p Principal, write bool) error {
	if !personalAgentID(p.UserID) || !personalAgentID(p.WorkspaceID) {
		return domain.E("forbidden", "个人资料身份无效")
	}
	if write && p.TokenScope == "read" {
		return domain.E("forbidden", "只读凭据不能修改个人资料")
	}
	var id string
	e := tx.QueryRow(ctx, `SELECT id::text FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前成员已被停用")
	}
	if e != nil {
		return e
	}
	if write {
		_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,781425))`, p.WorkspaceID+":"+p.UserID)
	}
	return e
}

// LockPersonalAgentContextTx fences dispatch/history checks against private
// authoring changes. Keep this transaction open through the dispatch-intent
// write, and obtain current context while holding the lock.
func LockPersonalAgentContextTx(ctx context.Context, tx pgx.Tx, p Principal) error {
	if e := personalAccess(ctx, tx, p, false); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1,781425))`, p.WorkspaceID+":"+p.UserID)
	return e
}

func personalProject(ctx context.Context, tx pgx.Tx, p Principal, id string) error {
	if id == "" {
		return nil
	}
	if !personalAgentID(id) {
		return personalInvalid()
	}
	var allowed bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND workspace_id=$2)`, id, p.WorkspaceID).Scan(&allowed)
	if e != nil {
		return e
	}
	if !allowed {
		return domain.E("not_found", "项目不存在或无权访问")
	}
	return nil
}

func personalProfile(ctx context.Context, tx pgx.Tx, p Principal) (PersonalProfile, error) {
	out := PersonalProfile{Name: "小拍"}
	e := tx.QueryRow(ctx, `SELECT revision,name,instructions FROM personal_agent_profiles WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID).Scan(&out.Revision, &out.Name, &out.Instructions)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	return out, e
}

func personalMemory(ctx context.Context, tx pgx.Tx, p Principal, id string) (PersonalMemory, error) {
	out, e := scanPersonalMemory(tx.QueryRow(ctx, `SELECT `+personalMemoryColumns+` FROM personal_agent_memories WHERE workspace_id=$1 AND user_id=$2 AND id=$3`, p.WorkspaceID, p.UserID, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "个人记忆不存在")
	}
	return out, e
}

// Receipts retain only a digest and resource pointer. Replays read the current
// resource, so a retry after forgetting cannot resurrect a deleted value.
func personalMutation(ctx context.Context, tx pgx.Tx, p Principal, messageID, kind, target string, payload any) (bool, error) {
	if !personalAgentID(messageID) {
		return false, personalInvalid()
	}
	raw, e := json.Marshal(payload)
	if e != nil {
		return false, e
	}
	digest := Hash(string(raw))
	var oldKind, oldTarget, oldDigest string
	e = tx.QueryRow(ctx, `SELECT kind,COALESCE(target_id::text,''),request_digest FROM personal_agent_mutations WHERE workspace_id=$1 AND user_id=$2 AND message_id=$3`, p.WorkspaceID, p.UserID, messageID).Scan(&oldKind, &oldTarget, &oldDigest)
	if e == nil {
		if kind != oldKind || target != oldTarget || digest != oldDigest {
			return false, domain.E("revision_conflict", "同一消息编号已用于不同请求")
		}
		return true, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return false, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO personal_agent_mutations(workspace_id,user_id,message_id,kind,target_id,request_digest) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,$6)`, p.WorkspaceID, p.UserID, messageID, kind, target, digest)
	return false, e
}

func (s *Store) PersonalProfile(ctx context.Context, p Principal) (PersonalProfile, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return PersonalProfile{}, e
	}
	defer tx.Rollback(ctx)
	if e = personalAccess(ctx, tx, p, false); e != nil {
		return PersonalProfile{}, e
	}
	return personalProfile(ctx, tx, p)
}

func (s *Store) PersonalMemories(ctx context.Context, p Principal, projectID string, filterProject, activeOnly bool) ([]PersonalMemory, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = personalAccess(ctx, tx, p, false); e != nil {
		return nil, e
	}
	if e = personalProject(ctx, tx, p, projectID); e != nil {
		return nil, e
	}
	return personalMemories(ctx, tx, p, projectID, filterProject, activeOnly)
}

func personalMemories(ctx context.Context, tx pgx.Tx, p Principal, projectID string, filterProject, activeOnly bool) ([]PersonalMemory, error) {
	rows, e := tx.Query(ctx, `SELECT `+personalMemoryColumns+` FROM personal_agent_memories WHERE workspace_id=$1 AND user_id=$2 AND status<>'deleted' AND (NOT $4::boolean OR project_id IS NULL OR project_id=NULLIF($3,'')::uuid) AND (NOT $5::boolean OR status='active') ORDER BY created_at,id`, p.WorkspaceID, p.UserID, projectID, filterProject, activeOnly)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []PersonalMemory{}
	for rows.Next() {
		m, e := scanPersonalMemory(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// PersonalAgentContext selects only live active global and current-project
// preferences. The caller may opt out entirely or exclude known memory IDs.
func (s *Store) PersonalAgentContext(ctx context.Context, p Principal, projectID string, excludeMemoryIDs []string) (PersonalAgentContext, error) {
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return PersonalAgentContext{}, e
	}
	defer tx.Rollback(ctx)
	return s.PersonalAgentContextTx(ctx, tx, p, projectID, excludeMemoryIDs)
}

// PersonalAgentContextTx uses only the caller's transaction/connection. Dispatch
// admission must not acquire a second pool connection while it holds its owner
// lock. The caller owns the transaction and any dispatch fencing lock.
func (s *Store) PersonalAgentContextTx(ctx context.Context, tx pgx.Tx, p Principal, projectID string, excludeMemoryIDs []string) (PersonalAgentContext, error) {
	if e := personalAccess(ctx, tx, p, false); e != nil {
		return PersonalAgentContext{}, e
	}
	if e := personalProject(ctx, tx, p, projectID); e != nil {
		return PersonalAgentContext{}, e
	}
	profile, e := personalProfile(ctx, tx, p)
	if e != nil {
		return PersonalAgentContext{}, e
	}
	memories, e := personalMemories(ctx, tx, p, projectID, true, true)
	if e != nil {
		return PersonalAgentContext{}, e
	}
	var memoryEpoch int64
	if e = tx.QueryRow(ctx, `SELECT COALESCE(sum(revision),0)::bigint FROM personal_agent_memories WHERE workspace_id=$1 AND user_id=$2 AND (project_id IS NULL OR project_id=NULLIF($3,'')::uuid)`, p.WorkspaceID, p.UserID, projectID).Scan(&memoryEpoch); e != nil {
		return PersonalAgentContext{}, e
	}
	excluded := map[string]bool{}
	for _, id := range excludeMemoryIDs {
		if !personalAgentID(id) {
			return PersonalAgentContext{}, personalInvalid()
		}
		excluded[id] = true
	}
	kept := []PersonalMemory{}
	for _, m := range memories {
		if !excluded[m.ID] {
			kept = append(kept, m)
		}
	}
	return PersonalAgentContext{Profile: profile, Memories: kept, MemoryEpoch: memoryEpoch}, nil
}

func (s *Store) SavePersonalProfile(ctx context.Context, p Principal, in PatchPersonalProfile) (PersonalProfile, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Instructions = strings.TrimSpace(in.Instructions)
	if !personalRevision(in.ExpectedRevision) || !personalAgentText(in.Name, 40, true) || !personalAgentText(in.Instructions, 2000, false) {
		return PersonalProfile{}, personalInvalid()
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return PersonalProfile{}, e
	}
	defer tx.Rollback(ctx)
	if e = personalAccess(ctx, tx, p, true); e != nil {
		return PersonalProfile{}, e
	}
	replay, e := personalMutation(ctx, tx, p, in.MessageID, "profile", "", in)
	if e != nil {
		return PersonalProfile{}, e
	}
	current, e := personalProfile(ctx, tx, p)
	if e != nil {
		return current, e
	}
	if replay {
		return current, nil
	}
	if current.Revision != in.ExpectedRevision {
		return current, personalConflict(current.Revision)
	}
	current = PersonalProfile{Revision: current.Revision + 1, Name: in.Name, Instructions: in.Instructions}
	_, e = tx.Exec(ctx, `INSERT INTO personal_agent_profiles(workspace_id,user_id,revision,name,instructions) VALUES($1,$2,$3,$4,$5) ON CONFLICT(workspace_id,user_id) DO UPDATE SET revision=excluded.revision,name=excluded.name,instructions=excluded.instructions,updated_at=now()`, p.WorkspaceID, p.UserID, current.Revision, current.Name, current.Instructions)
	if e != nil {
		return current, e
	}
	if e = personalClearLegacyProfile(ctx, tx, p); e != nil {
		return current, e
	}
	return current, tx.Commit(ctx)
}

func personalClearLegacyProfile(ctx context.Context, tx pgx.Tx, p Principal) error {
	// Remove old copies rather than leave forgotten preferences in a second store.
	_, e := tx.Exec(ctx, `UPDATE personal_agents SET state=jsonb_set(jsonb_set(state,'{memories}','[]'::jsonb),'{profile}','{"name":"小拍","instructions":""}'::jsonb) WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	return e
}

func (s *Store) CreatePersonalMemory(ctx context.Context, p Principal, in CreatePersonalMemory) (PersonalMemory, error) {
	in.Text = strings.TrimSpace(in.Text)
	if !personalAgentID(in.ID) || !personalAgentText(in.Text, 500, true) || (in.SupersedesID != "" && (!personalAgentID(in.SupersedesID) || in.SupersedesID == in.ID)) {
		return PersonalMemory{}, personalInvalid()
	}
	if in.SupersedesRevision != nil && (in.SupersedesID == "" || !personalRevision(*in.SupersedesRevision) || *in.SupersedesRevision == 0) {
		return PersonalMemory{}, personalInvalid()
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return PersonalMemory{}, e
	}
	defer tx.Rollback(ctx)
	if e = personalAccess(ctx, tx, p, true); e != nil {
		return PersonalMemory{}, e
	}
	if e = personalProject(ctx, tx, p, in.ProjectID); e != nil {
		return PersonalMemory{}, e
	}
	replay, e := personalMutation(ctx, tx, p, in.MessageID, "memory.create", in.ID, in)
	if e != nil {
		return PersonalMemory{}, e
	}
	if replay {
		return personalMemory(ctx, tx, p, in.ID)
	}
	var count int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM personal_agent_memories WHERE workspace_id=$1 AND user_id=$2 AND status<>'deleted'`, p.WorkspaceID, p.UserID).Scan(&count); e != nil {
		return PersonalMemory{}, e
	}
	if count >= 256 {
		return PersonalMemory{}, domain.E("invalid_argument", "个人记忆最多保留256条，请先整理旧记录")
	}
	if in.SupersedesID != "" {
		old, e := personalMemory(ctx, tx, p, in.SupersedesID)
		if e != nil {
			return PersonalMemory{}, e
		}
		if old.Status != "active" || old.ProjectID != in.ProjectID {
			return PersonalMemory{}, domain.E("revision_conflict", "只能替代相同适用范围内当前启用的记忆，请重新读取后核对")
		}
		if in.SupersedesRevision != nil && *in.SupersedesRevision != old.Revision {
			return PersonalMemory{}, personalConflict(old.Revision)
		}
		if _, e = tx.Exec(ctx, `UPDATE personal_agent_memories SET status='inactive',revision=revision+1,updated_at=now() WHERE workspace_id=$1 AND user_id=$2 AND id=$3`, p.WorkspaceID, p.UserID, in.SupersedesID); e != nil {
			return PersonalMemory{}, e
		}
	}
	tag, e := tx.Exec(ctx, `INSERT INTO personal_agent_memories(workspace_id,user_id,id,message_id,text,project_id,revision,status,supersedes_id) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::uuid,1,'active',NULLIF($7,'')::uuid) ON CONFLICT(workspace_id,user_id,id) DO NOTHING`, p.WorkspaceID, p.UserID, in.ID, in.MessageID, in.Text, in.ProjectID, in.SupersedesID)
	if e != nil {
		return PersonalMemory{}, e
	}
	if tag.RowsAffected() != 1 {
		return PersonalMemory{}, domain.E("revision_conflict", "记忆编号已存在，请重新读取")
	}
	out, e := personalMemory(ctx, tx, p, in.ID)
	if e != nil {
		return out, e
	}
	if e = personalClearLegacyProfile(ctx, tx, p); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (s *Store) UpdatePersonalMemory(ctx context.Context, p Principal, id string, in PatchPersonalMemory) (PersonalMemory, error) {
	if !personalAgentID(id) || !personalRevision(in.ExpectedRevision) || in.ExpectedRevision == 0 || (in.Text == nil && in.Status == nil) {
		return PersonalMemory{}, personalInvalid()
	}
	if in.Text != nil {
		v := strings.TrimSpace(*in.Text)
		in.Text = &v
		if !personalAgentText(v, 500, true) {
			return PersonalMemory{}, personalInvalid()
		}
	}
	if in.Status != nil && *in.Status != "active" && *in.Status != "inactive" {
		return PersonalMemory{}, personalInvalid()
	}
	return s.mutatePersonalMemory(ctx, p, id, in.MessageID, in.ExpectedRevision, "memory.patch", in, in.Text, in.Status)
}

func (s *Store) DeletePersonalMemory(ctx context.Context, p Principal, id string, in DeletePersonalMemory) (PersonalMemory, error) {
	if !personalAgentID(id) || !personalRevision(in.ExpectedRevision) || in.ExpectedRevision == 0 {
		return PersonalMemory{}, personalInvalid()
	}
	text, status := "", "deleted"
	return s.mutatePersonalMemory(ctx, p, id, in.MessageID, in.ExpectedRevision, "memory.delete", in, &text, &status)
}

func (s *Store) mutatePersonalMemory(ctx context.Context, p Principal, id, messageID string, expected int64, kind string, payload any, text, status *string) (PersonalMemory, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return PersonalMemory{}, e
	}
	defer tx.Rollback(ctx)
	if e = personalAccess(ctx, tx, p, true); e != nil {
		return PersonalMemory{}, e
	}
	replay, e := personalMutation(ctx, tx, p, messageID, kind, id, payload)
	if e != nil {
		return PersonalMemory{}, e
	}
	current, e := personalMemory(ctx, tx, p, id)
	if e != nil {
		return current, e
	}
	if replay {
		return current, nil
	}
	if current.Revision != expected {
		return current, personalConflict(current.Revision)
	}
	if current.Status == "deleted" {
		return current, domain.E("not_found", "这条记忆已遗忘，不能重新启用")
	}
	if status != nil && *status == "active" && current.Status != "active" {
		var conflict bool
		e = tx.QueryRow(ctx, `WITH RECURSIVE family AS (
		 SELECT id,status,supersedes_id FROM personal_agent_memories WHERE workspace_id=$1 AND user_id=$2 AND id=$3
		 UNION SELECT m.id,m.status,m.supersedes_id FROM personal_agent_memories m JOIN family f ON (m.supersedes_id=f.id OR f.supersedes_id=m.id) WHERE m.workspace_id=$1 AND m.user_id=$2
		) SELECT EXISTS(SELECT 1 FROM family WHERE id<>$3 AND status='active')`, p.WorkspaceID, p.UserID, id).Scan(&conflict)
		if e != nil {
			return current, e
		}
		if conflict {
			return current, domain.E("revision_conflict", "同一更正链中已有启用的记忆，请先核对并停用当前值")
		}
	}
	if text != nil {
		current.Text = *text
	}
	if status != nil {
		current.Status = *status
	}
	current.Revision++
	_, e = tx.Exec(ctx, `UPDATE personal_agent_memories SET text=$4,status=$5,revision=$6,updated_at=now() WHERE workspace_id=$1 AND user_id=$2 AND id=$3`, p.WorkspaceID, p.UserID, id, current.Text, current.Status, current.Revision)
	if e != nil {
		return current, e
	}
	if e = personalClearLegacyProfile(ctx, tx, p); e != nil {
		return current, e
	}
	out, e := personalMemory(ctx, tx, p, id)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
