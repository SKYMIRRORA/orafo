package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"time"
)

func characterMethodLiveTx(ctx context.Context, tx pgx.Tx, scope Scope, id string, g *gateway.Gateway) error {
	var raw []byte
	var enabled, within bool
	var control string
	e := tx.QueryRow(ctx, `SELECT i.dependency_lock,p.control,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.workspace_id=$2 AND s.project_id=$3 AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id'),now()<i.created_at+make_interval(secs=>(i.input->'budget'->>'maxDurationSeconds')::integer) FROM character_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1`, id, scope.WorkspaceID, scope.ProjectID).Scan(&raw, &control, &enabled, &within)
	if e != nil {
		return e
	}
	if control != "" {
		return invocationError("CHARACTER_METHOD_CONTROL_PENDING", "原计划停止或暂停意图仍在生效")
	}
	if !enabled {
		return invocationError("METHOD_SELECTION_CONFLICT", "原方法安装已不可执行")
	}
	if !within {
		return invocationError("CHARACTER_METHOD_BUDGET_EXCEEDED", "原计划时限已到，原结果继续保留")
	}
	var pin MethodDependencyLock
	if e = json.Unmarshal(raw, &pin); e != nil {
		return e
	}
	skill, e := methodSkillTx(ctx, tx, scope, pin.SkillRef, true)
	if e != nil {
		return e
	}
	if skill.DomainExecution == nil || skill.DomainExecution.Kind != "character-package" || skill.DomainExecution.Character == nil || methodSkillHash(skill) != pin.SkillHash {
		return invocationError("METHOD_LOCK_INVALID", "原角色方法内容无法核对")
	}
	if g != nil {
		live, issues := methodDependencies(skill, g)
		if len(issues) > 0 || live.Digest != pin.Digest {
			return invocationError("METHOD_CONFIGURATION_CONFLICT", "当前服务与原固定依赖不一致")
		}
	}
	return nil
}
func characterMediaPreview(run Run) CharacterMethodMediaPreviewV1 {
	out := CharacterMethodMediaPreviewV1{SchemaVersion: 1, Kind: "character-method-media-preview", Selection: *run.CharacterMethodMedia, RunID: run.ID, OperationID: run.ProductionDomain.OperationID, Prompt: run.Goal, Budget: run.Budget}
	out.Digest = imageHash(marshal(out))
	return out
}
func (s *Service) characterMediaPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in CharacterMethodMediaRequestV1) (Run, error) {
	if e := projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return Run{}, e
	}
	if e := validateBranch(ctx, tx, scope, true); e != nil {
		return Run{}, e
	}
	if e := checkProjectProduction(ctx, tx, scope); e != nil {
		return Run{}, e
	}
	if e := characterMethodLiveTx(ctx, tx, scope, in.Action.InvocationID, s.Gateway); e != nil {
		return Run{}, e
	}
	source, e := data.ResolveCharacterMethodMediaTx(s.Repo.characterMethodSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in.Action, in.ItemID, in.Generation, true)
	if e != nil {
		return Run{}, runtimeDomainError(e)
	}
	return s.prepareCharacterMethodMedia(ctx, scope, in, source)
}
func (s *Service) PreviewCharacterMethodMedia(ctx context.Context, scope Scope, in CharacterMethodMediaRequestV1) (CharacterMethodMediaPreviewV1, error) {
	var out CharacterMethodMediaPreviewV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	run, e := s.characterMediaPreviewTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	return characterMediaPreview(run), nil
}
func characterMediaCanonical(scope Scope, in CreateCharacterMethodMediaV1) (string, string) {
	return invocationCanonical(scope, in)
}
func scanCharacterMediaReceipt(row rowScanner) (CharacterMethodMediaReceiptV1, error) {
	var out CharacterMethodMediaReceiptV1
	var raw []byte
	var canonical, hash, state, invocation, message string
	if e := row.Scan(&canonical, &hash, &state, &invocation, &message, &raw); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "character-method-media-receipt" || out.CanonicalRequest != canonical || out.RequestHash != hash || out.State != state || out.InvocationID != invocation || out.MessageID != message || out.Request == nil || out.RecordedAt == nil || out.Request.Request.Action.InvocationID != invocation || out.Request.Request.Action.MessageID != message {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原候选准入记录不完整")
	}
	c, h := characterMediaCanonical(invocationScope(out.Scope), *out.Request)
	if c != canonical || h != hash {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原候选完整输入无法核对")
	}
	if state == "applied" {
		if out.Preview == nil || out.Code != "CHARACTER_METHOD_MEDIA_ACCEPTED" || !reflect.DeepEqual(out.Preview.Selection.Request, out.Request.Request) || out.Preview.Digest != out.Request.ExpectedPreviewDigest {
			return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原候选准入证明不一致")
		}
		p := *out.Preview
		p.Digest = ""
		if imageHash(marshal(p)) != out.Preview.Digest {
			return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原候选预览摘要不一致")
		}
	} else if state != "rejected" || out.Preview != nil {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原候选状态无法核对")
	}
	return out, nil
}

const characterMediaReceiptColumns = `canonical_request,request_hash,state,invocation_id,message_id,receipt`

func (r *Repository) CharacterMethodMediaReceipt(ctx context.Context, scope Scope, id, message string) (CharacterMethodMediaReceiptV1, error) {
	out := CharacterMethodMediaReceiptV1{SchemaVersion: 1, Kind: "character-method-media-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message, Code: "CHARACTER_METHOD_RECORD_UNAVAILABLE", Message: "未读到原操作记录；不能据此声称没有发生，请保留原身份核对"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id, false); e != nil {
		return out, runtimeDomainError(e)
	}
	saved, e := scanCharacterMediaReceipt(tx.QueryRow(ctx, `SELECT `+characterMediaReceiptColumns+` FROM character_method_actions WHERE message_id=$1 AND kind='media.create'`, message))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != out.Scope || saved.InvocationID != id {
		return out, pgx.ErrNoRows
	}
	return saved, nil
}
func characterMediaKnownRejection(cause error) *RuntimeError {
	var re *RuntimeError
	if errors.As(runtimeDomainError(cause), &re) && characterMethodDurableCode(re.Code) {
		return re
	}
	var ge *gateway.Error
	if errors.As(cause, &ge) && ge.Certainty == "not_dispatched" {
		return &RuntimeError{Code: ge.Code, Message: ge.Message}
	}
	return nil
}
func (s *Service) CreateCharacterMethodMedia(ctx context.Context, scope Scope, in CreateCharacterMethodMediaV1) (CharacterMethodMediaReceiptV1, error) {
	var out CharacterMethodMediaReceiptV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("CHARACTER_METHOD_MEDIA_INVALID", "请先核对原候选完整预览")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a := in.Request.Action
	if e = characterMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	record, e := data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, true)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	canonical, hash := characterMediaCanonical(scope, in)
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM character_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != "media.create" {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原消息身份已有其他领域动作")
		}
		old, err := scanCharacterMediaReceipt(tx.QueryRow(ctx, `SELECT `+characterMediaReceiptColumns+` FROM character_method_actions WHERE message_id=$1`, a.MessageID))
		if err != nil {
			return out, err
		}
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原操作必须保留完整输入")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	runID := domain.CharacterMethodDerivedID(a.MessageID, "run", "media")
	if e = rejectTextRunIDReuse(ctx, tx, runID); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, runID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原候选 Run 身份已有其他记录")
	}
	run, cause := s.characterMediaPreviewTx(ctx, tx, scope, in.Request)
	var preview CharacterMethodMediaPreviewV1
	if cause == nil {
		preview = characterMediaPreview(run)
		if preview.Digest != in.ExpectedPreviewDigest {
			cause = invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "原预览与当前身份、方向或参数不一致")
		}
	}
	if cause == nil {
		kind := "provider.image"
		if run.Modality == "text" {
			kind = "provider.identity"
		}
		cause = runtimeDomainError(data.ConsumeCharacterMethodBudgetTx(ctx, tx, &record, kind))
	}
	state, code, message := "applied", "CHARACTER_METHOD_MEDIA_ACCEPTED", "原候选已受理，等待原 Production 工作流执行"
	if cause != nil {
		re := characterMediaKnownRejection(cause)
		if re == nil {
			return out, cause
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	// Match the JSON receipt representation independently of process time.Local.
	at = at.UTC()
	out = CharacterMethodMediaReceiptV1{SchemaVersion: 1, Kind: "character-method-media-receipt", State: state, Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "applied" {
		out.Preview = &preview
	}
	op := domain.CharacterMethodDerivedID(a.MessageID, "operation", "media")
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,applied_at) VALUES($1,$2,$3,'media.create',$4,$5,$6,$7,$8,$9)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, state, op, marshal(out), at); e != nil {
		return CharacterMethodMediaReceiptV1{}, e
	}
	if state == "applied" {
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return CharacterMethodMediaReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO character_method_generations(item_id,generation,invocation_id,operation_id,action_id,run_id,source_digest,frozen) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.Request.ItemID, in.Request.Generation, a.InvocationID, op, a.MessageID, run.ID, a.SourceDigest, marshal(run.CharacterMethodMedia)); e != nil {
			return CharacterMethodMediaReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_items SET state='queued',reason='',revision=revision+1 WHERE id=$1 AND generation=$2`, in.Request.ItemID, in.Request.Generation); e != nil {
			return CharacterMethodMediaReceiptV1{}, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_media_admissions(run_id,message_id,invocation_id,state) VALUES($1,$2,$3,$4)`, runID, a.MessageID, a.InvocationID, state); e != nil {
		return CharacterMethodMediaReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return CharacterMethodMediaReceiptV1{}, e
	}
	return out, nil
}

func rejectCharacterMethodRunID(ctx context.Context, tx pgx.Tx, id string) error {
	if e := rejectProductVisualRunID(ctx, tx, id); e != nil {
		return e
	}
	var used bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_media_admissions WHERE run_id=$1)`, id).Scan(&used); e != nil {
		return e
	}
	if used {
		return invocationError("IDEMPOTENCY_CONFLICT", "原 Run 身份已有角色方法受理或拒绝记录，请核对原操作")
	}
	return nil
}
