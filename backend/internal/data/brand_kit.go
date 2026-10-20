package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/captionfonts"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func init() {
	tableNames["brandKit"] = "brand_kits"
	tableNames["brandKitRevision"] = "brand_kit_revisions"
	tableNames["brandKitPin"] = "project_brand_kit_pins"
	branchResourceTables["brandKitPin"] = "project_brand_kit_pins"
	branchInsertOrder = append(branchInsertOrder, "brandKitPin")
}

func brandBody(r domain.Row) (domain.BrandDocument, error) {
	var d domain.BrandDocument
	e := strictValue(r["document"], &d)
	return d, e
}
func brandPin(r domain.Row) (domain.BrandPin, error) {
	var d domain.BrandPin
	e := strictValue(r["document"], &d)
	return d, e
}
func brandAssets(d domain.BrandDocument) []domain.BrandAssetRef {
	m := map[string]bool{}
	out := []domain.BrandAssetRef{}
	for _, l := range d.Logos {
		aa := []domain.BrandAssetRef{l.Original}
		if l.Composition != nil {
			aa = append(aa, *l.Composition)
		}
		for _, a := range aa {
			if !m[a.AssetID] {
				out = append(out, a)
				m[a.AssetID] = true
			}
		}
	}
	return out
}
func (x *commandTx) brandReferences(d domain.BrandDocument) error {
	if e := domain.ValidateBrand(d); e != nil {
		return e
	}
	for _, a := range brandAssets(d) {
		if e := x.brandProof(a.AssetID, a.SHA256); e != nil {
			return e
		}
		r, e := one(x.ctx, x.tx, "assets", a.AssetID, x.c.ProjectID, false)
		if e != nil {
			return e
		}
		if a.ProjectID != x.c.ProjectID || r["workspace_id"] != x.p.WorkspaceID || r["sha256"] != a.SHA256 || r["mime_type"] != a.MIME || int64(domain.Number(r, "size")) != a.Bytes || int(domain.Number(r, "width")) != a.Width || int(domain.Number(r, "height")) != a.Height {
			return domain.E("source_changed", "品牌原件身份/校验值/尺寸与已登记素材不符")
		}
	}
	for _, f := range d.Fonts {
		if f.FontID != "" {
			info, e := captionfonts.Lookup(f.FontID)
			if e != nil || info.SHA256 != f.SHA256 {
				return domain.E("font_unavailable", "字体文件与已部署固定版本不符")
			}
		}
	}
	return nil
}
func (x *commandTx) saveBrandKit(create bool) error {
	r, e := payload(x.c, "id", "name", "document")
	if e != nil {
		return e
	}
	id, name := domain.String(r, "id"), strings.TrimSpace(domain.String(r, "name"))
	if !domain.ValidID(id) || name == "" || len([]rune(name)) > 120 {
		return domain.E("invalid_argument", "品牌名称和身份无效")
	}
	d, e := brandBody(r)
	if e != nil {
		return e
	}
	if e = x.brandReferences(d); e != nil {
		return e
	}
	if create {
		return x.insert("brandKit", domain.Row{"id": id, "name": name, "document": asRow(d)})
	}
	before, e := x.load("brandKit", id, true)
	if e != nil {
		return e
	}
	if before["archived"] == true {
		return domain.E("brand_archived", "品牌包已归档，不能改草稿")
	}
	return x.update("brandKit", before, domain.Row{"name": name, "document": asRow(d), "updated_at": Now()})
}
func (x *commandTx) publishBrandKit() error {
	r, e := payload(x.c, "id", "revisionId", "bodyHash", "note")
	if e != nil {
		return e
	}
	kit, e := x.load("brandKit", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	if kit["archived"] == true {
		return domain.E("brand_archived", "品牌包已归档")
	}
	d, e := brandBody(kit)
	if e != nil {
		return e
	}
	if e = x.brandReferences(d); e != nil {
		return e
	}
	hash := domain.BrandHash(d)
	if hash != domain.String(r, "bodyHash") {
		return domain.E("source_changed", "发布内容不是指定的已保存草稿；请先保存并核对")
	}
	rid, note := domain.String(r, "revisionId"), strings.TrimSpace(domain.String(r, "note"))
	if !domain.ValidID(rid) || note == "" || len([]rune(note)) > 2000 {
		return domain.E("invalid_argument", "发布需要版本身份与1–2000字符说明")
	}
	var n int64
	if e = x.tx.QueryRow(x.ctx, `SELECT COALESCE(max(number),0)+1 FROM brand_kit_revisions WHERE kit_id=$1`, kit["id"]).Scan(&n); e != nil {
		return e
	}
	if e = x.insert("brandKitRevision", domain.Row{"id": rid, "kit_id": kit["id"], "number": n, "name": kit["name"], "document": asRow(d), "body_hash": hash, "note": note, "actor_id": x.p.UserID, "command_id": x.c.CommandID}); e != nil {
		return e
	}
	return x.update("brandKit", kit, domain.Row{"published_id": rid, "updated_at": Now()})
}
func (x *commandTx) archiveBrandKit() error {
	r, e := payload(x.c, "id", "archived")
	if e != nil {
		return e
	}
	v, ok := r["archived"].(bool)
	if !ok {
		return domain.E("invalid_argument", "归档状态必须是布尔值")
	}
	kit, e := x.load("brandKit", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	return x.update("brandKit", kit, domain.Row{"archived": v, "updated_at": Now()})
}

func brandSource(ctx context.Context, q querier, workspace, kitID, revisionID string) (domain.Row, domain.Row, error) {
	if !domain.ValidID(kitID) || !domain.ValidID(revisionID) {
		return nil, nil, domain.E("invalid_argument", "品牌包和版本身份无效")
	}
	rr, e := rows(ctx, q, `SELECT to_jsonb(k)||jsonb_build_object('project_status',p.status) FROM brand_kits k JOIN projects p ON p.id=k.project_id WHERE k.id=$1 AND k.workspace_id=$2`, kitID, workspace)
	if e != nil {
		return nil, nil, e
	}
	if len(rr) != 1 {
		return nil, nil, domain.E("not_found", "品牌包不存在或无权访问")
	}
	rev, e := rows(ctx, q, `SELECT to_jsonb(r) FROM brand_kit_revisions r WHERE id=$1 AND kit_id=$2 AND workspace_id=$3`, revisionID, kitID, workspace)
	if e != nil {
		return nil, nil, e
	}
	if len(rev) != 1 {
		return nil, nil, domain.E("not_found", "固定品牌版本不存在")
	}
	return rr[0], rev[0], nil
}
func brandImpact(ctx context.Context, q querier, project, branch, kitID, revisionID string) (domain.Row, error) {
	pp, e := rows(ctx, q, `SELECT to_jsonb(p) FROM project_brand_kit_pins p WHERE project_id=$1 AND branch_id=$2 AND kit_id=$3`, project, branch, kitID)
	if e != nil {
		return nil, e
	}
	var pin domain.Row
	rev := int64(0)
	current := ""
	if len(pp) > 0 {
		pin = pp[0]
		rev = int64(domain.Number(pin, "revision"))
		d, e := brandPin(pin)
		if e != nil {
			return nil, e
		}
		current = d.CurrentRevisionID
	}
	ee, e := rows(ctx, q, `SELECT to_jsonb(e) FROM creative_entities e WHERE project_id=$1 AND branch_id=$2 AND type IN ('design','panel') ORDER BY id`, project, branch)
	if e != nil {
		return nil, e
	}
	uses := []domain.Row{}
	for _, ent := range ee {
		p := domain.DecodeRow(ent["properties"])
		layers, _ := p["elements"].([]any)
		for _, v := range layers {
			l := domain.DecodeRow(v)
			ref := domain.DecodeRow(l["brandRef"])
			if domain.String(ref, "kitId") == kitID {
				uses = append(uses, domain.Row{"entityId": ent["id"], "entityRevision": ent["revision"], "title": ent["title"], "layerId": l["id"], "revisionId": ref["revisionId"], "assetId": l["assetId"]})
			}
		}
	}
	value := domain.Row{"projectId": project, "branchId": branch, "kitId": kitID, "targetRevisionId": revisionID, "pinRevision": rev, "currentRevisionId": current, "uses": uses}
	value["digest"] = domain.BrandHash(value)
	if pin != nil {
		value["pinId"] = pin["id"]
	}
	return value, nil
}
func (x *commandTx) pinBrandKit() error {
	r, e := payload(x.c, "id", "kitId", "revisionId", "impactDigest")
	if e != nil {
		return e
	}
	id, kitID, rid := domain.String(r, "id"), domain.String(r, "kitId"), domain.String(r, "revisionId")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "项目引用身份无效")
	}
	kit, rev, e := brandSource(x.ctx, x.tx, x.p.WorkspaceID, kitID, rid)
	if e != nil {
		return e
	}
	if kit["archived"] == true || kit["project_status"] == "archived" {
		return domain.E("brand_archived", "源品牌包或来源项目已归档，不能新增引用；既有固定原件保留")
	}
	// Serialize publish/archive with pinning without locking another project's aggregate.
	var archived bool
	if e = x.tx.QueryRow(x.ctx, `SELECT archived FROM brand_kits WHERE id=$1 FOR SHARE`, kitID).Scan(&archived); e != nil {
		return e
	}
	if archived {
		return domain.E("brand_archived", "品牌包已归档")
	}
	impact, e := brandImpact(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, kitID, rid)
	if e != nil {
		return e
	}
	if impact["digest"] != r["impactDigest"] {
		return domain.E("source_changed", "项目引用或实际使用已改变，请重新查看升级影响")
	}
	pin := domain.BrandPin{Version: 1, KitID: kitID, Versions: []domain.BrandPinnedVersion{}, SourceWorkspaceID: x.p.WorkspaceID}
	var before domain.Row
	if old := domain.String(impact, "pinId"); old != "" {
		if id != old {
			return domain.E("idempotency_conflict", "此项目已有固定引用，不能另建重复身份")
		}
		before, e = x.load("brandKitPin", id, true)
		if e != nil {
			return e
		}
		pin, e = brandPin(before)
		if e != nil {
			return e
		}
		if pin.SourceAudit {
			return domain.E("source_audit", "导入的品牌记录是来源审计，不能冒充原包升级；请保留历史")
		}
	}
	body, e := brandBody(rev)
	if e != nil {
		return e
	}
	if e = domain.ValidateBrand(body); e != nil {
		return e
	}
	if domain.BrandHash(body) != domain.String(rev, "body_hash") {
		return domain.E("checksum_mismatch", "固定品牌文档校验失败")
	}
	found := false
	for _, v := range pin.Versions {
		if v.RevisionID == rid {
			found = true
		}
	}
	if !found {
		if len(pin.Versions) >= 100 {
			return domain.E("version_limit", "当前项目已保留此品牌的 100 个固定版本；请保留历史并使用新的品牌母版身份")
		}
		pv := domain.BrandPinnedVersion{RevisionID: rid, Number: int64(domain.Number(rev, "number")), Name: domain.String(rev, "name"), Hash: domain.String(rev, "body_hash"), SourceProjectID: domain.String(rev, "project_id"), Body: body, Assets: []domain.BrandLocalAsset{}}
		for _, a := range brandAssets(body) {
			if e := x.brandProof(a.AssetID, a.SHA256); e != nil {
				return e
			}
			source, e := one(x.ctx, x.tx, "assets", a.AssetID, a.ProjectID, false)
			if e != nil {
				return e
			}
			if source["workspace_id"] != x.p.WorkspaceID || source["sha256"] != a.SHA256 {
				return domain.E("source_changed", "品牌原件不可用或已改变")
			}
			target := a.AssetID
			if a.ProjectID != x.c.ProjectID {
				target = uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:brand-asset:"+x.c.ProjectID+":"+a.AssetID+":"+a.SHA256)).String()
				exists, e := rows(x.ctx, x.tx, `SELECT to_jsonb(a) FROM assets a WHERE id=$1 AND project_id=$2`, target, x.c.ProjectID)
				if e != nil {
					return e
				}
				if len(exists) == 0 {
					copy := archivePick(source, "name", "mime_type", "size", "sha256", "storage_key", "width", "height", "duration_ms", "metadata")
					copy["id"] = target
					meta := domain.DecodeRow(copy["metadata"])
					if meta == nil {
						meta = domain.Row{}
					}
					meta["brandSource"] = domain.Row{"projectId": a.ProjectID, "assetId": a.AssetID, "sha256": a.SHA256}
					copy["metadata"] = meta
					if e = x.insert("asset", copy); e != nil {
						return e
					}
				} else if exists[0]["sha256"] != a.SHA256 {
					return domain.E("checksum_mismatch", "项目固定原件校验失败")
				}
			}
			pv.Assets = append(pv.Assets, domain.BrandLocalAsset{SourceAssetID: a.AssetID, AssetID: target, SHA256: a.SHA256})
		}
		pin.Versions = append(pin.Versions, pv)
	}
	pin.CurrentRevisionID = rid
	if before == nil {
		return x.insert("brandKitPin", domain.Row{"id": id, "kit_id": kitID, "document": asRow(pin)})
	}
	return x.update("brandKitPin", before, domain.Row{"document": asRow(pin)})
}
func (x *commandTx) placeBrandLogo() error {
	r, e := payload(x.c, "pinId", "revisionId", "variantId", "entityId", "layerId", "x", "y", "width")
	if e != nil {
		return e
	}
	pinrow, e := x.load("brandKitPin", domain.String(r, "pinId"), true)
	if e != nil {
		return e
	}
	pin, e := brandPin(pinrow)
	if e != nil {
		return e
	}
	if pin.SourceAudit {
		return domain.E("source_audit", "导入来源记录仅供保留历史，不冒充新发布版采用")
	}
	if pin.CurrentRevisionID != domain.String(r, "revisionId") {
		return domain.E("source_changed", "项目固定品牌版本已改变，请重新读取")
	}
	kit, _, e := brandSource(x.ctx, x.tx, x.p.WorkspaceID, pin.KitID, pin.CurrentRevisionID)
	if e != nil {
		return e
	}
	if kit["archived"] == true || kit["project_status"] == "archived" {
		return domain.E("brand_archived", "源品牌包或来源项目已归档，不能新增采用；已有图层和原件保留")
	}
	eid := domain.String(r, "entityId")
	if e = x.scoped(eid); e != nil {
		return e
	}
	ent, e := x.load("entity", eid, true)
	if e != nil {
		return e
	}
	if ent["type"] != "design" {
		return domain.E("invalid_argument", "标识仅加入现有设计画板")
	}
	lid := domain.String(r, "layerId")
	if !domain.ValidID(lid) {
		return domain.E("invalid_argument", "图层身份无效")
	}
	var pv *domain.BrandPinnedVersion
	for i := range pin.Versions {
		if pin.Versions[i].RevisionID == pin.CurrentRevisionID {
			pv = &pin.Versions[i]
		}
	}
	if pv == nil {
		return domain.E("source_changed", "固定版本记录缺失")
	}
	var logo *domain.BrandLogo
	for i := range pv.Body.Logos {
		if pv.Body.Logos[i].ID == domain.String(r, "variantId") {
			logo = &pv.Body.Logos[i]
		}
	}
	if logo == nil {
		return domain.E("not_found", "标识变体不存在")
	}
	asset, e := domain.BrandComposition(*logo)
	if e != nil {
		return e
	}
	target := ""
	for _, a := range pv.Assets {
		if a.SourceAssetID == asset.AssetID && a.SHA256 == asset.SHA256 {
			target = a.AssetID
		}
	}
	if target == "" {
		return domain.E("not_found", "固定PNG原件缺失")
	}
	if e = x.brandProof(target, asset.SHA256); e != nil {
		return e
	}
	board := domain.DecodeRow(ent["properties"])
	els, _ := board["elements"].([]any)
	for _, v := range els {
		if domain.String(domain.DecodeRow(v), "id") == lid {
			return domain.E("already_exists", "图层身份已存在")
		}
	}
	w := domain.Number(r, "width")
	ref := domain.BrandLayerRef{KitID: pin.KitID, RevisionID: pv.RevisionID, RevisionHash: pv.Hash, VariantID: logo.ID, SourceAssetID: asset.AssetID, AssetID: target, SHA256: asset.SHA256}
	layer := domain.Row{"id": lid, "type": "image", "x": r["x"], "y": r["y"], "width": w, "height": w * float64(asset.Height) / float64(asset.Width), "opacity": 1, "rotation": 0, "assetId": target, "url": "/api/v1/assets/" + target + "/file", "brandRef": asRow(ref)}
	if e = domain.BrandGeometry(*logo, asset, layer, board); e != nil {
		return e
	}
	board["elements"] = append(els, map[string]any(layer))
	if e = domain.ValidateEntityProperties("design", board); e != nil {
		return e
	}
	return x.update("entity", ent, domain.Row{"properties": board})
}

// All writes to design properties, including merge/undo/import, validate the
// frozen brand source. Removing a layer is allowed; stripping its source is not.
func (x *commandTx) guardBrandLayers() error {
	for _, change := range x.changes {
		if change.ResourceType != "entity" || change.After == nil {
			continue
		}
		oldp := domain.DecodeRow(change.Before["properties"])
		p := domain.DecodeRow(change.After["properties"])
		els, _ := p["elements"].([]any)
		old, _ := oldp["elements"].([]any)
		before := map[string]domain.Row{}
		for _, v := range old {
			r := domain.DecodeRow(v)
			before[domain.String(r, "id")] = r
		}
		for _, v := range els {
			l := domain.DecodeRow(v)
			prior := before[domain.String(l, "id")]
			if prior["brandRef"] != nil && !reflect.DeepEqual(prior["brandRef"], l["brandRef"]) {
				return domain.E("brand_source_locked", "品牌图层来源不能被普通属性修改；删除图层或明确加入另一版本")
			}
			if l["brandRef"] == nil {
				continue
			}
			if prior["brandRef"] == nil && (x.c.Type == "entity.create" || x.c.Type == "entity.update") && !productVisualBrandPlacementAllowed(x, change.ResourceID, l) {
				return domain.E("brand_source_locked", "新增品牌图层需使用明确采用入口")
			}
			var ref domain.BrandLayerRef
			if e := strictValue(l["brandRef"], &ref); e != nil {
				return e
			}
			rr, e := rows(x.ctx, x.tx, `SELECT to_jsonb(p) FROM project_brand_kit_pins p WHERE project_id=$1 AND branch_id=$2 AND kit_id=$3`, x.c.ProjectID, change.After["branch_id"], ref.KitID)
			if e != nil {
				return e
			}
			if len(rr) != 1 {
				return domain.E("brand_source_locked", "品牌图层缺少项目固定版本")
			}
			pin, e := brandPin(rr[0])
			if e != nil {
				return e
			}
			valid := false
			for _, pv := range pin.Versions {
				if pv.RevisionID != ref.RevisionID || pv.Hash != ref.RevisionHash {
					continue
				}
				if domain.BrandHash(pv.Body) != pv.Hash {
					return domain.E("checksum_mismatch", "固定品牌规则校验失败")
				}
				for _, logo := range pv.Body.Logos {
					if logo.ID != ref.VariantID {
						continue
					}
					a, e := domain.BrandComposition(logo)
					if e != nil {
						return e
					}
					for _, local := range pv.Assets {
						if local.SourceAssetID == a.AssetID && local.AssetID == ref.AssetID && local.SHA256 == a.SHA256 && ref.SHA256 == a.SHA256 && ref.SourceAssetID == a.AssetID {
							valid = true
							if l["assetId"] != local.AssetID || l["url"] != "/api/v1/assets/"+local.AssetID+"/file" {
								return domain.E("brand_source_locked", "品牌层必须解析固定原件")
							}
							asset, e := one(x.ctx, x.tx, "assets", local.AssetID, x.c.ProjectID, false)
							if e != nil {
								return e
							}
							if asset["sha256"] != a.SHA256 {
								return domain.E("checksum_mismatch", "标识原件校验失败")
							}
							if e = domain.BrandGeometry(logo, a, l, p); e != nil {
								return e
							}
						}
					}
				}
			}
			if !valid {
				return domain.E("brand_source_locked", "品牌图层与固定原件/变体不符")
			}
		}
	}
	return nil
}
func (s *Store) BrandKits(ctx context.Context, p Principal, project, branch string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	kits, e := rows(ctx, s.Pool, `SELECT to_jsonb(k)||jsonb_build_object('source_project_name',p.name,'source_project_status',p.status) FROM brand_kits k JOIN projects p ON p.id=k.project_id WHERE k.workspace_id=$1 ORDER BY k.created_at,k.id LIMIT 201`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	if len(kits) > 200 {
		return nil, domain.E("snapshot_limit", "品牌目录超过200项，请缩小工作区范围")
	}
	for _, k := range kits {
		d, e := brandBody(k)
		if e != nil {
			return nil, e
		}
		k["draft_hash"] = domain.BrandHash(d)
	}
	revs, e := rows(ctx, s.Pool, `SELECT to_jsonb(r) FROM brand_kit_revisions r WHERE workspace_id=$1 ORDER BY kit_id,number DESC LIMIT 2001`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	if len(revs) > 2000 {
		return nil, domain.E("snapshot_limit", "品牌版本超过当前目录上限")
	}
	pins, e := rows(ctx, s.Pool, `SELECT to_jsonb(p) FROM project_brand_kit_pins p WHERE project_id=$1 AND branch_id=$2 ORDER BY id`, project, branch)
	if e != nil {
		return nil, e
	}
	conv := func(rr []domain.Row) []domain.Row {
		out := []domain.Row{}
		for _, r := range rr {
			out = append(out, API(r))
		}
		return out
	}
	return domain.Row{"kits": conv(kits), "revisions": conv(revs), "pins": conv(pins)}, nil
}
func (s *Store) BrandImpact(ctx context.Context, p Principal, project, branch, kitID, rid string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	kit, rev, e := brandSource(ctx, s.Pool, p.WorkspaceID, kitID, rid)
	if e != nil {
		return nil, e
	}
	v, e := brandImpact(ctx, s.Pool, project, branch, kitID, rid)
	if e != nil {
		return nil, e
	}
	v["target"] = API(rev)
	v["sourceArchived"] = kit["archived"] == true || kit["project_status"] == "archived"
	projects, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('projectId',p.id,'projectName',p.name,'branchId',k.branch_id,'pinId',k.id,'currentRevisionId',k.document->>'currentRevisionId','pinRevision',k.revision) FROM project_brand_kit_pins k JOIN projects p ON p.id=k.project_id WHERE k.workspace_id=$1 AND k.kit_id=$2 ORDER BY p.name,k.branch_id`, p.WorkspaceID, kitID)
	if e != nil {
		return nil, e
	}
	v["projects"] = projects
	return v, nil
}
func (s *Store) BrandCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "命令身份无效")
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	var b []byte
	var kind string
	e := s.Pool.QueryRow(ctx, `SELECT type,result FROM commands WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND workspace_id=$4 AND type LIKE 'brandKit.%'`, id, project, branch, p.WorkspaceID).Scan(&kind, &b)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未找到此原命令回执；不代表请求未送达")
	}
	if e != nil {
		return nil, e
	}
	var result any
	if e = json.Unmarshal(b, &result); e != nil {
		return nil, e
	}
	return domain.Row{"commandId": id, "type": kind, "result": result}, nil
}
func ValidateBrandPins(pp []domain.Row, assets []domain.Row) error {
	known := map[string]domain.Row{}
	for _, a := range assets {
		known[domain.String(a, "id")] = a
	}
	for _, p := range pp {
		pin, e := brandPin(p)
		if e != nil {
			return e
		}
		if pin.Version != 1 || !domain.ValidID(pin.KitID) || !domain.ValidID(pin.SourceWorkspaceID) || domain.String(p, "kitId") != pin.KitID || len(pin.Versions) < 1 || len(pin.Versions) > 100 {
			return domain.E("invalid_archive", "品牌固定版本集合无效")
		}
		found := false
		seen := map[string]bool{}
		for _, pv := range pin.Versions {
			if seen[pv.RevisionID] || !domain.ValidID(pv.RevisionID) || !domain.ValidID(pv.SourceProjectID) || domain.ValidateBrand(pv.Body) != nil || domain.BrandHash(pv.Body) != pv.Hash || len(pv.Assets) != len(brandAssets(pv.Body)) {
				return domain.E("invalid_archive", "固定品牌版本内容校验失败")
			}
			seen[pv.RevisionID] = true
			found = found || pv.RevisionID == pin.CurrentRevisionID
			seenSource := map[string]bool{}
			for _, m := range pv.Assets {
				if seenSource[m.SourceAssetID] {
					return domain.E("invalid_archive", "固定原件映射重复")
				}
				seenSource[m.SourceAssetID] = true
			}
			for _, a := range brandAssets(pv.Body) {
				if a.ProjectID != pv.SourceProjectID {
					return domain.E("invalid_archive", "固定原件来源项目与发布版本不符")
				}
				matched := false
				for _, m := range pv.Assets {
					r := known[m.AssetID]
					if domain.ValidID(m.AssetID) && m.SourceAssetID == a.AssetID && m.SHA256 == a.SHA256 && r["sha256"] == a.SHA256 && r["mimeType"] == a.MIME && int64(domain.Number(r, "size")) == a.Bytes && int(domain.Number(r, "width")) == a.Width && int(domain.Number(r, "height")) == a.Height {
						matched = true
					}
				}
				if !matched {
					return domain.E("invalid_archive", "品牌原件未包含在项目包中")
				}
			}
		}
		if !found {
			return domain.E("invalid_archive", "当前品牌版本缺失")
		}
	}
	return nil
}
func (x *commandTx) importBrandPins(rr []domain.Row, ids map[string]string) error {
	for _, r := range rr {
		pin, e := brandPin(r)
		if e != nil {
			return e
		}
		pin.SourceAudit = true
		for i := range pin.Versions {
			for j := range pin.Versions[i].Assets {
				old := pin.Versions[i].Assets[j].AssetID
				pin.Versions[i].Assets[j].AssetID = ids[old]
			}
		}
		if e = x.insert("brandKitPin", domain.Row{"id": ids[domain.String(r, "id")], "kit_id": pin.KitID, "document": asRow(pin)}); e != nil {
			return e
		}
	}
	return nil
}
func BrandAssetURL(id string) string { return fmt.Sprintf("/api/v1/assets/%s/file", id) }
