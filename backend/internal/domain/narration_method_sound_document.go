package domain

// NarrationSoundDocumentV1 is empty only for a preserve-audio mix. It is not
// a Film reference: the original-media path has no speech document.
type NarrationSoundDocumentV1 struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}

func (v *NarrationSoundDocumentV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSoundDocumentV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"id", "revision"}); e != nil {
		return e
	}
	if !(p.ID == "" && p.Revision == 0) && (!ValidProjectRecipeID(p.ID) || p.Revision < 1) {
		return E("NARRATION_SOUND_INVALID", "声音文稿引用不完整")
	}
	*v = NarrationSoundDocumentV1(p)
	return nil
}
