package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type CharacterMethodIdentityReceiptV1 struct {
	SchemaVersion    int                                      `json:"schemaVersion"`
	Kind             string                                   `json:"kind"`
	State            string                                   `json:"state"`
	InvocationID     string                                   `json:"invocationId"`
	MessageID        string                                   `json:"messageId"`
	Request          *domain.CharacterMethodIdentityRequestV1 `json:"request,omitempty"`
	RequestHash      string                                   `json:"requestHash"`
	CommandID        string                                   `json:"commandId"`
	Revision         int64                                    `json:"revision"`
	DocumentID       string                                   `json:"documentId,omitempty"`
	VersionID        string                                   `json:"versionId,omitempty"`
	DocumentRevision int64                                    `json:"documentRevision,omitempty"`
	SourceDigest     string                                   `json:"sourceDigest,omitempty"`
	Result           *domain.Result                           `json:"result,omitempty"`
	Code             string                                   `json:"code,omitempty"`
	Message          string                                   `json:"message,omitempty"`
}

func characterIdentityCanonical(p Principal, project string, in domain.CharacterMethodIdentityRequestV1) (string, string) {
	b, _ := json.Marshal(struct {
		WorkspaceID, ProjectID, ActorID string
		Request                         domain.CharacterMethodIdentityRequestV1
	}{p.WorkspaceID, project, p.UserID, in})
	return string(b), Hash(string(b))
}
func characterIdentityCommand(p Principal, project string, r CharacterMethodRecordV1, in domain.CharacterMethodIdentityRequestV1) domain.Command {
	payload := domain.Row{"id": in.DocumentID}
	if in.Kind == "identity.save" {
		payload["entityId"] = r.Source.Character.ID
		payload["kind"] = "identity"
		payload["body"] = in.Body
	} else {
		payload["versionId"] = in.VersionID
		payload["reason"] = in.Reason
	}
	b, _ := json.Marshal(payload)
	revisions := map[string]int64{}
	if in.ExpectedDocumentRevision > 0 {
		revisions[in.DocumentID] = in.ExpectedDocumentRevision
	}
	kind := "entityDetails.save"
	if in.Kind == "identity.confirm" {
		kind = "entityDetails.confirm"
	}
	return domain.Command{SchemaVersion: 1, CommandID: domain.CharacterMethodDerivedID(in.Action.MessageID, "command", in.Kind), CorrelationID: in.Action.MessageID, Type: kind, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{r.Source.Character.ID}}, ExpectedRevisions: revisions, Payload: b}
}
func rejectReservedCharacterCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_actions WHERE command_id=$1)`, id).Scan(&used); e != nil {
		return e
	}
	if used {
		return domain.E("character_method_action_conflict", "此命令属于原角色方法动作，请从原动作入口核对")
	}
	return nil
}
func characterMethodActionProject(ctx context.Context, tx pgx.Tx, p Principal, project, branch string) error {
	var ws string
	if e := tx.QueryRow(ctx, `SELECT workspace_id::text FROM projects WHERE id=$1 FOR UPDATE`, project).Scan(&ws); e != nil {
		return e
	}
	if ws != p.WorkspaceID {
		return domain.E("not_found", "项目不在当前工作区")
	}
	if _, e := collaborationAccess(ctx, tx, p, project, true, false); e != nil {
		return e
	}
	_, e := branchRow(ctx, tx, project, branch)
	return e
}
func characterIdentityReady(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.CharacterMethodIdentityRequestV1) (CharacterMethodRecordV1, error) {
	a := in.Action
	record, e := CharacterMethodRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return record, e
	}
	if record.Revision != a.ExpectedRevision || record.SourceDigest != a.SourceDigest || record.Stage != "identity" || record.Source.Identity != nil {
		return record, domain.E("character_method_action_conflict", "身份阶段、原来源或版本已变化，不能覆盖原记录")
	}
	var control string
	var enabled, within bool
	e = tx.QueryRow(ctx, `SELECT p.control,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.workspace_id=$2 AND s.project_id=$3 AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id'),now()<i.created_at+make_interval(secs=>(i.input->'budget'->>'maxDurationSeconds')::integer) FROM character_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1`, a.InvocationID, p.WorkspaceID, project).Scan(&control, &enabled, &within)
	if e != nil {
		return record, e
	}
	if control != "" || !enabled || !within {
		return record, domain.E("character_method_action_conflict", "原计划已控制、安装已变化或时限已到，未写入身份")
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_actions WHERE invocation_id=$1 AND state='received' AND message_id<>$2)`, a.InvocationID, a.MessageID).Scan(&pending); e != nil {
		return record, e
	}
	if pending {
		return record, domain.E("character_method_action_pending", "还有原操作等待核对，请先按原身份读取结果")
	}
	current, e := ResolveCharacterMethodSourceTx(ctx, tx, p, project, record.SourceRequest)
	if e != nil {
		return record, e
	}
	if current.SourceDigest != record.SourceDigest {
		return record, domain.E("character_method_source_changed", "原角色来源有方法外修改，未换入新来源")
	}
	if in.Kind == "identity.save" && in.Body.SourceTakeID != "" {
		take := ""
		if record.Source.Reference != nil && record.Source.Reference.Image.EntityID == record.Source.Character.ID {
			take = record.Source.Reference.Image.TakeID
		}
		if in.Body.SourceTakeID != take {
			return record, domain.E("character_method_source_changed", "身份保存只能使用原明确选定且属于此角色的图像来源")
		}
	}
	var rev int64
	var entity, kind, draft string
	e = tx.QueryRow(ctx, `SELECT revision,entity_id::text,kind,COALESCE(draft_version_id::text,'') FROM entity_detail_documents WHERE id=$1 AND project_id=$2 AND branch_id=$3`, in.DocumentID, project, a.BranchID).Scan(&rev, &entity, &kind, &draft)
	if errors.Is(e, pgx.ErrNoRows) {
		if in.Kind != "identity.save" || in.ExpectedDocumentRevision != 0 {
			return record, domain.E("character_method_source_changed", "原身份文档不可读取")
		}
	} else if e != nil {
		return record, e
	} else if entity != record.Source.Character.ID || kind != "identity" || rev != in.ExpectedDocumentRevision {
		return record, domain.E("character_method_source_changed", "原身份文档或其版本已经变化")
	}
	if in.Kind == "identity.confirm" {
		var saved bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_actions WHERE invocation_id=$1 AND kind='identity.save' AND state='applied' AND receipt->>'documentId'=$2 AND receipt->>'versionId'=$3)`, a.InvocationID, in.DocumentID, in.VersionID).Scan(&saved)
		if e != nil {
			return record, e
		}
		if !saved || draft != in.VersionID {
			return record, domain.E("character_method_action_conflict", "必须单独确认本方法保存过的当前身份版本")
		}
	}
	return record, nil
}
func readCharacterIdentityReceipt(ctx context.Context, q querier, id, message string) (CharacterMethodIdentityReceiptV1, error) {
	v := CharacterMethodIdentityReceiptV1{SchemaVersion: 1, Kind: "character-method-identity-receipt", State: "not_found", InvocationID: id, MessageID: message, Code: "CHARACTER_METHOD_RECORD_UNAVAILABLE", Message: "未读到原操作记录；不能据此声称没有发生，请保留原身份核对"}
	var raw []byte
	var canonical, hash, state, command string
	e := q.QueryRow(ctx, `SELECT receipt,canonical_request,request_hash,state,command_id::text FROM character_method_actions WHERE invocation_id=$1 AND message_id=$2 AND kind IN('identity.save','identity.confirm')`, id, message).Scan(&raw, &canonical, &hash, &state, &command)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, nil
	}
	if e != nil {
		return v, e
	}
	v = CharacterMethodIdentityReceiptV1{}
	if e = json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	if v.SchemaVersion != 1 || v.Kind != "character-method-identity-receipt" || v.InvocationID != id || v.MessageID != message || v.State != state || v.CommandID != command || v.RequestHash != hash || Hash(canonical) != hash || v.Request == nil || v.Request.Action.InvocationID != id || v.Request.Action.MessageID != message {
		return CharacterMethodIdentityReceiptV1{}, domain.E("character_method_unverifiable", "原身份操作收据无法完整核对")
	}
	var original struct {
		WorkspaceID, ProjectID, ActorID string
		Request                         domain.CharacterMethodIdentityRequestV1
	}
	if e = json.Unmarshal([]byte(canonical), &original); e != nil || !reflect.DeepEqual(original.Request, *v.Request) {
		return CharacterMethodIdentityReceiptV1{}, domain.E("character_method_unverifiable", "原身份操作内容与固定收据不一致")
	}
	return v, nil
}
func (s *Store) CharacterMethodIdentityReceipt(ctx context.Context, p Principal, project, branch, id, message string) (CharacterMethodIdentityReceiptV1, error) {
	var out CharacterMethodIdentityReceiptV1
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, domain.E("invalid_argument", "原操作身份无效")
	}
	if e := characterMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	out, e := readCharacterIdentityReceipt(ctx, s.Pool, id, message)
	if e != nil {
		return out, e
	}
	if e = characterMethodSourceAccess(ctx, s.Pool, p, project, branch); e != nil {
		return CharacterMethodIdentityReceiptV1{}, e
	}
	return out, nil
}
func (s *Store) ReserveCharacterMethodIdentity(ctx context.Context, p Principal, project string, in domain.CharacterMethodIdentityRequestV1) (CharacterMethodIdentityReceiptV1, error) {
	var out CharacterMethodIdentityReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	a := in.Action
	canonical, hash := characterIdentityCanonical(p, project, in)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = characterMethodActionProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = characterMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	old, e := readCharacterIdentityReceipt(ctx, tx, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		if old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "同一角色操作身份必须保留原完整内容")
		}
		return old, nil
	}
	record, e := characterIdentityReady(ctx, tx, p, project, in)
	if e != nil {
		return out, e
	}
	if _, e = domain.ReserveCharacterMethodBudgetV1(record.Input, record.UsedBudget, in.Kind); e != nil {
		return out, e
	}
	c := characterIdentityCommand(p, project, record, in)
	out = CharacterMethodIdentityReceiptV1{SchemaVersion: 1, Kind: "character-method-identity-receipt", State: "received", InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, RequestHash: hash, CommandID: c.CommandID, Revision: record.Revision, DocumentID: in.DocumentID, SourceDigest: record.SourceDigest}
	cb, _ := json.Marshal(c)
	rb, _ := json.Marshal(out)
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id,command,receipt) VALUES($1,$2,$3,$4,$5,$6,'received',$7,$8,$9,$10)`, a.MessageID, a.InvocationID, p.UserID, in.Kind, canonical, hash, domain.CharacterMethodDerivedID(a.MessageID, "operation", in.Kind), c.CommandID, cb, rb); e != nil {
		return CharacterMethodIdentityReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return CharacterMethodIdentityReceiptV1{}, e
	}
	return out, nil
}

type characterMethodIdentityBridge struct {
	request domain.CharacterMethodIdentityRequestV1
	record  CharacterMethodRecordV1
}

func (b *characterMethodIdentityBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, actor, project, branch, ws string
	e := tx.QueryRow(ctx, `SELECT a.invocation_id,p.actor_id,p.project_id,p.branch_id,p.workspace_id FROM character_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.command_id=$1 AND a.message_id=$2`, c.CommandID, b.request.Action.MessageID).Scan(&id, &actor, &project, &branch, &ws)
	if e != nil {
		return e
	}
	if id != b.request.Action.InvocationID || actor != p.UserID || project != c.ProjectID || branch != c.BranchID || ws != p.WorkspaceID {
		return domain.E("forbidden", "原身份命令不属于本次方法")
	}
	return characterMethodParentLock(ctx, tx, id)
}
func (b *characterMethodIdentityBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	receipt, e := readCharacterIdentityReceipt(ctx, tx, b.request.Action.InvocationID, b.request.Action.MessageID)
	if e != nil {
		return e
	}
	_, hash := characterIdentityCanonical(p, c.ProjectID, b.request)
	if receipt.State != "received" || receipt.RequestHash != hash {
		return domain.E("character_method_action_conflict", "原身份操作内容或状态不一致")
	}
	b.record, e = characterIdentityReady(ctx, tx, p, c.ProjectID, b.request)
	if e != nil {
		return e
	}
	expected := characterIdentityCommand(p, c.ProjectID, b.record, b.request)
	semantic := c
	semantic.EditLeases = nil
	if !sameTextRevisionJSON(marshalJSON(expected), marshalJSON(semantic)) {
		return domain.E("character_method_action_conflict", "原领域命令与核对内容不一致")
	}
	return ConsumeCharacterMethodBudgetTx(ctx, tx, &b.record, b.request.Kind)
}
func (b *characterMethodIdentityBridge) prepare(x *commandTx) {}
func (b *characterMethodIdentityBridge) verifyChanges(x *commandTx) error {
	for _, v := range x.changes {
		switch v.ResourceType {
		case "entityDetailDocument":
			if v.ResourceID != b.request.DocumentID {
				return domain.E("character_method_action_conflict", "身份动作改变了另一份文档")
			}
		case "entityDetailVersion", "entityDetailDecision":
			if v.Before != nil || domain.String(v.After, "document_id") != b.request.DocumentID || domain.String(v.After, "entity_id") != b.record.Source.Character.ID {
				return domain.E("character_method_action_conflict", "身份动作改变了原范围外版本")
			}
		default:
			return domain.E("character_method_action_conflict", "身份动作包含未授权领域修改")
		}
	}
	return nil
}
func (b *characterMethodIdentityBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.request.Action
	var docRevision int64
	var version string
	if e := tx.QueryRow(ctx, `SELECT revision,draft_version_id::text FROM entity_detail_documents WHERE id=$1 AND entity_id=$2 AND project_id=$3 AND branch_id=$4`, b.request.DocumentID, b.record.Source.Character.ID, c.ProjectID, c.BranchID).Scan(&docRevision, &version); e != nil {
		return e
	}
	request := b.record.SourceRequest
	if b.request.Kind == "identity.confirm" {
		request.IdentityVersionID = version
	}
	source, e := ResolveCharacterMethodSourceTx(ctx, tx, p, c.ProjectID, request)
	if e != nil {
		return e
	}
	stage := "identity"
	if b.request.Kind == "identity.confirm" {
		if !source.IdentityConfirmed || version != b.request.VersionID {
			return domain.E("character_method_unverifiable", "实际确认身份与原版本不一致")
		}
		stage = "direction"
	}
	raw, _ := json.Marshal(source.Source)
	req, _ := json.Marshal(request)
	if _, e = tx.Exec(ctx, `UPDATE character_method_invocations SET source=$2,source_digest=$3,source_request=$4,stage=$5 WHERE invocation_id=$1`, a.InvocationID, raw, source.SourceDigest, req, stage); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_source_lineage(id,invocation_id,ordinal,source,source_digest,source_request,command_id,action_id) SELECT $1,$2,COALESCE(MAX(ordinal),0)+1,$3,$4,$5,$6,$7 FROM character_method_source_lineage WHERE invocation_id=$2`, domain.CharacterMethodDerivedID(a.MessageID, "source", b.request.Kind), a.InvocationID, raw, source.SourceDigest, req, c.CommandID, a.MessageID); e != nil {
		return e
	}
	if stage == "direction" {
		if _, e = tx.Exec(ctx, `UPDATE character_method_items SET state='waiting_input',revision=revision+1 WHERE invocation_id=$1 AND kind='direction' AND state='blocked'`, a.InvocationID); e != nil {
			return e
		}
	}
	_, hash := characterIdentityCanonical(p, c.ProjectID, b.request)
	receipt := CharacterMethodIdentityReceiptV1{SchemaVersion: 1, Kind: "character-method-identity-receipt", State: "applied", InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &b.request, RequestHash: hash, CommandID: c.CommandID, Revision: b.record.Revision, DocumentID: b.request.DocumentID, VersionID: version, DocumentRevision: docRevision, SourceDigest: source.SourceDigest, Result: &result}
	rb, _ := json.Marshal(receipt)
	_, e = tx.Exec(ctx, `UPDATE character_method_actions SET state='applied',receipt=$2,applied_at=now() WHERE message_id=$1 AND state='received'`, a.MessageID, rb)
	return e
}
func (s *Store) ExecuteCharacterMethodIdentity(ctx context.Context, p Principal, project string, in domain.CharacterMethodIdentityRequestV1, leases []domain.EditLeaseProof) (CharacterMethodIdentityReceiptV1, error) {
	receipt, e := s.ReserveCharacterMethodIdentity(ctx, p, project, in)
	if e != nil {
		return receipt, e
	}
	if receipt.State != "received" {
		return receipt, nil
	}
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT command FROM character_method_actions WHERE invocation_id=$1 AND message_id=$2 AND command_id=$3`, in.Action.InvocationID, in.Action.MessageID, receipt.CommandID).Scan(&raw); e != nil {
		return receipt, e
	}
	var c domain.Command
	if e = json.Unmarshal(raw, &c); e != nil {
		return receipt, e
	}
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &characterMethodIdentityBridge{request: in}); e != nil {
		if settled, settleError := s.rejectCharacterMethodIdentity(ctx, p, project, in, e); settleError == nil && settled.State != "" {
			return settled, e
		}
		return receipt, e
	}
	return s.CharacterMethodIdentityReceipt(ctx, p, project, in.Action.BranchID, in.Action.InvocationID, in.Action.MessageID)
}

// Only a known domain rejection can settle a received action. Transport, DB,
// cancellation and renewable lease failures remain unresolved under the same
// message ID; recovery reads that original ID before another write.
func (s *Store) rejectCharacterMethodIdentity(ctx context.Context, p Principal, project string, in domain.CharacterMethodIdentityRequestV1, cause error) (CharacterMethodIdentityReceiptV1, error) {
	var out CharacterMethodIdentityReceiptV1
	var de *domain.Error
	if !errors.As(cause, &de) {
		return out, nil
	}
	switch de.Code {
	case "invalid_argument", "source_unconfirmed", "source_changed", "no_change", "constraint_violation", "revision_conflict", "character_method_source_changed", "character_method_action_conflict", "character_method_budget_exceeded":
	default:
		return out, nil
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a := in.Action
	if e = characterMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = characterMethodActionProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = characterMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	out, e = readCharacterIdentityReceipt(ctx, tx, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	_, hash := characterIdentityCanonical(p, project, in)
	if out.State != "received" || out.RequestHash != hash {
		return out, nil
	}
	var committed bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, out.CommandID).Scan(&committed); e != nil {
		return CharacterMethodIdentityReceiptV1{}, e
	}
	if committed {
		return CharacterMethodIdentityReceiptV1{}, domain.E("character_method_unverifiable", "原命令已有记录而收据未闭合，请保留原身份核对")
	}
	out.State = "rejected"
	out.Code = de.Code
	out.Message = de.Message
	raw, _ := json.Marshal(out)
	if _, e = tx.Exec(ctx, `UPDATE character_method_actions SET state='rejected',receipt=$2,applied_at=now() WHERE message_id=$1 AND state='received'`, a.MessageID, raw); e != nil {
		return CharacterMethodIdentityReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return CharacterMethodIdentityReceiptV1{}, e
	}
	return out, nil
}
