package data

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

const creativeTeamInsightScope = "original_author_project_branch"

type creativeTeamInsightCursor struct {
	Version    int       `json:"v"`
	Scope      string    `json:"scope"`
	At         time.Time `json:"at"`
	ID         string    `json:"id"`
	Generation int       `json:"generation,omitempty"`
	Kind       string    `json:"kind,omitempty"`
}

func creativeTeamInsightLimit(n int) (int, error) {
	if n == 0 {
		return 20, nil
	}
	if n < 1 || n > 50 {
		return 0, domain.E("invalid_argument", "每页数量必须为1到50")
	}
	return n, nil
}
func creativeTeamInsightScopeHash(p Principal, q creativeteam.TraceQuery, extra string) string {
	return Hash(strings.Join([]string{p.WorkspaceID, p.UserID, q.ProjectID, q.BranchID, extra}, "\x00"))
}
func creativeTeamInsightDecodeCursor(value, scope string) (creativeTeamInsightCursor, error) {
	var c creativeTeamInsightCursor
	if value == "" {
		return c, nil
	}
	if len(value) > 2048 {
		return c, domain.E("invalid_argument", "追踪游标过长")
	}
	b, e := base64.RawURLEncoding.DecodeString(value)
	if e != nil || json.Unmarshal(b, &c) != nil || c.Version != 1 || c.Scope != scope || c.At.IsZero() || c.ID == "" || len(c.ID) > 200 || len(c.Kind) > 40 || c.Generation < 0 {
		return creativeTeamInsightCursor{}, domain.E("invalid_argument", "追踪游标无效或不属于当前查询范围")
	}
	return c, nil
}
func creativeTeamInsightEncodeCursor(c creativeTeamInsightCursor) string {
	c.Version = 1
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}
func creativeTeamInsightCoverage(n, limit int, more bool, next string) creativeteam.InsightCoverage {
	return creativeteam.InsightCoverage{Returned: n, Limit: limit, HasMore: more, NextCursor: next, Scope: creativeTeamInsightScope, CompleteForQuery: !more}
}

// Lock only current authorization/scope while building a consistent projection.
// No Runtime state, event, budget, source or payload is modified by these reads.
func creativeTeamInsightAuthorizeTx(ctx context.Context, tx pgx.Tx, p Principal, q creativeteam.TraceQuery) error {
	if !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) || !domain.ValidID(q.ProjectID) || !domain.ValidID(q.BranchID) || p.TokenScope != "" {
		return domain.E("invalid_argument", "请选择当前工作室的明确工程与分支")
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT m.user_id::text FROM memberships m WHERE m.workspace_id=$1 AND m.user_id=$2 AND m.disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前工作室成员权限已撤销")
	}
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT b.id::text FROM projects p JOIN branches b ON b.project_id=p.id AND b.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND b.id=$3 AND p.status<>'archived' FOR SHARE OF p,b`, q.ProjectID, p.WorkspaceID, q.BranchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("not_found", "工程或分支不存在、已归档或不可访问")
	}
	return err
}

const creativeTeamTraceFrom = ` FROM production_task_runs g JOIN production_tasks t ON t.id=g.task_id JOIN production_plans p ON p.id=t.plan_id JOIN runtime_runs r ON r.id=g.run_id AND r.workspace_id=p.workspace_id AND r.project_id=p.project_id AND r.actor_id=p.actor_id LEFT JOIN drama_agent_task_bindings b ON b.task_id=g.task_id AND b.generation=g.generation `
const creativeTeamTraceWhere = ` p.workspace_id=$1 AND p.actor_id=$2 AND p.project_id=$3 AND p.branch_id=$4 `
const creativeTeamTraceColumns = `p.id,g.task_id,g.generation,t.generation,g.plan_revision,g.run_id,r.state,r.control,g.created_at,r.updated_at,
COALESCE(b.binding->>'taskType',g.spec->>'recipe',''),COALESCE(b.binding->>'roleId',g.spec->>'roleId',''),COALESCE((b.binding->>'roleRevision')::integer,(g.spec->>'roleRevision')::integer,0),COALESCE(b.binding->>'configurationId',''),COALESCE((b.binding->>'taskRevision')::bigint,0),
COALESCE(b.binding->>'memberId',''),COALESCE(b.binding#>>'{creativeTeam,memberName}',''),COALESCE(b.binding#>'{creativeTeam,definitionRef}','null'::jsonb),COALESCE(b.binding#>'{creativeTeam,recipeRef}','null'::jsonb),COALESCE(b.binding#>'{specialty,profile,ref}','null'::jsonb),COALESCE(b.binding->>'definitionSourceDigest',''),COALESCE(b.input_digest,''),
(SELECT count(*) FROM runtime_attempts a WHERE a.run_id=g.run_id),
(SELECT count(*) FROM drama_agent_tool_calls c WHERE c.task_id=g.task_id AND c.generation=g.generation),
(SELECT count(*) FROM drama_agent_tool_calls c WHERE c.task_id=g.task_id AND c.generation=g.generation AND c.operation_id IN('drama.script.revision.read','drama.professional.input.read','drama.specialty.input.read','drama.director.input.read','drama.writing_plan.read') AND c.status='succeeded'),
(SELECT count(*) FROM drama_agent_handoff_events h WHERE (h.producer_task_id=g.task_id AND h.producer_generation=g.generation) OR (h.recipient_task_id=g.task_id AND h.recipient_generation=g.generation)),
(SELECT count(*) FROM drama_agent_findings f WHERE f.task_id=g.task_id AND f.generation=g.generation),
(SELECT count(*) FROM drama_agent_reworks w WHERE w.task_id=g.task_id AND w.generation=g.generation),
(SELECT count(*) FROM production_artifacts a WHERE a.task_id=g.task_id AND a.generation=g.generation),
(SELECT count(*) FROM drama_script_adoptions d JOIN production_artifacts a ON a.id=d.artifact_id WHERE a.task_id=g.task_id AND a.generation=g.generation AND d.actor_id::text=p.actor_id AND d.applied_at IS NOT NULL),
COALESCE((SELECT sum(z.actual_input_tokens) FROM runtime_budget z WHERE z.run_id=g.run_id),0),COALESCE((SELECT sum(z.actual_output_tokens) FROM runtime_budget z WHERE z.run_id=g.run_id),0),
(SELECT count(*) FROM runtime_budget z WHERE z.run_id=g.run_id AND z.actual_input_tokens IS NOT NULL AND z.actual_output_tokens IS NOT NULL),
(SELECT count(*) FROM runtime_attempts a WHERE a.run_id=g.run_id AND a.status IN ('unknown_outcome','accepted_pending')),
COALESCE((SELECT sum(h.reserved_credits) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE a.run_id=g.run_id AND h.workspace_id::text=p.workspace_id AND h.status='held'),0),
COALESCE((SELECT sum(h.settled_credits) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE a.run_id=g.run_id AND h.workspace_id::text=p.workspace_id AND h.status='settled'),0),
(SELECT count(*) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE a.run_id=g.run_id AND h.workspace_id::text=p.workspace_id AND h.status='held'),
(SELECT count(*) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE a.run_id=g.run_id AND h.workspace_id::text=p.workspace_id AND h.status='settled'),
(SELECT count(*) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE a.run_id=g.run_id AND h.workspace_id::text=p.workspace_id AND h.status='released')`

func creativeTeamScanTrace(row pgx.Row) (creativeteam.TraceSummary, error) {
	var v creativeteam.TraceSummary
	var def, recipe, specialty []byte
	e := row.Scan(&v.PlanID, &v.TaskID, &v.Generation, &v.CurrentGeneration, &v.PlanRevision, &v.RunID, &v.State, &v.Control, &v.CreatedAt, &v.UpdatedAt, &v.TaskType, &v.RoleID, &v.RoleRevision, &v.GatewayConfigurationID, &v.TaskRevision, &v.MemberID, &v.MemberName, &def, &recipe, &specialty, &v.SourceDigest, &v.InputDigest, &v.Counts.Attempts, &v.Counts.Tools, &v.Counts.Reads, &v.Counts.Handoffs, &v.Counts.Findings, &v.Counts.Reworks, &v.Counts.Artifacts, &v.Counts.Adoptions, &v.Usage.InputTokens, &v.Usage.OutputTokens, &v.Usage.ReportedAttempts, &v.Usage.UnknownAttempts, &v.Usage.HeldCredits, &v.Usage.SettledCredits, &v.Usage.HeldOperations, &v.Usage.SettledOperations, &v.Usage.ReleasedOperations)
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(def, &v.DefinitionRef); e != nil {
		return v, e
	}
	if e = json.Unmarshal(recipe, &v.RecipeRef); e != nil {
		return v, e
	}
	if e = json.Unmarshal(specialty, &v.SpecialtyProfileRef); e != nil {
		return v, e
	}
	v.DefinitionSource = "builtin_legacy_v1"
	if v.DefinitionRef != nil {
		v.DefinitionSource = "frozen_definition"
	}
	v.Usage.CostStatus = "unreported"
	if v.Usage.HeldOperations > 0 {
		v.Usage.CostStatus = "pending"
	} else if v.Usage.SettledOperations > 0 {
		v.Usage.CostStatus = "reported"
	} else if v.Usage.ReleasedOperations > 0 {
		v.Usage.CostStatus = "released"
	}
	return v, nil
}
func creativeTeamTraceTx(ctx context.Context, tx pgx.Tx, p Principal, q creativeteam.TraceQuery, task string, generation int) (creativeteam.TraceSummary, error) {
	v, e := creativeTeamScanTrace(tx.QueryRow(ctx, `SELECT `+creativeTeamTraceColumns+creativeTeamTraceFrom+` WHERE `+creativeTeamTraceWhere+` AND g.task_id=$5 AND g.generation=$6`, p.WorkspaceID, p.UserID, q.ProjectID, q.BranchID, task, generation))
	if errors.Is(e, pgx.ErrNoRows) {
		e = domain.E("not_found", "原作者的任务代次不存在或不可访问")
	}
	return v, e
}
func (s *Store) CreativeTeamTraces(ctx context.Context, p Principal, q creativeteam.TraceQuery) (creativeteam.TraceList, error) {
	out := creativeteam.TraceList{Traces: []creativeteam.TraceSummary{}, ObservedAt: time.Now().UTC()}
	limit, e := creativeTeamInsightLimit(q.Limit)
	if e != nil {
		return out, e
	}
	scope := creativeTeamInsightScopeHash(p, q, "traces")
	c, e := creativeTeamInsightDecodeCursor(q.Cursor, scope)
	if e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = creativeTeamInsightAuthorizeTx(ctx, tx, p, q); e != nil {
		return out, e
	}
	args := []any{p.WorkspaceID, p.UserID, q.ProjectID, q.BranchID}
	where := ""
	if q.Cursor != "" {
		where = ` AND (g.created_at,g.task_id,g.generation)<($5,$6,$7)`
		args = append(args, c.At, c.ID, c.Generation)
	}
	args = append(args, limit+1)
	rows, e := tx.Query(ctx, `SELECT `+creativeTeamTraceColumns+creativeTeamTraceFrom+` WHERE `+creativeTeamTraceWhere+where+fmt.Sprintf(` ORDER BY g.created_at DESC,g.task_id DESC,g.generation DESC LIMIT $%d`, len(args)), args...)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v, err := creativeTeamScanTrace(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		out.Traces = append(out.Traces, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	more := len(out.Traces) > limit
	if more {
		out.Traces = out.Traces[:limit]
	}
	next := ""
	if more {
		last := out.Traces[len(out.Traces)-1]
		next = creativeTeamInsightEncodeCursor(creativeTeamInsightCursor{Scope: scope, At: last.CreatedAt, ID: last.TaskID, Generation: last.Generation})
	}
	out.Coverage = creativeTeamInsightCoverage(len(out.Traces), limit, more, next)
	return out, tx.Commit(ctx)
}

// Each UNION branch constructs only metadata on the server. Even JSONB payloads
// containing malicious extra keys cannot add fields to the returned projection.
const creativeTeamTraceEntries = `
SELECT a.created_at AS at,'attempt'::text AS kind,a.operation_id AS id,jsonb_build_object('operationId',a.operation_id,'step',a.step,'state',a.status,'inputTokens',z.actual_input_tokens,'outputTokens',z.actual_output_tokens,'usageCertainty',CASE WHEN a.result->>'usageCertainty' IN ('reported','unknown','not_dispatched','estimated') THEN a.result->>'usageCertainty' ELSE 'unreported' END) AS meta FROM runtime_attempts a LEFT JOIN runtime_budget z ON z.operation_id=a.operation_id WHERE a.run_id=$3
UNION ALL SELECT g.created_at,'memory_selection',g.run_id,jsonb_build_object('state','selected_not_usage','memoryInvalidated',COALESCE((b.binding->>'memoryInvalidated')::boolean,false),'memoryPayloadDeleted',COALESCE((b.binding->>'memoryPayloadDeleted')::boolean,false),'retrievalIds',COALESCE((SELECT jsonb_agg(s#>>'{pin,id}') FROM jsonb_array_elements(b.binding->'memorySelections') s),'[]'::jsonb),'memoryIds',COALESCE((SELECT jsonb_agg(DISTINCT e->>'memoryId') FROM jsonb_array_elements(b.binding->'memorySelections') s CROSS JOIN LATERAL jsonb_array_elements(s->'entries') e),'[]'::jsonb)) FROM drama_agent_task_bindings b JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE b.task_id=$1 AND b.generation=$2 AND jsonb_array_length(COALESCE(b.binding->'memorySelections','[]'::jsonb))>0
UNION ALL SELECT a.created_at,'memory_usage',a.operation_id,jsonb_build_object('operationId',a.operation_id,'step',a.step,'state',a.status,'usageCertainty',CASE WHEN a.result->>'usageCertainty' IN ('reported','unknown','not_dispatched','estimated') THEN a.result->>'usageCertainty' ELSE 'unreported' END,'memoryIds',CASE WHEN jsonb_typeof(a.render->'memoryIds')='array' THEN a.render->'memoryIds' ELSE '[]'::jsonb END,'retrievalIds',COALESCE((SELECT jsonb_agg(p->>'id') FROM jsonb_array_elements(CASE WHEN jsonb_typeof(a.render->'memoryHistoryRetrievals')='array' THEN a.render->'memoryHistoryRetrievals' ELSE '[]'::jsonb END||CASE WHEN jsonb_typeof(a.render->'memoryRetrieval')='object' THEN jsonb_build_array(a.render->'memoryRetrieval') ELSE '[]'::jsonb END) p),'[]'::jsonb),'memoryPayloadDeleted',COALESCE((SELECT (b.binding->>'memoryPayloadDeleted')::boolean FROM drama_agent_task_bindings b WHERE b.task_id=$1 AND b.generation=$2),false),'payloadDeleted',EXISTS(SELECT 1 FROM runtime_payload_purge d WHERE d.operation_id=a.operation_id)) FROM runtime_attempts a WHERE a.run_id=$3 AND jsonb_array_length(CASE WHEN jsonb_typeof(a.render->'memoryIds')='array' THEN a.render->'memoryIds' ELSE '[]'::jsonb END)>0
UNION ALL SELECT g.created_at,'knowledge_selection',g.run_id,jsonb_build_object('state','selected_not_usage','knowledgeInvalidated',COALESCE((b.binding->>'knowledgeInvalidated')::boolean,false),'knowledgePayloadDeleted',COALESCE((b.binding->>'knowledgePayloadDeleted')::boolean,false),'knowledgePreviewIds',COALESCE((SELECT jsonb_agg(s#>>'{pin,id}') FROM jsonb_array_elements(b.binding->'knowledgeSelections') s),'[]'::jsonb),'knowledgeIds',COALESCE((SELECT jsonb_agg(DISTINCT e->>'knowledgeId') FROM jsonb_array_elements(b.binding->'knowledgeSelections') s CROSS JOIN LATERAL jsonb_array_elements(s->'entries') e),'[]'::jsonb)) FROM drama_agent_task_bindings b JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE b.task_id=$1 AND b.generation=$2 AND jsonb_array_length(COALESCE(b.binding->'knowledgeSelections','[]'::jsonb))>0
UNION ALL SELECT a.created_at,'knowledge_usage',a.operation_id,jsonb_build_object('operationId',a.operation_id,'step',a.step,'state',a.status,'usageCertainty',CASE WHEN a.result->>'usageCertainty' IN ('reported','unknown','not_dispatched','estimated') THEN a.result->>'usageCertainty' ELSE 'unreported' END,'knowledgeIds',CASE WHEN jsonb_typeof(a.render->'knowledgeIds')='array' THEN a.render->'knowledgeIds' ELSE '[]'::jsonb END,'knowledgePreviewIds',COALESCE((SELECT jsonb_agg(s#>>'{pin,id}') FROM jsonb_array_elements(CASE WHEN jsonb_typeof(a.render->'knowledgeSelections')='array' THEN a.render->'knowledgeSelections' ELSE '[]'::jsonb END) s),'[]'::jsonb),'payloadDeleted',EXISTS(SELECT 1 FROM runtime_payload_purge d WHERE d.operation_id=a.operation_id)) FROM runtime_attempts a WHERE a.run_id=$3 AND jsonb_array_length(CASE WHEN jsonb_typeof(a.render->'knowledgeIds')='array' THEN a.render->'knowledgeIds' ELSE '[]'::jsonb END)>0
UNION ALL SELECT c.created_at,CASE WHEN c.operation_id IN('drama.script.revision.read','drama.professional.input.read','drama.specialty.input.read','drama.director.input.read','drama.writing_plan.read') THEN 'read' ELSE 'tool' END,c.call_id,jsonb_build_object('operationId',c.model_attempt_operation_id,'operationType',c.operation_id,'state',c.status,'inputDigest',c.input_digest,'readReceiptId',CASE WHEN c.operation_id IN('drama.script.revision.read','drama.professional.input.read','drama.specialty.input.read','drama.director.input.read','drama.writing_plan.read') AND c.status='succeeded' THEN c.result#>>'{coverage,readReceiptId}' END,'complete',CASE WHEN c.operation_id IN('drama.script.revision.read','drama.professional.input.read','drama.specialty.input.read','drama.director.input.read','drama.writing_plan.read') AND c.status='succeeded' THEN c.result#>'{coverage,complete}' END,'coveredCount',CASE WHEN c.operation_id IN('drama.script.revision.read','drama.professional.input.read','drama.specialty.input.read','drama.director.input.read','drama.writing_plan.read') AND c.status='succeeded' AND jsonb_typeof(c.result#>'{coverage,coveredIds}')='array' THEN jsonb_array_length(c.result#>'{coverage,coveredIds}') ELSE 0 END,'omittedCount',CASE WHEN c.operation_id IN('drama.script.revision.read','drama.professional.input.read','drama.specialty.input.read','drama.director.input.read','drama.writing_plan.read') AND c.status='succeeded' AND jsonb_typeof(c.result#>'{coverage,omittedIds}')='array' THEN jsonb_array_length(c.result#>'{coverage,omittedIds}') ELSE 0 END) FROM drama_agent_tool_calls c WHERE c.task_id=$1 AND c.generation=$2
UNION ALL SELECT h.created_at,'handoff',h.id,jsonb_build_object('state',h.action,'offerId',h.offer_id,'artifactId',h.artifact_id,'producerTaskId',h.producer_task_id,'recipientTaskId',h.recipient_task_id,'purpose',h.purpose) FROM drama_agent_handoff_events h WHERE (h.producer_task_id=$1 AND h.producer_generation=$2) OR (h.recipient_task_id=$1 AND h.recipient_generation=$2)
UNION ALL SELECT f.created_at,'finding',f.id,jsonb_build_object('state','recorded','findingId',f.id,'artifactId',f.artifact_id) FROM drama_agent_findings f WHERE f.task_id=$1 AND f.generation=$2
UNION ALL SELECT v.created_at,'finding_review',v.id,jsonb_build_object('state','independent_review_recorded','findingId',v.finding_id,'artifactId',v.artifact_id) FROM drama_agent_finding_reviews v WHERE v.reviewer_task_id=$1 AND v.reviewer_generation=$2
UNION ALL SELECT w.created_at,'rework',w.id,jsonb_build_object('state','recorded','inputDigest',w.input_digest) FROM drama_agent_reworks w WHERE w.task_id=$1 AND w.generation=$2
UNION ALL SELECT a.created_at,'artifact',a.id,jsonb_build_object('state',a.disposition,'artifactId',a.id,'contractPassed',a.contract_passed) FROM production_artifacts a WHERE a.task_id=$1 AND a.generation=$2 AND a.run_id=$3
UNION ALL SELECT d.created_at,'adoption',d.command_id::text,jsonb_build_object('state',CASE WHEN d.applied_at IS NULL THEN 'pending' ELSE 'applied' END,'artifactId',d.artifact_id) FROM drama_script_adoptions d JOIN production_artifacts a ON a.id=d.artifact_id WHERE a.task_id=$1 AND a.generation=$2 AND d.actor_id::text=$4 AND d.workspace_id::text=$5
UNION ALL SELECT e.occurred_at,'event',e.event_id,jsonb_build_object('eventType',e.event_type,'sequence',e.seq) FROM runtime_events e WHERE e.run_id=$3`

func (s *Store) CreativeTeamTrace(ctx context.Context, p Principal, q creativeteam.TraceQuery, task string, generation int) (creativeteam.TraceDetail, error) {
	out := creativeteam.TraceDetail{Entries: []creativeteam.TraceEntry{}, ObservedAt: time.Now().UTC()}
	if !domain.ValidID(task) || generation < 1 {
		return out, domain.E("invalid_argument", "任务代次无效")
	}
	limit, e := creativeTeamInsightLimit(q.Limit)
	if e != nil {
		return out, e
	}
	scope := creativeTeamInsightScopeHash(p, q, fmt.Sprintf("trace:%s:%d", task, generation))
	c, e := creativeTeamInsightDecodeCursor(q.Cursor, scope)
	if e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = creativeTeamInsightAuthorizeTx(ctx, tx, p, q); e != nil {
		return out, e
	}
	out.Trace, e = creativeTeamTraceTx(ctx, tx, p, q, task, generation)
	if e != nil {
		return out, e
	}
	args := []any{task, generation, out.Trace.RunID, p.UserID, p.WorkspaceID}
	where := ""
	if q.Cursor != "" {
		where = ` WHERE (at,kind,id)>($6,$7,$8)`
		args = append(args, c.At, c.Kind, c.ID)
	}
	args = append(args, limit+1)
	rows, e := tx.Query(ctx, `SELECT at,kind,id,meta FROM (`+creativeTeamTraceEntries+`) entries `+where+fmt.Sprintf(` ORDER BY at,kind,id LIMIT $%d`, len(args)), args...)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v creativeteam.TraceEntry
		var raw []byte
		if e = rows.Scan(&v.At, &v.Kind, &v.ID, &raw); e != nil {
			rows.Close()
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			rows.Close()
			return out, e
		}
		out.Entries = append(out.Entries, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	more := len(out.Entries) > limit
	if more {
		out.Entries = out.Entries[:limit]
	}
	next := ""
	if more {
		last := out.Entries[len(out.Entries)-1]
		next = creativeTeamInsightEncodeCursor(creativeTeamInsightCursor{Scope: scope, At: last.At, ID: last.ID, Kind: last.Kind})
	}
	out.Coverage = creativeTeamInsightCoverage(len(out.Entries), limit, more, next)
	return out, tx.Commit(ctx)
}
