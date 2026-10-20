package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

type ResearchMethodHistoryItemV1 struct {
	InvocationID    string    `json:"invocationId"`
	SkillRef        string    `json:"skillRef"`
	Topic           string    `json:"topic"`
	Goal            string    `json:"goal"`
	AdmissionState  string    `json:"admissionState"`
	Lifecycle       string    `json:"lifecycle"`
	Stage           string    `json:"stage"`
	Revision        int64     `json:"revision"`
	RecordsRevision int64     `json:"recordsRevision"`
	RecordedAt      time.Time `json:"recordedAt"`
}
type ResearchMethodHistoryPageV1 struct {
	SchemaVersion int                           `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1        `json:"scope"`
	Items         []ResearchMethodHistoryItemV1 `json:"items"`
	NextCursor    string                        `json:"nextCursor"`
}
type researchHistoryCursor struct {
	Scope      SkillInvocationScopeV1 `json:"scope"`
	SnapshotAt time.Time              `json:"snapshotAt"`
	SnapshotID string                 `json:"snapshotId"`
	AfterAt    time.Time              `json:"afterAt"`
	AfterID    string                 `json:"afterId"`
}

func (r *Repository) ResearchMethodHistory(ctx context.Context, scope Scope, limit int, cursor string) (ResearchMethodHistoryPageV1, error) {
	out := ResearchMethodHistoryPageV1{SchemaVersion: 1, Scope: invocationIdentity(scope), Items: []ResearchMethodHistoryItemV1{}}
	if limit < 1 || limit > 50 || !domain.ValidProjectRecipeID(scope.BranchID) {
		return out, invocationError("RESEARCH_HISTORY_INVALID", "历史页大小需为1–50，并明确当前方案")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	c := researchHistoryCursor{Scope: out.Scope}
	if cursor != "" {
		raw, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil || len(raw) > 2048 {
			return out, invocationError("RESEARCH_HISTORY_INVALID", "历史页标记无效")
		}
		if e = domain.DecodeTextRevisionObjectStrict(raw, &c, []string{"scope", "snapshotAt", "snapshotId", "afterAt", "afterId"}, nil); e != nil || c.Scope != out.Scope || c.SnapshotAt.IsZero() || c.AfterAt.IsZero() || !domain.ValidProjectRecipeID(c.SnapshotID) || !domain.ValidProjectRecipeID(c.AfterID) {
			return out, invocationError("RESEARCH_HISTORY_INVALID", "历史页标记不属于当前作者范围")
		}
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if cursor == "" {
		e = tx.QueryRow(ctx, `SELECT recorded_at,invocation_id FROM research_method_admissions WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 ORDER BY recorded_at DESC,invocation_id DESC LIMIT 1`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&c.SnapshotAt, &c.SnapshotID)
		if errors.Is(e, pgx.ErrNoRows) {
			if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
				return out, e
			}
			return out, nil
		}
		if e != nil {
			return out, e
		}
		c.SnapshotAt = c.SnapshotAt.UTC()
	}
	var afterAt any
	var afterID string
	if cursor != "" {
		afterAt = c.AfterAt
		afterID = c.AfterID
	}
	rows, e := tx.Query(ctx, `SELECT a.invocation_id,a.receipt#>>'{request,request,skillRef}',a.receipt#>>'{request,request,input,topic}',a.receipt#>>'{request,request,input,goal}',a.state,COALESCE(i.lifecycle,''),COALESCE(i.stage,''),COALESCE(i.revision,0),COALESCE(i.records_revision,0),a.recorded_at FROM research_method_admissions a LEFT JOIN research_method_invocations i ON i.invocation_id=a.invocation_id WHERE a.workspace_id=$1 AND a.project_id=$2 AND a.branch_id=$3 AND a.actor_id=$4 AND (a.recorded_at,a.invocation_id)<=($5,$6) AND($7::timestamptz IS NULL OR (a.recorded_at,a.invocation_id)<($7,$8)) ORDER BY a.recorded_at DESC,a.invocation_id DESC LIMIT $9`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, c.SnapshotAt, c.SnapshotID, afterAt, afterID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ResearchMethodHistoryItemV1
		if e = rows.Scan(&v.InvocationID, &v.SkillRef, &v.Topic, &v.Goal, &v.AdmissionState, &v.Lifecycle, &v.Stage, &v.Revision, &v.RecordsRevision, &v.RecordedAt); e != nil {
			rows.Close()
			return out, e
		}
		v.RecordedAt = v.RecordedAt.UTC()
		if !domain.ValidProjectRecipeID(v.InvocationID) || v.SkillRef == "" || v.Topic == "" || v.Goal == "" || (v.AdmissionState != "accepted" && v.AdmissionState != "rejected") || (v.AdmissionState == "accepted" && (v.Revision < 1 || v.RecordsRevision < 1 || v.Lifecycle == "")) {
			rows.Close()
			return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原历史记录没有完整来源身份")
		}
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[len(out.Items)-1]
		c.AfterAt = last.RecordedAt
		c.AfterID = last.InvocationID
		out.NextCursor = base64.RawURLEncoding.EncodeToString(marshal(c))
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ResearchMethodHistoryPageV1{}, e
	}
	return out, nil
}

type ResearchMethodRecordIndexItemV1 struct {
	MessageID   string    `json:"messageId"`
	Kind        string    `json:"kind"`
	State       string    `json:"state"`
	RequestHash string    `json:"requestHash"`
	OperationID string    `json:"operationId"`
	CommandID   string    `json:"commandId"`
	RunID       string    `json:"runId"`
	RecordedAt  time.Time `json:"recordedAt"`
}
type ResearchMethodRecordIndexV1 struct {
	SchemaVersion   int                               `json:"schemaVersion"`
	Scope           SkillInvocationScopeV1            `json:"scope"`
	InvocationID    string                            `json:"invocationId"`
	RecordsRevision int64                             `json:"recordsRevision"`
	Items           []ResearchMethodRecordIndexItemV1 `json:"items"`
	NextCursor      string                            `json:"nextCursor"`
}
type researchRecordCursor struct {
	Scope           SkillInvocationScopeV1 `json:"scope"`
	InvocationID    string                 `json:"invocationId"`
	RecordsRevision int64                  `json:"recordsRevision"`
	At              time.Time              `json:"at"`
	MessageID       string                 `json:"messageId"`
}

func (r *Repository) ResearchMethodRecordIndex(ctx context.Context, scope Scope, id string, limit int, expected int64, cursor string) (ResearchMethodRecordIndexV1, error) {
	out := ResearchMethodRecordIndexV1{SchemaVersion: 1, Scope: invocationIdentity(scope), InvocationID: id, Items: []ResearchMethodRecordIndexItemV1{}}
	if !domain.ValidProjectRecipeID(id) || limit < 1 || limit > 50 || expected < 0 {
		return out, invocationError("RESEARCH_HISTORY_INVALID", "原记录分页参数无效")
	}
	c := researchRecordCursor{Scope: out.Scope, InvocationID: id}
	if cursor != "" {
		raw, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil || len(raw) > 2048 {
			return out, invocationError("RESEARCH_HISTORY_INVALID", "原记录分页标记无效")
		}
		if e = domain.DecodeTextRevisionObjectStrict(raw, &c, []string{"scope", "invocationId", "recordsRevision", "at", "messageId"}, nil); e != nil || c.Scope != out.Scope || c.InvocationID != id || c.RecordsRevision < 1 || !domain.ValidProjectRecipeID(c.MessageID) || c.At.IsZero() || expected != c.RecordsRevision {
			return out, invocationError("RESEARCH_HISTORY_INVALID", "原记录分页范围或版本不同")
		}
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor, ws, project, branch string
	if e = tx.QueryRow(ctx, `SELECT i.records_revision,p.workspace_id,p.project_id,p.branch_id,p.actor_id FROM research_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1`, id).Scan(&out.RecordsRevision, &ws, &project, &branch, &actor); e != nil {
		return out, e
	}
	if ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID || actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	if expected != 0 && expected != out.RecordsRevision {
		return out, invocationError("RESEARCH_RECORD_INDEX_CHANGED", "恢复期间原操作索引已变化，请重新读取完整当前记录")
	}
	c.RecordsRevision = out.RecordsRevision
	var after any
	if cursor != "" {
		after = c.At
	}
	rows, e := tx.Query(ctx, `SELECT a.message_id,a.kind,a.state,a.request_hash,a.operation_id,COALESCE(a.command_id::text,''),COALESCE(m.run_id,''),a.recorded_at FROM research_method_actions a LEFT JOIN research_method_model_admissions m ON m.message_id=a.message_id WHERE a.invocation_id=$1 AND a.actor_id=$2 AND($3::timestamptz IS NULL OR(a.recorded_at,a.message_id)>($3,$4)) ORDER BY a.recorded_at,a.message_id LIMIT $5`, id, scope.ActorID, after, c.MessageID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ResearchMethodRecordIndexItemV1
		if e = rows.Scan(&v.MessageID, &v.Kind, &v.State, &v.RequestHash, &v.OperationID, &v.CommandID, &v.RunID, &v.RecordedAt); e != nil {
			rows.Close()
			return out, e
		}
		v.RecordedAt = v.RecordedAt.UTC()
		if !domain.ValidProjectRecipeID(v.MessageID) || !domain.ValidProjectRecipeID(v.OperationID) || !domain.ValidSHA256(v.RequestHash) || v.Kind == "" || v.State != "received" && v.State != "applied" && v.State != "rejected" {
			rows.Close()
			return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原操作索引身份不完整")
		}
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[len(out.Items)-1]
		c.At = last.RecordedAt
		c.MessageID = last.MessageID
		out.NextCursor = base64.RawURLEncoding.EncodeToString(marshal(c))
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ResearchMethodRecordIndexV1{}, e
	}
	return out, nil
}

type ResearchMethodGenerationV1 struct {
	ItemID     string                     `json:"itemId"`
	Generation int                        `json:"generation"`
	RunID      string                     `json:"runId"`
	MessageID  string                     `json:"messageId"`
	Stage      string                     `json:"stage"`
	SectionID  string                     `json:"sectionId"`
	State      string                     `json:"state"`
	Reason     string                     `json:"reason"`
	Candidate  *ResearchMethodCandidateV1 `json:"candidate,omitempty"`
}
type ResearchMethodProjectionV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1         `json:"scope"`
	Record        data.ResearchMethodRecordV1    `json:"record"`
	Generations   []ResearchMethodGenerationV1   `json:"generations"`
	ReviewContext *ResearchMethodReviewContextV1 `json:"reviewContext,omitempty"`
}

func (r *Repository) ResearchMethodInvocation(ctx context.Context, scope Scope, id string) (ResearchMethodProjectionV1, error) {
	out := ResearchMethodProjectionV1{SchemaVersion: 1, Scope: invocationIdentity(scope), Generations: []ResearchMethodGenerationV1{}}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	out.Record, e = data.ResearchMethodRecordTx(ctx, tx, p, scope.ProjectID, scope.BranchID, id, false)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	plans := []domain.ResearchMethodInitialPlanV1{out.Record.InitialPlan, out.Record.CurrentPlan}
	rows, e := tx.Query(ctx, `SELECT item_id,generation,run_id,action_id,frozen#>>'{material,request,stage}',frozen#>>'{material,request,sectionId}',state,reason,candidate,frozen->'plan' FROM research_method_generations WHERE invocation_id=$1 ORDER BY created_at,run_id`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v ResearchMethodGenerationV1
		var raw, planRaw []byte
		if e = rows.Scan(&v.ItemID, &v.Generation, &v.RunID, &v.MessageID, &v.Stage, &v.SectionID, &v.State, &v.Reason, &raw, &planRaw); e != nil {
			rows.Close()
			return out, e
		}
		if len(raw) > 0 {
			var c ResearchMethodCandidateV1
			if e = json.Unmarshal(raw, &c); e != nil {
				rows.Close()
				return out, e
			}
			copy := c
			copy.Digest = ""
			if c.Scope != out.Scope || c.InvocationID != id || c.RunID != v.RunID || textRevisionHash(copy) != c.Digest {
				rows.Close()
				return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "候选原范围或完整内容不可核对")
			}
			v.Candidate = &c
			var plan domain.ResearchMethodInitialPlanV1
			if e = json.Unmarshal(planRaw, &plan); e != nil {
				rows.Close()
				return out, e
			}
			plans = append(plans, plan)
		}
		out.Generations = append(out.Generations, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	seen := map[string]bool{}
	for _, plan := range plans {
		if seen[plan.Digest] {
			continue
		}
		seen[plan.Digest] = true
		if e = data.VerifyResearchMethodReadPlanTx(r.researchSourceContext(ctx), tx, p, scope.ProjectID, scope.BranchID, plan); e != nil {
			return ResearchMethodProjectionV1{}, runtimeDomainError(e)
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ResearchMethodProjectionV1{}, e
	}
	context := researchReviewContext(out.Scope, out.Record)
	out.ReviewContext = &context
	return out, nil
}
