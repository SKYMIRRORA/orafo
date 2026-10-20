package skills

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"orafo/internal/domain"
	"path"
	"reflect"
	"unicode/utf8"
)

//go:embed narration-caption
var narrationResources embed.FS

const NarrationCaptionManifestSHA256 = "97954f4e267fcab4a20ceb44d667a26b4763ec2a74355ad85335bd60daad5e74"

type NarrationMetadata struct {
	SchemaVersion         int                                       `json:"schemaVersion"`
	ID                    string                                    `json:"id"`
	Version               string                                    `json:"version"`
	Title                 string                                    `json:"title"`
	Status                string                                    `json:"status"`
	Description           string                                    `json:"description"`
	WhenToUse             []string                                  `json:"whenToUse"`
	WhenNotToUse          []string                                  `json:"whenNotToUse"`
	RequiredCapabilities  []string                                  `json:"requiredCapabilities"`
	OutputKind            string                                    `json:"outputKind"`
	MaxSentences          int                                       `json:"maxSentences"`
	MaxSourceMilliseconds int64                                     `json:"maxSourceMilliseconds"`
	Stages                []domain.NarrationMethodStageDefinitionV1 `json:"stages"`
	InputSchema           string                                    `json:"inputSchema"`
	OutputSchema          string                                    `json:"outputSchema"`
	ActionSchema          string                                    `json:"actionSchema"`
}
type NarrationPackage struct {
	Manifest       Manifest
	ManifestSHA256 string
	Metadata       NarrationMetadata
	Definition     domain.NarrationMethodExecutionV1
}

func NarrationCaptionFS() fs.FS {
	sub, e := fs.Sub(narrationResources, "narration-caption")
	if e != nil {
		panic(e)
	}
	return sub
}
func NarrationCaption() (NarrationPackage, error) {
	return ValidateNarrationCaption(NarrationCaptionFS())
}

// The embedded manifest is a release-owned trust anchor, never an authority
// supplied by the caller. This loader neither installs nor executes a method.
func ValidateNarrationCaption(source fs.FS) (NarrationPackage, error) {
	var out NarrationPackage
	bad := func(reason string) (NarrationPackage, error) {
		return out, fmt.Errorf("invalid narration method package: %s", reason)
	}
	raw, e := fs.ReadFile(source, "manifest.json")
	if e != nil {
		return out, e
	}
	if hash(raw) != NarrationCaptionManifestSHA256 {
		return bad("manifest changed")
	}
	if e = strictJSON(raw, &out.Manifest); e != nil {
		return out, e
	}
	m := out.Manifest
	if m.SchemaVersion != 1 || m.ID != "orafo.narration-caption" || m.Version != "1.0.0" || len(m.Files) != 14 {
		return bad("identity")
	}
	listed := map[string]bool{"manifest.json": true}
	previous := ""
	var total int64
	for _, r := range m.Files {
		if !canonicalPath(r.Path) || listed[r.Path] || r.Path <= previous || r.Bytes < 1 || r.Bytes > 8<<20 || !domain.ValidSHA256(r.SHA256) {
			return bad("resource identity")
		}
		previous = r.Path
		listed[r.Path] = true
		total += r.Bytes
		if total > 8<<20 {
			return bad("resource limit")
		}
		info, e := fs.Stat(source, r.Path)
		if e != nil || !info.Mode().IsRegular() {
			return bad("non-regular resource")
		}
		b, e := fs.ReadFile(source, r.Path)
		if e != nil {
			return out, e
		}
		if int64(len(b)) != r.Bytes || hash(b) != r.SHA256 || !utf8.Valid(b) {
			return bad("resource bytes")
		}
		if path.Ext(r.Path) == ".json" && !json.Valid(b) {
			return bad("JSON resource")
		}
	}
	if e = fs.WalkDir(source, ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if p == "." {
			return nil
		}
		if !canonicalPath(p) || d.Type()&fs.ModeSymlink != 0 || (!d.IsDir() && !listed[p]) {
			return fmt.Errorf("unlisted or unsafe resource %s", p)
		}
		return nil
	}); e != nil {
		return out, e
	}
	raw, e = fs.ReadFile(source, "skill.yaml")
	if e != nil {
		return out, e
	}
	// This version deliberately uses JSON, a strict YAML subset, to eliminate
	// implicit scalar coercions in immutable method metadata.
	if e = strictJSON(raw, &out.Metadata); e != nil {
		return out, e
	}
	v := out.Metadata
	if v.SchemaVersion != 1 || v.ID != m.ID || v.Version != m.Version || v.Status != "published" || v.Title == "" || v.Description == "" || len(v.WhenToUse) == 0 || len(v.WhenNotToUse) == 0 || !reflect.DeepEqual(v.RequiredCapabilities, []string{"audio.tts", "audio.asr"}) {
		return bad("declaration")
	}
	for _, p := range []string{v.InputSchema, v.OutputSchema, v.ActionSchema, "SKILL.md"} {
		if !listed[p] {
			return bad("missing declared resource")
		}
	}
	out.ManifestSHA256 = NarrationCaptionManifestSHA256
	out.Definition = domain.NarrationMethodExecutionV1{SchemaVersion: 1, Kind: "narration-caption", Adapter: domain.NarrationMethodProfileV1, PackageSHA256: out.ManifestSHA256, MaxSentences: v.MaxSentences, MaxSourceMilliseconds: v.MaxSourceMilliseconds, OutputKind: v.OutputKind, Stages: v.Stages}
	if e = out.Definition.Validate(); e != nil {
		return out, e
	}
	return out, nil
}
