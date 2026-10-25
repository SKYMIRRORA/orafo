package harness

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"time"
)

type PromptRecord struct {
	ID               string             `json:"id"`
	HeadRevision     int64              `json:"headRevision"`
	DefaultRevision  *int64             `json:"defaultRevision"`
	MetadataRevision int64              `json:"metadataRevision"`
	Versions         []PromptDefinition `json:"versions"`
	UpdatedAt        time.Time          `json:"updatedAt"`
}
type PromptInputPin struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Revision  int64  `json:"revision"`
	Field     string `json:"field,omitempty"`
	ValueHash string `json:"valueHash,omitempty"`
	AssetID   string `json:"assetId,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	Variable  string `json:"variable"`
}
type PromptCompileRequest struct {
	StoryPoint     *MemoryStoryPointV1 `json:"storyPoint,omitempty"`
	ID             string              `json:"id"`
	ProjectID      string              `json:"projectId"`
	BranchID       string              `json:"branchId,omitempty"`
	TargetObjectID string              `json:"targetObjectId,omitempty"`
	Prompt         PromptDefinition    `json:"prompt"`
	Goal           string              `json:"goal"`
	UseMemories    bool                `json:"useMemories"`
}
type PromptPreview struct {
	PayloadDeleted   bool                       `json:"payloadDeleted,omitempty"`
	ID               string                     `json:"id"`
	InputDigest      string                     `json:"inputDigest"`
	Scope            Scope                      `json:"scope"`
	Prompt           PromptDefinition           `json:"prompt"`
	Goal             string                     `json:"goal"`
	Render           PromptRender               `json:"render"`
	Diagnostics      []PromptDiagnostic         `json:"diagnostics"`
	Checks           []PromptCheck              `json:"checks"`
	Ready            bool                       `json:"ready"`
	ProviderCalls    int                        `json:"providerCalls"`
	Capability       gateway.Capability         `json:"capability"`
	CapabilityDigest string                     `json:"capabilityDigest"`
	Sources          []PromptInputPin           `json:"sources"`
	References       []FrozenReferenceInput     `json:"references"`
	Resolved         map[string]Binding         `json:"resolved"`
	Brief            *domain.BriefInputSnapshot `json:"brief,omitempty"`
	Memories         []MemoryEntry              `json:"memories"`
	UseMemories      bool                       `json:"useMemories"`
	CreatedAt        time.Time                  `json:"createdAt"`
}
type PromptCommand struct {
	ID                       string            `json:"commandId"`
	ProjectID                string            `json:"projectId"`
	DefinitionID             string            `json:"definitionId"`
	Kind                     string            `json:"kind"`
	ExpectedHeadRevision     int64             `json:"expectedHeadRevision"`
	ExpectedMetadataRevision int64             `json:"expectedMetadataRevision"`
	ExpectedDefaultRevision  *int64            `json:"expectedDefaultRevision"`
	Revision                 int64             `json:"revision"`
	PreviewID                string            `json:"previewId,omitempty"`
	Prompt                   *PromptDefinition `json:"prompt,omitempty"`
	Reason                   string            `json:"reason,omitempty"`
}
type PromptReceipt struct {
	ID               string `json:"commandId"`
	Kind             string `json:"kind"`
	ActorID          string `json:"actorId"`
	PayloadHash      string `json:"payloadHash"`
	DefinitionID     string `json:"definitionId"`
	Revision         int64  `json:"revision"`
	DefaultRevision  *int64 `json:"defaultRevision"`
	MetadataRevision int64  `json:"metadataRevision"`
	HeadRevision     int64  `json:"headRevision"`
}
type PromptSelection struct {
	DefinitionID             string `json:"definitionId"`
	Policy                   string `json:"policy"`
	Revision                 int64  `json:"revision,omitempty"`
	ExpectedDefaultRevision  *int64 `json:"expectedDefaultRevision,omitempty"`
	ExpectedMetadataRevision int64  `json:"expectedMetadataRevision,omitempty"`
}
type FrozenPrompt struct {
	Selection        PromptSelection  `json:"selection"`
	PreviewID        string           `json:"previewId"`
	ResolvedRevision int64            `json:"resolvedRevision"`
	DefinitionHash   string           `json:"definitionHash"`
	CapabilityDigest string           `json:"capabilityDigest"`
	Render           PromptRender     `json:"render"`
	Sources          []PromptInputPin `json:"sources"`
	Parameters       map[string]any   `json:"parameters"`
}

func promptContentHash(p PromptDefinition) string {
	p.ID = ""
	p.Version = 0
	p.Status = ""
	return imageHash(marshal(p))
}
func promptDefinitionHash(p PromptDefinition) string {
	p.Bindings = nil
	return promptContentHash(p)
}
func promptIdentityValid(s string) bool { _, e := uuid.Parse(s); return e == nil }
func sanitizeAuthoredPrompt(p PromptDefinition) PromptDefinition {
	var copy PromptDefinition
	_ = json.Unmarshal(marshal(p), &copy)
	p = copy
	for i := range p.Sections {
		p.Sections[i].Trusted = false
	}
	for name, b := range p.Bindings {
		b.Source = "input:" + name
		b.Revision = 0
		b.Locked = false
		p.Bindings[name] = b
	}
	p.ProtectedFields = nil
	return p
}
func promptWriteAuthority(ctx context.Context, tx pgx.Tx, scope Scope) error {
	return projectAuthoringAuthority(ctx, tx, scope)
}
func scanPromptRecord(row rowScanner) (PromptRecord, error) {
	var p PromptRecord
	var def sql.NullInt64
	e := row.Scan(&p.ID, &p.HeadRevision, &def, &p.MetadataRevision, &p.UpdatedAt)
	if def.Valid {
		p.DefaultRevision = &def.Int64
	}
	p.Versions = []PromptDefinition{}
	return p, e
}

const promptRecordColumns = `id,head_revision,default_revision,metadata_revision,updated_at`

func (r *Repository) PromptRecords(ctx context.Context, workspace, project string) ([]PromptRecord, error) {
	rows, e := r.Pool.Query(ctx, `SELECT `+promptRecordColumns+` FROM runtime_prompt_definitions WHERE workspace_id=$1 AND project_id=$2 ORDER BY updated_at DESC,id`, workspace, project)
	if e != nil {
		return nil, e
	}
	list := []PromptRecord{}
	for rows.Next() {
		p, e := scanPromptRecord(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		list = append(list, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	for i := range list {
		rows, e := r.Pool.Query(ctx, `SELECT definition FROM runtime_prompt_revisions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 ORDER BY revision DESC`, workspace, project, list[i].ID)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var raw []byte
			var p PromptDefinition
			if e = rows.Scan(&raw); e != nil {
				rows.Close()
				return nil, e
			}
			if e = json.Unmarshal(raw, &p); e != nil {
				rows.Close()
				return nil, e
			}
			list[i].Versions = append(list[i].Versions, p)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, e
		}
	}
	return list, nil
}
func (r *Repository) PromptReceipt(ctx context.Context, workspace, project, id string) (PromptReceipt, error) {
	var out PromptReceipt
	var raw []byte
	e := r.Pool.QueryRow(ctx, `SELECT result FROM runtime_prompt_commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, workspace, project).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, e
}
func (r *Repository) PromptPreview(ctx context.Context, workspace, project, id string) (PromptPreview, error) {
	var p PromptPreview
	var raw []byte
	e := r.Pool.QueryRow(ctx, `SELECT payload FROM runtime_prompt_previews WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, workspace, project).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &p)
	}
	return p, e
}
func (r *Repository) SavePromptPreview(ctx context.Context, p PromptPreview) (PromptPreview, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return p, e
	}
	defer tx.Rollback(ctx)
	if e = promptWriteAuthority(ctx, tx, p.Scope); e != nil {
		return p, e
	}
	var hash string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT input_hash,payload FROM runtime_prompt_previews WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, p.ID, p.Scope.WorkspaceID, p.Scope.ProjectID).Scan(&hash, &raw)
	if e == nil {
		if hash != p.InputDigest {
			return p, &RuntimeError{"IDEMPOTENCY_CONFLICT", "此预览身份已属于另一份输入"}
		}
		e = json.Unmarshal(raw, &p)
		return p, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return p, e
	}
	if p.Ready {
		if e = r.lockPromptSources(ctx, tx, p.Scope, p.Sources); e != nil {
			return p, e
		}
		run := Run{Scope: p.Scope, Modality: p.Prompt.Modality, Brief: p.Brief, ReferenceInputs: p.References, ReferenceModel: p.Capability.Model}
		if p.Brief != nil {
			run.ExpectedBriefDigest = ReferenceBriefDigest(*p.Brief)
		}
		if e = r.checkBriefTx(ctx, tx, run); e != nil {
			return p, e
		}
		if len(p.References) > 0 {
			if e = r.checkPinnedReferencesTx(ctx, tx, run); e != nil {
				return p, e
			}
		}
	}
	p.CreatedAt = time.Now().UTC()
	_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_previews(id,workspace_id,project_id,branch_id,actor_id,input_hash,payload) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.ID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID, p.Scope.ActorID, p.InputDigest, marshal(p))
	if e != nil {
		return p, e
	}
	return p, tx.Commit(ctx)
}
func (r *Repository) ExecutePromptCommand(ctx context.Context, scope Scope, c PromptCommand) (PromptReceipt, error) {
	out := PromptReceipt{}
	if !promptIdentityValid(c.ID) || !promptIdentityValid(c.DefinitionID) || c.ProjectID != scope.ProjectID {
		return out, &RuntimeError{"PROMPT_ID_INVALID", "提交和模板需要稳定UUID及当前项目"}
	}
	if c.Kind != "draft.save" && c.Kind != "version.publish" && c.Kind != "default.set" {
		return out, &RuntimeError{"PROMPT_COMMAND_UNSUPPORTED", "仅支持保存草稿、发布新版本和显式设置默认"}
	}
	payloadHash := imageHash(marshal(c))
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	// Serialize a logical command before consulting its receipt; duplicate delivery
	// never allocates another revision.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "prompt-command:"+c.ID); e != nil {
		return out, e
	}
	var raw []byte
	var hash, actor string
	e = tx.QueryRow(ctx, `SELECT result,payload_hash,actor_id FROM runtime_prompt_commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, c.ID, scope.WorkspaceID, scope.ProjectID).Scan(&raw, &hash, &actor)
	if e == nil {
		if hash != payloadHash || actor != scope.ActorID {
			return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原提交身份不能用于另一份内容"}
		}
		e = json.Unmarshal(raw, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = promptWriteAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if c.Kind == "draft.save" && c.ExpectedHeadRevision == 0 {
		_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_definitions(id,workspace_id,project_id) VALUES($1,$2,$3) ON CONFLICT(id) DO NOTHING`, c.DefinitionID, scope.WorkspaceID, scope.ProjectID)
		if e != nil {
			return out, e
		}
	}
	record, e := scanPromptRecord(tx.QueryRow(ctx, `SELECT `+promptRecordColumns+` FROM runtime_prompt_definitions WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR UPDATE`, c.DefinitionID, scope.WorkspaceID, scope.ProjectID))
	if e != nil {
		return out, e
	}
	out = PromptReceipt{ID: c.ID, Kind: c.Kind, ActorID: scope.ActorID, PayloadHash: payloadHash, DefinitionID: c.DefinitionID, HeadRevision: record.HeadRevision, DefaultRevision: record.DefaultRevision, MetadataRevision: record.MetadataRevision}
	if c.Kind == "default.set" {
		if record.MetadataRevision != c.ExpectedMetadataRevision || string(marshal(record.DefaultRevision)) != string(marshal(c.ExpectedDefaultRevision)) {
			return out, &RuntimeError{"PROMPT_DEFAULT_CONFLICT", "新任务默认已变化；你的目标保留，需重新核对后明确确认"}
		}
		var status string
		if e = tx.QueryRow(ctx, `SELECT status FROM runtime_prompt_revisions WHERE id=$1 AND revision=$2 AND workspace_id=$3 AND project_id=$4`, c.DefinitionID, c.Revision, scope.WorkspaceID, scope.ProjectID).Scan(&status); e != nil {
			return out, e
		}
		if status != "published" {
			return out, &RuntimeError{"PROMPT_NOT_PUBLISHED", "默认只能指向已发布版本"}
		}
		out.DefaultRevision = &c.Revision
		out.MetadataRevision++
		_, e = tx.Exec(ctx, `UPDATE runtime_prompt_definitions SET default_revision=$2,metadata_revision=$3,updated_at=now() WHERE id=$1`, c.DefinitionID, c.Revision, out.MetadataRevision)
	} else {
		if record.HeadRevision != c.ExpectedHeadRevision {
			return out, &RuntimeError{"PROMPT_HEAD_CONFLICT", "模板已有新修订；本机稿保留，核对后另存新版本"}
		}
		var p PromptDefinition
		if c.Kind == "draft.save" {
			if c.Prompt == nil {
				return out, &RuntimeError{"PROMPT_REQUIRED", "缺少草稿内容"}
			}
			p = sanitizeAuthoredPrompt(*c.Prompt)
			p.Status = "draft"
			if strings.TrimSpace(p.Title) == "" {
				return out, &RuntimeError{"PROMPT_TITLE_REQUIRED", "填写模板名称"}
			}
			if len(marshal(p)) > 128<<10 {
				return out, &RuntimeError{"PROMPT_TOO_LARGE", "模板超过128KiB存储限制"}
			}
			for _, section := range p.Sections {
				if section.Role != "user" && section.Role != "assistant" {
					return out, &RuntimeError{"UNTRUSTED_INSTRUCTION", "作者不能声明系统或工具权限"}
				}
			}
		} else {
			if e = tx.QueryRow(ctx, `SELECT definition FROM runtime_prompt_revisions WHERE id=$1 AND revision=$2 AND workspace_id=$3 AND project_id=$4 AND status='draft'`, c.DefinitionID, c.Revision, scope.WorkspaceID, scope.ProjectID).Scan(&raw); e != nil {
				return out, e
			}
			if e = json.Unmarshal(raw, &p); e != nil {
				return out, e
			}
			var preview PromptPreview
			if e = tx.QueryRow(ctx, `SELECT payload FROM runtime_prompt_previews WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, c.PreviewID, scope.WorkspaceID, scope.ProjectID).Scan(&raw); e != nil {
				return out, e
			}
			if e = json.Unmarshal(raw, &preview); e != nil {
				return out, e
			}
			if !preview.Ready || promptContentHash(p) != promptContentHash(preview.Prompt) {
				return out, &RuntimeError{"PROMPT_PREVIEW_CONFLICT", "保存的草稿与通过的冻结编译不一致，请重新编译"}
			}
			checks := PromptCompilerChecks(preview.Prompt, preview.Goal, preview.Resolved, preview.Memories)
			for _, check := range checks {
				if !check.Passed {
					return out, &RuntimeError{"PROMPT_CHECK_FAILED", "实际正常/缺项编译测试未通过"}
				}
			}
			if e = r.lockPromptSources(ctx, tx, preview.Scope, preview.Sources); e != nil {
				return out, e
			}
			preview.Scope.ActorID = scope.ActorID
			run := Run{Scope: preview.Scope, Modality: preview.Prompt.Modality, Brief: preview.Brief, ReferenceInputs: preview.References, ReferenceModel: preview.Capability.Model}
			if preview.Brief != nil {
				run.ExpectedBriefDigest = ReferenceBriefDigest(*preview.Brief)
			}
			if e = r.checkBriefTx(ctx, tx, run); e != nil {
				return out, e
			}
			if len(preview.References) > 0 {
				if e = r.checkPinnedReferencesTx(ctx, tx, run); e != nil {
					return out, e
				}
			}
			p.Status = "published"
		}
		p.ID = c.DefinitionID
		p.Version = record.HeadRevision + 1
		_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_revisions(id,revision,workspace_id,project_id,actor_id,status,definition) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.ID, p.Version, scope.WorkspaceID, scope.ProjectID, scope.ActorID, p.Status, marshal(p))
		if e != nil {
			return out, e
		}
		out.Revision = p.Version
		out.HeadRevision = p.Version
		_, e = tx.Exec(ctx, `UPDATE runtime_prompt_definitions SET head_revision=$2,updated_at=now() WHERE id=$1`, p.ID, p.Version)
	}
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_commands(id,workspace_id,project_id,actor_id,kind,payload_hash,result) VALUES($1,$2,$3,$4,$5,$6,$7)`, c.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, c.Kind, payloadHash, marshal(out))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
