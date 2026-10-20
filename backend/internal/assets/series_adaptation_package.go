package assets

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// Internal staging only. The three file sources are supplied by the domain
// service; no HTTP request can inject filesystem paths or staged storage keys.
func (s *Service) PrepareSeriesPackage(ctx context.Context, p data.Principal, plan domain.SeriesPackagePlanV1, text map[string][]byte, assetIDs, archives map[string]string) (out domain.Row, e error) {
	if e = domain.ValidateSeriesPackagePlanV1(plan); e != nil {
		return out, e
	}
	if p.WorkspaceID != plan.Manifest.Scope.WorkspaceID || p.UserID != plan.Manifest.Scope.ActorID {
		return out, domain.E("forbidden", "原多版包不属于当前身份")
	}
	if e = s.Store.CheckProject(ctx, p, plan.Manifest.Scope.ProjectID); e != nil {
		return out, e
	}
	if len(text)+len(assetIDs)+len(archives) != len(plan.Files) {
		return out, domain.E("series_package_invalid", "实际完整文件集合与清单不同")
	}
	if e = os.MkdirAll(s.Root, 0700); e != nil {
		return out, e
	}
	f, e := os.CreateTemp(s.Root, "series-package-*.zip")
	if e != nil {
		return out, e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := zip.NewWriter(&narrationPackageWriter{w: f})
	for _, entry := range plan.Files {
		if e = ctx.Err(); e != nil {
			return out, e
		}
		nSources := 0
		var reader io.Reader
		var opened *os.File
		if b, ok := text[entry.Path]; ok {
			nSources++
			reader = bytes.NewReader(b)
		}
		file := ""
		if id, ok := assetIDs[entry.Path]; ok {
			nSources++
			if entry.Role != "output" && entry.Role != "dub-audio" {
				return out, domain.E("series_package_invalid", "实际输出不能替代编辑源")
			}
			a, e := s.Store.Asset(ctx, p, id)
			if e != nil {
				return out, e
			}
			if domain.String(a, "project_id") != plan.Manifest.Scope.ProjectID || domain.String(a, "sha256") != entry.SHA256 || int64(domain.Number(a, "size")) != entry.Size || domain.String(a, "mime_type") != entry.MIMEType {
				return out, domain.E("series_source_unavailable", "本版输出与原完整字节证明不同")
			}
			file, e = s.Resolve(ctx, p, id)
			if e != nil {
				return out, e
			}
		}
		if source, ok := archives[entry.Path]; ok {
			nSources++
			if entry.Role != "editable-project" {
				return out, domain.E("series_package_invalid", "编辑工程不能替代本版成品")
			}
			file = source
		}
		if nSources != 1 {
			return out, domain.E("series_package_invalid", "包内文件来源必须唯一")
		}
		if file != "" {
			opened, e = os.Open(file)
			if e != nil {
				return out, e
			}
			reader = opened
		}
		header := zip.FileHeader{Name: entry.Path, Method: zip.Store}
		header.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		header.SetMode(0600)
		dest, e := z.CreateHeader(&header)
		if e != nil {
			if opened != nil {
				opened.Close()
			}
			return out, e
		}
		h := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(dest, h), audioDeliveryContextReader{ctx, io.LimitReader(reader, entry.Size+1)})
		if opened != nil {
			opened.Close()
		}
		if copyErr != nil {
			return out, copyErr
		}
		if n != entry.Size || hex.EncodeToString(h.Sum(nil)) != entry.SHA256 {
			return out, domain.E("series_source_unavailable", "打包期间原件完整字节已变化")
		}
	}
	if e = z.Close(); e != nil {
		return out, e
	}
	if e = f.Close(); e != nil {
		return out, e
	}
	h, size, e := objectstore.HashFileContext(ctx, f.Name())
	if e != nil {
		return out, e
	}
	input, e := os.Open(f.Name())
	if e != nil {
		return out, e
	}
	defer input.Close()
	out, e = s.prepareArchive(ctx, p, "系列内容适配-多版可编辑包.zip", h, size, audioDeliveryContextReader{ctx, input}, 1<<30)
	if e != nil {
		return out, e
	}
	return out, s.VerifySeriesPackageArchive(ctx, p, out, plan)
}

func (s *Service) VerifySeriesPackageArchive(ctx context.Context, p data.Principal, asset domain.Row, plan domain.SeriesPackagePlanV1) error {
	if e := domain.ValidateSeriesPackagePlanV1(plan); e != nil {
		return e
	}
	if p.WorkspaceID != plan.Manifest.Scope.WorkspaceID || p.UserID != plan.Manifest.Scope.ActorID {
		return domain.E("forbidden", "原多版包不属于当前身份")
	}
	if e := s.Store.CheckProject(ctx, p, plan.Manifest.Scope.ProjectID); e != nil {
		return e
	}
	file, e := s.Path(domain.String(asset, "storage_key"))
	if e != nil {
		return e
	}
	h, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return e
	}
	if h != domain.String(asset, "sha256") || size != int64(domain.Number(asset, "size")) || domain.String(asset, "mime_type") != "application/zip" || size <= 0 || size > 1<<30 {
		return domain.E("series_package_invalid", "原多版包实际字节不一致")
	}
	z, e := zip.OpenReader(file)
	if e != nil {
		return e
	}
	defer z.Close()
	if len(z.File) != len(plan.Files) {
		return domain.E("series_package_invalid", "原多版包完整文件数不一致")
	}
	for i, f := range z.File {
		want := plan.Files[i]
		if f.Name != want.Path || f.UncompressedSize64 != uint64(want.Size) || f.FileInfo().IsDir() {
			return domain.E("series_package_invalid", "原多版包文件次序、范围或大小不一致")
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		d := sha256.New()
		n, e := io.Copy(d, audioDeliveryContextReader{ctx, io.LimitReader(r, want.Size+1)})
		r.Close()
		if e != nil {
			return e
		}
		if n != want.Size || hex.EncodeToString(d.Sum(nil)) != want.SHA256 {
			return domain.E("series_package_invalid", "原多版包内容摘要不一致")
		}
	}
	return nil
}
