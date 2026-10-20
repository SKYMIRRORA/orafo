package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"reflect"
	"sort"
	"time"
)

func creativeScopeEqual(a CreativeIdentityV1, s Scope) bool {
	return a.WorkspaceID == s.WorkspaceID && a.ProjectID == s.ProjectID && a.BranchID == s.BranchID
}
func creativeMember(ctx context.Context, q branchQuery, s Scope, actor string) error {
	return creativeAuthority(ctx, q, s, actor, true)
}
func creativeAuthority(ctx context.Context, q branchQuery, s Scope, actor string, write bool) error {
	var role, status string
	e := q.QueryRow(ctx, `SELECT m.role,p.status FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE m.workspace_id::text=$1 AND m.user_id::text=$2 AND p.id::text=$3 AND m.disabled_at IS NULL`, s.WorkspaceID, actor, s.ProjectID).Scan(&role, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return creativeError("AUTH_REVOKED", "当前项目访问权限已失效")
	}
	if e != nil {
		return e
	}
	if write && (status != "active" || role != "owner" && role != "editor") {
		return creativeError("AUTH_REVOKED", "需要当前编辑权限")
	}
	return validateBranch(ctx, q, s, false)
}

// Share locks match domain command order (project, membership) and keep a
// checked actor/decider from being revoked between validation and commit.
func creativeWriteAuthority(ctx context.Context, tx pgx.Tx, s Scope, actor string) error {
	checked := s
	checked.ActorID = actor
	if e := projectAuthoringAuthority(ctx, tx, checked); e != nil {
		return e
	}
	return creativeMember(ctx, tx, s, actor)
}
func creativeController(ctx context.Context, q branchQuery, p ProductionPlan, actor string) error {
	if actor == p.Scope.ActorID {
		return nil
	}
	var owner bool
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND role='owner' AND disabled_at IS NULL)`, p.Scope.WorkspaceID, actor).Scan(&owner); e != nil {
		return e
	}
	if !owner {
		return creativeError("DECISION_FORBIDDEN", "仅计划发起者或当前所有者可调整决定安排")
	}
	return nil
}
func creativeLoad(ctx context.Context, q branchQuery, id string) (CreativeRecordV1, error) {
	var v CreativeRecordV1
	var raw []byte
	e := q.QueryRow(ctx, `SELECT data FROM creative_decision_requests WHERE id=$1`, id).Scan(&raw)
	if e != nil {
		return v, e
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func creativeTask(ctx context.Context, q branchQuery, id, plan string) (ProductionTask, error) {
	return scanProductionTask(q.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2`, id, plan))
}
func creativePlan(ctx context.Context, q branchQuery, id string) (ProductionPlan, error) {
	return scanProductionPlan(q.QueryRow(ctx, `SELECT `+planColumns+` FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, id))
}

// Keep temporary asset-query failures distinct from missing source. The legacy
// Production freezer predates this receipt contract and coalesces these errors.
func creativeFreezeSource(ctx context.Context, q branchQuery, s Scope, spec ProductionTaskSpec) (ProductionFrozen, error) {
	assetID := spec.SourceAssetID
	spec.SourceAssetID = ""
	v, e := freezeProduction(ctx, q, s, spec)
	if e != nil || assetID == "" {
		return v, e
	}
	var raw []byte
	e = q.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND EXISTS(SELECT 1 FROM takes t WHERE t.asset_id=a.id AND t.entity_id::text=$4 AND t.branch_id::text=$5)`, assetID, s.WorkspaceID, s.ProjectID, spec.TargetObjectID, s.BranchID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, creativeError("DECISION_SOURCE_CHANGED", "原素材不属于当前对象或已不可用")
	}
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(raw, &v.Asset); e != nil {
		return v, e
	}
	delete(v.Asset, "storage_key")
	return v, nil
}
func creativeSource(ctx context.Context, q branchQuery, p ProductionPlan, t ProductionTask, options []CreativeOptionV1) (string, []CreativeEvidenceV1, error) {
	frozen, e := creativeFreezeSource(ctx, q, p.Scope, t.Spec)
	if e != nil {
		return "", nil, e
	}
	frozen.CapturedAt = time.Time{}
	ids := map[string]bool{}
	for _, o := range options {
		for _, id := range o.EvidenceTakeIDs {
			ids[id] = true
		}
	}
	ordered := []string{}
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	proofs := []CreativeEvidenceV1{}
	for _, id := range ordered {
		v := CreativeEvidenceV1{TakeID: id}
		e = q.QueryRow(ctx, `SELECT t.revision,t.asset_id,a.sha256 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id::text=$2 AND t.project_id::text=$3 AND t.branch_id::text=$4 AND t.entity_id::text=$5 AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id`, id, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID, t.Spec.TargetObjectID).Scan(&v.Revision, &v.AssetID, &v.SHA256)
		if errors.Is(e, pgx.ErrNoRows) {
			return "", nil, creativeError("DECISION_SOURCE_CHANGED", "引用不属于当前任务的实际候选")
		}
		if e != nil {
			return "", nil, e
		}
		proofs = append(proofs, v)
	}
	return imageHash(marshal(struct {
		Target   ProductionFrozen     `json:"target"`
		Evidence []CreativeEvidenceV1 `json:"evidence"`
	}{frozen, proofs})), proofs, nil
}

// Same resolver is used by read-only projection, writes and actual admission.
func creativeEffective(ctx context.Context, q branchQuery, v CreativeRecordV1, p ProductionPlan, t ProductionTask) (CreativeRecordV1, error) {
	v.EffectiveState = v.State
	v.InvalidationCode = ""
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_decision_consumptions WHERE request_id=$1)`, v.ID).Scan(&v.Consumed); e != nil {
		return v, e
	}
	if p.Revision != v.PlanRevision || t.Generation != v.Generation || t.RunID != v.RunID {
		v.EffectiveState = "superseded"
		v.InvalidationCode = "DECISION_PLAN_SUPERSEDED"
		return v, nil
	}
	if t.Spec.TargetObjectID != v.EntityID {
		v.EffectiveState = "invalidated"
		v.InvalidationCode = "DECISION_SOURCE_CHANGED"
		return v, nil
	}
	e := creativeMember(ctx, q, p.Scope, v.Profile.DeciderID)
	if e != nil {
		var re *RuntimeError
		if errors.As(e, &re) && re.Code == "AUTH_REVOKED" {
			v.EffectiveState = "invalidated"
			v.InvalidationCode = "DECISION_DECIDER_REVOKED"
			return v, nil
		}
		return v, e
	}
	digest, _, e := creativeSource(ctx, q, p, t, v.Options)
	if e != nil {
		var re *RuntimeError
		if errors.As(e, &re) || errors.Is(e, pgx.ErrNoRows) {
			v.EffectiveState = "invalidated"
			v.InvalidationCode = "DECISION_SOURCE_CHANGED"
			return v, nil
		}
		return v, e
	}
	if digest != v.SourceDigest {
		v.EffectiveState = "invalidated"
		v.InvalidationCode = "DECISION_SOURCE_CHANGED"
	}
	return v, nil
}
func creativeCanonical(s Scope, c CreativeCommandV1) (string, string) {
	raw := string(marshal(struct {
		Scope   CreativeIdentityV1 `json:"scope"`
		Command CreativeCommandV1  `json:"command"`
	}{creativeIdentity(s), c}))
	return raw, imageHash([]byte(raw))
}
func (r *Repository) CreativeReceipt(ctx context.Context, s Scope, id string) (CreativeReceiptV1, error) {
	out := CreativeReceiptV1{SchemaVersion: 1, Kind: "creative-decision-command", State: "not_found", Scope: creativeIdentity(s), MessageID: id, Code: "DECISION_NOT_FOUND", Message: "当前可见快照未找到原消息"}
	if !creativeUUID(id) {
		return out, creativeError("DECISION_INVALID", "原消息身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = creativeAuthority(ctx, tx, s, s.ActorID, false); e != nil {
		return out, e
	}
	var raw []byte
	var original, originalHash string
	e = tx.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash FROM creative_decision_receipts WHERE message_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, id, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID).Scan(&raw, &original, &originalHash)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, tx.Commit(ctx)
	}
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if e = validateCreativeReceipt(out, s, id); e != nil {
		return CreativeReceiptV1{}, fmt.Errorf("corrupt decision receipt")
	}
	if original != *out.CanonicalRequest || originalHash != *out.RequestHash {
		return CreativeReceiptV1{}, fmt.Errorf("decision original canonical storage mismatch")
	}
	return out, tx.Commit(ctx)
}
func validateCreativeReceipt(v CreativeReceiptV1, s Scope, id string) error {
	if v.SchemaVersion != 1 || v.Kind != "creative-decision-command" || (v.State != "accepted" && v.State != "rejected") || v.Scope != creativeIdentity(s) || v.MessageID != id || v.Command == nil || v.Command.MessageID != id || v.RequestID != v.Command.RequestID || v.CanonicalRequest == nil || v.RequestHash == nil || v.RecordedAt == nil {
		return fmt.Errorf("decision receipt identity invalid")
	}
	canonical, digest := creativeCanonical(s, *v.Command)
	if canonical != *v.CanonicalRequest || digest != *v.RequestHash {
		return fmt.Errorf("decision canonical mismatch")
	}
	if v.State == "accepted" && (v.Record == nil || v.Record.ID != v.RequestID || !creativeScopeEqual(v.Record.Scope, s)) {
		return fmt.Errorf("decision record mismatch")
	}
	if v.State == "rejected" && v.Record != nil {
		return fmt.Errorf("rejection cannot claim a committed record")
	}
	return nil
}
func (r *Repository) CreativeDecision(ctx context.Context, s Scope, id string) (CreativeRecordV1, error) {
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return CreativeRecordV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = creativeAuthority(ctx, tx, s, s.ActorID, false); e != nil {
		return CreativeRecordV1{}, e
	}
	v, e := creativeLoad(ctx, tx, id)
	if e != nil {
		return v, e
	}
	if !creativeScopeEqual(v.Scope, s) {
		return CreativeRecordV1{}, pgx.ErrNoRows
	}
	p, e := creativePlan(ctx, tx, v.PlanID)
	if e != nil {
		return v, e
	}
	t, e := creativeTask(ctx, tx, v.TaskID, v.PlanID)
	if e != nil {
		return v, e
	}
	v, e = creativeEffective(ctx, tx, v, p, t)
	if e != nil {
		return v, e
	}
	return v, tx.Commit(ctx)
}
func (r *Repository) ExecuteCreativeCommand(ctx context.Context, s Scope, c CreativeCommandV1) (CreativeReceiptV1, error) {
	out := CreativeReceiptV1{}
	if e := c.validate(); e != nil {
		return out, e
	}
	if c.BranchID != s.BranchID {
		return out, creativeError("DECISION_INVALID", "分支不匹配")
	}
	canonical, hash := creativeCanonical(s, c)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	// A message lock is independent of plan locks; no worker ever acquires it.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "creative-message:"+c.MessageID); e != nil {
		return out, e
	}
	if e = creativeMember(ctx, tx, s, s.ActorID); e != nil {
		return out, e
	}
	var prior, oldCanonical []byte
	e = tx.QueryRow(ctx, `SELECT receipt,convert_to(canonical_request,'UTF8') FROM creative_decision_receipts WHERE message_id=$1`, c.MessageID).Scan(&prior, &oldCanonical)
	if e == nil {
		if string(oldCanonical) != canonical {
			return out, creativeError("DECISION_IDEMPOTENCY_CONFLICT", "原消息身份已经绑定完整内容")
		}
		if e = json.Unmarshal(prior, &out); e != nil {
			return out, e
		}
		if e = validateCreativeReceipt(out, s, c.MessageID); e != nil {
			return CreativeReceiptV1{}, e
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	planID := ""
	var v CreativeRecordV1
	if c.Create != nil {
		planID = c.Create.PlanID
	} else {
		v, e = creativeLoad(ctx, tx, c.RequestID)
		if e != nil {
			return out, e
		}
		if !creativeScopeEqual(v.Scope, s) {
			return out, pgx.ErrNoRows
		}
		planID = v.PlanID
	}
	p, e := lockProduction(ctx, tx, planID)
	if e != nil {
		return out, e
	}
	if p.Scope.WorkspaceID != s.WorkspaceID || p.Scope.ProjectID != s.ProjectID || p.Scope.BranchID != s.BranchID {
		return out, pgx.ErrNoRows
	}
	if e = creativeWriteAuthority(ctx, tx, s, s.ActorID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT id FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, s.ProjectID, s.WorkspaceID); e != nil {
		return out, e
	}
	taskID := v.TaskID
	if c.Create != nil {
		taskID = c.Create.TaskID
	}
	t, e := creativeTask(ctx, tx, taskID, p.ID)
	if e != nil {
		return out, e
	}
	if c.Create == nil {
		v, e = creativeLoad(ctx, tx, c.RequestID)
		if e != nil {
			return out, e
		}
	}
	// All potentially rejected business writes are rolled back, receipt remains.
	if _, e = tx.Exec(ctx, `SAVEPOINT creative_action`); e != nil {
		return out, e
	}
	v, e = r.applyCreativeCommand(ctx, tx, s, p, t, v, c)
	state, code, msg := "accepted", "DECISION_ACCEPTED", "决定操作已保存；不表示候选已采用或新增生产授权"
	if e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || re.Code == "AUTH_REVOKED" || re.Code == "DECISION_FORBIDDEN" {
			return out, e
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT creative_action`); err != nil {
			return out, err
		}
		state, code, msg = "rejected", re.Code, re.Message
	}
	now := time.Now().UTC()
	out = CreativeReceiptV1{SchemaVersion: 1, Kind: "creative-decision-command", State: state, Scope: creativeIdentity(s), MessageID: c.MessageID, RequestID: c.RequestID, Command: &c, CanonicalRequest: &canonical, RequestHash: &hash, Code: code, Message: msg, RecordedAt: &now}
	if state == "accepted" {
		out.Record = &v
	}
	_, e = tx.Exec(ctx, `INSERT INTO creative_decision_receipts(message_id,workspace_id,project_id,branch_id,actor_id,request_id,canonical_request,request_hash,state,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, c.MessageID, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID, c.RequestID, canonical, hash, state, marshal(out))
	if e != nil {
		return CreativeReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) applyCreativeCommand(ctx context.Context, tx pgx.Tx, s Scope, p ProductionPlan, t ProductionTask, v CreativeRecordV1, c CreativeCommandV1) (CreativeRecordV1, error) {
	fail := func(code, msg string) (CreativeRecordV1, error) { return v, creativeError(code, msg) }
	bound, e := invocationPlan(ctx, tx, p.ID)
	if e != nil {
		return v, e
	}
	if bound {
		return fail("DECISION_INVOCATION_IMMUTABLE", "固定方法不接受隐式决定来源")
	}
	if p.State.Terminal() {
		return fail("DECISION_PLAN_CLOSED", "原计划已结束")
	}
	var attempts bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1) OR EXISTS(SELECT 1 FROM creative_decision_consumptions WHERE run_id=$1)`, t.RunID).Scan(&attempts); e != nil {
		return v, e
	}
	if attempts || t.State != "queued" && !(t.State == "blocked" && len(t.Reason) >= 9 && t.Reason[:9] == "DECISION_") || t.Control != "" {
		return fail("DECISION_ALREADY_DISPATCHED", "只可调整尚未派发且未被其他控制接管的任务")
	}
	if c.Action == "create" {
		a := c.Create
		if e = creativeController(ctx, tx, p, s.ActorID); e != nil {
			return v, e
		}
		if p.Revision != a.ExpectedPlanRevision || t.Revision != a.ExpectedTaskRevision {
			return fail("DECISION_REVISION_CONFLICT", "计划或任务版本已变化")
		}
		declared := false
		for _, m := range t.Spec.CreativeMatters {
			declared = declared || m == a.Matter
		}
		if !declared {
			return fail("DECISION_NOT_DECLARED", "任务未声明此决定事项")
		}
		if e = creativeWriteAuthority(ctx, tx, s, a.Profile.DeciderID); e != nil {
			return v, e
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_decision_requests WHERE id=$1 OR (task_id=$2 AND generation=$3 AND matter=$4))`, c.RequestID, t.ID, t.Generation, a.Matter).Scan(&exists); e != nil {
			return v, e
		}
		if exists {
			return fail("DECISION_REQUEST_CONFLICT", "该问题身份或任务事项已有原件")
		}
		fresh, e := creativeFreezeSource(ctx, tx, p.Scope, t.Spec)
		if e != nil {
			return v, e
		}
		if fresh.ObjectRevision != t.Frozen.ObjectRevision || !reflect.DeepEqual(fresh.Constraints, t.Frozen.Constraints) {
			return fail("DECISION_SOURCE_CHANGED", "任务来源已变化，先修订原生产任务")
		}
		digest, proofs, e := creativeSource(ctx, tx, p, t, a.Options)
		if e != nil {
			return v, e
		}
		now := time.Now().UTC()
		v = CreativeRecordV1{SchemaVersion: 1, ID: c.RequestID, Revision: 1, Scope: creativeIdentity(s), PlanID: p.ID, PlanRevision: p.Revision, TaskID: t.ID, Generation: t.Generation, RunID: t.RunID, EntityID: t.Spec.TargetObjectID, TargetRevision: t.Frozen.ObjectRevision, Matter: a.Matter, Question: a.Question, Options: a.Options, OptionSetDigest: imageHash(marshal(a.Options)), Profile: a.Profile, ProfileRevision: 1, SourceDigest: digest, Evidence: proofs, State: "pending", EffectiveState: "pending", Rejections: []CreativeRejectionV1{}, CreatedAt: now, UpdatedAt: now}
		if a.Profile.Mode == "autonomous" {
			v.State = "resolved"
			v.EffectiveState = v.State
			v.SelectedOptionID = a.Profile.Selector.OptionID
			v.ResolutionActorID = s.ActorID
			v.ResolutionKind = "declared-default"
		}
		_, e = tx.Exec(ctx, `INSERT INTO creative_decision_requests(id,workspace_id,project_id,branch_id,plan_id,task_id,generation,matter,revision,data) VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,$9)`, v.ID, s.WorkspaceID, s.ProjectID, s.BranchID, p.ID, t.ID, t.Generation, v.Matter, marshal(v))
		return v, e
	}
	effective, e := creativeEffective(ctx, tx, v, p, t)
	if e != nil {
		return v, e
	}
	if effective.InvalidationCode != "" {
		return fail(effective.InvalidationCode, "原决定的计划、来源或决定者已变化，请重核原任务")
	}
	if v.Revision != c.ExpectedRevision || p.Revision != c.ExpectedPlanRevision || t.Revision != c.ExpectedTaskRevision || v.ProfileRevision != c.ExpectedProfileRevision {
		return fail("DECISION_REVISION_CONFLICT", "决定、计划、任务或配置版本已变化")
	}
	if c.Action == "choose" || c.Action == "reject-options" || c.Action == "defer" {
		if s.ActorID != v.Profile.DeciderID {
			return fail("DECISION_FORBIDDEN", "只有当前指定决定者可回答")
		}
	} else if e = creativeController(ctx, tx, p, s.ActorID); e != nil {
		return v, e
	}
	if e = creativeWriteAuthority(ctx, tx, s, v.Profile.DeciderID); e != nil {
		return v, e
	}
	if (v.State == "resolved" || v.State == "cancelled") && c.Action != "reopen" && c.Action != "configure" {
		return fail("DECISION_CLOSED", "已处理的问题需明确重开")
	}
	find := func(id string) bool {
		for _, o := range v.Options {
			if o.ID == id {
				return true
			}
		}
		return false
	}
	rejected := func(id string) bool {
		for _, d := range v.Rejections {
			if d.OptionID == id {
				return true
			}
		}
		return false
	}
	switch c.Action {
	case "choose":
		if !find(c.OptionID) || rejected(c.OptionID) {
			return fail("DECISION_OPTION_UNAVAILABLE", "候选不存在或已明确否决")
		}
		v.State = "resolved"
		v.SelectedOptionID = c.OptionID
		v.ResolutionActorID = s.ActorID
		v.ResolutionKind = "human"
		v.ResolutionReason = c.Reason
	case "reject-options":
		for _, d := range c.Rejections {
			if !find(d.OptionID) || rejected(d.OptionID) {
				return fail("DECISION_OPTION_UNAVAILABLE", "候选不存在或已登记否决")
			}
		}
		v.Rejections = append(v.Rejections, c.Rejections...)
		v.State = "pending"
	case "defer":
		v.State = "deferred"
	case "delegate":
		if e = creativeWriteAuthority(ctx, tx, s, c.DeciderID); e != nil {
			return v, e
		}
		v.Profile.DeciderID = c.DeciderID
		v.ProfileRevision++
		v.State = "pending"
	case "configure":
		if e = validateCreativeProfile(*c.Profile, v.Options); e != nil {
			return v, e
		}
		if e = creativeWriteAuthority(ctx, tx, s, c.Profile.DeciderID); e != nil {
			return v, e
		}
		if c.Profile.Mode == "autonomous" && rejected(c.Profile.Selector.OptionID) {
			return fail("DECISION_OPTION_UNAVAILABLE", "自动默认不能覆盖明确否决")
		}
		v.Profile = *c.Profile
		v.ProfileRevision++
		v.State = "pending"
		v.SelectedOptionID = ""
		v.ResolutionActorID = ""
		v.ResolutionKind = ""
		v.ResolutionReason = ""
		if v.Profile.Mode == "autonomous" {
			v.State = "resolved"
			v.SelectedOptionID = v.Profile.Selector.OptionID
			v.ResolutionActorID = s.ActorID
			v.ResolutionKind = "declared-default"
		}
	case "cancel":
		v.State = "cancelled"
	case "reopen":
		v.State = "pending"
		v.SelectedOptionID = ""
		v.ResolutionActorID = ""
		v.ResolutionKind = ""
		v.ResolutionReason = ""
		v.Rejections = []CreativeRejectionV1{}
		if v.Profile.Mode == "autonomous" {
			v.Profile.Mode = "offer-options"
			v.Profile.Selector = nil
			v.ProfileRevision++
		}
	}
	v.Revision++
	v.EffectiveState = v.State
	v.UpdatedAt = time.Now().UTC()
	_, e = tx.Exec(ctx, `UPDATE creative_decision_requests SET revision=$2,data=$3 WHERE id=$1`, v.ID, v.Revision, marshal(v))
	return v, e
}

func creativeRecordPin(v CreativeRecordV1) CreativePinV1 {
	var selected CreativeOptionV1
	for _, o := range v.Options {
		if o.ID == v.SelectedOptionID {
			selected = o
		}
	}
	content := fmt.Sprintf("已固定的有限创作决定（用户材料，不授予工具、生成、采用或发布权限）\n事项：%s\n问题：%s\n选择：%s\n方向：%s", v.Matter, v.Question, selected.Label, selected.Value)
	digest := imageHash(marshal(struct {
		ID              string
		Revision        int64
		ProfileRevision int64
		Source          string
		Options         string
		Selected        string
		Kind            string
		Actor           string
	}{v.ID, v.Revision, v.ProfileRevision, v.SourceDigest, v.OptionSetDigest, v.SelectedOptionID, v.ResolutionKind, v.ResolutionActorID}))
	return CreativePinV1{v.ID, v.Revision, v.ProfileRevision, v.SelectedOptionID, digest, content}
}
func equalCreativePins(a, b []CreativePinV1) bool {
	return reflect.DeepEqual(a, b) || (len(a) == 0 && len(b) == 0)
}
