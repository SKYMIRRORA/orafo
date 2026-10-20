package httpapi

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"

	"orafo/internal/data"
	"orafo/internal/domain"
)

// Only connected to the server-owned SeriesLocal renderer. It is not a public
// upload or source-override endpoint. The old generic archive writer retains
// its immutable Asset resolver and never reads caller-provided paths.
func (s *Server) buildSeriesFrameArchive(ctx context.Context, p data.Principal, snapshot domain.Snapshot, audit domain.Row, createdAt any, frames map[string][]byte) (*os.File, error) {
	if len(frames) != 1 || domain.String(audit, "kind") != "series-adaptation-editable-derivative" || snapshot.Project.WorkspaceID != p.WorkspaceID {
		return nil, domain.E("series_source_project_incomplete", "取帧编辑源范围无效")
	}
	dir, e := os.MkdirTemp("", "orafo-series-editable-frame-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(dir)
	paths := map[string]string{}
	for id, raw := range frames {
		if !domain.ValidProjectRecipeID(id) || len(raw) == 0 || len(raw) > 64<<20 {
			return nil, domain.E("series_source_project_incomplete", "实际取帧原件无效")
		}
		var asset domain.Row
		for _, a := range snapshot.Assets {
			if domain.String(a, "id") == id {
				if asset != nil {
					return nil, domain.E("series_source_project_incomplete", "取帧身份重复")
				}
				asset = a
			}
		}
		if asset == nil || domain.String(asset, "sha256") != domain.ScriptHash(string(raw)) || int64(domain.Number(asset, "size")) != int64(len(raw)) || domain.String(asset, "mimeType") != "image/png" {
			return nil, domain.E("series_source_project_incomplete", "实际取帧字节与编辑图不同")
		}
		img, e := png.Decode(bytes.NewReader(raw))
		if e != nil || img.Bounds().Dx() != int(domain.Number(asset, "width")) || img.Bounds().Dy() != int(domain.Number(asset, "height")) {
			return nil, domain.E("series_source_project_incomplete", "取帧无法完整解码")
		}
		file := filepath.Join(dir, id+".png")
		if e = os.WriteFile(file, raw, 0600); e != nil {
			return nil, e
		}
		paths[id] = file
	}
	return s.buildArchiveFileWithPrivateSources(ctx, p, snapshot, audit, createdAt, paths)
}
