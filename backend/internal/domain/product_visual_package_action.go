package domain

type ProductVisualPackageRequestV1 struct {
	Action  ProductVisualActionV1 `json:"action"`
	Name    string                `json:"name"`
	Version string                `json:"version"`
}

func (v ProductVisualPackageRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !productVisualText(v.Name, 1, 120) || !productVisualVersion.MatchString(v.Version) {
		return E("product_visual_package_invalid", "包需要名称与明确语义版本")
	}
	return nil
}
func (v *ProductVisualPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualPackageRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "name", "version"}); e != nil {
		return e
	}
	*v = ProductVisualPackageRequestV1(p)
	return nil
}

type ProductVisualPackagePreviewV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	Request       ProductVisualPackageRequestV1  `json:"request"`
	Manifest      ProductVisualPackageManifestV1 `json:"manifest"`
	ArchiveSHA256 string                         `json:"archiveSha256"`
	ArchiveBytes  int64                          `json:"archiveBytes"`
	Digest        string                         `json:"digest"`
}

func ProductVisualPackagePreviewDigest(v ProductVisualPackagePreviewV1) string {
	v.Digest = ""
	return ProductVisualHash(v)
}

type PublishProductVisualPackageV1 struct {
	Request               ProductVisualPackageRequestV1 `json:"request"`
	ExpectedPreviewDigest string                        `json:"expectedPreviewDigest"`
}

func (v *PublishProductVisualPackageV1) UnmarshalJSON(raw []byte) error {
	type plain PublishProductVisualPackageV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"request", "expectedPreviewDigest"}); e != nil {
		return e
	}
	*v = PublishProductVisualPackageV1(p)
	return nil
}
