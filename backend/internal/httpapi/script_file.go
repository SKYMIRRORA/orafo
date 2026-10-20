package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/uploads"
)

func scriptFileLimit() int64 {
	n := uploads.Limits()["text"]
	if n > domain.ScriptFileMaxBytes {
		n = domain.ScriptFileMaxBytes
	}
	return n
}
func (s *Server) registerScriptFiles(r chi.Router) {
	r.Get("/projects/{projectID}/scripts/file-capabilities", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if e := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, domain.Row{"maxBytes": scriptFileLimit(), "maxBlocks": 5000, "maxScenes": 1000, "maxBlockCharacters": 100000, "extensions": []string{".txt", ".fountain"}, "encoding": "UTF-8"})
	})
	r.Post("/projects/{projectID}/scripts/file-preview", s.scriptFilePreview)
	r.Post("/projects/{projectID}/scripts/import", s.scriptFileImport)
	r.Get("/projects/{projectID}/scripts/{scriptID}/export", s.scriptFileExport)
}
func (s *Server) scriptFilePreview(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	if e := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, e)
		return
	}
	body, e := io.ReadAll(io.LimitReader(r.Body, scriptFileLimit()+1))
	if e != nil {
		fail(w, r, e)
		return
	}
	if int64(len(body)) > scriptFileLimit() {
		fail(w, r, domain.E("file_too_large", "文稿文件超出当前允许字节数"))
		return
	}
	v, e := domain.DecodeScriptFile(body, r.URL.Query().Get("name"), r.URL.Query().Get("scriptId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) scriptAssetBytes(ctx context.Context, p data.Principal, projectID, assetID string) ([]byte, domain.Row, error) {
	a, e := s.Store.Asset(ctx, p, assetID)
	if e != nil {
		return nil, nil, e
	}
	if a["project_id"] != projectID {
		return nil, nil, domain.E("scope_mismatch", "文稿原件不属于当前项目")
	}
	if domain.Number(a, "size") > domain.ScriptFileMaxBytes {
		return nil, nil, domain.E("file_too_large", "文稿原件超出当前允许字节数")
	}
	file, e := s.Assets.Resolve(ctx, p, assetID)
	if e != nil {
		return nil, nil, e
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, nil, e
	}
	defer f.Close()
	body, e := io.ReadAll(io.LimitReader(f, domain.ScriptFileMaxBytes+1))
	if e != nil {
		return nil, nil, e
	}
	if len(body) != int(domain.Number(a, "size")) || domain.ScriptHash(string(body)) != domain.String(a, "sha256") {
		return nil, nil, domain.E("checksum_mismatch", "文稿原件完整性校验失败")
	}
	return body, a, nil
}
func (s *Server) scriptFileImport(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.Type != "script.import" || c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "此入口仅导入本项目剧本文稿"))
		return
	}
	// The command engine checks exact semantic identity/current authorization on replay.
	if v, ok, e := s.Store.DeliveryReplay(r.Context(), p, c); e != nil {
		fail(w, r, e)
		return
	} else if ok {
		respond(w, 200, v)
		return
	}
	var payload domain.Row
	if e := json.Unmarshal(c.Payload, &payload); e != nil {
		fail(w, r, e)
		return
	}
	body, _, e := s.scriptAssetBytes(r.Context(), p, c.ProjectID, domain.String(payload, "sourceAssetId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	if int64(len(body)) > scriptFileLimit() {
		fail(w, r, domain.E("file_too_large", "文稿原件超出当前导入允许字节数"))
		return
	}
	v, e := s.Store.ExecuteScriptImport(r.Context(), p, c, body)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) scriptFileExport(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	revision, e := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	if e != nil || revision < 1 {
		fail(w, r, domain.E("invalid_argument", "导出需指定已保存修订"))
		return
	}
	row, e := s.Store.ScriptRevision(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "scriptID"), revision)
	if e != nil {
		fail(w, r, e)
		return
	}
	var d domain.ScriptDocument
	var original domain.ScriptOriginal
	b, _ := json.Marshal(row["document"])
	if e = json.Unmarshal(b, &d); e != nil {
		fail(w, r, e)
		return
	}
	b, _ = json.Marshal(row["originalDocument"])
	if e = json.Unmarshal(b, &original); e != nil {
		fail(w, r, e)
		return
	}
	format := r.URL.Query().Get("format")
	name := "剧本-修订" + strconv.FormatInt(revision, 10)
	var body []byte
	switch format {
	case "original":
		if original.Source == nil {
			fail(w, r, domain.E("not_found", "此稿未通过文件导入，暂无原文件；原始文稿另可导出"))
			return
		}
		var a domain.Row
		body, a, e = s.scriptAssetBytes(r.Context(), p, chi.URLParam(r, "projectID"), original.Source.AssetID)
		if e != nil {
			fail(w, r, e)
			return
		}
		if original.Source.SHA256 != domain.String(a, "sha256") || original.Source.Size != int64(len(body)) || original.Source.Name != domain.String(a, "name") {
			fail(w, r, domain.E("checksum_mismatch", "原件身份与剧本保存的来源不一致"))
			return
		}
		name = original.Source.Name
	case "txt":
		body = []byte(domain.ScriptText(d))
		name += ".txt"
	case "fountain":
		v := domain.ExportScriptFountain(d)
		if int64(len(v.Text)) > scriptFileLimit() {
			v.CanExport = false
			v.Issues = append(v.Issues, domain.ScriptExportIssue{Message: "导出结果超过当前Fountain回读上限，请拆分文稿或导出纯文本", Blocking: true})
		}
		if r.URL.Query().Get("download") != "1" {
			respond(w, 200, domain.Row{"revision": revision, "name": name + ".fountain", "text": v.Text, "issues": v.Issues, "canExport": v.CanExport, "sha256": domain.ScriptHash(v.Text)})
			return
		}
		if !v.CanExport {
			fail(w, r, domain.E("unsupported_fountain", "当前内容不能保证Fountain保真，请先核对导出检查"))
			return
		}
		if len(v.Issues) > 0 && r.URL.Query().Get("acknowledge") != "1" {
			fail(w, r, domain.E("confirmation_required", "请明确核对当前Fountain导出限制"))
			return
		}
		body = []byte(v.Text)
		name += ".fountain"
	default:
		fail(w, r, domain.E("invalid_argument", "导出格式需为original、txt或fountain"))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-SHA256", domain.ScriptHash(string(body)))
	w.Write(body)
}
