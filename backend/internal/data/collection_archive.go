package data

import (
	"github.com/google/uuid"
	"orafo/internal/domain"
)

func validateCollectionArchive(v domain.Snapshot, kinds map[string]string) error {
	for _, r := range v.Collections {
		def, e := collectionDefinition(r)
		if e != nil {
			return e
		}
		if !in(domain.String(r, "status"), "active", "archived") {
			return domain.E("invalid_archive", "集合状态不正确")
		}
		for _, ids := range [][]string{def.PinnedIDs, def.ExcludedIDs, def.Order} {
			for _, id := range ids {
				if def.MemberKind == "asset" {
					if kinds[id] != "asset" {
						return domain.E("invalid_archive", "素材集合引用必须是此工程包的原件")
					}
					continue
				}
				if kind := kinds[id]; kind != "" && kind != "entity" {
					return domain.E("invalid_archive", "集合只能引用作品对象，不能引用素材或其他集合")
				}
			}
		}
	}
	return nil
}
func (x *commandTx) importCollections(list []domain.Row, ids map[string]string) error {
	for _, r := range list {
		def, e := collectionDefinition(r)
		if e != nil {
			return e
		}
		for _, refs := range [][]string{def.PinnedIDs, def.ExcludedIDs, def.Order} {
			for i, id := range refs {
				mapped := ids[id]
				if mapped == "" {
					mapped = uuid.NewSHA1(uuid.NameSpaceURL, []byte(x.c.ProjectID+":missing-collection-entity:"+id)).String()
					ids[id] = mapped
				}
				refs[i] = mapped
			}
		}
		if e = x.insert("creativeCollection", domain.Row{"id": ids[domain.String(r, "id")], "definition": domain.DecodeRow(def), "status": r["status"]}); e != nil {
			return e
		}
	}
	return nil
}
