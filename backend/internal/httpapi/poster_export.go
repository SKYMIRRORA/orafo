package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) exportPoster(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	projectID := chi.URLParam(r, "projectID")
	if e := s.Store.CheckProject(r.Context(), p, projectID); e != nil {
		fail(w, r, e)
		return
	}
	var body struct {
		Pages []struct {
			Layout  artboard.PosterLayout `json:"layout"`
			AssetID string                `json:"assetId,omitempty"`
		} `json:"pages"`
	}
	if e := decode(w, r, &body); e != nil {
		fail(w, r, e)
		return
	}
	if len(body.Pages) < 1 || len(body.Pages) > 16 {
		fail(w, r, domain.E("invalid_argument", "没有可导出的页面"))
		return
	}
	directory, e := posterRendererDirectory()
	if e != nil {
		fail(w, r, domain.E("export_failed", "导出没有完成，可以再试一次"))
		return
	}
	renderer, e := artboard.LocalNodeRenderer(directory)
	if e != nil {
		fail(w, r, domain.E("export_failed", "导出没有完成，可以再试一次"))
		return
	}
	sources := make([]artboard.PosterSource, len(body.Pages))
	for i, page := range body.Pages {
		source, e := s.posterSource(r.Context(), p, projectID, page.Layout, page.AssetID)
		if e != nil {
			fail(w, r, posterExportError(e))
			return
		}
		sources[i] = source
	}
	pages, e := artboard.RenderPosterPages(r.Context(), renderer, sources)
	if e != nil {
		fail(w, r, posterExportError(e))
		return
	}
	name, contentType, payload, e := artboard.PosterDownload(pages)
	if e != nil {
		fail(w, r, posterExportError(e))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func posterRendererDirectory() (string, error) {
	if directory := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR"); directory != "" {
		return filepath.Abs(directory)
	}
	return filepath.Abs("renderer")
}

func posterExportError(err error) error {
	var de *domain.Error
	if errors.As(err, &de) && de.Code == "invalid_argument" {
		return de
	}
	return domain.E("export_failed", "导出没有完成，可以再试一次")
}

func (s *Server) posterSource(ctx context.Context, p data.Principal, projectID string, layout artboard.PosterLayout, baseID string) (artboard.PosterSource, error) {
	if baseID != "" && !domain.ValidID(baseID) {
		return artboard.PosterSource{}, domain.E("invalid_argument", "画面原件无法读取")
	}
	for i := range layout.Elements {
		if layout.Elements[i].Type != "image" {
			continue
		}
		id := layout.Elements[i].AssetID
		if id == "" {
			id = posterAssetID(layout.Elements[i].URL)
		}
		if !domain.ValidID(id) {
			return artboard.PosterSource{}, domain.E("invalid_argument", "画面原件无法读取")
		}
		layout.Elements[i].AssetID = id
	}
	ids := make([]string, 0, len(layout.Elements)+1)
	seen := map[string]bool{}
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	add(baseID)
	for _, element := range layout.Elements {
		if element.Type == "image" {
			add(element.AssetID)
		}
	}
	images := make([]artboard.PosterImage, 0, len(ids))
	for _, id := range ids {
		raw, e := s.readPosterImage(ctx, p, projectID, id)
		if e != nil {
			return artboard.PosterSource{}, e
		}
		images = append(images, artboard.PosterImage{AssetID: id, Bytes: raw})
	}
	provider := ""
	if baseID != "" {
		name, e := s.posterProvider(ctx, p, projectID, baseID)
		if e != nil {
			return artboard.PosterSource{}, e
		}
		provider = name
	}
	return artboard.PosterSource{Layout: layout, BaseAssetID: baseID, Images: images, Provider: provider}, nil
}

var posterAssetURL = regexp.MustCompile(`/assets/([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})/file`)

func posterAssetID(raw string) string {
	match := posterAssetURL.FindStringSubmatch(raw)
	if len(match) != 2 || !domain.ValidID(match[1]) {
		return ""
	}
	return match[1]
}

func (s *Server) readPosterImage(ctx context.Context, p data.Principal, projectID, assetID string) ([]byte, error) {
	row, e := s.Store.Asset(ctx, p, assetID)
	if e != nil {
		return nil, domain.E("invalid_argument", "画面原件无法读取")
	}
	if domain.String(row, "project_id") != projectID {
		return nil, domain.E("invalid_argument", "画面原件无法读取")
	}
	mimeType := domain.String(row, "mime_type")
	if mimeType != "image/png" && mimeType != "image/jpeg" {
		return nil, domain.E("invalid_argument", "画面原件无法读取")
	}
	path, e := s.Assets.Resolve(ctx, p, assetID)
	if e != nil {
		return nil, domain.E("invalid_argument", "画面原件无法读取")
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, domain.E("invalid_argument", "画面原件无法读取")
	}
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, 32<<20+1))
	if e != nil || len(raw) == 0 || len(raw) > 32<<20 {
		return nil, domain.E("invalid_argument", "画面原件无法读取")
	}
	return raw, nil
}

func (s *Server) posterProvider(ctx context.Context, p data.Principal, projectID, assetID string) (string, error) {
	var raw []byte
	e := s.Store.Pool.QueryRow(ctx, `SELECT provenance FROM takes WHERE workspace_id=$1 AND project_id=$2 AND asset_id=$3 AND selected ORDER BY created_at DESC LIMIT 1`, p.WorkspaceID, projectID, assetID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	var provenance map[string]any
	if json.Unmarshal(raw, &provenance) != nil {
		return "", nil
	}
	for _, key := range []string{"provider", "providerName", "providerModel"} {
		name, _ := provenance[key].(string)
		if name != "" {
			return name, nil
		}
	}
	return "", nil
}
