package domain

import (
	"reflect"
	"regexp"
)

// A package manifest records verified inputs to the archive builder. It does not
// claim a ZIP exists: publication separately binds the actual resulting bytes.
type ProductVisualArchivePinV1 struct {
	SHA256         string `json:"sha256"`
	Bytes          int64  `json:"bytes"`
	SnapshotSHA256 string `json:"snapshotSha256"`
}
type ProductVisualPackageOutputV1 struct {
	Path   string                   `json:"path"`
	Output ProductVisualOutputPinV1 `json:"output"`
	Review ProductVisualReviewV1    `json:"review"`
}
type ProductVisualPackageManifestV1 struct {
	Kind          string                         `json:"kind"`
	SchemaVersion int                            `json:"schemaVersion"`
	ID            string                         `json:"id"`
	InvocationID  string                         `json:"invocationId"`
	Name          string                         `json:"name"`
	Version       string                         `json:"version"`
	Scope         ProductVisualScopeV1           `json:"scope"`
	SourceDigest  string                         `json:"sourceDigest"`
	PlanDigest    string                         `json:"planDigest"`
	Background    ProductVisualCandidateV1       `json:"background"`
	Outputs       []ProductVisualPackageOutputV1 `json:"outputs"`
	SourcePath    string                         `json:"sourcePath"`
	SourceArchive ProductVisualArchivePinV1      `json:"sourceArchive"`
	Digest        string                         `json:"digest"`
}

var productVisualVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

func ProductVisualPackageDigest(v ProductVisualPackageManifestV1) string {
	v.Digest = ""
	return ProductVisualHash(v)
}

// BuildProductVisualPackageManifestV1 requires one distinct actual PNG and its
// complete human review per frozen size. The data adapter supplies pins from
// records and rechecks every file, saved design and source before registration.
func BuildProductVisualPackageManifestV1(id, name, version, invocation string, source FrozenProductVisualSourceV1, plan ProductVisualPlanV1, background ProductVisualCandidateV1, outputs []ProductVisualPackageOutputV1, archive ProductVisualArchivePinV1) (ProductVisualPackageManifestV1, error) {
	var out ProductVisualPackageManifestV1
	bad := func() (ProductVisualPackageManifestV1, error) {
		return out, E("product_visual_package_invalid", "成包需要当前全部尺寸的真实PNG、完整人工检查与已生成源工程")
	}
	if !ValidProjectRecipeID(id) || !ValidProjectRecipeID(invocation) || !productVisualText(name, 1, 120) || !productVisualVersion.MatchString(version) || !ValidSHA256(archive.SHA256) || !ValidSHA256(archive.SnapshotSHA256) || archive.Bytes < 1 || archive.Bytes > 100<<20 {
		return bad()
	}
	compiled, e := CompileProductVisualPlanV1(source, plan.Input)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(compiled, plan) || len(outputs) != len(plan.Outputs) {
		return bad()
	}
	if e = background.Validate(); e != nil {
		return out, e
	}
	bySize := map[string]ProductVisualPackageOutputV1{}
	used := map[string]bool{}
	for _, item := range outputs {
		pin := item.Output
		if pin.InvocationID != invocation || pin.Background != background || item.Review.Decision != "accepted" || item.Path != "png/"+pin.Size+".png" {
			return bad()
		}
		if _, exists := bySize[pin.Size]; exists {
			return bad()
		}
		// Cross-size duplicate registration must not stand in for a missing file.
		for _, identity := range []string{"render:" + pin.RenderID, "design:" + pin.Design.EntityID, "asset:" + pin.PNG.AssetID, "take:" + pin.PNG.TakeID, "review:" + item.Review.ID} {
			if used[identity] {
				return bad()
			}
			used[identity] = true
		}
		if e = ValidateProductVisualReviewV1(source, plan, pin, item.Review); e != nil {
			return out, e
		}
		bySize[pin.Size] = item
	}
	ordered := make([]ProductVisualPackageOutputV1, 0, len(plan.Outputs))
	for _, expected := range plan.Outputs {
		item, ok := bySize[expected.Size]
		if !ok {
			return bad()
		}
		ordered = append(ordered, item)
	}
	out = ProductVisualPackageManifestV1{Kind: "product-visual-package", SchemaVersion: 1, ID: id, InvocationID: invocation, Name: name, Version: version, Scope: source.Scope, SourceDigest: source.Digest, PlanDigest: plan.Digest, Background: background, Outputs: ordered, SourcePath: "source.orafo.zip", SourceArchive: archive}
	out.Digest = ProductVisualPackageDigest(out)
	return out, nil
}
