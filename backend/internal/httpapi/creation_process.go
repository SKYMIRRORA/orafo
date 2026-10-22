package httpapi

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func (s *Server) registerCreationProcess(r chi.Router) {
	r.Get("/creation-shares/{shareToken}", s.publicCreationShare)
	r.Get("/creation-shares/{shareToken}/manifest", s.publicCreationManifest)
	r.Get("/creation-shares/{shareToken}/assets/{assetID}", s.publicCreationAsset)
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/creation-process", s.creationProcess)
		r.Get("/projects/{projectID}/creation-versions", s.creationVersions)
		r.Post("/projects/{projectID}/creation-versions", s.saveCreationVersion)
		r.Get("/projects/{projectID}/creation-versions/compare", s.compareCreationVersions)
		r.Get("/projects/{projectID}/creation-versions/{versionID}", s.creationVersion)
		r.Get("/projects/{projectID}/creation-versions/{versionID}/archive", s.creationVersionArchive)
		r.Post("/projects/{projectID}/creation-versions/{versionID}/copy", s.copyCreationVersion)
		r.Get("/projects/{projectID}/creation-shares", s.creationShares)
		r.Post("/projects/{projectID}/creation-shares/prepare", s.prepareCreationShare)
		r.Get("/projects/{projectID}/creation-shares/{shareID}", s.creationShare)
		r.Post("/projects/{projectID}/creation-shares/{shareID}/publish", s.publishCreationShare)
		r.Post("/projects/{projectID}/creation-shares/{shareID}/revoke", s.revokeCreationShare)
		r.Get("/projects/{projectID}/creation-shares/{shareID}/package", s.creationSharePackage)
	})
}
func creationHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store, max-age=0")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
}
func creationQuery(r *http.Request, allowed ...string) error {
	q, e := r.URL.Query(), error(nil)
	for key, values := range q {
		found := false
		for _, a := range allowed {
			if a == key {
				found = true
			}
		}
		if !found || len(values) != 1 {
			e = domain.E("invalid_argument", "查询参数未知或重复")
		}
	}
	return e
}
func (s *Server) creationProcess(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	if e := creationQuery(r, "branchId", "cursor", "limit", "versionId"); e != nil {
		fail(w, r, e)
		return
	}
	limit := 50
	if r.URL.Query().Has("limit") {
		n, e := strconv.Atoi(r.URL.Query().Get("limit"))
		if e != nil || n < 1 || n > 100 {
			fail(w, r, domain.E("invalid_argument", "每页记录应为1到100条"))
			return
		}
		limit = n
	}
	p, _ := Principal(r)
	v, e := s.Store.CreationProcess(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), r.URL.Query().Get("versionId"), r.URL.Query().Get("cursor"), limit)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) creationVersions(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	if e := creationQuery(r, "branchId"); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	items, e := s.Store.CreationVersions(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": items})
}
func (s *Server) saveCreationVersion(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	var in data.SaveCreationVersion
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, replayed, e := s.Store.SaveCreationVersion(r.Context(), p, chi.URLParam(r, "projectID"), in)
	if e != nil {
		fail(w, r, e)
		return
	}
	status := 201
	if replayed {
		status = 200
	}
	respond(w, status, v)
}
func (s *Server) creationVersion(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	p, _ := Principal(r)
	v, e := s.Store.CreationVersion(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "versionID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, data.CreationVersionView(v))
}
func (s *Server) compareCreationVersions(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	if e := creationQuery(r, "left", "right"); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.CompareCreationVersions(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("left"), r.URL.Query().Get("right"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) creationVersionArchive(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	p, _ := Principal(r)
	v, e := s.Store.CreationVersion(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "versionID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	audit := domain.Row{"schemaVersion": 1, "creationVersion": v, "process": v.Items, "coverage": v.Coverage, "attribution": "Fixed authoring graph and original receipts; importing does not restore or dispatch original Runs."}
	file, e := s.buildArchiveFile(r.Context(), p, v.Snapshot, audit, v.CreatedAt)
	if e != nil {
		fail(w, r, e)
		return
	}
	defer file.Close()
	defer os.Remove(file.Name())
	stat, e := file.Stat()
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "ORAFO-固定版本-" + v.ID + ".zip"}))
	http.ServeContent(w, r, "creation-version.zip", stat.ModTime(), file)
}
func (s *Server) copyCreationVersion(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	var in struct {
		OperationID string `json:"operationId"`
		Name        string `json:"name"`
	}
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	fixed, err := s.Store.CreationVersion(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "versionID"))
	if err != nil {
		fail(w, r, err)
		return
	}
	for _, a := range fixed.Snapshot.Assets {
		path, err := s.Assets.Resolve(r.Context(), p, domain.String(a, "id"))
		if err != nil {
			fail(w, r, err)
			return
		}
		sha, size, err := objectstore.HashFile(path)
		if err != nil || sha != domain.String(a, "sha256") || size != int64(domain.Number(a, "size")) {
			fail(w, r, domain.E("checksum_mismatch", "固定版本原件无法通过字节检查；没有复制或启动运行"))
			return
		}
	}
	v, e := s.Store.CopyCreationVersion(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "versionID"), in.OperationID, in.Name)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 201, v)
}
func (s *Server) creationShares(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	if e := creationQuery(r, "branchId"); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.CreationShares(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": v})
}
func (s *Server) prepareCreationShare(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	var in data.PrepareCreationShare
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, replayed, e := s.Store.PrepareCreationShare(r.Context(), p, chi.URLParam(r, "projectID"), in)
	if e != nil {
		fail(w, r, e)
		return
	}
	if e = s.checkCreationMedia(r, v); e != nil {
		fail(w, r, e)
		return
	}
	status := 201
	if replayed {
		status = 200
	}
	respond(w, status, v)
}
func (s *Server) creationShare(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	p, _ := Principal(r)
	v, e := s.Store.CreationShare(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "shareID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) publishCreationShare(w http.ResponseWriter, r *http.Request) {
	s.changeCreationShare(w, r, "publish")
}
func (s *Server) revokeCreationShare(w http.ResponseWriter, r *http.Request) {
	s.changeCreationShare(w, r, "revoke")
}
func (s *Server) changeCreationShare(w http.ResponseWriter, r *http.Request, action string) {
	creationHeaders(w)
	var in data.CreationShareAction
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	if action == "publish" {
		v, e := s.Store.CreationShare(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "shareID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		if v.State != "revoked" && v.State != "expired" {
			_, e = s.Store.CheckCreationShareSources(r.Context(), p, chi.URLParam(r, "projectID"), v.ID)
			if e == nil {
				e = s.checkCreationMedia(r, v)
			}
		}
		if e != nil {
			fail(w, r, e)
			return
		}
	}
	v, e := s.Store.ChangeCreationShare(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "shareID"), action, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}

func (s *Server) creationMediaPath(r *http.Request, share data.CreationShare, media data.CreationPublicMedia) (string, error) {
	p := data.Principal{UserID: share.ActorID, WorkspaceID: share.WorkspaceID, Role: "editor"}
	path, e := s.Assets.Resolve(r.Context(), p, media.ID)
	if e != nil {
		return "", e
	}
	sha, size, e := objectstore.HashFile(path)
	if e != nil {
		return "", domain.E("asset_missing", "分享原件不可用")
	}
	if sha != media.SHA256 || size != media.Size {
		return "", domain.E("checksum_mismatch", "分享原件完整性检查失败")
	}
	return path, nil
}
func (s *Server) checkCreationMedia(r *http.Request, share data.CreationShare) error {
	for _, m := range share.Manifest.Media {
		if _, e := s.creationMediaPath(r, share, m); e != nil {
			return e
		}
	}
	return nil
}
func (s *Server) publicCreationManifest(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	v, e := s.Store.PublicCreationShare(r.Context(), chi.URLParam(r, "shareToken"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v.Manifest)
}
func (s *Server) publicCreationShare(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	v, e := s.Store.PublicCreationShare(r.Context(), chi.URLParam(r, "shareToken"))
	if e != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>分享已失效</title><body style="background:#111413;color:#eee;font:16px/1.7 sans-serif;padding:48px 24px"><h1 style="font-size:24px;font-weight:500">此分享已失效或无权访问</h1><p>请联系创作者核对分享期限与访问范围。</p></body></html>`)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; media-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	if e = creationPageTemplate.Execute(w, creationPage(v.Manifest, "/api/v1/creation-shares/"+v.Token+"/assets/", false)); e != nil {
		return
	}
}
func (s *Server) publicCreationAsset(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	v, e := s.Store.PublicCreationShare(r.Context(), chi.URLParam(r, "shareToken"))
	if e != nil {
		fail(w, r, e)
		return
	}
	id := chi.URLParam(r, "assetID")
	for _, m := range v.Manifest.Media {
		if m.ID != id {
			continue
		}
		path, err := s.creationMediaPath(r, v, m)
		if err != nil {
			fail(w, r, err)
			return
		}
		file, err := os.Open(path)
		if err != nil {
			fail(w, r, domain.E("asset_missing", "分享原件不可用"))
			return
		}
		defer file.Close()
		actualHash := sha256.New()
		actualSize, hashErr := io.Copy(actualHash, file)
		if hashErr != nil || actualSize != m.Size || fmt.Sprintf("%x", actualHash.Sum(nil)) != m.SHA256 {
			fail(w, r, domain.E("checksum_mismatch", "已打开的分享原件完整性检查失败"))
			return
		}
		if _, hashErr = file.Seek(0, io.SeekStart); hashErr != nil {
			fail(w, r, hashErr)
			return
		}
		stat, err := file.Stat()
		if err != nil {
			fail(w, r, err)
			return
		}
		if _, err = s.Store.PublicCreationShare(r.Context(), chi.URLParam(r, "shareToken")); err != nil {
			fail(w, r, creationPublicNotFound())
			return
		}
		w.Header().Set("Content-Type", m.MIMEType)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": m.Name}))
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, m.Name, stat.ModTime(), file)
		return
	}
	fail(w, r, creationPublicNotFound())
}
func creationPublicNotFound() error {
	return domain.E("not_found", "分享不存在、已撤回或无权读取这个文件")
}

type creationPageMedia struct {
	Name     string
	URL      string
	MIMEType string
	Image    bool
	Video    bool
	Audio    bool
}
type creationPageData struct {
	Title     string
	Mode      string
	Created   string
	Media     []creationPageMedia
	Steps     []data.CreationStep
	Omissions []string
}

func creationPage(m data.CreationPublicManifest, prefix string, offline bool) creationPageData {
	out := creationPageData{Title: m.Title, Mode: m.Mode, Created: creationDisplayTime(m.CreatedAt), Steps: m.Steps, Omissions: m.Omissions, Media: []creationPageMedia{}}
	for _, a := range m.Media {
		url := prefix + a.ID
		if offline {
			url = a.Path
		}
		out.Media = append(out.Media, creationPageMedia{Name: a.Name, URL: url, MIMEType: a.MIMEType, Image: strings.HasPrefix(a.MIMEType, "image/"), Video: strings.HasPrefix(a.MIMEType, "video/"), Audio: strings.HasPrefix(a.MIMEType, "audio/")})
	}
	return out
}

func creationDisplayTime(t time.Time) string { return t.UTC().Format("2006年01月02日 15:04 UTC") }
func creationDisplayState(state string) string {
	switch state {
	case "saved":
		return "已保存"
	case "undone":
		return "已撤销"
	case "queued":
		return "排队中"
	case "running":
		return "进行中"
	case "succeeded":
		return "已完成"
	case "failed":
		return "未完成"
	case "cancelled", "cancel_requested":
		return "已取消"
	case "waiting_external":
		return "结果待核对"
	case "waiting_input":
		return "等待补充"
	case "waiting_approval":
		return "等待确认"
	case "paused", "pausing":
		return "已暂停"
	case "interrupted":
		return "已中断"
	default:
		return "已记录"
	}
}

var creationPageTemplate = template.Must(template.New("creation-share").Funcs(template.FuncMap{"state": creationDisplayState, "date": creationDisplayTime}).Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><title>{{.Title}}</title><style>body{margin:0;background:#111413;color:#eee;font:16px/1.7 "Microsoft YaHei UI",sans-serif}main{max-width:900px;margin:auto;padding:48px 24px}h1{font-size:28px;font-weight:500}h2{font-size:20px;font-weight:500;margin-top:40px}small,time{color:#a4aaa6}img,video{display:block;max-width:100%;max-height:70vh;margin:16px 0;background:#191d1b}audio{width:100%;margin:16px 0}article{padding:16px 0;border-bottom:1px solid #353c37}ol{padding-left:24px}li{padding:8px 0}.note{color:#aeb9b1}</style></head><body><main><h1>{{.Title}}</h1><p class="note">固定版本的只读分享 · {{.Created}}</p>{{range .Media}}<article><h2>{{.Name}}</h2>{{if .Image}}<img src="{{.URL}}" alt="{{.Name}}" loading="lazy">{{else if .Video}}<video src="{{.URL}}" controls playsinline preload="metadata"></video>{{else if .Audio}}<audio src="{{.URL}}" controls preload="metadata"></audio>{{end}}</article>{{end}}{{if .Steps}}<h2>创作过程</h2><ol>{{range .Steps}}<li><strong>{{.Title}}</strong> · {{state .State}} <time>{{date .Time}}</time></li>{{end}}</ol>{{end}}<h2>分享范围</h2><ul>{{range .Omissions}}<li class="note">{{.}}</li>{{end}}</ul></main></body></html>`))

// The ZIP contains the reviewed public manifest, real checked media and a
// standalone page. No project snapshot, remote source URL or private receipt
// payload is copied into this public/offline artifact.
func (s *Server) creationSharePackage(w http.ResponseWriter, r *http.Request) {
	creationHeaders(w)
	p, _ := Principal(r)
	v, e := s.Store.CheckCreationShareSources(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "shareID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	paths := map[string]string{}
	for _, m := range v.Manifest.Media {
		path, err := s.creationMediaPath(r, v, m)
		if err != nil {
			fail(w, r, err)
			return
		}
		paths[m.ID] = path
	}
	tmp, e := os.CreateTemp("", "orafo-creation-share-*.zip")
	if e != nil {
		fail(w, r, e)
		return
	}
	defer tmp.Close()
	defer os.Remove(tmp.Name())
	z := zip.NewWriter(tmp)
	write := func(name string, body []byte) error {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(body)
		return err
	}
	manifest, _ := json.MarshalIndent(v.Manifest, "", "  ")
	if e = write("manifest.json", manifest); e != nil {
		fail(w, r, e)
		return
	}
	process, _ := json.MarshalIndent(v.Manifest.Steps, "", "  ")
	if e = write("process.json", process); e != nil {
		fail(w, r, e)
		return
	}
	omissions, _ := json.MarshalIndent(v.Manifest.Omissions, "", "  ")
	if e = write("omissions.json", omissions); e != nil {
		fail(w, r, e)
		return
	}
	index, e := z.Create("index.html")
	if e != nil {
		fail(w, r, e)
		return
	}
	if e = creationPageTemplate.Execute(index, creationPage(v.Manifest, "", true)); e != nil {
		fail(w, r, e)
		return
	}
	for _, m := range v.Manifest.Media {
		f, err := os.Open(paths[m.ID])
		if err != nil {
			fail(w, r, err)
			return
		}
		dest, err := z.Create(m.Path)
		if err != nil {
			f.Close()
			fail(w, r, err)
			return
		}
		digest := sha256.New()
		n, err := io.Copy(io.MultiWriter(dest, digest), f)
		f.Close()
		if err != nil {
			fail(w, r, err)
			return
		}
		if n != m.Size || fmt.Sprintf("%x", digest.Sum(nil)) != m.SHA256 {
			fail(w, r, domain.E("checksum_mismatch", "收集分享媒体时原件发生改变"))
			return
		}
	}
	if e = z.Close(); e != nil {
		fail(w, r, e)
		return
	}
	if _, e = tmp.Seek(0, io.SeekStart); e != nil {
		fail(w, r, e)
		return
	}
	if _, e = s.Store.CheckCreationShareSources(r.Context(), p, chi.URLParam(r, "projectID"), v.ID); e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fmt.Sprintf("ORAFO-创作分享-%s.zip", v.ID)}))
	http.ServeContent(w, r, "creation-share.zip", time.Time{}, tmp)
}
