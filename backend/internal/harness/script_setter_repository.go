package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type SetterScope struct {
	ProjectID      string `json:"projectId"`
	BranchID       string `json:"branchId"`
	ScriptEntityID string `json:"scriptEntityId"`
}
type SetterSaveRequest struct {
	SetterScope
	CommandID        string                    `json:"commandId"`
	ExpectedRevision int64                     `json:"expectedRevision"`
	PreviewDigest    string                    `json:"previewDigest,omitempty"`
	AuthorityID      string                    `json:"authorityId,omitempty"`
	DataEpoch        string                    `json:"dataEpoch,omitempty"`
	Selection        ScriptCreativeSelectionV2 `json:"selection"`
}
type SetterPreviewRequest struct {
	SetterScope
	Selection ScriptCreativeSelectionV2 `json:"selection"`
}
type ScriptCreativeBrief struct {
	SetterCompiled
	SetterScope
	ID          string    `json:"id"`
	Revision    int64     `json:"revision"`
	CommandID   string    `json:"commandId"`
	ActorID     string    `json:"actorId"`
	AuthorityID string    `json:"authorityId,omitempty"`
	DataEpoch   string    `json:"dataEpoch,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
type SetterSource struct {
	Kind       string          `json:"kind"`
	ID         string          `json:"id"`
	Revision   int64           `json:"revision"`
	Title      string          `json:"title"`
	Content    string          `json:"content"`
	Properties json.RawMessage `json:"properties"`
}

func setterScope(scope Scope, in SetterScope) (Scope, error) {
	for _, id := range []string{scope.WorkspaceID, scope.ActorID, in.ProjectID, in.BranchID, in.ScriptEntityID} {
		if !personalID(id) {
			return scope, setterError("scope", "需要规范原项目、分支和剧本UUID")
		}
	}
	if scope.ProjectID != in.ProjectID || scope.BranchID != in.BranchID {
		return scope, setterError("scope", "项目或分支不匹配")
	}
	scope.ObjectIDs = []string{in.ScriptEntityID}
	return scope, nil
}
func setterAuthority(ctx context.Context, tx pgx.Tx, scope Scope, write bool) error {
	if write {
		if e := projectAuthoringAuthority(ctx, tx, scope); e != nil {
			return e
		}
	} else {
		if e := productionAuthority(ctx, tx, scope, scope.ActorID, false); e != nil {
			return e
		}
	}
	if e := validateBranch(ctx, tx, scope, false); e != nil {
		return e
	}
	var typ string
	if e := tx.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, scope.ObjectIDs[0], scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&typ); e != nil {
		return e
	}
	if typ != "text" && typ != "script" {
		return setterError("scriptEntityId", "设定草稿和正式设定只属于文字剧本")
	}
	return nil
}
func setterCacheAuthority(ctx context.Context, tx pgx.Tx, authority, epoch string) error {
	if !personalID(authority) || epoch == "" {
		return setterError("authorityId", "请先核对草稿数据服务")
	}
	var a, e string
	if err := tx.QueryRow(ctx, `SELECT authority_id::text,data_epoch::text FROM cache_authority WHERE singleton FOR SHARE`).Scan(&a, &e); err != nil {
		return err
	}
	if a != authority || e != epoch {
		return &RuntimeError{"SCRIPT_SETTER_AUTHORITY_CONFLICT", "草稿数据服务或恢复代际已变，保留本机稿并重新核对"}
	}
	return nil
}
func setterSourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, sel ScriptCreativeSelectionV2, lock bool) ([]SetterSource, []SetterSourcePin, error) {
	refs := map[string]int64{scope.ObjectIDs[0]: 0}
	for _, c := range sel.Characters {
		if c.EntityRef != nil {
			if old, ok := refs[c.EntityRef.EntityID]; ok && old != c.EntityRef.Revision {
				return nil, nil, setterError("characters.entityRef", "同对象修订不一致")
			}
			refs[c.EntityRef.EntityID] = c.EntityRef.Revision
		}
	}
	ids := make([]string, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	sources := []SetterSource{}
	pins := []SetterSourcePin{}
	for _, id := range ids {
		var source SetterSource
		var typ string
		suffix := ""
		if lock {
			suffix = " FOR SHARE"
		}
		err := tx.QueryRow(ctx, `SELECT id::text,revision,title,type,content,properties FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`+suffix, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&source.ID, &source.Revision, &source.Title, &typ, &source.Content, &source.Properties)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, &RuntimeError{"SCRIPT_SETTER_SOURCE_CONFLICT", "原剧本或绑定人物已不存在"}
		}
		if err != nil {
			return nil, nil, err
		}
		if id == scope.ObjectIDs[0] {
			if typ != "script" && typ != "text" {
				return nil, nil, setterError("scriptEntityId", "设定只能挂靠真实剧本")
			}
			if typ == "text" {
				var props struct {
					Tags []string `json:"tags"`
				}
				_ = json.Unmarshal(source.Properties, &props)
				story := false
				for _, tag := range props.Tags {
					if tag == "orafo:story" {
						story = true
					}
				}
				if !story && strings.HasPrefix(source.Title, "draft-") && strings.HasSuffix(source.Title, ".md") {
					return nil, nil, setterError("scriptEntityId", "图文编辑器草稿不能作为故事脚本")
				}
				var preferred string
				err = tx.QueryRow(ctx, `SELECT e.id::text FROM creative_entities e WHERE e.workspace_id::text=$1 AND e.project_id::text=$2 AND e.branch_id::text=$3 AND (e.type='script' OR e.type='text' AND e.properties->'tags' ? 'orafo:story') ORDER BY CASE WHEN e.type='script' THEN 0 ELSE 1 END,e.created_at,e.id LIMIT 1`, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&preferred)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, nil, err
				}
				if err == nil && preferred != id {
					return nil, nil, setterError("scriptEntityId", "请使用本分支的主故事脚本")
				}
			}
			source.Kind = "script"
			// Old story cards store a JSON envelope alongside private transcripts.
			// Only its text enters this source; embedded other-node chats never do.
			var envelope struct {
				Format string  `json:"format"`
				Text   *string `json:"text"`
			}
			if json.Unmarshal([]byte(source.Content), &envelope) == nil && envelope.Format == "orafo-script-v1" {
				if envelope.Text == nil {
					return nil, nil, setterError("scriptEntityId", "原剧本正文封装无法读取")
				}
				source.Content = *envelope.Text
			}
			var documentID string
			var documentRevision int64
			var rawDocument []byte
			err = tx.QueryRow(ctx, `SELECT id::text,revision,document FROM script_documents WHERE entity_id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`+suffix, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&documentID, &documentRevision, &rawDocument)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, err
			}
			if err == nil {
				var doc domain.ScriptDocument
				if json.Unmarshal(rawDocument, &doc) != nil {
					return nil, nil, setterError("scriptDocument", "结构化原稿无法读取")
				}
				source.Content = domain.ScriptText(doc)
				source.Properties = marshal(map[string]any{"entityProperties": json.RawMessage(source.Properties), "scriptDocument": map[string]any{"id": documentID, "revision": documentRevision, "document": json.RawMessage(rawDocument)}})
			}
		} else {
			if typ != "character" || source.Revision != refs[id] {
				return nil, nil, &RuntimeError{"SCRIPT_SETTER_SOURCE_CONFLICT", "人物类型或修订已改变，请核对原绑定"}
			}
			source.Kind = "character"
		}
		sources = append(sources, source)
		pins = append(pins, SetterSourcePin{Kind: source.Kind, ID: id, Revision: source.Revision, Digest: setterDigest(source)})
	}
	return sources, pins, nil
}
func setterOwner(kind, actor string) string {
	if kind == "draft" {
		return actor
	}
	return uuid.Nil.String()
}
func setterNamespace(kind, authority, epoch string) string {
	if kind == "draft" {
		return authority + ":" + epoch
	}
	return ""
}
func setterResourceID(scope Scope, kind string, namespace ...string) string {
	ns := ""
	if len(namespace) > 0 {
		ns = namespace[0]
	}
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("orafo:script-setter:v2:%s:%s:%s:%s:%s:%s:%s", scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ObjectIDs[0], kind, setterOwner(kind, scope.ActorID), ns))).String()
}
func setterReadTx(ctx context.Context, tx pgx.Tx, scope Scope, kind string, revision int64, namespace ...string) (*ScriptCreativeBrief, error) {
	var raw []byte
	query := `SELECT body FROM script_setter_records WHERE resource_id=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 AND script_entity_id::text=$5 AND kind=$6 AND owner_key::text=$7`
	args := []any{setterResourceID(scope, kind, namespace...), scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ObjectIDs[0], kind, setterOwner(kind, scope.ActorID)}
	if revision > 0 {
		query += " AND revision=$8"
		args = append(args, revision)
	}
	query += " ORDER BY revision DESC LIMIT 1"
	err := tx.QueryRow(ctx, query, args...).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out ScriptCreativeBrief
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (r *Repository) PreviewScriptSetter(ctx context.Context, scope Scope, in SetterPreviewRequest) (SetterCompiled, error) {
	var out SetterCompiled
	scope, err := setterScope(scope, in.SetterScope)
	if err != nil {
		return out, err
	}
	out, err = compileSetter(in.Selection)
	if err != nil {
		return out, err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = setterAuthority(ctx, tx, scope, true); err != nil {
		return out, err
	}
	_, out.SourcePins, err = setterSourcesTx(ctx, tx, scope, out.Selection, false)
	if err != nil {
		return out, err
	}
	out.Digest = setterCompiledDigest(out)
	return out, tx.Commit(ctx)
}
func (r *Repository) ReadScriptSetter(ctx context.Context, scope Scope, in SetterScope, kind, authority, epoch string) (*ScriptCreativeBrief, error) {
	scope, err := setterScope(scope, in)
	if err != nil {
		return nil, err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = setterAuthority(ctx, tx, scope, false); err != nil {
		return nil, err
	}
	if kind == "draft" {
		if err = setterCacheAuthority(ctx, tx, authority, epoch); err != nil {
			return nil, err
		}
	}
	out, err := setterReadTx(ctx, tx, scope, kind, 0, setterNamespace(kind, authority, epoch))
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) SaveScriptSetter(ctx context.Context, scope Scope, in SetterSaveRequest, kind string) (*ScriptCreativeBrief, error) {
	scope, err := setterScope(scope, in.SetterScope)
	if err != nil {
		return nil, err
	}
	if kind != "brief" && kind != "draft" {
		return nil, setterError("kind", "未知保存类型")
	}
	if !personalID(in.CommandID) || in.ExpectedRevision < 0 || in.ExpectedRevision >= 9007199254740991 {
		return nil, setterError("commandId", "需要原命令UUID和合法基线修订")
	}
	normalized, err := normalizeSetter(in.Selection, kind == "draft")
	if err != nil {
		return nil, err
	}
	in.Selection = normalized
	if kind == "brief" && len(in.PreviewDigest) != 64 {
		return nil, setterError("previewDigest", "请先核对服务端预览摘要")
	}
	if kind == "draft" && in.PreviewDigest != "" {
		return nil, setterError("previewDigest", "草稿不接受正式预览批准")
	}
	if kind == "brief" && (in.AuthorityID != "" || in.DataEpoch != "") {
		return nil, setterError("authorityId", "正式设定不接受草稿服务字段")
	}
	requestHash := setterDigest(struct {
		Scope   Scope
		Kind    string
		Request SetterSaveRequest
	}{Scope{WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: scope.ProjectID, BranchID: scope.BranchID}, kind, in})
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// Shared command namespace first, then project/authority and setter resource.
	// No setter write acquires a Runtime row, so Attempt's Run→project order has
	// no reverse edge. All entity pins are acquired in canonical UUID order.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "script-setter-command:"+in.CommandID); err != nil {
		return nil, err
	}
	if err = setterAuthority(ctx, tx, scope, true); err != nil {
		return nil, err
	}
	if kind == "draft" {
		if err = setterCacheAuthority(ctx, tx, in.AuthorityID, in.DataEpoch); err != nil {
			return nil, err
		}
	}
	var oldHash, oldKind, oldActor, oldWS, oldProject, oldBranch, oldScript string
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT request_digest,kind,actor_id::text,workspace_id::text,project_id::text,branch_id::text,script_entity_id::text,body FROM script_setter_records WHERE command_id=$1`, in.CommandID).Scan(&oldHash, &oldKind, &oldActor, &oldWS, &oldProject, &oldBranch, &oldScript, &raw)
	if err == nil {
		if oldHash != requestHash || oldKind != kind || oldActor != scope.ActorID || oldWS != scope.WorkspaceID || oldProject != scope.ProjectID || oldBranch != scope.BranchID || oldScript != scope.ObjectIDs[0] {
			return nil, &RuntimeError{"SCRIPT_SETTER_IDEMPOTENCY_CONFLICT", "原设定命令不能改范围或内容"}
		}
		var out ScriptCreativeBrief
		if err = json.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		return &out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	namespace := setterNamespace(kind, in.AuthorityID, in.DataEpoch)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "script-setter-resource:"+setterResourceID(scope, kind, namespace)); err != nil {
		return nil, err
	}
	current, err := setterReadTx(ctx, tx, scope, kind, 0, namespace)
	if err != nil {
		return nil, err
	}
	revision := int64(0)
	if current != nil {
		revision = current.Revision
	}
	if revision != in.ExpectedRevision {
		return nil, &RuntimeError{"SCRIPT_SETTER_REVISION_CONFLICT", "设定已在别处更新，保留两份输入后核对"}
	}
	compiled := SetterCompiled{Selection: normalized, CompilerVersion: ScriptSetterCompilerVersion, Digest: setterDigest(normalized), Constraints: []SetterConstraint{}, SourcePins: []SetterSourcePin{}}
	if kind == "brief" {
		compiled, err = compileSetter(normalized)
		if err != nil {
			return nil, err
		}
		_, compiled.SourcePins, err = setterSourcesTx(ctx, tx, scope, normalized, true)
		if err != nil {
			return nil, err
		}
		compiled.Digest = setterCompiledDigest(compiled)
		if compiled.Digest != in.PreviewDigest {
			return nil, &RuntimeError{"SCRIPT_SETTER_SOURCE_CONFLICT", "预览后原稿、人物或设定已变，请保留输入重新核对"}
		}
	}
	out := &ScriptCreativeBrief{SetterCompiled: compiled, SetterScope: in.SetterScope, ID: setterResourceID(scope, kind, namespace), Revision: revision + 1, CommandID: in.CommandID, ActorID: scope.ActorID, AuthorityID: in.AuthorityID, DataEpoch: in.DataEpoch, UpdatedAt: time.Now().UTC()}
	_, err = tx.Exec(ctx, `INSERT INTO script_setter_records(resource_id,revision,kind,workspace_id,project_id,branch_id,script_entity_id,owner_key,actor_id,command_id,request_digest,body,namespace) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, out.ID, out.Revision, kind, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ObjectIDs[0], setterOwner(kind, scope.ActorID), scope.ActorID, in.CommandID, requestHash, marshal(out), namespace)
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) ReadScriptSetterOperation(ctx context.Context, scope Scope, in SetterScope, kind, command, authority, epoch string) (*ScriptCreativeBrief, error) {
	scope, err := setterScope(scope, in)
	if err != nil {
		return nil, err
	}
	if !personalID(command) || (kind != "brief" && kind != "draft") {
		return nil, setterError("commandId", "原命令或类型无效")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = setterAuthority(ctx, tx, scope, false); err != nil {
		return nil, err
	}
	if kind == "draft" {
		if err = setterCacheAuthority(ctx, tx, authority, epoch); err != nil {
			return nil, err
		}
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT body FROM script_setter_records WHERE command_id=$1 AND kind=$2 AND workspace_id::text=$3 AND actor_id::text=$4 AND project_id::text=$5 AND branch_id::text=$6 AND script_entity_id::text=$7 AND namespace=$8`, command, kind, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, scope.ObjectIDs[0], setterNamespace(kind, authority, epoch)).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var out ScriptCreativeBrief
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, tx.Commit(ctx)
}
