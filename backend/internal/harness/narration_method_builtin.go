package harness

import (
	"io/fs"
	"orafo/internal/domain"
	"orafo/skills"
)

func builtinNarrationCaptionV1() Skill {
	p, e := skills.NarrationCaption()
	if e != nil {
		panic(e)
	}
	raw, e := fs.ReadFile(skills.NarrationCaptionFS(), "SKILL.md")
	if e != nil {
		panic(e)
	}
	return Skill{ID: p.Metadata.ID, Version: p.Metadata.Version, Title: p.Metadata.Title, Description: p.Metadata.Description, Status: "published", Instructions: string(raw), WhenNotToUse: p.Metadata.WhenNotToUse, Inputs: []Variable{}, RequiredInputs: []string{}, Capabilities: append([]string{}, narrationMethodCapabilities...), Tools: []string{}, Outputs: append([]string{}, narrationMethodOutputs...), Checks: []string{"exact-frozen-source", "human-reading-and-audition", "actual-audio-and-alignment", "fixed-audio-subtitle-package"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "narration-caption", Narration: &p.Definition}}
}
