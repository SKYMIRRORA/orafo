package domain

type TextRevisionSpeechOwner struct {
	DocumentID    string `json:"documentId"`
	OwnerEntityID string `json:"ownerEntityId"`
	Label         string `json:"label"`
}

// DecodeTextRevisionObjectStrict applies the existing text contract's exact-key,
// duplicate-key and Unicode checks to an adjacent typed runtime contract.
func DecodeTextRevisionObjectStrict(raw []byte, out any, required, optional []string) error {
	return decodeTextRevisionObject(raw, out, required, optional)
}

// NormalizeTextRevisionSelection validates only identity and target structure.
// The data resolver must supply authorized sources in the caller's transaction.
func NormalizeTextRevisionSelection(scope TextRevisionScope) (TextRevisionScope, error) {
	return normalizedTextRevisionScope(scope)
}

func ValidateTextRevisionSelectionSource(source TextRevisionSource, scope TextRevisionScope) error {
	return validateTextRevisionSource(source, scope)
}
