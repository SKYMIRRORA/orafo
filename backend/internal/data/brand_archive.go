package data

import "orafo/internal/domain"

// Workspace masters are exported from their owning branch. An imported master
// becomes a new editable draft; historical publication is provenance, not a new
// approval in the destination workspace.
func ValidateBrandArchive(s domain.Snapshot) error {
	assets := map[string]domain.Row{}
	for _, a := range s.Assets {
		assets[domain.String(a, "id")] = a
	}
	kits := map[string]domain.Row{}
	check := func(r domain.Row) error {
		d, e := brandBody(r)
		if e != nil {
			return e
		}
		if e = domain.ValidateBrand(d); e != nil {
			return e
		}
		for _, a := range brandAssets(d) {
			x := assets[a.AssetID]
			if a.ProjectID != s.Project.ID || x["sha256"] != a.SHA256 || x["mimeType"] != a.MIME || int64(domain.Number(x, "size")) != a.Bytes || int(domain.Number(x, "width")) != a.Width || int(domain.Number(x, "height")) != a.Height {
				return domain.E("invalid_archive", "品牌母版原件与项目包不符")
			}
		}
		return nil
	}
	for _, k := range s.BrandKits {
		if e := check(k); e != nil {
			return e
		}
		kits[domain.String(k, "id")] = k
	}
	revs := map[string]domain.Row{}
	for _, r := range s.BrandKitRevisions {
		if kits[domain.String(r, "kitId")] == nil {
			return domain.E("invalid_archive", "发布版本缺少品牌母版")
		}
		if e := check(r); e != nil {
			return e
		}
		d, _ := brandBody(r)
		if domain.BrandHash(d) != domain.String(r, "bodyHash") || domain.Number(r, "number") < 1 {
			return domain.E("invalid_archive", "品牌发布版本校验失败")
		}
		revs[domain.String(r, "id")] = r
	}
	for _, k := range s.BrandKits {
		if id := domain.String(k, "publishedId"); id != "" && revs[id]["kitId"] != k["id"] {
			return domain.E("invalid_archive", "品牌当前发布指向错误")
		}
	}
	return nil
}
func (x *commandTx) importBrandKits(s domain.Snapshot, ids map[string]string) error {
	for _, k := range s.BrandKits {
		d, e := brandBody(k)
		if e != nil {
			return e
		}
		remap := func(a *domain.BrandAssetRef) { a.AssetID = ids[a.AssetID]; a.ProjectID = x.c.ProjectID }
		for i := range d.Logos {
			remap(&d.Logos[i].Original)
			if d.Logos[i].Composition != nil {
				remap(d.Logos[i].Composition)
			}
		}
		history := []domain.Row{}
		for _, r := range s.BrandKitRevisions {
			if r["kitId"] == k["id"] {
				history = append(history, r)
			}
		}
		audit := domain.Row{"policy": "Historical provenance only; no new publication", "sourceKit": k, "sourceRevisions": history}
		if e = x.insert("brandKit", domain.Row{"id": ids[domain.String(k, "id")], "name": k["name"], "document": asRow(d), "source_audit": audit, "archived": false}); e != nil {
			return e
		}
	}
	return nil
}
