package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path"
	"strings"
)

const maxArchiveBytes int64 = 1024 * 1024 * 1024
const maxArchiveJSON int64 = 32 * 1024 * 1024

type archiveManifest struct {
	SchemaVersion         int      `json:"schemaVersion"`
	Product               string   `json:"product"`
	ProjectID             string   `json:"projectId"`
	BranchID              string   `json:"branchId"`
	Revision              int64    `json:"revision"`
	CreatedAt             string   `json:"createdAt"`
	Contains              string   `json:"contains"`
	CaptionReviewRequired bool     `json:"captionReviewRequired,omitempty"`
	CaptionReviewIDs      []string `json:"captionReviewIds,omitempty"`
	CaptionReviewNote     string   `json:"captionReviewNote,omitempty"`
	Assets                []struct {
		ID       string `json:"id"`
		Path     string `json:"path"`
		SHA256   string `json:"sha256"`
		Size     int64  `json:"size"`
		MimeType string `json:"mimeType"`
	} `json:"assets"`
}

func archiveEntryName(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." || part == "" {
			return false
		}
	}
	return true
}
func readArchiveFile(f *zip.File, limit int64) ([]byte, error) {
	if f == nil || f.UncompressedSize64 > uint64(limit) {
		return nil, domain.E("invalid_archive", "项目包文件缺失或超过解压上限")
	}
	r, e := f.Open()
	if e != nil {
		return nil, domain.E("invalid_archive", "压缩条目无法打开")
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	if e != nil || int64(len(b)) > limit || uint64(len(b)) != f.UncompressedSize64 {
		return nil, domain.E("invalid_archive", "压缩条目损坏或解压长度不符")
	}
	return b, nil
}
func decodeArchiveJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return domain.E("invalid_archive", "项目包 JSON 不符合受支持的结构")
	}
	if e := d.Decode(new(any)); !errors.Is(e, io.EOF) {
		return domain.E("invalid_archive", "项目包 JSON 存在多余内容")
	}
	return nil
}

// Review checks and ImportProject must consume the same caption anchor. Legacy
// SQL-style aliases are accepted only when they cannot hide a different value.
func canonicalizeArchiveCaptionAnchors(snapshot *domain.Snapshot) error {
	isAnchor := func(value any) bool {
		switch value.(type) {
		case nil, domain.Row, map[string]any:
			return true
		default:
			return false
		}
	}
	for _, caption := range snapshot.Captions {
		canonical, hasCanonical := caption["sourceAnchor"]
		alias, hasAlias := caption["source_anchor"]
		if !hasCanonical && !hasAlias {
			continue
		}
		if hasCanonical && !isAnchor(canonical) || hasAlias && !isAnchor(alias) {
			return domain.E("invalid_archive", "字幕来源锚点必须为对象或 null")
		}
		if hasCanonical && hasAlias {
			left, leftErr := json.Marshal(canonical)
			right, rightErr := json.Marshal(alias)
			if leftErr != nil || rightErr != nil || !bytes.Equal(left, right) {
				return domain.E("invalid_archive", "字幕来源锚点别名冲突")
			}
		}
		if !hasCanonical {
			caption["sourceAnchor"] = alias
		}
		delete(caption, "source_anchor")
	}
	return nil
}

func archiveCaptionMirrors(manifest archiveManifest, snapshot domain.Snapshot) (map[string]bool, error) {
	reviewIDs := data.CaptionReviewIDs(snapshot)
	if manifest.CaptionReviewRequired != (len(reviewIDs) > 0) || len(manifest.CaptionReviewIDs) != len(reviewIDs) {
		return nil, domain.E("invalid_archive", "字幕复核标记与项目快照不一致")
	}
	expected := map[string]bool{}
	for _, id := range reviewIDs {
		expected[id] = true
	}
	for _, id := range manifest.CaptionReviewIDs {
		if !expected[id] {
			return nil, domain.E("invalid_archive", "字幕复核编号缺失、重复或与项目快照不一致")
		}
		delete(expected, id)
	}
	name := "captions"
	if manifest.CaptionReviewRequired {
		name = "captions-unreviewed"
	}
	return map[string]bool{name + ".srt": true, name + ".vtt": true}, nil
}

func (s *Server) importProject(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	if !data.CanEdit(p) {
		fail(w, r, domain.E("forbidden", "需要项目导入权限"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxArchiveBytes+(2<<20))
	if e := r.ParseMultipartForm(8 << 20); e != nil {
		fail(w, r, domain.E("invalid_archive", "请上传不超过 1 GB 的 ORAFO ZIP 项目包"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, e := r.FormFile("file")
	if e != nil {
		fail(w, r, domain.E("invalid_archive", "file 为必填项目包文件"))
		return
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > maxArchiveBytes {
		fail(w, r, domain.E("file_too_large", "项目包需大于 0 且不超过 1 GB"))
		return
	}
	temp, e := os.CreateTemp("", "orafo-import-*.zip")
	if e != nil {
		fail(w, r, e)
		return
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	n, e := io.Copy(temp, io.LimitReader(file, maxArchiveBytes+1))
	if e != nil || n > maxArchiveBytes {
		fail(w, r, domain.E("file_too_large", "项目包上传不完整或过大"))
		return
	}
	hash, _, e := objectstore.HashFile(temp.Name())
	if e != nil {
		fail(w, r, e)
		return
	}
	z, e := zip.NewReader(temp, n)
	if e != nil {
		fail(w, r, domain.E("invalid_archive", "文件不是有效 ZIP 项目包"))
		return
	}
	if len(z.File) > 15000 {
		fail(w, r, domain.E("invalid_archive", "项目包文件条目超过 15000"))
		return
	}
	entries := map[string]*zip.File{}
	caseNames := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		if !archiveEntryName(f.Name) || !f.Mode().IsRegular() || caseNames[strings.ToLower(f.Name)] {
			fail(w, r, domain.E("invalid_archive", "项目包包含危险路径、链接、非普通文件或重复条目"))
			return
		}
		if f.UncompressedSize64 > uint64(maxArchiveBytes)-total {
			fail(w, r, domain.E("file_too_large", "项目包解压总量超过 1 GB"))
			return
		}
		total += f.UncompressedSize64
		entries[f.Name] = f
		caseNames[strings.ToLower(f.Name)] = true
	}
	manifestBytes, e := readArchiveFile(entries["manifest.json"], maxArchiveJSON)
	if e != nil {
		fail(w, r, e)
		return
	}
	var manifest archiveManifest
	if e = decodeArchiveJSON(manifestBytes, &manifest); e != nil {
		fail(w, r, e)
		return
	}
	if manifest.SchemaVersion != 1 || manifest.Product != "ORAFO" {
		fail(w, r, domain.E("unsupported_schema", "仅支持 ORAFO 项目包 schemaVersion 1"))
		return
	}
	snapshotBytes, e := readArchiveFile(entries["project.orafo.json"], maxArchiveJSON)
	if e != nil {
		fail(w, r, e)
		return
	}
	var v domain.Snapshot
	if e = decodeArchiveJSON(snapshotBytes, &v); e != nil {
		fail(w, r, e)
		return
	}
	if e = canonicalizeArchiveCaptionAnchors(&v); e != nil {
		fail(w, r, e)
		return
	}
	if manifest.ProjectID != v.Project.ID || manifest.BranchID != v.Project.BranchID || manifest.Revision != v.Project.Revision || len(manifest.Assets) != len(v.Assets) {
		fail(w, r, domain.E("invalid_archive", "项目包清单与项目快照不一致"))
		return
	}
	if _, e = data.ValidateArchiveGraph(v); e != nil {
		fail(w, r, e)
		return
	}
	captionMirrors, e := archiveCaptionMirrors(manifest, v)
	if e != nil {
		fail(w, r, e)
		return
	}
	byID := map[string]domain.Row{}
	for _, a := range v.Assets {
		byID[domain.String(a, "id")] = a
	}
	used := map[string]bool{"manifest.json": true, "project.orafo.json": true}
	seenAssets := map[string]bool{}
	for _, a := range manifest.Assets {
		original, ok := byID[a.ID]
		f := entries[a.Path]
		if !ok || seenAssets[a.ID] || used[a.Path] || !strings.HasPrefix(a.Path, "assets/") || !archiveEntryName(a.Path) || f == nil || a.Size <= 0 || a.Size > assets.MaxUpload || uint64(a.Size) != f.UncompressedSize64 || a.SHA256 != domain.String(original, "sha256") || a.MimeType != domain.String(original, "mimeType") || a.Size != int64(domain.Number(original, "size")) {
			fail(w, r, domain.E("invalid_archive", "素材清单存在重复、缺失或校验声明不匹配"))
			return
		}
		if len(a.SHA256) != 64 || strings.Trim(a.SHA256, "0123456789abcdef") != "" {
			fail(w, r, domain.E("invalid_archive", "素材 SHA256 无效"))
			return
		}
		seenAssets[a.ID] = true
		used[a.Path] = true
	}
	audit := json.RawMessage(`{}`)
	if f := entries["audit.json"]; f != nil {
		b, err := readArchiveFile(f, maxArchiveJSON)
		if err != nil {
			fail(w, r, err)
			return
		}
		var raw map[string]any
		if err = decodeArchiveJSON(b, &raw); err != nil {
			fail(w, r, err)
			return
		}
		audit = b
		used[f.Name] = true
	}
	for name, f := range entries {
		if used[name] {
			continue
		}
		if !captionMirrors[name] && !strings.HasPrefix(name, "documents/") {
			fail(w, r, domain.E("invalid_archive", "项目包包含未登记条目："+name))
			return
		}
		// Text mirrors are not extracted, but their ZIP CRC and decompression bounds
		// must still be valid. No archive path is ever used as a filesystem path.
		if _, err := readArchiveFile(f, maxArchiveJSON); err != nil {
			fail(w, r, err)
			return
		}
	}
	prepared := map[string]domain.Row{}
	stages := make([]*assets.StagedArchive, 0, len(manifest.Assets))
	defer func() {
		for _, stage := range stages {
			stage.Discard()
		}
	}()
	for _, a := range manifest.Assets {
		stream, err := entries[a.Path].Open()
		if err != nil {
			fail(w, r, domain.E("invalid_archive", "素材压缩条目无法打开"))
			return
		}
		stage, err := s.Assets.StageArchive(r.Context(), p, domain.String(byID[a.ID], "name"), a.SHA256, a.Size, stream)
		stream.Close()
		if err != nil {
			fail(w, r, err)
			return
		}
		stages = append(stages, stage)
		row := stage.Metadata()
		if domain.String(row, "mime_type") != a.MimeType || domain.Number(row, "width") != domain.Number(byID[a.ID], "width") || domain.Number(row, "height") != domain.Number(byID[a.ID], "height") || domain.Number(row, "duration_ms") != domain.Number(byID[a.ID], "durationMs") {
			fail(w, r, domain.E("invalid_archive", "素材真实类型、尺寸或时长与登记不一致"))
			return
		}
		prepared[a.ID] = row
	}
	operation := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if operation == "" {
		operation = domain.ID()
	}
	if len(operation) > 300 {
		fail(w, r, domain.E("invalid_argument", "Idempotency-Key 过长"))
		return
	}
	w.Header().Set("X-Archive-Operation-Id", operation)
	publisher := archivePublisher{}
	for index, a := range manifest.Assets {
		publisher[a.ID] = stages[index]
	}
	result, e := s.Store.ImportProjectWithDurableMediaPublisher(r.Context(), p, operation, hash, r.FormValue("name"), v, prepared, audit, publisher)
	if e != nil {
		fail(w, r, e)
		return
	}
	status := 201
	if result.Replayed {
		status = 200
	}
	respond(w, status, result)
}

func (s *Server) importSource(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.ImportSource(r.Context(), p, chi.URLParam(r, "projectID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
