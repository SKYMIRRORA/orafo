package domain

import (
	"encoding/json"
	"reflect"
)

type NarrationPackageRequestV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	SourceDigest     string `json:"sourceDigest"`
}

func (v NarrationPackageRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.InvocationID) || !ValidProjectRecipeID(v.BranchID) || v.ExpectedRevision < 1 || !ValidSHA256(v.SourceDigest) {
		return E("narration_package_invalid", "原制作与待核对版本不完整")
	}
	return nil
}
func (v *NarrationPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationPackageRequestV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"schemaVersion", "invocationId", "branchId", "expectedRevision", "sourceDigest"}, nil); e != nil {
		return e
	}
	*v = NarrationPackageRequestV1(p)
	return v.Validate()
}

type NarrationPackageFileV1 struct {
	Path     string  `json:"path"`
	MIMEType string  `json:"mimeType"`
	SHA256   string  `json:"sha256"`
	Size     int64   `json:"size"`
	AssetID  string  `json:"assetId,omitempty"`
	Text     *string `json:"text,omitempty"`
}
type NarrationPackageSourceProjectV1 struct {
	SchemaVersion  int    `json:"schemaVersion"`
	Path           string `json:"path"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	SnapshotSHA256 string `json:"snapshotSHA256"`
	AuditSHA256    string `json:"auditSHA256"`
}

type NarrationPackageManifestV1 struct {
	SourceProject  *NarrationPackageSourceProjectV1 `json:"sourceProject,omitempty"`
	SchemaVersion  int                              `json:"schemaVersion"`
	Kind           string                           `json:"kind"`
	InvocationID   string                           `json:"invocationId"`
	Scope          NarrationMethodScopeV1           `json:"scope"`
	OutputKind     string                           `json:"outputKind"`
	SourceDigest   string                           `json:"sourceDigest"`
	AdoptedMix     NarrationAcceptedMixV1           `json:"adoptedMix"`
	SubtitleDigest string                           `json:"subtitleDigest"`
	Files          []NarrationPackageFileV1         `json:"files"`
}
type NarrationPackagePlanV1 struct {
	SchemaVersion  int                        `json:"schemaVersion"`
	Kind           string                     `json:"kind"`
	Request        NarrationPackageRequestV1  `json:"request"`
	Manifest       NarrationPackageManifestV1 `json:"manifest"`
	Files          []NarrationPackageFileV1   `json:"files"`
	ManifestSHA256 string                     `json:"manifestSHA256"`
	Ready          bool                       `json:"ready"`
	Digest         string                     `json:"digest"`
}
type NarrationPackageAcceptanceV1 struct {
	PlanDigest    string `json:"planDigest"`
	ArchiveSHA256 string `json:"archiveSHA256"`
	ArchiveSize   int64  `json:"archiveSize"`
	Confirmed     bool   `json:"confirmed"`
}

func (v NarrationPackageAcceptanceV1) Validate() error {
	if !ValidSHA256(v.PlanDigest) || !ValidSHA256(v.ArchiveSHA256) || v.ArchiveSize < 1 || v.ArchiveSize > 1<<30 || !v.Confirmed {
		return E("narration_package_invalid", "请核对固定音频、字幕和可编辑原件后明确确认")
	}
	return nil
}
func (v *NarrationPackageAcceptanceV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationPackageAcceptanceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"planDigest", "archiveSHA256", "archiveSize", "confirmed"}, nil); e != nil {
		return e
	}
	*v = NarrationPackageAcceptanceV1(p)
	return v.Validate()
}
func ValidateNarrationPackagePlanV1(v NarrationPackagePlanV1) error {
	bad := func() error { return E("narration_package_invalid", "固定音频字幕包清单不完整") }
	if v.Request.Validate() != nil || v.SchemaVersion != 1 || v.Kind != "narration-package-check" || !v.Ready || v.Manifest.SchemaVersion != 1 || v.Manifest.Kind != "narration-audio-subtitle-package" || v.Manifest.OutputKind != "audio-subtitle" || v.Manifest.InvocationID != v.Request.InvocationID || v.Manifest.Scope.BranchID != v.Request.BranchID || v.Manifest.SourceDigest != v.Request.SourceDigest || (len(v.Files) != 11 && len(v.Files) != 12) || len(v.Files) != len(v.Manifest.Files)+1 {
		return bad()
	}
	copy := v
	copy.Digest = ""
	raw, e := json.Marshal(copy)
	if e != nil || ScriptHash(string(raw)) != v.Digest {
		return bad()
	}
	if !ValidSHA256(v.ManifestSHA256) || !ValidSHA256(v.Manifest.SubtitleDigest) || v.Manifest.AdoptedMix.PlanDigest == "" {
		return bad()
	}
	for _, id := range []string{v.Manifest.Scope.WorkspaceID, v.Manifest.Scope.ProjectID, v.Manifest.Scope.ActorID} {
		if !ValidProjectRecipeID(id) {
			return bad()
		}
	}
	if src := v.Manifest.SourceProject; src != nil {
		if src.SchemaVersion != 1 || src.Path != "source.orafo.zip" || !ValidSHA256(src.SHA256) || !ValidSHA256(src.SnapshotSHA256) || !ValidSHA256(src.AuditSHA256) || src.Size < 1 || src.Size > 100<<20 || len(v.Files) != 12 {
			return bad()
		}
	} else if len(v.Files) != 11 {
		return bad()
	}
	allowed := map[string]string{"source.orafo.zip": "application/zip", "mix.wav": "audio/wav", "subtitles.srt": "application/x-subrip", "source.json": "application/json", "source.md": "text/markdown", "transcript-original.json": "application/json", "alignment.json": "application/json", "pronunciation.json": "application/json", "mix-plan.json": "application/json", "audio-report.json": "application/json", "subtitle-style.json": "application/json", "editable.json": "application/json", "manifest.json": "application/json"}
	seen := map[string]bool{}
	var total int64
	for i, f := range v.Files {
		if seen[f.Path] || allowed[f.Path] != f.MIMEType || f.Size <= 0 || f.Size > 1<<30 || !ValidSHA256(f.SHA256) {
			return bad()
		}
		seen[f.Path] = true
		total += f.Size
		if total > 1<<30 {
			return bad()
		}
		if f.Path == "mix.wav" {
			if !ValidProjectRecipeID(f.AssetID) || f.Text != nil {
				return bad()
			}
		} else if f.Path == "source.orafo.zip" {
			src := v.Manifest.SourceProject
			if src == nil || src.SHA256 != f.SHA256 || src.Size != f.Size || f.AssetID != "" || f.Text != nil {
				return bad()
			}
		} else if f.Text == nil || f.AssetID != "" {
			return bad()
		}
		if i < len(v.Manifest.Files) {
			metadata := f
			metadata.Text = nil
			if !reflect.DeepEqual(metadata, v.Manifest.Files[i]) {
				return bad()
			}
		} else {
			b, e := json.MarshalIndent(v.Manifest, "", "  ")
			if e != nil || f.Path != "manifest.json" || f.SHA256 != v.ManifestSHA256 || f.Text == nil || *f.Text != string(b)+"\n" {
				return bad()
			}
		}
		if f.Text != nil && (int64(len([]byte(*f.Text))) != f.Size || ScriptHash(*f.Text) != f.SHA256) {
			return bad()
		}
	}
	for _, name := range []string{"mix.wav", "subtitles.srt", "source.json", "alignment.json", "pronunciation.json", "mix-plan.json", "audio-report.json", "subtitle-style.json", "editable.json", "manifest.json"} {
		if !seen[name] {
			return bad()
		}
	}
	if seen["source.orafo.zip"] != (v.Manifest.SourceProject != nil) || seen["source.md"] == seen["transcript-original.json"] {
		return bad()
	}
	return nil
}

// AttachNarrationPackageSourceProject pins the actual original Project ZIP;
// legacy plans remain byte-identical when this opt-in server field is absent.
func AttachNarrationPackageSourceProject(v NarrationPackagePlanV1, src NarrationPackageSourceProjectV1) (NarrationPackagePlanV1, error) {
	if err := ValidateNarrationPackagePlanV1(v); err != nil {
		return v, err
	}
	if v.Manifest.SourceProject != nil {
		return v, E("narration_package_invalid", "源工程已固定")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v, err
	}
	var out NarrationPackagePlanV1
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	out.Manifest.SourceProject = &src
	file := NarrationPackageFileV1{Path: src.Path, MIMEType: "application/zip", SHA256: src.SHA256, Size: src.Size}
	out.Files = append(out.Files[:len(out.Files)-1], file)
	out.Manifest.Files = append(out.Manifest.Files, file)
	b, err := json.MarshalIndent(out.Manifest, "", "  ")
	if err != nil {
		return out, err
	}
	text := string(b) + "\n"
	out.ManifestSHA256 = ScriptHash(text)
	out.Files = append(out.Files, NarrationPackageFileV1{Path: "manifest.json", MIMEType: "application/json", SHA256: out.ManifestSHA256, Size: int64(len(text)), Text: &text})
	out.Digest = ""
	b, err = json.Marshal(out)
	if err != nil {
		return out, err
	}
	out.Digest = ScriptHash(string(b))
	return out, ValidateNarrationPackagePlanV1(out)
}
