package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"time"
)

type NarrationControlV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	MessageID        string `json:"messageId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	SourceDigest     string `json:"sourceDigest"`
	Kind             string `json:"kind"`
	Reason           string `json:"reason"`
}

func (v NarrationControlV1) Validate() error {
	if (domain.NarrationPackageRequestV1{SchemaVersion: v.SchemaVersion, InvocationID: v.InvocationID, BranchID: v.BranchID, ExpectedRevision: v.ExpectedRevision, SourceDigest: v.SourceDigest}).Validate() != nil || !domain.ValidProjectRecipeID(v.MessageID) || (v.Kind != "pause" && v.Kind != "resume" && v.Kind != "end") || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 1000 {
		return invocationError("NARRATION_CONTROL_INVALID", "请选择暂停、继续原任务或结束本次制作，并写明理由")
	}
	return nil
}
func (v *NarrationControlV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationControlV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"schemaVersion", "invocationId", "messageId", "branchId", "expectedRevision", "sourceDigest", "kind", "reason"}); e != nil {
		return e
	}
	*v = NarrationControlV1(p)
	return v.Validate()
}

type NarrationControlReceiptV1 struct {
	SchemaVersion       int                    `json:"schemaVersion"`
	Kind                string                 `json:"kind"`
	State               string                 `json:"state"`
	Scope               SkillInvocationScopeV1 `json:"scope"`
	InvocationID        string                 `json:"invocationId"`
	MessageID           string                 `json:"messageId"`
	Request             *NarrationControlV1    `json:"request"`
	CanonicalRequest    string                 `json:"canonicalRequest"`
	RequestHash         string                 `json:"requestHash"`
	Revision            int64                  `json:"revision"`
	Control             string                 `json:"control"`
	RunIDs              []string               `json:"runIds"`
	TranscriptionJobIDs []string               `json:"transcriptionJobIds"`
	Code                string                 `json:"code"`
	Message             string                 `json:"message"`
	RecordedAt          *time.Time             `json:"recordedAt"`
}

func narrationControlCanonical(sc SkillInvocationScopeV1, in NarrationControlV1) (string, string) {
	b := marshal(struct {
		Scope   SkillInvocationScopeV1 `json:"scope"`
		Request NarrationControlV1     `json:"request"`
	}{sc, in})
	return string(b), imageHash(b)
}
func scanNarrationControl(row rowScanner) (NarrationControlReceiptV1, error) {
	var out NarrationControlReceiptV1
	var id, parent, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	bad := func() (NarrationControlReceiptV1, error) {
		return NarrationControlReceiptV1{}, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原暂停或结束回执无法核对")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "narration-control-receipt" || out.Request == nil || out.Request.Validate() != nil || out.InvocationID != parent || out.MessageID != id || out.Request.InvocationID != parent || out.Request.MessageID != id || kind != "control."+out.Request.Kind || out.Request.BranchID != out.Scope.BranchID || out.State != state || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.CanonicalRequest != canonical || out.RequestHash != hash || out.Message == "" {
		return bad()
	}
	c, h := narrationControlCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash {
		return bad()
	}
	if state == "applied" {
		control := out.Request.Kind
		if control == "resume" {
			control = ""
		}
		if control == "end" {
			control = "cancel"
		}
		if out.Revision != out.Request.ExpectedRevision+1 || out.Control != control || out.Code != "NARRATION_CONTROL_APPLIED" {
			return bad()
		}
	} else if state != "rejected" || out.Code != "NARRATION_CONTROL_REJECTED" || out.Revision != 0 || len(out.RunIDs) != 0 || len(out.TranscriptionJobIDs) != 0 {
		return bad()
	}
	return out, nil
}
func (r *Repository) NarrationControlReceipt(ctx context.Context, scope Scope, parent, id string) (NarrationControlReceiptV1, error) {
	out := NarrationControlReceiptV1{SchemaVersion: 1, Kind: "narration-control-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: id, RunIDs: []string{}, TranscriptionJobIDs: []string{}, Code: "NARRATION_CONTROL_NOT_FOUND", Message: "尚未读到原控制记录，请保留原提交核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, invocationError("NARRATION_CONTROL_INVALID", "原控制身份无效")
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
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := scanNarrationControl(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, id))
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

func (s *Service) ControlNarrationMethod(ctx context.Context, scope Scope, in NarrationControlV1) (NarrationControlReceiptV1, error) {
	var out NarrationControlReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if scope.BranchID != in.BranchID {
		return out, pgx.ErrNoRows
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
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
	if parent.DomainProfile == nil || parent.DomainProfile.Kind != domain.NarrationMethodProfileV1 || invocationIdentity(parent.Scope) != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	canonical, hash := narrationControlCanonical(invocationIdentity(scope), in)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "narration-action:"+in.MessageID); e != nil {
		return out, e
	}
	old, e := scanNarrationControl(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, in.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.Scope != invocationIdentity(scope) {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原控制身份不能替换为其他内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var revision int64
	var stage string
	var raw []byte
	var enabled, within, pending bool
	e = tx.QueryRow(ctx, `SELECT revision,stage,plan,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer),EXISTS(SELECT 1 FROM narration_method_actions WHERE invocation_id=n.invocation_id AND state='received') FROM narration_method_invocations n WHERE invocation_id=$1 AND actor_id=$2`, in.InvocationID, scope.ActorID).Scan(&revision, &stage, &raw, &enabled, &within, &pending)
	if e != nil {
		return out, e
	}
	var plan domain.NarrationMethodInitialPlanV1
	if json.Unmarshal(raw, &plan) != nil {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白计划无法核对")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = NarrationControlReceiptV1{SchemaVersion: 1, Kind: "narration-control-receipt", State: "applied", Scope: invocationIdentity(scope), InvocationID: in.InvocationID, MessageID: in.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, RunIDs: []string{}, TranscriptionJobIDs: []string{}, RecordedAt: &at, Code: "NARRATION_CONTROL_APPLIED", Message: "原控制意图已登记；已发出的请求仍按原记录核对"}
	reason := ""
	if revision != in.ExpectedRevision || plan.SourceDigest != in.SourceDigest || pending {
		reason = "原修订或尚待核对操作已变化"
	} else if stage == "complete" || parent.Control == "cancel" || parent.State.Terminal() {
		reason = "原制作已经完成或结束，原成果仍可读取"
	} else if in.Kind == "resume" && (parent.Control != "pause" || !enabled || !within) {
		reason = "原制作未暂停，或者原安装、时限已经变化"
	} else if in.Kind == "pause" && parent.Control == "pause" {
		reason = "原制作已经暂停"
	}
	if reason == "" {
		nested, e := tx.Begin(ctx)
		if e != nil {
			return out, e
		}
		cause := s.applyNarrationControl(ctx, nested, scope, in, parent, plan, &out)
		if cause != nil {
			if e = nested.Rollback(ctx); e != nil {
				return out, e
			}
			var re *RuntimeError
			var de *domain.Error
			known := errors.As(cause, &re) && (re.Code == "NARRATION_SOUND_UNKNOWN" || re.Code == "NARRATION_ASR_UNKNOWN" || re.Code == "NARRATION_SOUND_CONFLICT" || re.Code == "NARRATION_CONFIGURATION_CHANGED")
			known = known || errors.As(cause, &de) && (de.Code == "project_production_paused" || de.Code == "source_changed" || de.Code == "narration_source_changed")
			if known {
				reason = cause.Error()
			} else {
				return out, cause
			}
		} else if e = nested.Commit(ctx); e != nil {
			return out, e
		}
	}
	if reason != "" {
		out.State = "rejected"
		out.Code = "NARRATION_CONTROL_REJECTED"
		out.Message = reason
		out.Revision = 0
		out.Control = ""
		out.RunIDs = []string{}
		out.TranscriptionJobIDs = []string{}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_actions(message_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.MessageID, in.InvocationID, "control."+in.Kind, out.State, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanNarrationControl(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, in.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Service) applyNarrationControl(ctx context.Context, tx pgx.Tx, scope Scope, in NarrationControlV1, p ProductionPlan, plan domain.NarrationMethodInitialPlanV1, out *NarrationControlReceiptV1) error {
	control := in.Kind
	if control == "resume" {
		control = ""
	}
	if control == "end" {
		control = "cancel"
	}
	if _, e := tx.Exec(ctx, `UPDATE production_plans SET control=$2,revision=revision+1 WHERE id=$1`, p.ID, control); e != nil {
		return e
	}
	if in.Kind == "resume" {
		if e := checkProjectProduction(ctx, tx, scope); e != nil {
			return e
		}
		if e := data.VerifyFrozenNarrationMethodSourceTx(s.Repo.narrationSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, plan.Source); e != nil {
			return e
		}
	}
	rows, e := tx.Query(ctx, `SELECT run_id::text FROM narration_method_generations WHERE invocation_id=$1 AND run_id IS NOT NULL AND state IN('queued','running','unknown') ORDER BY run_id`, p.ID)
	if e != nil {
		return e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, id := range ids {
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, id))
		if e != nil {
			return e
		}
		if e = validateNarrationSoundRun(run); e != nil {
			return e
		}
		if run.ProductionDomain.InvocationID != p.ID || invocationIdentity(run.Scope) != invocationIdentity(scope) {
			return invocationError("NARRATION_METHOD_UNVERIFIABLE", "原声音不属于本次制作")
		}
		unknown, e := invocationUnresolved(ctx, tx, id)
		if e != nil {
			return e
		}
		if in.Kind == "resume" {
			if unknown || run.State == WaitingExternal || run.State == Interrupted {
				return invocationError("NARRATION_SOUND_UNKNOWN", "原声音仍有未明外部结果，只能核对原运行")
			}
			if !run.State.Terminal() {
				if e = s.Repo.checkNarrationSoundSourceTx(ctx, tx, run); e != nil {
					return e
				}
				if e = (&Activities{Gateway: s.Gateway}).checkNarrationSoundConfiguration(run); e != nil {
					return e
				}
			}
		}
		if run.State.Terminal() {
			continue
		}
		message := domain.NarrationMethodDerivedID(in.MessageID, "runtime-input", id)
		kind := in.Kind
		if kind == "end" {
			kind = "cancel"
		}
		input := Input{MessageID: message, RunID: id, Kind: kind, Text: in.Reason, ExpectedPlanRevision: run.PlanRevision}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,$3,$4,$5)`, message, id, kind, in.Reason, run.PlanRevision); e != nil {
			return e
		}
		if e = appendEvent(ctx, tx, id, "input.received", input); e != nil {
			return e
		}
		if in.Kind != "resume" {
			if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET control=$2,revision=revision+1,updated_at=now() WHERE id=$1`, id, control); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, id, message); e != nil {
			return e
		}
		out.RunIDs = append(out.RunIDs, id)
		// No child exists for a never-dispatched queued Run. End that exact Run
		// only when no original Attempt exists; an in-flight request is retained.
		if in.Kind == "end" && !unknown && (run.State == Queued || run.State == Paused) {
			if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET state='cancelled',reason=$2,revision=revision+1 WHERE id=$1 AND NOT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, id, in.Reason); e != nil {
				return e
			}
		}
	}
	rows, e = tx.Query(ctx, `SELECT g.transcription_job_id::text,j.state FROM narration_method_generations g JOIN transcription_jobs j ON j.id=g.transcription_job_id WHERE g.invocation_id=$1 AND g.state IN('queued','running','unknown') ORDER BY g.transcription_job_id`, p.ID)
	if e != nil {
		return e
	}
	type job struct{ id, state string }
	jobs := []job{}
	for rows.Next() {
		var j job
		if e = rows.Scan(&j.id, &j.state); e != nil {
			rows.Close()
			return e
		}
		jobs = append(jobs, j)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, j := range jobs {
		if in.Kind == "resume" && (j.state == "dispatching" || j.state == "receipt_saved" || j.state == "unknown_outcome") {
			return invocationError("NARRATION_ASR_UNKNOWN", "原转录仍在处理中或结果未明，请先核对")
		}
		if in.Kind == "end" {
			if _, e = tx.Exec(ctx, `UPDATE transcription_jobs SET state='cancelled',error_code='NARRATION_ENDED_BEFORE_DISPATCH',error_message=$2,updated_at=now() WHERE id=$1 AND state IN('queued','preparing') AND receipt IS NULL`, j.id, in.Reason); e != nil {
				return e
			}
		}
		out.TranscriptionJobIDs = append(out.TranscriptionJobIDs, j.id)
	}
	if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1`, p.ID); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_revisions(invocation_id,revision,snapshot,actor_id,message_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM narration_method_invocations n WHERE invocation_id=$1`, p.ID, in.MessageID); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, in.MessageID); e != nil {
		return e
	}
	out.Revision = in.ExpectedRevision + 1
	out.Control = control
	return nil
}
