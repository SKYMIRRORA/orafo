package harness

import (
	"io/fs"
	"orafo/internal/domain"
	"orafo/skills"
)

// A real installed source, distinct from the retained non-executable 0.1.0
// declaration. The package's pinned bytes are validated before publication.
func builtinStoryShortV020() Skill {
	p, e := skills.StoryShortV020()
	if e != nil {
		panic(e)
	}
	instructions, e := fs.ReadFile(skills.StoryShortV020FS(), "SKILL.md")
	if e != nil {
		panic(e)
	}
	return Skill{ID: p.Metadata.ID, Version: p.Metadata.Version, Title: p.Metadata.Title, Description: p.Metadata.Description, Status: "published", Instructions: string(instructions), WhenNotToUse: p.Metadata.WhenNotToUse, Inputs: []Variable{}, RequiredInputs: []string{}, Capabilities: append([]string{}, p.Metadata.RequiredCapabilities...), Tools: []string{}, Outputs: []string{"reviewed-script", "reviewed-directions", "reviewed-shot-coverage", "reviewed-timeline", "fixed-delivery-package"}, Checks: []string{"exact-source", "human-review-each-group", "actual-media-bytes", "fixed-delivery-package"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Story: &domain.StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: p.ManifestSHA256, MaxShots: 36, Stages: domain.StoryMethodStageDefinitionsV1()}}}
}
