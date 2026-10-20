package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
	"time"
)

type SeriesControlV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	OperationID      string `json:"operationId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	MasterDigest     string `json:"masterDigest"`
	Kind             string `json:"kind"`
	Reason           string `json:"reason"`
	RunID            string `json:"runId,omitempty"`
}

func (v SeriesControlV1) Validate() error {
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || !domain.ValidSHA256(v.MasterDigest) || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 1000 {
		return invocationError("SERIES_CONTROL_INVALID", "请选择明确操作并保留原因")
	}
	for _, id := range []string{v.InvocationID, v.OperationID, v.BranchID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("SERIES_CONTROL_INVALID", "原制作和操作身份无效")
		}
	}
	if v.Kind == "recover-local" {
		if !domain.ValidProjectRecipeID(v.RunID) {
			return invocationError("SERIES_CONTROL_INVALID", "请固定原本地任务")
		}
	} else if v.RunID != "" || v.Kind != "pause" && v.Kind != "resume" && v.Kind != "end" {
		return invocationError("SERIES_CONTROL_INVALID", "不支持此制作控制")
	}
	return nil
}
func (v *SeriesControlV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesControlV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "masterDigest", "kind", "reason"}, []string{"runId"}); e != nil {
		return e
	}
	*v = SeriesControlV1(p)
	return v.Validate()
}

type SeriesControlReceiptV1 struct {
	SchemaVersion    int                    `json:"schemaVersion"`
	Kind             string                 `json:"kind"`
	State            string                 `json:"state"`
	Scope            SkillInvocationScopeV1 `json:"scope"`
	InvocationID     string                 `json:"invocationId"`
	OperationID      string                 `json:"operationId"`
	Request          *SeriesControlV1       `json:"request"`
	CanonicalRequest string                 `json:"canonicalRequest"`
	RequestHash      string                 `json:"requestHash"`
	Revision         int64                  `json:"revision"`
	Control          string                 `json:"control"`
	Code             string                 `json:"code"`
	Message          string                 `json:"message"`
	RecordedAt       *time.Time             `json:"recordedAt"`
}

func seriesControlCanonical(scope SkillInvocationScopeV1, in SeriesControlV1) (string, string) {
	b := marshal(struct {
		Scope   SkillInvocationScopeV1 `json:"scope"`
		Request SeriesControlV1        `json:"request"`
	}{scope, in})
	return string(b), imageHash(b)
}
func scanSeriesControl(row rowScanner) (SeriesControlReceiptV1, error) {
	var v SeriesControlReceiptV1
	var id, parent, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return v, e
	}
	bad := func() (SeriesControlReceiptV1, error) {
		return SeriesControlReceiptV1{}, invocationError("SERIES_CONTROL_UNVERIFIABLE", "原控制记录无法完整核验")
	}
	if json.Unmarshal(raw, &v) != nil || v.SchemaVersion != 1 || v.Kind != "series-control-receipt" || v.State != state || v.InvocationID != parent || v.OperationID != id || v.Request == nil || v.Request.Validate() != nil || v.Request.OperationID != id || v.Request.InvocationID != parent || v.Request.BranchID != v.Scope.BranchID || kind != "control."+v.Request.Kind || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.Message == "" || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return bad()
	}
	c, h := seriesControlCanonical(v.Scope, *v.Request)
	if c != canonical || h != hash {
		return bad()
	}
	if state == "applied" {
		want := map[string]string{"pause": "paused", "resume": "", "end": "ending", "recover-local": ""}[v.Request.Kind]
		if v.Revision != v.Request.ExpectedRevision+1 || v.Control != want || v.Code != "SERIES_CONTROL_APPLIED" {
			return bad()
		}
	} else if state != "rejected" || v.Code != "SERIES_CONTROL_REJECTED" || v.Revision != 0 || v.Control != "" {
		return bad()
	}
	return v, nil
}
func (r *Repository) SeriesControlReceipt(ctx context.Context, scope Scope, parent, id string) (SeriesControlReceiptV1, error) {
	out := SeriesControlReceiptV1{SchemaVersion: 1, Kind: "series-control-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, OperationID: id, Code: "SERIES_CONTROL_NOT_FOUND", Message: "尚未读到原控制记录，请保留原身份核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, invocationError("SERIES_CONTROL_INVALID", "原身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM series_adaptation_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := scanSeriesControl(tx.QueryRow(ctx, "SELECT "+seriesActionColumns+" FROM series_adaptation_actions WHERE operation_id=$1", id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, pgx.ErrNoRows
	}
	return v, nil
}

// Pause/end stop future dispatch. An already dispatched local computation may
// finish its exact original output; neither action invents a settled outcome.
func (r *Repository) ControlSeriesAdaptation(ctx context.Context, scope Scope, in SeriesControlV1) (SeriesControlReceiptV1, error) {
	var out SeriesControlReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	parent, e := lockProduction(ctx, tx, in.InvocationID)
	if e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	v, e := seriesInvocationTx(ctx, tx, in.InvocationID)
	if e != nil {
		return out, e
	}
	if v.Scope != invocationIdentity(scope) || parent.DomainProfile == nil || parent.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || invocationIdentity(parent.Scope) != v.Scope {
		return out, pgx.ErrNoRows
	}
	canonical, hash := seriesControlCanonical(v.Scope, in)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-action:"+in.OperationID); e != nil {
		return out, e
	}
	old, e := scanSeriesControl(tx.QueryRow(ctx, "SELECT "+seriesActionColumns+" FROM series_adaptation_actions WHERE operation_id=$1", in.OperationID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.Scope != v.Scope {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原控制身份不能替换内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var pending, enabled, within bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_actions WHERE invocation_id=n.invocation_id AND state='received'),EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),now()<n.created_at+make_interval(secs=>(n.plan->'input'->'budget'->>'wallTimeSeconds')::integer) FROM series_adaptation_invocations n WHERE invocation_id=$1`, in.InvocationID).Scan(&pending, &enabled, &within)
	if e != nil {
		return out, e
	}
	reason := ""
	if pending || v.Revision != in.ExpectedRevision || v.Plan.MasterDigest != in.MasterDigest {
		reason = "原修订或尚待核对的修改已变化"
	} else if v.Control == "ending" || v.Control == "ended" || v.Stage == "complete" || parent.State.Terminal() {
		reason = "本次制作已完成或正在结束，已有成果仍保留"
	} else if in.Kind == "pause" && v.Control != "" {
		reason = "本次制作已经暂停"
	} else if in.Kind == "resume" && (v.Control != "paused" || !enabled || !within) {
		reason = "原制作未暂停，或安装及制作时限已变化"
	} else if in.Kind == "recover-local" && (v.Control != "" || !enabled || !within) {
		reason = "原本地任务暂不满足继续条件"
	}
	if reason == "" && in.Kind == "recover-local" {
		var allowed bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.run_id=$2 AND g.kind IN('board','video','assembly') AND g.state='unknown' AND r.state='interrupted' AND r.data->>'modality'='local' AND r.workspace_id=$3 AND r.project_id=$4 AND r.actor_id=$5 AND NOT EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id))`, in.InvocationID, in.RunID, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&allowed)
		if e != nil {
			return out, e
		}
		if allowed {
			var kind string
			var raw []byte
			if e = tx.QueryRow(ctx, `SELECT kind,pin FROM series_adaptation_generations WHERE invocation_id=$1 AND run_id=$2`, in.InvocationID, in.RunID).Scan(&kind, &raw); e != nil {
				return out, e
			}
			dispatch, _, err := seriesLocalDispatch(kind, raw)
			if err != nil {
				return out, err
			}
			if _, _, err = seriesOriginalLocalTx(ctx, tx, parent, dispatch); err != nil {
				return out, err
			}
		}
		if !allowed {
			reason = "此原记录不是可按固定输入恢复的本地任务；外部未知请求须继续核对"
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = SeriesControlReceiptV1{SchemaVersion: 1, Kind: "series-control-receipt", State: "applied", Scope: v.Scope, InvocationID: in.InvocationID, OperationID: in.OperationID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Revision: in.ExpectedRevision + 1, Control: map[string]string{"pause": "paused", "resume": "", "end": "ending", "recover-local": ""}[in.Kind], Code: "SERIES_CONTROL_APPLIED", Message: "原控制已登记；已经派发的任务仍按原记录结算，未知结果不会被清除", RecordedAt: &at}
	if reason != "" {
		out.State = "rejected"
		out.Code = "SERIES_CONTROL_REJECTED"
		out.Message = reason
		out.Revision = 0
		out.Control = ""
	} else {
		if e = r.applySeriesTranslationControlTx(ctx, tx, parent, in); e != nil {
			return out, e
		}
		if e = r.applySeriesSoundControlTx(ctx, tx, parent, in); e != nil {
			return out, e
		}
		control := map[string]string{"pause": "pause", "resume": "", "end": "cancel", "recover-local": ""}[in.Kind]
		if in.Kind == "recover-local" {
			if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='queued',reason='用户明确继续同一固定本地任务',updated_at=now() WHERE invocation_id=$1 AND run_id=$2 AND state='unknown'`, in.InvocationID, in.RunID); e != nil {
				return out, e
			}
			if e = productionRunState(ctx, tx, in.RunID, Queued, ""); e != nil {
				return out, e
			}
		}
		if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2 WHERE id=$1`, in.InvocationID, control); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_invocations SET revision=revision+1,control=$2,updated_at=now() WHERE invocation_id=$1`, in.InvocationID, out.Control); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_revisions(invocation_id,revision,snapshot,actor_id,operation_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM series_adaptation_invocations n WHERE invocation_id=$1`, in.InvocationID, in.OperationID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, in.InvocationID, "orafo-plan-"+in.InvocationID, in.OperationID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_actions(operation_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.OperationID, in.InvocationID, "control."+in.Kind, out.State, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanSeriesControl(tx.QueryRow(ctx, "SELECT "+seriesActionColumns+" FROM series_adaptation_actions WHERE operation_id=$1", in.OperationID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
