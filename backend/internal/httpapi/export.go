package httpapi

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"mime"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"sort"
	"strings"
	"time"
)

func (s *Server) createExport(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	id := chi.URLParam(r, "projectID")
	if e := s.Store.CheckProject(r.Context(), p, id); e != nil {
		fail(w, r, e)
		return
	}
	var b struct {
		Format   string `json:"format"`
		BranchID string `json:"branchId"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	if b.Format == "" {
		b.Format = "zip"
	}
	if b.Format != "zip" && b.Format != "srt" && b.Format != "vtt" && b.Format != "json" {
		fail(w, r, domain.E("unsupported_format", "支持 zip、json、srt、vtt；视频请使用 render"))
		return
	}
	snapshot, e := s.Store.SnapshotBranch(r.Context(), p, id, b.BranchID)
	if e != nil {
		fail(w, r, e)
		return
	}
	if b.Format == "srt" || b.Format == "vtt" {
		if e = data.ValidateCaptionSources(snapshot); e != nil {
			fail(w, r, e)
			return
		}
	}
	respond(w, 200, domain.Row{"format": b.Format, "url": "/api/v1/projects/" + id + "/export?format=" + b.Format + "&branchId=" + b.BranchID, "status": "ready", "note": "下载时导出当前一致快照；检查点用于保留固定历史版本"})
}
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "zip"
	}
	var v domain.Snapshot
	var audit domain.Row
	var e error
	if format == "zip" {
		v, audit, e = s.Store.ArchiveSnapshot(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	} else {
		v, e = s.Store.SnapshotBranch(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	}
	if e == nil && format == "json" {
		v, e = data.PortableArchiveSnapshot(v)
	}
	if e != nil {
		fail(w, r, e)
		return
	}
	if format == "srt" || format == "vtt" {
		if e = data.ValidateCaptionSources(v); e != nil {
			fail(w, r, e)
			return
		}
	}
	name := fmt.Sprintf("ORAFO-%s-r%d.%s", v.Project.Name, v.Project.Revision, format)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(v)
	case "srt", "vtt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, Captions(v.Captions, format))
	case "zip":
		if e = s.archive(w, r, p, v, audit); e != nil {
			fail(w, r, e)
		}
	default:
		fail(w, r, domain.E("unsupported_format", "不支持的导出格式"))
	}
}
func (s *Server) archive(w http.ResponseWriter, r *http.Request, p data.Principal, v domain.Snapshot, audit domain.Row) error {
	tmp, e := s.buildArchiveFile(r.Context(), p, v, audit, data.Now())
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	stat, e := tmp.Stat()
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Length", fmt.Sprint(stat.Size()))
	_, e = io.Copy(w, tmp)
	return e
}

// buildArchiveFile is the single project ZIP writer shared by current export and
// fixed-render delivery. The caller owns closing and removing the returned file.
func (s *Server) buildArchiveFile(ctx context.Context, p data.Principal, v domain.Snapshot, audit domain.Row, createdAt any) (*os.File, error) {
	return s.buildArchiveFileWithPrivateSources(ctx, p, v, audit, createdAt, nil)
}

// Private service callers may supply real derived files for a new editable
// graph. Public project export always passes nil and resolves original Assets.
func (s *Server) buildArchiveFileWithPrivateSources(ctx context.Context, p data.Principal, v domain.Snapshot, audit domain.Row, createdAt any, supplied map[string]string) (*os.File, error) {
	var portableErr error
	v, portableErr = data.PortableArchiveSnapshot(v)
	if portableErr != nil {
		return nil, portableErr
	}
	audit, portableErr = data.PortableArchiveAudit(audit)
	if portableErr != nil {
		return nil, portableErr
	}
	// Check actual files before writing headers so missing files produce a recoverable JSON error.
	files := map[string]string{}
	usedSupplied := 0
	for _, a := range v.Assets {
		id := domain.String(a, "id")
		path, present := supplied[id]
		var e error
		if present {
			usedSupplied++
		} else {
			path, e = s.Assets.Resolve(ctx, p, id)
		}
		if e != nil {
			return nil, e
		}
		hash, size, e := objectstore.HashFile(path)
		if e != nil {
			return nil, domain.E("asset_missing", "导出前检查发现素材缺失："+domain.String(a, "name"))
		}
		if hash != domain.String(a, "sha256") || size != int64(domain.Number(a, "size")) {
			return nil, domain.E("checksum_mismatch", "工程原件完整性异常："+domain.String(a, "name"))
		}
		files[id] = path
	}
	if usedSupplied != len(supplied) {
		return nil, domain.E("scope_mismatch", "编辑源包含未使用的派生原件")
	}
	tmp, e := os.CreateTemp("", "orafo-export-*.zip")
	if e != nil {
		return nil, e
	}
	success := false
	defer func() {
		if !success {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	z := zip.NewWriter(tmp)
	write := func(name string, b []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		f, e := z.CreateHeader(h)
		if e != nil {
			return e
		}
		_, e = f.Write(b)
		return e
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	if len(b) > int(maxArchiveJSON) {
		return nil, domain.E("archive_limit", "项目快照含完整来源历史超过当前32 MB项目包JSON上限；未导出不可回开的残包")
	}
	if e = write("project.orafo.json", b); e != nil {
		return nil, e
	}
	b, _ = json.MarshalIndent(audit, "", "  ")
	if len(b) > int(maxArchiveJSON) {
		return nil, domain.E("archive_limit", "项目历史超过当前 32 MB 项目包 JSON 上限")
	}
	if e = write("audit.json", b); e != nil {
		return nil, e
	}
	manifest := domain.Row{"schemaVersion": 1, "product": "ORAFO", "projectId": v.Project.ID, "branchId": v.Project.BranchID, "revision": v.Project.Revision, "createdAt": createdAt, "assets": []domain.Row{}, "contains": "editable project, original assets, captions, text documents"}
	entries := []domain.Row{}
	for _, a := range v.Assets {
		id := domain.String(a, "id")
		name := "assets/" + id + "-" + safeFilename(domain.String(a, "name"))
		f, e := os.Open(files[id])
		if e != nil {
			return nil, e
		}
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		dest, e := z.CreateHeader(h)
		if e != nil {
			f.Close()
			return nil, e
		}
		digest := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(dest, digest), f)
		f.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if fmt.Sprintf("%x", digest.Sum(nil)) != domain.String(a, "sha256") || n != int64(domain.Number(a, "size")) {
			return nil, domain.E("checksum_mismatch", "收集工程原件时完整性发生变化："+domain.String(a, "name"))
		}
		entries = append(entries, domain.Row{"id": id, "path": name, "sha256": a["sha256"], "size": a["size"], "mimeType": a["mimeType"]})
	}
	manifest["assets"] = entries
	captionName := "captions"
	if ids := data.CaptionReviewIDs(v); len(ids) > 0 {
		manifest["captionReviewRequired"] = true
		manifest["captionReviewIds"] = ids
		manifest["captionReviewNote"] = "待复核字幕仅供继续编辑，不是正式交付。请重新核对来源及使用位置。"
		captionName = "captions-unreviewed"
	}
	b, _ = json.MarshalIndent(manifest, "", "  ")
	if e = write("manifest.json", b); e != nil {
		return nil, e
	}
	if e = write(captionName+".srt", []byte(Captions(v.Captions, "srt"))); e != nil {
		return nil, e
	}
	if e = write(captionName+".vtt", []byte(Captions(v.Captions, "vtt"))); e != nil {
		return nil, e
	}
	for _, ent := range v.Entities {
		if content := domain.String(ent, "content"); content != "" {
			if e = write("documents/"+domain.String(ent, "id")+"-"+safeFilename(domain.String(ent, "title"))+".md", []byte(content)); e != nil {
				return nil, e
			}
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	if _, e = tmp.Seek(0, io.SeekStart); e != nil {
		return nil, e
	}
	success = true
	return tmp, nil
}
func safeFilename(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("\\/:*?\"<>|\r\n", r) {
			return '_'
		}
		return r
	}, s)
}
func Captions(cues []domain.Row, format string) string {
	cc := append([]domain.Row(nil), cues...)
	sort.SliceStable(cc, func(i, j int) bool {
		if a, b := domain.Number(cc[i], "startTick"), domain.Number(cc[j], "startTick"); a != b {
			return a < b
		}
		if a, b := domain.Number(cc[i], "endTick"), domain.Number(cc[j], "endTick"); a != b {
			return a < b
		}
		return domain.String(cc[i], "id") < domain.String(cc[j], "id")
	})
	var b strings.Builder
	if format == "vtt" {
		b.WriteString("WEBVTT\n\n")
	}
	for i, c := range cc {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, captionTime(int64(domain.Number(c, "startTick")), format), captionTime(int64(domain.Number(c, "endTick")), format), domain.String(c, "text"))
	}
	return b.String()
}
func captionTime(t int64, format string) string {
	sep := ","
	if format == "vtt" {
		sep = "."
	}
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", t/3600000, t/60000%60, t/1000%60, sep, t%1000)
}
func Respond(w http.ResponseWriter, status int, v any)     { respond(w, status, v) }
func Fail(w http.ResponseWriter, r *http.Request, e error) { fail(w, r, e) }
