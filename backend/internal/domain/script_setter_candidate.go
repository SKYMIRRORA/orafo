package domain

// ScriptSetterCandidate is the complete proposal allowed across the ordinary
// script's atomic write boundary. Incomplete replies remain in their original
// Run; missing/null fields, duplicate keys and invalid Unicode are not repaired
// into a canonical proposal by encoding/json's permissive defaults.
type ScriptSetterCandidate struct {
	Reply    string   `json:"reply"`
	Document *string  `json:"document"`
	Issues   []string `json:"issues"`
}

func (v *ScriptSetterCandidate) UnmarshalJSON(raw []byte) error {
	if len(raw) > 128000 {
		return E("invalid_argument", "剧本候选 JSON 超出大小限制")
	}
	type plain ScriptSetterCandidate
	return decodeTextRevisionObject(raw, (*plain)(v), []string{"reply", "document", "issues"}, nil)
}
