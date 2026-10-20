package assets

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"strings"
	"time"
)

type narrationPackageWriter struct {
	w io.Writer
	n int64
}

func (w *narrationPackageWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > (1<<30)-w.n {
		return 0, domain.E("narration_package_invalid", "固定音频字幕包超出 1 GiB，未截断")
	}
	n, e := w.w.Write(p)
	w.n += int64(n)
	return n, e
}

// Only the method service invokes this server-built archive path. Ordinary
// upload limits are unchanged; no business Asset/Take rows exist until the
// original narration step transaction rechecks and publishes the whole pack.
func (s *Service) PrepareNarrationPackage(ctx context.Context, p data.Principal, plan domain.NarrationPackagePlanV1) (data.NarrationPreparedPackageV1, error) {
	return s.prepareNarrationPackage(ctx, p, plan, "")
}

// Source is produced by the existing server Project ZIP writer, never uploaded
// as an opaque caller asset or accepted by a public request field.
func (s *Service) PrepareNarrationPackageWithSource(ctx context.Context, p data.Principal, material data.NarrationPackageMaterialV1, source *os.File) (data.NarrationPreparedPackageV1, error) {
	var out data.NarrationPreparedPackageV1
	if source == nil {
		return out, domain.E("narration_package_unavailable", "源工程实际字节尚未生成")
	}
	sha, size, e := objectstore.HashFileContext(ctx, source.Name())
	if e != nil {
		return out, e
	}
	snapshot, audit, e := data.NarrationPackageSourceHashes(material)
	if e != nil {
		return out, e
	}
	plan, e := domain.AttachNarrationPackageSourceProject(material.Plan, domain.NarrationPackageSourceProjectV1{SchemaVersion: 1, Path: "source.orafo.zip", SHA256: sha, Size: size, SnapshotSHA256: snapshot, AuditSHA256: audit})
	if e != nil {
		return out, e
	}
	out, e = s.prepareNarrationPackage(ctx, p, plan, source.Name())
	if e != nil {
		return out, e
	}
	out.Source = &material
	return out, nil
}
func (s *Service) prepareNarrationPackage(ctx context.Context, p data.Principal, plan domain.NarrationPackagePlanV1, sourcePath string) (data.NarrationPreparedPackageV1, error) {
	var out data.NarrationPreparedPackageV1
	if e := domain.ValidateNarrationPackagePlanV1(plan); e != nil {
		return out, e
	}
	if p.WorkspaceID != plan.Manifest.Scope.WorkspaceID || p.UserID != plan.Manifest.Scope.ActorID || !data.CanEdit(p) {
		return out, domain.E("forbidden", "此身份不能固定本次结果包")
	}
	if e := s.Store.CheckProject(ctx, p, plan.Manifest.Scope.ProjectID); e != nil {
		return out, e
	}
	if e := os.MkdirAll(s.Root, 0700); e != nil {
		return out, e
	}
	file, e := os.CreateTemp(s.Root, "narration-package-*.zip")
	if e != nil {
		return out, e
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	defer file.Close()
	zw := zip.NewWriter(&narrationPackageWriter{w: file})
	for _, part := range plan.Files {
		if e = ctx.Err(); e != nil {
			return out, e
		}
		h := zip.FileHeader{Name: part.Path, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		h.SetMode(0600)
		dest, e := zw.CreateHeader(&h)
		if e != nil {
			return out, e
		}
		var reader io.Reader
		var f *os.File
		if part.Text != nil {
			reader = strings.NewReader(*part.Text)
		} else {
			path := sourcePath
			var e error
			if part.Path != "source.orafo.zip" {
				path, e = s.Resolve(ctx, p, part.AssetID)
			} else if path == "" {
				return out, domain.E("narration_package_unavailable", "源工程实际字节尚未生成")
			}
			if e != nil {
				return out, e
			}
			f, e = os.Open(path)
			if e != nil {
				return out, e
			}
			reader = f
		}
		hash := sha256.New()
		n, err := io.Copy(io.MultiWriter(dest, hash), audioDeliveryContextReader{ctx, io.LimitReader(reader, part.Size+1)})
		if f != nil {
			_ = f.Close()
		}
		if err != nil {
			return out, err
		}
		if n != part.Size || hex.EncodeToString(hash.Sum(nil)) != part.SHA256 {
			return out, domain.E("narration_source_unavailable", "写入包的完整原件字节与固定摘要不一致")
		}
	}
	if e = zw.Close(); e != nil {
		return out, e
	}
	if e = file.Close(); e != nil {
		return out, e
	}
	hash, size, e := objectstore.HashFileContext(ctx, tmp)
	if e != nil {
		return out, e
	}
	input, e := os.Open(tmp)
	if e != nil {
		return out, e
	}
	defer input.Close()
	asset, e := s.prepareArchive(ctx, p, "旁白与字幕-固定音频字幕包.zip", hash, size, audioDeliveryContextReader{ctx, input}, 1<<30)
	if e != nil {
		return out, e
	}
	if e = s.VerifyNarrationPackageArchive(ctx, p, asset, plan); e != nil {
		return out, e
	}
	return data.NarrationPreparedPackageV1{Plan: plan, Asset: asset}, nil
}
func (s *Service) VerifyNarrationPackageArchive(ctx context.Context, p data.Principal, asset domain.Row, plan domain.NarrationPackagePlanV1) error {
	if e := domain.ValidateNarrationPackagePlanV1(plan); e != nil {
		return e
	}
	if p.WorkspaceID != plan.Manifest.Scope.WorkspaceID || p.UserID != plan.Manifest.Scope.ActorID {
		return domain.E("forbidden", "原结果包与当前作者不一致")
	}
	if e := s.Store.CheckProject(ctx, p, plan.Manifest.Scope.ProjectID); e != nil {
		return e
	}
	file, e := s.Path(domain.String(asset, "storage_key"))
	if e != nil {
		return e
	}
	expectedSize := int64(domain.Number(asset, "size"))
	if expectedSize < 1 || expectedSize > 1<<30 || domain.String(asset, "mime_type") != "application/zip" {
		return domain.E("narration_package_invalid", "原固定包类型或大小不一致")
	}
	hash, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return e
	}
	if size != expectedSize || hash != domain.String(asset, "sha256") {
		return domain.E("narration_package_invalid", "固定包实际字节与原摘要不一致")
	}
	archive, e := zip.OpenReader(file)
	if e != nil {
		return e
	}
	defer archive.Close()
	if len(archive.File) != len(plan.Files) {
		return domain.E("narration_package_invalid", "结果包缺少原件或含有未选条目")
	}
	for i, z := range archive.File {
		f := plan.Files[i]
		if z.Name != f.Path || z.Method != zip.Store || z.Flags&1 != 0 || z.UncompressedSize64 != uint64(f.Size) || z.FileInfo().IsDir() {
			return domain.E("narration_package_invalid", "结果包路径、原件大小或存储方式不一致")
		}
		r, e := z.Open()
		if e != nil {
			return e
		}
		h := sha256.New()
		n, e := io.Copy(h, audioDeliveryContextReader{ctx, io.LimitReader(r, f.Size+1)})
		_ = r.Close()
		if e != nil {
			return e
		}
		if n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
			return domain.E("narration_package_invalid", "固定包内部完整字节与清单不一致")
		}
	}
	return nil
}
