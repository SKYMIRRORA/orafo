// Package skills validates immutable, declarative ORAFO method resources.
// Loading this package does not install a method or grant execution authority.
package skills

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

//go:embed story-short
var resources embed.FS

const StoryShortManifestSHA256 = "9da9535561eb2f5d4f6d4c615739ec9f16b121ba2d9bf1675619bcbe4578ad56"

type Resource struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}
type Manifest struct {
	SchemaVersion int        `json:"schemaVersion"`
	ID            string     `json:"id"`
	Version       string     `json:"version"`
	Files         []Resource `json:"files"`
}
type Stage struct {
	ID                  string   `yaml:"id" json:"id"`
	Title               string   `yaml:"title" json:"title"`
	Adapter             string   `yaml:"adapter" json:"adapter"`
	Output              string   `yaml:"output" json:"output"`
	DependsOn           []string `yaml:"dependsOn" json:"dependsOn"`
	RequiresHumanReview bool     `yaml:"requiresHumanReview" json:"requiresHumanReview"`
}
type DomainExecution struct {
	IdeaContext    string  `yaml:"ideaContext,omitempty" json:"ideaContext,omitempty"`
	ImageContext   string  `yaml:"imageContext,omitempty" json:"imageContext,omitempty"`
	SchemaVersion  int     `yaml:"schemaVersion" json:"schemaVersion"`
	Kind           string  `yaml:"kind" json:"kind"`
	AdapterVersion string  `yaml:"adapterVersion" json:"adapterVersion"`
	MaxShots       int     `yaml:"maxShots" json:"maxShots"`
	MaxStageGroups int     `yaml:"maxStageGroups" json:"maxStageGroups"`
	Stages         []Stage `yaml:"stages" json:"stages"`
}
type Metadata struct {
	SchemaVersion        int             `yaml:"schemaVersion" json:"schemaVersion"`
	ID                   string          `yaml:"id" json:"id"`
	Version              string          `yaml:"version" json:"version"`
	Title                string          `yaml:"title" json:"title"`
	Status               string          `yaml:"status" json:"status"`
	ExecutionAvailable   bool            `yaml:"executionAvailable" json:"executionAvailable"`
	Description          string          `yaml:"description" json:"description"`
	WhenToUse            []string        `yaml:"whenToUse" json:"whenToUse"`
	WhenNotToUse         []string        `yaml:"whenNotToUse" json:"whenNotToUse"`
	InputSchema          string          `yaml:"inputSchema" json:"inputSchema"`
	OutputSchema         string          `yaml:"outputSchema" json:"outputSchema"`
	ActionSchema         string          `yaml:"actionSchema" json:"actionSchema"`
	DomainExecution      DomainExecution `yaml:"domainExecution" json:"domainExecution"`
	MissingDependencies  []string        `yaml:"missingDependencies" json:"missingDependencies"`
	RequiredCapabilities []string        `yaml:"requiredCapabilities" json:"requiredCapabilities"`
	Permissions          []string        `yaml:"permissions" json:"permissions"`
	Resources            []string        `yaml:"resources" json:"resources"`
}
type ValidatedPackage struct {
	Manifest       Manifest `json:"manifest"`
	ManifestSHA256 string   `json:"manifestSHA256"`
	Metadata       Metadata `json:"metadata"`
	Executable     bool     `json:"executable"`
}

func StoryShortFS() fs.FS {
	sub, e := fs.Sub(resources, "story-short")
	if e != nil {
		panic(e)
	}
	return sub
}
func StoryShort() (ValidatedPackage, error) { return ValidateStoryShort(StoryShortFS()) }
func hash(b []byte) string                  { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func canonicalPath(p string) bool {
	return fs.ValidPath(p) && p != "." && path.Clean(p) == p && !strings.ContainsAny(p, "\\\x00:") && !strings.HasPrefix(p, ".")
}
func strictJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return errors.New("extra JSON value")
	}
	return nil
}

// ValidateStoryShort uses a release-owned trust anchor. A modified resource plus
// a self-rehashed manifest cannot silently replace the installed fixed version.
// JSON-schema semantics/case conformance are verified by the offline 2020-12
// conformance check; this loader verifies those exact approved schema bytes.
func ValidateStoryShort(fsys fs.FS) (ValidatedPackage, error) {
	return validateStoryPackage(fsys, "0.1.0", StoryShortManifestSHA256, 21, false)
}
func validateStoryPackage(fsys fs.FS, version, anchor string, fileCount int, executable bool) (ValidatedPackage, error) {
	var out ValidatedPackage
	raw, e := fs.ReadFile(fsys, "manifest.json")
	if e != nil {
		return out, e
	}
	if hash(raw) != anchor {
		return out, errors.New("story method manifest differs from fixed version")
	}
	if e = strictJSON(raw, &out.Manifest); e != nil {
		return out, e
	}
	m := out.Manifest
	if m.SchemaVersion != 1 || m.ID != "orafo.story-short" || m.Version != version || len(m.Files) != fileCount {
		return out, errors.New("invalid story method manifest")
	}
	expected := map[string]bool{"manifest.json": true}
	previous := ""
	for _, r := range m.Files {
		if !canonicalPath(r.Path) || expected[r.Path] || r.Path <= previous || r.Bytes < 1 || r.Bytes > 8<<20 || len(r.SHA256) != 64 {
			return out, errors.New("invalid resource identity")
		}
		previous = r.Path
		expected[r.Path] = true
		stat, e := fs.Stat(fsys, r.Path)
		if e != nil || !stat.Mode().IsRegular() {
			return out, fmt.Errorf("resource is not a regular file: %s", r.Path)
		}
		b, e := fs.ReadFile(fsys, r.Path)
		if e != nil {
			return out, e
		}
		if int64(len(b)) != r.Bytes || hash(b) != r.SHA256 || !utf8.Valid(b) {
			return out, fmt.Errorf("resource bytes changed: %s", r.Path)
		}
		if path.Ext(r.Path) == ".json" && !json.Valid(b) {
			return out, fmt.Errorf("invalid JSON resource: %s", r.Path)
		}
	}
	if e = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if p == "." {
			return nil
		}
		if !canonicalPath(p) || d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("unsafe resource: %s", p)
		}
		if !d.IsDir() && !expected[p] {
			return fmt.Errorf("unlisted resource: %s", p)
		}
		return nil
	}); e != nil {
		return out, e
	}
	raw, e = fs.ReadFile(fsys, "skill.yaml")
	if e != nil {
		return out, e
	}
	yd := yaml.NewDecoder(bytes.NewReader(raw))
	yd.KnownFields(true)
	if e = yd.Decode(&out.Metadata); e != nil {
		return out, e
	}
	var next any
	if e = yd.Decode(&next); e != io.EOF {
		return out, errors.New("multiple metadata documents")
	}
	meta := out.Metadata
	x := meta.DomainExecution
	if x.IdeaContext != "" && (x.IdeaContext != "admitted-goal-v1" || version != "0.2.2" && version != "0.2.3" && version != "0.2.4" && version != "0.2.5") {
		return out, errors.New("unsupported story idea goal contract")
	}
	if (version == "0.2.5" && x.ImageContext != "stage-visual-seedream-reference-v1") || (version == "0.2.3" && x.ImageContext != "stage-visual-v1") || (version == "0.2.4" && x.ImageContext != "stage-visual-v2") || (x.ImageContext != "" && x.ImageContext != "frozen-visual-v1" && !(version == "0.2.3" && x.ImageContext == "stage-visual-v1") && !(version == "0.2.4" && x.ImageContext == "stage-visual-v2") && !(version == "0.2.5" && x.ImageContext == "stage-visual-seedream-reference-v1")) {
		return out, errors.New("unsupported image material contract")
	}
	if meta.SchemaVersion != 1 || meta.ID != m.ID || meta.Version != m.Version || meta.ExecutionAvailable != executable || (!executable && (meta.Status != "experimental" || len(meta.MissingDependencies) != 3)) || (executable && (meta.Status != "published" || len(meta.MissingDependencies) != 0)) || x.SchemaVersion != 1 || x.Kind != "story-short" || x.AdapterVersion != "story-short-v1" || x.MaxShots != 36 || x.MaxStageGroups != 6 || len(x.Stages) != 6 {
		return out, errors.New("unsupported domain method declaration")
	}
	ids := []string{"structure", "direction", "sample", "coverage", "sound-edit", "package"}
	seen := map[string]bool{}
	for i, s := range x.Stages {
		if s.ID != ids[i] || !s.RequiresHumanReview || s.Title == "" || s.Adapter == "" || s.Output == "" || (i == 0 && len(s.DependsOn) != 0) || (i > 0 && (len(s.DependsOn) != 1 || s.DependsOn[0] != ids[i-1])) {
			return out, errors.New("invalid domain stage dependency or review")
		}
		seen[s.ID] = true
	}
	references := append([]string{}, meta.Resources...)
	sort.Strings(references)
	wanted := []string{}
	for _, r := range m.Files {
		if r.Path != "skill.yaml" {
			wanted = append(wanted, r.Path)
		}
	}
	sort.Strings(wanted)
	if len(references) != len(wanted) {
		return out, errors.New("resource declaration incomplete")
	}
	for i, p := range wanted {
		if references[i] != p {
			return out, errors.New("resource declaration does not match manifest")
		}
	}
	for _, p := range []string{meta.InputSchema, meta.OutputSchema, meta.ActionSchema} {
		if !expected[p] || !strings.HasPrefix(p, "schemas/") {
			return out, errors.New("schema reference unavailable")
		}
	}
	out.ManifestSHA256 = anchor
	out.Executable = executable
	return out, nil
}
