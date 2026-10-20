package domain

type CharacterMethodPackageRequestV1 struct {
	Action                 CharacterMethodActionV1 `json:"action"`
	Name                   string                  `json:"name"`
	Version                string                  `json:"version"`
	ExpectedManifestDigest string                  `json:"expectedManifestDigest"`
}

func (v CharacterMethodPackageRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !boundedCharacterText(v.Name, 100) || !characterPackageVersion.MatchString(v.Version) || !ValidSHA256(v.ExpectedManifestDigest) {
		return E("character_method_package_invalid", "请明确包名、固定语义版本和已核对清单摘要")
	}
	return nil
}
func (v *CharacterMethodPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodPackageRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "name", "version", "expectedManifestDigest"}); e != nil {
		return e
	}
	*v = CharacterMethodPackageRequestV1(p)
	return v.Validate()
}
