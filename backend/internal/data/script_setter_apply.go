package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ScriptSetterBriefRef struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}
type ScriptSetterApplyRequest struct {
	CommandID      string               `json:"commandId"`
	ProjectID      string               `json:"projectId"`
	BranchID       string               `json:"branchId"`
	ScriptEntityID string               `json:"scriptEntityId"`
	RunID          string               `json:"runId"`
	BriefRef       ScriptSetterBriefRef `json:"briefRef"`
}
type ScriptSetterApplication struct {
	CommandID      string               `json:"commandId"`
	ProjectID      string               `json:"projectId"`
	BranchID       string               `json:"branchId"`
	ScriptEntityID string               `json:"scriptEntityId"`
	ActorID        string               `json:"actorId"`
	RunID          string               `json:"runId"`
	BriefRef       ScriptSetterBriefRef `json:"briefRef"`
	Result         domain.Result        `json:"result"`
}
type scriptSetterApplyReservation struct {
	Request     ScriptSetterApplyRequest `json:"request"`
	RequestHash string                   `json:"requestHash"`
	Command     domain.Command           `json:"command"`
	Application *ScriptSetterApplication `json:"application,omitempty"`
}
type scriptSetterApplySource struct {
	Kind       string          `json:"kind"`
	ID         string          `json:"id"`
	Revision   int64           `json:"revision"`
	Title      string          `json:"title"`
	Content    string          `json:"content"`
	Properties json.RawMessage `json:"properties"`
}
type scriptSetterApplyRun struct {
	Scope struct {
		WorkspaceID string   `json:"workspaceId"`
		ProjectID   string   `json:"projectId"`
		BranchID    string   `json:"branchId"`
		ActorID     string   `json:"actorId"`
		ObjectIDs   []string `json:"objectIds"`
	} `json:"scope"`
	Modality     string `json:"modality"`
	Mode         string `json:"mode"`
	ScriptSetter *struct {
		SchemaVersion int                       `json:"schemaVersion"`
		BriefRef      ScriptSetterBriefRef      `json:"briefRef"`
		Brief         json.RawMessage           `json:"brief"`
		Sources       []scriptSetterApplySource `json:"sources"`
	} `json:"scriptSetter"`
}

func setterApplyError(code, message string) error { return domain.E("script_setter_"+code, message) }
func setterApplyJSONEqual(a, b []byte) bool {
	decode := func(raw []byte) any {
		var out any
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if d.Decode(&out) != nil {
			return nil
		}
		return out
	}
	return reflect.DeepEqual(decode(a), decode(b))
}
func setterApplyRequestHash(p Principal, in ScriptSetterApplyRequest) string {
	return Hash(string(marshalJSON(struct {
		Actor, Workspace string
		Request          ScriptSetterApplyRequest
	}{p.UserID, p.WorkspaceID, in})))
}
func setterApplyReadTx(ctx context.Context, tx pgx.Tx, p Principal, in ScriptSetterApplyRequest) (scriptSetterApplyReservation, error) {
	var raw []byte
	var out scriptSetterApplyReservation
	e := tx.QueryRow(ctx, `SELECT body FROM script_setter_records WHERE command_id=$1 AND kind='apply' AND workspace_id=$2 AND actor_id=$3 AND project_id=$4 AND branch_id=$5 AND script_entity_id=$6`, in.CommandID, p.WorkspaceID, p.UserID, in.ProjectID, in.BranchID, in.ScriptEntityID).Scan(&raw)
	if e != nil {
		return out, e
	}
	e = json.Unmarshal(raw, &out)
	return out, e
}
func (s *Store) ReadScriptSetterApplication(ctx context.Context, p Principal, in ScriptSetterApplyRequest) (ScriptSetterApplication, error) {
	for _, id := range []string{in.CommandID, in.ProjectID, in.BranchID, in.ScriptEntityID} {
		if !domain.ValidProjectRecipeID(id) {
			return ScriptSetterApplication{}, setterApplyError("invalid", "回读须使用原规范UUID身份")
		}
	}
	if e := s.CheckProject(ctx, p, in.ProjectID); e != nil {
		return ScriptSetterApplication{}, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return ScriptSetterApplication{}, e
	}
	defer tx.Rollback(ctx)
	old, e := setterApplyReadTx(ctx, tx, p, in)
	if e != nil {
		return ScriptSetterApplication{}, e
	}
	if old.Application == nil {
		return ScriptSetterApplication{}, setterApplyError("pending", "原写回结果待核对，请保留原commandId查询")
	}
	out := *old.Application
	out.Result.Replayed = true
	return out, tx.Commit(ctx)
}
func setterApplyParent(ctx context.Context, tx pgx.Tx, p Principal, in ScriptSetterApplyRequest) error {
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT data FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4 FOR SHARE`, in.RunID, p.WorkspaceID, in.ProjectID, p.UserID).Scan(&raw); e != nil {
		return e
	}
	var run scriptSetterApplyRun
	if json.Unmarshal(raw, &run) != nil || run.ScriptSetter == nil || run.ScriptSetter.SchemaVersion != 2 || run.Scope.WorkspaceID != p.WorkspaceID || run.Scope.ActorID != p.UserID || run.Scope.ProjectID != in.ProjectID || run.Scope.BranchID != in.BranchID || len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != in.ScriptEntityID || run.ScriptSetter.BriefRef != in.BriefRef || run.Modality != "text" || run.Mode != "delegate" {
		return setterApplyError("scope_conflict", "原文字运行与作者、剧本、分支或设定不一致")
	}
	return nil
}
func setterApplyCompileTx(ctx context.Context, tx pgx.Tx, p Principal, in ScriptSetterApplyRequest) (domain.Command, error) {
	var command domain.Command
	var raw, result, attemptResult []byte
	var state, control string
	if e := tx.QueryRow(ctx, `SELECT data,state,COALESCE(control,''),result FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4`, in.RunID, p.WorkspaceID, in.ProjectID, p.UserID).Scan(&raw, &state, &control, &result); e != nil {
		return command, e
	}
	if state != "succeeded" || control != "" {
		return command, setterApplyError("result_required", "需要原文字Run已明确成功且未被停止的结果")
	}
	var run scriptSetterApplyRun
	if json.Unmarshal(raw, &run) != nil || run.ScriptSetter == nil {
		return command, setterApplyError("source_conflict", "原设定绑定无法读取")
	}
	var compiler string
	var request []byte
	if e := tx.QueryRow(ctx, `SELECT result,render->>'compiler',request FROM runtime_attempts WHERE run_id=$1 AND step=1 AND status='succeeded'`, in.RunID).Scan(&attemptResult, &compiler, &request); e != nil {
		return command, setterApplyError("result_required", "原供应商Attempt没有明确成功回执")
	}
	var frozenBrief struct {
		CompilerVersion string `json:"compilerVersion"`
	}
	if json.Unmarshal(run.ScriptSetter.Brief, &frozenBrief) != nil || compiler != frozenBrief.CompilerVersion || compiler != "script-setter-compiler-v2.1" {
		return command, setterApplyError("source_conflict", "原Attempt编译合同无法核对")
	}
	var out, actual struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(result, &out) != nil || json.Unmarshal(attemptResult, &actual) != nil || out.Text == "" || out.Text != actual.Text {
		return command, setterApplyError("result_required", "原Run与原成功Attempt的输出不一致")
	}
	var reply struct {
		Reply    string   `json:"reply"`
		Document *string  `json:"document"`
		Issues   []string `json:"issues"`
	}
	var fields map[string]json.RawMessage
	if len(out.Text) > 128000 || json.Unmarshal([]byte(out.Text), &fields) != nil || len(fields) != 3 {
		return command, setterApplyError("result_required", "原回复未符合严格三字段文字合同")
	}
	for _, field := range []string{"reply", "document", "issues"} {
		if len(fields[field]) == 0 || bytes.Equal(bytes.TrimSpace(fields[field]), []byte("null")) {
			return command, setterApplyError("result_required", "原回复缺少必要字段或仍有未解条件")
		}
	}
	decoder := json.NewDecoder(strings.NewReader(out.Text))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&reply) != nil || decoder.Decode(&struct{}{}) != io.EOF || strings.TrimSpace(reply.Reply) == "" || utf8.RuneCountInString(reply.Reply) > 4000 || reply.Document == nil || strings.TrimSpace(*reply.Document) == "" || len(reply.Issues) != 0 || !utf8.ValidString(*reply.Document) || utf8.RuneCountInString(*reply.Document) > 24000 || strings.ContainsRune(*reply.Document, 0) {
		return command, setterApplyError("result_required", "原回复未形成无未解问题的完整文字提案")
	}
	var currentBrief []byte
	if e := tx.QueryRow(ctx, `SELECT body FROM script_setter_records WHERE resource_id=$1 AND kind='brief' AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND script_entity_id=$5 ORDER BY revision DESC LIMIT 1`, in.BriefRef.ID, p.WorkspaceID, in.ProjectID, in.BranchID, in.ScriptEntityID).Scan(&currentBrief); e != nil {
		return command, e
	}
	if !setterApplyJSONEqual(currentBrief, run.ScriptSetter.Brief) {
		return command, setterApplyError("brief_conflict", "设定已有新修订，原结果保留但未覆盖当前稿")
	}
	var structured bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM script_documents WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND entity_id=$4)`, p.WorkspaceID, in.ProjectID, in.BranchID, in.ScriptEntityID).Scan(&structured); e != nil {
		return command, e
	}
	if structured {
		return command, setterApplyError("structured_script_required", "结构化原稿仍须走原专业修订、完整复验和人工采用入口")
	}
	sources := append([]scriptSetterApplySource{}, run.ScriptSetter.Sources...)
	sort.Slice(sources, func(i, j int) bool { return sources[i].ID < sources[j].ID })
	expected := map[string]int64{}
	targetContent := ""
	targetCount := 0
	for _, source := range sources {
		var now scriptSetterApplySource
		var typ string
		e := tx.QueryRow(ctx, `SELECT id::text,revision,title,type,content,properties FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, source.ID, p.WorkspaceID, in.ProjectID, in.BranchID).Scan(&now.ID, &now.Revision, &now.Title, &typ, &now.Content, &now.Properties)
		if e != nil {
			return command, setterApplyError("source_conflict", "原稿或绑定人物已不存在")
		}
		now.Kind = source.Kind
		if source.ID == in.ScriptEntityID {
			targetCount++
			if typ != "text" || source.Kind != "script" {
				return command, setterApplyError("scope_conflict", "本写回仅适用于原普通text故事卡")
			}
			targetContent = now.Content
			var envelope struct {
				Format string  `json:"format"`
				Text   *string `json:"text"`
			}
			if json.Unmarshal([]byte(now.Content), &envelope) == nil && envelope.Format == "orafo-script-v1" {
				if envelope.Text == nil {
					return command, setterApplyError("source_conflict", "原稿文字封装无效")
				}
				now.Content = *envelope.Text
			}
		} else if typ != "character" || source.Kind != "character" {
			return command, setterApplyError("scope_conflict", "原绑定人物类型不一致")
		}
		if now.ID != source.ID || now.Revision != source.Revision || now.Title != source.Title || now.Content != source.Content || !setterApplyJSONEqual(now.Properties, source.Properties) {
			return command, setterApplyError("source_conflict", "原稿或人物在生成后已变化，原回复仍保留")
		}
		expected[source.ID] = source.Revision
	}
	if targetCount != 1 {
		return command, setterApplyError("source_conflict", "原冻结来源没有唯一目标剧本")
	}
	next := *reply.Document
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(targetContent), &envelope) == nil {
		var format string
		if json.Unmarshal(envelope["format"], &format) == nil && format == "orafo-script-v1" {
			envelope["text"] = marshalJSON(next)
			next = string(marshalJSON(envelope))
		}
	}
	command = domain.Command{SchemaVersion: 1, CommandID: in.CommandID, CorrelationID: in.RunID, WorkspaceID: p.WorkspaceID, ProjectID: in.ProjectID, BranchID: in.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "entity.update", Scope: domain.Scope{EntityIDs: []string{in.ScriptEntityID}}, ExpectedRevisions: expected, Payload: marshalJSON(domain.Row{"id": in.ScriptEntityID, "content": next})}
	return command, nil
}
func (s *Store) ApplyScriptSetterCandidate(ctx context.Context, p Principal, in ScriptSetterApplyRequest) (ScriptSetterApplication, error) {
	var zero ScriptSetterApplication
	for _, id := range []string{in.CommandID, in.ProjectID, in.BranchID, in.ScriptEntityID, in.RunID, in.BriefRef.ID} {
		if !domain.ValidProjectRecipeID(id) {
			return zero, setterApplyError("invalid", "写回须保留原UUID身份")
		}
	}
	if in.BriefRef.Revision < 1 || !domain.ValidSHA256(in.BriefRef.Digest) {
		return zero, setterApplyError("invalid", "原设定修订或摘要无效")
	}
	if p.TokenScope == "read" || !editRole(p.Role) {
		return zero, domain.E("forbidden", "当前身份无文字写回权限")
	}
	if e := s.CheckProject(ctx, p, in.ProjectID); e != nil {
		return zero, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	old, e := setterApplyReadTx(ctx, tx, p, in)
	if e == nil {
		if old.RequestHash != setterApplyRequestHash(p, in) {
			return zero, setterApplyError("idempotency_conflict", "原写回命令不能换任务或设定")
		}
		if old.Application != nil {
			out := *old.Application
			out.Result.Replayed = true
			return out, tx.Commit(ctx)
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return zero, e
	}
	if e = setterApplyParent(ctx, tx, p, in); e != nil {
		return zero, e
	}
	command, e := setterApplyCompileTx(ctx, tx, p, in)
	if e != nil {
		_ = tx.Rollback(ctx)
		if recovered, ok := s.setterApplyRecover(ctx, p, in); ok {
			return recovered, nil
		}
		return zero, e
	}
	reservation := scriptSetterApplyReservation{Request: in, RequestHash: setterApplyRequestHash(p, in), Command: command}
	if e = tx.Commit(ctx); e != nil {
		return zero, e
	}
	result, e := s.execute(ctx, p, command, &scriptSetterApplyBridge{reservation: reservation})
	if e != nil {
		if recovered, ok := s.setterApplyRecover(ctx, p, in); ok {
			return recovered, nil
		}
		return zero, e
	}
	return ScriptSetterApplication{CommandID: in.CommandID, ProjectID: in.ProjectID, BranchID: in.BranchID, ScriptEntityID: in.ScriptEntityID, ActorID: p.UserID, RunID: in.RunID, BriefRef: in.BriefRef, Result: result}, nil
}
func (s *Store) setterApplyRecover(ctx context.Context, p Principal, in ScriptSetterApplyRequest) (ScriptSetterApplication, bool) {
	out, e := s.ReadScriptSetterApplication(ctx, p, in)
	if e != nil || out.RunID != in.RunID || out.BriefRef != in.BriefRef || out.CommandID != in.CommandID || out.ProjectID != in.ProjectID || out.BranchID != in.BranchID || out.ScriptEntityID != in.ScriptEntityID {
		return ScriptSetterApplication{}, false
	}
	return out, true
}

type scriptSetterApplyBridge struct{ reservation scriptSetterApplyReservation }

func (b *scriptSetterApplyBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	return setterApplyParent(ctx, tx, p, b.reservation.Request)
}
func (b *scriptSetterApplyBridge) guardReplay(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	in := b.reservation.Request
	old, e := setterApplyReadTx(ctx, tx, p, in)
	if e == nil {
		if old.RequestHash != b.reservation.RequestHash || !setterApplyJSONEqual(marshalJSON(old.Command), marshalJSON(c)) {
			return setterApplyError("idempotency_conflict", "原写回保留记录不一致")
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	var used bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1) OR EXISTS(SELECT 1 FROM script_setter_records WHERE command_id=$1)`, in.CommandID).Scan(&used); e != nil {
		return e
	}
	if used {
		return setterApplyError("idempotency_conflict", "原commandId已被其他操作使用")
	}
	return nil
}
func (b *scriptSetterApplyBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, _ domain.Row) error {
	var status string
	if e := tx.QueryRow(ctx, `SELECT status FROM projects WHERE id=$1`, c.ProjectID).Scan(&status); e != nil {
		return e
	}
	if status != "active" {
		return setterApplyError("source_conflict", "项目已不处于可写状态")
	}
	expected, e := setterApplyCompileTx(ctx, tx, p, b.reservation.Request)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(expected, c) {
		return setterApplyError("source_conflict", "写回前原运行、设定或正文发生变化")
	}
	in := b.reservation.Request
	// Application versions belong to each original command, unlike the shared
	// formal-brief head. A later Run for the same script starts its own receipt.
	_, e = tx.Exec(ctx, `INSERT INTO script_setter_records(resource_id,revision,kind,workspace_id,project_id,branch_id,script_entity_id,owner_key,actor_id,command_id,request_digest,body,namespace) VALUES($1,1,'apply',$2,$3,$4,$5,$6,$6,$1,$7,$8,$9)`, in.CommandID, p.WorkspaceID, in.ProjectID, in.BranchID, in.ScriptEntityID, p.UserID, b.reservation.RequestHash, marshalJSON(b.reservation), in.CommandID)
	return e
}
func (*scriptSetterApplyBridge) prepare(*commandTx) {}
func (b *scriptSetterApplyBridge) verifyChanges(x *commandTx) error {
	for _, change := range x.changes {
		if change.ResourceType != "entity" || change.ResourceID != b.reservation.Request.ScriptEntityID {
			return setterApplyError("source_conflict", "普通设定器写回不能修改其他对象")
		}
	}
	return nil
}
func (b *scriptSetterApplyBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, _ domain.Command, _ []byte, result domain.Result) error {
	in := b.reservation.Request
	application := ScriptSetterApplication{CommandID: in.CommandID, ProjectID: in.ProjectID, BranchID: in.BranchID, ScriptEntityID: in.ScriptEntityID, ActorID: p.UserID, RunID: in.RunID, BriefRef: in.BriefRef, Result: result}
	saved := b.reservation
	saved.Application = &application
	_, e := tx.Exec(ctx, `UPDATE script_setter_records SET body=$2 WHERE command_id=$1 AND kind='apply'`, in.CommandID, marshalJSON(saved))
	return e
}
func rejectReservedSetterApplyCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM script_setter_records WHERE command_id=$1 AND kind='apply')`, id).Scan(&used)
	if e != nil {
		return e
	}
	if used {
		return setterApplyError("idempotency_conflict", "此commandId属于原设定器文字写回，请从原入口查询回执")
	}
	return nil
}
