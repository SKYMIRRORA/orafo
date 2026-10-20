package domain

// A published, human-reviewed derived image is distinct from the identity's
// original source plate. Only the package reuse command can create this pin.
type CharacterMethodReferencePinV1 struct {
	SchemaVersion  int    `json:"schemaVersion"`
	PackageID      string `json:"packageId"`
	ManifestDigest string `json:"manifestDigest"`
}
