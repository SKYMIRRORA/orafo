package domain

import (
	"encoding/json"
	"path"
	"strings"
)

type SeriesPackageRequestV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	PackageID        string `json:"packageId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	MasterDigest     string `json:"masterDigest"`
}

func (v SeriesPackageRequestV1) Validate() error {
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || !ValidSHA256(v.MasterDigest) {
		return seriesInvalid("请固定本次全部版本与完整原作品")
	}
	for _, id := range []string{v.InvocationID, v.PackageID, v.BranchID} {
		if !ValidProjectRecipeID(id) {
			return seriesInvalid("原多版包身份不完整")
		}
	}
	return nil
}
func (v *SeriesPackageRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesPackageRequestV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"schemaVersion", "invocationId", "packageId", "branchId", "expectedRevision", "masterDigest"}, nil); e != nil {
		return e
	}
	*v = SeriesPackageRequestV1(p)
	return v.Validate()
}

type SeriesPackageVariantV1 struct {
	Spec                SeriesVariantSpecV1       `json:"spec"`
	Adoption            SeriesCandidateAdoptionV1 `json:"adoption"`
	Draft               SeriesVariantDraftV1      `json:"draft"`
	SourceProjectSHA256 string                    `json:"sourceProjectSHA256"`
}
type SeriesPackageFileV1 struct {
	Path       string `json:"path"`
	Role       string `json:"role"`
	VariantKey string `json:"variantKey"`
	MIMEType   string `json:"mimeType"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
}
type SeriesPackageManifestV1 struct {
	SchemaVersion  int                      `json:"schemaVersion"`
	Kind           string                   `json:"kind"`
	Scope          SeriesScopeV1            `json:"scope"`
	Request        SeriesPackageRequestV1   `json:"request"`
	MasterDigest   string                   `json:"masterDigest"`
	MatrixDigest   string                   `json:"matrixDigest"`
	MaterialDigest string                   `json:"materialDigest"`
	Variants       []SeriesPackageVariantV1 `json:"variants"`
	Files          []SeriesPackageFileV1    `json:"files"`
}
type SeriesPackagePlanV1 struct {
	SchemaVersion  int                     `json:"schemaVersion"`
	Kind           string                  `json:"kind"`
	Manifest       SeriesPackageManifestV1 `json:"manifest"`
	ManifestSHA256 string                  `json:"manifestSHA256"`
	Files          []SeriesPackageFileV1   `json:"files"`
	Digest         string                  `json:"digest"`
}

func ValidateSeriesPackagePlanV1(v SeriesPackagePlanV1) error {
	m := v.Manifest
	if v.SchemaVersion != 1 || v.Kind != "series-package-check" || m.SchemaVersion != 1 || m.Kind != "series-editable-multiversion-package" || m.Scope.Validate() != nil || m.Request.Validate() != nil || m.Scope.BranchID != m.Request.BranchID || m.MasterDigest != m.Request.MasterDigest || !ValidSHA256(m.MatrixDigest) || !ValidSHA256(m.MaterialDigest) || len(m.Variants) < 1 || len(m.Variants) > SeriesAdaptationMaxVariantsV1 || m.Files == nil || len(v.Files) != len(m.Files)+1 || len(v.Files) > 256 {
		return seriesInvalid("固定多版包清单不完整")
	}
	seenVariants := map[string]bool{}
	subtitled := map[string]bool{}
	dubbed := map[string]bool{}
	for _, x := range m.Variants {
		if x.Spec.Validate() != nil || seenVariants[x.Spec.Key] || x.Adoption.Validate() != nil || x.Adoption.Review.ActorID != m.Scope.ActorID || x.Draft.VariantKey != x.Spec.Key || x.Draft.MasterDigest != m.MasterDigest || x.SourceProjectSHA256 != x.Adoption.Candidate.SourceProjectSHA256 {
			return seriesInvalid("固定包包含未核对、重复或不同来源的版本")
		}
		seenVariants[x.Spec.Key] = true
		subtitled[x.Spec.Key] = x.Spec.Kind == "video" && len(x.Draft.Captions) > 0
		dubbed[x.Spec.Key] = x.Spec.Kind == "video" && x.Spec.AudioPolicy == "dub"
		if x.Spec.Kind == "video" && SeriesVariantCaptionLanguageV1(x.Spec, x.Draft) != "" && !subtitled[x.Spec.Key] {
			return seriesInvalid("本版要求的实际字幕尚未完成")
		}
	}
	seen := map[string]bool{}
	roles := map[string]map[string]int{}
	global := map[string]string{"matrix": "matrix.json", "master-source": "master-source.json", "adaptation-diffs": "adaptation-diffs.json", "alignment-links": "alignment-links.json"}
	globalSeen := map[string]bool{}
	var size int64
	for i, f := range v.Files {
		if f.Path == "" || path.Clean(f.Path) != f.Path || strings.HasPrefix(f.Path, "/") || strings.Contains(f.Path, "\\") || strings.Contains(f.Path, "../") || strings.Contains(f.Path, "\x00") || seen[f.Path] || !ValidSHA256(f.SHA256) || f.Size < 1 || f.Size > 1<<30 || f.MIMEType == "" {
			return seriesInvalid("包内完整文件路径或字节证明无效")
		}
		size += f.Size
		if size > 1<<30 {
			return seriesInvalid("本次多版包超过1 GiB，未截断")
		}
		seen[f.Path] = true
		if i < len(m.Files) {
			a, _ := json.Marshal(f)
			b, _ := json.Marshal(m.Files[i])
			if string(a) != string(b) {
				return seriesInvalid("实际文件集合与各版清单不一致")
			}
			if f.VariantKey == "" {
				if global[f.Role] != f.Path || globalSeen[f.Role] || f.MIMEType != "application/json" {
					return seriesInvalid("总包固定来源、规格与差异清单不完整")
				}
				globalSeen[f.Role] = true
				continue
			}
			if !seenVariants[f.VariantKey] || !strings.HasPrefix(f.Path, "versions/"+f.VariantKey+"/") {
				return seriesInvalid("包内文件不属于本次实际版本")
			}
			if roles[f.VariantKey] == nil {
				roles[f.VariantKey] = map[string]int{}
			}
			roles[f.VariantKey][f.Role]++
		} else if f.Path != "manifest.json" || f.Role != "manifest" || f.VariantKey != "" || f.SHA256 != v.ManifestSHA256 || f.MIMEType != "application/json" {
			return seriesInvalid("完整清单文件不一致")
		}
	}
	for key := range seenVariants {
		r := roles[key]
		want := 3
		if subtitled[key] {
			want = 5
			if r["subtitles"] != 1 || r["subtitle-style"] != 1 {
				return seriesInvalid("实际字幕与独立样式清单缺项")
			}
		}
		if dubbed[key] {
			want += 2
			if r["dub-audio"] != 1 || r["audio-alignment"] != 1 {
				return seriesInvalid("实际完整配音与原声音校时清单缺项")
			}
		}
		if r["output"] != 1 || r["editable-project"] != 1 || r["decisions"] != 1 || len(r) != want {
			return seriesInvalid("每个版本必须包含实际成品、可导入编辑源和完整决定")
		}
	}
	if len(globalSeen) != len(global) {
		return seriesInvalid("总包规格、固定主作品、改动与对齐清单缺项")
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	mb = append(mb, '\n')
	last := v.Files[len(v.Files)-1]
	if ScriptHash(string(mb)) != v.ManifestSHA256 || last.Size != int64(len(mb)) {
		return seriesInvalid("完整清单实际字节不一致")
	}
	copy := v
	copy.Digest = ""
	b, _ := json.Marshal(copy)
	if ScriptHash(string(b)) != v.Digest {
		return seriesInvalid("原包方案摘要不一致")
	}
	return nil
}

type SeriesPackageAcceptanceV1 struct {
	Plan          SeriesPackagePlanV1 `json:"plan"`
	ArchiveSHA256 string              `json:"archiveSHA256"`
	ArchiveSize   int64               `json:"archiveSize"`
}

func (v SeriesPackageAcceptanceV1) Validate() error {
	if !ValidSHA256(v.ArchiveSHA256) || v.ArchiveSize <= 0 || v.ArchiveSize > 1<<30 {
		return E("series_package_invalid", "原多版包实际文件身份不完整")
	}
	return ValidateSeriesPackagePlanV1(v.Plan)
}
