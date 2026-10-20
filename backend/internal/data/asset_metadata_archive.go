package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

func assetMetadataArchiveValues(row domain.Row) (domain.AssetMetadataValues, error) {
	var v domain.AssetMetadataValues
	b, e := json.Marshal(row)
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(b, &v); e != nil {
		return v, domain.E("invalid_archive", "素材资料字段类型无效")
	}
	if e = domain.ValidateAssetMetadata(v); e != nil {
		return v, e
	}
	return v, nil
}

func validateAssetMetadataArchive(v domain.Snapshot, kinds map[string]string) error {
	seen := map[string]bool{}
	for _, m := range v.AssetMetadata {
		id := domain.String(m, "assetId")
		if kinds[id] != "asset" || seen[id] {
			return domain.E("invalid_archive", "素材资料引用无效、跨类型或重复")
		}
		seen[id] = true
		if domain.Number(m, "revision") < 1 {
			return domain.E("invalid_archive", "素材资料版本无效")
		}
		if _, e := assetMetadataArchiveValues(m); e != nil {
			return e
		}
	}
	return nil
}
func (x *commandTx) importAssetMetadata(v domain.Snapshot, ids map[string]string) error {
	byAsset := map[string]domain.Row{}
	for _, m := range v.AssetMetadata {
		byAsset[domain.String(m, "assetId")] = m
	}
	for _, a := range v.Assets {
		old := domain.String(a, "id")
		m := byAsset[old]
		values := domain.AssetMetadataValues{DisplayName: domain.String(a, "name"), Tags: []string{}, Purpose: ""}
		r := domain.Row{"asset_id": ids[old]}
		if m != nil {
			var e error
			values, e = assetMetadataArchiveValues(m)
			if e != nil {
				return e
			}
			r["id"] = ids[domain.String(m, "id")]
		}
		r["display_name"], r["tags"], r["purpose"], r["field_writes"] = values.DisplayName, values.Tags, values.Purpose, domain.Row{}
		if e := x.insert("assetMetadata", r); e != nil {
			return e
		}
	}
	return nil
}
