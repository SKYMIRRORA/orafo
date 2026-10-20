package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const memoryRetrievalAlgorithm = "scoped-memory-v1"
const memorySQLScopeFilter = `(context IS NULL OR ((context->>'branchId' IS NULL OR context->>'branchId'=$3) AND (jsonb_array_length(context->'entityIds')=0 OR context->'entityIds' ?| $4::text[])))`

func validateMemoryRetrievalInput(in MemoryRetrievalRequestV1) error {
	if in.SchemaVersion != 1 || !domain.ValidProjectRecipeID(in.ID) || !domain.ValidProjectRecipeID(in.ProjectID) || !domain.ValidProjectRecipeID(in.BranchID) || !memoryIDs(in.EntityIDs, 100) || in.MaxEntries < 1 || in.MaxEntries > 100 || in.MaxCharacters < 1 || in.MaxCharacters > 24000 || utf8.RuneCountInString(in.Query) > 4000 || in.Predicates == nil || len(in.Predicates) > 40 || in.Kinds == nil || len(in.Kinds) > 3 {
		return memoryInvalid("检索须有固定身份、当前分支对象和有限明确的查询预算")
	}
	seen := map[string]bool{}
	for _, k := range in.Kinds {
		if k != "preference" && k != "lesson" && k != "reference" || seen[k] {
			return memoryInvalid("记忆分类无效或重复")
		}
		seen[k] = true
	}
	seen = map[string]bool{}
	for _, p := range in.Predicates {
		key := strings.ToLower(strings.TrimSpace(p))
		if key == "" || len([]rune(p)) > 200 || seen[key] {
			return memoryInvalid("查询维度须唯一且非空")
		}
		seen[key] = true
	}
	if in.RunID != "" && (!domain.ValidProjectRecipeID(in.RunID) || in.Step < 1 || in.Step > 32) || in.RunID == "" && in.Step != 0 {
		return memoryInvalid("步骤检索须固定原Run及step；手动查询不冒称已用于制作")
	}
	return nil
}
func memoryRetrievalHash(scope MemoryRetrievalScopeV1, in MemoryRetrievalRequestV1) string {
	return imageHash(marshal(map[string]any{"scope": scope, "request": in}))
}
func retrievalDigest(v MemoryRetrievalV1) string { v.Digest = ""; return imageHash(marshal(v)) }
func memoryRelevance(m MemoryEntry, in MemoryRetrievalRequestV1) (int, string) {
	if memoryMandatory(memoryRole(m)) {
		return 1000, "REQUIRED_SCOPED_SOURCE"
	}
	if len(in.Kinds) > 0 && !memoryContains(in.Kinds, m.Kind) {
		return 0, "KIND_NOT_REQUESTED"
	}
	for _, p := range in.Predicates {
		if strings.EqualFold(strings.TrimSpace(p), strings.TrimSpace(m.Predicate)) {
			return 300, "EXPLICIT_PREDICATE"
		}
	}
	body := strings.ToLower(m.Predicate + " " + m.Value)
	score := 0
	for _, term := range memoryTerms(in.Query) {
		if strings.Contains(body, term) {
			score += 10
		}
		if strings.Contains(strings.ToLower(m.Predicate), term) {
			score += 20
		}
	}
	if score == 0 {
		return 0, "NOT_RELEVANT"
	}
	return score, "QUERY_MATCH"
}
func (r *Repository) RetrieveMemories(ctx context.Context, scope Scope, in MemoryRetrievalRequestV1) (MemoryRetrievalV1, error) {
	var out MemoryRetrievalV1
	if e := validateMemoryRetrievalInput(in); e != nil {
		return out, e
	}
	if scope.ProjectID != in.ProjectID || scope.BranchID != in.BranchID {
		return out, memoryInvalid("查询的项目分支须与调用范围一致")
	}
	rs := MemoryRetrievalScopeV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: in.BranchID, ActorID: scope.ActorID, EntityIDs: append([]string{}, in.EntityIDs...), StoryPoint: in.StoryPoint}
	hash := memoryRetrievalHash(rs, in)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return out, e
	}
	if e = lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "memory-retrieval:"+in.ID); e != nil {
		return out, e
	}
	var oldRaw []byte
	var oldHash, workspace, project, actor string
	e = tx.QueryRow(ctx, `SELECT payload,request_hash,workspace_id,project_id,actor_id FROM runtime_memory_retrievals WHERE id=$1`, in.ID).Scan(&oldRaw, &oldHash, &workspace, &project, &actor)
	if e == nil {
		if workspace != scope.WorkspaceID || project != scope.ProjectID || actor != scope.ActorID || oldHash != hash {
			return out, &RuntimeError{"MEMORY_RETRIEVAL_CONFLICT", "原检索身份已用于不同的请求；请保留原记录"}
		}
		if e = json.Unmarshal(oldRaw, &out); e != nil {
			return out, e
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = memoryBranchEntities(ctx, tx, scope.WorkspaceID, scope.ProjectID, in.BranchID, in.EntityIDs); e != nil {
		return out, e
	}
	if in.StoryPoint != nil {
		p := in.StoryPoint
		if e = memoryStory(ctx, tx, scope.ProjectID, in.BranchID, p.ScriptDocumentID, p.ScriptRevision, []string{p.SceneID}); e != nil {
			return out, e
		}
	}
	if in.RunID != "" {
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT data FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4`, in.RunID, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&raw); e != nil {
			return out, e
		}
		var run Run
		if e = json.Unmarshal(raw, &run); e != nil {
			return out, e
		}
		if run.Scope.BranchID != in.BranchID {
			return out, memoryInvalid("原Run分支不同")
		}
		for _, id := range in.EntityIDs {
			if !memoryContains(run.Scope.ObjectIDs, id) {
				return out, memoryInvalid("检索对象超出原Run冻结范围")
			}
		}
		if run.FilmSelection != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil {
			return out, memoryInvalid("专门制作契约未授权隐式项目记忆")
		}
	}
	now := time.Now().UTC()
	out = MemoryRetrievalV1{SchemaVersion: 1, Kind: "memory-retrieval", ID: in.ID, Scope: rs, Request: &in, RequestHash: hash, Algorithm: memoryRetrievalAlgorithm, State: "ready", Decisions: []MemoryDecisionV1{}, Selected: []MemoryEntry{}, BlockingCodes: []string{}, FilteredCounts: map[string]int{}, CreatedAt: now}
	// Scope SQL is evaluated before material rows are read/ranked. Unrelated
	// branch/object contents and identities are never copied into this record.
	const scopeFilter = memorySQLScopeFilter
	var filtered int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_memories WHERE workspace_id=$1 AND project_id=$2 AND status<>'deleted' AND NOT `+scopeFilter, scope.WorkspaceID, scope.ProjectID, in.BranchID, in.EntityIDs).Scan(&filtered); e != nil {
		return out, e
	}
	out.FilteredCounts["OUTSIDE_BRANCH_OR_ENTITY"] = filtered
	rows, e := tx.Query(ctx, `SELECT id,workspace_id,project_id,actor_id,kind,predicate,value,source,status,revision,supersedes,created_at,context,confirmed_by,reviewed_at FROM runtime_memories WHERE workspace_id=$1 AND project_id=$2 AND status<>'deleted' AND `+scopeFilter+` ORDER BY id LIMIT 2001 FOR SHARE`, scope.WorkspaceID, scope.ProjectID, in.BranchID, in.EntityIDs)
	if e != nil {
		return out, e
	}
	candidates := []MemoryEntry{}
	for rows.Next() {
		var m MemoryEntry
		var raw []byte
		if e = rows.Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.ActorID, &m.Kind, &m.Predicate, &m.Value, &m.Source, &m.Status, &m.Revision, &m.Supersedes, &m.CreatedAt, &raw, &m.ConfirmedBy, &m.ReviewedAt); e != nil {
			rows.Close()
			return out, e
		}
		if raw != nil {
			if e = json.Unmarshal(raw, &m.Context); e != nil {
				rows.Close()
				return out, e
			}
		}
		candidates = append(candidates, m)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(candidates) > 2000 {
		return out, &RuntimeError{"MEMORY_SCOPE_TOO_LARGE", "范围内记忆超过2000条，请明确更小的对象范围；未按最近100条截断"}
	}
	out.ScopeDigest = memoryCandidateDigest(candidates, in, now)
	eligible := map[string]MemoryEntry{}
	decisionIndex := map[string]int{}
	for _, m := range candidates {
		role := memoryRole(m)
		decision := MemoryDecisionV1{MemoryID: m.ID, Revision: m.Revision, Decision: "excluded", Code: "STATUS_" + strings.ToUpper(m.Status), Role: role}
		code := memoryScopeCode(m.Context, in, now)
		if code != "" {
			out.FilteredCounts[code]++
			continue
		}
		if m.Status == "confirmed" {
			if m.Context != nil && m.Context.StoryScope != nil {
				s := m.Context.StoryScope
				if e = memoryStory(ctx, tx, scope.ProjectID, in.BranchID, s.ScriptDocumentID, s.ScriptRevision, s.SceneIDs); e != nil {
					var re *RuntimeError
					if !errors.As(e, &re) {
						return out, e
					}
					if memoryMandatory(role) {
						out.BlockingCodes = appendUniqueMemory(out.BlockingCodes, "STORY_SOURCE_CHANGED")
					}
					decision.Code = "STORY_SOURCE_CHANGED"
					out.Decisions = append(out.Decisions, decision)
					continue
				}
			}
			if memoryMandatory(role) {
				if m.Context == nil || len(m.Context.SourcePins) != 1 {
					return out, memoryUnavailable("固定来源记录不完整")
				}
				v, err := resolveMemorySource(ctx, tx, scope.WorkspaceID, scope.ProjectID, in.BranchID, m.Context.SourcePins[0], true)
				if err != nil {
					var re *RuntimeError
					if !errors.As(err, &re) {
						return out, err
					}
					decision.Code = "SOURCE_UNAVAILABLE"
					out.BlockingCodes = appendUniqueMemory(out.BlockingCodes, "SOURCE_UNAVAILABLE")
					out.Decisions = append(out.Decisions, decision)
					continue
				}
				outside := false
				for _, id := range v.EntityIDs {
					if !memoryContains(in.EntityIDs, id) {
						outside = true
					}
				}
				if outside {
					out.FilteredCounts["SOURCE_ENTITY_NOT_REQUESTED"]++
					continue
				}
				m.Value = v.Value
				m.Context.SourcePins = []MemorySourcePinV1{v.Pin}
				decision.SourcePins = []MemorySourcePinV1{v.Pin}
			}
			decision.Score, decision.Code = memoryRelevance(m, in)
			if decision.Score > 0 {
				decision.Decision = "candidate"
				decision.ValueSHA256 = imageHash([]byte(m.Value))
				eligible[m.ID] = m
			}
		}
		decisionIndex[m.ID] = len(out.Decisions)
		out.Decisions = append(out.Decisions, decision)
	}
	// Explicit narrower soft preferences affect only this retrieval. The broader
	// record is neither edited nor disabled, and a hard source is never overridden.
	for id, m := range eligible {
		if m.Context == nil {
			continue
		}
		for _, baseID := range m.Context.Overrides {
			base, ok := eligible[baseID]
			if !ok {
				continue
			}
			if m.Kind != "preference" || base.Kind != "preference" || m.Predicate != base.Predicate || !memoryNarrower(m.Context, base.Context) {
				out.BlockingCodes = appendUniqueMemory(out.BlockingCodes, "OVERRIDE_INVALID")
				continue
			}
			d := &out.Decisions[decisionIndex[baseID]]
			d.Decision = "excluded"
			d.Code = "EXPLICIT_LOCAL_OVERRIDE"
			d.OverriddenBy = appendUniqueMemory(d.OverriddenBy, id)
		}
	}
	// Compare claims only for the same actual subject. Same names or different
	// objects never merge, while a project preference still covers current objects.
	groups := map[string][]string{}
	for id, m := range eligible {
		d := out.Decisions[decisionIndex[id]]
		if d.Decision == "excluded" {
			continue
		}
		subjects := in.EntityIDs
		if m.Context != nil && len(m.Context.EntityIDs) > 0 {
			subjects = []string{}
			for _, x := range m.Context.EntityIDs {
				if memoryContains(in.EntityIDs, x) {
					subjects = append(subjects, x)
				}
			}
		}
		if len(subjects) == 0 {
			subjects = []string{"project"}
		}
		for _, subject := range subjects {
			key := subject + ":" + strings.ToLower(strings.TrimSpace(m.Predicate))
			groups[key] = append(groups[key], id)
		}
	}
	for _, ids := range groups {
		if len(ids) < 2 {
			continue
		}
		value := eligible[ids[0]].Value
		conflict := false
		for _, id := range ids[1:] {
			if eligible[id].Value != value {
				conflict = true
			}
		}
		if conflict {
			out.BlockingCodes = appendUniqueMemory(out.BlockingCodes, "FACT_CONFLICT")
			for _, id := range ids {
				d := &out.Decisions[decisionIndex[id]]
				d.Decision = "conflict"
				d.Code = "CONFIRMED_VALUES_CONFLICT"
			}
		}
	}
	ordered := []string{}
	for id := range eligible {
		if out.Decisions[decisionIndex[id]].Decision == "candidate" {
			ordered = append(ordered, id)
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := out.Decisions[decisionIndex[ordered[i]]], out.Decisions[decisionIndex[ordered[j]]]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.MemoryID < b.MemoryID
	})
	chars := 0
	for _, id := range ordered {
		m := eligible[id]
		d := &out.Decisions[decisionIndex[id]]
		size := utf8.RuneCountInString(m.Value) + utf8.RuneCountInString(m.Predicate)
		if len(out.Selected) >= in.MaxEntries || chars+size > in.MaxCharacters {
			d.Decision = "excluded"
			d.Code = "CONTEXT_BUDGET"
			if memoryMandatory(memoryRole(m)) {
				out.BlockingCodes = appendUniqueMemory(out.BlockingCodes, "REQUIRED_CONTEXT_TOO_LARGE")
			}
			continue
		}
		d.Decision = "selected"
		chars += size
		out.Selected = append(out.Selected, m)
	}
	if len(out.BlockingCodes) > 0 {
		out.State = "blocked"
	}
	sort.Strings(out.BlockingCodes)
	for i := range out.Decisions {
		sort.Strings(out.Decisions[i].OverriddenBy)
	}
	out.Digest = retrievalDigest(out)
	ids := []string{}
	for _, d := range out.Decisions {
		ids = append(ids, d.MemoryID)
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_memory_retrievals(id,workspace_id,project_id,actor_id,branch_id,run_id,step,request_hash,payload,memory_ids) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, in.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, in.BranchID, in.RunID, in.Step, hash, marshal(out), marshal(ids))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func appendUniqueMemory(list []string, v string) []string {
	if !memoryContains(list, v) {
		return append(list, v)
	}
	return list
}
func (r *Repository) MemoryRetrieval(ctx context.Context, scope Scope, id string) (MemoryRetrievalV1, error) {
	var out MemoryRetrievalV1
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT payload FROM runtime_memory_retrievals WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&raw)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if scope.BranchID != "" && out.Scope.BranchID != scope.BranchID {
		return MemoryRetrievalV1{}, memoryInvalid("原检索不属于当前分支")
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) ValidateMemoryRetrieval(ctx context.Context, scope Scope, pin MemoryRetrievalPinV1) (MemoryRetrievalV1, error) {
	out, e := r.MemoryRetrieval(ctx, scope, pin.ID)
	if e != nil {
		return out, e
	}
	if out.PayloadDeleted || out.State != "ready" || out.Digest != pin.Digest || retrievalDigest(out) != pin.Digest {
		return out, memoryUnavailable("原检索被阻断、遗忘或完整性不符，未用于新请求")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = validateMemoryRetrievalTx(ctx, tx, scope, out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func validateMemoryRetrievalTx(ctx context.Context, tx pgx.Tx, scope Scope, out MemoryRetrievalV1) error {
	if out.Scope.WorkspaceID != scope.WorkspaceID || out.Scope.ProjectID != scope.ProjectID || out.Scope.ActorID != scope.ActorID || out.Scope.BranchID != scope.BranchID {
		return memoryInvalid("检索与实际步骤的冻结范围不同")
	}
	if e := memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return e
	}
	if e := lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); e != nil {
		return e
	}
	if out.Request == nil {
		return memoryUnavailable("原检索缺少完整请求")
	}
	digest, e := currentMemoryScopeDigest(ctx, tx, scope, *out.Request)
	if e != nil {
		return e
	}
	if out.ScopeDigest == "" || out.ScopeDigest != digest {
		return memoryUnavailable("相关范围的记忆集合已有新增、确认、更正或停用；须重新检索")
	}
	if e := memoryBranchEntities(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.BranchID, out.Scope.EntityIDs); e != nil {
		return e
	}
	if p := out.Scope.StoryPoint; p != nil {
		if e := memoryStory(ctx, tx, scope.ProjectID, scope.BranchID, p.ScriptDocumentID, p.ScriptRevision, []string{p.SceneID}); e != nil {
			return e
		}
	}
	for _, m := range out.Selected {
		var rev int64
		var status string
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT revision,status,context FROM runtime_memories WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, m.ID, scope.WorkspaceID, scope.ProjectID).Scan(&rev, &status, &raw)
		if e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return memoryUnavailable("已选记忆原件不可用")
			}
			return e
		}
		if rev != m.Revision || status != "confirmed" {
			return memoryUnavailable("已选记忆已更正、停用或删除，请重新检索")
		}
		if m.Context != nil {
			if m.Context.ValidUntil != nil && !time.Now().Before(*m.Context.ValidUntil) {
				return memoryUnavailable("已选记忆有效期已结束")
			}
			if memoryMandatory(m.Context.Role) {
				if len(m.Context.SourcePins) != 1 {
					return memoryUnavailable("固定来源记录不完整")
				}
				v, e := resolveMemorySource(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.BranchID, m.Context.SourcePins[0], true)
				if e != nil {
					return e
				}
				if v.Value != m.Value {
					return memoryUnavailable("固定事实值已变化")
				}
			}
		}
	}
	return nil
}

func memoryCandidateDigest(entries []MemoryEntry, in MemoryRetrievalRequestV1, now time.Time) string {
	items := []domain.Row{}
	for _, m := range entries {
		if memoryScopeCode(m.Context, in, now) == "" {
			items = append(items, domain.Row{"id": m.ID, "revision": m.Revision, "status": m.Status})
		}
	}
	sort.Slice(items, func(i, j int) bool { return domain.String(items[i], "id") < domain.String(items[j], "id") })
	return imageHash(marshal(items))
}
func currentMemoryScopeDigest(ctx context.Context, tx pgx.Tx, scope Scope, in MemoryRetrievalRequestV1) (string, error) {
	rows, e := tx.Query(ctx, `SELECT id,revision,status,context FROM runtime_memories WHERE workspace_id=$1 AND project_id=$2 AND status<>'deleted' AND `+memorySQLScopeFilter+` ORDER BY id LIMIT 2001 FOR SHARE`, scope.WorkspaceID, scope.ProjectID, in.BranchID, in.EntityIDs)
	if e != nil {
		return "", e
	}
	defer rows.Close()
	entries := []MemoryEntry{}
	for rows.Next() {
		var m MemoryEntry
		var raw []byte
		if e = rows.Scan(&m.ID, &m.Revision, &m.Status, &raw); e != nil {
			return "", e
		}
		if raw != nil {
			if e = json.Unmarshal(raw, &m.Context); e != nil {
				return "", e
			}
		}
		entries = append(entries, m)
	}
	if e = rows.Err(); e != nil {
		return "", e
	}
	if len(entries) > 2000 {
		return "", memoryUnavailable("当前范围记忆集合已超原检索边界")
	}
	return memoryCandidateDigest(entries, in, time.Now().UTC()), nil
}
func lockMemoryProjectTx(ctx context.Context, tx pgx.Tx, workspace, project string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "memory-scope:"+workspace+":"+project)
	return e
}
