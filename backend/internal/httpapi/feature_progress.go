package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

// The projection stays on the server. It is never imported by the public web
// bundle. The source documents, rather than a second database, own progress.
type featureSource struct {
	Path   string `json:"path"`
	Label  string `json:"label"`
	SHA256 string `json:"sha256"`
}

type featureProjection struct {
	GeneratedAt    string          `json:"generatedAt"`
	Version        string          `json:"version"`
	Sources        []featureSource `json:"sources"`
	TemplateSHA256 string          `json:"templateSha256"`
}

func featureOwner(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	ss, ok := Session(r)
	if !ok || ss.Principal.UserID == "" || ss.Principal.WorkspaceID == "" || ss.Principal.Role != "owner" || ss.Principal.TokenScope != "" {
		fail(w, r, domain.E("forbidden", "功能与进度仅工作室所有者登录后可读"))
		return false
	}
	return true
}

func featureRoot() (string, error) {
	if configured := os.Getenv("ORAFO_FEATURES_ROOT"); configured != "" {
		absolute, err := filepath.Abs(configured)
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(absolute)
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "docs/design/feature-progress/snapshot.json")); err == nil {
			return filepath.EvalSymlinks(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

func featureRead(root, name string) ([]byte, error) {
	if name == "" || strings.Contains(name, "\\") || filepath.IsAbs(name) || strings.Contains(name, ":") {
		return nil, os.ErrPermission
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || part == "." || part == "" {
			return nil, os.ErrPermission
		}
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, os.ErrPermission
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil || len(b) > 8<<20 {
		return nil, fmt.Errorf("unreadable projection source")
	}
	return b, nil
}

// Matches the generator's UTF-8/LF source identity across Git checkouts.
func featureHash(b []byte) string {
	h := sha256.Sum256([]byte(strings.ReplaceAll(string(b), "\r\n", "\n")))
	return hex.EncodeToString(h[:])
}

func featureLoad(root string) ([]byte, featureProjection, error) {
	b, err := featureRead(root, "docs/design/feature-progress/snapshot.json")
	var p featureProjection
	if err != nil {
		return nil, p, err
	}
	if json.Unmarshal(b, &p) != nil || p.GeneratedAt == "" || p.Version == "" || len(p.Sources) == 0 || len(p.Sources) > 512 {
		return nil, p, fmt.Errorf("invalid projection")
	}
	return b, p, nil
}

func featureFreshness(root string, p featureProjection) (string, []string) {
	changed := []string{}
	for _, source := range p.Sources {
		b, err := featureRead(root, source.Path)
		if err != nil || len(source.SHA256) != 64 || featureHash(b) != source.SHA256 {
			changed = append(changed, source.Label)
		}
	}
	template, err := featureRead(root, "scripts/templates/feature-progress.html")
	if err != nil || featureHash(template) != p.TemplateSHA256 {
		changed = append(changed, "页面模板")
	}
	version, err := featureRead(root, "VERSION")
	if err != nil || strings.TrimSpace(string(version)) != p.Version {
		changed = append(changed, "发行版本")
	}
	if len(changed) != 0 {
		return "stale", changed
	}
	return "current", changed
}

func (s *Server) registerFeatureProgress(r chi.Router) {
	r.Get("/feature-progress", s.featureProgress)
	r.Get("/feature-progress/source", s.featureProgressSource)
}

func (s *Server) featureProgress(w http.ResponseWriter, r *http.Request) {
	if !featureOwner(w, r) {
		return
	}
	root, err := featureRoot()
	if err != nil {
		fail(w, r, domain.E("capability_unavailable", "进度资料暂不可读，请配置资料目录后重试"))
		return
	}
	b, p, err := featureLoad(root)
	if err != nil {
		fail(w, r, domain.E("capability_unavailable", "进度快照暂不可读，请重新生成后重试"))
		return
	}
	status, changed := featureFreshness(root, p)
	respond(w, http.StatusOK, domain.Row{"snapshot": json.RawMessage(b), "status": status, "changedSources": changed})
}

func (s *Server) featureProgressSource(w http.ResponseWriter, r *http.Request) {
	if !featureOwner(w, r) {
		return
	}
	root, err := featureRoot()
	if err != nil {
		fail(w, r, domain.E("capability_unavailable", "进度资料暂不可读"))
		return
	}
	_, p, err := featureLoad(root)
	if err != nil {
		fail(w, r, domain.E("capability_unavailable", "进度快照暂不可读"))
		return
	}
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil || index < 0 || index >= len(p.Sources) {
		fail(w, r, domain.E("not_found", "未找到这份来源"))
		return
	}
	source := p.Sources[index]
	// The index belongs to the caller's snapshot. A concurrent rebuild may
	// reorder sources, so bind the exact path and digest before reading bytes.
	if r.URL.Query().Get("path") != source.Path || r.URL.Query().Get("sha256") != source.SHA256 {
		fail(w, r, domain.E("conflict", "来源版本已更新，请刷新进度资料后重试"))
		return
	}
	// Only registered prose is readable. Code and JSON used for integrity
	// checks are not a general file browsing endpoint.
	if !strings.HasSuffix(source.Path, ".md") || !(strings.HasPrefix(source.Path, "docs/design/") || strings.HasPrefix(source.Path, "docs/handoffs/") || strings.HasPrefix(source.Path, "docs/superpowers/") || source.Path == "README.md" || source.Path == "AGENTS.md" || source.Path == "CLAUDE.md" || source.Path == "CONTRIBUTING.md") {
		fail(w, r, domain.E("forbidden", "这份来源不提供正文阅读"))
		return
	}
	b, err := featureRead(root, source.Path)
	if err != nil {
		fail(w, r, domain.E("not_found", "来源暂不可读"))
		return
	}
	if featureHash(b) != source.SHA256 {
		fail(w, r, domain.E("conflict", "来源已更新，请重新生成进度快照后阅读"))
		return
	}
	respond(w, http.StatusOK, domain.Row{"path": source.Path, "sha256": source.SHA256, "text": string(b)})
}
