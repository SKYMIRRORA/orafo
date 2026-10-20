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

type InterviewMethodScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type InterviewMethodRecordV1 struct {
	CompletedPackage     *InterviewPackageReceiptV1        `json:"completedPackage,omitempty"`
	ProgramBranchID      string                            `json:"programBranchId"`
	ReviewChecks         []domain.InterviewReviewCheckV1   `json:"reviewChecks"`
	ChecksDigest         string                            `json:"checksDigest"`
	ReviewedChecksDigest string                            `json:"reviewedChecksDigest"`
	SchemaVersion        int                               `json:"schemaVersion"`
	Kind                 string                            `json:"kind"`
	Scope                InterviewMethodScopeV1            `json:"scope"`
	InvocationID         string                            `json:"invocationId"`
	RunID                string                            `json:"runId"`
	DeadlineReached      bool                              `json:"deadlineReached"`
	RunState             string                            `json:"runState"`
	Reason               string                            `json:"reason"`
	Control              string                            `json:"control"`
	Revision             int64                             `json:"revision"`
	Candidate            json.RawMessage                   `json:"candidate"`
	Draft                *domain.InterviewMethodProposalV1 `json:"draft,omitempty"`
	DraftRevision        int64                             `json:"draftRevision"`
	DraftDigest          string                            `json:"draftDigest"`
	ReviewedDigest       string                            `json:"reviewedDigest"`
	ReviewedActor        *string                           `json:"reviewedActor"`
	CommandID            string                            `json:"commandId"`
	AdoptedResult        *domain.Result                    `json:"adoptedResult,omitempty"`
}
type InterviewMethodReceiptV1 struct {
	SchemaVersion    int                             `json:"schemaVersion"`
	Kind             string                          `json:"kind"`
	State            string                          `json:"state"`
	Scope            InterviewMethodScopeV1          `json:"scope"`
	InvocationID     string                          `json:"invocationId"`
	MessageID        string                          `json:"messageId"`
	Request          *domain.InterviewMethodActionV1 `json:"request,omitempty"`
	CanonicalRequest string                          `json:"canonicalRequest"`
	RequestHash      string                          `json:"requestHash"`
	Revision         int64                           `json:"revision"`
	DraftRevision    int64                           `json:"draftRevision"`
	DraftDigest      string                          `json:"draftDigest"`
	Command          *domain.Command                 `json:"command,omitempty"`
	Plan             *InterviewMethodAdoptionPlanV1  `json:"plan,omitempty"`
	Result           *domain.Result                  `json:"result,omitempty"`
	Code             string                          `json:"code"`
	Message          string                          `json:"message"`
	RecordedAt       *time.Time                      `json:"recordedAt,omitempty"`
}
type interviewFrozen struct {
	Scope   InterviewMethodScopeV1 `json:"scope"`
	Request struct {
		Input           domain.InterviewMethodInputV1 `json:"input"`
		SkillRef        string                        `json:"skillRef"`
		MethodSelection struct {
			InstallID        string `json:"installId"`
			ExpectedRevision int64  `json:"expectedRevision"`
			DependencyLockID string `json:"dependencyLockId"`
		} `json:"methodSelection"`
	} `json:"request"`
	Source         domain.InterviewMethodSourceV1 `json:"source"`
	DependencyLock json.RawMessage                `json:"dependencyLock"`
}

func interviewScope(p Principal, project, branch string) InterviewMethodScopeV1 {
	return InterviewMethodScopeV1{p.WorkspaceID, project, branch, p.UserID}
}
func interviewActionCanonical(scope InterviewMethodScopeV1, a domain.InterviewMethodActionV1) (string, string) {
	b := marshalJSON(struct {
		Scope   InterviewMethodScopeV1         `json:"scope"`
		Request domain.InterviewMethodActionV1 `json:"request"`
	}{scope, a})
	return string(b), Hash(string(b))
}
func interviewParentLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func interviewRecordTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write bool) (InterviewMethodRecordV1, interviewFrozen, error) {
	return interviewRecordWithSourceTx(ctx, tx, p, project, branch, id, write, write)
}
func interviewRecordWithSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write, freshSource bool) (InterviewMethodRecordV1, interviewFrozen, error) {
	out := InterviewMethodRecordV1{SchemaVersion: 1, Kind: "interview-program-state", InvocationID: id, ReviewChecks: []domain.InterviewReviewCheckV1{}}
	var f interviewFrozen
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(branch) {
		return out, f, domain.E("interview_method_invalid", "原方法或分支无效")
	}
	if write {
		if e := interviewParentLock(ctx, tx, id); e != nil {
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
	if e := interviewMethodAccess(ctx, tx, p, project, branch, write); e != nil {
		return out, f, e
	}
	var frozen, draft, result []byte
	var within bool
	var scope InterviewMethodScopeV1
	e := tx.QueryRow(ctx, `SELECT a.workspace_id::text,a.project_id::text,a.branch_id::text,a.actor_id::text,i.run_id,r.state,i.reason,i.control,i.revision,i.candidate,i.draft,i.draft_revision,i.reviewed_digest,i.reviewed_checks_digest,i.reviewed_actor::text,i.command_id::text,COALESCE(i.program_branch_id::text,''),i.adopted_result,i.frozen,now()<i.created_at+make_interval(secs=>(i.frozen#>>'{request,input,maxDurationSeconds}')::integer) FROM interview_method_invocations i JOIN interview_method_admissions a ON a.invocation_id=i.invocation_id JOIN runtime_runs r ON r.id=i.run_id WHERE i.invocation_id=$1 AND a.state='accepted'`, id).Scan(&scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &out.RunID, &out.RunState, &out.Reason, &out.Control, &out.Revision, &out.Candidate, &draft, &out.DraftRevision, &out.ReviewedDigest, &out.ReviewedChecksDigest, &out.ReviewedActor, &out.CommandID, &out.ProgramBranchID, &result, &frozen, &within)
	if e != nil {
		return out, f, e
	}
	if scope != interviewScope(p, project, branch) {
		return out, f, pgx.ErrNoRows
	}
	out.Scope = scope
	if e = json.Unmarshal(frozen, &f); e != nil {
		return out, f, e
	}
	if f.Scope != scope {
		return out, f, domain.E("interview_record_unverifiable", "原节目来源范围不同")
	}
	// Historical recovery and stopping retain the original frozen record under
	// current project authority. A changed source blocks new work and adoption,
	// without making the original receipt disappear or preventing cancellation.
	if freshSource {
		source, e := ResolveInterviewMethodSourceTx(ctx, tx, p, project, branch, f.Request.Input.Source)
		if e != nil {
			return out, f, e
		}
		if !reflect.DeepEqual(source, f.Source) {
			return out, f, domain.E("interview_source_changed", "原录音或完整转录已经变化")
		}
	}
	if len(draft) > 0 {
		out.Draft = &domain.InterviewMethodProposalV1{}
		if e = json.Unmarshal(draft, out.Draft); e != nil {
			return out, f, e
		}
		if e = out.Draft.Validate(); e != nil {
			return out, f, e
		}
		out.DraftDigest = domain.InterviewMethodHash(out.Draft)
		checks, e := domain.InterviewReviewChecksV1(f.Request.Input, f.Source, *out.Draft)
		if e != nil {
			return out, f, e
		}
		out.ReviewChecks = checks
		out.ChecksDigest = domain.InterviewMethodHash(checks)
	}
	if len(result) > 0 {
		out.AdoptedResult = &domain.Result{}
		if e = json.Unmarshal(result, out.AdoptedResult); e != nil {
			return out, f, e
		}
	}
	out.DeadlineReached = !within
	out.CompletedPackage, e = CompletedInterviewPackageTx(ctx, tx, scope, id)
	if e != nil {
		return out, f, e
	}
	return out, f, nil
}
func interviewLiveMethodTx(ctx context.Context, tx pgx.Tx, f interviewFrozen) error {
	s := f.Request.MethodSelection
	var locked []byte
	var status string
	e := tx.QueryRow(ctx, `SELECT l.payload,i.status FROM runtime_skill_installs i JOIN runtime_method_dependency_locks l ON l.id=i.dependency_lock_id WHERE i.id=$1 AND i.workspace_id=$2 AND i.project_id=$3 AND i.revision=$4 AND i.dependency_lock_id=$5 FOR SHARE OF i`, s.InstallID, f.Scope.WorkspaceID, f.Scope.ProjectID, s.ExpectedRevision, s.DependencyLockID).Scan(&locked, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("interview_method_changed", "原方法安装修订或依赖锁已变化")
	}
	if e != nil {
		return e
	}
	if status != "enabled" || !sameTextRevisionJSON(locked, f.DependencyLock) {
		return domain.E("interview_method_changed", "原方法安装或依赖锁已变化")
	}
	// Builtins are immutable Go definitions; project versions remain revocable.
	if f.Request.SkillRef != domain.InterviewMethodRefV1 {
		parts := strings.Split(f.Request.SkillRef, "@")
		if len(parts) != 2 {
			return domain.E("interview_method_changed", "原方法身份无效")
		}
		if e = tx.QueryRow(ctx, `SELECT status FROM runtime_skill_versions WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND version=$4 FOR SHARE`, f.Scope.WorkspaceID, f.Scope.ProjectID, parts[0], parts[1]).Scan(&status); e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return domain.E("interview_method_changed", "原方法固定版本尚不可核对")
			}
			return e
		}
		if status != "published" && status != "deprecated" {
			return domain.E("interview_method_changed", "原方法版本已撤销")
		}
	}
	return nil
}
func (s *Store) InterviewMethodState(ctx context.Context, p Principal, project, branch, id string) (InterviewMethodRecordV1, error) {
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return InterviewMethodRecordV1{}, e
	}
	defer tx.Rollback(ctx)
	out, _, e := interviewRecordTx(ctx, tx, p, project, branch, id, false)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return InterviewMethodRecordV1{}, e
	}
	return out, nil
}
func scanInterviewAction(row pgx.Row) (InterviewMethodReceiptV1, error) {
	var out InterviewMethodReceiptV1
	var msg, id, actor, kind, c, h, state string
	var raw []byte
	var at time.Time
	if e := row.Scan(&msg, &id, &actor, &kind, &c, &h, &state, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "interview-program-receipt" || out.State != state || out.InvocationID != id || out.MessageID != msg || out.Scope.ActorID != actor || out.Request == nil || out.Request.Kind != kind || out.Request.InvocationID != id || out.Request.MessageID != msg || out.Request.Validate() != nil || out.CanonicalRequest != c || out.RequestHash != h || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, domain.E("interview_record_unverifiable", "原作者动作回执身份无效")
	}
	cc, hh := interviewReceiptCanonical(out.Scope, *out.Request, out.Plan)
	if cc != c || hh != h {
		return out, domain.E("interview_record_unverifiable", "原完整动作回执摘要不同")
	}
	if out.State == "applied" {
		if out.Revision != out.Request.ExpectedRevision+1 {
			return out, domain.E("interview_record_unverifiable", "原作者动作修订不同")
		}
		draftRevision := out.Request.DraftRevision
		draftDigest := out.Request.DraftDigest
		if kind == "save" {
			draftRevision++
			draftDigest = domain.InterviewMethodHash(out.Request.Draft)
		}
		if out.DraftRevision != draftRevision || out.DraftDigest != draftDigest {
			return out, domain.E("interview_record_unverifiable", "原作者稿回执修订不同")
		}
		if kind == "adopt" {
			if out.Plan == nil || out.Command == nil || out.Result == nil || out.Plan.Scope != out.Scope || !reflect.DeepEqual(out.Plan.Action, *out.Request) || interviewAdoptionDigest(*out.Plan) != out.Plan.Digest || !reflect.DeepEqual(*out.Command, out.Plan.Interview.Command) {
				return out, domain.E("interview_record_unverifiable", "原独立节目采用预览或命令不同")
			}
			result := out.Result
			if result.CommandID != out.Command.CommandID || result.BranchID != out.Scope.BranchID || result.Replayed || result.EventID < 1 || result.ProjectRevision < 1 || result.BranchHeadRevision < 1 || result.Revisions[result.BranchID] != result.BranchHeadRevision || !sameFilmChanges(normalizedFilmChanges(result.Changes), out.Plan.Interview.Changes) {
				return out, domain.E("interview_record_unverifiable", "原独立节目完整命令结果不同")
			}
			seen := map[string]bool{}
			for _, change := range result.Changes {
				key := change.ResourceType + ":" + change.ResourceID
				row := change.After
				if seen[key] || row == nil || change.Before != nil || domain.String(row, "id") != change.ResourceID || domain.String(row, "workspace_id") != out.Scope.WorkspaceID || domain.String(row, "project_id") != out.Scope.ProjectID || result.Revisions[change.ResourceID] != int64(domain.Number(row, "revision")) {
					return out, domain.E("interview_record_unverifiable", "原节目资源范围或修订不同")
				}
				seen[key] = true
			}
		} else if out.Plan != nil || out.Command != nil || out.Result != nil {
			return out, domain.E("interview_record_unverifiable", "作者改稿或控制回执不能夹带采用结果")
		}
	} else if out.State == "rejected" && (out.Command != nil || out.Result != nil) {
		return out, domain.E("interview_record_unverifiable", "原拒绝回执不能夹带成功结果")
	}
	return out, nil
}

const interviewActionColumns = `message_id,invocation_id,actor_id::text,kind,canonical_request,request_hash,state,receipt,recorded_at`

func (s *Store) InterviewMethodReceipt(ctx context.Context, p Principal, project, branch, id, msg string) (InterviewMethodReceiptV1, error) {
	out := InterviewMethodReceiptV1{SchemaVersion: 1, Kind: "interview-program-receipt", State: "not_found", Scope: interviewScope(p, project, branch), InvocationID: id, MessageID: msg, Code: "interview_record_unavailable", Message: "当前未读到原保存；请保留完整请求，不能据此换身份重发"}
	if !domain.ValidProjectRecipeID(msg) {
		return out, domain.E("interview_method_invalid", "原动作身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = interviewRecordTx(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanInterviewAction(tx.QueryRow(ctx, `SELECT `+interviewActionColumns+` FROM interview_method_actions WHERE message_id=$1`, msg))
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
		return InterviewMethodReceiptV1{}, e
	}
	if out.State == "applied" && out.Request.Kind == "adopt" {
		original, e := s.CommandReceipt(ctx, p, project, branch, out.Command.CommandID)
		if e != nil {
			return InterviewMethodReceiptV1{}, e
		}
		// JSONB reorders the embedded RawMessage payload in the method receipt;
		// the original command keeps its exact canonical text. Compare every JSON
		// value, preserving the separately verified original canonical hash.
		if original.State != "accepted" || original.Request == nil || original.Result == nil || !sameTextRevisionJSON(marshalJSON(original.Request), marshalJSON(out.Command)) || !sameTextRevisionJSON(marshalJSON(original.Result), marshalJSON(out.Result)) {
			return InterviewMethodReceiptV1{}, domain.E("interview_record_unverifiable", "原完整命令回执与作者采用不同")
		}
	}
	return out, nil
}
func interviewWriteReceipt(ctx context.Context, tx pgx.Tx, out InterviewMethodReceiptV1) error {
	_, e := tx.Exec(ctx, `INSERT INTO interview_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, out.MessageID, out.InvocationID, out.Scope.ActorID, out.Request.Kind, out.CanonicalRequest, out.RequestHash, out.State, marshalJSON(out), out.RecordedAt)
	return e
}
func interviewActionTime(ctx context.Context, tx pgx.Tx) (*time.Time, error) {
	var at time.Time
	e := tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at)
	at = at.UTC()
	return &at, e
}
func interviewActionIssue(r InterviewMethodRecordV1, a domain.InterviewMethodActionV1) error {
	if r.DeadlineReached && a.Kind != "pause" && a.Kind != "cancel" {
		return domain.E("interview_method_expired", "原时限已到，原稿与回执保留；不能延长本次授权")
	}
	if r.AdoptedResult != nil && a.Kind != "pause" && a.Kind != "resume" && a.Kind != "cancel" {
		return domain.E("interview_method_adopted", "本次节目已写入独立分支；继续编辑以实际节目对象为准")
	}
	if r.Revision != a.ExpectedRevision || r.DraftRevision != a.DraftRevision || r.DraftDigest != a.DraftDigest {
		return domain.E("interview_draft_changed", "当前作者稿、核对或方法修订已变化")
	}
	if r.Control != "" && a.Kind != "cancel" && a.Kind != "resume" {
		return domain.E("interview_method_stopped", "原制作已暂停或结束")
	}
	if a.Kind == "save" {
		if a.Origin == "model-candidate" && (len(r.Candidate) == 0 || r.RunState != "succeeded") {
			return domain.E("interview_candidate_pending", "需要原成功候选；未知结果不能替换为成功")
		}
		if a.Origin == "manual-after-failed" && r.RunState != "failed" && r.RunState != "cancelled" {
			return domain.E("interview_candidate_pending", "只有已明确结束的原失败才可开始手写稿")
		}
	}
	if a.Kind == "review" || a.Kind == "adopt" {
		if r.Draft == nil {
			return domain.E("interview_draft_changed", "需要已保存完整章节与逐句删改作者稿")
		}
	}
	if a.Kind == "adopt" && (r.ReviewedDigest != r.DraftDigest || r.ReviewedChecksDigest != r.ChecksDigest || r.ReviewedActor == nil || *r.ReviewedActor != r.Scope.ActorID) {
		return domain.E("interview_review_required", "需独立核对当前完整节目作者稿")
	}
	return nil
}

// Permanent semantic rejection is preserved; transient storage/credential failures are not.
func (s *Store) InterviewMethodAction(ctx context.Context, p Principal, project string, a domain.InterviewMethodActionV1) (InterviewMethodReceiptV1, error) {
	var out InterviewMethodReceiptV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind == "adopt" {
		return out, domain.E("interview_method_invalid", "采用需原完整命令预览入口")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = interviewParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	// Check current scope/read authority first, so replay never bypasses revocation.
	r, f, e := interviewRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, false)
	if e != nil {
		return out, e
	}
	scope := r.Scope
	c, h := interviewActionCanonical(scope, a)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-message:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanInterviewAction(tx.QueryRow(ctx, `SELECT `+interviewActionColumns+` FROM interview_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.Scope != scope || old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原动作身份不能替换完整输入")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	r, f, e = interviewRecordWithSourceTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true, false)
	if e != nil {
		return out, e
	}
	var issue error
	if a.Kind != "pause" && a.Kind != "cancel" {
		actual, cause := ResolveInterviewMethodSourceTx(ctx, tx, p, project, a.BranchID, f.Request.Input.Source)
		if cause == nil && !reflect.DeepEqual(actual, f.Source) {
			cause = domain.E("interview_source_changed", "原录音或完整转录已经变化")
		}
		if cause == nil {
			cause = interviewLiveMethodTx(ctx, tx, f)
		}
		if cause != nil {
			var de *domain.Error
			if !errors.As(cause, &de) || (de.Code != "interview_source_changed" && de.Code != "interview_source_invalid" && de.Code != "interview_source_unconfirmed" && de.Code != "interview_method_changed") {
				return out, cause
			}
			issue = cause
		}
	}
	if issue == nil {
		issue = interviewActionIssue(r, a)
	}
	if issue == nil && a.Kind == "save" {
		issue = domain.ValidateInterviewProposalSourceV1(f.Request.Input, f.Source, *a.Draft)
	}
	if issue == nil && a.Kind == "review" {
		if a.ChecksDigest != r.ChecksDigest || len(a.AcknowledgedCheckIDs) != len(r.ReviewChecks) {
			issue = domain.E("interview_review_required", "请逐项核对当前全部删改、切口及上下文检查")
		} else {
			acks := map[string]bool{}
			for _, id := range a.AcknowledgedCheckIDs {
				if acks[id] {
					issue = domain.E("interview_review_required", "重复确认不能代替另一项上下文检查")
				}
				acks[id] = true
			}
			for _, check := range r.ReviewChecks {
				if !acks[check.ID] {
					issue = domain.E("interview_review_required", "有原句段、切口或上下文尚未核对")
				}
			}
		}
	}
	if issue == nil {
		var pending bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN('dispatching','accepted_pending','unknown_outcome'))`, r.RunID).Scan(&pending); e != nil {
			return out, e
		}
		if pending && (a.Kind == "save" || a.Kind == "resume") {
			issue = domain.E("interview_candidate_pending", "原模型仍未决，不能替换原输出或重派")
		}
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return out, e
	}
	out = InterviewMethodReceiptV1{SchemaVersion: 1, Kind: "interview-program-receipt", State: "applied", Scope: scope, InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &a, CanonicalRequest: c, RequestHash: h, Code: "interview_action_applied", Message: "作者动作已保存；作品通过原命令事务写入独立节目分支", RecordedAt: at, DraftRevision: r.DraftRevision, DraftDigest: r.DraftDigest}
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
			if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET draft=$2,draft_revision=draft_revision+1,reviewed_digest='',reviewed_checks_digest='',reviewed_actor=NULL,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, marshalJSON(a.Draft)); e != nil {
				return out, e
			}
			out.DraftRevision = r.DraftRevision + 1
			out.DraftDigest = domain.InterviewMethodHash(a.Draft)
		case "review":
			if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET reviewed_digest=$2,reviewed_checks_digest=$4,reviewed_actor=$3,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, r.DraftDigest, p.UserID, r.ChecksDigest); e != nil {
				return out, e
			}
			out.DraftRevision = r.DraftRevision
			out.DraftDigest = r.DraftDigest
		case "pause", "resume", "cancel":
			control := a.Kind
			if a.Kind == "resume" {
				control = ""
				if r.Control != "pause" {
					return out, domain.E("interview_method_stopped", "只有原暂停制作可以继续")
				}
			}
			if r.Control == "cancel" {
				return out, domain.E("interview_method_stopped", "已结束制作不能继续")
			}
			if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2,revision=revision+1 WHERE id=$1`, a.InvocationID, control); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET control=$2,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, control); e != nil {
				return out, e
			}
			var terminal bool
			var planRevision int64
			if e = tx.QueryRow(ctx, `SELECT state IN('succeeded','failed','cancelled'),plan_revision FROM runtime_runs WHERE id=$1 FOR UPDATE`, r.RunID).Scan(&terminal, &planRevision); e != nil {
				return out, e
			}
			if !terminal {
				msg := domain.InterviewMethodID(a.MessageID, "runtime-input")
				if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision)VALUES($1,$2,$3,'原节目作者控制',$4)`, msg, r.RunID, a.Kind, planRevision); e != nil {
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
	if e = interviewWriteReceipt(ctx, tx, out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
