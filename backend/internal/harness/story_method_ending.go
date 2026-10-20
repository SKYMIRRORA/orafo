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

type StoryMethodEndingRequestV1 struct {
	SchemaVersion              int    `json:"schemaVersion"`
	MessageID                  string `json:"messageId"`
	BranchID                   string `json:"branchId"`
	ExpectedInvocationRevision int64  `json:"expectedInvocationRevision"`
	Reason                     string `json:"reason"`
}

func (v *StoryMethodEndingRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodEndingRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"schemaVersion", "messageId", "branchId", "expectedInvocationRevision", "reason"}); e != nil {
		return e
	}
	*v = StoryMethodEndingRequestV1(p)
	return nil
}
func (v StoryMethodEndingRequestV1) validate(scope Scope) error {
	if v.SchemaVersion != 1 || !domain.ValidProjectRecipeID(v.MessageID) || v.BranchID != scope.BranchID || !domain.ValidProjectRecipeID(v.BranchID) || v.ExpectedInvocationRevision < 1 || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 200 {
		return invocationError("STORY_METHOD_ENDING_INVALID", "请核对本次制作并填写不超过 200 字的结束原因")
	}
	return nil
}

type StoryMethodEndingReceiptV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	State            string                      `json:"state"`
	Scope            SkillInvocationScopeV1      `json:"scope"`
	InvocationID     string                      `json:"invocationId"`
	MessageID        string                      `json:"messageId"`
	Request          *StoryMethodEndingRequestV1 `json:"request"`
	CanonicalRequest string                      `json:"canonicalRequest"`
	RequestHash      string                      `json:"requestHash"`
	Code             string                      `json:"code"`
	Message          string                      `json:"message"`
	RecordedAt       *time.Time                  `json:"recordedAt"`
}

func storyEndingCanonical(scope Scope, parent string, in StoryMethodEndingRequestV1) (string, string) {
	b := marshal(struct {
		Scope        SkillInvocationScopeV1     `json:"scope"`
		InvocationID string                     `json:"invocationId"`
		Request      StoryMethodEndingRequestV1 `json:"request"`
	}{invocationIdentity(scope), parent, in})
	return string(b), imageHash(b)
}
func scanStoryEnding(row rowScanner) (StoryMethodEndingReceiptV1, error) {
	var out StoryMethodEndingReceiptV1
	var c, h, state string
	var b []byte
	var at time.Time
	if e := row.Scan(&c, &h, &state, &b, &at); e != nil {
		return out, e
	}
	bad := func() (StoryMethodEndingReceiptV1, error) {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原结束请求无法完整核验")
	}
	if json.Unmarshal(b, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-ending-receipt" || out.State != state || out.Request == nil || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.CanonicalRequest != c || out.RequestHash != h || imageHash([]byte(c)) != h || out.MessageID != out.Request.MessageID || !domain.ValidProjectRecipeID(out.InvocationID) {
		return bad()
	}
	scope := Scope{WorkspaceID: out.Scope.WorkspaceID, ProjectID: out.Scope.ProjectID, BranchID: out.Scope.BranchID, ActorID: out.Scope.ActorID}
	ec, eh := storyEndingCanonical(scope, out.InvocationID, *out.Request)
	if out.Request.validate(scope) != nil || ec != c || eh != h || (state == "accepted" && out.Code != "STORY_METHOD_ENDING_ACCEPTED") || (state == "rejected" && out.Code != "STORY_METHOD_ENDING_REJECTED") || (state != "accepted" && state != "rejected") || out.Message == "" {
		return bad()
	}
	return out, nil
}

const storyEndingColumns = `canonical_request,request_hash,state,receipt,recorded_at`

func (r *Repository) StoryMethodEndingReceipt(ctx context.Context, scope Scope, parent, message string) (StoryMethodEndingReceiptV1, error) {
	out := StoryMethodEndingReceiptV1{SchemaVersion: 1, Kind: "story-method-ending-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: message, Code: "STORY_METHOD_ENDING_NOT_FOUND", Message: "未找到原结束请求；不会自动重新提交"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("STORY_METHOD_ENDING_INVALID", "原结束请求身份不完整")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := scanStoryEnding(tx.QueryRow(ctx, `SELECT `+storyEndingColumns+` FROM story_method_endings WHERE invocation_id=$1 AND message_id=$2 AND actor_id=$3`, parent, message, scope.ActorID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent || v.MessageID != message {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原结束请求范围不一致")
	}
	return v, tx.Commit(ctx)
}
func (r *Repository) EndStoryMethod(ctx context.Context, scope Scope, parent string, in StoryMethodEndingRequestV1) (StoryMethodEndingReceiptV1, error) {
	var out StoryMethodEndingReceiptV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidProjectRecipeID(parent) {
		return out, invocationError("STORY_METHOD_ENDING_INVALID", "请选择原制作")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, parent)
	if e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if invocationIdentity(p.Scope) != invocationIdentity(scope) || p.DomainProfile == nil || p.DomainProfile.Kind != "story-short-v1" || p.DomainProfile.InvocationID != parent {
		return out, pgx.ErrNoRows
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-ending:"+in.MessageID); e != nil {
		return out, e
	}
	c, h := storyEndingCanonical(scope, parent, in)
	old, e := scanStoryEnding(tx.QueryRow(ctx, `SELECT `+storyEndingColumns+` FROM story_method_endings WHERE message_id=$1`, in.MessageID))
	if e == nil {
		if old.CanonicalRequest != c {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原结束请求已经绑定其他内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var revision int64
	var lifecycle string
	var packages, received int
	if e = tx.QueryRow(ctx, `SELECT revision,lifecycle,(SELECT count(*) FROM story_method_packages WHERE invocation_id=$1),(SELECT count(*) FROM story_method_actions WHERE invocation_id=$1 AND state='received') FROM story_method_invocations WHERE invocation_id=$1`, parent).Scan(&revision, &lifecycle, &packages, &received); e != nil {
		return out, e
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	out = StoryMethodEndingReceiptV1{SchemaVersion: 1, Kind: "story-method-ending-receipt", State: "accepted", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: in.MessageID, Request: &in, CanonicalRequest: c, RequestHash: h, Code: "STORY_METHOD_ENDING_ACCEPTED", Message: "结束请求已保存；原任务与外部结果仍需收尾核对", RecordedAt: &at}
	switch {
	case revision != in.ExpectedInvocationRevision:
		out.Message = "本次制作已有变化，请重新核对原记录"
	case lifecycle != "open":
		out.Message = "原制作已在结束或已经结束，请核对原结束记录"
	case packages > 0 || p.State == Succeeded:
		out.Message = "完整结果包已经确认，可保留结果并新建影片"
	case received > 0:
		out.Message = "还有已受理的原写入需要核对，请先恢复该操作"
	default:
		out.Message = ""
	}
	if out.Message != "" {
		out.State = "rejected"
		out.Code = "STORY_METHOD_ENDING_REJECTED"
	} else {
		out.Message = "结束请求已保存；原任务与外部结果仍需收尾核对"
		if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET lifecycle='ending',control='cancel',revision=revision+1 WHERE invocation_id=$1`, parent); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE production_plans SET control='cancel',revision=revision+1 WHERE id=$1`, parent); e != nil {
			return out, e
		}
		if e = storyEndingCancelChildrenTx(ctx, tx, p, in.MessageID, in.Reason); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, parent, "orafo-plan-"+parent, in.MessageID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_endings(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.MessageID, parent, scope.ActorID, c, h, out.State, marshal(out), at); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// This is the original Creative input/outbox mechanism. It stops advancement,
// never claims to cancel a paid request or alters its Attempt outcome.
func storyEndingCancelChildrenTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, message, reason string) error {
	rows, e := tx.Query(ctx, `SELECT r.id FROM runtime_runs r JOIN story_method_operations o ON o.run_id=r.id WHERE o.invocation_id=$1 AND r.state NOT IN ('succeeded','failed','cancelled') ORDER BY r.id`, p.ID)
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
		if run.ProductionDomain == nil || run.ProductionDomain.InvocationID != p.ID || run.ProductionDomain.Kind != "story-short-v1" || invocationIdentity(run.Scope) != invocationIdentity(p.Scope) {
			return invocationError("STORY_METHOD_UNVERIFIABLE", "原子任务归属不一致，未推断结束")
		}
		childMessage := domain.StoryMethodDerivedID(message, "ending-cancel", id)
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,'cancel',$3,$4) ON CONFLICT DO NOTHING`, childMessage, id, reason, run.PlanRevision); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET control='cancel',revision=revision+1,updated_at=now() WHERE id=$1 AND control<>'cancel'`, id); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) SELECT $1,'signal',$2 WHERE EXISTS(SELECT 1 FROM story_method_operations WHERE run_id=$1 AND state<>'prepared') ON CONFLICT DO NOTHING`, id, childMessage); e != nil {
			return e
		}
	}
	return nil
}
func storyMethodOpenTx(ctx context.Context, tx pgx.Tx, id string) error {
	var lifecycle string
	if e := tx.QueryRow(ctx, `SELECT lifecycle FROM story_method_invocations WHERE invocation_id=$1`, id).Scan(&lifecycle); e != nil {
		return e
	}
	if lifecycle != "open" {
		return invocationError("STORY_METHOD_ENDING", "本次制作正在结束或已结束；原记录仍可核对，不能继续制作")
	}
	return nil
}
