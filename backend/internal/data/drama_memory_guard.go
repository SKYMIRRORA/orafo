package data

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type dramaMemoryGuardBinding struct {
	KnowledgeInvalidated    bool `json:"knowledgeInvalidated"`
	KnowledgePayloadDeleted bool `json:"knowledgePayloadDeleted"`
	KnowledgeSelections     []struct {
		SchemaVersion int `json:"schemaVersion"`
		Pin           struct {
			ID     string `json:"id"`
			Digest string `json:"digest"`
		} `json:"pin"`
		Entries []KnowledgeReference `json:"entries"`
	} `json:"knowledgeSelections"`
	MemoryInvalidated    bool `json:"memoryInvalidated"`
	MemoryPayloadDeleted bool `json:"memoryPayloadDeleted"`
	MemorySelections     []struct {
		SchemaVersion int `json:"schemaVersion"`
		Pin           struct {
			ID     string `json:"id"`
			Digest string `json:"digest"`
		} `json:"pin"`
		ScopeDigest string `json:"scopeDigest"`
		Entries     []struct {
			MemoryID    string `json:"memoryId"`
			Revision    int64  `json:"revision"`
			ValueSHA256 string `json:"valueSHA256"`
		} `json:"entries"`
	} `json:"memorySelections"`
}

// Adoption repeats the narrow first-batch soft-memory checks in the canonical
// transaction. It does not import Runtime, interpret hard sources, or authorize
// a new model call. The original current binding flags are never inferred from
// a report's wording.
func validateDramaMemoryGuardTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, target string, raw json.RawMessage) error {
	var b dramaMemoryGuardBinding
	if json.Unmarshal(raw, &b) != nil {
		return dramaAdoptionError("drama_memory_invalid", "原制作记忆绑定无法核对")
	}
	if err := validateDramaKnowledgeGuardTx(ctx, tx, p, project, branch, target, b); err != nil {
		return err
	}
	if b.MemoryPayloadDeleted {
		return dramaAdoptionError("drama_memory_payload_deleted", "制作记忆已遗忘，仅可查看原记录元信息")
	}
	if b.MemoryInvalidated {
		return dramaAdoptionError("drama_memory_invalidated", "制作记忆已变化；须明确重新查询，不自动替换旧候选")
	}
	for _, s := range b.MemorySelections {
		if s.SchemaVersion != 1 || s.Pin.ID == "" || len(s.Pin.Digest) != 64 || len(s.ScopeDigest) != 64 {
			return dramaAdoptionError("drama_memory_invalid", "检索原pin身份不完整")
		}
		var retrieval json.RawMessage
		var deleted bool
		if e := tx.QueryRow(ctx, `SELECT payload,payload_deleted FROM runtime_memory_retrievals WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4 FOR SHARE`, s.Pin.ID, p.WorkspaceID, project, p.UserID).Scan(&retrieval, &deleted); e != nil {
			return e
		}
		var r struct {
			Digest         string `json:"digest"`
			ScopeDigest    string `json:"scopeDigest"`
			State          string `json:"state"`
			PayloadDeleted bool   `json:"payloadDeleted"`
			Scope          struct {
				BranchID  string   `json:"branchId"`
				EntityIDs []string `json:"entityIds"`
			} `json:"scope"`
			Selected []struct {
				ID       string `json:"id"`
				Revision int64  `json:"revision"`
				Value    string `json:"value"`
			} `json:"selected"`
		}
		if deleted || json.Unmarshal(retrieval, &r) != nil || r.PayloadDeleted || r.State != "ready" || r.Digest != s.Pin.Digest || r.ScopeDigest != s.ScopeDigest || r.Scope.BranchID != branch || len(r.Scope.EntityIDs) != 1 || r.Scope.EntityIDs[0] != target || len(r.Selected) != len(s.Entries) {
			return dramaAdoptionError("drama_memory_invalid", "原检索已失效、遗忘或不属于当前采用范围")
		}
		selected := map[string]struct {
			revision int64
			hash     string
		}{}
		for _, m := range r.Selected {
			selected[m.ID] = struct {
				revision int64
				hash     string
			}{m.Revision, Hash(m.Value)}
		}
		seen := map[string]bool{}
		for _, entry := range s.Entries {
			old, ok := selected[entry.MemoryID]
			if !ok || seen[entry.MemoryID] || old.revision != entry.Revision || old.hash != entry.ValueSHA256 {
				return dramaAdoptionError("drama_memory_invalid", "原检索选择摘要与固定条目不同")
			}
			seen[entry.MemoryID] = true
			var revision int64
			var kind, status, value string
			var context json.RawMessage
			if e := tx.QueryRow(ctx, `SELECT revision,kind,status,value,context FROM runtime_memories WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, entry.MemoryID, p.WorkspaceID, project).Scan(&revision, &kind, &status, &value, &context); e != nil {
				return e
			}
			if revision != entry.Revision || status != "confirmed" || (kind != "preference" && kind != "lesson") || Hash(value) != entry.ValueSHA256 {
				return dramaAdoptionError("drama_memory_invalidated", "所用记忆已更改、停用或撤回确认")
			}
			if len(context) > 0 && string(context) != "null" {
				var c struct {
					SchemaVersion int               `json:"schemaVersion"`
					Role          string            `json:"role"`
					BranchID      *string           `json:"branchId"`
					EntityIDs     []string          `json:"entityIds"`
					StoryScope    json.RawMessage   `json:"storyScope"`
					SourcePins    []json.RawMessage `json:"sourcePins"`
					ValidUntil    *time.Time        `json:"validUntil"`
				}
				if json.Unmarshal(context, &c) != nil || c.SchemaVersion != 1 || c.Role != kind || len(c.SourcePins) > 0 || len(c.StoryScope) > 0 && string(c.StoryScope) != "null" || c.BranchID != nil && *c.BranchID != branch || c.ValidUntil != nil && !c.ValidUntil.After(time.Now()) {
					return dramaAdoptionError("drama_memory_invalidated", "所用记忆作用域、软角色或有效期限已变化")
				}
				if len(c.EntityIDs) > 0 {
					found := false
					for _, id := range c.EntityIDs {
						if id == target {
							found = true
						}
					}
					if !found {
						return dramaAdoptionError("drama_memory_invalidated", "所用记忆不属于本目标")
					}
				}
			}
		}
	}
	return nil
}
func dramaMemoryReportDeleted(raw json.RawMessage) bool {
	var v struct {
		MemoryPayloadDeleted    bool `json:"memoryPayloadDeleted"`
		KnowledgePayloadDeleted bool `json:"knowledgePayloadDeleted"`
		PayloadDeleted          bool `json:"payloadDeleted"`
	}
	return json.Unmarshal(raw, &v) == nil && (v.MemoryPayloadDeleted || v.KnowledgePayloadDeleted || v.PayloadDeleted)
}
func dramaMemoryReceiptDeletedTx(ctx context.Context, tx pgx.Tx, plan, artifact string) (bool, error) {
	var raw json.RawMessage
	e := tx.QueryRow(ctx, `SELECT b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=a.task_id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2`, artifact, plan).Scan(&raw)
	if e != nil {
		return false, e
	}
	var b dramaMemoryGuardBinding
	if json.Unmarshal(raw, &b) != nil {
		return false, dramaAdoptionError("drama_memory_invalid", "原绑定无法读取")
	}
	return b.MemoryPayloadDeleted || b.KnowledgePayloadDeleted, nil
}
func validateDramaAdoptionMemoryTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, target, task string, generation int) error {
	var raw json.RawMessage
	if e := tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task, generation).Scan(&raw); e != nil {
		return e
	}
	return validateDramaMemoryGuardTx(ctx, tx, p, project, branch, target, raw)
}

// Current knowledge eligibility is also used by the read-only adoptability view.
func validateDramaKnowledgeGuardTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, target string, b dramaMemoryGuardBinding) error {
	if b.KnowledgePayloadDeleted {
		return dramaAdoptionError("drama_knowledge_payload_deleted", "知识输入已撤回或改版，仅可查看原记录元信息")
	}
	if b.KnowledgeInvalidated {
		return dramaAdoptionError("drama_knowledge_invalidated", "固定知识或许可已变化，须重新明确选用")
	}
	for _, selected := range b.KnowledgeSelections {
		if selected.SchemaVersion != 1 || !domain.ValidID(selected.Pin.ID) || !domain.ValidSHA256(selected.Pin.Digest) {
			return dramaAdoptionError("drama_knowledge_invalid", "原知识预览pin身份不完整")
		}
		var refs json.RawMessage
		var digest string
		var invalidated, deleted bool
		var maxEntries, maxCharacters int
		if e := tx.QueryRow(ctx, `SELECT refs,preview_digest,invalidated,payload_deleted,max_entries,max_characters FROM drama_knowledge_previews WHERE command_id=$1 AND workspace_id=$2 AND actor_id=$3 AND project_id=$4 AND branch_id=$5 AND target_object_id=$6 FOR SHARE`, selected.Pin.ID, p.WorkspaceID, p.UserID, project, branch, target).Scan(&refs, &digest, &invalidated, &deleted, &maxEntries, &maxCharacters); e != nil {
			return e
		}
		var original []KnowledgeReference
		if json.Unmarshal(refs, &original) != nil || invalidated || deleted || digest != selected.Pin.Digest || len(original) != len(selected.Entries) {
			return dramaAdoptionError("drama_knowledge_invalidated", "原知识预览失效或不属于当前采用范围")
		}
		for i := range original {
			if original[i] != selected.Entries[i] {
				return dramaAdoptionError("drama_knowledge_invalid", "知识选择不是原预览的完整固定组")
			}
		}
		if _, e := ReadKnowledgeReferencesTx(ctx, tx, p, original, maxEntries, maxCharacters); e != nil {
			return e
		}
	}
	return nil
}
