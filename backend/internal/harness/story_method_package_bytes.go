package harness

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"path"
	"strings"
)

type StoryMethodPackageFileCheckV1 struct {
	AssetID           string                    `json:"assetId"`
	SHA256            string                    `json:"sha256"`
	Size              int64                     `json:"size"`
	Kind              string                    `json:"kind"`
	Video             *media.MethodVideoFactsV1 `json:"video,omitempty"`
	VerifiedOriginals int                       `json:"verifiedOriginals,omitempty"`
}

func (s *Service) checkStoryPackageFiles(ctx context.Context, scope Scope, proof domain.StoryMethodDeliveryProofV1) ([]StoryMethodPackageFileCheckV1, error) {
	out := []StoryMethodPackageFileCheckV1{}
	if s.loadAsset == nil {
		return out, invocationError("STORY_METHOD_MEDIA_UNAVAILABLE", "实际交付文件暂时不可读取")
	}
	for _, f := range proof.Files {
		if f.Size < 1 || f.Size > 256<<20 {
			return out, invocationError("STORY_METHOD_PACKAGE_LIMIT", "单个交付文件超过当前 256 MB 完整核验范围，原包仍保留")
		}
		raw, e := s.loadAsset(ctx, scope, f.AssetID)
		if e != nil {
			return out, e
		}
		if int64(len(raw)) != f.Size || imageHash(raw) != f.SHA256 {
			return out, invocationError("STORY_METHOD_OUTPUT_BYTES_CONFLICT", "实际交付文件与原固定清单不一致")
		}
		check := StoryMethodPackageFileCheckV1{AssetID: f.AssetID, SHA256: f.SHA256, Size: f.Size, Kind: f.Kind}
		switch f.Kind {
		case "video":
			v, e := media.CheckMethodRenderedVideoBytes(ctx, raw, proof.Output, f.DurationMs)
			if e != nil {
				return out, e
			}
			check.Video = &v
		case "cover":
			cfg, format, e := image.DecodeConfig(bytes.NewReader(raw))
			if e != nil || cfg.Width != f.Width || cfg.Height != f.Height || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 40000000 || "image/"+format != f.MIMEType {
				return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "封面格式或尺寸与实际文件不一致")
			}
			v, _, e := image.Decode(bytes.NewReader(raw))
			if e != nil || v.Bounds().Dx() != f.Width || v.Bounds().Dy() != f.Height {
				return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "封面无法完整解码")
			}
		case "source-project":
			if f.Source == nil {
				return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "原工程缺少固定图谱证明")
			}
			n, e := checkStorySourceZIP(raw, proof.Identity, *f.Source)
			if e != nil {
				return out, e
			}
			check.VerifiedOriginals = n
		case "subtitles", "notes":
			text := f.Text
			if f.Kind == "subtitles" {
				text = data.DeliverySRT(f.Captions)
			}
			if !bytes.Equal(raw, []byte(text)) {
				return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "交付文字文件不是原清单的完整内容")
			}
		default:
			return out, invocationError("STORY_METHOD_OUTPUT_INVALID", "结果包包含本方法尚未核验的文件类型")
		}
		out = append(out, check)
	}
	return out, nil
}

// Every original is read and hashed. Archive paths are not extracted or used
// as filesystem locations; duplicate, escaping and oversized entries fail.
func checkStorySourceZIP(raw []byte, scope domain.FilmIdentityV1, expected domain.DeliverySourceSummary) (int, error) {
	bad := func() (int, error) {
		return 0, invocationError("STORY_METHOD_SOURCE_PACKAGE_INVALID", "源工程图谱或包含的实际原件无法完整核验")
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil || len(z.File) > 4096 {
		return bad()
	}
	entries := map[string]*zip.File{}
	var total uint64
	for _, f := range z.File {
		if f.Name == "" || path.Clean(f.Name) != f.Name || strings.HasPrefix(f.Name, "/") || strings.HasPrefix(f.Name, "../") || strings.ContainsAny(f.Name, "\\:\x00") || f.FileInfo().IsDir() || !f.Mode().IsRegular() || entries[f.Name] != nil || f.UncompressedSize64 > 256<<20 {
			return bad()
		}
		total += f.UncompressedSize64
		if total > 256<<20 {
			return bad()
		}
		entries[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f := entries[name]
		if f == nil {
			return nil, invocationError("STORY_METHOD_SOURCE_PACKAGE_INVALID", "原工程缺少必要文件")
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		defer r.Close()
		b, e := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		if e != nil || uint64(len(b)) != f.UncompressedSize64 {
			return nil, invocationError("STORY_METHOD_SOURCE_PACKAGE_INVALID", "原工程文件读取不完整")
		}
		return b, nil
	}
	b, e := read("project.orafo.json")
	if e != nil || len(b) > 32<<20 {
		return bad()
	}
	var snap domain.Snapshot
	if json.Unmarshal(b, &snap) != nil || snap.Project.ID != scope.ProjectID || snap.Project.WorkspaceID != scope.WorkspaceID || snap.Project.BranchID != scope.BranchID {
		return bad()
	}
	if _, e = data.ValidateArchiveGraph(snap); e != nil {
		return bad()
	}
	_, summary, e := data.DeliverySourceProject(snap)
	if e != nil || summary.SnapshotSHA256 != expected.SnapshotSHA256 || summary.UseRecordsDigest != expected.UseRecordsDigest || len(summary.Assets) != len(expected.Assets) || summary.EntityCount != expected.EntityCount || summary.UsageCount != expected.UsageCount || summary.CaptionCount != expected.CaptionCount {
		return bad()
	}
	b, e = read("manifest.json")
	if e != nil || len(b) > 32<<20 {
		return bad()
	}
	var manifest struct {
		SchemaVersion int    `json:"schemaVersion"`
		Product       string `json:"product"`
		ProjectID     string `json:"projectId"`
		BranchID      string `json:"branchId"`
		Assets        []struct {
			ID, Path, SHA256, MIMEType string
			Size                       int64
		} `json:"assets"`
	}
	if json.Unmarshal(b, &manifest) != nil || manifest.SchemaVersion != 1 || manifest.Product != "ORAFO" || manifest.ProjectID != scope.ProjectID || manifest.BranchID != scope.BranchID || len(manifest.Assets) != len(expected.Assets) {
		return bad()
	}
	wanted := map[string]domain.DeliverySourceAsset{}
	for _, a := range expected.Assets {
		if wanted[a.ID].ID != "" {
			return bad()
		}
		wanted[a.ID] = a
	}
	paths := map[string]bool{}
	for _, a := range manifest.Assets {
		want, ok := wanted[a.ID]
		if !ok || paths[a.Path] || !strings.HasPrefix(a.Path, "assets/"+a.ID+"-") || a.SHA256 != want.SHA256 || a.Size != want.Size || a.MIMEType != want.MIMEType {
			return bad()
		}
		delete(wanted, a.ID)
		paths[a.Path] = true
		b, e = read(a.Path)
		if e != nil || int64(len(b)) != want.Size || imageHash(b) != want.SHA256 {
			return bad()
		}
	}
	for name := range entries {
		if strings.HasPrefix(name, "assets/") && !paths[name] {
			return bad()
		}
	}
	if len(wanted) != 0 {
		return bad()
	}
	return len(manifest.Assets), nil
}
