package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func cacheDraftQuery(raw string, scope bool) (authority, epoch string, out data.DraftScope, err error) {
	values, e := url.ParseQuery(raw)
	if e != nil {
		return "", "", out, domain.E("invalid_argument", "草稿查询编码无效")
	}
	for key, rows := range values {
		valid := key == "authorityId" || key == "dataEpoch" || scope && (key == "kind" || key == "projectId" || key == "branchId" || key == "targetObjectId" || key == "threadId")
		if !valid || len(rows) != 1 {
			return "", "", out, domain.E("invalid_argument", "草稿查询包含未知或重复字段")
		}
	}
	authority, epoch = values.Get("authorityId"), values.Get("dataEpoch")
	if authority == "" || epoch == "" {
		return "", "", out, domain.E("invalid_argument", "请先核对数据服务身份")
	}
	out = data.DraftScope{Kind: values.Get("kind"), ProjectID: values.Get("projectId"), BranchID: values.Get("branchId"), TargetObjectID: values.Get("targetObjectId"), ThreadID: values.Get("threadId")}
	return
}
func decodeSaveUserDraft(w http.ResponseWriter, r *http.Request, out *data.SaveUserDraftInput) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil || !utf8.Valid(raw) || !validDraftJSONUnicode(raw) {
		return domain.E("invalid_argument", "草稿须为不超过256KiB的有效JSON")
	}
	// Duplicate keys are rejected throughout the request, not silently last-wins.
	if err = rejectDraftDuplicateKeys(raw); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return domain.E("invalid_argument", "草稿请求须为JSON对象")
	}
	for _, key := range []string{"authorityId", "dataEpoch", "requestId", "expectedRevision", "deviceId", "scope", "text", "classification"} {
		value, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return domain.E("invalid_argument", "草稿请求缺少必要字段或包含null")
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return domain.E("invalid_argument", "草稿包含未知或无效字段")
	}
	return nil
}

// encoding/json replaces isolated UTF-16 surrogate escapes with U+FFFD. An
// accepted draft must preserve the input, so reject those malformed escapes
// before decoding while accepting valid surrogate pairs and literal U+FFFD.
func validDraftJSONUnicode(raw []byte) bool {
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
		value, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if value >= 0xDC00 && value <= 0xDFFF {
			return false
		}
		if value < 0xD800 || value > 0xDBFF {
			continue
		}
		if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
			return false
		}
		low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
		if err != nil || low < 0xDC00 || low > 0xDFFF {
			return false
		}
		i += 6
	}
	return true
}
func rejectDraftDuplicateKeys(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var walk func() error
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				keyToken, e := decoder.Token()
				if e != nil {
					return e
				}
				key, ok := keyToken.(string)
				if !ok || seen[key] {
					return domain.E("invalid_argument", "草稿JSON字段重复或无效")
				}
				seen[key] = true
				if e = walk(); e != nil {
					return e
				}
			}
			_, err = decoder.Token()
			return err
		case '[':
			for decoder.More() {
				if err = walk(); err != nil {
					return err
				}
			}
			_, err = decoder.Token()
			return err
		default:
			return domain.E("invalid_argument", "草稿JSON结构无效")
		}
	}
	if err := walk(); err != nil {
		return domain.E("invalid_argument", "草稿JSON字段重复或结构无效")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return domain.E("invalid_argument", "草稿只能包含一个JSON对象")
	}
	return nil
}
func (s *Server) registerCacheDrafts(router chi.Router) {
	router.Get("/cache/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.RawQuery != "" {
			fail(w, r, domain.E("invalid_argument", "身份核对不接受查询参数"))
			return
		}
		p, _ := Principal(r)
		out, err := s.Store.CacheBootstrap(r.Context(), p)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	router.Get("/cache/drafts", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		authority, epoch, scope, err := cacheDraftQuery(r.URL.RawQuery, true)
		if err != nil {
			fail(w, r, err)
			return
		}
		p, _ := Principal(r)
		out, err := s.Store.UserDraft(r.Context(), p, authority, epoch, scope)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, data.UserDraftResult{Draft: out})
	})
	router.Put("/cache/drafts", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.RawQuery != "" {
			fail(w, r, domain.E("invalid_argument", "草稿保存不接受查询参数"))
			return
		}
		var in data.SaveUserDraftInput
		if err := decodeSaveUserDraft(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		p, _ := Principal(r)
		out, err := s.Store.SaveUserDraft(r.Context(), p, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, data.UserDraftResult{Draft: out})
	})
	router.Get("/cache/drafts/requests/{requestId}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		authority, epoch, _, err := cacheDraftQuery(r.URL.RawQuery, false)
		if err != nil {
			fail(w, r, err)
			return
		}
		p, _ := Principal(r)
		out, err := s.Store.UserDraftRequest(r.Context(), p, authority, epoch, chi.URLParam(r, "requestId"))
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, data.UserDraftResult{Draft: out})
	})
}
