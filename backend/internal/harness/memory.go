package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

type MemoryEntry struct {
	ID          string           `json:"id"`
	Context     *MemoryContextV1 `json:"context,omitempty"`
	ConfirmedBy *string          `json:"confirmedBy,omitempty"`
	ReviewedAt  *time.Time       `json:"reviewedAt,omitempty"`
	WorkspaceID string           `json:"workspaceId"`
	ProjectID   string           `json:"projectId"`
	ActorID     string           `json:"actorId"`
	Kind        string           `json:"kind"`
	Predicate   string           `json:"predicate"`
	Value       string           `json:"value"`
	Source      string           `json:"source"`
	Status      string           `json:"status"`
	Revision    int64            `json:"revision"`
	Supersedes  *string          `json:"supersedes,omitempty"`
	CreatedAt   time.Time        `json:"createdAt"`
}

func (r *Repository) Memories(ctx context.Context, workspace, project string, onlyConfirmed bool) ([]MemoryEntry, error) {
	rows, e := r.Pool.Query(ctx, `SELECT id,workspace_id,project_id,actor_id,kind,predicate,value,source,status,revision,supersedes,created_at,context,confirmed_by,reviewed_at FROM runtime_memories WHERE workspace_id=$1 AND project_id=$2 AND status<>'deleted' AND (NOT $3 OR status='confirmed') ORDER BY updated_at DESC LIMIT 100`, workspace, project, onlyConfirmed)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []MemoryEntry{}
	for rows.Next() {
		var m MemoryEntry
		var scopeJSON []byte
		if e = rows.Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.ActorID, &m.Kind, &m.Predicate, &m.Value, &m.Source, &m.Status, &m.Revision, &m.Supersedes, &m.CreatedAt, &scopeJSON, &m.ConfirmedBy, &m.ReviewedAt); e != nil {
			return nil, e
		}
		if scopeJSON != nil {
			if e = json.Unmarshal(scopeJSON, &m.Context); e != nil {
				return nil, e
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (r *Repository) CreateMemory(ctx context.Context, m MemoryEntry) (MemoryEntry, error) {
	if e := validateNewMemoryEntry(m); e != nil {
		return m, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return m, e
	}
	defer tx.Rollback(ctx)
	out, e := createMemoryTx(ctx, tx, m)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// Private same-transaction primitive; ordinary public wrappers and the scoped
// drama command journal share exactly the original validation and mutation.
func createMemoryTx(ctx context.Context, tx pgx.Tx, m MemoryEntry) (MemoryEntry, error) {
	if e := validateNewMemoryEntry(m); e != nil {
		return m, e
	}
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	return insertMemoryEntryTx(ctx, tx, m)
}
func validateNewMemoryEntry(m MemoryEntry) error {
	if m.Kind != "preference" && m.Kind != "lesson" && m.Kind != "reference" {
		return &RuntimeError{"MEMORY_KIND_INVALID", "Project facts must be edited at their authoritative source"}
	}
	if strings.TrimSpace(m.Predicate) == "" || m.Context == nil && (strings.TrimSpace(m.Value) == "" || m.Source == "") {
		return &RuntimeError{"MEMORY_INPUT_REQUIRED", "Predicate, value and source are required"}
	}
	if m.Status != "candidate" && m.Status != "confirmed" {
		return &RuntimeError{"MEMORY_STATUS_INVALID", "New memories are candidate or explicitly confirmed"}
	}
	return nil
}
func insertMemoryEntryTx(ctx context.Context, tx pgx.Tx, m MemoryEntry) (MemoryEntry, error) {
	m.Revision = 1
	var e error
	if e = projectAuthoringAuthority(ctx, tx, Scope{WorkspaceID: m.WorkspaceID, ProjectID: m.ProjectID, ActorID: m.ActorID}); e != nil {
		return m, e
	}
	if e = lockMemoryProjectTx(ctx, tx, m.WorkspaceID, m.ProjectID); e != nil {
		return m, e
	}
	suppliedValue := m.Value
	if e = validateMemoryContext(ctx, tx, &m); e != nil {
		return m, e
	}
	if m.Context != nil && memoryMandatory(m.Context.Role) && suppliedValue != "" && suppliedValue != m.Value {
		return m, memoryInvalid("领域事实只能读取原件，不能用记忆value另写事实")
	}
	if strings.TrimSpace(m.Value) == "" || strings.TrimSpace(m.Source) == "" {
		return m, memoryInvalid("记忆内容和来源需要明确填写")
	}
	if m.Status == "confirmed" {
		actor := m.ActorID
		now := time.Now().UTC()
		m.ConfirmedBy = &actor
		m.ReviewedAt = &now
	} else {
		m.ConfirmedBy = nil
		m.ReviewedAt = nil
	}
	var scopeJSON any
	if m.Context != nil {
		scopeJSON = marshal(m.Context)
	}
	if e = tx.QueryRow(ctx, `INSERT INTO runtime_memories(id,workspace_id,project_id,actor_id,kind,predicate,value,source,status,context,confirmed_by,reviewed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING created_at`, m.ID, m.WorkspaceID, m.ProjectID, m.ActorID, m.Kind, m.Predicate, m.Value, m.Source, m.Status, scopeJSON, m.ConfirmedBy, m.ReviewedAt).Scan(&m.CreatedAt); e != nil {
		return m, e
	}
	if e = invalidateDramaMemoryProjectTx(ctx, tx, m.WorkspaceID, m.ProjectID, m.ID, false); e != nil {
		return m, e
	}
	return m, nil
}
func (r *Repository) UpdateMemory(ctx context.Context, workspace, project, actor, id string, revision int64, status, value string) error {
	if status != "candidate" && status != "confirmed" && status != "disabled" && status != "deleted" && status != "contested" {
		return &RuntimeError{"MEMORY_STATUS_INVALID", "Use confirmed, disabled, contested or deleted"}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = updateMemoryTx(ctx, tx, workspace, project, actor, id, revision, status, value); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func updateMemoryTx(ctx context.Context, tx pgx.Tx, workspace, project, actor, id string, revision int64, status, value string) error {
	if status != "candidate" && status != "confirmed" && status != "disabled" && status != "deleted" && status != "contested" {
		return &RuntimeError{"MEMORY_STATUS_INVALID", "Use confirmed, disabled, contested or deleted"}
	}
	var e error
	if e = projectAuthoringAuthority(ctx, tx, Scope{WorkspaceID: workspace, ProjectID: project, ActorID: actor}); e != nil {
		return e
	}
	if e = lockMemoryProjectTx(ctx, tx, workspace, project); e != nil {
		return e
	}
	if e = guardScopedMemoryMutation(ctx, tx, workspace, project, id, revision, status, value); e != nil {
		return e
	}
	if status == "deleted" {
		value = ""
	}
	tag, e := tx.Exec(ctx, `UPDATE runtime_memories SET status=$5,value=CASE WHEN $5='deleted' OR $6<>'' THEN $6 ELSE value END,revision=revision+1,updated_at=now(),confirmed_by=CASE WHEN $5='confirmed' THEN $7 ELSE confirmed_by END,reviewed_at=CASE WHEN $5='confirmed' THEN now() ELSE reviewed_at END WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND revision=$4`, id, workspace, project, revision, status, value, actor)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return &RuntimeError{"REVISION_CONFLICT", "Memory was changed or is unavailable"}
	}
	if status == "deleted" {
		// Erase source content, compiled copies and pending-run references, retaining non-content attempt/accounting facts.
		if e = purgeMemoryRetrievalsTx(ctx, tx, workspace, project, id); e != nil {
			return e
		}
		if e = purgePromptMemory(ctx, tx, workspace, project, id); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO runtime_payload_purge(operation_id,run_id) SELECT operation_id,run_id FROM runtime_attempts WHERE run_id IN(SELECT id FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2) AND render->'memoryIds' ? $3 ON CONFLICT(operation_id) DO UPDATE SET completed_at=NULL,requested_at=now()`, workspace, project, id)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_events SET payload=jsonb_build_object('payloadDeleted',true,'operationId',payload->>'operationId') WHERE run_id IN(SELECT run_id FROM runtime_payload_purge WHERE completed_at IS NULL AND run_id IN(SELECT id FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2)) AND event_type LIKE 'attempt.%'`, workspace, project)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_checkpoints SET snapshot='{"payloadDeleted":true}' WHERE run_id IN(SELECT run_id FROM runtime_payload_purge WHERE completed_at IS NULL AND run_id IN(SELECT id FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2))`, workspace, project)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=`+memoryResultMetadataSQL+` WHERE id IN(SELECT run_id FROM runtime_payload_purge WHERE completed_at IS NULL AND run_id IN(SELECT id FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2))`, workspace, project)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_memories SET source='[deleted]',predicate='' WHERE id=$1`, id)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_attempts SET request='{"payloadDeleted":true}',render=`+memoryAttemptMetadataSQL+`,result=`+memoryResultMetadataSQL+` WHERE run_id IN(SELECT id FROM runtime_runs WHERE workspace_id=$1 AND project_id=$2) AND render->'memoryIds' ? $3`, workspace, project, id)
		if e != nil {
			return e
		}
	}
	return invalidateDramaMemoryProjectTx(ctx, tx, workspace, project, id, status == "deleted")
}
func ValidateMemoryConflicts(entries []MemoryEntry) error {
	seen := map[string]string{}
	for _, m := range entries {
		if m.Status != "confirmed" {
			continue
		}
		key := m.Kind + ":" + m.Predicate
		if v, ok := seen[key]; ok && v != m.Value {
			return &RuntimeError{"FACT_CONFLICT", "Confirmed entries disagree for " + m.Predicate + "; correct or disable one source"}
		}
		seen[key] = m.Value
	}
	return nil
}
func (r *Repository) SavePrompt(ctx context.Context, workspace, project, actor string, p PromptDefinition) (PromptDefinition, error) {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.Version < 1 {
		p.Version = 1
	}
	if p.Status != "draft" && p.Status != "published" {
		return p, &RuntimeError{"PROMPT_STATUS_INVALID", "Save a draft or a validated published revision"}
	}
	if p.Status == "published" {
		if _, e := Compile(p, "Publication validation", nil, 24000); e != nil {
			return p, e
		}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return p, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, Scope{WorkspaceID: workspace, ProjectID: project, ActorID: actor}); e != nil {
		return p, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_revisions(id,revision,workspace_id,project_id,actor_id,status,definition) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.ID, p.Version, workspace, project, actor, p.Status, marshal(p)); e != nil {
		return p, e
	}
	return p, tx.Commit(ctx)
}
func (r *Repository) Prompts(ctx context.Context, workspace, project string) ([]PromptDefinition, error) {
	rows, e := r.Pool.Query(ctx, `SELECT definition FROM runtime_prompt_revisions WHERE workspace_id=$1 AND project_id=$2 ORDER BY created_at DESC LIMIT 100`, workspace, project)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []PromptDefinition{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		var p PromptDefinition
		if e = json.Unmarshal(raw, &p); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (r *Repository) Prompt(ctx context.Context, workspace, project, id string, revision int64) (PromptDefinition, error) {
	var raw []byte
	var p PromptDefinition
	e := r.Pool.QueryRow(ctx, `SELECT definition FROM runtime_prompt_revisions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND revision=$4`, workspace, project, id, revision).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return p, &RuntimeError{"VERSION_MISSING", "Prompt revision not accessible"}
	}
	if e != nil {
		return p, e
	}
	e = json.Unmarshal(raw, &p)
	return p, e
}
