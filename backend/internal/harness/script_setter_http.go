package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
)

func (s *Service) SetScriptSetterApplier(apply, read func(*http.Request, data.ScriptSetterApplyRequest) (data.ScriptSetterApplication, error)) {
	s.scriptSetterApplier = apply
	s.scriptSetterApplicationReader = read
}

func setterJSONShape(raw json.RawMessage, t reflect.Type) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return setterError("body", "字段不能为null")
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil {
			return setterError("body", "需要JSON对象")
		}
		var check func(reflect.Type) error
		check = func(st reflect.Type) error {
			for i := 0; i < st.NumField(); i++ {
				f := st.Field(i)
				if f.Anonymous {
					if e := check(f.Type); e != nil {
						return e
					}
					continue
				}
				tag := f.Tag.Get("json")
				name := strings.Split(tag, ",")[0]
				if name == "" || name == "-" {
					continue
				}
				v, ok := fields[name]
				if !ok {
					if !strings.Contains(tag, "omitempty") {
						return setterError(name, "缺少必要字段")
					}
					continue
				}
				if e := setterJSONShape(v, f.Type); e != nil {
					return e
				}
			}
			return nil
		}
		return check(t)
	}
	if t.Kind() == reflect.Slice {
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) != nil || rows == nil {
			return setterError("body", "需要数组")
		}
		for _, r := range rows {
			if e := setterJSONShape(r, t.Elem()); e != nil {
				return e
			}
		}
	}
	return nil
}
func setterUniqueJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	var walk func() error
	walk = func() error {
		v, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := v.(json.Delim)
		if !ok {
			return nil
		}
		if delim == '{' {
			seen := map[string]bool{}
			for d.More() {
				key, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := key.(string)
				if !ok || seen[s] {
					return fmt.Errorf("duplicate key")
				}
				seen[s] = true
				if e = walk(); e != nil {
					return e
				}
			}
		} else if delim == '[' {
			for d.More() {
				if e = walk(); e != nil {
					return e
				}
			}
		} else {
			return fmt.Errorf("bad delimiter")
		}
		_, e = d.Token()
		return e
	}
	if e := walk(); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return fmt.Errorf("multiple objects")
	}
	return nil
}
func decodeSetter(w http.ResponseWriter, r *http.Request, out any) error {
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if e != nil || !utf8.Valid(raw) || !setterValidUnicode(raw) || setterUniqueJSON(raw) != nil {
		return setterError("body", "请求须为最多64KiB且无重复字段的有效JSON对象")
	}
	if e = setterJSONShape(raw, reflect.TypeOf(out)); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return setterError("body", "包含未知字段或字段类型不符")
	}
	return nil
}
func setterValidUnicode(raw []byte) bool {
	quoted := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted || raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return false
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return false
		}
		n, e := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if e != nil {
			return false
		}
		i += 4
		if n >= 0xDC00 && n <= 0xDFFF {
			return false
		}
		if n < 0xD800 || n > 0xDBFF {
			continue
		}
		if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
			return false
		}
		low, e := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
		if e != nil || low < 0xDC00 || low > 0xDFFF {
			return false
		}
		i += 6
	}
	return true
}
func validateSetterRunJSON(w http.ResponseWriter, r *http.Request) error {
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if e != nil {
		return setterError("body", "请求体超限")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	if value, present := fields["scriptSetter"]; present {
		if !utf8.Valid(raw) || !setterValidUnicode(raw) || setterUniqueJSON(raw) != nil {
			return setterError("body", "设定运行不接受重复字段或无效Unicode")
		}
		return setterJSONShape(value, reflect.TypeOf(ScriptSetterRunSelection{}))
	}
	return nil
}
func setterQuery(raw string, operation bool) (SetterScope, string, string, string, error) {
	q, e := url.ParseQuery(raw)
	if e != nil {
		return SetterScope{}, "", "", "", setterError("query", "无效查询")
	}
	for k, v := range q {
		if len(v) != 1 || (k != "projectId" && k != "branchId" && k != "scriptEntityId" && k != "authorityId" && k != "dataEpoch" && !(operation && k == "kind")) {
			return SetterScope{}, "", "", "", setterError("query", "未知或重复字段")
		}
	}
	return SetterScope{ProjectID: q.Get("projectId"), BranchID: q.Get("branchId"), ScriptEntityID: q.Get("scriptEntityId")}, q.Get("authorityId"), q.Get("dataEpoch"), q.Get("kind"), nil
}
func (s *Service) setterHTTPScope(r *http.Request, in SetterScope) (Scope, error) {
	ws, actor, e := s.access(r, in.ProjectID)
	if e != nil {
		return Scope{}, e
	}
	scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: in.ProjectID, BranchID: in.BranchID}
	return setterScope(scope, in)
}
func (s *Service) scriptSetterRoutes(router chi.Router) {
	router.Post("/script-setter/v2/apply", func(w http.ResponseWriter, r *http.Request) {
		var in data.ScriptSetterApplyRequest
		if r.URL.RawQuery != "" {
			writeError(w, setterError("query", "写回不接受查询参数"))
			return
		}
		if e := decodeSetter(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		if _, e := s.setterHTTPScope(r, SetterScope{ProjectID: in.ProjectID, BranchID: in.BranchID, ScriptEntityID: in.ScriptEntityID}); e != nil {
			writeError(w, e)
			return
		}
		if s.scriptSetterApplier == nil {
			writeError(w, &RuntimeError{"CAPABILITY_UNAVAILABLE", "普通剧本文字写回通道尚未配置"})
			return
		}
		out, e := s.scriptSetterApplier(r, in)
		if e != nil {
			writeError(w, runtimeDomainError(e))
			return
		}
		writeJSON(w, 200, map[string]any{"application": out})
	})
	router.Get("/script-setter/v2/catalog", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if _, _, e := s.identity(r); e != nil {
			writeError(w, e)
			return
		}
		if r.URL.RawQuery != "" {
			writeError(w, setterError("query", "目录不接受查询参数"))
			return
		}
		writeJSON(w, 200, ScriptSetterCatalog())
	})
	router.Post("/script-setter/v2/preview", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		var in SetterPreviewRequest
		if e := decodeSetter(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.setterHTTPScope(r, in.SetterScope)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.PreviewScriptSetter(r.Context(), scope, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	for _, kind := range []string{"brief", "draft"} {
		kind := kind
		router.Get("/script-setter/v2/"+kind, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			in, a, epoch, _, e := setterQuery(r.URL.RawQuery, false)
			if e != nil {
				writeError(w, e)
				return
			}
			if kind == "brief" && (a != "" || epoch != "") {
				writeError(w, setterError("query", "正式设定不接受草稿服务字段"))
				return
			}
			scope, e := s.setterHTTPScope(r, in)
			if e != nil {
				writeError(w, e)
				return
			}
			out, e := s.Repo.ReadScriptSetter(r.Context(), scope, in, kind, a, epoch)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{kind: out})
		})
		save := func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			if r.URL.RawQuery != "" {
				writeError(w, setterError("query", "保存不接受查询参数"))
				return
			}
			var in SetterSaveRequest
			if e := decodeSetter(w, r, &in); e != nil {
				writeError(w, e)
				return
			}
			scope, e := s.setterHTTPScope(r, in.SetterScope)
			if e != nil {
				writeError(w, e)
				return
			}
			out, e := s.Repo.SaveScriptSetter(r.Context(), scope, in, kind)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{kind: out})
		}
		if kind == "brief" {
			router.Post("/script-setter/v2/brief", save)
		} else {
			router.Put("/script-setter/v2/draft", save)
		}
	}
	router.Get("/script-setter/v2/operations/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		in, a, epoch, kind, e := setterQuery(r.URL.RawQuery, true)
		if e != nil {
			writeError(w, e)
			return
		}
		if kind != "brief" && kind != "draft" && kind != "apply" {
			writeError(w, setterError("kind", "查询须明确brief或draft"))
			return
		}
		scope, e := s.setterHTTPScope(r, in)
		if e != nil {
			writeError(w, e)
			return
		}
		if kind == "apply" {
			if a != "" || epoch != "" {
				writeError(w, setterError("query", "写回回执不接受草稿authority字段"))
				return
			}
			if s.scriptSetterApplicationReader == nil {
				writeError(w, &RuntimeError{"CAPABILITY_UNAVAILABLE", "原写回回执通道尚未配置"})
				return
			}
			out, e := s.scriptSetterApplicationReader(r, data.ScriptSetterApplyRequest{CommandID: chi.URLParam(r, "commandID"), ProjectID: in.ProjectID, BranchID: in.BranchID, ScriptEntityID: in.ScriptEntityID})
			if e != nil {
				writeError(w, runtimeDomainError(e))
				return
			}
			writeJSON(w, 200, map[string]any{"application": out})
			return
		}
		out, e := s.Repo.ReadScriptSetterOperation(r.Context(), scope, in, kind, chi.URLParam(r, "commandID"), a, epoch)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{kind: out})
	})
}
