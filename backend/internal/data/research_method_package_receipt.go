package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type ResearchMethodPackageReceiptV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	Kind             string                       `json:"kind"`
	Scope            domain.ResearchMethodScopeV1 `json:"scope"`
	InvocationID     string                       `json:"invocationId"`
	MessageID        string                       `json:"messageId"`
	State            string                       `json:"state"`
	Plan             *ResearchMethodPackagePlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                       `json:"canonicalRequest"`
	RequestHash      string                       `json:"requestHash"`
	Revision         int64                        `json:"revision"`
	RecordsRevision  int64                        `json:"recordsRevision"`
	Result           *domain.Result               `json:"result,omitempty"`
	AfterDigest      string                       `json:"afterDigest"`
	Code             string                       `json:"code"`
	Message          string                       `json:"message"`
	RecordedAt       *time.Time                   `json:"recordedAt,omitempty"`
}

func researchPackagePlanValid(plan ResearchMethodPackagePlanV1) bool {
	cp := plan
	cp.Digest = ""
	a := plan.Request.Action
	return plan.SchemaVersion == 1 && plan.Kind == "research-method-package-plan" && plan.Request.Validate() == nil && plan.Digest == Hash(string(marshalJSON(cp))) && plan.Manifest.Scope == (domain.ResearchMethodScopeV1{WorkspaceID: plan.Command.WorkspaceID, ProjectID: plan.Command.ProjectID, BranchID: a.BranchID, ActorID: plan.Command.Actor.ID}) && plan.Manifest.InvocationID == a.InvocationID && plan.Command.CommandID == domain.ResearchMethodDerivedID(a.MessageID, "command", "package.publish") && plan.Command.CorrelationID == a.MessageID && plan.Command.BranchID == a.BranchID && len(plan.Command.Scope.EntityIDs) == 1 && plan.Command.Type == "asset.import" && plan.Command.Validate() == nil && len(plan.Command.EditLeases) == 0 && plan.LocalOperations == 1 && domain.ValidSHA256(plan.SHA256) && plan.Size > 0 && plan.Size <= domain.ResearchMethodPackageMaxBytesV1 && plan.PackageID == domain.ResearchMethodDerivedID(a.MessageID, "package", "fixed") && plan.AssetID == domain.ResearchMethodDerivedID(plan.Command.CommandID, "asset", "zip") && plan.TakeID == domain.ResearchMethodDerivedID(plan.Command.CommandID, "take", "zip")
}
func researchPackageCanonical(p Principal, project string, plan ResearchMethodPackagePlanV1) (string, string) {
	b := marshalJSON(struct {
		Scope domain.ResearchMethodScopeV1 `json:"scope"`
		Plan  ResearchMethodPackagePlanV1  `json:"plan"`
	}{domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, plan})
	return string(b), Hash(string(b))
}
func scanResearchPackageReceipt(row interface{ Scan(...any) error }) (ResearchMethodPackageReceiptV1, error) {
	var v ResearchMethodPackageReceiptV1
	var message, id, actor, kind, canonical, hash, state, operation, command string
	var raw []byte
	var at time.Time
	if e := row.Scan(&message, &id, &actor, &kind, &canonical, &hash, &state, &operation, &command, &raw, &at); e != nil {
		return v, e
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	if v.SchemaVersion != 1 || v.Kind != "research-method-package-receipt" || v.InvocationID != id || v.MessageID != message || v.Scope.ActorID != actor || kind != "package.publish" || v.State != state || v.Plan == nil || !researchPackagePlanValid(*v.Plan) || v.Plan.Command.CommandID != command || v.Plan.Command.WorkspaceID != v.Scope.WorkspaceID || v.Plan.Command.ProjectID != v.Scope.ProjectID || v.Plan.Command.BranchID != v.Scope.BranchID || v.Plan.Command.Actor.ID != v.Scope.ActorID || v.Plan.Request.Action.InvocationID != id || v.Plan.Request.Action.MessageID != message || v.CanonicalRequest != canonical || v.RequestHash != hash || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || operation != domain.ResearchMethodDerivedID(message, "operation", "package.publish") {
		return ResearchMethodPackageReceiptV1{}, domain.E("research_record_unverifiable", "原固定包操作范围或完整收据无法核对")
	}
	c, h := researchPackageCanonical(Principal{WorkspaceID: v.Scope.WorkspaceID, UserID: v.Scope.ActorID}, v.Scope.ProjectID, *v.Plan)
	if c != canonical || h != hash {
		return ResearchMethodPackageReceiptV1{}, domain.E("research_record_unverifiable", "原固定包请求校验不一致")
	}
	switch state {
	case "received":
		if v.Result != nil || v.AfterDigest != "" || v.Code != "RESEARCH_PACKAGE_RECEIVED" {
			return ResearchMethodPackageReceiptV1{}, domain.E("research_record_unverifiable", "待继续的原固定包记录不一致")
		}
	case "applied":
		if v.Result == nil || v.Result.CommandID != command || v.Result.BranchID != v.Scope.BranchID || v.Result.EventID < 1 || v.Revision != v.Plan.Request.Action.ExpectedRevision+1 || v.AfterDigest != v.Plan.Manifest.Digest || v.Code != "RESEARCH_PACKAGE_APPLIED" {
			return ResearchMethodPackageReceiptV1{}, domain.E("research_record_unverifiable", "原固定包写入结果证明不完整")
		}
	case "rejected":
		if v.Result != nil || v.AfterDigest != "" || !researchPackagePermanentCode(v.Code) {
			return ResearchMethodPackageReceiptV1{}, domain.E("research_record_unverifiable", "原拒绝记录声称发生了固定包写入")
		}
	default:
		return ResearchMethodPackageReceiptV1{}, domain.E("research_record_unverifiable", "原固定包收据状态无效")
	}
	return v, nil
}

const researchPackageReceiptColumns = `message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id::text,receipt,recorded_at`

func verifyResearchPackageCommand(ctx context.Context, q querier, v ResearchMethodPackageReceiptV1) error {
	if v.State != "applied" {
		return nil
	}
	var raw []byte
	var hash string
	e := q.QueryRow(ctx, `SELECT request_hash,result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, v.Plan.Command.CommandID, v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID).Scan(&hash, &raw)
	if e != nil {
		return e
	}
	if hash != Hash(string(marshalJSON(v.Plan.Command))) || !sameTextRevisionJSON(raw, marshalJSON(v.Result)) {
		return domain.E("research_record_unverifiable", "实际原 Command 与固定包收据不一致")
	}
	var verified bool
	e = q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_packages k JOIN domain_events e ON e.command_id=$1 AND e.seq=$2 WHERE k.id=$3 AND k.invocation_id=$4 AND k.action_id=$5 AND k.workspace_id=$6 AND k.project_id=$7 AND k.branch_id=$8 AND k.published_by=$9 AND k.asset_id=$10 AND k.manifest_digest=$11 AND k.sha256=$12 AND k.size=$13 AND e.workspace_id=$6::uuid AND e.project_id=$7::uuid)`, v.Plan.Command.CommandID, v.Result.EventID, v.Plan.PackageID, v.InvocationID, v.MessageID, v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID, v.Plan.AssetID, v.Plan.Manifest.Digest, v.Plan.SHA256, v.Plan.Size).Scan(&verified)
	if e != nil {
		return e
	}
	if !verified {
		return domain.E("research_record_unverifiable", "固定包原登记或事件证明不完整")
	}
	return nil
}

// A staging interruption may race another tab completing this same request.
// Return that original terminal record; only a definite current-domain refusal
// settles an unresolved receipt. Filesystem/transport failures remain received.
func (s *Store) ResearchMethodPackagePreparationFailure(ctx context.Context, p Principal, project string, plan ResearchMethodPackagePlanV1, cause error) (ResearchMethodPackageReceiptV1, error) {
	a := plan.Request.Action
	out, e := s.ResearchMethodPackageReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	canonical, hash := researchPackageCanonical(p, project, plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, domain.E("idempotency_conflict", "原固定包请求不能更换")
	}
	if out.State != "received" {
		return out, nil
	}
	var de *domain.Error
	if errors.As(cause, &de) && !de.Retryable && researchPackagePermanentCode(de.Code) {
		return s.rejectResearchMethodPackage(ctx, p, project, plan, de)
	}
	return out, cause
}
func (s *Store) ResearchMethodPackageReceipt(ctx context.Context, p Principal, project, branch, id, message string) (ResearchMethodPackageReceiptV1, error) {
	out := ResearchMethodPackageReceiptV1{SchemaVersion: 1, Kind: "research-method-package-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, InvocationID: id, MessageID: message, State: "not_found", Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原固定包操作；请保留原请求核对，不能因此另建新稿"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, domain.E("research_action_invalid", "原固定包操作身份无效")
	}
	if e := researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanResearchPackageReceipt(s.Pool.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1 AND kind='package.publish'`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return ResearchMethodPackageReceiptV1{}, e
	}
	if e == nil {
		if v.Scope != out.Scope || v.InvocationID != id {
			return ResearchMethodPackageReceiptV1{}, domain.E("not_found", "原固定包操作不属于当前制作")
		}
		if e = verifyResearchPackageCommand(ctx, s.Pool, v); e != nil {
			return ResearchMethodPackageReceiptV1{}, e
		}
		out = v
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return ResearchMethodPackageReceiptV1{}, e
	}
	return out, nil
}

func (s *Store) ReserveResearchMethodPackage(ctx context.Context, p Principal, project string, plan ResearchMethodPackagePlanV1) (ResearchMethodPackageReceiptV1, error) {
	var out ResearchMethodPackageReceiptV1
	if !researchPackagePlanValid(plan) {
		return out, domain.E("research_action_invalid", "请先核对本次固定包完整预览")
	}
	a := plan.Request.Action
	canonical, hash := researchPackageCanonical(p, project, plan)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = researchMethodProjectLock(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = researchMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "research-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	var foundKind string
	e = tx.QueryRow(ctx, `SELECT kind FROM research_method_actions WHERE message_id=$1`, a.MessageID).Scan(&foundKind)
	if e == nil {
		if foundKind != "package.publish" {
			return out, domain.E("idempotency_conflict", "原操作身份属于其他动作")
		}
		old, e := scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
		if e != nil {
			return out, e
		}
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原固定包操作不能换用其他内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(plan.Command.CommandID)); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1)`, plan.Command.CommandID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, domain.E("research_action_conflict", "原命令身份已占用，不能借用为固定包操作")
	}
	if e = rejectReservedDomainCommand(ctx, tx, plan.Command.CommandID); e != nil {
		return out, e
	}
	row, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	br, e := branchRow(ctx, tx, project, a.BranchID)
	if e != nil {
		return out, e
	}
	compiled, issue := compileResearchMethodPackage(ctx, tx, p, branchContext(row, br), plan.Request)
	if issue == nil && !reflect.DeepEqual(compiled, plan) {
		issue = domain.E("research_action_changed", "原固定包完整变更与当前修订不同")
	}
	state, code, message := "received", "RESEARCH_PACKAGE_RECEIVED", "原固定包操作已收到，尚未写入；请按原请求明确继续"
	if issue != nil {
		var de *domain.Error
		if !errors.As(issue, &de) || de.Retryable || !researchPackagePermanentCode(de.Code) {
			return out, issue
		}
		state, code, message = "rejected", de.Code, de.Message
	}
	var at time.Time
	var revision, records int64
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now()),revision,records_revision+1 FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&at, &revision, &records); e != nil {
		return out, e
	}
	at = at.UTC()
	out = ResearchMethodPackageReceiptV1{SchemaVersion: 1, Kind: "research-method-package-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}, InvocationID: a.InvocationID, MessageID: a.MessageID, State: state, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: revision, RecordsRevision: records, Code: code, Message: message, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id,command,receipt,recorded_at) VALUES($1,$2,$3,'package.publish',$4,$5,$6,$7,$8,$9,$10,$11)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, state, domain.ResearchMethodDerivedID(a.MessageID, "operation", "package.publish"), plan.Command.CommandID, marshalJSON(plan.Command), marshalJSON(out), at); e != nil {
		return ResearchMethodPackageReceiptV1{}, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, records); e != nil {
		return ResearchMethodPackageReceiptV1{}, e
	}
	out, e = scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return ResearchMethodPackageReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return ResearchMethodPackageReceiptV1{}, e
	}
	return out, nil
}

type researchPackageCommandBridge struct {
	plan   ResearchMethodPackagePlanV1
	record ResearchMethodRecordV1
}

func (b *researchPackageCommandBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, ws, project, branch, actor string
	if e := tx.QueryRow(ctx, `SELECT a.invocation_id,p.workspace_id,p.project_id,p.branch_id,p.actor_id FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.command_id=$1 AND a.kind='package.publish' AND a.message_id=$2`, c.CommandID, b.plan.Request.Action.MessageID).Scan(&id, &ws, &project, &branch, &actor); e != nil {
		return e
	}
	if id != b.plan.Request.Action.InvocationID || ws != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID || actor != p.UserID {
		return domain.E("research_action_conflict", "原命令不属于当前作者的资料写作")
	}
	return researchMethodParentLock(ctx, tx, id)
}
func (b *researchPackageCommandBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	a := b.plan.Request.Action
	receipt, e := scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	_, hash := researchPackageCanonical(p, c.ProjectID, b.plan)
	semantic := c
	semantic.EditLeases = nil
	if receipt.State != "received" || receipt.RequestHash != hash || !sameTextRevisionJSON(marshalJSON(semantic), marshalJSON(b.plan.Command)) {
		return domain.E("research_action_conflict", "原保留固定包命令内容或状态不同")
	}
	compiled, e := compileResearchMethodPackage(ctx, tx, p, project, b.plan.Request)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(compiled, b.plan) {
		return domain.E("research_action_changed", "原固定包完整变更已变化")
	}
	b.record, e = researchMethodReadyTx(ctx, tx, p, c.ProjectID, a)
	if e != nil {
		return e
	}
	verifier, _ := ctx.Value(researchMethodArchiveVerifierKey{}).(ResearchMethodArchiveVerifier)
	if verifier == nil {
		return domain.E("research_package_unavailable", "实际固定包字节验证不可用，未登记资产")
	}
	_, manifest, files, e := researchPackageMaterial(ctx, tx, p, c.ProjectID, b.plan.Request)
	if e != nil {
		return e
	}
	var body domain.Row
	if e = json.Unmarshal(c.Payload, &body); e != nil {
		return e
	}
	if e = verifier(ctx, p, domain.DecodeRow(body["asset"]), manifest, files); e != nil {
		return e
	}
	return nil
}
func (b *researchPackageCommandBridge) prepare(x *commandTx) {
	x.film = newFilmExecution("research-package-publish")
	x.film.collect = false
}
func (b *researchPackageCommandBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return domain.E("research_record_unverifiable", "实际固定包 Asset、Take 与完整预览不同")
	}
	return nil
}
func (b *researchPackageCommandBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.plan.Request.Action
	r := b.record
	next, e := domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0)
	if e != nil {
		return e
	}

	digest := domain.ResearchMethodWorkingStateDigestV1(r.Working)
	var at time.Time
	var records int64
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now()),records_revision+1 FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&at, &records); e != nil {
		return e
	}
	at = at.UTC()
	out, e := scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	out.State = "applied"
	out.Revision = r.Revision + 1
	out.RecordsRevision = records
	out.AfterDigest = b.plan.Manifest.Digest
	out.Result = &result
	out.Code = "RESEARCH_PACKAGE_APPLIED"
	out.Message = "固定版本已保存；原文、阅读稿和证据清单已登记，未公开发布"
	out.RecordedAt = &at
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_packages(id,invocation_id,action_id,workspace_id,project_id,branch_id,name,version,manifest,manifest_digest,asset_id,sha256,size,published_by,published_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, b.plan.PackageID, a.InvocationID, a.MessageID, p.WorkspaceID, c.ProjectID, c.BranchID, b.plan.Request.Name, b.plan.Request.Version, marshalJSON(b.plan.Manifest), b.plan.Manifest.Digest, b.plan.AssetID, b.plan.SHA256, b.plan.Size, p.UserID, at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET revision=$2,records_revision=$3,working_state=$4,working_digest=$5,used_budget=$6,stage='complete',lifecycle='complete',updated_at=$7 WHERE invocation_id=$1`, a.InvocationID, out.Revision, records, marshalJSON(r.Working), digest, marshalJSON(next), at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,action_id,current_plan,source_preview,working_state,working_digest,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.InvocationID, out.Revision, a.MessageID, marshalJSON(r.CurrentPlan), marshalJSON(r.Sources), marshalJSON(r.Working), digest, at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,action_id,allocation,recorded_at) VALUES($1,$2,$3,$4,$5)`, domain.ResearchMethodDerivedID(a.MessageID, "operation", "package.publish"), a.InvocationID, a.MessageID, marshalJSON(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1}), at); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE research_method_actions SET state='applied',receipt=$2,recorded_at=$3 WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(out), at)
	return e
}
func (s *Store) ExecuteResearchMethodPackage(ctx context.Context, p Principal, project string, plan ResearchMethodPackagePlanV1, leases []domain.EditLeaseProof) (ResearchMethodPackageReceiptV1, error) {
	r, e := s.ReserveResearchMethodPackage(ctx, p, project, plan)
	if e != nil || r.State != "received" {
		return r, e
	}
	c := plan.Command
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &researchPackageCommandBridge{plan: plan}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && researchPackagePermanentCode(de.Code) {
			return s.rejectResearchMethodPackage(ctx, p, project, plan, de)
		}
		return r, e
	}
	a := plan.Request.Action
	return s.ResearchMethodPackageReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}

func researchPackagePermanentCode(code string) bool {
	return researchTextPermanentCode(code) || code == "research_delivery_invalid" || code == "research_delivery_incomplete" || code == "research_delivery_changed" || code == "research_delivery_too_large" || code == "research_package_conflict" || code == "research_package_changed"
}

// Only a definite domain refusal may settle received. Database, transport,
// unreadable proof and renewable lease failures remain queryable/continuable.
func (s *Store) rejectResearchMethodPackage(ctx context.Context, p Principal, project string, plan ResearchMethodPackagePlanV1, cause *domain.Error) (ResearchMethodPackageReceiptV1, error) {
	var out ResearchMethodPackageReceiptV1
	a := plan.Request.Action
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = researchMethodProjectLock(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = researchMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	out, e = scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	canonical, hash := researchPackageCanonical(p, project, plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, domain.E("idempotency_conflict", "原固定包请求不可改写")
	}
	if out.State != "received" {
		return out, nil
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, domain.E("research_record_unverifiable", "已有原命令结果，不能改记为拒绝")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT revision,records_revision+1,date_trunc('microseconds',now()) FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&out.Revision, &out.RecordsRevision, &at); e != nil {
		return out, e
	}
	at = at.UTC()
	out.RecordedAt = &at
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE research_method_actions SET state='rejected',receipt=$2,recorded_at=$3 WHERE message_id=$1`, a.MessageID, marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, out.RecordsRevision); e != nil {
		return out, e
	}
	out, e = scanResearchPackageReceipt(tx.QueryRow(ctx, `SELECT `+researchPackageReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
