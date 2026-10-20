package data

import "orafo/internal/domain"

func (x *commandTx) filmContinuityRefs(value any) error {
	refs := domain.FilmContinuityEntityReferences(value)
	var scene domain.Row
	for id, kind := range refs {
		entity, e := x.load("entity", id, false)
		if e != nil {
			return e
		}
		if domain.String(entity, "type") != kind {
			return domain.E("scope_mismatch", "filmContinuity 必须引用当前分支真实角色和场景")
		}
		if kind == "location" {
			scene = entity
		}
	}
	if domain.String(domain.DecodeRow(value), "kind") == "shot" {
		return domain.ValidateFilmContinuityScene(value, domain.DecodeRow(scene["properties"])["filmContinuity"])
	}
	return nil
}
