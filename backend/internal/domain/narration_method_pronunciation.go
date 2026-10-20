package domain

// Pronunciation is a branch-wide dictionary. The request pins its actual
// revision; the server resolves the existing ID or derives the first one.
// No per-sentence dictionary scope is implied by this operation.
type NarrationPronunciationEditV1 struct {
	DictionaryRevision int64                      `json:"dictionaryRevision"`
	Entry              *PronunciationEntryVersion `json:"entry,omitempty"`
	TermID             string                     `json:"termId,omitempty"`
	Confirmed          bool                       `json:"confirmed"`
}

func (v NarrationPronunciationEditV1) Validate(kind string) error {
	if v.DictionaryRevision < 0 || !v.Confirmed {
		return E("narration_action_invalid", "请确认发音词典会应用于当前分支，并保留原修订")
	}
	switch kind {
	case "pronunciation-save":
		if v.Entry == nil || v.TermID != "" || v.Entry.Version != 0 || v.Entry.Adapter != PronunciationPlainText || v.Entry.Replacement == "" {
			return E("narration_action_invalid", "请填写明确的送读文字替换")
		}
		e := *v.Entry
		e.Version = 1
		return ValidatePronunciationRule(e)
	case "pronunciation-withdraw":
		if v.Entry != nil || !ValidProjectRecipeID(v.TermID) || v.DictionaryRevision < 1 {
			return E("narration_action_invalid", "请保留要停用的原词条与词典修订")
		}
		return nil
	}
	return E("narration_action_invalid", "不支持此发音词典操作")
}

func (v *NarrationPronunciationEditV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationPronunciationEditV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"dictionaryRevision", "confirmed"}, []string{"entry", "termId"}); e != nil {
		return e
	}
	*v = NarrationPronunciationEditV1(p)
	return nil
}

type NarrationPronunciationDocumentImpactV1 struct {
	DocumentID       string   `json:"documentId"`
	EntityID         string   `json:"entityId"`
	Title            string   `json:"title"`
	RevisionBefore   int64    `json:"revisionBefore"`
	RevisionAfter    int64    `json:"revisionAfter"`
	ReviewSegmentIDs []string `json:"reviewSegmentIds"`
}

type NarrationPronunciationImpactV1 struct {
	BranchID     string                                   `json:"branchId"`
	DictionaryID string                                   `json:"dictionaryId"`
	Documents    []NarrationPronunciationDocumentImpactV1 `json:"documents"`
}
