package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type NarrationTextActionV1 struct {
	SchemaVersion       int                          `json:"schemaVersion"`
	InvocationID        string                       `json:"invocationId"`
	MessageID           string                       `json:"messageId"`
	BranchID            string                       `json:"branchId"`
	ExpectedRevision    int64                        `json:"expectedRevision"`
	SourceDigest        string                       `json:"sourceDigest"`
	Kind                string                       `json:"kind"`
	Draft               *domain.NarrationTextDraftV1 `json:"draft,omitempty"`
	ExpectedDraftDigest string                       `json:"expectedDraftDigest,omitempty"`
}

func (v NarrationTextActionV1) validate() error {
	if v.SchemaVersion != 1 || !domain.ValidProjectRecipeID(v.InvocationID) || !domain.ValidProjectRecipeID(v.MessageID) || !domain.ValidProjectRecipeID(v.BranchID) || v.ExpectedRevision < 1 || !domain.ValidSHA256(v.SourceDigest) {
		return invocationError("NARRATION_ACTION_INVALID", "原文字操作身份与修订不完整")
	}
	switch v.Kind {
	case "source-save":
		if v.Draft == nil || v.ExpectedDraftDigest != "" || v.Draft.SourceDigest != v.SourceDigest {
			return invocationError("NARRATION_ACTION_INVALID", "请保存本次来源的完整文字稿")
		}
		return runtimeDomainError(domain.ValidateNarrationTextDraftV1(*v.Draft, false))
	case "source-confirm":
		if v.Draft != nil || !domain.ValidSHA256(v.ExpectedDraftDigest) {
			return invocationError("NARRATION_ACTION_INVALID", "请核对已保存原稿后再明确确认")
		}
		return nil
	}
	return invocationError("NARRATION_ACTION_INVALID", "不支持此原文操作")
}
func (v *NarrationTextActionV1) UnmarshalJSON(raw []byte) error {
	var head struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return invocationError("NARRATION_ACTION_INVALID", "原操作资料无效")
	}
	keys := []string{"schemaVersion", "invocationId", "messageId", "branchId", "expectedRevision", "sourceDigest", "kind"}
	if head.Kind == "source-save" {
		keys = append(keys, "draft")
	} else if head.Kind == "source-confirm" {
		keys = append(keys, "expectedDraftDigest")
	} else {
		return invocationError("NARRATION_ACTION_INVALID", "不支持此原文操作")
	}
	type plain NarrationTextActionV1
	var p plain
	if domain.DecodeTextRevisionObjectStrict(raw, &p, keys, nil) != nil {
		return invocationError("NARRATION_ACTION_INVALID", "原操作包含重复、缺失或交叉字段")
	}
	*v = NarrationTextActionV1(p)
	return v.validate()
}

type NarrationTextResultV1 struct {
	Revision  int64                      `json:"revision"`
	Stage     string                     `json:"stage"`
	Workspace NarrationMethodWorkspaceV1 `json:"workspace"`
	Digest    string                     `json:"digest"`
}
type NarrationTextReceiptV1 struct {
	SchemaVersion    int                    `json:"schemaVersion"`
	Kind             string                 `json:"kind"`
	Scope            SkillInvocationScopeV1 `json:"scope"`
	InvocationID     string                 `json:"invocationId"`
	MessageID        string                 `json:"messageId"`
	State            string                 `json:"state"`
	Request          *NarrationTextActionV1 `json:"request"`
	CanonicalRequest string                 `json:"canonicalRequest"`
	RequestHash      string                 `json:"requestHash"`
	Result           *NarrationTextResultV1 `json:"result"`
	Code             string                 `json:"code"`
	Message          string                 `json:"message"`
	RecordedAt       *time.Time             `json:"recordedAt"`
}

func narrationTextCanonical(scope SkillInvocationScopeV1, in NarrationTextActionV1) (string, string, error) {
	b, e := json.Marshal(struct {
		Scope   SkillInvocationScopeV1 `json:"scope"`
		Request NarrationTextActionV1  `json:"request"`
	}{scope, in})
	if e != nil {
		return "", "", e
	}
	return string(b), imageHash(b), nil
}
func scanNarrationTextReceipt(row rowScanner) (NarrationTextReceiptV1, error) {
	var out NarrationTextReceiptV1
	var raw []byte
	var id, parent, kind, state, canonical, hash string
	var at time.Time
	if e := row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	bad := func() (NarrationTextReceiptV1, error) {
		return NarrationTextReceiptV1{}, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原文字修改回执无法完整核对")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "narration-text-receipt" || out.Request == nil || out.Request.validate() != nil || out.MessageID != id || out.InvocationID != parent || out.Request.InvocationID != parent || out.Request.MessageID != id || out.Request.Kind != kind || out.Request.BranchID != out.Scope.BranchID || out.State != state || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Message == "" {
		return bad()
	}
	c, h, e := narrationTextCanonical(out.Scope, *out.Request)
	if e != nil || c != canonical || h != hash {
		return bad()
	}
	if state == "rejected" {
		if out.Result != nil || out.Code != "NARRATION_TEXT_REJECTED" {
			return bad()
		}
		return out, nil
	}
	if state != "applied" || out.Result == nil || out.Code != "NARRATION_TEXT_APPLIED" {
		return bad()
	}
	result := *out.Result
	result.Digest = ""
	if out.Result.Revision != out.Request.ExpectedRevision+1 || out.Result.Workspace.Text == nil || out.Result.Workspace.Text.SourceDigest != out.Request.SourceDigest || imageHash(marshal(result)) != out.Result.Digest {
		return bad()
	}
	if kind == "source-save" {
		if out.Result.Stage != "source" || out.Result.Workspace.TextAcceptedDigest != "" || !reflect.DeepEqual(out.Result.Workspace.Text, out.Request.Draft) {
			return bad()
		}
	} else {
		digest, e := domain.NarrationTextDraftDigestV1(*out.Result.Workspace.Text)
		if e != nil || out.Result.Stage != "reading" || digest != out.Request.ExpectedDraftDigest || out.Result.Workspace.TextAcceptedDigest != digest || domain.ValidateNarrationTextDraftV1(*out.Result.Workspace.Text, true) != nil {
			return bad()
		}
	}
	return out, nil
}

const narrationTextColumns = `message_id::text,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at`

func (r *Repository) NarrationTextReceipt(ctx context.Context, scope Scope, parent, id string) (NarrationTextReceiptV1, error) {
	out := NarrationTextReceiptV1{SchemaVersion: 1, Kind: "narration-text-receipt", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: id, State: "not_found", Code: "NARRATION_ACTION_NOT_FOUND", Message: "尚未读到原修改记录，请保留原提交核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, invocationError("NARRATION_ACTION_INVALID", "原操作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e := r.Pool.QueryRow(ctx, `SELECT actor_id::text FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := scanNarrationTextReceipt(r.Pool.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, id))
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
func (r *Repository) ApplyNarrationText(ctx context.Context, scope Scope, in NarrationTextActionV1) (NarrationTextReceiptV1, error) {
	var out NarrationTextReceiptV1
	if e := in.validate(); e != nil {
		return out, e
	}
	if in.BranchID != scope.BranchID {
		return out, invocationError("NARRATION_ACTION_INVALID", "原分支不一致")
	}
	identity := invocationIdentity(scope)
	canonical, hash, e := narrationTextCanonical(identity, in)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = narrationMethodLock(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e = checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	var actor, stage, control string
	var revision int64
	var planRaw, draftRaw []byte
	var enabled, withinDeadline bool
	var used int
	e = tx.QueryRow(ctx, `SELECT n.actor_id::text,n.revision,n.stage,n.plan,n.draft,p.control,n.commands_spent,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer) FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id WHERE n.invocation_id=$1 AND n.workspace_id=$2 AND n.project_id=$3 AND n.branch_id=$4`, in.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor, &revision, &stage, &planRaw, &draftRaw, &control, &used, &enabled, &withinDeadline)
	if e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "narration-action:"+in.MessageID); e != nil {
		return out, e
	}
	old, e := scanNarrationTextReceipt(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, in.MessageID))
	if e == nil {
		if old.Scope != identity || old.InvocationID != in.InvocationID || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原修改身份不能替换为其他内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var plan domain.NarrationMethodInitialPlanV1
	var workspace NarrationMethodWorkspaceV1
	if json.Unmarshal(planRaw, &plan) != nil || json.Unmarshal(draftRaw, &workspace) != nil || workspace.Text == nil {
		return out, invocationError("NARRATION_TRANSCRIPT_REQUIRED", "原转录尚未形成可修改的文字稿")
	}
	if _, e = domain.NarrationSourceSnapshotDigestV1(plan.Source); e != nil {
		return out, runtimeDomainError(e)
	}
	if e = data.VerifyFrozenNarrationMethodSourceTx(r.narrationSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, plan.Source); e != nil {
		return out, runtimeDomainError(e)
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown') UNION ALL SELECT 1 FROM narration_method_actions WHERE invocation_id=$1 AND state='received')`, in.InvocationID).Scan(&pending); e != nil {
		return out, e
	}
	reason := ""
	if revision != in.ExpectedRevision || plan.SourceDigest != in.SourceDigest || stage != "source" || control != "" || pending {
		reason = "原阶段、修订或待核对任务已变化，请先读取原记录"
	} else if !enabled {
		reason = "原安装已停用或版本改变"
	} else if !withinDeadline || used >= plan.Budget.MaxCommands {
		reason = "本次修改额度或时限已用完，原稿已保留"
	}
	if reason == "" && in.Kind == "source-save" {
		if plan.Source.Selection.Kind == "manuscript" {
			for _, sentence := range in.Draft.Sentences {
				if len(sentence.Source) != 0 {
					reason = "文稿不能夹带未发生的转录映射"
				}
			}
		} else {
			// The media draft cannot change source timing via text editing. Timing
			// split/merge has a separate preview with complete interval checking.
			oldSources := map[string][]domain.NarrationSourceFragmentV1{}
			for _, s := range workspace.Text.Sentences {
				oldSources[s.ID] = s.Source
			}
			if len(in.Draft.Sentences) != len(workspace.Text.Sentences) {
				reason = "源时间拆合请使用实际对齐操作"
			}
			for _, s := range in.Draft.Sentences {
				if !reflect.DeepEqual(oldSources[s.ID], s.Source) {
					reason = "文字修改不能替换原转录时间映射"
				}
			}
		}
		if reason == "" {
			workspace.Text = in.Draft
			workspace.TextAcceptedDigest = ""
		}
	} else if reason == "" {
		digest, err := domain.NarrationTextDraftDigestV1(*workspace.Text)
		if err != nil || digest != in.ExpectedDraftDigest {
			reason = "已保存文字稿已变化，请重新核对"
		} else if e = domain.ValidateNarrationTextDraftV1(*workspace.Text, true); e != nil {
			reason = e.Error()
		} else {
			workspace.TextAcceptedDigest = digest
			stage = "reading"
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = NarrationTextReceiptV1{SchemaVersion: 1, Kind: "narration-text-receipt", Scope: identity, InvocationID: in.InvocationID, MessageID: in.MessageID, State: "applied", Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: "NARRATION_TEXT_APPLIED", Message: "原文字操作已保存", RecordedAt: &at}
	if reason != "" {
		out.State, out.Code, out.Message = "rejected", "NARRATION_TEXT_REJECTED", reason
	} else {
		result := NarrationTextResultV1{Revision: revision + 1, Stage: stage, Workspace: workspace}
		result.Digest = imageHash(marshal(result))
		out.Result = &result
		if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET revision=revision+1,stage=$2,draft=$3,commands_spent=commands_spent+1,updated_at=now() WHERE invocation_id=$1`, in.InvocationID, stage, marshal(workspace)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO narration_method_revisions(invocation_id,revision,snapshot,actor_id,message_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM narration_method_invocations n WHERE invocation_id=$1`, in.InvocationID, in.MessageID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_actions(message_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.MessageID, in.InvocationID, in.Kind, out.State, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanNarrationTextReceipt(tx.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE message_id=$1`, in.MessageID))
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return NarrationTextReceiptV1{}, e
	}
	return out, nil
}
