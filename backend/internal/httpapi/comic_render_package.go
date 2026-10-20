package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"io"
	"os"
	"time"

	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/comicrender"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// These are internal export foundation inputs, not a public HTTP admission or
// a claim that a Comic production method has completed.
type ComicPackageRequest struct {
	RenderID       string
	ProjectID      string
	BranchID       string
	PageID         string
	SourceDigest   string
	SnapshotSHA256 string
	Profile        comicrender.Profile
}
type ComicPackageFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}
type ComicPackageManifest struct {
	SchemaVersion  int                        `json:"schemaVersion"`
	Kind           string                     `json:"kind"`
	SourceDigest   string                     `json:"sourceDigest"`
	SnapshotSHA256 string                     `json:"snapshotSHA256"`
	Render         domain.ComicRenderResultV1 `json:"render"`
	Files          []ComicPackageFile         `json:"files"`
}
type ComicPreparedPackage struct {
	File     *os.File
	SHA256   string
	Bytes    int64
	Manifest ComicPackageManifest
	Render   comicrender.Result
}

// PrepareComicPackage uses original asset authorization and the one existing
// archive writer. It does not register Takes, acquire authoring leases, or write
// a parallel head. The caller owns closing/removing the returned temporary file.
func (s *Server) PrepareComicPackage(ctx context.Context, p data.Principal, in ComicPackageRequest, r comicrender.Renderer) (ComicPreparedPackage, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var out ComicPreparedPackage
	if s.Assets == nil || !domain.ValidID(in.RenderID) || !domain.ValidSHA256(in.SourceDigest) || !domain.ValidSHA256(in.SnapshotSHA256) {
		return out, domain.E("comic_package_invalid", "漫画导出需要完整原件、版本与实际渲染器")
	}
	m, e := s.Store.ResolveComicRenderMaterial(ctx, p, in.ProjectID, in.BranchID, in.PageID)
	if e != nil {
		return out, e
	}
	if m.Source.Digest != in.SourceDigest || m.Summary.SnapshotSHA256 != in.SnapshotSHA256 {
		return out, domain.E("comic_source_changed", "原漫画已变化，请重新核对本次导出")
	}
	images := []artboard.Image{}
	for _, a := range m.Source.Assets {
		path, e := s.Assets.Resolve(ctx, p, a.AssetID)
		if e != nil {
			return out, e
		}
		f, e := os.Open(path)
		if e != nil {
			return out, e
		}
		b, e := io.ReadAll(io.LimitReader(f, a.Size+1))
		f.Close()
		if e != nil {
			return out, e
		}
		if int64(len(b)) != a.Size || data.Hash(string(b)) != a.SHA256 {
			return out, domain.E("comic_source_changed", "原图大小或SHA变化")
		}
		_, format, e := image.DecodeConfig(bytes.NewReader(b))
		if e != nil {
			return out, e
		}
		orientation, e := assets.ImageOrientation(bytes.NewReader(b), format)
		if e != nil {
			return out, e
		}
		images = append(images, artboard.Image{AssetID: a.AssetID, SHA256: a.SHA256, MIMEType: a.MIMEType, Width: a.Width, Height: a.Height, Orientation: orientation, Bytes: b})
	}
	if out.Render, e = r.Render(ctx, comicrender.Request{RenderID: in.RenderID, Profile: in.Profile, Source: m.Source, Images: images, Modes: []string{"composite", "artwork", "lettering"}}); e != nil {
		return ComicPreparedPackage{}, e
	}
	source, e := s.buildArchiveFile(ctx, p, m.Snapshot, m.Audit, m.Snapshot.Project.UpdatedAt)
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	defer os.Remove(source.Name())
	defer source.Close()
	if _, e = source.Seek(0, 0); e != nil {
		return ComicPreparedPackage{}, e
	}
	out.Manifest = ComicPackageManifest{SchemaVersion: 1, Kind: "orafo-comic-editable-page-package", SourceDigest: in.SourceDigest, SnapshotSHA256: in.SnapshotSHA256, Render: out.Render.ComicRenderResultV1, Files: []ComicPackageFile{}}
	file, e := os.CreateTemp("", "orafo-comic-package-*.zip")
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	ok := false
	defer func() {
		if !ok {
			file.Close()
			os.Remove(file.Name())
		}
	}()
	zw := zip.NewWriter(file)
	var total int64
	write := func(name string, b []byte) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		total += int64(len(b))
		if total > 256<<20 {
			return domain.E("comic_package_limit", "漫画包超过256MiB上限")
		}
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		w, e := zw.CreateHeader(h)
		if e != nil {
			return e
		}
		if _, e = w.Write(b); e != nil {
			return e
		}
		out.Manifest.Files = append(out.Manifest.Files, ComicPackageFile{name, data.Hash(string(b)), int64(len(b))})
		return nil
	}
	for _, o := range out.Render.Images {
		if e = write(o.Mode+".png", o.PNG); e != nil {
			return ComicPreparedPackage{}, e
		}
	}
	// This is a source reading map, not a fresh or inherited human confirmation.
	reading := domain.Row{"schemaVersion": 1, "book": m.Source.Book, "page": m.Source.Page, "panels": m.Source.Panels, "anchorStates": m.Source.AnchorStates, "sourceDigest": m.Source.Digest, "ordering": "readingOrder indexes placements; drawing follows elements; anchors do not move saved tail points"}
	b, e := json.MarshalIndent(reading, "", "  ")
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	if e = write("reading-map.json", b); e != nil {
		return ComicPreparedPackage{}, e
	}
	b, e = io.ReadAll(io.LimitReader(source, 128<<20+1))
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	if len(b) > 128<<20 {
		return ComicPreparedPackage{}, domain.E("comic_package_limit", "漫画源工程超过128MiB上限")
	}
	if e = write("source.orafo.zip", b); e != nil {
		return ComicPreparedPackage{}, e
	}
	b, e = json.MarshalIndent(out.Manifest, "", "  ")
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	// The file manifest cannot include a recursively self-hashed entry.
	h := &zip.FileHeader{Name: "manifest.json", Method: zip.Store}
	h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
	w, e := zw.CreateHeader(h)
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	if _, e = w.Write(b); e != nil {
		return ComicPreparedPackage{}, e
	}
	if e = zw.Close(); e != nil {
		return ComicPreparedPackage{}, e
	}
	// Re-read the actual source and current permission after all expensive work.
	fresh, e := s.Store.ResolveComicRenderMaterial(ctx, p, in.ProjectID, in.BranchID, in.PageID)
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	if fresh.Source.Digest != in.SourceDigest || fresh.Summary.SnapshotSHA256 != in.SnapshotSHA256 {
		return ComicPreparedPackage{}, domain.E("comic_source_changed", "渲染期间原漫画或素材权限发生变化，未登记结果")
	}
	if _, e = file.Seek(0, 0); e != nil {
		return ComicPreparedPackage{}, e
	}
	raw, e := io.ReadAll(io.LimitReader(file, 256<<20+1))
	if e != nil {
		return ComicPreparedPackage{}, e
	}
	if len(raw) > 256<<20 {
		return ComicPreparedPackage{}, domain.E("comic_package_limit", "漫画ZIP超过256MiB上限")
	}
	out.SHA256 = data.Hash(string(raw))
	out.Bytes = int64(len(raw))
	if _, e = file.Seek(0, 0); e != nil {
		return ComicPreparedPackage{}, e
	}
	out.File = file
	ok = true
	return out, nil
}
