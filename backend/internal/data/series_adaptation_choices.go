package data

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func (s *Store) SeriesMasterChoices(ctx context.Context, p Principal, project, branch, kind, before string, limit int) (domain.SeriesMasterChoicesV1, error) {
	out := domain.SeriesMasterChoicesV1{SchemaVersion: 1, Scope: domain.SeriesScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, Kind: kind, BeforeID: before, Limit: limit, Items: []domain.SeriesMasterChoiceV1{}}
	if !domain.ValidID(project) || !domain.ValidID(branch) || before != "" && !domain.ValidID(before) || limit < 1 || limit > 50 || kind != "design" && kind != "media" && kind != "program" {
		return out, domain.E("series_adaptation_invalid", "请选择明确的作品类型与列表范围")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	query := `SELECT id::text FROM creative_entities WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND type='design' AND ($4='' OR id::text<$4) ORDER BY id DESC LIMIT $5`
	if kind == "media" {
		query = `SELECT t.id::text FROM takes t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id JOIN creative_entities e ON e.id=t.entity_id AND e.workspace_id=t.workspace_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id WHERE t.workspace_id=$1 AND t.project_id=$2 AND t.branch_id=$3 AND t.selected AND a.mime_type LIKE 'video/%' AND ($4='' OR t.id::text<$4) ORDER BY t.id DESC LIMIT $5`
	}
	if kind == "program" {
		query = `SELECT id::text FROM media_exports WHERE workspace_id=$1 AND project_id=$2 AND snapshot#>>'{project,branchId}'=$3 AND state='succeeded' AND options->>'mode'='final' AND COALESCE(options->>'kind','')<>'audio-render' AND ($4='' OR id::text<$4) ORDER BY id DESC LIMIT $5`
	}
	rows, e := tx.Query(ctx, query, p.WorkspaceID, project, branch, before, limit+1)
	if e != nil {
		return out, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(ids) > limit {
		ids = ids[:limit]
		out.NextBeforeID = ids[len(ids)-1]
	}
	for _, id := range ids {
		v := domain.SeriesMasterChoiceV1{ID: id, Kind: kind}
		switch kind {
		case "design":
			row, err := filmRow(ctx, tx, "creative_entities", id, project, branch)
			if err != nil {
				return out, err
			}
			v.Title = domain.String(row, "title")
			v.EntityID = id
			v.EntityRevision = int64(domain.Number(row, "revision"))
			doc, err := seriesDesignProperties(row["properties"])
			if err != nil {
				v.UnavailableReason = "原设计含尚不能完整往返的图层或数据；请先在设计编辑器核对。"
				break
			}
			v.DocumentSHA256, err = domain.SeriesDesignDocumentDigestV1(doc)
			if err != nil {
				return out, err
			}
			v.Width = doc.Width
			v.Height = doc.Height
		case "media":
			e = tx.QueryRow(ctx, `SELECT e.id::text,e.revision,e.title,t.id::text,t.revision,a.id::text,a.sha256,a.width,a.height,a.duration_ms FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4`, id, p.WorkspaceID, project, branch).Scan(&v.EntityID, &v.EntityRevision, &v.Title, &v.TakeID, &v.TakeRevision, &v.AssetID, &v.SHA256, &v.Width, &v.Height, &v.DurationMS)
			if e != nil {
				return out, e
			}
			if v.Width < 1 || v.Height < 1 || v.DurationMS < 1 || !domain.ValidSHA256(v.SHA256) {
				v.UnavailableReason = "采用媒体缺少完整的尺寸、时长或文件登记；请先核对原媒体。"
			}
		case "program":
			v.RenderID = id
			v.Title = "已保存成片"
			row, snap, err := deliveryRender(ctx, tx, project, branch, id)
			if err != nil {
				return out, err
			}
			_, digest, scope, output, err := storyFixedRender(row, snap)
			if err != nil || scope.WorkspaceID != p.WorkspaceID || output.Timebase != 1000 {
				v.UnavailableReason = "原成片的完整计划、报告或时间基准暂不可核对。"
				break
			}
			asset, err := seriesReadAsset(ctx, tx, p, project, domain.String(row, "asset_id"))
			if err != nil {
				return out, err
			}
			report := domain.DecodeRow(domain.DecodeRow(row["report"])["output"])
			if domain.String(report, "sha256") != asset.SHA256 || int64(domain.Number(report, "size")) != asset.Size || asset.MIMEType != "video/mp4" {
				v.UnavailableReason = "成片文件登记与原导出报告不一致。"
				break
			}
			v.Title = asset.Name
			v.AssetID = asset.AssetID
			v.SHA256 = asset.SHA256
			v.PlanDigest = digest
			v.Width = output.Width
			v.Height = output.Height
			v.DurationMS = output.OutputDurationTick
		}
		if v.Title == "" {
			v.Title = fmt.Sprintf("未命名的%s", map[string]string{"design": "设计", "media": "媒体", "program": "成片"}[kind])
		}
		out.Items = append(out.Items, v)
	}
	return out, tx.Commit(ctx)
}
