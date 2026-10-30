package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

const dramaKnowledgeMaxEntries = 3
const dramaKnowledgeMaxCharacters = 12000

func dramaKnowledgeTaskAllowed(taskType string) bool {
	switch taskType {
	case "episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan", "shot.revise":
		return true
	default:
		// A prefix is not a registered capability. The original text-only
		// professional catalog is the authority; media and future placeholders
		// cannot obtain retrieval merely by presenting a similar task name.
		_, registered := drama.ProfessionalTask(taskType)
		return registered
	}
}

func checkDramaKnowledgeTask(taskType string) error {
	if !dramaKnowledgeTaskAllowed(taskType) {
		return invocationError("DRAMA_KNOWLEDGE_TASK_UNSUPPORTED", "知识选用只支持已注册的原六任务与专业文字任务；媒体和未知任务不可借用")
	}
	return nil
}

// Policy exposure must agree with the direct-selection API. This does not
// change a stored definition or reject an inherited producer provenance pin.
func DramaKnowledgePolicyForTask(taskType string, policy creativeteam.RetrievalPolicy) creativeteam.RetrievalPolicy {
	if !dramaKnowledgeTaskAllowed(taskType) {
		return creativeteam.RetrievalPolicy{Mode: "disabled"}
	}
	return policy
}

func knowledgeInvalid(message string) error {
	return invocationError("DRAMA_KNOWLEDGE_INVALID", message)
}
func knowledgeUnavailable(message string) error {
	return invocationError("DRAMA_KNOWLEDGE_UNAVAILABLE", message)
}

func dramaKnowledgeCaps(team *creativeteam.RuntimeBinding) (int, int, error) {
	if team == nil || team.Legacy || team.Definition == nil || team.Definition.KnowledgePolicy.Mode != "confirmed_workspace" {
		return 0, 0, knowledgeUnavailable("本岗位未开放明确许可的工作室知识；不会隐式读取知识库")
	}
	p := team.Definition.KnowledgePolicy
	e, c := p.MaxEntries, p.MaxCharacters
	if e == 0 {
		e = dramaKnowledgeMaxEntries
	}
	if c == 0 {
		c = dramaKnowledgeMaxCharacters
	}
	if e < 1 || e > dramaKnowledgeMaxEntries || c < 1 || c > dramaKnowledgeMaxCharacters {
		return 0, 0, knowledgeInvalid("岗位知识整组上限无效")
	}
	return e, c, nil
}

type dramaKnowledgeRecord struct {
	ID, WorkspaceID, ActorID, ProjectID, BranchID, TargetObjectID, TaskType string
	RequestHash, Digest, GoalDigest, ScopeDigest                            string
	Entries                                                                 []data.KnowledgeReference
	MaxEntries, MaxCharacters                                               int
	Invalidated, PayloadDeleted                                             bool
	CreatedAt                                                               time.Time
}

func knowledgePrincipal(scope Scope) data.Principal {
	return data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}
}

func dramaKnowledgeScopeDigest(scope Scope, target string) string {
	return dramaHash([]string{scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, target})
}

func dramaKnowledgeRecordDigest(v dramaKnowledgeRecord) string {
	return dramaHash(struct {
		SchemaVersion int                       `json:"schemaVersion"`
		ID            string                    `json:"id"`
		ScopeDigest   string                    `json:"scopeDigest"`
		TaskType      string                    `json:"taskType"`
		GoalDigest    string                    `json:"goalDigest"`
		Entries       []data.KnowledgeReference `json:"entries"`
		MaxEntries    int                       `json:"maxEntries"`
		MaxCharacters int                       `json:"maxCharacters"`
	}{1, v.ID, v.ScopeDigest, v.TaskType, v.GoalDigest, v.Entries, v.MaxEntries, v.MaxCharacters})
}

func readDramaKnowledgeRecordTx(ctx context.Context, tx pgx.Tx, scope Scope, id string) (dramaKnowledgeRecord, error) {
	v := dramaKnowledgeRecord{}
	if !domain.ValidID(id) {
		return v, knowledgeInvalid("须保留原知识预览ID")
	}
	// Membership precedes the workspace lock; read flags only after its wait.
	if err := data.LockKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope)); err != nil {
		return v, err
	}
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT command_id,workspace_id,actor_id,project_id,branch_id,target_object_id,task_type,request_hash,preview_digest,goal_digest,scope_digest,refs,max_entries,max_characters,invalidated,payload_deleted,created_at FROM drama_knowledge_previews WHERE command_id=$1 AND workspace_id=$2 AND actor_id=$3 AND project_id=$4 AND branch_id=$5 FOR SHARE`, id, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&v.ID, &v.WorkspaceID, &v.ActorID, &v.ProjectID, &v.BranchID, &v.TargetObjectID, &v.TaskType, &v.RequestHash, &v.Digest, &v.GoalDigest, &v.ScopeDigest, &raw, &v.MaxEntries, &v.MaxCharacters, &v.Invalidated, &v.PayloadDeleted, &v.CreatedAt)
	if err != nil {
		return v, err
	}
	if json.Unmarshal(raw, &v.Entries) != nil || v.Digest != dramaKnowledgeRecordDigest(v) {
		return v, knowledgeUnavailable("原知识预览元数据不完整或摘要不同")
	}
	return v, nil
}

func knowledgeRecordSelection(v dramaKnowledgeRecord, inherited bool) DramaKnowledgeSelection {
	return DramaKnowledgeSelection{SchemaVersion: 1, Pin: DramaKnowledgePreviewPin{ID: v.ID, Digest: v.Digest}, Entries: append([]data.KnowledgeReference{}, v.Entries...), Inherited: inherited}
}

func validateDramaKnowledgeRecord(scope Scope, target, taskType, goal string, s *DramaKnowledgeSelection, v dramaKnowledgeRecord, e, c int, direct bool) error {
	if direct {
		if err := checkDramaKnowledgeTask(taskType); err != nil {
			return err
		}
	}
	if v.Invalidated || v.PayloadDeleted {
		return knowledgeUnavailable("原知识预览已失效或删除；不会换原ID重取新正文")
	}
	if v.WorkspaceID != scope.WorkspaceID || v.ActorID != scope.ActorID || v.ProjectID != scope.ProjectID || v.BranchID != scope.BranchID || v.TargetObjectID != target || v.ScopeDigest != dramaKnowledgeScopeDigest(scope, target) {
		return knowledgeInvalid("原知识预览不属于当前作者工程分支和唯一目标")
	}
	if v.MaxEntries < 1 || v.MaxEntries > e || v.MaxCharacters < 1 || v.MaxCharacters > c || len(v.Entries) < 1 || len(v.Entries) > v.MaxEntries {
		return knowledgeInvalid("原知识预览完整批次限额不同")
	}
	if direct && (v.TaskType != taskType || v.GoalDigest != imageHash([]byte(strings.TrimSpace(goal))) || v.MaxEntries != e || v.MaxCharacters != c) {
		return knowledgeInvalid("知识预览任务、完整要求摘要或岗位上限已变化")
	}
	if s != nil && (s.SchemaVersion != 1 || s.Pin.ID != v.ID || s.Pin.Digest != v.Digest || !reflect.DeepEqual(s.Entries, v.Entries)) {
		return knowledgeUnavailable("固定知识身份与原预览不符")
	}
	return nil
}

func (r *Repository) DramaKnowledgeSources(ctx context.Context, scope Scope, target, taskType, query, after string, selection ...*creativeteam.RuntimeSelection) (DramaKnowledgeSourcePage, error) {
	var selected *creativeteam.RuntimeSelection
	if len(selection) > 0 {
		selected = selection[0]
	}
	out := DramaKnowledgeSourcePage{ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: taskType, Sources: []data.KnowledgeSource{}}
	if err := checkDramaKnowledgeTask(taskType); err != nil {
		return out, err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = data.LockKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope)); err != nil {
		return out, err
	}
	policy, err := resolveDramaPreparePolicyTx(ctx, tx, scope, target, taskType, selected)
	if err != nil {
		return out, err
	}
	team, err := data.ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, policy.RoleID, taskType, selected)
	if err != nil {
		return out, err
	}
	e, c, err := dramaKnowledgeCaps(&team)
	if err != nil {
		return out, err
	}
	out.Caps = DramaKnowledgeCaps{e, c}
	v, err := data.ListKnowledgeSourcesTx(ctx, tx, knowledgePrincipal(scope), query, after)
	if err != nil {
		return out, err
	}
	out.Sources, out.Truncated, out.HasMore, out.NextCursor = v.Sources, v.Truncated, v.HasMore, v.NextCursor
	return out, tx.Commit(ctx)
}

func (r *Repository) DramaKnowledgePreview(ctx context.Context, scope Scope, in DramaKnowledgePreviewRequest) (DramaKnowledgePreview, error) {
	out := DramaKnowledgePreview{}
	if err := checkDramaKnowledgeTask(in.TaskType); err != nil {
		return out, err
	}
	in.Goal = strings.TrimSpace(in.Goal)
	if !domain.ValidID(in.ID) || in.ProjectID != scope.ProjectID || in.BranchID != scope.BranchID || in.Goal == "" || !utf8.ValidString(in.Goal) || utf8.RuneCountInString(in.Goal) > 8000 || len(in.Entries) < 1 || len(in.Entries) > dramaKnowledgeMaxEntries {
		return out, knowledgeInvalid("知识预览须保留原ID、范围、完整要求和1至3条固定来源")
	}
	for _, ref := range in.Entries {
		if err := data.ValidateKnowledgeReference(ref); err != nil {
			return out, err
		}
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = data.LockKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope)); err != nil {
		return out, err
	}
	policy, err := resolveDramaPreparePolicyTx(ctx, tx, scope, in.TargetObjectID, in.TaskType, in.TeamRecipeSelection)
	if err != nil {
		return out, err
	}
	team, err := data.ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, policy.RoleID, in.TaskType, in.TeamRecipeSelection)
	if err != nil {
		return out, err
	}
	e, c, err := dramaKnowledgeCaps(&team)
	if err != nil {
		return out, err
	}
	goalDigest := imageHash([]byte(in.Goal))
	requestHash := dramaKnowledgeRecipeRequestHash(dramaKnowledgeScopeDigest(scope, in.TargetObjectID), in.TaskType, goalDigest, in.Entries, in.TeamRecipeSelection)
	v, err := readDramaKnowledgeRecordTx(ctx, tx, scope, in.ID)
	if err == nil {
		if v.RequestHash != requestHash {
			return out, invocationError("DRAMA_KNOWLEDGE_CONFLICT", "同一知识预览ID不能更换范围、任务、要求或来源")
		}
		out, err = dramaKnowledgePreviewTx(ctx, tx, scope, in.TargetObjectID, in.TaskType, goalDigest, v, e, c)
		if err != nil {
			return out, err
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if _, err = data.ReadKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope), in.Entries, e, c); err != nil {
		return out, err
	}
	v = dramaKnowledgeRecord{ID: in.ID, WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: in.TargetObjectID, TaskType: in.TaskType, RequestHash: requestHash, GoalDigest: goalDigest, ScopeDigest: dramaKnowledgeScopeDigest(scope, in.TargetObjectID), Entries: in.Entries, MaxEntries: e, MaxCharacters: c, CreatedAt: time.Now().UTC()}
	v.Digest = dramaKnowledgeRecordDigest(v)
	_, err = tx.Exec(ctx, `INSERT INTO drama_knowledge_previews(command_id,workspace_id,actor_id,project_id,branch_id,target_object_id,task_type,request_hash,preview_digest,goal_digest,scope_digest,refs,max_entries,max_characters,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, v.ID, v.WorkspaceID, v.ActorID, v.ProjectID, v.BranchID, v.TargetObjectID, v.TaskType, v.RequestHash, v.Digest, v.GoalDigest, v.ScopeDigest, marshal(v.Entries), e, c, v.CreatedAt)
	if err != nil {
		var collision *pgconn.PgError
		if errors.As(err, &collision) && collision.Code == "23505" {
			return out, invocationError("DRAMA_KNOWLEDGE_CONFLICT", "知识预览ID已用于其他原意图或范围")
		}
		return out, err
	}
	out, err = dramaKnowledgePreviewTx(ctx, tx, scope, in.TargetObjectID, in.TaskType, goalDigest, v, e, c)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func dramaKnowledgePreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, target, taskType, queryDigest string, v dramaKnowledgeRecord, e, c int) (DramaKnowledgePreview, error) {
	out := DramaKnowledgePreview{ProjectID: v.ProjectID, BranchID: v.BranchID, TargetObjectID: v.TargetObjectID, TaskType: v.TaskType, QueryDigest: v.GoalDigest, Selection: knowledgeRecordSelection(v, false), Sources: []data.KnowledgeSource{}, Caps: DramaKnowledgeCaps{v.MaxEntries, v.MaxCharacters}, BlockingCodes: []string{}, CreatedAt: v.CreatedAt}
	if v.TargetObjectID != target || v.TaskType != taskType || v.GoalDigest != queryDigest {
		return DramaKnowledgePreview{}, knowledgeInvalid("原知识预览的目标、任务或要求摘要不同")
	}
	if err := validateDramaKnowledgeRecord(scope, target, taskType, "", nil, v, e, c, false); err != nil {
		out.BlockingCodes = append(out.BlockingCodes, "KNOWLEDGE_PREVIEW_INVALIDATED")
		return out, nil
	}
	if v.MaxEntries != e || v.MaxCharacters != c {
		out.BlockingCodes = append(out.BlockingCodes, "KNOWLEDGE_POLICY_CHANGED")
		return out, nil
	}
	docs, err := data.ReadKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope), v.Entries, e, c)
	if err != nil {
		var de *domain.Error
		if errors.As(err, &de) {
			out.BlockingCodes = append(out.BlockingCodes, de.Code)
			return out, nil
		}
		return out, err
	}
	for i, m := range docs {
		out.Sources = append(out.Sources, data.KnowledgeSource{Reference: v.Entries[i], Document: m})
	}
	out.Usable = true
	return out, nil
}

func (r *Repository) DramaKnowledgePreviewRecord(ctx context.Context, scope Scope, target, taskType, id, queryDigest string, selection ...*creativeteam.RuntimeSelection) (DramaKnowledgePreview, error) {
	var selected *creativeteam.RuntimeSelection
	if len(selection) > 0 {
		selected = selection[0]
	}
	var out DramaKnowledgePreview
	if err := checkDramaKnowledgeTask(taskType); err != nil {
		return out, err
	}
	if !domain.ValidSHA256(queryDigest) {
		return out, knowledgeInvalid("原知识预览恢复须保留完整要求摘要")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = data.LockKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope)); err != nil {
		return out, err
	}
	policy, policyErr := resolveDramaPreparePolicyTx(ctx, tx, scope, target, taskType, selected)
	// Source/actor authority is checked before the recipe resolver. Only a
	// stopped or replaced explicit recipe may recover its original metadata as
	// blocked; permission, source, transport and schema failures remain errors.
	if policyErr != nil {
		var stopped *domain.Error
		if selected == nil || !errors.As(policyErr, &stopped) || (stopped.Code != "revision_conflict" && stopped.Code != "conflict") {
			return out, policyErr
		}
	}
	v, err := readDramaKnowledgeRecordTx(ctx, tx, scope, id)
	if err != nil {
		return out, err
	}
	if dramaKnowledgeRecipeRequestHash(v.ScopeDigest, v.TaskType, v.GoalDigest, v.Entries, selected) != v.RequestHash {
		return out, knowledgeInvalid("原知识预览的固定团队与槽位不同")
	}
	if policyErr != nil {
		out, err = dramaKnowledgePreviewTx(ctx, tx, scope, target, taskType, queryDigest, v, 0, 0)
		if err != nil {
			return out, err
		}
		out.BlockingCodes = []string{"TEAM_RECIPE_UNAVAILABLE"}
		return out, tx.Commit(ctx)
	}
	team, err := data.ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, policy.RoleID, taskType, selected)
	if err != nil {
		return out, err
	}
	e, c, capErr := dramaKnowledgeCaps(&team)
	if capErr != nil {
		e, c = dramaKnowledgeMaxEntries, dramaKnowledgeMaxCharacters
	}
	out, err = dramaKnowledgePreviewTx(ctx, tx, scope, target, taskType, queryDigest, v, e, c)
	if err != nil {
		return out, err
	}
	if capErr != nil {
		out.Usable = false
		out.Sources = []data.KnowledgeSource{}
		out.BlockingCodes = append(out.BlockingCodes, "KNOWLEDGE_POLICY_DISABLED")
	}
	return out, tx.Commit(ctx)
}
