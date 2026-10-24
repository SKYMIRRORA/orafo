package data

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

func (s *Store) CreativeTeamCatalog(ctx context.Context, p Principal) (creativeteam.CatalogSnapshot, error) {
	if err := creativeTeamReadMember(ctx, s.Pool, p); err != nil {
		return creativeteam.CatalogSnapshot{}, err
	}
	return creativeteam.Catalog(), nil
}
func (s *Store) CreativeTeamPreview(ctx context.Context, p Principal, in creativeteam.PreviewInput) (creativeteam.Preview, error) {
	if err := creativeTeamReadMember(ctx, s.Pool, p); err != nil {
		return creativeteam.Preview{}, err
	}
	out, err := creativeteam.PreviewDocument(in)
	if err != nil {
		return out, domain.E("invalid_argument", err.Error())
	}
	if in.Kind == creativeteam.RecipeKind {
		var recipe creativeteam.Recipe
		json.Unmarshal(in.Document, &recipe)
		if err = creativeTeamRecipeReferences(ctx, s.Pool, p.WorkspaceID, recipe, &out.Report); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Store) CreativeTeamDocuments(ctx context.Context, p Principal, kind creativeteam.DocumentKind, key, cursor string, limit int) (creativeteam.DocumentView, error) {
	out := creativeteam.DocumentView{Kind: kind, Key: key, WorkspaceID: p.WorkspaceID, Versions: []creativeteam.DocumentRevision{}, Coverage: "complete"}
	if !creativeteam.ValidKey(kind, key) || limit < 1 || limit > 100 {
		return out, domain.E("invalid_argument", "配置标识或分页大小无效")
	}
	before := int64(0)
	var err error
	if cursor != "" {
		before, err = strconv.ParseInt(cursor, 10, 64)
		if err != nil || before < 1 {
			return out, domain.E("invalid_argument", "版本游标无效")
		}
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = creativeTeamReadMember(ctx, tx, p); err != nil {
		return out, err
	}
	var active *int64
	err = tx.QueryRow(ctx, `SELECT head_revision,activation_revision,active_revision,enabled FROM creative_team_documents WHERE workspace_id=$1 AND kind=$2 AND key=$3`, p.WorkspaceID, kind, key).Scan(&out.HeadRevision, &out.ActivationRevision, &active, &out.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return out, err
	}
	if active != nil {
		ref, _, _, e := creativeTeamRevision(ctx, tx, p.WorkspaceID, kind, key, *active)
		if e != nil {
			return out, e
		}
		out.ActiveRef = &ref
	}
	rr, err := tx.Query(ctx, `SELECT revision,digest,document,state,created_by::text,created_at FROM creative_team_revisions WHERE workspace_id=$1 AND kind=$2 AND key=$3 AND ($4::bigint=0 OR revision<$4) ORDER BY revision DESC LIMIT $5`, p.WorkspaceID, kind, key, before, limit+1)
	if err != nil {
		return out, err
	}
	for rr.Next() {
		v := creativeteam.DocumentRevision{Kind: kind, Key: key}
		if err = rr.Scan(&v.Revision, &v.Digest, &v.Document, &v.State, &v.CreatedBy, &v.CreatedAt); err != nil {
			rr.Close()
			return out, err
		}
		if active != nil && v.Revision == *active && out.Enabled && v.State != "retired" {
			v.State = "active"
		}
		out.Versions = append(out.Versions, v)
	}
	err = rr.Err()
	rr.Close()
	if err != nil {
		return out, err
	}
	if len(out.Versions) > limit {
		out.Versions = out.Versions[:limit]
		out.NextCursor = strconv.FormatInt(out.Versions[len(out.Versions)-1].Revision, 10)
		out.Coverage = "partial"
	}
	return out, tx.Commit(ctx)
}
func (s *Store) SaveCreativeTeamDocument(ctx context.Context, p Principal, in creativeteam.SaveInput) (creativeteam.CommandReceipt, error) {
	var out creativeteam.CommandReceipt
	if in.ExpectedRevision < 0 {
		return out, domain.E("invalid_argument", "expectedRevision无效")
	}
	raw, err := creativeteam.Normalize(in.Kind, in.Key, in.Document)
	if err != nil {
		return out, domain.E("invalid_argument", err.Error())
	}
	in.Document = raw
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	original, found, err := LoadCreativeTeamCommandTx(ctx, tx, p, in.CommandID, "document.save", in)
	if err != nil {
		return out, err
	}
	if found {
		if err = json.Unmarshal(original, &out); err != nil {
			return out, err
		}
		return out, tx.Commit(ctx)
	}
	_, err = tx.Exec(ctx, `INSERT INTO creative_team_documents(workspace_id,kind,key) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, p.WorkspaceID, in.Kind, in.Key)
	if err != nil {
		return out, err
	}
	var head, control int64
	var enabled bool
	err = tx.QueryRow(ctx, `SELECT head_revision,activation_revision,enabled FROM creative_team_documents WHERE workspace_id=$1 AND kind=$2 AND key=$3 FOR UPDATE`, p.WorkspaceID, in.Kind, in.Key).Scan(&head, &control, &enabled)
	if err != nil {
		return out, err
	}
	if head != in.ExpectedRevision {
		return out, domain.E("revision_conflict", "草稿头已变化；保留原稿并显式比较")
	}
	ref := creativeteam.Ref{Kind: in.Kind, ID: in.Key, Revision: head + 1, Digest: creativeteam.Digest(raw)}
	_, err = tx.Exec(ctx, `INSERT INTO creative_team_revisions(workspace_id,kind,key,revision,digest,document,created_by) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.WorkspaceID, in.Kind, in.Key, ref.Revision, ref.Digest, raw, p.UserID)
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `UPDATE creative_team_documents SET head_revision=$4 WHERE workspace_id=$1 AND kind=$2 AND key=$3`, p.WorkspaceID, in.Kind, in.Key, ref.Revision)
	if err != nil {
		return out, err
	}
	out = creativeteam.CommandReceipt{CommandID: in.CommandID, Kind: in.Kind, Key: in.Key, Action: "save", Ref: ref, State: "draft", HeadRevision: ref.Revision, ActivationRevision: control, Enabled: enabled}
	if err = SaveCreativeTeamCommandTx(ctx, tx, p, in.CommandID, "document.save", in, out); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) ActCreativeTeamDocument(ctx context.Context, p Principal, kind creativeteam.DocumentKind, key string, in creativeteam.ActionInput) (creativeteam.CommandReceipt, error) {
	var out creativeteam.CommandReceipt
	if !creativeteam.ValidKey(kind, key) || !creativeteam.ValidRef(creativeteam.Ref{Kind: kind, ID: key, Revision: in.Revision, Digest: in.Digest}) || in.ExpectedActivationRevision < 0 {
		return out, domain.E("invalid_argument", "配置动作的固定引用或控制修订无效")
	}
	switch in.Action {
	case "validate", "stage", "activate", "disable", "retire":
	default:
		return out, domain.E("invalid_argument", "未知配置动作")
	}
	intent := struct {
		Kind  creativeteam.DocumentKind `json:"kind"`
		Key   string                    `json:"key"`
		Input creativeteam.ActionInput  `json:"input"`
	}{kind, key, in}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	original, found, err := LoadCreativeTeamCommandTx(ctx, tx, p, in.CommandID, "document.action", intent)
	if err != nil {
		return out, err
	}
	if found {
		if err = json.Unmarshal(original, &out); err != nil {
			return out, err
		}
		return out, tx.Commit(ctx)
	}
	// All actions serialize on the document control row. Head and activation CAS
	// remain separate: saving an unrelated draft never changes active control.
	if err = creativeTeamControlLock(ctx, tx, p.WorkspaceID); err != nil {
		return out, err
	}
	var head, control int64
	var active *int64
	var enabled bool
	err = tx.QueryRow(ctx, `SELECT head_revision,activation_revision,active_revision,enabled FROM creative_team_documents WHERE workspace_id=$1 AND kind=$2 AND key=$3 FOR UPDATE`, p.WorkspaceID, kind, key).Scan(&head, &control, &active, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.E("not_found", "固定配置版本不存在")
	}
	if err != nil {
		return out, err
	}
	if control != in.ExpectedActivationRevision {
		return out, domain.E("revision_conflict", "发布控制已变化；请读取原状态后明确操作")
	}
	ref, raw, state, err := creativeTeamRevision(ctx, tx, p.WorkspaceID, kind, key, in.Revision)
	if err != nil {
		return out, err
	}
	if ref.Digest != in.Digest {
		return out, domain.E("revision_conflict", "固定版本摘要不符")
	}
	out = creativeteam.CommandReceipt{CommandID: in.CommandID, Kind: kind, Key: key, Action: in.Action, Ref: ref, State: state, HeadRevision: head, ActivationRevision: control, Enabled: enabled}
	if state == "retired" {
		return out, domain.E("conflict", "已退役版本不能重新启用或试装配")
	}
	if in.Action == "validate" || in.Action == "stage" || in.Action == "activate" {
		preview, e := creativeteam.PreviewDocument(creativeteam.PreviewInput{Kind: kind, Key: key, Document: raw})
		if e != nil {
			return out, domain.E("invalid_argument", e.Error())
		}
		out.Report = &preview.Report
		if kind == creativeteam.RecipeKind {
			var recipe creativeteam.Recipe
			json.Unmarshal(raw, &recipe)
			if e = creativeTeamRecipeReferences(ctx, tx, p.WorkspaceID, recipe, out.Report); e != nil {
				return out, e
			}
		}
		if in.Action == "validate" && out.Report.Valid && state == "draft" {
			state = "validated"
		}
		if in.Action == "stage" {
			if state != "validated" && state != "staged" {
				return out, domain.E("conflict", "先明确校验同一版本，再零模型试装配")
			}
			if out.Report.Valid && out.Report.Executable {
				state = "staged"
			}
		}
		if in.Action == "activate" {
			if state != "staged" {
				return out, domain.E("conflict", "只有同版已试装配配置可启用")
			}
			if !out.Report.Valid || !out.Report.Executable {
				return out, domain.E("conflict", "该版本未具备当前可执行能力")
			}
			active = &in.Revision
			enabled = true
			control++
		}
	}
	if in.Action == "disable" {
		if active == nil || *active != in.Revision {
			return out, domain.E("conflict", "停用须指向当前生效原版本")
		}
		enabled = false
		control++
	}
	if in.Action == "retire" {
		state = "retired"
		if active != nil && *active == in.Revision {
			enabled = false
		}
		control++
	}
	if _, err = tx.Exec(ctx, `UPDATE creative_team_revisions SET state=$5 WHERE workspace_id=$1 AND kind=$2 AND key=$3 AND revision=$4`, p.WorkspaceID, kind, key, in.Revision, state); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE creative_team_documents SET activation_revision=$4,active_revision=$5,enabled=$6 WHERE workspace_id=$1 AND kind=$2 AND key=$3`, p.WorkspaceID, kind, key, control, active, enabled); err != nil {
		return out, err
	}
	out.State = state
	if active != nil && *active == in.Revision && enabled {
		out.State = "active"
	}
	out.ActivationRevision = control
	out.Enabled = enabled
	if err = SaveCreativeTeamCommandTx(ctx, tx, p, in.CommandID, "document.action", intent, out); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func creativeTeamRevision(ctx context.Context, q PropOriginQuerier, workspace string, kind creativeteam.DocumentKind, key string, revision int64) (creativeteam.Ref, json.RawMessage, string, error) {
	ref := creativeteam.Ref{Kind: kind, ID: key, Revision: revision}
	var raw []byte
	var state string
	err := q.QueryRow(ctx, `SELECT digest,document,state FROM creative_team_revisions WHERE workspace_id=$1 AND kind=$2 AND key=$3 AND revision=$4`, workspace, kind, key, revision).Scan(&ref.Digest, &raw, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.E("not_found", "固定配置版本不存在或不属于当前工作室")
	}
	if err != nil {
		return ref, nil, state, err
	}
	if creativeteam.Digest(raw) != ref.Digest {
		return ref, nil, state, domain.E("conflict", "配置原文与固定摘要不符")
	}
	return ref, raw, state, nil
}
func creativeTeamRecipeReferences(ctx context.Context, q PropOriginQuerier, workspace string, recipe creativeteam.Recipe, report *creativeteam.ValidationReport) error {
	for _, slot := range recipe.Slots {
		ref, raw, state, err := creativeTeamRevision(ctx, q, workspace, creativeteam.DefinitionKind, slot.DefinitionRef.ID, slot.DefinitionRef.Revision)
		var de *domain.Error
		if errors.As(err, &de) && de.Code == "not_found" {
			report.Add("definition_not_saved", "slots."+slot.SlotID, "模板固定引用尚非当前工作室已保存版本", false)
			continue
		}
		if err != nil {
			return err
		}
		if ref != slot.DefinitionRef || state != "staged" {
			report.Add("definition_not_staged", "slots."+slot.SlotID, "须引用固定摘要匹配且未退役的已试装配定义", false)
			continue
		}
		var active *int64
		var enabled bool
		if err = q.QueryRow(ctx, `SELECT active_revision,enabled FROM creative_team_documents WHERE workspace_id=$1 AND kind='definition' AND key=$2`, workspace, slot.PersonaID).Scan(&active, &enabled); err != nil {
			return err
		}
		if active == nil || !enabled {
			report.Add("definition_not_published", "slots."+slot.SlotID, "固定定义尚未发布或已显式停用", false)
		}
		var def creativeteam.Definition
		if json.Unmarshal(raw, &def) != nil {
			return domain.E("conflict", "定义快照不可解析")
		}
		for _, tt := range slot.TaskTypes {
			if e := creativeteam.CheckTask(def, tt); e != nil {
				report.Add("task_assembly_failed", "slots."+slot.SlotID, e.Error(), false)
			}
		}
	}
	return nil
}
