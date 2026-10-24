package data

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const novelEpisodeReadMaxRows = 5000
const novelEpisodeReadMaxBytes = 8 << 20

type novelEpisodeReadBudget struct{ rows, bytes int }

func (b *novelEpisodeReadBudget) admit(raw []byte) error {
	if b.rows >= novelEpisodeReadMaxRows || len(raw) > novelEpisodeReadMaxBytes-b.bytes {
		return domain.E("source_unavailable", "原著道具资料超过本次5000行或8 MiB读取预算；未返回截断资料")
	}
	b.rows++
	b.bytes += len(raw)
	return nil
}

// Stream each fixed source query through one cumulative budget. Counts on each
// individual prop never multiply into an unbounded whole-project response.
func novelEpisodeRows(ctx context.Context, q PropOriginQuerier, b *novelEpisodeReadBudget, query string, args ...any) ([]domain.Row, error) {
	out := []domain.Row{}
	r, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for r.Next() {
		var raw []byte
		if err = r.Scan(&raw); err != nil {
			return nil, err
		}
		if err = b.admit(raw); err != nil {
			return nil, err
		}
		var item domain.Row
		if err = json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, r.Err()
}

func (s *Store) novelEpisodeProps(ctx context.Context, p Principal, project, branch string) (NovelEpisodePropsView, error) {
	out := NovelEpisodePropsView{Links: []domain.Row{}, Props: []NovelEpisodePropView{}}
	if err := s.CheckProject(ctx, p, project); err != nil {
		return out, err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	budget := &novelEpisodeReadBudget{}
	if err = novelMember(ctx, tx, p, false); err != nil {
		return out, err
	}
	if err = novelProject(ctx, tx, p.WorkspaceID, project, branch, false); err != nil {
		return out, err
	}
	links, err := novelEpisodeRows(ctx, tx, budget, `SELECT to_jsonb(l) FROM novel_episode_links l WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 ORDER BY id LIMIT 101`, p.WorkspaceID, project, branch)
	if err != nil {
		return out, err
	}
	if len(links) > 100 {
		return out, domain.E("snapshot_limit", "来源登记超出读取上限，未返回截断资料")
	}
	for _, link := range links {
		out.Links = append(out.Links, API(link))
		parent, parentBranch := domain.String(link, "parent_project_id"), domain.String(link, "parent_branch_id")
		entities, e := novelEpisodeRows(ctx, tx, budget, `SELECT to_jsonb(e) FROM creative_entities e WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND type='prop' ORDER BY id LIMIT 501`, p.WorkspaceID, parent, parentBranch)
		if e != nil {
			return out, e
		}
		if len(entities) > 500 {
			return out, domain.E("snapshot_limit", "原著道具超出读取上限，未返回截断资料")
		}
		for _, entity := range entities {
			view := NovelEpisodePropView{LinkID: domain.String(link, "id"), LinkRevision: int64(domain.Number(link, "revision")), Entity: API(entity), Takes: []domain.Row{}, Assets: []domain.Row{}, ChildEntityIDs: []string{}, Fresh: true}
			if e = novelCurrentLink(ctx, tx, p.WorkspaceID, link, false); e != nil {
				view.Fresh = false
				view.Reason = "原著交接或工程已变化，请明确重新核对来源"
			} else if _, _, _, e = novelParentBasis(ctx, tx, p.WorkspaceID, link, entity, false); e != nil {
				view.Fresh = false
				view.Reason = "当前原著道具的资料版本已变化，请核对原著资料"
			}
			takes, e := novelEpisodeRows(ctx, tx, budget, `SELECT to_jsonb(t) FROM takes t WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND entity_id=$4 AND status<>'rejected' ORDER BY created_at DESC,id LIMIT 501`, p.WorkspaceID, parent, parentBranch, entity["id"])
			if e != nil {
				return out, e
			}
			if len(takes) > 500 {
				return out, domain.E("snapshot_limit", "原著候选超出读取上限，未返回截断资料")
			}
			seen := map[string]bool{}
			for _, take := range takes {
				asset, e := novelRow(ctx, tx, "assets", domain.String(take, "asset_id"), p.WorkspaceID, parent, "", false)
				if e != nil || !inString(domain.String(asset, "mime_type"), "image/png", "image/jpeg") || !domain.ValidSHA256(domain.String(asset, "sha256")) {
					continue
				}
				view.Takes = append(view.Takes, API(take))
				if !seen[domain.String(asset, "id")] {
					if e = budget.admit(marshalJSON(asset)); e != nil {
						return NovelEpisodePropsView{}, e
					}
					view.Assets = append(view.Assets, API(asset))
					seen[domain.String(asset, "id")] = true
				}
			}
			mapped, e := novelEpisodeRows(ctx, tx, budget, `SELECT DISTINCT jsonb_build_object('id',g.entity_id) FROM project_asset_references g JOIN creative_entities e ON e.id=g.entity_id AND e.workspace_id=g.workspace_id AND e.project_id=g.project_id AND e.branch_id=g.branch_id AND e.type='prop' WHERE g.workspace_id=$1 AND g.project_id=$2 AND g.branch_id=$3 AND g.link_id=$4 AND g.source_entity_id=$5 ORDER BY 1 LIMIT 5001`, p.WorkspaceID, project, branch, link["id"], entity["id"])
			if e != nil {
				return out, e
			}
			for _, m := range mapped {
				view.ChildEntityIDs = append(view.ChildEntityIDs, domain.String(m, "id"))
			}
			out.Props = append(out.Props, view)
			if len(marshalJSON(out)) > novelEpisodeReadMaxBytes {
				return NovelEpisodePropsView{}, domain.E("source_unavailable", "原著道具结果超过8 MiB读取预算；未返回截断资料")
			}
		}
	}
	err = tx.Commit(ctx)
	return out, err
}

func novelOriginCurrent(ctx context.Context, q PropOriginQuerier, workspace string, link, g domain.Row) domain.Row {
	current := domain.Row{"linkRevision": link["revision"], "linkActive": link["active"], "basis": []domain.Row{}}
	if r, e := novelRow(ctx, q, "projects", domain.String(g, "source_project_id"), workspace, "", "", false); e == nil {
		current["parentStatus"] = r["status"]
	}
	if r, e := novelRow(ctx, q, "creative_entities", domain.String(g, "source_entity_id"), workspace, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), false); e == nil {
		current["sourceEntityRevision"] = r["revision"]
	}
	if r, e := novelRow(ctx, q, "takes", domain.String(g, "source_take_id"), workspace, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), false); e == nil {
		current["sourceTakeRevision"], current["sourceTakeStatus"] = r["revision"], r["status"]
	}
	if r, e := novelRow(ctx, q, "creative_entities", domain.String(link, "handoff_note_id"), workspace, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), false); e == nil {
		current["handoffNoteRevision"] = r["revision"]
	}
	pins := domain.DecodeRow(g["basis_revisions"])
	ids := []string{}
	for id := range pins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	basis := []domain.Row{}
	for _, id := range ids {
		entry := domain.Row{"id": id, "pinned": pins[id]}
		if r, e := novelRow(ctx, q, "creative_entities", id, workspace, domain.String(g, "source_project_id"), domain.String(g, "source_branch_id"), false); e == nil {
			entry["revision"], entry["type"] = r["revision"], r["type"]
		}
		basis = append(basis, entry)
	}
	current["basis"] = basis
	return current
}
func loadNovelEpisodeProjection(ctx context.Context, q PropOriginQuerier, workspace, project, branch string) (NovelEpisodeProjection, error) {
	out := NovelEpisodeProjection{Links: []domain.Row{}, References: []domain.Row{}, Assets: []domain.Row{}}
	links, err := rows(ctx, q, `SELECT to_jsonb(l) FROM novel_episode_links l WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 ORDER BY id LIMIT 101`, workspace, project, branch)
	if err != nil {
		return out, err
	}
	if len(links) > 100 {
		return out, domain.E("snapshot_limit", "来源登记超出快照上限")
	}
	byID := map[string]domain.Row{}
	for _, l := range links {
		out.Links = append(out.Links, API(l))
		byID[domain.String(l, "id")] = l
	}
	grants, err := rows(ctx, q, `SELECT to_jsonb(g) FROM project_asset_references g JOIN takes t ON t.id=g.take_id AND t.entity_id=g.entity_id AND t.asset_id=g.asset_id AND t.workspace_id=g.workspace_id AND t.project_id=g.project_id AND t.branch_id=g.branch_id WHERE g.workspace_id=$1 AND g.project_id=$2 AND g.branch_id=$3 ORDER BY g.id LIMIT 5001`, workspace, project, branch)
	if err != nil {
		return out, err
	}
	if len(grants) > 5000 {
		return out, domain.E("snapshot_limit", "原件来源超出快照上限")
	}
	assets := map[string]bool{}
	for _, g := range grants {
		link := byID[domain.String(g, "link_id")]
		current := novelOriginCurrent(ctx, q, workspace, link, g)
		row := domain.Row{"id": g["id"], "entityId": g["entity_id"], "takeId": g["take_id"], "assetId": g["asset_id"], "linkId": g["link_id"], "fresh": false, "reason": "原著交接、道具或原件已变化，请核对原来源", "current": current, "currentDigest": domain.RenderDigest(current)}
		verified, e := verifyPropAssetOrigin(ctx, q, Principal{WorkspaceID: workspace}, project, branch, domain.String(g, "entity_id"), domain.String(g, "take_id"), domain.String(g, "asset_id"), false)
		if e == nil && verified.Origin != nil {
			row["fresh"], row["origin"] = true, domain.DecodeRow(verified.Origin)
			delete(row, "reason")
		} else {
			row["origin"] = API(g)
		}
		out.References = append(out.References, row)
		// History may still display a registered original after it becomes stale;
		// only the exact server grant admits this projection, never JSON provenance.
		if !assets[domain.String(g, "asset_id")] {
			a, e := novelRow(ctx, q, "assets", domain.String(g, "asset_id"), workspace, domain.String(g, "source_project_id"), "", false)
			if e == nil && domain.String(a, "sha256") == domain.String(g, "sha256") {
				out.Assets = append(out.Assets, API(a))
				assets[domain.String(g, "asset_id")] = true
			}
		}
	}
	return out, nil
}
