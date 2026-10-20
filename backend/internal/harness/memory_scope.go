package harness

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func memoryInvalid(s string) error     { return &RuntimeError{"MEMORY_INPUT_INVALID", s} }
func memoryUnavailable(s string) error { return &RuntimeError{"MEMORY_SOURCE_UNAVAILABLE", s} }
func memoryIDs(ids []string, max int) bool {
	if ids == nil || len(ids) > max {
		return false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !domain.ValidProjectRecipeID(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func memoryContains(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
func memoryRole(m MemoryEntry) string {
	if m.Context != nil {
		return m.Context.Role
	}
	return m.Kind
}
func memoryMandatory(role string) bool {
	return role == "fact-index" || role == "hard-constraint" || role == "rejected-direction"
}
func memoryReadAuthority(ctx context.Context, tx pgx.Tx, workspace, project, actor string) error {
	var role string
	e := tx.QueryRow(ctx, `SELECT m.role FROM projects p JOIN memberships m ON m.workspace_id::text=p.workspace_id::text WHERE p.id::text=$1 AND p.workspace_id::text=$2 AND m.user_id::text=$3 AND m.disabled_at IS NULL FOR SHARE OF p,m`, project, workspace, actor).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) {
		return &RuntimeError{"AUTH_REVOKED", "当前身份不能读取本项目记忆记录"}
	}
	if e != nil {
		return e
	}
	if role != "owner" && role != "editor" && role != "reviewer" && role != "viewer" {
		return &RuntimeError{"AUTH_REVOKED", "当前身份不能读取本项目记忆记录"}
	}
	return nil
}
func memoryBranchEntities(ctx context.Context, tx pgx.Tx, workspace, project, branch string, entities []string) error {
	if !domain.ValidProjectRecipeID(branch) || !memoryIDs(entities, 100) {
		return memoryInvalid("明确当前分支与至多100个唯一实体ID，不以同名猜测对象")
	}
	var exists bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM branches WHERE id::text=$1 AND project_id::text=$2 AND workspace_id::text=$3)`, branch, project, workspace).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return memoryUnavailable("当前分支不存在于本项目")
	}
	for _, id := range entities {
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id::text=$1 AND project_id::text=$2 AND branch_id::text=$3 AND workspace_id::text=$4)`, id, project, branch, workspace).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return memoryUnavailable("指定实体不存在于当前分支")
		}
	}
	return nil
}
func memoryStory(ctx context.Context, tx pgx.Tx, project, branch, id string, revision int64, scenes []string) error {
	if !domain.ValidProjectRecipeID(id) || revision < 1 || !memoryIDs(scenes, 1000) || len(scenes) == 0 {
		return memoryInvalid("场景语境须绑定已保存的剧本版本与明确场景ID集合")
	}
	var current int64
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT revision,document FROM script_documents WHERE id::text=$1 AND project_id::text=$2 AND branch_id::text=$3`, id, project, branch).Scan(&current, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return memoryUnavailable("场景语境来源不存在")
	}
	if e != nil {
		return e
	}
	if current != revision {
		return memoryUnavailable("场景语境剧本版本已变化")
	}
	var doc domain.ScriptDocument
	if e = decodeMemoryValue(raw, &doc); e != nil {
		return e
	}
	for _, id := range scenes {
		found := false
		for _, s := range doc.Scenes {
			if s.ID == id {
				found = true
				break
			}
		}
		if !found {
			return memoryUnavailable("指定场景不属于固定剧本版本")
		}
	}
	return nil
}
func validateMemoryContext(ctx context.Context, tx pgx.Tx, m *MemoryEntry) error {
	c := m.Context
	if c == nil {
		return nil
	}
	if c.SchemaVersion != 1 || !memoryIDs(c.EntityIDs, 100) || !memoryIDs(c.Overrides, 20) || c.SourcePins == nil || len(c.SourcePins) > 8 {
		return memoryInvalid("记忆context版本、对象或来源集合无效")
	}
	if c.Role != "preference" && c.Role != "lesson" && c.Role != "reference" && !memoryMandatory(c.Role) {
		return memoryInvalid("不支持的记忆角色")
	}
	if c.Role == "preference" && m.Kind != "preference" || c.Role == "lesson" && m.Kind != "lesson" || (c.Role == "reference" || memoryMandatory(c.Role)) && m.Kind != "reference" {
		return memoryInvalid("记忆角色必须与已有分类一致；事实仅为领域引用索引")
	}
	if c.ValidUntil != nil && (c.ValidUntil.IsZero() || !c.ValidUntil.After(time.Now())) {
		return memoryInvalid("有效期须明确位于将来")
	}
	if c.BranchID == nil {
		if len(c.EntityIDs) > 0 || c.StoryScope != nil || len(c.SourcePins) > 0 {
			return memoryInvalid("对象、场景和领域来源必须固定分支")
		}
	} else {
		if e := memoryBranchEntities(ctx, tx, m.WorkspaceID, m.ProjectID, *c.BranchID, c.EntityIDs); e != nil {
			return e
		}
	}
	if c.StoryScope != nil {
		if e := memoryStory(ctx, tx, m.ProjectID, *c.BranchID, c.StoryScope.ScriptDocumentID, c.StoryScope.ScriptRevision, c.StoryScope.SceneIDs); e != nil {
			return e
		}
	}
	if memoryMandatory(c.Role) {
		if len(c.SourcePins) != 1 {
			return memoryInvalid("每条事实或约束索引只固定一个真实领域来源")
		}
		v, e := resolveMemorySource(ctx, tx, m.WorkspaceID, m.ProjectID, *c.BranchID, c.SourcePins[0], true)
		if e != nil {
			return e
		}
		if v.Role != c.Role {
			return memoryInvalid("来源实际类型不支持此事实或约束角色")
		}
		for _, id := range v.EntityIDs {
			if !memoryContains(c.EntityIDs, id) {
				return memoryInvalid("领域来源对象必须显式包含在记忆作用域")
			}
		}
		m.Value = v.Value
		m.Source = "domain:" + v.Pin.Kind + ":" + v.Pin.ID + "#" + v.Pin.PartID
	} else if len(c.SourcePins) > 0 {
		return memoryInvalid("普通偏好、经验和参考不伪装为领域事实索引")
	}
	if len(c.Overrides) > 0 {
		if c.Role != "preference" || c.BranchID == nil && len(c.EntityIDs) == 0 && c.StoryScope == nil {
			return memoryInvalid("只有明确更窄的软偏好可以声明临时覆盖")
		}
		for _, id := range c.Overrides {
			var other MemoryEntry
			var raw []byte
			e := tx.QueryRow(ctx, `SELECT id,kind,predicate,status,context FROM runtime_memories WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, id, m.WorkspaceID, m.ProjectID).Scan(&other.ID, &other.Kind, &other.Predicate, &other.Status, &raw)
			if errors.Is(e, pgx.ErrNoRows) {
				return memoryUnavailable("被覆盖偏好不存在于本项目")
			}
			if e != nil {
				return e
			}
			if raw != nil {
				if e = decodeMemoryValue(raw, &other.Context); e != nil {
					return e
				}
			}
			if other.Kind != "preference" || other.Predicate != m.Predicate || memoryRole(other) != "preference" || id == m.ID || !memoryNarrower(c, other.Context) {
				return memoryInvalid("临时覆盖必须指向同维度且严格更宽的软偏好，不能改写事实或硬约束")
			}
		}
	}
	if utf8.RuneCountInString(m.Value) > 8000 || utf8.RuneCountInString(m.Predicate) > 200 {
		return memoryInvalid("记忆维度最多200字，内容最多8000字")
	}
	return nil
}
func memoryNarrower(a, b *MemoryContextV1) bool {
	if a == nil {
		return false
	}
	if b == nil {
		return a.BranchID != nil || len(a.EntityIDs) > 0 || a.StoryScope != nil
	}
	strict := false
	if b.BranchID != nil {
		if a.BranchID == nil || *a.BranchID != *b.BranchID {
			return false
		}
	} else if a.BranchID != nil {
		strict = true
	}
	if len(b.EntityIDs) > 0 {
		if len(a.EntityIDs) == 0 {
			return false
		}
		for _, id := range a.EntityIDs {
			if !memoryContains(b.EntityIDs, id) {
				return false
			}
		}
		if len(a.EntityIDs) < len(b.EntityIDs) {
			strict = true
		}
	} else if len(a.EntityIDs) > 0 {
		strict = true
	}
	if b.StoryScope != nil {
		if a.StoryScope == nil || a.StoryScope.ScriptDocumentID != b.StoryScope.ScriptDocumentID || a.StoryScope.ScriptRevision != b.StoryScope.ScriptRevision {
			return false
		}
		for _, id := range a.StoryScope.SceneIDs {
			if !memoryContains(b.StoryScope.SceneIDs, id) {
				return false
			}
		}
		if len(a.StoryScope.SceneIDs) < len(b.StoryScope.SceneIDs) {
			strict = true
		}
	} else if a.StoryScope != nil {
		strict = true
	}
	return strict
}
func memoryScopeCode(c *MemoryContextV1, in MemoryRetrievalRequestV1, now time.Time) string {
	if c == nil {
		return ""
	}
	if c.BranchID != nil && *c.BranchID != in.BranchID {
		return "BRANCH_MISMATCH"
	}
	if len(c.EntityIDs) > 0 {
		match := false
		for _, id := range c.EntityIDs {
			if memoryContains(in.EntityIDs, id) {
				match = true
			}
		}
		if !match {
			return "ENTITY_MISMATCH"
		}
	}
	if c.StoryScope != nil {
		if in.StoryPoint == nil {
			return "STORY_POINT_REQUIRED"
		}
		s := c.StoryScope
		p := in.StoryPoint
		if s.ScriptDocumentID != p.ScriptDocumentID || s.ScriptRevision != p.ScriptRevision || !memoryContains(s.SceneIDs, p.SceneID) {
			return "STORY_SCOPE_MISMATCH"
		}
	}
	if c.ValidUntil != nil && !now.Before(*c.ValidUntil) {
		return "EXPIRED"
	}
	return ""
}

// Deterministic lexical evidence, not an embedding or a guessed story clock.
func memoryTerms(query string) []string {
	out := []string{}
	add := func(v string) {
		if v != "" && !memoryContains(out, v) {
			out = append(out, v)
		}
	}
	for _, term := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }) {
		add(term)
		han := []rune{}
		flush := func() {
			for i := 0; i+1 < len(han); i++ {
				add(string(han[i : i+2]))
			}
			han = nil
		}
		for _, r := range term {
			if unicode.Is(unicode.Han, r) {
				han = append(han, r)
			} else {
				flush()
			}
		}
		flush()
	}
	return out
}
