package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"time"
)

type ComicMethodScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type ComicMethodRecordV1 struct {
	SchemaVersion   int                           `json:"schemaVersion"`
	Kind            string                        `json:"kind"`
	Scope           ComicMethodScopeV1            `json:"scope"`
	InvocationID    string                        `json:"invocationId"`
	RunID           string                        `json:"runId"`
	DeadlineReached bool                          `json:"deadlineReached"`
	RunState        string                        `json:"runState"`
	Reason          string                        `json:"reason"`
	Control         string                        `json:"control"`
	Revision        int64                         `json:"revision"`
	Candidate       json.RawMessage               `json:"candidate"`
	Draft           *domain.ComicMethodProposalV1 `json:"draft,omitempty"`
	DraftRevision   int64                         `json:"draftRevision"`
	DraftDigest     string                        `json:"draftDigest"`
	ReviewedDigest  string                        `json:"reviewedDigest"`
	ReviewedActor   *string                       `json:"reviewedActor"`
	CommandID       string                        `json:"commandId"`
	AdoptedResult   *domain.Result                `json:"adoptedResult,omitempty"`
}
type ComicMethodReceiptV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	State            string                      `json:"state"`
	Scope            ComicMethodScopeV1          `json:"scope"`
	InvocationID     string                      `json:"invocationId"`
	MessageID        string                      `json:"messageId"`
	Request          *domain.ComicMethodActionV1 `json:"request,omitempty"`
	CanonicalRequest string                      `json:"canonicalRequest"`
	RequestHash      string                      `json:"requestHash"`
	Revision         int64                       `json:"revision"`
	DraftRevision    int64                       `json:"draftRevision"`
	DraftDigest      string                      `json:"draftDigest"`
	Command          *domain.Command             `json:"command,omitempty"`
	Plan             *ComicMethodAdoptionPlanV1  `json:"plan,omitempty"`
	Result           *domain.Result              `json:"result,omitempty"`
	Code             string                      `json:"code"`
	Message          string                      `json:"message"`
	RecordedAt       *time.Time                  `json:"recordedAt,omitempty"`
}
type comicFrozen struct {
	Scope   ComicMethodScopeV1 `json:"scope"`
	Request struct {
		Input           domain.ComicMethodInputV1 `json:"input"`
		SkillRef        string                    `json:"skillRef"`
		MethodSelection struct {
			InstallID        string `json:"installId"`
			ExpectedRevision int64  `json:"expectedRevision"`
			DependencyLockID string `json:"dependencyLockId"`
		} `json:"methodSelection"`
	} `json:"request"`
	Source         domain.ComicMethodSourceV1 `json:"source"`
	DependencyLock json.RawMessage            `json:"dependencyLock"`
}

func comicScope(p Principal, project, branch string) ComicMethodScopeV1 {
	return ComicMethodScopeV1{p.WorkspaceID, project, branch, p.UserID}
}
func comicActionCanonical(scope ComicMethodScopeV1, a domain.ComicMethodActionV1) (string, string) {
	b := marshalJSON(struct {
		Scope   ComicMethodScopeV1         `json:"scope"`
		Request domain.ComicMethodActionV1 `json:"request"`
	}{scope, a})
	return string(b), Hash(string(b))
}
func comicParentLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func comicRecordTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write bool) (ComicMethodRecordV1, comicFrozen, error) {
	return comicRecordWithSourceTx(ctx, tx, p, project, branch, id, write, write)
}
func comicRecordWithSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write, freshSource bool) (ComicMethodRecordV1, comicFrozen, error) {
	out := ComicMethodRecordV1{SchemaVersion: 1, Kind: "comic-structure-state", InvocationID: id}
	var f comicFrozen
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(branch) {
		return out, f, domain.E("comic_method_invalid", "原方法或分支无效")
	}
	if write {
		if e := comicParentLock(ctx, tx, id); e != nil {
			return out, f, e
		}
		var ws string
		if e := tx.QueryRow(ctx, `SELECT workspace_id::text FROM projects WHERE id=$1 FOR UPDATE`, project).Scan(&ws); e != nil {
			return out, f, e
		}
		if ws != p.WorkspaceID {
			return out, f, pgx.ErrNoRows
		}
	}
	if e := comicMethodAccess(ctx, tx, p, project, branch, write); e != nil {
		return out, f, e
	}
	var frozen, draft, result []byte
	var within bool
	var scope ComicMethodScopeV1
	e := tx.QueryRow(ctx, `SELECT a.workspace_id::text,a.project_id::text,a.branch_id::text,a.actor_id::text,i.run_id,r.state,i.reason,i.control,i.revision,i.candidate,i.draft,i.draft_revision,i.reviewed_digest,i.reviewed_actor::text,i.command_id::text,i.adopted_result,i.frozen,now()<i.created_at+make_interval(secs=>(i.frozen#>>'{request,input,maxDurationSeconds}')::integer) FROM comic_method_invocations i JOIN comic_method_admissions a ON a.invocation_id=i.invocation_id JOIN runtime_runs r ON r.id=i.run_id WHERE i.invocation_id=$1 AND a.state='accepted'`, id).Scan(&scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &out.RunID, &out.RunState, &out.Reason, &out.Control, &out.Revision, &out.Candidate, &draft, &out.DraftRevision, &out.ReviewedDigest, &out.ReviewedActor, &out.CommandID, &result, &frozen, &within)
	if e != nil {
		return out, f, e
	}
	if scope != comicScope(p, project, branch) {
		return out, f, pgx.ErrNoRows
	}
	out.Scope = scope
	if e = json.Unmarshal(frozen, &f); e != nil {
		return out, f, e
	}
	if f.Scope != scope {
		return out, f, domain.E("comic_record_unverifiable", "原漫画来源范围不同")
	}
	// Historical recovery and stopping retain the original frozen record under
	// current project authority. A changed source blocks new work and adoption,
	// without making the original receipt disappear or preventing cancellation.
	if freshSource {
		source, e := ResolveComicMethodSourceTx(ctx, tx, p, project, branch, f.Request.Input.Source)
		if e != nil {
			return out, f, e
		}
		if !reflect.DeepEqual(source, f.Source) {
			return out, f, domain.E("comic_source_changed", "原故事完整内容已经变化")
		}
	}
	if len(draft) > 0 {
		out.Draft = &domain.ComicMethodProposalV1{}
		if e = json.Unmarshal(draft, out.Draft); e != nil {
			return out, f, e
		}
		if e = out.Draft.Validate(); e != nil {
			return out, f, e
		}
		out.DraftDigest = domain.ComicMethodHash(out.Draft)
	}
	if len(result) > 0 {
		out.AdoptedResult = &domain.Result{}
		if e = json.Unmarshal(result, out.AdoptedResult); e != nil {
			return out, f, e
		}
	}
	out.DeadlineReached = !within
	return out, f, nil
}
func comicLiveMethodTx(ctx context.Context, tx pgx.Tx, f comicFrozen) error {
	s := f.Request.MethodSelection
	var locked []byte
	var status string
	e := tx.QueryRow(ctx, `SELECT l.payload,i.status FROM runtime_skill_installs i JOIN runtime_method_dependency_locks l ON l.id=i.dependency_lock_id WHERE i.id=$1 AND i.workspace_id=$2 AND i.project_id=$3 AND i.revision=$4 AND i.dependency_lock_id=$5 FOR SHARE OF i`, s.InstallID, f.Scope.WorkspaceID, f.Scope.ProjectID, s.ExpectedRevision, s.DependencyLockID).Scan(&locked, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("comic_method_changed", "原方法安装修订或依赖锁已变化")
	}
	if e != nil {
		return e
	}
	if status != "enabled" || !sameTextRevisionJSON(locked, f.DependencyLock) {
		return domain.E("comic_method_changed", "原方法安装或依赖锁已变化")
	}
	// Builtins are immutable Go definitions; project versions remain revocable.
	if f.Request.SkillRef != domain.ComicMethodRefV1 {
		parts := strings.Split(f.Request.SkillRef, "@")
		if len(parts) != 2 {
			return domain.E("comic_method_changed", "原方法身份无效")
		}
		if e = tx.QueryRow(ctx, `SELECT status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4 FOR SHARE`, f.Scope.WorkspaceID, f.Scope.ProjectID, parts[0], parts[1]).Scan(&status); e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return domain.E("comic_method_changed", "原方法固定版本尚不可核对")
			}
			return e
		}
		if status != "published" && status != "deprecated" {
			return domain.E("comic_method_changed", "原方法版本已撤销")
		}
	}
	return nil
}
func (s *Store) ComicMethodState(ctx context.Context, p Principal, project, branch, id string) (ComicMethodRecordV1, error) {
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return ComicMethodRecordV1{}, e
	}
	defer tx.Rollback(ctx)
	out, _, e := comicRecordTx(ctx, tx, p, project, branch, id, false)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ComicMethodRecordV1{}, e
	}
	return out, nil
}
func scanComicAction(row pgx.Row) (ComicMethodReceiptV1, error) {
	var out ComicMethodReceiptV1
	var msg, id, actor, kind, c, h, state string
	var raw []byte
	var at time.Time
	if e := row.Scan(&msg, &id, &actor, &kind, &c, &h, &state, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "comic-structure-receipt" || out.State != state || out.InvocationID != id || out.MessageID != msg || out.Scope.ActorID != actor || out.Request == nil || out.Request.Kind != kind || out.Request.InvocationID != id || out.Request.MessageID != msg || out.Request.Validate() != nil || out.CanonicalRequest != c || out.RequestHash != h || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, domain.E("comic_record_unverifiable", "原作者动作回执身份无效")
	}
	cc, hh := comicReceiptCanonical(out.Scope, *out.Request, out.Plan)
	if cc != c || hh != h {
		return out, domain.E("comic_record_unverifiable", "原完整动作回执摘要不同")
	}
	return out, nil
}

const comicActionColumns = `message_id,invocation_id,actor_id::text,kind,canonical_request,request_hash,state,receipt,recorded_at`

func (s *Store) ComicMethodReceipt(ctx context.Context, p Principal, project, branch, id, msg string) (ComicMethodReceiptV1, error) {
	out := ComicMethodReceiptV1{SchemaVersion: 1, Kind: "comic-structure-receipt", State: "not_found", Scope: comicScope(p, project, branch), InvocationID: id, MessageID: msg, Code: "comic_record_unavailable", Message: "当前未读到原保存；请保留完整请求，不能据此换身份重发"}
	if !domain.ValidProjectRecipeID(msg) {
		return out, domain.E("comic_method_invalid", "原动作身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = comicRecordTx(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanComicAction(tx.QueryRow(ctx, `SELECT `+comicActionColumns+` FROM comic_method_actions WHERE message_id=$1`, msg))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != out.Scope || v.InvocationID != id {
			return out, pgx.ErrNoRows
		}
		out = v
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ComicMethodReceiptV1{}, e
	}
	return out, nil
}
func comicWriteReceipt(ctx context.Context, tx pgx.Tx, out ComicMethodReceiptV1) error {
	_, e := tx.Exec(ctx, `INSERT INTO comic_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, out.MessageID, out.InvocationID, out.Scope.ActorID, out.Request.Kind, out.CanonicalRequest, out.RequestHash, out.State, marshalJSON(out), out.RecordedAt)
	return e
}
func comicActionTime(ctx context.Context, tx pgx.Tx) (*time.Time, error) {
	var at time.Time
	e := tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at)
	at = at.UTC()
	return &at, e
}
func comicActionIssue(r ComicMethodRecordV1, a domain.ComicMethodActionV1) error {
	if r.DeadlineReached && a.Kind != "pause" && a.Kind != "cancel" {
		return domain.E("comic_method_expired", "原时限已到，原稿与回执保留；不能延长本次授权")
	}
	if r.AdoptedResult != nil {
		return domain.E("comic_method_adopted", "本次结构已经采用；继续编辑以实际漫画文档为准")
	}
	if r.Revision != a.ExpectedRevision || r.DraftRevision != a.DraftRevision || r.DraftDigest != a.DraftDigest {
		return domain.E("comic_draft_changed", "当前作者稿、核对或方法修订已变化")
	}
	if r.Control != "" && a.Kind != "cancel" && a.Kind != "resume" {
		return domain.E("comic_method_stopped", "原制作已暂停或结束")
	}
	if a.Kind == "save" {
		if a.Origin == "model-candidate" && (len(r.Candidate) == 0 || r.RunState != "succeeded") {
			return domain.E("comic_candidate_pending", "需要原成功候选；未知结果不能替换为成功")
		}
		if a.Origin == "manual-after-failed" && r.RunState != "failed" && r.RunState != "cancelled" {
			return domain.E("comic_candidate_pending", "只有已明确结束的原失败才可开始手写稿")
		}
	}
	if a.Kind == "review" || a.Kind == "adopt" {
		if r.Draft == nil {
			return domain.E("comic_draft_changed", "需要已保存完整六格作者稿")
		}
	}
	if a.Kind == "adopt" && (r.ReviewedDigest != r.DraftDigest || r.ReviewedActor == nil || *r.ReviewedActor != r.Scope.ActorID) {
		return domain.E("comic_review_required", "需独立核对当前完整作者稿")
	}
	return nil
}

// Permanent semantic rejection is preserved; transient storage/credential failures are not.
func (s *Store) ComicMethodAction(ctx context.Context, p Principal, project string, a domain.ComicMethodActionV1) (ComicMethodReceiptV1, error) {
	var out ComicMethodReceiptV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind == "adopt" {
		return out, domain.E("comic_method_invalid", "采用需原完整命令预览入口")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = comicParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	// Check current scope/read authority first, so replay never bypasses revocation.
	r, f, e := comicRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, false)
	if e != nil {
		return out, e
	}
	scope := r.Scope
	c, h := comicActionCanonical(scope, a)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "comic-message:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanComicAction(tx.QueryRow(ctx, `SELECT `+comicActionColumns+` FROM comic_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.Scope != scope || old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原动作身份不能替换完整输入")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	r, f, e = comicRecordWithSourceTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true, false)
	if e != nil {
		return out, e
	}
	var issue error
	if a.Kind != "pause" && a.Kind != "cancel" {
		actual, cause := ResolveComicMethodSourceTx(ctx, tx, p, project, a.BranchID, f.Request.Input.Source)
		if cause == nil && !reflect.DeepEqual(actual, f.Source) {
			cause = domain.E("comic_source_changed", "原故事完整内容已经变化")
		}
		if cause == nil {
			cause = comicLiveMethodTx(ctx, tx, f)
		}
		if cause != nil {
			var de *domain.Error
			if !errors.As(cause, &de) || (de.Code != "comic_source_changed" && de.Code != "comic_source_invalid" && de.Code != "comic_method_changed") {
				return out, cause
			}
			issue = cause
		}
	}
	if issue == nil {
		issue = comicActionIssue(r, a)
	}
	if issue == nil {
		var pending bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN('dispatching','accepted_pending','unknown_outcome'))`, r.RunID).Scan(&pending); e != nil {
			return out, e
		}
		if pending && (a.Kind == "save" || a.Kind == "resume") {
			issue = domain.E("comic_candidate_pending", "原模型仍未决，不能替换原输出或重派")
		}
	}
	at, e := comicActionTime(ctx, tx)
	if e != nil {
		return out, e
	}
	out = ComicMethodReceiptV1{SchemaVersion: 1, Kind: "comic-structure-receipt", State: "applied", Scope: scope, InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &a, CanonicalRequest: c, RequestHash: h, Code: "comic_action_applied", Message: "作者动作已保存；作品只由原漫画命令修改", RecordedAt: at}
	if issue != nil {
		de, ok := issue.(*domain.Error)
		if !ok {
			return out, issue
		}
		out.State = "rejected"
		out.Code = de.Code
		out.Message = de.Message
	} else {
		switch a.Kind {
		case "save":
			if _, e = tx.Exec(ctx, `UPDATE comic_method_invocations SET draft=$2,draft_revision=draft_revision+1,reviewed_digest='',reviewed_actor=NULL,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, marshalJSON(a.Draft)); e != nil {
				return out, e
			}
			out.DraftRevision = r.DraftRevision + 1
			out.DraftDigest = domain.ComicMethodHash(a.Draft)
		case "review":
			if _, e = tx.Exec(ctx, `UPDATE comic_method_invocations SET reviewed_digest=$2,reviewed_actor=$3,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, r.DraftDigest, p.UserID); e != nil {
				return out, e
			}
			out.DraftRevision = r.DraftRevision
			out.DraftDigest = r.DraftDigest
		case "pause", "resume", "cancel":
			control := a.Kind
			if a.Kind == "resume" {
				control = ""
				if r.Control != "pause" {
					return out, domain.E("comic_method_stopped", "只有原暂停制作可以继续")
				}
			}
			if r.Control == "cancel" {
				return out, domain.E("comic_method_stopped", "已结束制作不能继续")
			}
			if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2,revision=revision+1 WHERE id=$1`, a.InvocationID, control); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `UPDATE comic_method_invocations SET control=$2,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, control); e != nil {
				return out, e
			}
			var terminal bool
			var planRevision int64
			if e = tx.QueryRow(ctx, `SELECT state IN('succeeded','failed','cancelled'),plan_revision FROM runtime_runs WHERE id=$1 FOR UPDATE`, r.RunID).Scan(&terminal, &planRevision); e != nil {
				return out, e
			}
			if !terminal {
				msg := domain.ComicMethodID(a.MessageID, "runtime-input")
				if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision)VALUES($1,$2,$3,'原漫画作者控制',$4)`, msg, r.RunID, a.Kind, planRevision); e != nil {
					return out, e
				}
				if a.Kind != "resume" {
					if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET control=$2,revision=revision+1,updated_at=now() WHERE id=$1`, r.RunID, control); e != nil {
						return out, e
					}
				}
				if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id)VALUES($1,'signal',$2)`, r.RunID, msg); e != nil {
					return out, e
				}
			}
			if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
				return out, e
			}
		}
		out.Revision = r.Revision + 1
	}
	if e = comicWriteReceipt(ctx, tx, out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
