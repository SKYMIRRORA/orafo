package harness

import "orafo/internal/domain"

type TextRevisionSourceView struct {
	Target        domain.TextRevisionTarget `json:"target"`
	Revision      int64                     `json:"revision"`
	Before        string                    `json:"before"`
	BeforeSHA256  string                    `json:"beforeSHA256"`
	Label         string                    `json:"label"`
	Location      string                    `json:"location"`
	OwnerEntityID string                    `json:"ownerEntityId,omitempty"`
}
type TextRevisionSpeechSourceView struct {
	Target        domain.SpeechRevisionTarget `json:"target"`
	Revision      int64                       `json:"revision"`
	OwnerEntityID string                      `json:"ownerEntityId"`
	Label         string                      `json:"label"`
	LinkedTargets []domain.TextRevisionTarget `json:"linkedTargets"`
}
type TextRevisionSelectionView struct {
	Kind          string                         `json:"kind"`
	SchemaVersion int                            `json:"schemaVersion"`
	Scope         domain.TextRevisionScope       `json:"scope"`
	Request       CreateTextRevisionRunRequest   `json:"request"`
	Digest        string                         `json:"digest"`
	Sources       []TextRevisionSourceView       `json:"sources"`
	SpeechSources []TextRevisionSpeechSourceView `json:"speechSources"`
}

func textRevisionSelectionView(f TextRevisionSelectionV1) TextRevisionSelectionView {
	v := TextRevisionSelectionView{Kind: f.Kind, SchemaVersion: f.SchemaVersion, Scope: f.Scope, Request: f.Request, Digest: f.Digest, Sources: []TextRevisionSourceView{}, SpeechSources: []TextRevisionSpeechSourceView{}}
	for _, s := range f.Sources {
		v.Sources = append(v.Sources, TextRevisionSourceView{Target: s.Target, Revision: s.Revision, Before: s.Text, BeforeSHA256: domain.ScriptHash(s.Text), Label: s.Label, Location: s.Location, OwnerEntityID: s.OwnerEntityID})
	}
	for _, s := range f.SpeechSources {
		owner := domain.TextRevisionSpeechOwner{}
		for _, o := range f.SpeechOwners {
			if o.DocumentID == s.Target.DocumentID {
				owner = o
				break
			}
		}
		v.SpeechSources = append(v.SpeechSources, TextRevisionSpeechSourceView{Target: s.Target, Revision: s.Revision, OwnerEntityID: owner.OwnerEntityID, Label: owner.Label, LinkedTargets: s.LinkedTargets})
	}
	return v
}
