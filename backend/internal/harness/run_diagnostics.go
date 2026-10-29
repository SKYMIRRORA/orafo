package harness

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// RunDiagnosticsV1 is a private, body-free projection of original records.
// No displayed row is an instruction, a quote approval or a new execution.
type RunDiagnosticsV1 struct {
	SchemaVersion   int                   `json:"schemaVersion"`
	Identity        RunTraceIdentity      `json:"identity"`
	Run             RunTraceRun           `json:"run"`
	UpdatedAt       time.Time             `json:"updatedAt"`
	SourceAvailable bool                  `json:"sourceAvailable"`
	Parameters      []DiagnosticParameter `json:"parameters"`
	Attempts        []DiagnosticAttempt   `json:"attempts"`
	Events          []DiagnosticEvent     `json:"events"`
	Omissions       []string              `json:"omissions"`
}
type DiagnosticParameter struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Source string `json:"source"`
}
type DiagnosticFee struct {
	PriceVersion    string    `json:"priceVersion"`
	SKU             string    `json:"sku"`
	ReservedCredits string    `json:"reservedCredits"`
	SettledCredits  *string   `json:"settledCredits,omitempty"`
	ReleasedCredits *string   `json:"releasedCredits,omitempty"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
type DiagnosticAttempt struct {
	OperationID     string                `json:"operationId"`
	Step            int                   `json:"step"`
	Status          string                `json:"status"`
	CreatedAt       time.Time             `json:"createdAt"`
	UpdatedAt       time.Time             `json:"updatedAt"`
	ProviderModel   string                `json:"providerModel,omitempty"`
	ProviderAdapter string                `json:"providerAdapter,omitempty"`
	DispatchState   string                `json:"dispatchState,omitempty"`
	FailureCode     string                `json:"failureCode,omitempty"`
	Certainty       string                `json:"certainty,omitempty"`
	Parameters      []DiagnosticParameter `json:"parameters"`
	Fee             *DiagnosticFee        `json:"fee,omitempty"`
}
type DiagnosticEvent struct {
	Seq         int64     `json:"seq"`
	Type        string    `json:"type"`
	OccurredAt  time.Time `json:"occurredAt"`
	OperationID string    `json:"operationId,omitempty"`
}

var diagnosticCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/ -]{0,127}$`)

func diagnosticLabel(value string) string {
	if !diagnosticCode.MatchString(value) || strings.Contains(value, "://") || strings.HasPrefix(strings.ToLower(value), "sk-") {
		return ""
	}
	return value
}

type diagnosticField struct {
	key  string
	path []string
	kind string
}

var diagnosticRunFields = []diagnosticField{
	{"size", []string{"size"}, "string"},
	{"budget.maxSteps", []string{"budget", "maxSteps"}, "number"}, {"budget.maxImages", []string{"budget", "maxImages"}, "number"}, {"budget.maxAudio", []string{"budget", "maxAudio"}, "number"}, {"budget.maxVideos", []string{"budget", "maxVideos"}, "number"}, {"budget.maxOutputTokens", []string{"budget", "maxOutputTokens"}, "number"}, {"budget.maxDurationSeconds", []string{"budget", "maxDurationSeconds"}, "number"},
	{"video.durationSeconds", []string{"video", "durationSeconds"}, "number"}, {"video.resolution", []string{"video", "resolution"}, "string"}, {"video.ratio", []string{"video", "ratio"}, "string"}, {"video.model", []string{"video", "model"}, "string"},
	{"speech.voice", []string{"speech", "voice"}, "string"}, {"speech.language", []string{"speech", "language"}, "string"}, {"speech.model", []string{"speech", "model"}, "string"}, {"speech.sampleRate", []string{"speech", "sampleRate"}, "number"}, {"speech.format", []string{"speech", "format"}, "string"},
	{"text.thinking", []string{"text", "thinking"}, "string"},
}
var diagnosticRequestFields = []diagnosticField{
	{"count", []string{"count"}, "number"}, {"maxOutputTokens", []string{"maxOutputTokens"}, "number"}, {"size", []string{"size"}, "string"},
	{"video.durationSeconds", []string{"video", "durationSeconds"}, "number"}, {"video.resolution", []string{"video", "resolution"}, "string"}, {"video.ratio", []string{"video", "ratio"}, "string"}, {"video.model", []string{"video", "model"}, "string"},
	{"speech.voice", []string{"speech", "voice"}, "string"}, {"speech.language", []string{"speech", "language"}, "string"}, {"speech.model", []string{"speech", "model"}, "string"}, {"speech.sampleRate", []string{"speech", "sampleRate"}, "number"}, {"speech.format", []string{"speech", "format"}, "string"},
	{"text.thinking", []string{"text", "thinking"}, "string"},
}

// Expressions, keys and JSON paths come only from the fixed lists above.
// Preserve field presence/type before Go decoding can turn missing values into
// zero. Body fields such as messages, speech.text and prompts are never selected.
func diagnosticParameterProjectionSQL(base string, fields []diagnosticField) string {
	parts := []string{}
	for _, field := range fields {
		expr := base
		for _, segment := range field.path {
			expr += "->'" + segment + "'"
		}
		parts = append(parts, "'"+field.key+"',CASE WHEN jsonb_typeof("+expr+")='"+field.kind+"' AND length(("+expr+")#>>'{}')<=128 THEN "+expr+" ELSE NULL END")
	}
	return "jsonb_strip_nulls(jsonb_build_object(" + strings.Join(parts, ",") + "))"
}
func diagnosticParametersFromJSON(raw []byte, fields []diagnosticField, origin string) []DiagnosticParameter {
	out := []DiagnosticParameter{}
	values := map[string]json.RawMessage{}
	if len(raw) > 8192 || json.Unmarshal(raw, &values) != nil {
		return out
	}
	for _, field := range fields {
		value, exists := values[field.key]
		if !exists {
			continue
		}
		text := ""
		if field.kind == "string" {
			var decoded string
			if json.Unmarshal(value, &decoded) == nil {
				text = diagnosticLabel(decoded)
			}
		} else if len(value) > 0 && value[0] != '"' {
			var number json.Number
			if json.Unmarshal(value, &number) == nil {
				if n, err := strconv.ParseInt(string(number), 10, 64); err == nil && n >= 0 && n <= 1000000000 {
					text = strconv.FormatInt(n, 10)
				}
			}
		}
		if text != "" {
			out = append(out, DiagnosticParameter{field.key, text, origin})
		}
	}
	return out
}

// RunDiagnostics uses one short repeatable-read transaction. The original Run
// is loaded internally for its frozen scope and specialized authority. Attempt
// and event queries extract only allowlisted metadata; no body leaves this
// projection and no ledger or execution state is written.
func (r *Repository) RunDiagnostics(ctx context.Context, seed Run) (RunDiagnosticsV1, error) {
	out := RunDiagnosticsV1{SchemaVersion: 1, Parameters: []DiagnosticParameter{}, Attempts: []DiagnosticAttempt{}, Events: []DiagnosticEvent{}, Omissions: []string{
		"参数来自原Run快照或原attempt冻结请求；默认、工作室覆盖和本次覆盖的层级目前未分别记录，不从现行配置倒推。",
		"attempt创建与更新时间是原记录生命周期；HTTP逐次发送/响应跨度未独立采集，不把它们当网络耗时。",
		"费用仅来自原operation的工作室账本；未记录不等于零，不按当前价目估算，也不证明用户已批准或供应商已结算。",
	}}
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, seed.ID))
	if err != nil {
		return out, err
	}
	if run.Scope.WorkspaceID != seed.Scope.WorkspaceID || run.Scope.ActorID != seed.Scope.ActorID || run.Scope.ProjectID != seed.Scope.ProjectID || run.Scope.BranchID != seed.Scope.BranchID {
		return out, pgx.ErrNoRows
	}
	sourceRun := run
	sourceLimited := len(run.Scope.ObjectIDs) > 32
	if sourceLimited {
		sourceRun.Scope.ObjectIDs = nil
		out.Omissions = append(out.Omissions, "原来源超过32项，仅核对当前工程和分支权限，未逐项确认来源可用性。")
	}
	source, err := traceSource(ctx, tx, sourceRun)
	if err != nil {
		return out, err
	}
	out.Identity = RunTraceIdentity{run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID, run.Scope.BranchID, run.ID}
	out.Run = RunTraceRun{run.Revision, run.State, run.Modality, run.CreatedAt}
	out.UpdatedAt = run.UpdatedAt
	out.SourceAvailable = source.Available && !sourceLimited
	var recordedParameters []byte
	if err = tx.QueryRow(ctx, "SELECT "+diagnosticParameterProjectionSQL("data", diagnosticRunFields)+" FROM runtime_runs WHERE id=$1", run.ID).Scan(&recordedParameters); err != nil {
		return out, err
	}
	out.Parameters = diagnosticParametersFromJSON(recordedParameters, diagnosticRunFields, "run_snapshot")
	rows, err := tx.Query(ctx, `SELECT a.operation_id,a.step,a.status,a.created_at,a.updated_at,
 COALESCE(jsonb_typeof(a.result->'execution')='object' AND jsonb_typeof(a.result->'execution'->'schemaVersion')='number' AND a.result->'execution'->>'schemaVersion'='1' AND jsonb_typeof(a.result->'execution'->'operationId')='string' AND a.result->'execution'->>'operationId'=a.operation_id AND jsonb_typeof(a.result->'execution'->'modality')='string' AND a.result->'execution'->>'modality'=a.request->>'modality',false),
 CASE WHEN jsonb_typeof(a.result->'execution'->'providerModel')='string' AND length(a.result->'execution'->>'providerModel')<=128 THEN a.result->'execution'->>'providerModel' ELSE '' END,
 CASE WHEN jsonb_typeof(a.result->'execution'->'providerAdapter')='string' AND length(a.result->'execution'->>'providerAdapter')<=128 THEN a.result->'execution'->>'providerAdapter' ELSE '' END,
 CASE WHEN jsonb_typeof(a.result->'execution'->'dispatchState')='string' AND length(a.result->'execution'->>'dispatchState')<=128 THEN a.result->'execution'->>'dispatchState' ELSE '' END,
 CASE WHEN jsonb_typeof(a.error->'code')='string' AND length(a.error->>'code')<=128 THEN a.error->>'code' ELSE '' END,
 CASE WHEN a.error->>'certainty' IN('unknown','confirmed_failed') THEN a.error->>'certainty' ELSE NULL END,
 `+diagnosticParameterProjectionSQL("a.request", diagnosticRequestFields)+`,
 h.price_version,h.sku,h.reserved_credits,h.settled_credits,h.status,h.created_at,h.updated_at
 FROM runtime_attempts a LEFT JOIN billing_holds h ON h.workspace_id=$2::uuid AND h.operation_id=a.operation_id
 WHERE a.run_id=$1 ORDER BY a.step,a.operation_id LIMIT 33`, run.ID, run.Scope.WorkspaceID)
	if err != nil {
		return out, err
	}
	operations := map[string]bool{}
	for rows.Next() {
		var a DiagnosticAttempt
		var executionMatches bool
		var model, adapter, dispatch, code, certainty, version, sku, status *string
		var requestParameters []byte
		var reserved, settled *int64
		var created, updated *time.Time
		if err = rows.Scan(&a.OperationID, &a.Step, &a.Status, &a.CreatedAt, &a.UpdatedAt, &executionMatches, &model, &adapter, &dispatch, &code, &certainty, &requestParameters, &version, &sku, &reserved, &settled, &status, &created, &updated); err != nil {
			rows.Close()
			return out, err
		}
		if len(out.Attempts) == 32 {
			out.Omissions = append(out.Omissions, "最多读取32条原attempt；更早或额外记录未列出。")
			break
		}
		a.Parameters = []DiagnosticParameter{}
		set := func(p *string) string {
			if p == nil {
				return ""
			}
			return diagnosticLabel(*p)
		}
		if executionMatches {
			a.ProviderModel = set(model)
			a.ProviderAdapter = set(adapter)
			a.DispatchState = set(dispatch)
		}
		a.FailureCode = set(code)
		a.Certainty = set(certainty)
		a.Parameters = diagnosticParametersFromJSON(requestParameters, diagnosticRequestFields, "attempt_request")
		if version != nil && sku != nil && reserved != nil && status != nil && created != nil && updated != nil {
			if *reserved < 1 || settled != nil && (*settled < 0 || *settled > *reserved) {
				rows.Close()
				return out, &RuntimeError{"RUN_DIAGNOSTICS_INVALID_LEDGER", "原账本数额无法核对，未推算本次费用。"}
			}
			fee := &DiagnosticFee{PriceVersion: diagnosticLabel(*version), SKU: diagnosticLabel(*sku), ReservedCredits: strconv.FormatInt(*reserved, 10), Status: *status, CreatedAt: *created, UpdatedAt: *updated}
			switch *status {
			case "held":
			case "settled":
				if settled != nil {
					v := strconv.FormatInt(*settled, 10)
					fee.SettledCredits = &v
					released := strconv.FormatInt(*reserved-*settled, 10)
					fee.ReleasedCredits = &released
				}
			case "released":
				released := strconv.FormatInt(*reserved, 10)
				fee.ReleasedCredits = &released
			default:
				rows.Close()
				return out, &RuntimeError{"RUN_DIAGNOSTICS_INVALID_LEDGER", "原账本状态无法核对。"}
			}
			a.Fee = fee
		}
		operations[a.OperationID] = true
		out.Attempts = append(out.Attempts, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	events, err := tx.Query(ctx, `SELECT seq,event_type,occurred_at,CASE WHEN length(payload->>'operationId')<=192 THEN payload->>'operationId' ELSE NULL END FROM runtime_events WHERE run_id=$1 AND event_type IN('run.accepted','run.state_changed','attempt.intent_saved','attempt.succeeded','attempt.failed','attempt.unknown_outcome','attempt.accepted_pending','attempt.unknown','attempt.submitted','attempt.cancelled') ORDER BY seq LIMIT 201`, run.ID)
	if err != nil {
		return out, err
	}
	for events.Next() {
		var v DiagnosticEvent
		var op *string
		if err = events.Scan(&v.Seq, &v.Type, &v.OccurredAt, &op); err != nil {
			events.Close()
			return out, err
		}
		if len(out.Events) == 200 {
			out.Omissions = append(out.Omissions, "最多读取200条原事件；未显示完整事件流。")
			break
		}
		if op != nil && operations[*op] {
			v.OperationID = *op
		}
		out.Events = append(out.Events, v)
	}
	err = events.Err()
	events.Close()
	if err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	return out, nil
}
