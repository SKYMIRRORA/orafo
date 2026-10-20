package assets

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// Server-only sources. No client path or arbitrary file list reaches this API.
type LongVideoPackageInputFile struct {
	Path string
	Text *string
}

func (s *Service) PrepareLongVideoPackage(ctx context.Context, p data.Principal, m data.LongVideoPackageManifestV1, input map[string]LongVideoPackageInputFile) (domain.Row, error) {
	if m.SchemaVersion != 1 || m.Kind != "long-video-fixed-package" || len(m.Files) != len(input) || len(input) < 4 || len(input) > 80 {
		return nil, domain.E("long_video_package_invalid", "完整短片版本交付清单不完整")
	}
	if e := s.Store.CheckProject(ctx, p, m.Scope.ProjectID); e != nil {
		return nil, e
	}
	if e := os.MkdirAll(s.Root, 0700); e != nil {
		return nil, e
	}
	f, e := os.CreateTemp(s.Root, "long-video-package-*.zip")
	if e != nil {
		return nil, e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := zip.NewWriter(&characterPackageBoundedWriter{w: f, max: MaxUpload})
	seen := map[string]bool{}
	entry := func(path string) (io.Writer, error) {
		h := &zip.FileHeader{Name: path, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		h.SetMode(0600)
		return z.CreateHeader(h)
	}
	raw, e := json.MarshalIndent(m, "", "  ")
	if e != nil {
		return nil, e
	}
	w, e := entry("manifest.json")
	if e != nil {
		return nil, e
	}
	if _, e = w.Write(append(raw, '\n')); e != nil {
		return nil, e
	}
	for _, v := range m.Files {
		if v.Path == "manifest.json" || strings.Contains(v.Path, "..") || strings.ContainsAny(v.Path, "\\:") || strings.HasPrefix(v.Path, "/") || seen[v.Path] || v.Bytes < 1 || !domain.ValidSHA256(v.SHA256) {
			return nil, domain.E("long_video_package_invalid", "交付包路径或完整文件摘要无效")
		}
		seen[v.Path] = true
		source, ok := input[v.Path]
		if !ok {
			return nil, domain.E("long_video_package_invalid", "固定文件缺失")
		}
		var r io.Reader
		var opened *os.File
		if source.Text != nil {
			if source.Path != "" {
				return nil, domain.E("long_video_package_invalid", "固定文件来源重复")
			}
			r = strings.NewReader(*source.Text)
		} else {
			opened, e = os.Open(source.Path)
			if e != nil {
				return nil, e
			}
			r = opened
		}
		w, e = entry(v.Path)
		if e != nil {
			if opened != nil {
				opened.Close()
			}
			return nil, e
		}
		hash := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, hash), &audioDeliveryContextReader{ctx: ctx, r: io.LimitReader(r, v.Bytes+1)})
		if opened != nil {
			opened.Close()
		}
		if err != nil {
			return nil, err
		}
		if n != v.Bytes || hex.EncodeToString(hash.Sum(nil)) != v.SHA256 {
			return nil, domain.E("checksum_mismatch", "成包期间完整原文件发生变化")
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	if e = f.Sync(); e != nil {
		return nil, e
	}
	hash, n, e := objectstore.HashFileContext(ctx, f.Name())
	if e != nil {
		return nil, e
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil, e
	}
	return s.PrepareArchive(ctx, p, "long-video-"+m.InvocationID+".zip", hash, n, f)
}
func (s *Service) VerifyLongVideoPackage(ctx context.Context, p data.Principal, asset domain.Row, plan data.LongVideoPackagePlanV1) error {
	if domain.String(asset, "sha256") != plan.ArchiveSHA256 || int64(domain.Number(asset, "size")) != plan.ArchiveBytes || domain.String(asset, "mime_type") != "application/zip" {
		return domain.E("long_video_package_changed", "固定包原文件摘要不同")
	}
	path, e := s.Path(domain.String(asset, "storage_key"))
	if e != nil {
		return e
	}
	hash, n, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return e
	}
	if hash != plan.ArchiveSHA256 || n != plan.ArchiveBytes {
		return domain.E("checksum_mismatch", "完整交付包字节已经变化")
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		return e
	}
	defer z.Close()
	raw, e := json.MarshalIndent(plan.Manifest, "", "  ")
	if e != nil {
		return e
	}
	raw = append(raw, '\n')
	if data.Hash(string(raw)) != plan.ManifestSHA256 {
		return domain.E("long_video_package_changed", "固定包清单摘要不同")
	}
	expected := map[string]data.LongVideoPackageFileV1{"manifest.json": {Path: "manifest.json", SHA256: plan.ManifestSHA256, Bytes: int64(len(raw))}}
	for _, v := range plan.Manifest.Files {
		if _, ok := expected[v.Path]; ok {
			return domain.E("long_video_package_invalid", "固定文件路径重复")
		}
		expected[v.Path] = v
	}
	if len(z.File) != len(expected) {
		return domain.E("long_video_package_changed", "固定包条目数量不同")
	}
	for _, f := range z.File {
		v, ok := expected[f.Name]
		if !ok || f.FileInfo().IsDir() || f.UncompressedSize64 != uint64(v.Bytes) {
			return domain.E("long_video_package_changed", "固定包条目不同")
		}
		delete(expected, f.Name)
		r, e := f.Open()
		if e != nil {
			return e
		}
		h := sha256.New()
		n, e := io.Copy(h, &audioDeliveryContextReader{ctx: ctx, r: io.LimitReader(r, v.Bytes+1)})
		r.Close()
		if e != nil {
			return e
		}
		if n != v.Bytes || hex.EncodeToString(h.Sum(nil)) != v.SHA256 {
			return domain.E("checksum_mismatch", "固定包内完整文件校验失败")
		}
	}
	return s.Store.CheckProject(ctx, p, plan.Scope.ProjectID)
}
