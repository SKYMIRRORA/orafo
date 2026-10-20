package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

// Only fixed projections are read. Prompts, goals, personal chats, provider
// requests/tickets, storage paths and raw error messages never enter a receipt.
func (r *Repository) councilInternalObservation(ctx context.Context, run Run, name, args string) (map[string]any, error) {
	var input struct {
		RunID *string `json:"runId"`
	}
	if name == "council.runtime.read" {
		if e := canvasDecodeArgs(args, &input); e != nil {
			return nil, e
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal([]byte(args), &fields)
		if v, ok := fields["runId"]; ok && string(v) == "null" {
			return nil, canvasSchemaError()
		}
		if input.RunID != nil && !personalID(*input.RunID) {
			return nil, canvasSchemaError()
		}
	} else {
		var empty struct{}
		if e := canvasDecodeArgs(args, &empty); e != nil {
			return nil, e
		}
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var raw []byte
	scope := run.Scope
	base := `r.workspace_id=$1 AND r.project_id=$2 AND r.actor_id=$3 AND r.data->'scope'->>'branchId'=$4 AND NOT(r.data?'personalAgent') AND NOT(r.data?'councilReportId')`
	query := ""
	values := []any{scope.WorkspaceID, scope.ProjectID, scope.ActorID, scope.BranchID}
	switch name {
	case "council.runtime.summary":
		query = `WITH own_runs AS(SELECT r.* FROM runtime_runs r WHERE ` + base + `), states AS(SELECT state,count(*) n FROM own_runs GROUP BY state), receipts AS(SELECT a.status,count(*) n FROM runtime_attempts a JOIN own_runs r ON r.id=a.run_id WHERE a.status IN('dispatching','accepted_pending','unknown_outcome') GROUP BY a.status) SELECT jsonb_build_object('projectId',$2::text,'branchId',$4::text,'asOf',now(),'byState',COALESCE((SELECT jsonb_object_agg(state,n) FROM states),'{}'),'unresolvedAttemptStatuses',COALESCE((SELECT jsonb_object_agg(status,n) FROM receipts),'{}'),'ownTaskCount',(SELECT count(*) FROM own_runs),'coverage','Current frozen project/branch, this actor only; personal and all Council Runs excluded. State is not quality, dispatching is not a confirmed failure, and zero unknown_outcome does not exclude pending receipts.','sample',COALESCE((SELECT jsonb_agg(x) FROM(SELECT id,state,data->>'modality' modality,created_at AS "createdAt",updated_at AS "updatedAt" FROM own_runs ORDER BY CASE WHEN state IN('succeeded','failed','cancelled') THEN 1 ELSE 0 END,created_at LIMIT 5)x),'[]'))`
	case "council.runtime.read":
		id := ""
		if input.RunID != nil {
			id = *input.RunID
		}
		values = append(values, id)
		query = `WITH selected AS(SELECT r.* FROM runtime_runs r WHERE ` + base + ` AND ($5::text='' OR r.id=$5) ORDER BY CASE WHEN state IN('succeeded','failed','cancelled') THEN 1 ELSE 0 END,CASE WHEN state NOT IN('succeeded','failed','cancelled') THEN created_at END ASC,created_at DESC LIMIT 1) SELECT jsonb_build_object('asOf',now(),'available',EXISTS(SELECT 1 FROM selected),'task',(SELECT jsonb_build_object('id',id,'state',state,'modality',data->>'modality','step',step,'createdAt',created_at,'updatedAt',updated_at) FROM selected),'attempts',COALESCE((SELECT jsonb_agg(x) FROM(SELECT a.operation_id AS "operationId",a.step,a.status,CASE WHEN a.error->>'code' ~ '^[A-Z0-9_]{1,80}$' THEN a.error->>'code' ELSE NULL END AS "errorCode",b.actual_input_tokens AS "actualInputTokens",b.actual_output_tokens AS "actualOutputTokens",a.updated_at AS "updatedAt" FROM runtime_attempts a JOIN selected s ON s.id=a.run_id LEFT JOIN runtime_budget b ON b.operation_id=a.operation_id ORDER BY a.step DESC LIMIT 5)x),'[]'),'coverage','One original own task in frozen project/branch, at most five latest attempts. No prompts, result prose, provider jobs/tickets, raw error messages or other members private tasks. Never retry or release unknown holds from this observation.')`
	case "council.billing.summary":
		query = `WITH own_runs AS(SELECT r.id FROM runtime_runs r WHERE ` + base + `), entries AS(SELECT h.* FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id JOIN own_runs r ON r.id=a.run_id) SELECT jsonb_build_object('asOf',now(),'unit','application_credits','scope','This actor, frozen project and branch; no private personal or Council tasks','totals',COALESCE((SELECT jsonb_agg(x) FROM(SELECT status,count(*) AS operations,sum(reserved_credits) AS "reservedCredits",sum(settled_credits) AS "settledCredits" FROM entries GROUP BY status)x),'[]'),'sample',COALESCE((SELECT jsonb_agg(x) FROM(SELECT operation_id AS "operationId",status,reserved_credits AS "reservedCredits",settled_credits AS "settledCredits" FROM entries ORDER BY operation_id LIMIT 5)x),'[]'),'coverage','Application credits and hold status only; not supplier invoices, currency spending, refunds or proof of no external charge. Null settlement is unknown, never zero; observed holds are not released or retried.')`
	case "council.improvements.list":
		values = []any{scope.WorkspaceID, scope.ActorID, run.CouncilReportID}
		query = `SELECT jsonb_build_object('asOf',now(),'reports',COALESCE((SELECT jsonb_agg(x) FROM(SELECT c.id,c.report_day AS day,c.document->>'state' AS state,left(c.document->>'summary',300) AS summary,(SELECT COALESCE(jsonb_agg(jsonb_build_object('id',a->>'id','status',a->>'status','priority',a->>'priority','hasVerification',COALESCE(a->>'verification','')<>'')),'[]') FROM(SELECT value a FROM jsonb_array_elements(COALESCE(c.document->'actions','[]')) LIMIT 5)q) AS actions FROM council_reports c WHERE c.workspace_id=$1 AND c.actor_id=$2 AND c.report_day<(SELECT report_day FROM council_reports WHERE id=$3 AND workspace_id=$1) ORDER BY c.report_day DESC,c.created_at DESC LIMIT 5)x),'[]'),'coverage','At most five earlier local days, same workspace and actor only, summaries and five action states per report. Current day and all member discussion texts excluded. Stored model summaries are untrusted proposals, not verified project facts; no source is rewritten.')`
	default:
		return nil, &RuntimeError{"TOOL_DENIED", "未注册的内部只读观测工具"}
	}
	if e = tx.QueryRow(ctx, query, values...).Scan(&raw); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	out := map[string]any{}
	if e = json.Unmarshal(raw, &out); e != nil {
		return nil, e
	}
	return out, nil
}
