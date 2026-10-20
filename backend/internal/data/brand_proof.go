package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
)

type brandProofKey struct{}

func (s *Store) ExecuteBrand(ctx context.Context, p Principal, c domain.Command, proof map[string]string) (domain.Result, error) {
	return s.Execute(context.WithValue(ctx, brandProofKey{}, proof), p, c)
}
func (x *commandTx) brandProof(id, hash string) error {
	// Read-only lease inspection always rolls the command transaction back.
	if _, ok := x.ctx.Value(leaseInspectionKey{}).(*leaseInspection); ok {
		return nil
	}
	proof, _ := x.ctx.Value(brandProofKey{}).(map[string]string)
	if proof[id] != hash {
		return domain.E("source_unverified", "品牌原件须通过鉴权与真实字节校验入口")
	}
	return nil
}

// This read collects candidates only. The transaction checks scope, CAS and
// exact immutable asset identity again before accepting the verified hashes.
func (s *Store) BrandCommandAssets(ctx context.Context, p Principal, c domain.Command) ([]domain.BrandAssetRef, error) {
	if e := s.CheckProject(ctx, p, c.ProjectID); e != nil {
		return nil, e
	}
	var r domain.Row
	if e := json.Unmarshal(c.Payload, &r); e != nil {
		return nil, e
	}
	var row domain.Row
	var e error
	switch c.Type {
	case "brandKit.create", "brandKit.save":
		row = r
	case "brandKit.publish":
		row, e = one(ctx, s.Pool, "brand_kits", domain.String(r, "id"), c.ProjectID, false)
	case "brandKit.pin":
		_, row, e = brandSource(ctx, s.Pool, p.WorkspaceID, domain.String(r, "kitId"), domain.String(r, "revisionId"))
	case "brandKit.place":
		row, e = one(ctx, s.Pool, "project_brand_kit_pins", domain.String(r, "pinId"), c.ProjectID, false)
		if e != nil {
			return nil, e
		}
		pin, e := brandPin(row)
		if e != nil {
			return nil, e
		}
		out := []domain.BrandAssetRef{}
		for _, pv := range pin.Versions {
			if pv.RevisionID == domain.String(r, "revisionId") {
				for _, a := range brandAssets(pv.Body) {
					for _, m := range pv.Assets {
						if m.SourceAssetID == a.AssetID {
							a.AssetID = m.AssetID
							a.ProjectID = c.ProjectID
							out = append(out, a)
						}
					}
				}
			}
		}
		return out, nil
	case "brandKit.archive":
		return nil, nil
	default:
		return nil, domain.E("invalid_argument", "此入口只接受品牌母版命令")
	}
	if e != nil {
		return nil, e
	}
	d, e := brandBody(row)
	if e != nil {
		return nil, e
	}
	if e = domain.ValidateBrand(d); e != nil {
		return nil, e
	}
	return brandAssets(d), nil
}
