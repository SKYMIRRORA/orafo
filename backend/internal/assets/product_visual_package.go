package assets

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"time"
)

// The inner source file is produced by the existing project archive writer.
// No URL, caller-generated media, crop or reencoding enters this archive.
func (s *Service) PrepareProductVisualPackage(ctx context.Context, p data.Principal, m domain.ProductVisualPackageManifestV1, source *os.File) (domain.Row, error) {
	if m.Digest != domain.ProductVisualPackageDigest(m) || m.SourcePath != "source.orafo.zip" || source == nil {
		return nil, domain.E("product_visual_package_invalid", "固定包清单或源工程缺失")
	}
	if e := s.Store.CheckProject(ctx, p, m.Scope.ProjectID); e != nil {
		return nil, e
	}
	if e := os.MkdirAll(s.Root, 0700); e != nil {
		return nil, e
	}
	f, e := os.CreateTemp(s.Root, "product-package-*.zip")
	if e != nil {
		return nil, e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := zip.NewWriter(&characterPackageBoundedWriter{w: f, max: MaxUpload})
	entry := func(name string) (io.Writer, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		h.SetMode(0600)
		return z.CreateHeader(h)
	}
	copyExact := func(name string, r io.Reader, sum string, n int64) error {
		w, e := entry(name)
		if e != nil {
			return e
		}
		h := sha256.New()
		got, e := io.Copy(io.MultiWriter(w, h), &audioDeliveryContextReader{ctx: ctx, r: io.LimitReader(r, n+1)})
		if e != nil {
			return e
		}
		if got != n || hex.EncodeToString(h.Sum(nil)) != sum {
			return domain.E("checksum_mismatch", "成包过程中原文件发生变化")
		}
		return nil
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
	if _, e = source.Seek(0, 0); e != nil {
		return nil, e
	}
	if e = copyExact(m.SourcePath, source, m.SourceArchive.SHA256, m.SourceArchive.Bytes); e != nil {
		return nil, e
	}
	for _, o := range m.Outputs {
		if o.Path != "png/"+o.Output.Size+".png" {
			return nil, domain.E("product_visual_package_invalid", "包路径不是固定尺寸路径")
		}
		file, e := s.Resolve(ctx, p, o.Output.PNG.AssetID)
		if e != nil {
			return nil, e
		}
		input, e := os.Open(file)
		if e != nil {
			return nil, e
		}
		e = copyExact(o.Path, input, o.Output.PNG.SHA256, o.Output.PNG.Bytes)
		input.Close()
		if e != nil {
			return nil, e
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	if e = f.Sync(); e != nil {
		return nil, e
	}
	sum, size, e := objectstore.HashFileContext(ctx, f.Name())
	if e != nil {
		return nil, e
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil, e
	}
	staged, e := s.PrepareArchive(ctx, p, fmt.Sprintf("product-%s-%s.zip", m.ID, m.Version), sum, size, f)
	if e != nil {
		return nil, e
	}
	if e = s.Store.CheckProject(ctx, p, m.Scope.ProjectID); e != nil {
		return nil, e
	}
	return staged, nil
}
